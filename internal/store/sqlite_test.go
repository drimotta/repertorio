// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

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

	// Create a new song.
	created, err := s.Create(ctx, song.CreateInput{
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

	created, err := s.Create(ctx, song.CreateInput{Name: "Cerveja", Duration: "03:30", Key: "G"})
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

	created, err := s.Create(ctx, song.CreateInput{Name: "UUIDv7 Song", Duration: "02:30", Key: "C"})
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
