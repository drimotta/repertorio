// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"

	"software.drimotta.dev/repertorio/internal/auth"
	"software.drimotta.dev/repertorio/internal/song"
)

var (
	// ErrInviteNotFound is returned when an invite token does not exist (or its
	// target band has been soft-deleted).
	ErrInviteNotFound = errors.New("invite not found")
	// ErrInviteExpired is returned when an invite token has passed its expiration time.
	ErrInviteExpired = errors.New("invite expired")
	// ErrInviteUsed is returned when an invite token has already been redeemed.
	ErrInviteUsed = errors.New("invite already used")
	// ErrPasswordMismatch is returned when password confirmation does not match password.
	ErrPasswordMismatch = errors.New("password confirmation does not match")
	// ErrBandNameRequired is returned when a non-solo user signs up without a band name.
	ErrBandNameRequired = errors.New("band name is required")
	// ErrInvalidPhone is returned when a provided phone number fails E.164 format validation.
	ErrInvalidPhone = errors.New("invalid phone number")
	// ErrInviteUnbound is returned when an existing user tries to join a band using an unbound invite.
	ErrInviteUnbound = errors.New("invite is not bound to a band")
	// ErrAlreadyBandMember is returned when a user redeems an invite for a band they already belong to.
	ErrAlreadyBandMember = errors.New("user is already a member of this band")
)

var (
	phoneCleanRE = regexp.MustCompile(`[\s()-]+`)
	phoneValidRE = regexp.MustCompile(`^\+?[1-9]\d{6,14}$`)
)

func normalizeAndValidatePhone(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	cleaned := phoneCleanRE.ReplaceAllString(trimmed, "")
	if !phoneValidRE.MatchString(cleaned) {
		return "", ErrInvalidPhone
	}
	return cleaned, nil
}

const (
	defaultInviteTTL  = 7 * 24 * time.Hour
	inviteTokenLength = 6
	inviteAlphabet    = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
)

// newInviteToken generates a cryptographically random 6-character alphanumeric token.
func newInviteToken() (string, error) {
	buf := make([]byte, inviteTokenLength)
	max := big.NewInt(int64(len(inviteAlphabet)))
	for i := range buf {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", fmt.Errorf("generate invite token: %w", err)
		}
		buf[i] = inviteAlphabet[n.Int64()]
	}
	return string(buf), nil
}

// Invite represents an invite-only registration link, optionally tied to an existing band.
// Timestamps are unix seconds; UsedAt is 0 until the invite is redeemed.
type Invite struct {
	Token     string `json:"token"`
	BandID    string `json:"bandId,omitempty"`
	BandName  string `json:"bandName,omitempty"`
	Email     string `json:"email,omitempty"`
	CreatedBy string `json:"createdBy,omitempty"`
	ExpiresAt int64  `json:"expiresAt"`
	UsedAt    int64  `json:"usedAt,omitempty"`
	CreatedAt int64  `json:"createdAt"`
}

// AcceptInviteInput carries the validated form fields submitted when redeeming an invite.
type AcceptInviteInput struct {
	Token           string
	Name            string
	Email           string
	Phone           string
	Password        string
	PasswordConfirm string
	BandName        string
	SoloArtist      bool
	StageName       string
	Instrument      string
}

// CreateInvite creates a new persisted invite token. If bandID is empty, the invite
// is unbound and the registering user will create a new band or solo artist profile.
func (s *SQLiteStore) CreateInvite(ctx context.Context, bandID, email string, ttl time.Duration) (Invite, error) {
	return s.CreateInviteBy(ctx, bandID, email, "", ttl)
}

// CreateInviteBy creates a new persisted invite token, computing expires_at from
// created_at + ttl and recording createdBy (optional user ID).
func (s *SQLiteStore) CreateInviteBy(ctx context.Context, bandID, email, createdBy string, ttl time.Duration) (Invite, error) {
	if ttl <= 0 {
		ttl = defaultInviteTTL
	}
	normBand := strings.TrimSpace(bandID)
	if normBand != "" {
		if err := s.requireActiveBand(ctx, normBand); err != nil {
			return Invite{}, err
		}
	}

	token, err := newInviteToken()
	if err != nil {
		return Invite{}, err
	}
	createdAt := time.Now()
	expiresAt := createdAt.Add(ttl)
	normEmail := strings.ToLower(strings.TrimSpace(email))
	normCreator := strings.TrimSpace(createdBy)

	var bandArg any
	if normBand != "" {
		bandArg = normBand
	}
	var creatorArg any
	if normCreator != "" {
		creatorArg = normCreator
	}

	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO invites (token, band_id, email, created_by, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, token, bandArg, normEmail, creatorArg, createdAt.Unix(), expiresAt.Unix()); err != nil {
		return Invite{}, fmt.Errorf("create invite: %w", err)
	}

	return s.GetInvite(ctx, token)
}

// GetInvite loads an invite by token and validates that it has not been used,
// has not expired, and (if bound to a band) targets a non-deleted band.
func (s *SQLiteStore) GetInvite(ctx context.Context, token string) (Invite, error) {
	normToken := strings.TrimSpace(token)
	if normToken == "" {
		return Invite{}, ErrInviteNotFound
	}

	var (
		inv           Invite
		bandID        sql.NullString
		bandName      sql.NullString
		bandDeletedAt sql.NullInt64
		usedAt        sql.NullInt64
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT i.token, i.band_id, b.name, b.deleted_at, i.email, i.expires_at, i.used_at, i.created_at
		FROM invites i
		LEFT JOIN bands b ON b.id = i.band_id
		WHERE i.token = ?
	`, normToken).Scan(&inv.Token, &bandID, &bandName, &bandDeletedAt, &inv.Email, &inv.ExpiresAt, &usedAt, &inv.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Invite{}, ErrInviteNotFound
	}
	if err != nil {
		return Invite{}, fmt.Errorf("lookup invite: %w", err)
	}

	// Hide invites tied to a soft-deleted band on public sign-up pages.
	if bandID.Valid && strings.TrimSpace(bandID.String) != "" {
		if !bandName.Valid || bandDeletedAt.Valid {
			return Invite{}, ErrInviteNotFound
		}
	}

	if usedAt.Valid {
		return Invite{}, ErrInviteUsed
	}
	if unixExpired(inv.ExpiresAt) {
		return Invite{}, ErrInviteExpired
	}
	if bandID.Valid {
		inv.BandID = bandID.String
	}
	if bandName.Valid {
		inv.BandName = bandName.String
	}
	return inv, nil
}

// AcceptInvite atomically redeems an invite, registers the user, ties them to the
// invited band or creates a new band (named after the user when SoloArtist is true),
// and marks the invite as used.
func (s *SQLiteStore) AcceptInvite(ctx context.Context, in AcceptInviteInput) (auth.User, auth.Band, error) {
	normName := strings.TrimSpace(in.Name)
	normEmail := strings.ToLower(strings.TrimSpace(in.Email))
	normPhone, err := normalizeAndValidatePhone(in.Phone)
	if err != nil {
		return auth.User{}, auth.Band{}, err
	}
	normBandName := strings.TrimSpace(in.BandName)

	if normName == "" {
		return auth.User{}, auth.Band{}, &song.ValidationError{Field: "name", Key: "signup.name_required", Message: "O nome não pode ficar vazio."}
	}
	if normEmail == "" || !strings.Contains(normEmail, "@") {
		return auth.User{}, auth.Band{}, &song.ValidationError{Field: "email", Key: "signup.email_invalid", Message: "E-mail inválido."}
	}
	if in.Password != in.PasswordConfirm {
		return auth.User{}, auth.Band{}, ErrPasswordMismatch
	}
	if err := auth.ValidatePassword(in.Password); err != nil {
		return auth.User{}, auth.Band{}, err
	}

	inv, err := s.GetInvite(ctx, in.Token)
	if err != nil {
		return auth.User{}, auth.Band{}, err
	}

	if inv.BandID == "" && !in.SoloArtist && normBandName == "" {
		return auth.User{}, auth.Band{}, ErrBandNameRequired
	}

	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		return auth.User{}, auth.Band{}, err
	}
	userID, err := newID()
	if err != nil {
		return auth.User{}, auth.Band{}, err
	}
	memberID, err := newID()
	if err != nil {
		return auth.User{}, auth.Band{}, err
	}
	now := unixNow()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return auth.User{}, auth.Band{}, fmt.Errorf("begin accept invite tx: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO users (id, email, phone, name, password_hash, is_admin, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 0, ?, ?)
	`, userID, normEmail, normPhone, normName, hash, now, now); err != nil {
		if isUniqueConstraintErr(err) {
			return auth.User{}, auth.Band{}, ErrConflict
		}
		return auth.User{}, auth.Band{}, fmt.Errorf("create user from invite: %w", err)
	}

	var band auth.Band
	normStage := strings.TrimSpace(in.StageName)
	normInst := strings.TrimSpace(in.Instrument)
	if inv.BandID != "" {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO band_members (id, user_id, band_id, role, stage_name, instrument, created_at, updated_at)
			VALUES (?, ?, ?, 'member', ?, ?, ?, ?)
		`, memberID, userID, inv.BandID, normStage, normInst, now, now); err != nil {
			return auth.User{}, auth.Band{}, fmt.Errorf("add invited user to band: %w", err)
		}
		band = auth.Band{ID: inv.BandID, Name: inv.BandName, Role: "member"}
	} else {
		bandID, err := newID()
		if err != nil {
			return auth.User{}, auth.Band{}, err
		}
		targetName := normBandName
		if in.SoloArtist {
			targetName = normName
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO bands (id, name, created_at, updated_at)
			VALUES (?, ?, ?, ?)
		`, bandID, targetName, now, now); err != nil {
			return auth.User{}, auth.Band{}, fmt.Errorf("create band from invite: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO band_members (id, user_id, band_id, role, stage_name, instrument, created_at, updated_at)
			VALUES (?, ?, ?, 'owner', ?, ?, ?, ?)
		`, memberID, userID, bandID, normStage, normInst, now, now); err != nil {
			return auth.User{}, auth.Band{}, fmt.Errorf("add owner to new band: %w", err)
		}
		band = auth.Band{ID: bandID, Name: targetName, Role: "owner", CreatedAt: now, UpdatedAt: now}
	}

	res, err := tx.ExecContext(ctx, `
		UPDATE invites SET used_at = ? WHERE token = ? AND used_at IS NULL
	`, now, inv.Token)
	if err != nil {
		return auth.User{}, auth.Band{}, fmt.Errorf("mark invite used: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return auth.User{}, auth.Band{}, ErrInviteUsed
	}

	if err := tx.Commit(); err != nil {
		return auth.User{}, auth.Band{}, fmt.Errorf("commit accept invite tx: %w", err)
	}

	return auth.User{
		ID:        userID,
		Email:     normEmail,
		Phone:     normPhone,
		Name:      normName,
		CreatedAt: now,
		UpdatedAt: now,
	}, band, nil
}

// ListPendingInvites returns all invites that have not been used, have not yet
// expired, and are not bound to a soft-deleted band.
func (s *SQLiteStore) ListPendingInvites(ctx context.Context) ([]Invite, error) {
	now := unixNow()
	// Invite tokens are random, so rowid breaks ties between same-second invites.
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.token, i.band_id, b.name, i.email, i.expires_at, i.created_at
		FROM invites i
		LEFT JOIN bands b ON b.id = i.band_id
		WHERE i.used_at IS NULL
		  AND i.expires_at > ?
		  AND (i.band_id IS NULL OR (b.id IS NOT NULL AND b.deleted_at IS NULL))
		ORDER BY i.created_at DESC, i.rowid DESC
	`, now)
	if err != nil {
		return nil, fmt.Errorf("list pending invites: %w", err)
	}
	defer rows.Close()

	out := make([]Invite, 0)
	for rows.Next() {
		var (
			inv      Invite
			bandID   sql.NullString
			bandName sql.NullString
		)
		if err := rows.Scan(&inv.Token, &bandID, &bandName, &inv.Email, &inv.ExpiresAt, &inv.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan invite: %w", err)
		}
		if bandID.Valid {
			inv.BandID = bandID.String
		}
		if bandName.Valid {
			inv.BandName = bandName.String
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

// ExpireInvite immediately invalidates a pending invite by setting its expires_at to now.
func (s *SQLiteStore) ExpireInvite(ctx context.Context, token string) error {
	now := unixNow()
	res, err := s.db.ExecContext(ctx, `
		UPDATE invites SET expires_at = ? WHERE token = ? AND used_at IS NULL
	`, now, strings.TrimSpace(token))
	if err != nil {
		return fmt.Errorf("expire invite: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return ErrInviteNotFound
	}
	return nil
}

// AcceptBandInviteForUser redeems a band-bound invite token on behalf of an
// already-registered user, adding them to the band with optional stage_name
// and instrument and marking the invite used inside a single transaction.
//
// Membership is checked before burning the token so an accidental click by an
// existing band mate leaves the invite usable for the intended recipient.
// Someone removed earlier gets a new membership, always as a regular member;
// the record of their previous one is left untouched.
func (s *SQLiteStore) AcceptBandInviteForUser(ctx context.Context, token, userID, stageName, instrument string) (auth.Band, error) {
	inv, err := s.GetInvite(ctx, token)
	if err != nil {
		return auth.Band{}, err
	}
	if inv.BandID == "" {
		return auth.Band{}, ErrInviteUnbound
	}

	inBand, err := s.IsUserInBand(ctx, userID, inv.BandID)
	if err != nil {
		return auth.Band{}, err
	}
	if inBand {
		return auth.Band{}, ErrAlreadyBandMember
	}

	memberID, err := newID()
	if err != nil {
		return auth.Band{}, err
	}
	now := unixNow()
	normStage := strings.TrimSpace(stageName)
	normInst := strings.TrimSpace(instrument)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return auth.Band{}, fmt.Errorf("begin accept band invite tx: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO band_members (id, user_id, band_id, role, stage_name, instrument, created_at, updated_at)
		VALUES (?, ?, ?, 'member', ?, ?, ?, ?)
	`, memberID, userID, inv.BandID, normStage, normInst, now, now); err != nil {
		if isUniqueConstraintErr(err) {
			return auth.Band{}, ErrAlreadyBandMember
		}
		return auth.Band{}, fmt.Errorf("insert band member from invite: %w", err)
	}

	res, err := tx.ExecContext(ctx, `
		UPDATE invites SET used_at = ? WHERE token = ? AND used_at IS NULL
	`, now, inv.Token)
	if err != nil {
		return auth.Band{}, fmt.Errorf("mark band invite used: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return auth.Band{}, ErrInviteUsed
	}

	if err := tx.Commit(); err != nil {
		return auth.Band{}, fmt.Errorf("commit accept band invite tx: %w", err)
	}
	return auth.Band{ID: inv.BandID, Name: inv.BandName, Role: "member"}, nil
}

// ListPendingBandInvites returns all unused, unexpired invite tokens scoped
// strictly to bandID so band owners can inspect or revoke open links without
// seeing invites belonging to other bands.
func (s *SQLiteStore) ListPendingBandInvites(ctx context.Context, bandID string) ([]Invite, error) {
	now := unixNow()
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.token, i.band_id, b.name, i.email, i.expires_at, i.created_at
		FROM invites i
		JOIN bands b ON b.id = i.band_id
		WHERE i.band_id = ? AND b.deleted_at IS NULL AND i.used_at IS NULL AND i.expires_at > ?
		ORDER BY i.created_at DESC
	`, strings.TrimSpace(bandID), now)
	if err != nil {
		return nil, fmt.Errorf("list pending band invites: %w", err)
	}
	defer rows.Close()

	out := make([]Invite, 0)
	for rows.Next() {
		var inv Invite
		if err := rows.Scan(&inv.Token, &inv.BandID, &inv.BandName, &inv.Email, &inv.ExpiresAt, &inv.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan band invite: %w", err)
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

// ExpireBandInvite immediately expires a pending invite token only if it
// belongs to bandID, preventing cross-band invite revocation.
func (s *SQLiteStore) ExpireBandInvite(ctx context.Context, bandID, token string) error {
	now := unixNow()
	res, err := s.db.ExecContext(ctx, `
		UPDATE invites
		SET expires_at = ?
		WHERE token = ? AND band_id = ? AND used_at IS NULL
	`, now, strings.TrimSpace(token), strings.TrimSpace(bandID))
	if err != nil {
		return fmt.Errorf("expire band invite: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return ErrInviteNotFound
	}
	return nil
}
