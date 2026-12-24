// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"software.drimotta.dev/repertorio/internal/auth"
	"software.drimotta.dev/repertorio/internal/song"
)

// ErrInvalidEmailToken is returned when an email confirmation token is unknown,
// expired, superseded, already used, or belongs to a deleted user.
var ErrInvalidEmailToken = errors.New("invalid or expired email confirmation token")

// emailChangeTTL is longer than passwordResetTTL because the link only confirms
// an address; it does not give access to the account.
const emailChangeTTL = 24 * time.Hour

// querier is the part of *sql.DB and *sql.Tx needed to read one row, so a lookup
// can run on its own or inside a transaction.
type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// normalizeNewEmail returns address in the form accounts store it. Unlike
// sign-up, it needs a complete address, because a message is sent there.
func normalizeNewEmail(address string) (string, error) {
	norm := strings.ToLower(strings.TrimSpace(address))
	// ParseAddress also accepts "Name <a@b>", which is not a plain address.
	parsed, err := mail.ParseAddress(norm)
	if err != nil || parsed.Address != norm {
		return "", &song.ValidationError{Field: "email", Key: "signup.email_invalid", Message: "E-mail inválido."}
	}
	return norm, nil
}

// CreateEmailChange records that a user wants to move to newEmail, after
// checking their password, and returns the confirmation token together with the
// normalized address to send it to. It replaces any earlier pending change.
func (s *SQLiteStore) CreateEmailChange(ctx context.Context, userID, newEmail, password string) (token, address string, err error) {
	address, err = normalizeNewEmail(newEmail)
	if err != nil {
		return "", "", err
	}
	if err := s.checkPassword(ctx, userID, password); err != nil {
		return "", "", err
	}

	var ownerID string
	err = s.db.QueryRowContext(ctx, `
		SELECT id FROM users WHERE email = ? AND deleted_at IS NULL
	`, address).Scan(&ownerID)
	switch {
	case err == nil && ownerID == userID:
		return "", "", &song.ValidationError{Field: "email", Key: "settings.email_same", Message: "Este já é o seu e-mail."}
	case err == nil:
		return "", "", ErrConflict
	case !errors.Is(err, sql.ErrNoRows):
		return "", "", fmt.Errorf("look up new email: %w", err)
	}

	token, err = auth.NewSessionToken()
	if err != nil {
		return "", "", fmt.Errorf("generate email token: %w", err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", "", fmt.Errorf("begin email change tx: %w", err)
	}
	defer tx.Rollback()

	if err := cancelEmailChanges(ctx, tx, userID); err != nil {
		return "", "", err
	}
	createdAt := time.Now()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO email_changes (token_hash, user_id, new_email, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?)
	`, hashResetToken(token), userID, address, createdAt.Unix(), createdAt.Add(emailChangeTTL).Unix()); err != nil {
		return "", "", fmt.Errorf("insert email change: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", "", fmt.Errorf("commit email change tx: %w", err)
	}
	return token, address, nil
}

// GetEmailChange returns the address that a valid token would confirm, without
// using the token up.
func (s *SQLiteStore) GetEmailChange(ctx context.Context, token string) (string, error) {
	_, address, err := findEmailChange(ctx, s.db, token)
	return address, err
}

// ConfirmEmailChange makes the address behind token the user's email and returns
// it. It fails with ErrConflict when another account took the address meanwhile.
func (s *SQLiteStore) ConfirmEmailChange(ctx context.Context, token string) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin confirm email tx: %w", err)
	}
	defer tx.Rollback()

	userID, address, err := findEmailChange(ctx, tx, token)
	if err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE users SET email = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL
	`, address, unixNow(), userID); err != nil {
		if isUniqueConstraintErr(err) {
			return "", ErrConflict
		}
		return "", fmt.Errorf("update user email: %w", err)
	}
	if err := cancelEmailChanges(ctx, tx, userID); err != nil {
		return "", err
	}
	// Reset links already sent went to the old address, which may belong to
	// someone else by now.
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM password_resets WHERE user_id = ? AND used_at IS NULL
	`, userID); err != nil {
		return "", fmt.Errorf("cancel password resets: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit confirm email tx: %w", err)
	}
	return address, nil
}

// findEmailChange resolves a token to its user and new address.
func findEmailChange(ctx context.Context, q querier, token string) (userID, address string, err error) {
	var expiresAt int64
	err = q.QueryRowContext(ctx, `
		SELECT c.user_id, c.new_email, c.expires_at
		FROM email_changes c
		JOIN users u ON u.id = c.user_id
		WHERE c.token_hash = ? AND u.deleted_at IS NULL
	`, hashResetToken(token)).Scan(&userID, &address, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrInvalidEmailToken
	}
	if err != nil {
		return "", "", fmt.Errorf("look up email change: %w", err)
	}
	if unixExpired(expiresAt) {
		return "", "", ErrInvalidEmailToken
	}
	return userID, address, nil
}

// cancelEmailChanges drops the pending email change of a user. Setting a new
// password calls it too, so a change started with a stolen password dies with
// that password.
func cancelEmailChanges(ctx context.Context, tx *sql.Tx, userID string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM email_changes WHERE user_id = ?`, userID); err != nil {
		return fmt.Errorf("cancel email changes: %w", err)
	}
	return nil
}
