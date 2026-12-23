// SPDX-License-Identifier: AGPL-3.0-or-later

// Package store implements SQL persistence for Repertório using Go's
// database/sql interface backed by pure-Go SQLite (modernc.org/sqlite).
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"

	"software.drimotta.dev/repertorio/internal/song"
)

// ErrNotFound is returned when a requested song ID does not exist in SQL.
var ErrNotFound = errors.New("song not found")

const schemaSQL = `
CREATE TABLE IF NOT EXISTS users (
	id TEXT PRIMARY KEY,
	email TEXT NOT NULL UNIQUE,
	phone TEXT NOT NULL DEFAULT '',
	name TEXT NOT NULL,
	password_hash TEXT NOT NULL,
	is_admin INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS bands (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS band_members (
	user_id TEXT NOT NULL,
	band_id TEXT NOT NULL,
	role TEXT NOT NULL DEFAULT 'member',
	PRIMARY KEY (user_id, band_id),
	FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
	FOREIGN KEY (band_id) REFERENCES bands(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS sessions (
	token TEXT PRIMARY KEY,
	user_id TEXT NOT NULL,
	expires_at TEXT NOT NULL,
	FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS songs (
	id TEXT PRIMARY KEY,
	band_id TEXT NOT NULL DEFAULT '',
	name TEXT NOT NULL,
	duration TEXT NOT NULL DEFAULT '',
	key_sig TEXT NOT NULL DEFAULT '',
	position INTEGER NOT NULL,
	created_at TEXT NOT NULL,
	is_cover INTEGER NOT NULL DEFAULT 0,
	cover_artist TEXT NOT NULL DEFAULT '',
	bpm TEXT NOT NULL DEFAULT '',
	tuning TEXT NOT NULL DEFAULT '',
	streaming_url TEXT NOT NULL DEFAULT '',
	lyrics TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	attachments_json TEXT NOT NULL DEFAULT '[]'
);
CREATE INDEX IF NOT EXISTS idx_songs_position ON songs(position);
`

// SQLiteStore wraps a database/sql handle configured for Repertório.
type SQLiteStore struct {
	db *sql.DB
}

// OpenSQLite opens (or creates) a SQLite database at path and applies the
// songs schema migration automatically.
func OpenSQLite(path string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// SQLite allows a single writer at a time; limiting the pool avoids
	// SQLITE_BUSY contention under concurrent HTTP requests.
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(schemaSQL); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate sqlite schema: %w", err)
	}
	if err := ensureColumnMigrations(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("apply column migrations: %w", err)
	}
	return &SQLiteStore{db: db}, nil
}

// ensureColumnMigrations adds newly introduced columns to pre-existing SQLite
// tables that were created with an earlier schema version.
func ensureColumnMigrations(db *sql.DB) error {
	migrations := []struct {
		table  string
		column string
		ddl    string
	}{
		{"users", "is_admin", `ALTER TABLE users ADD COLUMN is_admin INTEGER NOT NULL DEFAULT 0`},
		{"songs", "band_id", `ALTER TABLE songs ADD COLUMN band_id TEXT NOT NULL DEFAULT ''`},
		{"songs", "is_cover", `ALTER TABLE songs ADD COLUMN is_cover INTEGER NOT NULL DEFAULT 0`},
		{"songs", "cover_artist", `ALTER TABLE songs ADD COLUMN cover_artist TEXT NOT NULL DEFAULT ''`},
		{"songs", "bpm", `ALTER TABLE songs ADD COLUMN bpm TEXT NOT NULL DEFAULT ''`},
		{"songs", "tuning", `ALTER TABLE songs ADD COLUMN tuning TEXT NOT NULL DEFAULT ''`},
		{"songs", "streaming_url", `ALTER TABLE songs ADD COLUMN streaming_url TEXT NOT NULL DEFAULT ''`},
		{"songs", "lyrics", `ALTER TABLE songs ADD COLUMN lyrics TEXT NOT NULL DEFAULT ''`},
		{"songs", "notes", `ALTER TABLE songs ADD COLUMN notes TEXT NOT NULL DEFAULT ''`},
		{"songs", "attachments_json", `ALTER TABLE songs ADD COLUMN attachments_json TEXT NOT NULL DEFAULT '[]'`},
	}

	for _, m := range migrations {
		exists, err := columnExists(db, m.table, m.column)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		if _, err := db.Exec(m.ddl); err != nil {
			return fmt.Errorf("add %s.%s: %w", m.table, m.column, err)
		}
	}
	return nil
}

func columnExists(db *sql.DB, table, column string) (bool, error) {
	rows, err := db.Query(fmt.Sprintf(`PRAGMA table_info(%s)`, table))
	if err != nil {
		return false, fmt.Errorf("pragma table_info(%s): %w", table, err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			cid        int
			name       string
			colType    string
			notNull    int
			defaultVal sql.NullString
			pk         int
		)
		if err := rows.Scan(&cid, &name, &colType, &notNull, &defaultVal, &pk); err != nil {
			return false, fmt.Errorf("scan table_info(%s): %w", table, err)
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

// Close closes the underlying SQL database handle.
func (s *SQLiteStore) Close() error {
	return s.db.Close()
}

// DumpSchema returns the SQL DDL statements for all user tables and indexes
// in the SQLite database (suitable for writing to structure.sql).
func (s *SQLiteStore) DumpSchema(ctx context.Context) (string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT sql
		FROM sqlite_master
		WHERE sql IS NOT NULL
		  AND type IN ('table', 'index')
		  AND name NOT LIKE 'sqlite_%'
		ORDER BY CASE type WHEN 'table' THEN 0 ELSE 1 END, name ASC
	`)
	if err != nil {
		return "", fmt.Errorf("dump schema: %w", err)
	}
	defer rows.Close()

	var b strings.Builder
	for rows.Next() {
		var stmt string
		if err := rows.Scan(&stmt); err != nil {
			return "", fmt.Errorf("scan schema statement: %w", err)
		}
		b.WriteString(strings.TrimSpace(stmt))
		b.WriteString(";\n\n")
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("iterate schema: %w", err)
	}
	return b.String(), nil
}

// SeedIfEmpty populates the database with song.SeedSongs only when the table
// has zero rows, preserving user data across restarts.
func (s *SQLiteStore) SeedIfEmpty(ctx context.Context) error {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM songs`).Scan(&count); err != nil {
		return fmt.Errorf("count songs: %w", err)
	}
	if count > 0 {
		return nil
	}
	return s.ResetDemo(ctx)
}

// ResetDemo replaces all rows with song.SeedSongs inside a single transaction.
func (s *SQLiteStore) ResetDemo(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin reset tx: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM songs`); err != nil {
		return fmt.Errorf("clear songs: %w", err)
	}

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO songs (id, name, duration, key_sig, position, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return fmt.Errorf("prepare seed insert: %w", err)
	}
	defer stmt.Close()

	now := time.Now().UTC().Format(time.RFC3339Nano)
	for i, item := range song.SeedSongs {
		if _, err := stmt.ExecContext(ctx, item.ID, item.Name, item.Duration, item.Key, i, now); err != nil {
			return fmt.Errorf("insert seed song %s: %w", item.ID, err)
		}
	}
	return tx.Commit()
}

// List returns all songs ordered by their stored manual position.
func (s *SQLiteStore) List(ctx context.Context) ([]song.Song, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, duration, key_sig, position
		FROM songs
		ORDER BY position ASC, created_at ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list songs: %w", err)
	}
	defer rows.Close()

	out := make([]song.Song, 0)
	for rows.Next() {
		var item song.Song
		if err := rows.Scan(&item.ID, &item.Name, &item.Duration, &item.Key, &item.Position); err != nil {
			return nil, fmt.Errorf("scan song: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate songs: %w", err)
	}
	return out, nil
}

// Create validates and appends a new song at the end of the repertoire.
func (s *SQLiteStore) Create(ctx context.Context, raw song.CreateInput) (song.Song, error) {
	clean, err := song.ValidateCreateInput(raw)
	if err != nil {
		return song.Song{}, err
	}

	var maxPos int
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(position), -1) FROM songs`).Scan(&maxPos); err != nil {
		return song.Song{}, fmt.Errorf("read max position: %w", err)
	}

	id, err := newID()
	if err != nil {
		return song.Song{}, err
	}
	pos := maxPos + 1
	now := time.Now().UTC().Format(time.RFC3339Nano)

	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO songs (id, name, duration, key_sig, position, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, id, clean.Name, clean.Duration, clean.Key, pos, now); err != nil {
		return song.Song{}, fmt.Errorf("insert song: %w", err)
	}

	return song.Song{
		ID:       id,
		Name:     clean.Name,
		Duration: clean.Duration,
		Key:      clean.Key,
		Position: pos,
	}, nil
}

// UpdateField validates and updates a single column ("name", "duration", or "key")
// on an existing song row.
func (s *SQLiteStore) UpdateField(ctx context.Context, id, field, rawValue string) (song.Song, error) {
	var (
		col string
		val string
		err error
	)

	switch field {
	case "name":
		val = strings.TrimSpace(rawValue)
		if val == "" {
			return song.Song{}, &song.ValidationError{
				Field:   "name",
				Message: "O nome da música não pode ficar vazio.",
			}
		}
		col = "name"
	case "duration":
		val, err = song.NormalizeDuration(rawValue)
		if err != nil {
			return song.Song{}, err
		}
		col = "duration"
	case "key":
		val, err = song.NormalizeKey(rawValue)
		if err != nil {
			return song.Song{}, err
		}
		col = "key_sig"
	default:
		return song.Song{}, &song.ValidationError{
			Field:   field,
			Message: "Campo inválido.",
		}
	}

	res, err := s.db.ExecContext(ctx, fmt.Sprintf(`UPDATE songs SET %s = ? WHERE id = ?`, col), val, id)
	if err != nil {
		return song.Song{}, fmt.Errorf("update song %s: %w", field, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return song.Song{}, fmt.Errorf("rows affected: %w", err)
	}
	if affected == 0 {
		return song.Song{}, ErrNotFound
	}

	return s.getByID(ctx, id)
}

// GetDetails fetches the full song record including extended details and attachments.
func (s *SQLiteStore) GetDetails(ctx context.Context, id string) (song.Details, error) {
	var (
		d               song.Details
		isCoverInt      int
		attachmentsJSON string
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, duration, key_sig, position,
		       is_cover, cover_artist, bpm, tuning, streaming_url, lyrics, notes, attachments_json
		FROM songs
		WHERE id = ?
	`, id).Scan(
		&d.ID, &d.Name, &d.Duration, &d.Key, &d.Position,
		&isCoverInt, &d.CoverArtist, &d.BPM, &d.Tuning, &d.StreamingURL, &d.Lyrics, &d.Notes, &attachmentsJSON,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return song.Details{}, ErrNotFound
	}
	if err != nil {
		return song.Details{}, fmt.Errorf("get song details: %w", err)
	}
	d.IsCover = isCoverInt != 0
	d.Attachments = make([]song.Attachment, 0)
	if strings.TrimSpace(attachmentsJSON) != "" {
		_ = json.Unmarshal([]byte(attachmentsJSON), &d.Attachments)
	}
	return d, nil
}

// UpdateDetails validates and saves all extended details for a song.
func (s *SQLiteStore) UpdateDetails(ctx context.Context, id string, in song.Details) (song.Details, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return song.Details{}, &song.ValidationError{
			Field:   "name",
			Message: "O nome da música não pode ficar vazio.",
		}
	}
	dur, err := song.NormalizeDuration(in.Duration)
	if err != nil {
		return song.Details{}, err
	}
	key, err := song.NormalizeKey(in.Key)
	if err != nil {
		return song.Details{}, err
	}

	isCoverInt := 0
	coverArtist := ""
	if in.IsCover {
		isCoverInt = 1
		coverArtist = strings.TrimSpace(in.CoverArtist)
	}

	attachments := in.Attachments
	if attachments == nil {
		attachments = make([]song.Attachment, 0)
	}
	attBytes, err := json.Marshal(attachments)
	if err != nil {
		return song.Details{}, fmt.Errorf("marshal attachments: %w", err)
	}

	res, err := s.db.ExecContext(ctx, `
		UPDATE songs
		SET name = ?, duration = ?, key_sig = ?,
		    is_cover = ?, cover_artist = ?, bpm = ?, tuning = ?,
		    streaming_url = ?, lyrics = ?, notes = ?, attachments_json = ?
		WHERE id = ?
	`, name, dur, key,
		isCoverInt, coverArtist, strings.TrimSpace(in.BPM), strings.TrimSpace(in.Tuning),
		strings.TrimSpace(in.StreamingURL), in.Lyrics, in.Notes, string(attBytes), id)
	if err != nil {
		return song.Details{}, fmt.Errorf("update song details: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return song.Details{}, fmt.Errorf("rows affected: %w", err)
	}
	if affected == 0 {
		return song.Details{}, ErrNotFound
	}
	return s.GetDetails(ctx, id)
}

// Reorder updates the stored position column for every ID listed in orderedIDs
// inside a single transaction.
func (s *SQLiteStore) Reorder(ctx context.Context, orderedIDs []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin reorder tx: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `UPDATE songs SET position = ? WHERE id = ?`)
	if err != nil {
		return fmt.Errorf("prepare reorder update: %w", err)
	}
	defer stmt.Close()

	for i, id := range orderedIDs {
		if _, err := stmt.ExecContext(ctx, i, id); err != nil {
			return fmt.Errorf("reorder song %s: %w", id, err)
		}
	}
	return tx.Commit()
}

// Delete removes a song by ID and returns the removed record so the client
// can offer single-click undo via Restore.
func (s *SQLiteStore) Delete(ctx context.Context, id string) (song.Song, error) {
	item, err := s.getByID(ctx, id)
	if err != nil {
		return song.Song{}, err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM songs WHERE id = ?`, id); err != nil {
		return song.Song{}, fmt.Errorf("delete song: %w", err)
	}
	return item, nil
}

// Restore re-inserts a previously deleted song using its original ID and position.
func (s *SQLiteStore) Restore(ctx context.Context, item song.Song) error {
	clean, err := song.ValidateCreateInput(song.CreateInput{
		Name:     item.Name,
		Duration: item.Duration,
		Key:      item.Key,
	})
	if err != nil {
		return err
	}
	id := strings.TrimSpace(item.ID)
	if id == "" {
		id, err = newID()
		if err != nil {
			return err
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO songs (id, name, duration, key_sig, position, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, id, clean.Name, clean.Duration, clean.Key, item.Position, now); err != nil {
		return fmt.Errorf("restore song: %w", err)
	}
	return nil
}

// getByID fetches a single song record by primary key.
func (s *SQLiteStore) getByID(ctx context.Context, id string) (song.Song, error) {
	var item song.Song
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, duration, key_sig, position
		FROM songs
		WHERE id = ?
	`, id).Scan(&item.ID, &item.Name, &item.Duration, &item.Key, &item.Position)
	if errors.Is(err, sql.ErrNoRows) {
		return song.Song{}, ErrNotFound
	}
	if err != nil {
		return song.Song{}, fmt.Errorf("get song: %w", err)
	}
	return item, nil
}

// newID generates a time-ordered UUIDv7 identifier (RFC 9562).
func newID() (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("generate uuidv7: %w", err)
	}
	return id.String(), nil
}
