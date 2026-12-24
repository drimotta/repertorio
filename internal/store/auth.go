// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"software.drimotta.dev/repertorio/internal/auth"
	"software.drimotta.dev/repertorio/internal/song"
)

// ErrUnauthorized is returned when credentials or a session token are invalid.
var ErrUnauthorized = errors.New("unauthorized")

const sessionTTL = 7 * 24 * time.Hour

// CreateUser registers a new non-admin user with a UUIDv7 ID and PBKDF2 hash.
// Phone is optional.
func (s *SQLiteStore) CreateUser(ctx context.Context, email, phone, name, password string) (auth.User, error) {
	return s.createUser(ctx, email, phone, name, password, false)
}

// CreateAdminUser registers a new administrator user (is_admin=1).
func (s *SQLiteStore) CreateAdminUser(ctx context.Context, email, phone, name, password string) (auth.User, error) {
	return s.createUser(ctx, email, phone, name, password, true)
}

// createUser validates input, hashes the password, and inserts an active user row
// with matching created_at and updated_at timestamps.
func (s *SQLiteStore) createUser(ctx context.Context, email, phone, name, password string, isAdmin bool) (auth.User, error) {
	normEmail := strings.ToLower(strings.TrimSpace(email))
	normName := strings.TrimSpace(name)
	normPhone := strings.TrimSpace(phone)

	if normEmail == "" || !strings.Contains(normEmail, "@") {
		return auth.User{}, errors.New("invalid email")
	}
	if normName == "" {
		return auth.User{}, errors.New("name cannot be empty")
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		return auth.User{}, err
	}

	id, err := newID()
	if err != nil {
		return auth.User{}, err
	}
	now := unixNow()
	adminInt := 0
	if isAdmin {
		adminInt = 1
	}

	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO users (id, email, phone, name, password_hash, is_admin, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, id, normEmail, normPhone, normName, hash, adminInt, now, now); err != nil {
		return auth.User{}, fmt.Errorf("create user: %w", err)
	}

	return auth.User{
		ID:        id,
		Email:     normEmail,
		Phone:     normPhone,
		Name:      normName,
		IsAdmin:   isAdmin,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

// AuthenticateUser verifies an email/password pair against non-deleted users
// and returns the matching active user. An unknown email takes as long as a wrong
// password, so timing does not reveal who has an account.
func (s *SQLiteStore) AuthenticateUser(ctx context.Context, email, password string) (auth.User, error) {
	normEmail := strings.ToLower(strings.TrimSpace(email))
	var (
		u        auth.User
		hash     string
		adminInt int
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT id, email, phone, name, is_admin, locale, password_hash, created_at, updated_at
		FROM users
		WHERE email = ? AND deleted_at IS NULL
	`, normEmail).Scan(&u.ID, &u.Email, &u.Phone, &u.Name, &adminInt, &u.Locale, &hash, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		auth.SpendVerification(password)
		return auth.User{}, ErrUnauthorized
	}
	if err != nil {
		return auth.User{}, fmt.Errorf("lookup user: %w", err)
	}
	if !auth.VerifyPassword(password, hash) {
		return auth.User{}, ErrUnauthorized
	}
	u.IsAdmin = adminInt != 0
	return u, nil
}

// CreateSession creates a new session for userID, computing expires_at directly
// from created_at + sessionTTL. The token is only returned here: the database
// keeps its hash.
func (s *SQLiteStore) CreateSession(ctx context.Context, userID string) (string, error) {
	token, err := auth.NewSessionToken()
	if err != nil {
		return "", err
	}
	createdAt := time.Now()
	expiresAt := createdAt.Add(sessionTTL)
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (token_hash, user_id, created_at, expires_at)
		VALUES (?, ?, ?, ?)
	`, hashToken(token), userID, createdAt.Unix(), expiresAt.Unix()); err != nil {
		return "", fmt.Errorf("create session: %w", err)
	}
	return token, nil
}

// GetUserBySession resolves a valid, non-expired session token to its active
// (non-deleted) user.
func (s *SQLiteStore) GetUserBySession(ctx context.Context, token string) (auth.User, error) {
	if strings.TrimSpace(token) == "" {
		return auth.User{}, ErrUnauthorized
	}
	var (
		u         auth.User
		adminInt  int
		expiresAt int64
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.email, u.phone, u.name, u.is_admin, u.locale, u.created_at, u.updated_at, s.expires_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND u.deleted_at IS NULL
	`, hashToken(token)).Scan(&u.ID, &u.Email, &u.Phone, &u.Name, &adminInt, &u.Locale, &u.CreatedAt, &u.UpdatedAt, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.User{}, ErrUnauthorized
	}
	if err != nil {
		return auth.User{}, fmt.Errorf("lookup session: %w", err)
	}
	u.IsAdmin = adminInt != 0
	if unixExpired(expiresAt) {
		_ = s.DeleteSession(ctx, token)
		return auth.User{}, ErrUnauthorized
	}
	return u, nil
}

// DeleteSession invalidates a session token.
func (s *SQLiteStore) DeleteSession(ctx context.Context, token string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashToken(token)); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// GetSessionBand returns the current_band_id stored on a session token when the
// referenced band is still active, or empty string if unset or soft-deleted.
func (s *SQLiteStore) GetSessionBand(ctx context.Context, token string) (string, error) {
	if strings.TrimSpace(token) == "" {
		return "", nil
	}
	var bandID sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT CASE WHEN b.deleted_at IS NULL THEN s.current_band_id ELSE NULL END
		FROM sessions s
		LEFT JOIN bands b ON b.id = s.current_band_id
		WHERE s.token_hash = ?
	`, hashToken(token)).Scan(&bandID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get session band: %w", err)
	}
	if bandID.Valid {
		return bandID.String, nil
	}
	return "", nil
}

// SetSessionBand persists the active band ID on the given session token.
func (s *SQLiteStore) SetSessionBand(ctx context.Context, token, bandID string) error {
	if strings.TrimSpace(token) == "" {
		return ErrUnauthorized
	}
	var arg any
	if strings.TrimSpace(bandID) != "" {
		arg = strings.TrimSpace(bandID)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE sessions SET current_band_id = ? WHERE token_hash = ?`, arg, hashToken(token)); err != nil {
		return fmt.Errorf("set session band: %w", err)
	}
	return nil
}

// CreateBand creates a new band with a UUIDv7 ID and adds creatorUserID as owner.
func (s *SQLiteStore) CreateBand(ctx context.Context, creatorUserID, name string) (auth.Band, error) {
	normName := strings.TrimSpace(name)
	if normName == "" {
		return auth.Band{}, &song.ValidationError{Field: "name", Key: "band.name_required", Message: "O nome da banda não pode ficar vazio."}
	}

	id, err := newID()
	if err != nil {
		return auth.Band{}, err
	}
	now := unixNow()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return auth.Band{}, fmt.Errorf("begin create band tx: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO bands (id, name, created_at, updated_at)
		VALUES (?, ?, ?, ?)
	`, id, normName, now, now); err != nil {
		return auth.Band{}, fmt.Errorf("insert band: %w", err)
	}

	memberID, err := newID()
	if err != nil {
		return auth.Band{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO band_members (id, user_id, band_id, role, created_at, updated_at)
		VALUES (?, ?, ?, 'owner', ?, ?)
	`, memberID, creatorUserID, id, now, now); err != nil {
		return auth.Band{}, fmt.Errorf("add band owner: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return auth.Band{}, fmt.Errorf("commit create band tx: %w", err)
	}

	return auth.Band{
		ID:        id,
		Name:      normName,
		Role:      "owner",
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

// ListBandsForUser returns every non-deleted band that an active userID belongs
// to via an active membership.
func (s *SQLiteStore) ListBandsForUser(ctx context.Context, userID string) ([]auth.Band, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT b.id, b.name, m.role, b.created_at, b.updated_at
		FROM bands b
		JOIN band_members m ON m.band_id = b.id
		JOIN users u ON u.id = m.user_id
		WHERE m.user_id = ?
		  AND b.deleted_at IS NULL
		  AND m.deleted_at IS NULL
		  AND u.deleted_at IS NULL
		ORDER BY b.created_at ASC, b.id ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list bands: %w", err)
	}
	defer rows.Close()

	out := make([]auth.Band, 0)
	for rows.Next() {
		var b auth.Band
		if err := rows.Scan(&b.ID, &b.Name, &b.Role, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan band: %w", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// AddBandMemberByEmail attaches an existing active user (found by email) to an
// active bandID, starting a new membership if an earlier one ended.
func (s *SQLiteStore) AddBandMemberByEmail(ctx context.Context, bandID, email, role string) error {
	normEmail := strings.ToLower(strings.TrimSpace(email))
	if role != "owner" && role != "member" {
		role = "member"
	}
	if err := s.requireActiveBand(ctx, bandID); err != nil {
		return err
	}

	var userID string
	err := s.db.QueryRowContext(ctx, `
		SELECT id FROM users WHERE email = ? AND deleted_at IS NULL
	`, normEmail).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("find user by email: %w", err)
	}

	memberID, err := newID()
	if err != nil {
		return err
	}
	now := unixNow()
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO band_members (id, user_id, band_id, role, created_at, updated_at, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?, NULL)
		ON CONFLICT(user_id, band_id) WHERE deleted_at IS NULL DO UPDATE SET
			role = excluded.role,
			updated_at = excluded.updated_at
	`, memberID, userID, bandID, role, now, now); err != nil {
		return fmt.Errorf("add band member: %w", err)
	}
	return nil
}

// IsUserInBand reports whether an active userID holds an active membership in
// an active bandID.
func (s *SQLiteStore) IsUserInBand(ctx context.Context, userID, bandID string) (bool, error) {
	var exists int
	err := s.db.QueryRowContext(ctx, `
		SELECT 1
		FROM band_members m
		JOIN bands b ON b.id = m.band_id
		JOIN users u ON u.id = m.user_id
		WHERE m.user_id = ? AND m.band_id = ?
		  AND m.deleted_at IS NULL
		  AND b.deleted_at IS NULL
		  AND u.deleted_at IS NULL
	`, userID, bandID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check band membership: %w", err)
	}
	return true, nil
}
