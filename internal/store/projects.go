// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"software.drimotta.dev/repertorio/internal/project"
	"software.drimotta.dev/repertorio/internal/song"
)

// selectProjects reads projects with their venue. Deleted venues are joined on
// purpose, so past shows still tell where they took place.
const selectProjects = `
	SELECT p.id, p.band_id, p.kind, p.name, COALESCE(p.starts_at, ''), COALESCE(p.tour_id, ''),
	       COALESCE(v.id, ''), COALESCE(v.name, ''), COALESCE(v.address, ''), COALESCE(v.city, '')
	FROM projects p
	LEFT JOIN venues v ON v.id = p.venue_id
	WHERE p.band_id = ? AND p.deleted_at IS NULL
`

// ListProjects returns the active projects of bandID: tours by name, then
// rehearsals and shows by date.
func (s *SQLiteStore) ListProjects(ctx context.Context, bandID string) ([]project.Project, error) {
	return s.loadProjects(ctx, bandID, selectProjects+`
		ORDER BY p.kind <> 'tour', p.starts_at, p.name COLLATE NOCASE, p.id
	`, bandID)
}

// GetProject returns one active project of bandID, or ErrNotFound.
func (s *SQLiteStore) GetProject(ctx context.Context, bandID, id string) (project.Project, error) {
	found, err := s.loadProjects(ctx, bandID, selectProjects+` AND p.id = ?`, bandID, id)
	if err != nil {
		return project.Project{}, err
	}
	if len(found) == 0 {
		return project.Project{}, ErrNotFound
	}
	return found[0], nil
}

// loadProjects runs a selectProjects query and adds the setlists.
//
// The two queries run one after the other because the pool has a single
// connection: querying setlists while project rows are open would deadlock.
func (s *SQLiteStore) loadProjects(ctx context.Context, bandID, query string, args ...any) ([]project.Project, error) {
	out, err := s.queryProjects(ctx, query, args...)
	if err != nil || len(out) == 0 {
		return out, err
	}
	return out, s.attachSetlists(ctx, bandID, out)
}

// queryProjects runs a selectProjects query and builds projects without setlists.
func (s *SQLiteStore) queryProjects(ctx context.Context, query string, args ...any) ([]project.Project, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query projects: %w", err)
	}
	defer rows.Close()

	out := make([]project.Project, 0)
	for rows.Next() {
		var (
			p project.Project
			v project.Venue
		)
		if err := rows.Scan(&p.ID, &p.BandID, &p.Kind, &p.Name, &p.StartsAt, &p.TourID,
			&v.ID, &v.Name, &v.Address, &v.City); err != nil {
			return nil, fmt.Errorf("scan project: %w", err)
		}
		if v.ID != "" {
			v.BandID = p.BandID
			p.Venue = &v
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate projects: %w", err)
	}
	return out, nil
}

// CreateProject validates and saves a rehearsal, show, or tour for bandID.
func (s *SQLiteStore) CreateProject(ctx context.Context, bandID string, raw project.Input) (project.Project, error) {
	in, err := project.NormalizeInput(raw)
	if err != nil {
		return project.Project{}, err
	}
	if err := s.checkProjectRefs(ctx, bandID, in, ""); err != nil {
		return project.Project{}, err
	}
	id, err := newID()
	if err != nil {
		return project.Project{}, err
	}
	now := unixNow()
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO projects (id, band_id, kind, name, starts_at, venue_id, tour_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), ?, ?)
	`, id, bandID, in.Kind, in.Name, in.StartsAt, in.VenueID, in.TourID, now, now); err != nil {
		return project.Project{}, fmt.Errorf("insert project: %w", err)
	}
	return s.GetProject(ctx, bandID, id)
}

// UpdateProject replaces the fields of a project of bandID. Its kind is fixed,
// because a tour's stops or a show's date would be left without an owner.
func (s *SQLiteStore) UpdateProject(ctx context.Context, bandID, id string, raw project.Input) (project.Project, error) {
	current, err := s.GetProject(ctx, bandID, id)
	if err != nil {
		return project.Project{}, err
	}
	in, err := project.NormalizeInput(raw)
	if err != nil {
		return project.Project{}, err
	}
	if in.Kind != current.Kind {
		return project.Project{}, &song.ValidationError{Field: "kind", Message: "O tipo do projeto não pode mudar."}
	}
	currentVenueID := ""
	if current.Venue != nil {
		currentVenueID = current.Venue.ID
	}
	if err := s.checkProjectRefs(ctx, bandID, in, currentVenueID); err != nil {
		return project.Project{}, err
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE projects
		SET name = ?, starts_at = NULLIF(?, ''), venue_id = NULLIF(?, ''), tour_id = NULLIF(?, ''), updated_at = ?
		WHERE id = ? AND band_id = ? AND deleted_at IS NULL
	`, in.Name, in.StartsAt, in.VenueID, in.TourID, unixNow(), id, bandID)
	if err := requireAffected(res, err, "update project"); err != nil {
		return project.Project{}, err
	}
	return s.GetProject(ctx, bandID, id)
}

// DeleteProject soft-deletes a project of bandID. The rehearsals and shows of a
// deleted tour stay on the band's schedule without a tour.
func (s *SQLiteStore) DeleteProject(ctx context.Context, bandID, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete project tx: %w", err)
	}
	defer tx.Rollback()

	now := unixNow()
	res, err := tx.ExecContext(ctx, `
		UPDATE projects SET deleted_at = ?, updated_at = ?
		WHERE id = ? AND band_id = ? AND deleted_at IS NULL
	`, now, now, id, bandID)
	if err := requireAffected(res, err, "delete project"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE projects SET tour_id = NULL, updated_at = ? WHERE tour_id = ?
	`, now, id); err != nil {
		return fmt.Errorf("detach tour stops: %w", err)
	}
	return tx.Commit()
}

// checkProjectRefs verifies that the venue and tour in in are active and belong
// to bandID, so an ID from another band is never linked. keepVenueID is the
// project's current venue, accepted even after it was deleted.
func (s *SQLiteStore) checkProjectRefs(ctx context.Context, bandID string, in project.Input, keepVenueID string) error {
	if in.VenueID != "" && in.VenueID != keepVenueID {
		if err := s.checkRef(ctx, "venueId", "Local não encontrado.", `
			SELECT 1 FROM venues WHERE id = ? AND band_id = ? AND deleted_at IS NULL
		`, in.VenueID, bandID); err != nil {
			return err
		}
	}
	if in.TourID != "" {
		return s.checkRef(ctx, "tourId", "Turnê não encontrada.", `
			SELECT 1 FROM projects WHERE id = ? AND band_id = ? AND kind = 'tour' AND deleted_at IS NULL
		`, in.TourID, bandID)
	}
	return nil
}

// checkRef returns a validation error on field when query finds no row.
func (s *SQLiteStore) checkRef(ctx context.Context, field, message, query string, args ...any) error {
	var one int
	err := s.db.QueryRowContext(ctx, query, args...).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return &song.ValidationError{Field: field, Message: message}
	}
	if err != nil {
		return fmt.Errorf("check %s: %w", field, err)
	}
	return nil
}
