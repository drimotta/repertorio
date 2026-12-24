// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"errors"
	"fmt"

	"software.drimotta.dev/repertorio/internal/project"
	"software.drimotta.dev/repertorio/internal/song"
)

// SetSetlist replaces the setlist of a project of bandID with songIDs, in that
// order. Each song must be in the band's repertoire and appear only once.
func (s *SQLiteStore) SetSetlist(ctx context.Context, bandID, projectID string, songIDs []string) (project.Project, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return project.Project{}, fmt.Errorf("begin setlist tx: %w", err)
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `
		UPDATE projects SET updated_at = ? WHERE id = ? AND band_id = ? AND deleted_at IS NULL
	`, unixNow(), projectID, bandID)
	if err := requireAffected(res, err, "touch project"); err != nil {
		return project.Project{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM setlist_songs WHERE project_id = ?`, projectID); err != nil {
		return project.Project{}, fmt.Errorf("clear setlist: %w", err)
	}
	seen := make(map[string]bool, len(songIDs))
	for i, songID := range songIDs {
		if seen[songID] {
			return project.Project{}, &song.ValidationError{Field: "songIds", Message: "Música repetida no setlist."}
		}
		seen[songID] = true
		// Selecting from songs inserts nothing for an ID outside the repertoire.
		res, err := tx.ExecContext(ctx, `
			INSERT INTO setlist_songs (project_id, song_id, position)
			SELECT ?, id, ? FROM songs WHERE id = ? AND band_id = ? AND deleted_at IS NULL
		`, projectID, i, songID, bandID)
		err = requireAffected(res, err, "insert setlist song")
		if errors.Is(err, ErrNotFound) {
			return project.Project{}, &song.ValidationError{Field: "songIds", Message: "Música fora do repertório da banda."}
		}
		if err != nil {
			return project.Project{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return project.Project{}, fmt.Errorf("commit setlist: %w", err)
	}
	return s.GetProject(ctx, bandID, projectID)
}

// attachSetlists fills in the setlist and summary of each project of bandID.
// Songs deleted from the repertoire are left out but keep their place, so
// undoing the deletion also restores them here.
func (s *SQLiteStore) attachSetlists(ctx context.Context, bandID string, projects []project.Project) error {
	rows, err := s.db.QueryContext(ctx, `
		SELECT ss.project_id, s.id, s.band_id, s.name, s.duration, s.key_sig, ss.position
		FROM setlist_songs ss
		JOIN projects p ON p.id = ss.project_id
		JOIN songs s ON s.id = ss.song_id
		WHERE p.band_id = ? AND p.deleted_at IS NULL AND s.deleted_at IS NULL
		ORDER BY ss.project_id, ss.position
	`, bandID)
	if err != nil {
		return fmt.Errorf("query setlists: %w", err)
	}
	defer rows.Close()

	byProject := make(map[string][]song.Song)
	for rows.Next() {
		var (
			projectID string
			item      song.Song
		)
		if err := rows.Scan(&projectID, &item.ID, &item.BandID, &item.Name, &item.Duration, &item.Key, &item.Position); err != nil {
			return fmt.Errorf("scan setlist song: %w", err)
		}
		byProject[projectID] = append(byProject[projectID], item)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate setlists: %w", err)
	}
	for i := range projects {
		// A non-nil slice keeps empty setlists as [] rather than null in JSON.
		projects[i].Setlist = append(make([]song.Song, 0), byProject[projects[i].ID]...)
		projects[i].Summary = song.ComputeSummary(projects[i].Setlist)
	}
	return nil
}
