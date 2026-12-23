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
// expired, superseded, or already consumed.
var ErrInvalidResetToken = errors.New("invalid or expired password reset token")

const passwordResetTTL = 1 * time.Hour

// hashResetToken returns the hex-encoded SHA-256 digest of a raw reset token.
// Persisting only the digest ensures a database dump cannot be used to hijack
// active recovery links.
func hashResetToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// CreatePasswordReset generates a single-use, time-limited password reset
// token for the user identified by email. Any previously unused tokens for the
// same user are invalidated so only the latest recovery email remains active.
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
		SELECT id, email, phone, name, is_admin
		FROM users
		WHERE email = ?
	`, normEmail).Scan(&u.ID, &u.Email, &u.Phone, &u.Name, &adminInt)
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
	tokenHash := hashResetToken(rawToken)
	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339Nano)
	expStr := now.Add(passwordResetTTL).Format(time.RFC3339Nano)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", auth.User{}, fmt.Errorf("begin password reset tx: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		DELETE FROM password_resets
		WHERE user_id = ? AND used_at = ''
	`, u.ID); err != nil {
		return "", auth.User{}, fmt.Errorf("clear prior password resets: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO password_resets (token_hash, user_id, expires_at, used_at, created_at)
		VALUES (?, ?, ?, '', ?)
	`, tokenHash, u.ID, expStr, nowStr); err != nil {
		return "", auth.User{}, fmt.Errorf("insert password reset: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return "", auth.User{}, fmt.Errorf("commit password reset tx: %w", err)
	}
	return rawToken, u, nil
}

// ValidatePasswordResetToken verifies that token exists, has not been used,
// and has not expired, returning the associated user on success.
func (s *SQLiteStore) ValidatePasswordResetToken(ctx context.Context, token string) (auth.User, error) {
	if strings.TrimSpace(token) == "" {
		return auth.User{}, ErrInvalidResetToken
	}

	var (
		u         auth.User
		adminInt  int
		expiresAt string
		usedAt    string
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.email, u.phone, u.name, u.is_admin, r.expires_at, r.used_at
		FROM password_resets r
		JOIN users u ON u.id = r.user_id
		WHERE r.token_hash = ?
	`, hashResetToken(token)).Scan(&u.ID, &u.Email, &u.Phone, &u.Name, &adminInt, &expiresAt, &usedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.User{}, ErrInvalidResetToken
	}
	if err != nil {
		return auth.User{}, fmt.Errorf("lookup password reset token: %w", err)
	}
	if usedAt != "" {
		return auth.User{}, ErrInvalidResetToken
	}
	exp, err := time.Parse(time.RFC3339Nano, expiresAt)
	if err != nil || time.Now().UTC().After(exp) {
		return auth.User{}, ErrInvalidResetToken
	}
	u.IsAdmin = adminInt != 0
	return u, nil
}

// CompletePasswordReset atomically validates token, updates the user's
// password hash, marks the token as used, and revokes all active sessions for
// that user so previously issued session cookies cannot persist after a reset.
func (s *SQLiteStore) CompletePasswordReset(ctx context.Context, token, newPassword string) error {
	if strings.TrimSpace(token) == "" {
		return ErrInvalidResetToken
	}
	hash, err := auth.HashPassword(newPassword)
	if err != nil {
		return err
	}

	tokenHash := hashResetToken(token)
	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339Nano)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin complete password reset tx: %w", err)
	}
	defer tx.Rollback()

	var (
		userID    string
		expiresAt string
		usedAt    string
	)
	err = tx.QueryRowContext(ctx, `
		SELECT user_id, expires_at, used_at
		FROM password_resets
		WHERE token_hash = ?
	`, tokenHash).Scan(&userID, &expiresAt, &usedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidResetToken
	}
	if err != nil {
		return fmt.Errorf("lookup reset token in tx: %w", err)
	}
	if usedAt != "" {
		return ErrInvalidResetToken
	}
	exp, err := time.Parse(time.RFC3339Nano, expiresAt)
	if err != nil || now.After(exp) {
		return ErrInvalidResetToken
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE users SET password_hash = ? WHERE id = ?
	`, hash, userID); err != nil {
		return fmt.Errorf("update user password: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE password_resets SET used_at = ? WHERE token_hash = ?
	`, nowStr, tokenHash); err != nil {
		return fmt.Errorf("mark reset token used: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		DELETE FROM sessions WHERE user_id = ?
	`, userID); err != nil {
		return fmt.Errorf("revoke user sessions: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit complete password reset tx: %w", err)
	}
	return nil
}
