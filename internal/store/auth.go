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
	now := time.Now().UTC().Format(time.RFC3339Nano)
	adminInt := 0
	if isAdmin {
		adminInt = 1
	}

	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO users (id, email, phone, name, password_hash, is_admin, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, id, normEmail, normPhone, normName, hash, adminInt, now); err != nil {
		return auth.User{}, fmt.Errorf("create user: %w", err)
	}

	return auth.User{
		ID:      id,
		Email:   normEmail,
		Phone:   normPhone,
		Name:    normName,
		IsAdmin: isAdmin,
	}, nil
}

// AuthenticateUser verifies an email/password pair and returns the matching user.
func (s *SQLiteStore) AuthenticateUser(ctx context.Context, email, password string) (auth.User, error) {
	normEmail := strings.ToLower(strings.TrimSpace(email))
	var (
		u        auth.User
		hash     string
		adminInt int
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT id, email, phone, name, is_admin, password_hash
		FROM users
		WHERE email = ?
	`, normEmail).Scan(&u.ID, &u.Email, &u.Phone, &u.Name, &adminInt, &hash)
	if errors.Is(err, sql.ErrNoRows) {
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

// CreateSession creates a new persisted session token for userID.
func (s *SQLiteStore) CreateSession(ctx context.Context, userID string) (string, error) {
	token, err := auth.NewSessionToken()
	if err != nil {
		return "", err
	}
	expires := time.Now().UTC().Add(sessionTTL).Format(time.RFC3339Nano)
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (token, user_id, expires_at)
		VALUES (?, ?, ?)
	`, token, userID, expires); err != nil {
		return "", fmt.Errorf("create session: %w", err)
	}
	return token, nil
}

// GetUserBySession resolves a valid, non-expired session token to its user.
func (s *SQLiteStore) GetUserBySession(ctx context.Context, token string) (auth.User, error) {
	if strings.TrimSpace(token) == "" {
		return auth.User{}, ErrUnauthorized
	}
	var (
		u         auth.User
		adminInt  int
		expiresAt string
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.email, u.phone, u.name, u.is_admin, s.expires_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token = ?
	`, token).Scan(&u.ID, &u.Email, &u.Phone, &u.Name, &adminInt, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.User{}, ErrUnauthorized
	}
	if err != nil {
		return auth.User{}, fmt.Errorf("lookup session: %w", err)
	}
	u.IsAdmin = adminInt != 0
	exp, err := time.Parse(time.RFC3339Nano, expiresAt)
	if err != nil || time.Now().UTC().After(exp) {
		_ = s.DeleteSession(ctx, token)
		return auth.User{}, ErrUnauthorized
	}
	return u, nil
}

// DeleteSession invalidates a session token.
func (s *SQLiteStore) DeleteSession(ctx context.Context, token string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token = ?`, token); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// GetSessionBand returns the current_band_id stored on a session token, or empty string if unset.
func (s *SQLiteStore) GetSessionBand(ctx context.Context, token string) (string, error) {
	if strings.TrimSpace(token) == "" {
		return "", nil
	}
	var bandID sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT current_band_id FROM sessions WHERE token = ?`, token).Scan(&bandID)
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
	if _, err := s.db.ExecContext(ctx, `UPDATE sessions SET current_band_id = ? WHERE token = ?`, arg, token); err != nil {
		return fmt.Errorf("set session band: %w", err)
	}
	return nil
}

// CreateBand creates a new band with a UUIDv7 ID and adds creatorUserID as owner.
func (s *SQLiteStore) CreateBand(ctx context.Context, creatorUserID, name string) (auth.Band, error) {
	normName := strings.TrimSpace(name)
	if normName == "" {
		return auth.Band{}, errors.New("band name cannot be empty")
	}

	id, err := newID()
	if err != nil {
		return auth.Band{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return auth.Band{}, fmt.Errorf("begin create band tx: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO bands (id, name, created_at)
		VALUES (?, ?, ?)
	`, id, normName, now); err != nil {
		return auth.Band{}, fmt.Errorf("insert band: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO band_members (user_id, band_id, role)
		VALUES (?, ?, 'owner')
	`, creatorUserID, id); err != nil {
		return auth.Band{}, fmt.Errorf("add band owner: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return auth.Band{}, fmt.Errorf("commit create band tx: %w", err)
	}

	return auth.Band{ID: id, Name: normName, Role: "owner"}, nil
}

// ListBandsForUser returns every band that userID belongs to.
func (s *SQLiteStore) ListBandsForUser(ctx context.Context, userID string) ([]auth.Band, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT b.id, b.name, m.role
		FROM bands b
		JOIN band_members m ON m.band_id = b.id
		WHERE m.user_id = ?
		ORDER BY b.created_at ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list bands: %w", err)
	}
	defer rows.Close()

	out := make([]auth.Band, 0)
	for rows.Next() {
		var b auth.Band
		if err := rows.Scan(&b.ID, &b.Name, &b.Role); err != nil {
			return nil, fmt.Errorf("scan band: %w", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// AddBandMemberByEmail attaches an existing user (found by email) to bandID.
func (s *SQLiteStore) AddBandMemberByEmail(ctx context.Context, bandID, email, role string) error {
	normEmail := strings.ToLower(strings.TrimSpace(email))
	if role != "owner" && role != "member" {
		role = "member"
	}

	var userID string
	err := s.db.QueryRowContext(ctx, `SELECT id FROM users WHERE email = ?`, normEmail).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("find user by email: %w", err)
	}

	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO band_members (user_id, band_id, role)
		VALUES (?, ?, ?)
		ON CONFLICT(user_id, band_id) DO UPDATE SET role = excluded.role
	`, userID, bandID, role); err != nil {
		return fmt.Errorf("add band member: %w", err)
	}
	return nil
}

// IsUserInBand reports whether userID is a member of bandID.
func (s *SQLiteStore) IsUserInBand(ctx context.Context, userID, bandID string) (bool, error) {
	var exists int
	err := s.db.QueryRowContext(ctx, `
		SELECT 1 FROM band_members WHERE user_id = ? AND band_id = ?
	`, userID, bandID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check band membership: %w", err)
	}
	return true, nil
}
