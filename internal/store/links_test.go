// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/sqlite"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"software.drimotta.dev/repertorio/internal/link"
	"software.drimotta.dev/repertorio/internal/store"
)

// migrateTo moves the database at path to a schema version, so a test can
// create data the way an older release did.
func migrateTo(t *testing.T, path string, version uint) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	src, err := iofs.New(os.DirFS("."), "migrations")
	if err != nil {
		t.Fatal(err)
	}
	driver, err := sqlite.WithInstance(db, &sqlite.Config{})
	if err != nil {
		t.Fatal(err)
	}
	m, err := migrate.NewWithInstance("iofs", src, "sqlite", driver)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Migrate(version); err != nil {
		t.Fatalf("migrate to %d: %v", version, err)
	}
	if srcErr, dbErr := m.Close(); srcErr != nil || dbErr != nil {
		t.Fatalf("close migrator: %v, %v", srcErr, dbErr)
	}
}

// execFile runs statements on the database at path outside the store.
func execFile(t *testing.T, path, statements string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(statements); err != nil {
		t.Fatal(err)
	}
}

// TestLinksMigration_KeepsAttachments upgrades a database holding attachments
// in the old JSON column and checks none is lost, whatever its contents, then
// downgrades and checks the JSON comes back.
func TestLinksMigration_KeepsAttachments(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v13.db")
	migrateTo(t, path, 13)
	execFile(t, path, `
		INSERT INTO bands (id, name) VALUES ('01977a00-0000-7000-8000-0000000000b1', 'Banda');
		INSERT INTO songs (id, band_id, name, position, attachments_json) VALUES
			('01977a00-0000-7000-8000-0000000000c1', '01977a00-0000-7000-8000-0000000000b1', 'Cheia', 0, '[
				{"id":"att-1","category":"tab/partitura","name":"Tab.pdf","url":"https://drive.google.com/1"},
				{"id":"att-1","category":"gravação","name":"Ensaio.mp3","url":"https://drive.google.com/2"},
				{"id":"att-3","category":"ideias","name":"Riff","url":""},
				{"id":"att-4","category":"foto","name":"","url":"https://example.com/foto"},
				{"name":"Sem categoria","url":"https://example.com/x"}
			]'),
			('01977a00-0000-7000-8000-0000000000c2', '01977a00-0000-7000-8000-0000000000b1', 'Vazia', 1, '[]'),
			('01977a00-0000-7000-8000-0000000000c3', '01977a00-0000-7000-8000-0000000000b1', 'Quebrada', 2, 'not json'),
			('01977a00-0000-7000-8000-0000000000c4', '01977a00-0000-7000-8000-0000000000b1', 'Nula', 3, 'null');
		INSERT INTO songs (id, band_id, name, position, deleted_at, attachments_json) VALUES
			('01977a00-0000-7000-8000-0000000000c5', '01977a00-0000-7000-8000-0000000000b1', 'Apagada', 4, 1700000000, '[{"id":"a","category":"ideias","name":"Guardada","url":"https://example.com/g"}]');
	`)

	st, err := store.OpenSQLite(path)
	if err != nil {
		t.Fatalf("OpenSQLite on v13 database: %v", err)
	}
	got, err := st.ListLinks(ctx, "01977a00-0000-7000-8000-0000000000c1")
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		category  link.Category
		name, url string
	}
	var rows []row
	for _, l := range got {
		rows = append(rows, row{l.Category, l.Name, l.URL})
	}
	want := []row{
		{link.Tabs, "Tab.pdf", "https://drive.google.com/1"},
		{link.Recordings, "Ensaio.mp3", "https://drive.google.com/2"},
		{link.Ideas, "Riff", ""},
		{link.Others, "https://example.com/foto", "https://example.com/foto"},
		{link.Others, "Sem categoria", "https://example.com/x"},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("migrated links = %+v\nwant %+v", rows, want)
	}
	for _, id := range []string{"01977a00-0000-7000-8000-0000000000c2", "01977a00-0000-7000-8000-0000000000c3", "01977a00-0000-7000-8000-0000000000c4"} {
		if links, err := st.ListLinks(ctx, id); err != nil || len(links) != 0 {
			t.Errorf("song %s: links = %+v (%v), want none", id, links, err)
		}
	}
	// A deleted song can still be restored, so its links must survive too.
	if links, err := st.ListLinks(ctx, "01977a00-0000-7000-8000-0000000000c5"); err != nil || len(links) != 1 {
		t.Errorf("deleted song: links = %+v (%v), want one", links, err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	migrateTo(t, path, 13)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var raw string
	if err := db.QueryRow(`SELECT attachments_json FROM songs WHERE id = '01977a00-0000-7000-8000-0000000000c1'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var restored []struct{ Category, Name, URL string }
	if err := json.Unmarshal([]byte(raw), &restored); err != nil {
		t.Fatalf("downgraded JSON %q: %v", raw, err)
	}
	if len(restored) != 5 || restored[0].Category != "tab/partitura" || restored[1].Category != "gravação" || restored[1].Name != "Ensaio.mp3" {
		t.Errorf("downgraded attachments = %+v", restored)
	}
}

// TestSQLiteStore_Links covers creating, listing, and deleting links, and that
// each operation stays within its own song.
func TestSQLiteStore_Links(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newTestStore(t)
	bandID, _ := newBands(t, st)
	first, second := mustSong(t, st, bandID, "Primeira"), mustSong(t, st, bandID, "Segunda")

	add := func(name string) link.Link {
		t.Helper()
		l, err := st.CreateLink(ctx, first.ID, link.Input{
			Category: "tabs", Name: name, URL: "https://example.com/" + name, DriveFileID: "drive-" + name,
		})
		if err != nil {
			t.Fatalf("CreateLink(%s): %v", name, err)
		}
		return l
	}
	a, b := add("a"), add("b")
	if a.ID == "" || a.SongID != first.ID || a.Category != link.Tabs || a.DriveFileID != "drive-a" {
		t.Errorf("created link = %+v", a)
	}
	assertRecentUnix(t, "link created_at", a.CreatedAt)

	if got, err := st.ListLinks(ctx, first.ID); err != nil || !reflect.DeepEqual(got, []link.Link{a, b}) {
		t.Errorf("ListLinks = %+v (%v), want %+v", got, err, []link.Link{a, b})
	}
	if got, err := st.ListLinks(ctx, second.ID); err != nil || got == nil || len(got) != 0 {
		t.Errorf("other song: ListLinks = %#v (%v), want an empty list", got, err)
	}

	if _, err := st.CreateLink(ctx, first.ID, link.Input{Category: "nope", URL: "https://example.com"}); err == nil {
		t.Error("CreateLink accepted an unknown category")
	}
	if _, err := st.CreateLink(ctx, "missing", link.Input{Category: "tabs", URL: "https://example.com"}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("CreateLink on a missing song = %v, want ErrNotFound", err)
	}

	if err := st.DeleteLink(ctx, second.ID, a.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("DeleteLink through another song = %v, want ErrNotFound", err)
	}
	if err := st.DeleteLink(ctx, first.ID, a.ID); err != nil {
		t.Errorf("DeleteLink: %v", err)
	}
	if err := st.DeleteLink(ctx, first.ID, a.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("second DeleteLink = %v, want ErrNotFound", err)
	}
	if got, err := st.ListLinks(ctx, first.ID); err != nil || !reflect.DeepEqual(got, []link.Link{b}) {
		t.Errorf("after delete: ListLinks = %+v (%v)", got, err)
	}
}

// TestSQLiteStore_CreateLinkRepeated creates the same link many times at once,
// as retried requests do, and expects a single one.
func TestSQLiteStore_CreateLinkRepeated(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newTestStore(t)
	bandID, _ := newBands(t, st)
	first, second := mustSong(t, st, bandID, "Primeira").ID, mustSong(t, st, bandID, "Segunda").ID
	in := link.Input{ID: "01a2a593-0ab9-7192-963d-4fbc202c4066", Category: "tabs", Name: "a", URL: "https://example.com/a"}

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if l, err := st.CreateLink(ctx, first, in); err != nil || l.ID != in.ID || l.Name != "a" {
				t.Errorf("CreateLink = %+v, %v", l, err)
			}
		})
	}
	wg.Wait()
	links := func() int {
		got, err := st.ListLinks(ctx, first)
		if err != nil {
			t.Fatal(err)
		}
		return len(got)
	}
	if n := links(); n != 1 {
		t.Errorf("%d links, want 1", n)
	}

	if _, err := st.CreateLink(ctx, second, in); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("same ID on another song = %v, want ErrNotFound", err)
	}
	if err := st.DeleteLink(ctx, first, in.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateLink(ctx, first, in); err != nil || links() != 1 {
		t.Errorf("creating a deleted link again: %v, %d links, want it back", err, links())
	}
}
