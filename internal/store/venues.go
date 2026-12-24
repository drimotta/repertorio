// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
	"fmt"

	"software.drimotta.dev/repertorio/internal/project"
)

// ListVenues returns the active venues of bandID ordered by name.
func (s *SQLiteStore) ListVenues(ctx context.Context, bandID string) ([]project.Venue, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, band_id, name, address, city
		FROM venues
		WHERE band_id = ? AND deleted_at IS NULL
		ORDER BY name COLLATE NOCASE, id
	`, bandID)
	if err != nil {
		return nil, fmt.Errorf("list venues: %w", err)
	}
	defer rows.Close()

	out := make([]project.Venue, 0)
	for rows.Next() {
		var v project.Venue
		if err := rows.Scan(&v.ID, &v.BandID, &v.Name, &v.Address, &v.City); err != nil {
			return nil, fmt.Errorf("scan venue: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// CreateVenue validates and saves a new venue for bandID.
func (s *SQLiteStore) CreateVenue(ctx context.Context, bandID string, raw project.VenueInput) (project.Venue, error) {
	in, err := project.NormalizeVenue(raw)
	if err != nil {
		return project.Venue{}, err
	}
	id, err := newID()
	if err != nil {
		return project.Venue{}, err
	}
	now := unixNow()
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO venues (id, band_id, name, address, city, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, id, bandID, in.Name, in.Address, in.City, now, now); err != nil {
		return project.Venue{}, fmt.Errorf("insert venue: %w", err)
	}
	return venueFrom(id, bandID, in), nil
}

// UpdateVenue changes a venue of bandID. Every rehearsal and show held there,
// past ones included, shows the new details.
func (s *SQLiteStore) UpdateVenue(ctx context.Context, bandID, id string, raw project.VenueInput) (project.Venue, error) {
	in, err := project.NormalizeVenue(raw)
	if err != nil {
		return project.Venue{}, err
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE venues SET name = ?, address = ?, city = ?, updated_at = ?
		WHERE id = ? AND band_id = ? AND deleted_at IS NULL
	`, in.Name, in.Address, in.City, unixNow(), id, bandID)
	if err := requireAffected(res, err, "update venue"); err != nil {
		return project.Venue{}, err
	}
	return venueFrom(id, bandID, in), nil
}

// DeleteVenue soft-deletes a venue of bandID, taking it off the list of places
// to pick. Rehearsals and shows already held there keep showing it.
func (s *SQLiteStore) DeleteVenue(ctx context.Context, bandID, id string) error {
	now := unixNow()
	res, err := s.db.ExecContext(ctx, `
		UPDATE venues SET deleted_at = ?, updated_at = ?
		WHERE id = ? AND band_id = ? AND deleted_at IS NULL
	`, now, now, id, bandID)
	return requireAffected(res, err, "delete venue")
}

func venueFrom(id, bandID string, in project.VenueInput) project.Venue {
	return project.Venue{ID: id, BandID: bandID, Name: in.Name, Address: in.Address, City: in.City}
}

// requireAffected turns the result of a write into an error: the wrapped
// failure, or ErrNotFound when no row matched. action describes the write.
func requireAffected(res sql.Result, err error, action string) error {
	if err != nil {
		return fmt.Errorf("%s: %w", action, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("%s rows affected: %w", action, err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
