// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"software.drimotta.dev/repertorio/internal/link"
)

// ListLinks returns the active links of songID, oldest first. Callers check
// access to the song beforehand.
func (s *SQLiteStore) ListLinks(ctx context.Context, songID string) ([]link.Link, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, song_id, category, name, url, drive_file_id, created_at
		FROM song_links
		WHERE song_id = ? AND deleted_at IS NULL
		ORDER BY created_at, id
	`, songID)
	if err != nil {
		return nil, fmt.Errorf("list links: %w", err)
	}
	defer rows.Close()

	out := make([]link.Link, 0)
	for rows.Next() {
		var l link.Link
		if err := rows.Scan(&l.ID, &l.SongID, &l.Category, &l.Name, &l.URL, &l.DriveFileID, &l.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan link: %w", err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// CreateLink validates raw and attaches it to an active song. Repeating a call
// that sets raw.ID returns the same link, even when both run at once, and brings
// it back if it was deleted in between.
func (s *SQLiteStore) CreateLink(ctx context.Context, songID string, raw link.Input) (link.Link, error) {
	in, err := link.Normalize(raw)
	if err != nil {
		return link.Link{}, err
	}
	if _, err := s.getByID(ctx, songID); err != nil {
		return link.Link{}, err
	}
	if in.ID == "" {
		if in.ID, err = newID(); err != nil {
			return link.Link{}, err
		}
	}
	now := unixNow()
	// The database settles simultaneous calls: checking first would let both in.
	// An empty creator is stored as NULL to satisfy the users foreign key.
	var l link.Link
	err = s.db.QueryRowContext(ctx, `
		INSERT INTO song_links (id, song_id, category, name, url, drive_file_id, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?)
		ON CONFLICT (id) DO UPDATE SET deleted_at = NULL, updated_at = excluded.updated_at
			WHERE song_links.song_id = excluded.song_id
		RETURNING id, song_id, category, name, url, drive_file_id, created_at
	`, in.ID, songID, in.Category, in.Name, in.URL, in.DriveFileID, in.CreatedBy, now, now).
		Scan(&l.ID, &l.SongID, &l.Category, &l.Name, &l.URL, &l.DriveFileID, &l.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return link.Link{}, ErrNotFound // The ID belongs to another song.
	}
	if err != nil {
		return link.Link{}, fmt.Errorf("insert link: %w", err)
	}
	return l, nil
}

// DeleteLink soft-deletes a link of songID. A file it points to stays in its
// owner's Google Drive.
func (s *SQLiteStore) DeleteLink(ctx context.Context, songID, id string) error {
	now := unixNow()
	res, err := s.db.ExecContext(ctx, `
		UPDATE song_links SET deleted_at = ?, updated_at = ?
		WHERE id = ? AND song_id = ? AND deleted_at IS NULL
	`, now, now, id, songID)
	return requireAffected(res, err, "delete link")
}
