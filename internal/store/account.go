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
