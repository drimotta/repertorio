// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"

	"software.drimotta.dev/repertorio/internal/song"
	"software.drimotta.dev/repertorio/internal/store"
)

func newTestStore(t *testing.T) *store.SQLiteStore {
	t.Helper()
	s, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatalf("OpenSQLite(:memory:) failed: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestSQLiteStore_CRUDAndReorder(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newTestStore(t)

	// Seed demo data.
	if err := s.SeedIfEmpty(ctx); err != nil {
		t.Fatalf("SeedIfEmpty failed: %v", err)
	}
	list, err := s.List(ctx)
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(list) != len(song.SeedSongs) {
		t.Fatalf("got %d seeded songs, want %d", len(list), len(song.SeedSongs))
	}

	// Create a new song scoped to the seeded demo band.
	created, err := s.Create(ctx, song.CreateInput{
		BandID:   store.DefaultSeedBandID,
		Name:     "Pais e Filhos",
		Duration: "5:08",
		Key:      "f#m",
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if created.Duration != "05:08" || created.Key != "F#m" {
		t.Fatalf("unexpected normalized song: %+v", created)
	}

	// Update field.
	updated, err := s.UpdateField(ctx, created.ID, "key", "em")
	if err != nil {
		t.Fatalf("UpdateField failed: %v", err)
	}
	if updated.Key != "Em" {
		t.Fatalf("got key %q, want %q", updated.Key, "Em")
	}

	// Reorder: move newly created song to the front.
	list, err = s.List(ctx)
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	orderedIDs := make([]string, 0, len(list))
	orderedIDs = append(orderedIDs, created.ID)
	for _, item := range list {
		if item.ID != created.ID {
			orderedIDs = append(orderedIDs, item.ID)
		}
	}
	if err := s.Reorder(ctx, orderedIDs); err != nil {
		t.Fatalf("Reorder failed: %v", err)
	}
	list, err = s.List(ctx)
	if err != nil {
		t.Fatalf("List after reorder failed: %v", err)
	}
	if list[0].ID != created.ID {
		t.Fatalf("expected %s at position 0, got %s", created.ID, list[0].ID)
	}

	// Delete.
	removed, err := s.Delete(ctx, created.ID)
	if err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if removed.ID != created.ID {
		t.Fatalf("deleted wrong song: %+v", removed)
	}

	// Restore.
	if err := s.Restore(ctx, removed); err != nil {
		t.Fatalf("Restore failed: %v", err)
	}
	list, err = s.List(ctx)
	if err != nil {
		t.Fatalf("List after restore failed: %v", err)
	}
	if len(list) != len(song.SeedSongs)+1 {
		t.Fatalf("got %d songs after restore, want %d", len(list), len(song.SeedSongs)+1)
	}

	// ResetDemo.
	if err := s.ResetDemo(ctx); err != nil {
		t.Fatalf("ResetDemo failed: %v", err)
	}
	list, err = s.List(ctx)
	if err != nil {
		t.Fatalf("List after ResetDemo failed: %v", err)
	}
	if len(list) != len(song.SeedSongs) {
		t.Fatalf("got %d songs after ResetDemo, want %d", len(list), len(song.SeedSongs))
	}
}

func TestSQLiteStore_Details(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newTestStore(t)

	band, err := s.AdminCreateBand(ctx, "Banda Detalhes", "")
	if err != nil {
		t.Fatalf("AdminCreateBand failed: %v", err)
	}

	created, err := s.Create(ctx, song.CreateInput{BandID: band.ID, Name: "Cerveja", Duration: "03:30", Key: "G"})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	updated, err := s.UpdateDetails(ctx, created.ID, song.Details{
		Song:         song.Song{Name: "Cerveja", Duration: "3:45", Key: "f#m"},
		IsCover:      true,
		CoverArtist:  "Leandro & Leonardo",
		BPM:          "118",
		Tuning:       "Drop F#",
		StreamingURL: "https://open.spotify.com/track/example",
		Lyrics:       "Letra de exemplo...",
		Notes:        "Entrar com violão",
		Attachments: []song.Attachment{
			{ID: "att-1", Category: "tab/partitura", Name: "Cerveja.pdf", URL: "https://drive.google.com/file/1"},
		},
	})
	if err != nil {
		t.Fatalf("UpdateDetails failed: %v", err)
	}
	if !updated.IsCover || updated.CoverArtist != "Leandro & Leonardo" {
		t.Fatalf("unexpected cover fields: %+v", updated)
	}
	if updated.Duration != "03:45" || updated.Key != "F#m" || updated.BPM != "118" || updated.Tuning != "Drop F#" {
		t.Fatalf("unexpected metadata fields: %+v", updated)
	}
	if len(updated.Attachments) != 1 || updated.Attachments[0].Category != "tab/partitura" {
		t.Fatalf("unexpected attachments: %+v", updated.Attachments)
	}

	fetched, err := s.GetDetails(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetDetails failed: %v", err)
	}
	if fetched.Lyrics != "Letra de exemplo..." || fetched.Notes != "Entrar com violão" {
		t.Fatalf("unexpected fetched text fields: %+v", fetched)
	}
}

func TestSQLiteStore_CreateUsesUUIDv7(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newTestStore(t)

	band, err := s.AdminCreateBand(ctx, "Banda UUID", "")
	if err != nil {
		t.Fatalf("AdminCreateBand failed: %v", err)
	}

	created, err := s.Create(ctx, song.CreateInput{BandID: band.ID, Name: "UUIDv7 Song", Duration: "02:30", Key: "C"})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	parsed, err := uuid.Parse(created.ID)
	if err != nil {
		t.Fatalf("expected valid UUID, got %q: %v", created.ID, err)
	}
	if parsed.Version() != 7 {
		t.Fatalf("expected UUID version 7, got version %d (%q)", parsed.Version(), created.ID)
	}
}

func TestSQLiteStore_MigrationWipesOrphanedSongsAndEnforcesFK(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "legacy.db")

	// Simulate an existing DB at schema version 2 containing orphaned songs
	// alongside a valid band-scoped song.
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	setupSQL := `
		CREATE TABLE schema_migrations (version uint64, dirty bool);
		INSERT INTO schema_migrations (version, dirty) VALUES (2, 0);
		CREATE TABLE users (
			id TEXT PRIMARY KEY,
			email TEXT NOT NULL UNIQUE,
			phone TEXT NOT NULL DEFAULT '',
			name TEXT NOT NULL,
			password_hash TEXT NOT NULL,
			created_at TEXT NOT NULL,
			is_admin INTEGER NOT NULL DEFAULT 0
		);
		CREATE TABLE bands (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			created_at TEXT NOT NULL
		);
		CREATE TABLE band_members (
			user_id TEXT NOT NULL,
			band_id TEXT NOT NULL,
			role TEXT NOT NULL DEFAULT 'member',
			PRIMARY KEY (user_id, band_id)
		);
		CREATE TABLE sessions (
			token TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			expires_at TEXT NOT NULL
		);
		CREATE TABLE songs (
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
		INSERT INTO bands (id, name, created_at) VALUES ('band-valid', 'Banda Válida', '2026-01-01T00:00:00Z');
		INSERT INTO songs (id, band_id, name, position, created_at) VALUES
			('song-valid', 'band-valid', 'Música Válida', 0, '2026-01-01T00:00:00Z'),
			('song-orphan-empty', '', 'Órfã Vazia', 1, '2026-01-01T00:00:00Z'),
			('song-orphan-missing', 'band-ghost', 'Órfã Fantasma', 2, '2026-01-01T00:00:00Z');
	`
	if _, err := rawDB.Exec(setupSQL); err != nil {
		_ = rawDB.Close()
		t.Fatalf("seed legacy db: %v", err)
	}
	_ = rawDB.Close()

	// Opening with OpenSQLite runs migration 000003 and enables PRAGMA foreign_keys.
	st, err := store.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite on legacy db failed: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	songs, err := st.List(ctx)
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(songs) != 1 || songs[0].ID != "song-valid" || songs[0].BandID != "band-valid" {
		t.Fatalf("expected only song-valid after migration wipe, got %+v", songs)
	}

	// Verify DB-level constraint rejects orphaned inserts even via raw SQL.
	verifyDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("reopen raw sqlite: %v", err)
	}
	t.Cleanup(func() { _ = verifyDB.Close() })
	if _, err := verifyDB.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		t.Fatalf("PRAGMA foreign_keys = ON: %v", err)
	}
	if _, err := verifyDB.Exec(`INSERT INTO songs (id, band_id, name, position, created_at) VALUES ('bad-1', '', 'Empty Band', 1, '2026-01-01T00:00:00Z')`); err == nil {
		t.Fatalf("expected CHECK/FK error inserting song with empty band_id")
	}
	if _, err := verifyDB.Exec(`INSERT INTO songs (id, band_id, name, position, created_at) VALUES ('bad-2', 'nonexistent-band', 'Ghost Band', 2, '2026-01-01T00:00:00Z')`); err == nil {
		t.Fatalf("expected FK error inserting song with nonexistent band_id")
	}
}

func TestSQLiteStore_SeedsScopedToBandAndNoOrphans(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newTestStore(t)

	if err := s.SeedIfEmpty(ctx); err != nil {
		t.Fatalf("SeedIfEmpty: %v", err)
	}
	songs, err := s.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, item := range songs {
		if item.BandID != store.DefaultSeedBandID {
			t.Fatalf("seeded song %s has bandId %q, want %q", item.ID, item.BandID, store.DefaultSeedBandID)
		}
	}

	// Creating an orphaned song via store or admin API must fail.
	if _, err := s.Create(ctx, song.CreateInput{Name: "Orphan"}); err == nil {
		t.Fatalf("expected Create without BandID to fail")
	}
	if _, err := s.AdminCreateSong(ctx, store.AdminSongInput{Name: "Orphan"}); err == nil {
		t.Fatalf("expected AdminCreateSong without BandID to fail")
	}

	// Deleting a band must cascade-delete its songs (leaving zero orphans).
	if err := s.AdminDeleteBand(ctx, store.DefaultSeedBandID); err != nil {
		t.Fatalf("AdminDeleteBand: %v", err)
	}
	afterDelete, err := s.List(ctx)
	if err != nil {
		t.Fatalf("List after band delete: %v", err)
	}
	if len(afterDelete) != 0 {
		t.Fatalf("expected 0 songs after band delete cascade, got %d", len(afterDelete))
	}
}
