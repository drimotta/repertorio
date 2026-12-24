// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"software.drimotta.dev/repertorio/internal/auth"
	"software.drimotta.dev/repertorio/internal/song"
)

// UpdateProfile changes the name and phone that users manage themselves and
// returns the updated user. An empty phone clears it. It applies the same rules
// as sign-up, so an account cannot be edited into a state sign-up would refuse.
func (s *SQLiteStore) UpdateProfile(ctx context.Context, userID, name, phone string) (auth.User, error) {
	normName := strings.TrimSpace(name)
	if normName == "" {
		return auth.User{}, &song.ValidationError{Field: "name", Key: "signup.name_required", Message: "O nome não pode ficar vazio."}
	}
	normPhone, err := normalizeAndValidatePhone(phone)
	if err != nil {
		return auth.User{}, err
	}

	var (
		u        auth.User
		adminInt int
	)
	err = s.db.QueryRowContext(ctx, `
		UPDATE users SET name = ?, phone = ?, updated_at = ?
		WHERE id = ? AND deleted_at IS NULL
		RETURNING id, email, phone, name, is_admin, locale, created_at, updated_at
	`, normName, normPhone, unixNow(), userID).
		Scan(&u.ID, &u.Email, &u.Phone, &u.Name, &adminInt, &u.Locale, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.User{}, ErrNotFound
	}
	if err != nil {
		return auth.User{}, fmt.Errorf("update profile: %w", err)
	}
	u.IsAdmin = adminInt != 0
	return u, nil
}

// SetUserLocale saves the default language of an active user. The caller checks
// that locale is one the application supports.
func (s *SQLiteStore) SetUserLocale(ctx context.Context, userID, locale string) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE users SET locale = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL
	`, locale, unixNow(), userID)
	if err != nil {
		return fmt.Errorf("set user locale: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return ErrNotFound
	}
	return nil
}

// ErrWrongPassword is returned when a signed-in user confirms a sensitive change
// with a password that is not theirs.
var ErrWrongPassword = errors.New("wrong current password")

// checkPassword confirms that password belongs to the active user userID. It
// guards changes that would let someone at an unlocked browser take over the
// account.
func (s *SQLiteStore) checkPassword(ctx context.Context, userID, password string) error {
	var hash string
	err := s.db.QueryRowContext(ctx, `
		SELECT password_hash FROM users WHERE id = ? AND deleted_at IS NULL
	`, userID).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("load password hash: %w", err)
	}
	if !auth.VerifyPassword(password, hash) {
		return ErrWrongPassword
	}
	return nil
}

// ChangePassword replaces the password of a signed-in user after checking the
// current one. It ends every session of that user except keepSession, the one
// making the change, and cancels password reset and email confirmation links
// sent earlier.
func (s *SQLiteStore) ChangePassword(ctx context.Context, userID, keepSession, current, next string) error {
	if err := auth.ValidatePassword(next); err != nil {
		return err
	}
	if err := s.checkPassword(ctx, userID, current); err != nil {
		return err
	}
	hash, err := auth.HashPassword(next)
	if err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin change password tx: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL
	`, hash, unixNow(), userID); err != nil {
		return fmt.Errorf("change password: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?
	`, userID, hashToken(keepSession)); err != nil {
		return fmt.Errorf("end other sessions: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM password_resets WHERE user_id = ? AND used_at IS NULL
	`, userID); err != nil {
		return fmt.Errorf("cancel password resets: %w", err)
	}
	if err := cancelEmailChanges(ctx, tx, userID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit change password tx: %w", err)
	}
	return nil
}
