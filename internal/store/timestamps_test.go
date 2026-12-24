// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"software.drimotta.dev/repertorio/internal/song"
	"software.drimotta.dev/repertorio/internal/store"
)

// tableColumns queries SQLite PRAGMA table_info and returns each column
// name on tableName mapped to its declared type so schema tests can assert exact column contracts.
func tableColumns(t *testing.T, db *sql.DB, tableName string) map[string]string {
	t.Helper()
	// tableName is always a compile-time literal supplied by tests below.
	rows, err := db.Query(`PRAGMA table_info(` + tableName + `)`)
	if err != nil {
		t.Fatalf("PRAGMA table_info(%s): %v", tableName, err)
	}
	defer rows.Close()

	cols := make(map[string]string)
	for rows.Next() {
		var (
			cid       int
			name      string
			colType   string
			notNull   int
			dfltValue sql.NullString
			pk        int
		)
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dfltValue, &pk); err != nil {
			t.Fatalf("scan table_info(%s): %v", tableName, err)
		}
		cols[name] = colType
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate table_info(%s): %v", tableName, err)
	}
	return cols
}

// assertRecentUnix fails unless got is a unix timestamp in seconds within a
// minute of now, which also rejects millisecond or nanosecond values.
func assertRecentUnix(t *testing.T, label string, got int64) {
	t.Helper()
	if now := time.Now().Unix(); got < now-60 || got > now+60 {
		t.Errorf("%s = %d, want unix seconds close to %d", label, got, now)
	}
}

// unixOf converts an RFC3339 literal to unix seconds for readable expectations.
func unixOf(t *testing.T, rfc3339 string) int64 {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339Nano, rfc3339)
	if err != nil {
		t.Fatalf("parse %q: %v", rfc3339, err)
	}
	return parsed.Unix()
}

// TestSQLiteStore_SchemaTimestampsAndSQLiteDefaults verifies that all
// user-facing entities expose created_at, updated_at, and deleted_at with
// unix-second INTEGER defaults, while token tables expose created_at and expires_at
// without updated_at or deleted_at.
func TestSQLiteStore_SchemaTimestampsAndSQLiteDefaults(t *testing.T) {
	t.Parallel()
	dbPath := filepath.Join(t.TempDir(), "timestamps.db")

	st, err := store.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() { _ = rawDB.Close() })
	if _, err := rawDB.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		t.Fatalf("PRAGMA foreign_keys = ON: %v", err)
	}

	// User-facing tables must carry created_at, updated_at, and deleted_at.
	for _, tbl := range []string{"users", "bands", "band_members", "songs"} {
		cols := tableColumns(t, rawDB, tbl)
		for _, want := range []string{"created_at", "updated_at", "deleted_at"} {
			if cols[want] != "INTEGER" {
				t.Errorf("table %s column %s has type %q, want INTEGER (got %v)", tbl, want, cols[want], cols)
			}
		}
	}

	// Ephemeral token tables must carry created_at and expires_at, and must NOT
	// carry updated_at or deleted_at.
	for _, tbl := range []string{"sessions", "password_resets", "invites"} {
		cols := tableColumns(t, rawDB, tbl)
		for _, want := range []string{"created_at", "expires_at"} {
			if cols[want] != "INTEGER" {
				t.Errorf("table %s column %s has type %q, want INTEGER (got %v)", tbl, want, cols[want], cols)
			}
		}
		for _, forbidden := range []string{"updated_at", "deleted_at"} {
			if _, ok := cols[forbidden]; ok {
				t.Errorf("table %s should not have column %s", tbl, forbidden)
			}
		}
	}

	// used_at is only present on single-use tokens and stays NULL until redeemed.
	for _, tbl := range []string{"password_resets", "invites"} {
		if got := tableColumns(t, rawDB, tbl)["used_at"]; got != "INTEGER" {
			t.Errorf("table %s column used_at has type %q, want INTEGER", tbl, got)
		}
	}

	// Verify SQLite DEFAULT expressions populate unix-second integers when
	// created_at and updated_at are omitted on INSERT.
	if _, err := rawDB.Exec(`
		INSERT INTO users (id, email, name, password_hash)
		VALUES ('u-default', 'default@example.com', 'Default User', 'hash')
	`); err != nil {
		t.Fatalf("insert user relying on SQLite defaults: %v", err)
	}
	if _, err := rawDB.Exec(`
		INSERT INTO bands (id, name)
		VALUES ('b-default', 'Default Band')
	`); err != nil {
		t.Fatalf("insert band relying on SQLite defaults: %v", err)
	}
	if _, err := rawDB.Exec(`
		INSERT INTO band_members (id, user_id, band_id, role)
		VALUES ('m-default', 'u-default', 'b-default', 'owner')
	`); err != nil {
		t.Fatalf("insert band_member relying on SQLite defaults: %v", err)
	}
	if _, err := rawDB.Exec(`
		INSERT INTO songs (id, band_id, name, position)
		VALUES ('s-default', 'b-default', 'Default Song', 0)
	`); err != nil {
		t.Fatalf("insert song relying on SQLite defaults: %v", err)
	}

	type tsCheck struct {
		query string
		label string
	}
	checks := []tsCheck{
		{`SELECT created_at, updated_at, deleted_at FROM users WHERE id = 'u-default'`, "users"},
		{`SELECT created_at, updated_at, deleted_at FROM bands WHERE id = 'b-default'`, "bands"},
		{`SELECT created_at, updated_at, deleted_at FROM band_members WHERE user_id = 'u-default' AND band_id = 'b-default'`, "band_members"},
		{`SELECT created_at, updated_at, deleted_at FROM songs WHERE id = 's-default'`, "songs"},
	}
	for _, tc := range checks {
		var (
			createdAt int64
			updatedAt int64
			deletedAt sql.NullInt64
		)
		if err := rawDB.QueryRow(tc.query).Scan(&createdAt, &updatedAt, &deletedAt); err != nil {
			t.Fatalf("query %s defaults: %v", tc.label, err)
		}
		assertRecentUnix(t, tc.label+" default created_at", createdAt)
		assertRecentUnix(t, tc.label+" default updated_at", updatedAt)
		if deletedAt.Valid {
			t.Errorf("%s default deleted_at = %d, want NULL", tc.label, deletedAt.Int64)
		}
	}

	// Verify token tables also populate created_at (and expires_at) via SQLite defaults.
	if _, err := rawDB.Exec(`INSERT INTO sessions (token, user_id) VALUES ('tok-default', 'u-default')`); err != nil {
		t.Fatalf("insert session relying on SQLite defaults: %v", err)
	}
	if _, err := rawDB.Exec(`INSERT INTO password_resets (token_hash, user_id) VALUES ('rst-default', 'u-default')`); err != nil {
		t.Fatalf("insert password_reset relying on SQLite defaults: %v", err)
	}
	if _, err := rawDB.Exec(`INSERT INTO invites (token, band_id) VALUES ('inv123', 'b-default')`); err != nil {
		t.Fatalf("insert invite relying on SQLite defaults: %v", err)
	}

	tokenChecks := []struct {
		query   string
		label   string
		wantTTL int64
	}{
		{`SELECT created_at, expires_at FROM sessions WHERE token = 'tok-default'`, "sessions", 7 * 24 * 3600},
		{`SELECT created_at, expires_at FROM password_resets WHERE token_hash = 'rst-default'`, "password_resets", 3600},
		{`SELECT created_at, expires_at FROM invites WHERE token = 'inv123'`, "invites", 7 * 24 * 3600},
	}
	for _, tc := range tokenChecks {
		var created, expires int64
		if err := rawDB.QueryRow(tc.query).Scan(&created, &expires); err != nil {
			t.Fatalf("query %s defaults: %v", tc.label, err)
		}
		assertRecentUnix(t, tc.label+" default created_at", created)
		if expires-created != tc.wantTTL {
			t.Errorf("%s default TTL = %ds, want %ds", tc.label, expires-created, tc.wantTTL)
		}
	}
}

// TestSQLiteStore_Migration000008PreservesExistingDataAndBackfillsTimestamps
// verifies that upgrading a populated v7 database preserves all rows, maintains
// foreign-key integrity, and backfills missing created_at/updated_at columns.
func TestSQLiteStore_Migration000008PreservesExistingDataAndBackfillsTimestamps(t *testing.T) {
	t.Parallel()
	dbPath := filepath.Join(t.TempDir(), "v7.db")

	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	seedV7SQL := `
		CREATE TABLE schema_migrations (version uint64, dirty bool);
		INSERT INTO schema_migrations (version, dirty) VALUES (7, 0);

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
			PRIMARY KEY (user_id, band_id),
			FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
			FOREIGN KEY (band_id) REFERENCES bands(id) ON DELETE CASCADE
		);
		CREATE TABLE sessions (
			token TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			expires_at TEXT NOT NULL,
			current_band_id TEXT REFERENCES bands(id) ON DELETE SET NULL,
			FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
		);
		CREATE TABLE songs (
			id TEXT PRIMARY KEY,
			band_id TEXT NOT NULL CHECK (length(trim(band_id)) > 0),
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
			attachments_json TEXT NOT NULL DEFAULT '[]',
			FOREIGN KEY (band_id) REFERENCES bands(id) ON DELETE CASCADE
		);
		CREATE TABLE invites (
			token TEXT PRIMARY KEY,
			band_id TEXT,
			email TEXT NOT NULL DEFAULT '',
			expires_at TEXT NOT NULL,
			used_at TEXT,
			created_at TEXT NOT NULL,
			created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
			FOREIGN KEY (band_id) REFERENCES bands(id) ON DELETE CASCADE
		);
		CREATE TABLE password_resets (
			token_hash TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			expires_at TEXT NOT NULL,
			used_at TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
		);

		INSERT INTO users (id, email, phone, name, password_hash, created_at, is_admin)
		VALUES ('01977a00-0000-7000-8000-0000000000a1', 'alice@example.com', '+5511999999999', 'Alice', 'hash1', '2026-06-01T10:00:00.123456789Z', 1);

		INSERT INTO bands (id, name, created_at)
		VALUES ('01977a00-0000-7000-8000-0000000000b1', 'Os Mutantes', '2026-06-02T12:00:00Z');

		INSERT INTO band_members (user_id, band_id, role)
		VALUES ('01977a00-0000-7000-8000-0000000000a1', '01977a00-0000-7000-8000-0000000000b1', 'owner');

		INSERT INTO songs (id, band_id, name, duration, key_sig, position, created_at, lyrics)
		VALUES ('01977a00-0000-7000-8000-0000000000c1', '01977a00-0000-7000-8000-0000000000b1', 'Balada do Louco', '04:01', 'C', 0, '2026-06-03T15:00:00Z', 'Dizem que sou louco...');

		INSERT INTO sessions (token, user_id, expires_at, current_band_id)
		VALUES ('sess1', '01977a00-0000-7000-8000-0000000000a1', '2026-12-30T10:00:00Z', '01977a00-0000-7000-8000-0000000000b1');

		INSERT INTO invites (token, band_id, email, expires_at, created_at, created_by)
		VALUES ('inv001', '01977a00-0000-7000-8000-0000000000b1', 'bob@example.com', '2026-12-30T10:00:00Z', '2026-12-23T10:00:00Z', '01977a00-0000-7000-8000-0000000000a1');

		INSERT INTO password_resets (token_hash, user_id, expires_at, used_at, created_at)
		VALUES
			('hash001', '01977a00-0000-7000-8000-0000000000a1', '2026-12-23T11:00:00Z', '', '2026-12-23T10:00:00Z'),
			('hash002', '01977a00-0000-7000-8000-0000000000a1', '2026-12-22T11:00:00Z', '2026-12-22T10:30:00Z', '2026-12-22T10:00:00Z');
	`
	if _, err := rawDB.Exec(seedV7SQL); err != nil {
		_ = rawDB.Close()
		t.Fatalf("seed v7 db: %v", err)
	}
	_ = rawDB.Close()

	st, err := store.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite on v7 db: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	verifyDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("reopen upgraded db: %v", err)
	}
	t.Cleanup(func() { _ = verifyDB.Close() })
	if _, err := verifyDB.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		t.Fatalf("PRAGMA foreign_keys = ON: %v", err)
	}

	fkRows, err := verifyDB.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatalf("PRAGMA foreign_key_check: %v", err)
	}
	defer fkRows.Close()
	if fkRows.Next() {
		t.Fatalf("PRAGMA foreign_key_check found broken foreign key after migration")
	}

	// Text timestamps written by v7 code (including fractional seconds) become
	// unix seconds, and "never used" is NULL for both token tables.
	null := sql.NullInt64{}
	at := func(v string) sql.NullInt64 { return sql.NullInt64{Int64: unixOf(t, v), Valid: true} }
	for _, tc := range []struct {
		label string
		query string
		want  sql.NullInt64
	}{
		{"user created_at", `SELECT created_at FROM users WHERE id = '01977a00-0000-7000-8000-0000000000a1'`, at("2026-06-01T10:00:00Z")},
		{"user updated_at", `SELECT updated_at FROM users WHERE id = '01977a00-0000-7000-8000-0000000000a1'`, at("2026-06-01T10:00:00Z")},
		{"band created_at", `SELECT created_at FROM bands WHERE id = '01977a00-0000-7000-8000-0000000000b1'`, at("2026-06-02T12:00:00Z")},
		{"song created_at", `SELECT created_at FROM songs WHERE id = '01977a00-0000-7000-8000-0000000000c1'`, at("2026-06-03T15:00:00Z")},
		{"session created_at", `SELECT created_at FROM sessions WHERE token = 'sess1'`, at("2026-12-23T10:00:00Z")},
		{"session expires_at", `SELECT expires_at FROM sessions WHERE token = 'sess1'`, at("2026-12-30T10:00:00Z")},
		{"invite expires_at", `SELECT expires_at FROM invites WHERE token = 'inv001'`, at("2026-12-30T10:00:00Z")},
		{"invite used_at", `SELECT used_at FROM invites WHERE token = 'inv001'`, null},
		{"unused reset used_at", `SELECT used_at FROM password_resets WHERE token_hash = 'hash001'`, null},
		{"used reset used_at", `SELECT used_at FROM password_resets WHERE token_hash = 'hash002'`, at("2026-12-22T10:30:00Z")},
	} {
		var got sql.NullInt64
		if err := verifyDB.QueryRow(tc.query).Scan(&got); err != nil {
			t.Fatalf("query migrated %s: %v", tc.label, err)
		}
		if got != tc.want {
			t.Errorf("migrated %s = %+v, want %+v", tc.label, got, tc.want)
		}
	}

	var memberCreated, memberUpdated int64
	if err := verifyDB.QueryRow(`SELECT created_at, updated_at FROM band_members WHERE user_id = '01977a00-0000-7000-8000-0000000000a1' AND band_id = '01977a00-0000-7000-8000-0000000000b1'`).Scan(&memberCreated, &memberUpdated); err != nil {
		t.Fatalf("query migrated band_member: %v", err)
	}
	assertRecentUnix(t, "migrated band_member created_at", memberCreated)
	assertRecentUnix(t, "migrated band_member updated_at", memberUpdated)

	var sessBand string
	if err := verifyDB.QueryRow(`SELECT current_band_id FROM sessions WHERE token = 'sess1'`).Scan(&sessBand); err != nil {
		t.Fatalf("query migrated session: %v", err)
	}
	if sessBand != "01977a00-0000-7000-8000-0000000000b1" {
		t.Errorf("migrated session current_band_id = %q, want the band above", sessBand)
	}

	// Rolling back must hand v7 code the RFC3339 text it knows how to parse.
	if _, err := verifyDB.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
		t.Fatalf("PRAGMA foreign_keys = OFF: %v", err)
	}
	// 000014 goes first, as in a real rollback: it brings back the songs column
	// that the 000008 rollback copies.
	for _, name := range []string{"000014_song_links", "000008_timestamps_and_soft_delete"} {
		downSQL, err := os.ReadFile("migrations/" + name + ".down.sql")
		if err != nil {
			t.Fatalf("read down migration: %v", err)
		}
		if _, err := verifyDB.Exec(string(downSQL)); err != nil {
			t.Fatalf("apply down migration %s: %v", name, err)
		}
	}
	for _, tc := range []struct{ query, want string }{
		{`SELECT created_at FROM users WHERE id = '01977a00-0000-7000-8000-0000000000a1'`, "2026-06-01T10:00:00Z"},
		{`SELECT created_at FROM songs WHERE id = '01977a00-0000-7000-8000-0000000000c1'`, "2026-06-03T15:00:00Z"},
		{`SELECT expires_at FROM sessions WHERE token = 'sess1'`, "2026-12-30T10:00:00Z"},
		{`SELECT COALESCE(used_at, 'null') FROM invites WHERE token = 'inv001'`, "null"},
		{`SELECT used_at FROM password_resets WHERE token_hash = 'hash001'`, ""},
		{`SELECT used_at FROM password_resets WHERE token_hash = 'hash002'`, "2026-12-22T10:30:00Z"},
	} {
		var got string
		if err := verifyDB.QueryRow(tc.query).Scan(&got); err != nil {
			t.Fatalf("after down, %s: %v", tc.query, err)
		}
		if got != tc.want {
			t.Errorf("after down, %s = %q, want %q", tc.query, got, tc.want)
		}
	}
}

// TestSQLiteStore_SongSoftDeletePreservesRecordAndUpdatedAtAdvances verifies
// that public song deletion sets deleted_at instead of removing the SQL row,
// hides the song from public queries, preserves extended details on Restore,
// and advances updated_at on mutations.
func TestSQLiteStore_SongSoftDeletePreservesRecordAndUpdatedAtAdvances(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "soft_songs.db")

	st, err := store.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	band, err := st.AdminCreateBand(ctx, "Banda Soft", "")
	if err != nil {
		t.Fatalf("AdminCreateBand: %v", err)
	}

	created, err := st.Create(ctx, song.CreateInput{
		BandID:   band.ID,
		Name:     "Música Original",
		Duration: "03:20",
		Key:      "Am",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.CreatedAt == 0 || created.UpdatedAt == 0 || created.DeletedAt != 0 {
		t.Fatalf("expected CreatedAt and UpdatedAt set and DeletedAt zero, got %+v", created)
	}

	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() { _ = rawDB.Close() })

	// Backdate the row instead of sleeping a full second, the clock's resolution.
	backdated := created.UpdatedAt - 60
	if _, err := rawDB.Exec(`UPDATE songs SET created_at = ?, updated_at = ? WHERE id = ?`, backdated, backdated, created.ID); err != nil {
		t.Fatalf("backdate song: %v", err)
	}

	detailed, err := st.UpdateDetails(ctx, created.ID, song.Details{
		Song:   song.Song{Name: "Música Editada", Duration: "03:45", Key: "Em"},
		Lyrics: "Letra preservada no soft delete",
		Notes:  "Arranjo acústico",
		BPM:    "112",
	})
	if err != nil {
		t.Fatalf("UpdateDetails: %v", err)
	}
	if detailed.UpdatedAt <= backdated {
		t.Errorf("expected UpdatedAt to advance on UpdateDetails: before=%d after=%d", backdated, detailed.UpdatedAt)
	}

	// Soft-delete via public Delete method.
	removed, err := st.Delete(ctx, created.ID)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if removed.DeletedAt == 0 {
		t.Errorf("expected Delete to populate DeletedAt on returned song, got %+v", removed)
	}

	// Public queries must hide the soft-deleted song.
	publicAll, err := st.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(publicAll) != 0 {
		t.Fatalf("expected 0 public songs after soft delete, got %+v", publicAll)
	}
	byBand, err := st.ListByBand(ctx, band.ID)
	if err != nil {
		t.Fatalf("ListByBand: %v", err)
	}
	if len(byBand) != 0 {
		t.Fatalf("expected 0 band songs after soft delete, got %+v", byBand)
	}
	if _, err := st.GetDetails(ctx, created.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected GetDetails on soft-deleted song to return ErrNotFound, got %v", err)
	}
	if _, err := st.UpdateField(ctx, created.ID, "name", "Ghost"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected UpdateField on soft-deleted song to return ErrNotFound, got %v", err)
	}

	// Underlying SQL row must still exist with deleted_at set.
	var rawDeletedAt sql.NullInt64
	if err := rawDB.QueryRow(`SELECT deleted_at FROM songs WHERE id = ?`, created.ID).Scan(&rawDeletedAt); err != nil {
		t.Fatalf("expected soft-deleted song row to remain in SQLite: %v", err)
	}
	if !rawDeletedAt.Valid || rawDeletedAt.Int64 == 0 {
		t.Fatalf("expected deleted_at to be non-null in SQLite")
	}

	// Admin listing must still include the soft-deleted song with DeletedAt set.
	adminSongs, err := st.AdminListSongs(ctx)
	if err != nil {
		t.Fatalf("AdminListSongs: %v", err)
	}
	if len(adminSongs) != 1 || adminSongs[0].DeletedAt == 0 {
		t.Fatalf("expected AdminListSongs to include soft-deleted song with DeletedAt, got %+v", adminSongs)
	}

	// Restoring via public undo (Restore) clears deleted_at and preserves lyrics/notes.
	if err := st.Restore(ctx, removed); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	restoredDetails, err := st.GetDetails(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetDetails after Restore: %v", err)
	}
	if restoredDetails.Lyrics != "Letra preservada no soft delete" || restoredDetails.BPM != "112" {
		t.Errorf("expected Restore to preserve extended details, got %+v", restoredDetails)
	}
	if restoredDetails.CreatedAt != backdated {
		t.Errorf("expected Restore to preserve original CreatedAt (%d), got %d", backdated, restoredDetails.CreatedAt)
	}
}

// TestSQLiteStore_AdminSoftDeleteAndRestoreLifecycle verifies soft deletion and
// restoration for users, bands, band_members, and songs, ensuring soft-deleted
// rows are hidden from public/auth flows while remaining visible in admin lists.
func TestSQLiteStore_AdminSoftDeleteAndRestoreLifecycle(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newTestStore(t)

	owner, err := st.CreateUser(ctx, "owner@example.com", "", "Owner", "Str0ng!Pass")
	if err != nil {
		t.Fatalf("CreateUser owner: %v", err)
	}
	member, err := st.CreateUser(ctx, "member@example.com", "", "Member", "Str0ng!Pass")
	if err != nil {
		t.Fatalf("CreateUser member: %v", err)
	}

	band, err := st.CreateBand(ctx, owner.ID, "Banda Principal")
	if err != nil {
		t.Fatalf("CreateBand: %v", err)
	}
	if err := st.AddBandMemberByEmail(ctx, band.ID, member.Email, "member"); err != nil {
		t.Fatalf("AddBandMemberByEmail: %v", err)
	}

	track, err := st.Create(ctx, song.CreateInput{
		BandID:   band.ID,
		Name:     "Faixa 1",
		Duration: "04:00",
		Key:      "G",
	})
	if err != nil {
		t.Fatalf("Create song: %v", err)
	}

	// 1. Soft-delete band membership: hidden from public ListBandsForUser & IsUserInBand,
	// visible in AdminListBandMembers with DeletedAt set, and restorable.
	if err := st.AdminRemoveBandMember(ctx, band.ID, member.ID); err != nil {
		t.Fatalf("AdminRemoveBandMember: %v", err)
	}
	inBand, err := st.IsUserInBand(ctx, member.ID, band.ID)
	if err != nil || inBand {
		t.Fatalf("IsUserInBand after soft-remove = (%v, %v), want (false, nil)", inBand, err)
	}
	memberBands, err := st.ListBandsForUser(ctx, member.ID)
	if err != nil || len(memberBands) != 0 {
		t.Fatalf("ListBandsForUser after soft-remove = (%+v, %v), want empty", memberBands, err)
	}
	adminMembers, err := st.AdminListBandMembers(ctx, band.ID)
	if err != nil || len(adminMembers) != 2 {
		t.Fatalf("AdminListBandMembers = (%+v, %v), want 2 rows including soft-deleted", adminMembers, err)
	}
	var foundDeletedMember bool
	for _, m := range adminMembers {
		if m.UserID == member.ID && m.DeletedAt != 0 && m.CreatedAt != 0 && m.UpdatedAt != 0 {
			foundDeletedMember = true
		}
	}
	if !foundDeletedMember {
		t.Fatalf("expected member %s to carry CreatedAt/UpdatedAt/DeletedAt in AdminListBandMembers: %+v", member.ID, adminMembers)
	}
	if err := st.AdminRestoreBandMember(ctx, band.ID, member.ID); err != nil {
		t.Fatalf("AdminRestoreBandMember: %v", err)
	}
	if inBand, _ := st.IsUserInBand(ctx, member.ID, band.ID); !inBand {
		t.Fatalf("expected member to be back in band after AdminRestoreBandMember")
	}

	// 2. Soft-delete user: blocks AuthenticateUser, GetUserBySession, and CreatePasswordReset;
	// remains visible in AdminListUsers with DeletedAt set; restorable via AdminRestoreUser.
	sessTok, err := st.CreateSession(ctx, member.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := st.AdminDeleteUser(ctx, member.ID); err != nil {
		t.Fatalf("AdminDeleteUser: %v", err)
	}
	if _, err := st.AuthenticateUser(ctx, member.Email, "Str0ng!Pass"); !errors.Is(err, store.ErrUnauthorized) {
		t.Fatalf("expected soft-deleted user login to return ErrUnauthorized, got %v", err)
	}
	if _, err := st.GetUserBySession(ctx, sessTok); !errors.Is(err, store.ErrUnauthorized) {
		t.Fatalf("expected soft-deleted user session to fail, got %v", err)
	}
	if _, _, err := st.CreatePasswordReset(ctx, member.Email); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected CreatePasswordReset for soft-deleted user to return ErrNotFound, got %v", err)
	}
	adminUsers, err := st.AdminListUsers(ctx)
	if err != nil || len(adminUsers) != 2 {
		t.Fatalf("AdminListUsers = (%+v, %v), want 2 users", adminUsers, err)
	}
	restoredUser, err := st.AdminRestoreUser(ctx, member.ID)
	if err != nil {
		t.Fatalf("AdminRestoreUser: %v", err)
	}
	if restoredUser.DeletedAt != 0 {
		t.Fatalf("expected restored user DeletedAt empty, got %+v", restoredUser)
	}
	if _, err := st.AuthenticateUser(ctx, member.Email, "Str0ng!Pass"); err != nil {
		t.Fatalf("expected restored user to authenticate again: %v", err)
	}

	// 3. Soft-delete band: hides band from ListBandsForUser, hides its songs from List/ListByBand,
	// hides bound invites from GetInvite, keeps band & song visible in AdminList* as soft-deleted,
	// and AdminRestoreBand brings the band and its cascade-deleted song back.
	inv, err := st.CreateInvite(ctx, band.ID, "", time.Hour)
	if err != nil {
		t.Fatalf("CreateInvite for band: %v", err)
	}
	if err := st.AdminDeleteBand(ctx, band.ID); err != nil {
		t.Fatalf("AdminDeleteBand: %v", err)
	}
	if ownerBands, _ := st.ListBandsForUser(ctx, owner.ID); len(ownerBands) != 0 {
		t.Fatalf("expected soft-deleted band hidden from ListBandsForUser, got %+v", ownerBands)
	}
	if songs, _ := st.ListByBand(ctx, band.ID); len(songs) != 0 {
		t.Fatalf("expected soft-deleted band songs hidden from ListByBand, got %+v", songs)
	}
	if _, err := st.GetInvite(ctx, inv.Token); !errors.Is(err, store.ErrInviteNotFound) {
		t.Fatalf("expected invite bound to soft-deleted band to return ErrInviteNotFound, got %v", err)
	}
	// Restoring a song while its band is still soft-deleted must be rejected with ValidationError.
	if _, err := st.AdminRestoreSong(ctx, track.ID); err == nil {
		t.Fatalf("expected AdminRestoreSong while parent band is soft-deleted to fail")
	}

	restoredBand, err := st.AdminRestoreBand(ctx, band.ID)
	if err != nil {
		t.Fatalf("AdminRestoreBand: %v", err)
	}
	if restoredBand.DeletedAt != 0 || restoredBand.SongCount != 1 {
		t.Fatalf("expected restored band to have DeletedAt empty and SongCount=1, got %+v", restoredBand)
	}
	if songs, _ := st.ListByBand(ctx, band.ID); len(songs) != 1 || songs[0].ID != track.ID {
		t.Fatalf("expected cascade-deleted song to reappear after AdminRestoreBand, got %+v", songs)
	}

	// 4. Individual song soft-delete and restore in admin.
	if err := st.AdminDeleteSong(ctx, track.ID); err != nil {
		t.Fatalf("AdminDeleteSong: %v", err)
	}
	if songs, _ := st.ListByBand(ctx, band.ID); len(songs) != 0 {
		t.Fatalf("expected AdminDeleteSong to hide song from public ListByBand")
	}
	restoredSong, err := st.AdminRestoreSong(ctx, track.ID)
	if err != nil {
		t.Fatalf("AdminRestoreSong: %v", err)
	}
	if restoredSong.DeletedAt != 0 {
		t.Fatalf("expected restored song DeletedAt empty, got %+v", restoredSong)
	}
}

// TestSQLiteStore_SameSecondRowsKeepCreationOrder verifies that rows created
// within one clock second, whose created_at values tie, still list in creation
// order. The names sort against creation order so a name tiebreak would fail.
func TestSQLiteStore_SameSecondRowsKeepCreationOrder(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "ties.db")
	st, err := store.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	first, err := st.CreateUser(ctx, "first@example.com", "", "A First", "Str0ng!Pass")
	if err != nil {
		t.Fatalf("CreateUser first: %v", err)
	}
	second, err := st.CreateUser(ctx, "second@example.com", "", "B Second", "Str0ng!Pass")
	if err != nil {
		t.Fatalf("CreateUser second: %v", err)
	}
	older, err := st.CreateBand(ctx, first.ID, "A Older")
	if err != nil {
		t.Fatalf("CreateBand older: %v", err)
	}
	newer, err := st.CreateBand(ctx, first.ID, "B Newer")
	if err != nil {
		t.Fatalf("CreateBand newer: %v", err)
	}
	// Enough invites that random tokens cannot fall into creation order by luck.
	var tokens []string
	for range 8 {
		inv, err := st.CreateInvite(ctx, older.ID, "", time.Hour)
		if err != nil {
			t.Fatalf("CreateInvite: %v", err)
		}
		tokens = append(tokens, inv.Token)
	}

	// Force the tie rather than relying on the inserts sharing a clock second.
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() { _ = rawDB.Close() })
	for _, tbl := range []string{"users", "bands", "invites"} {
		if _, err := rawDB.Exec(`UPDATE ` + tbl + ` SET created_at = 1767225600`); err != nil {
			t.Fatalf("tie %s: %v", tbl, err)
		}
	}

	users, err := st.AdminListUsers(ctx)
	if err != nil || len(users) != 2 || users[0].ID != second.ID {
		t.Errorf("AdminListUsers = (%+v, %v), want newest user first", users, err)
	}
	bands, err := st.AdminListBands(ctx)
	if err != nil || len(bands) != 2 || bands[0].ID != newer.ID {
		t.Errorf("AdminListBands = (%+v, %v), want newest band first", bands, err)
	}
	mine, err := st.ListBandsForUser(ctx, first.ID)
	if err != nil || len(mine) != 2 || mine[0].ID != older.ID {
		t.Errorf("ListBandsForUser = (%+v, %v), want oldest band first", mine, err)
	}
	invites, err := st.ListPendingInvites(ctx)
	if err != nil || len(invites) != len(tokens) {
		t.Fatalf("ListPendingInvites = (%+v, %v), want %d", invites, err, len(tokens))
	}
	for i, inv := range invites {
		if want := tokens[len(tokens)-1-i]; inv.Token != want {
			t.Errorf("pending invite %d = %s, want %s (newest first)", i, inv.Token, want)
		}
	}
}

// TestSQLiteStore_RestoreSkipsRowsDeletedInSameSecond verifies that restoring a
// band or user revives only rows removed by that cascade, even when another row
// was deleted on its own within the same clock second just before.
func TestSQLiteStore_RestoreSkipsRowsDeletedInSameSecond(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newTestStore(t)

	owner, err := st.CreateUser(ctx, "owner@example.com", "", "Owner", "Str0ng!Pass")
	if err != nil {
		t.Fatalf("CreateUser owner: %v", err)
	}
	member, err := st.CreateUser(ctx, "member@example.com", "", "Member", "Str0ng!Pass")
	if err != nil {
		t.Fatalf("CreateUser member: %v", err)
	}
	band, err := st.CreateBand(ctx, owner.ID, "Banda")
	if err != nil {
		t.Fatalf("CreateBand: %v", err)
	}
	if err := st.AddBandMemberByEmail(ctx, band.ID, member.Email, "member"); err != nil {
		t.Fatalf("AddBandMemberByEmail: %v", err)
	}
	var ids []string
	for _, name := range []string{"Mantida", "Removida"} {
		item, err := st.Create(ctx, song.CreateInput{BandID: band.ID, Name: name})
		if err != nil {
			t.Fatalf("Create %s: %v", name, err)
		}
		ids = append(ids, item.ID)
	}

	if err := st.AdminDeleteSong(ctx, ids[1]); err != nil {
		t.Fatalf("AdminDeleteSong: %v", err)
	}
	if err := st.AdminRemoveBandMember(ctx, band.ID, member.ID); err != nil {
		t.Fatalf("AdminRemoveBandMember: %v", err)
	}
	if err := st.AdminDeleteBand(ctx, band.ID); err != nil {
		t.Fatalf("AdminDeleteBand: %v", err)
	}
	if _, err := st.AdminRestoreBand(ctx, band.ID); err != nil {
		t.Fatalf("AdminRestoreBand: %v", err)
	}
	songs, err := st.ListByBand(ctx, band.ID)
	if err != nil || len(songs) != 1 || songs[0].ID != ids[0] {
		t.Errorf("ListByBand after restore = (%+v, %v), want only the cascade-deleted song", songs, err)
	}
	if in, _ := st.IsUserInBand(ctx, member.ID, band.ID); in {
		t.Errorf("AdminRestoreBand revived a membership removed before the band was deleted")
	}

	if err := st.AdminDeleteUser(ctx, member.ID); err != nil {
		t.Fatalf("AdminDeleteUser: %v", err)
	}
	if _, err := st.AdminRestoreUser(ctx, member.ID); err != nil {
		t.Fatalf("AdminRestoreUser: %v", err)
	}
	if in, _ := st.IsUserInBand(ctx, member.ID, band.ID); in {
		t.Errorf("AdminRestoreUser revived a membership removed before the user was deleted")
	}
	if in, _ := st.IsUserInBand(ctx, owner.ID, band.ID); !in {
		t.Errorf("AdminRestoreBand did not revive the cascade-deleted owner membership")
	}
}
