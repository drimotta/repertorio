// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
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

// CreateLink validates raw and attaches it to an active song.
func (s *SQLiteStore) CreateLink(ctx context.Context, songID string, raw link.Input) (link.Link, error) {
	in, err := link.Normalize(raw)
	if err != nil {
		return link.Link{}, err
	}
	if _, err := s.getByID(ctx, songID); err != nil {
		return link.Link{}, err
	}
	id, err := newID()
	if err != nil {
		return link.Link{}, err
	}
	now := unixNow()
	// An empty creator is stored as NULL to satisfy the users foreign key.
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO song_links (id, song_id, category, name, url, drive_file_id, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?)
	`, id, songID, in.Category, in.Name, in.URL, in.DriveFileID, in.CreatedBy, now, now); err != nil {
		return link.Link{}, fmt.Errorf("insert link: %w", err)
	}
	return link.Link{
		ID:          id,
		SongID:      songID,
		Category:    link.Category(in.Category),
		Name:        in.Name,
		URL:         in.URL,
		DriveFileID: in.DriveFileID,
		CreatedAt:   now,
	}, nil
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
