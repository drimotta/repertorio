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

// ErrLastOwner is returned when a role change or member removal would leave a
// band without at least one owner.
var ErrLastOwner = errors.New("band must retain at least one owner")

// BandMemberUpdateInput carries editable band_members fields for UpdateBandMember.
// When Role is empty, the member's existing role is preserved so non-owner
// self-edits can update StageName and Instrument without touching role state.
type BandMemberUpdateInput struct {
	StageName  string `json:"stageName"`
	Instrument string `json:"instrument"`
	Role       string `json:"role,omitempty"`
}

// GetBandMembership loads a single combined user + band_member record for
// (bandID, userID), returning ErrNotFound when the user does not belong to bandID.
func (s *SQLiteStore) GetBandMembership(ctx context.Context, bandID, userID string) (auth.Membership, error) {
	var m auth.Membership
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, bm.band_id, u.name, u.email, u.phone, bm.role, bm.stage_name, bm.instrument
		FROM band_members bm
		JOIN users u ON u.id = bm.user_id
		JOIN bands b ON b.id = bm.band_id
		WHERE bm.band_id = ? AND bm.user_id = ?
		  AND bm.deleted_at IS NULL AND u.deleted_at IS NULL AND b.deleted_at IS NULL
	`, bandID, userID).Scan(
		&m.UserID, &m.BandID, &m.Name, &m.Email, &m.Phone, &m.Role, &m.StageName, &m.Instrument,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.Membership{}, ErrNotFound
	}
	if err != nil {
		return auth.Membership{}, fmt.Errorf("get band membership: %w", err)
	}
	return m, nil
}

// ListBandMemberships returns every member of bandID enriched with their user
// contact details, stage name, instrument, and role, ordered with owners first.
func (s *SQLiteStore) ListBandMemberships(ctx context.Context, bandID string) ([]auth.Membership, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, bm.band_id, u.name, u.email, u.phone, bm.role, bm.stage_name, bm.instrument
		FROM band_members bm
		JOIN users u ON u.id = bm.user_id
		JOIN bands b ON b.id = bm.band_id
		WHERE bm.band_id = ?
		  AND bm.deleted_at IS NULL AND u.deleted_at IS NULL AND b.deleted_at IS NULL
		ORDER BY CASE bm.role WHEN 'owner' THEN 0 ELSE 1 END, u.name ASC
	`, bandID)
	if err != nil {
		return nil, fmt.Errorf("list band memberships: %w", err)
	}
	defer rows.Close()

	out := make([]auth.Membership, 0)
	for rows.Next() {
		var m auth.Membership
		if err := rows.Scan(
			&m.UserID, &m.BandID, &m.Name, &m.Email, &m.Phone, &m.Role, &m.StageName, &m.Instrument,
		); err != nil {
			return nil, fmt.Errorf("scan band membership: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// UpdateBandName renames an existing band after validating a non-empty name.
func (s *SQLiteStore) UpdateBandName(ctx context.Context, bandID, name string) (auth.Band, error) {
	normName := strings.TrimSpace(name)
	if normName == "" {
		return auth.Band{}, &song.ValidationError{Field: "name", Key: "band.name_required", Message: "O nome da banda não pode ficar vazio."}
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE bands SET name = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL
	`, normName, unixNow(), bandID)
	if err != nil {
		return auth.Band{}, fmt.Errorf("update band name: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return auth.Band{}, fmt.Errorf("update band name rows affected: %w", err)
	}
	if affected == 0 {
		return auth.Band{}, ErrNotFound
	}
	return auth.Band{ID: bandID, Name: normName}, nil
}

// UpdateBandMember updates stage_name, instrument, and optionally role for an
// existing band member while guaranteeing inside a transaction that the band
// never loses its last owner.
func (s *SQLiteStore) UpdateBandMember(ctx context.Context, bandID, userID string, in BandMemberUpdateInput) (auth.Membership, error) {
	normStage := strings.TrimSpace(in.StageName)
	normInst := strings.TrimSpace(in.Instrument)
	normRole := strings.TrimSpace(in.Role)
	if normRole != "" && normRole != "owner" && normRole != "member" {
		return auth.Membership{}, &song.ValidationError{Field: "role", Key: "band.invalid_role", Message: "Papel inválido."}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return auth.Membership{}, fmt.Errorf("begin update band member tx: %w", err)
	}
	defer tx.Rollback()

	var currentRole string
	err = tx.QueryRowContext(ctx, `
		SELECT role FROM band_members WHERE band_id = ? AND user_id = ? AND deleted_at IS NULL
	`, bandID, userID).Scan(&currentRole)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.Membership{}, ErrNotFound
	}
	if err != nil {
		return auth.Membership{}, fmt.Errorf("read current member role: %w", err)
	}

	targetRole := currentRole
	if normRole != "" {
		targetRole = normRole
	}

	// Prevent demoting the sole remaining owner so a band cannot become unmanageable.
	if currentRole == "owner" && targetRole != "owner" {
		var ownerCount int
		if err := tx.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM band_members WHERE band_id = ? AND role = 'owner' AND deleted_at IS NULL
		`, bandID).Scan(&ownerCount); err != nil {
			return auth.Membership{}, fmt.Errorf("count band owners: %w", err)
		}
		if ownerCount <= 1 {
			return auth.Membership{}, ErrLastOwner
		}
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE band_members
		SET stage_name = ?, instrument = ?, role = ?, updated_at = ?
		WHERE band_id = ? AND user_id = ? AND deleted_at IS NULL
	`, normStage, normInst, targetRole, unixNow(), bandID, userID); err != nil {
		return auth.Membership{}, fmt.Errorf("update band member: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return auth.Membership{}, fmt.Errorf("commit update band member tx: %w", err)
	}
	return s.GetBandMembership(ctx, bandID, userID)
}

// RemoveBandMember soft-deletes userID's membership in bandID inside a transaction,
// returning ErrLastOwner if userID is the band's only owner.
func (s *SQLiteStore) RemoveBandMember(ctx context.Context, bandID, userID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin remove band member tx: %w", err)
	}
	defer tx.Rollback()

	var currentRole string
	err = tx.QueryRowContext(ctx, `
		SELECT role FROM band_members WHERE band_id = ? AND user_id = ? AND deleted_at IS NULL
	`, bandID, userID).Scan(&currentRole)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("read member role before removal: %w", err)
	}

	if currentRole == "owner" {
		var ownerCount int
		if err := tx.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM band_members WHERE band_id = ? AND role = 'owner' AND deleted_at IS NULL
		`, bandID).Scan(&ownerCount); err != nil {
			return fmt.Errorf("count band owners: %w", err)
		}
		if ownerCount <= 1 {
			return ErrLastOwner
		}
	}

	now := unixNow()
	if _, err := tx.ExecContext(ctx, `
		UPDATE band_members SET deleted_at = ?, updated_at = ?
		WHERE band_id = ? AND user_id = ? AND deleted_at IS NULL
	`, now, now, bandID, userID); err != nil {
		return fmt.Errorf("soft-delete band member: %w", err)
	}
	return tx.Commit()
}
