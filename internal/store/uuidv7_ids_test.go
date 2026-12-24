// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"software.drimotta.dev/repertorio/internal/link"
	"software.drimotta.dev/repertorio/internal/project"
	"software.drimotta.dev/repertorio/internal/song"
	"software.drimotta.dev/repertorio/internal/store"
)

// openRaw opens the database at path outside the store.
func openRaw(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// queryStrings returns the first column of every row of query.
func queryStrings(t *testing.T, db *sql.DB, query string, args ...any) []string {
	t.Helper()
	rows, err := db.Query(query, args...)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// assertUUIDv7IDs checks the id of every row of every table that has one, so
// tables added later are covered too, and that no reference is broken.
func assertUUIDv7IDs(t *testing.T, db *sql.DB) {
	t.Helper()
	tables := queryStrings(t, db, `
		SELECT m.name FROM sqlite_master m JOIN pragma_table_info(m.name) c
		WHERE m.type = 'table' AND c.name = 'id'`)
	if len(tables) < 7 {
		t.Fatalf("tables with an id = %v, want at least 7", tables)
	}
	for _, table := range tables {
		ids := queryStrings(t, db, `SELECT id FROM `+table)
		if len(ids) == 0 {
			t.Errorf("%s is empty, so its ids were not checked", table)
		}
		for _, id := range ids {
			if parsed, err := uuid.Parse(id); err != nil || parsed.Version() != 7 || parsed.Variant() != uuid.RFC4122 || parsed.String() != id {
				t.Errorf("%s has id %q, want a UUIDv7", table, id)
			}
		}
	}
	if broken := queryStrings(t, db, `SELECT "table" FROM pragma_foreign_key_check`); len(broken) != 0 {
		t.Errorf("broken references in %v", broken)
	}
}

// TestUUIDv7Migration_ConvertsLegacyIDs upgrades a database holding every kind
// of id older releases wrote and checks that rows stay connected and ordered.
func TestUUIDv7Migration_ConvertsLegacyIDs(t *testing.T) {
	t.Parallel()
	const keptUser = "0197b2f0-1111-7222-8333-444455556666"
	path := filepath.Join(t.TempDir(), "v15.db")
	migrateTo(t, path, 15)
	execFile(t, path, `
		INSERT INTO users (id, email, name, password_hash, created_at) VALUES
			('9f86d081884c7d659a2feaa0c55ad015', 'hex@example.com', 'Hex', 'h', 1750000000),
			('`+keptUser+`', 'kept@example.com', 'Kept', 'h', 1750000000);
		INSERT INTO bands (id, name, created_at) VALUES ('seed-band-1', 'Banda', 1750000000);
		INSERT INTO band_members (user_id, band_id, stage_name, created_at, deleted_at) VALUES
			('9f86d081884c7d659a2feaa0c55ad015', 'seed-band-1', 'first', 1750000000, 1750000001),
			('9f86d081884c7d659a2feaa0c55ad015', 'seed-band-1', 'second', 1750000000, 1750000001),
			('`+keptUser+`', 'seed-band-1', 'kept', 1750000000, NULL);
		INSERT INTO sessions (token, user_id, current_band_id) VALUES ('tok', '9f86d081884c7d659a2feaa0c55ad015', 'seed-band-1');
		INSERT INTO invites (token, band_id, created_by) VALUES ('inv', 'seed-band-1', '9f86d081884c7d659a2feaa0c55ad015');
		INSERT INTO password_resets (token_hash, user_id) VALUES ('rst', '9f86d081884c7d659a2feaa0c55ad015');
		INSERT INTO google_connections (user_id, sealed_token) VALUES
			('9f86d081884c7d659a2feaa0c55ad015', 'sealed'), ('`+keptUser+`', 'sealed');
		INSERT INTO songs (id, band_id, name, position, created_at) VALUES
			('seed-1', 'seed-band-1', 'Um', 0, 1750000000), ('seed-2', 'seed-band-1', 'Dois', 1, 1750000000);
		INSERT INTO song_links (id, song_id, category, name, created_by, created_at) VALUES
			('seed-1-0002', 'seed-1', 'tabs', 'c', NULL, 1750000000),
			('seed-1-0000', 'seed-1', 'tabs', 'a', '9f86d081884c7d659a2feaa0c55ad015', 1750000000),
			('seed-1-0001', 'seed-1', 'tabs', 'b', NULL, 1750000000);
		INSERT INTO venues (id, band_id, name) VALUES ('v1', 'seed-band-1', 'Bar');
		INSERT INTO projects (id, band_id, kind, name, starts_at, venue_id, tour_id) VALUES
			('t1', 'seed-band-1', 'tour', 'Tour', NULL, NULL, NULL),
			('p1', 'seed-band-1', 'show', 'Show', '2026-01-01T20:00', 'v1', 't1');
		INSERT INTO setlist_songs (project_id, song_id, position) VALUES ('p1', 'seed-2', 0);
	`)

	st, err := store.OpenSQLite(path)
	if err != nil {
		t.Fatalf("OpenSQLite on v15 database: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	db := openRaw(t, path)
	assertUUIDv7IDs(t, db)

	for _, tc := range []struct {
		label, query string
		want         []string
	}{
		{"valid id is kept", `SELECT id FROM users WHERE name = 'Kept'`, []string{keptUser}},
		{"links keep their order", `SELECT l.name FROM song_links l JOIN songs s ON s.id = l.song_id WHERE s.name = 'Um' ORDER BY l.created_at, l.id`, []string{"a", "b", "c"}},
		{"memberships keep their order", `SELECT stage_name FROM band_members ORDER BY id`, []string{"first", "second", "kept"}},
		{"session", `SELECT u.name || b.name FROM sessions s JOIN users u ON u.id = s.user_id JOIN bands b ON b.id = s.current_band_id`, []string{"HexBanda"}},
		{"invite", `SELECT u.name || b.name FROM invites i JOIN users u ON u.id = i.created_by JOIN bands b ON b.id = i.band_id`, []string{"HexBanda"}},
		{"link author", `SELECT u.name FROM song_links l JOIN users u ON u.id = l.created_by`, []string{"Hex"}},
		{"setlist", `SELECT p.name || s.name || v.name || t.name FROM setlist_songs ss JOIN projects p ON p.id = ss.project_id JOIN songs s ON s.id = ss.song_id JOIN venues v ON v.id = p.venue_id JOIN projects t ON t.id = p.tour_id`, []string{"ShowDoisBarTour"}},
		// Drive tokens are encrypted for one user id, so a new id voids them.
		{"drive must reconnect", `SELECT u.name FROM google_connections g JOIN users u ON u.id = g.user_id WHERE g.needs_reconnect = 1`, []string{"Hex"}},
		{"ids carry the creation time", `SELECT DISTINCT substr(id, 1, 13) FROM songs`, []string{"01977420-dc00"}},
	} {
		if got := queryStrings(t, db, tc.query); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s = %v, want %v", tc.label, got, tc.want)
		}
	}

	// Rolling back keeps the data; older releases accept any text id.
	_ = db.Close()
	migrateTo(t, path, 15)
	down := openRaw(t, path)
	if got := queryStrings(t, down, `SELECT stage_name FROM band_members ORDER BY id`); !reflect.DeepEqual(got, []string{"first", "second", "kept"}) {
		t.Errorf("memberships after rollback = %v", got)
	}
	if got := queryStrings(t, down, `SELECT DISTINCT typeof(id) FROM band_members`); !reflect.DeepEqual(got, []string{"integer"}) {
		t.Errorf("membership id type after rollback = %v", got)
	}
}

// TestSQLiteStore_WritesUUIDv7IDs creates rows through every path of the store
// and checks the ids they get.
func TestSQLiteStore_WritesUUIDv7IDs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "ids.db")
	st, err := store.OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	must(st.SeedIfEmpty(ctx))
	owner, err := st.CreateUser(ctx, "owner@example.com", "+5511999999999", "Owner", "S3cret-password!")
	must(err)
	other, err := st.CreateUser(ctx, "other@example.com", "+5511999999999", "Other", "S3cret-password!")
	must(err)
	band, err := st.CreateBand(ctx, owner.ID, "Banda")
	must(err)
	_, err = st.AdminCreateBand(ctx, "Admin", owner.ID)
	must(err)
	must(st.AddBandMemberByEmail(ctx, band.ID, "other@example.com", "member"))
	must(st.AdminUpsertBandMember(ctx, store.DefaultSeedBandID, other.ID, "member"))

	invite := func(bandID string) string {
		inv, err := st.CreateInvite(ctx, bandID, "", time.Hour)
		must(err)
		return inv.Token
	}
	_, err = st.AcceptBandInviteForUser(ctx, invite(store.DefaultSeedBandID), owner.ID, "", "")
	must(err)
	for email, bandID := range map[string]string{"new@example.com": band.ID, "solo@example.com": ""} {
		_, _, err = st.AcceptInvite(ctx, store.AcceptInviteInput{
			Token: invite(bandID), Name: "New", Email: email, Phone: "+5511999999999",
			Password: "S3cret-password!", PasswordConfirm: "S3cret-password!", SoloArtist: bandID == "",
		})
		must(err)
	}

	created, err := st.Create(ctx, song.CreateInput{BandID: band.ID, Name: "Nova"})
	must(err)
	_, err = st.CreateLink(ctx, created.ID, link.Input{Category: string(link.Tabs), Name: "Tab", URL: "https://example.com/t"})
	must(err)
	_, err = st.CreateProject(ctx, band.ID, project.Input{Kind: "tour", Name: "Tour"})
	must(err)
	_, err = st.CreateVenue(ctx, band.ID, project.VenueInput{Name: "Bar"})
	must(err)
	// Undoing the removal of a song still being created sends the browser's
	// temporary id, which must not reach the database.
	must(st.Restore(ctx, song.Song{ID: "temp-1766500000000", BandID: band.ID, Name: "Temporária"}))

	db := openRaw(t, path)
	assertUUIDv7IDs(t, db)
	if got := queryStrings(t, db, `SELECT name FROM songs WHERE name = 'Temporária'`); len(got) != 1 {
		t.Errorf("restored temporary song = %v, want one row", got)
	}
}
