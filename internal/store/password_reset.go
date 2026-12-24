// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"software.drimotta.dev/repertorio/internal/auth"
)

// ErrInvalidResetToken is returned when a password reset token is missing,
// expired, superseded, already consumed, or belongs to a soft-deleted user.
var ErrInvalidResetToken = errors.New("invalid or expired password reset token")

const passwordResetTTL = 1 * time.Hour

// hashToken returns the hex-encoded SHA-256 digest of a session, password reset,
// or email confirmation token. Persisting only the digest ensures a database dump
// cannot be used to sign in or hijack links. A fast hash without salt is enough
// because tokens are 32 random bytes, which cannot be guessed as passwords can.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// CreatePasswordReset generates a single-use, time-limited password reset
// token for the active (non-deleted) user identified by email, computing
// expires_at from created_at + passwordResetTTL. Any previously unused tokens
// for the same user are invalidated so only the latest recovery email remains active.
func (s *SQLiteStore) CreatePasswordReset(ctx context.Context, email string) (string, auth.User, error) {
	normEmail := strings.ToLower(strings.TrimSpace(email))
	if normEmail == "" || !strings.Contains(normEmail, "@") {
		return "", auth.User{}, ErrNotFound
	}

	var (
		u        auth.User
		adminInt int
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT id, email, phone, name, is_admin, created_at, updated_at
		FROM users
		WHERE email = ? AND deleted_at IS NULL
	`, normEmail).Scan(&u.ID, &u.Email, &u.Phone, &u.Name, &adminInt, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", auth.User{}, ErrNotFound
	}
	if err != nil {
		return "", auth.User{}, fmt.Errorf("lookup user for password reset: %w", err)
	}
	u.IsAdmin = adminInt != 0

	rawToken, err := auth.NewSessionToken()
	if err != nil {
		return "", auth.User{}, fmt.Errorf("generate reset token: %w", err)
	}
	tokenHash := hashToken(rawToken)
	createdAt := time.Now()
	expiresAt := createdAt.Add(passwordResetTTL)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", auth.User{}, fmt.Errorf("begin password reset tx: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		DELETE FROM password_resets
		WHERE user_id = ? AND used_at IS NULL
	`, u.ID); err != nil {
		return "", auth.User{}, fmt.Errorf("clear prior password resets: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO password_resets (token_hash, user_id, created_at, expires_at)
		VALUES (?, ?, ?, ?)
	`, tokenHash, u.ID, createdAt.Unix(), expiresAt.Unix()); err != nil {
		return "", auth.User{}, fmt.Errorf("insert password reset: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return "", auth.User{}, fmt.Errorf("commit password reset tx: %w", err)
	}
	return rawToken, u, nil
}

// ValidatePasswordResetToken verifies that token exists, has not been used,
// has not expired, and belongs to an active (non-deleted) user.
func (s *SQLiteStore) ValidatePasswordResetToken(ctx context.Context, token string) (auth.User, error) {
	if strings.TrimSpace(token) == "" {
		return auth.User{}, ErrInvalidResetToken
	}

	var (
		u         auth.User
		adminInt  int
		expiresAt int64
		usedAt    sql.NullInt64
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.email, u.phone, u.name, u.is_admin, u.created_at, u.updated_at, r.expires_at, r.used_at
		FROM password_resets r
		JOIN users u ON u.id = r.user_id
		WHERE r.token_hash = ? AND u.deleted_at IS NULL
	`, hashToken(token)).Scan(&u.ID, &u.Email, &u.Phone, &u.Name, &adminInt, &u.CreatedAt, &u.UpdatedAt, &expiresAt, &usedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.User{}, ErrInvalidResetToken
	}
	if err != nil {
		return auth.User{}, fmt.Errorf("lookup password reset token: %w", err)
	}
	if usedAt.Valid {
		return auth.User{}, ErrInvalidResetToken
	}
	if unixExpired(expiresAt) {
		return auth.User{}, ErrInvalidResetToken
	}
	u.IsAdmin = adminInt != 0
	return u, nil
}

// CompletePasswordReset atomically validates token, updates the active user's
// password hash and updated_at timestamp, marks the token as used, revokes
// all active sessions for that user, and cancels a pending email change. A weak
// password returns auth.ErrWeakPassword and leaves the token usable.
func (s *SQLiteStore) CompletePasswordReset(ctx context.Context, token, newPassword string) error {
	if strings.TrimSpace(token) == "" {
		return ErrInvalidResetToken
	}
	if err := auth.ValidatePassword(newPassword); err != nil {
		return err
	}
	hash, err := auth.HashPassword(newPassword)
	if err != nil {
		return err
	}

	tokenHash := hashToken(token)
	now := unixNow()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin complete password reset tx: %w", err)
	}
	defer tx.Rollback()

	var (
		userID    string
		expiresAt int64
		usedAt    sql.NullInt64
	)
	err = tx.QueryRowContext(ctx, `
		SELECT r.user_id, r.expires_at, r.used_at
		FROM password_resets r
		JOIN users u ON u.id = r.user_id
		WHERE r.token_hash = ? AND u.deleted_at IS NULL
	`, tokenHash).Scan(&userID, &expiresAt, &usedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidResetToken
	}
	if err != nil {
		return fmt.Errorf("lookup reset token in tx: %w", err)
	}
	if usedAt.Valid {
		return ErrInvalidResetToken
	}
	if unixExpired(expiresAt) {
		return ErrInvalidResetToken
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL
	`, hash, now, userID); err != nil {
		return fmt.Errorf("update user password: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE password_resets SET used_at = ? WHERE token_hash = ?
	`, now, tokenHash); err != nil {
		return fmt.Errorf("mark reset token used: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		DELETE FROM sessions WHERE user_id = ?
	`, userID); err != nil {
		return fmt.Errorf("revoke user sessions: %w", err)
	}

	if err := cancelEmailChanges(ctx, tx, userID); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit complete password reset tx: %w", err)
	}
	return nil
}
