// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"software.drimotta.dev/repertorio/internal/store"
)

// tableColumns queries SQLite PRAGMA table_info and returns the set of column
// names present on tableName so schema tests can assert exact column contracts.
func tableColumns(t *testing.T, db *sql.DB, tableName string) map[string]bool {
	t.Helper()
	// tableName is always a compile-time literal supplied by tests below.
	rows, err := db.Query(`PRAGMA table_info(` + tableName + `)`)
	if err != nil {
		t.Fatalf("PRAGMA table_info(%s): %v", tableName, err)
	}
	defer rows.Close()

	cols := make(map[string]bool)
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
		cols[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate table_info(%s): %v", tableName, err)
	}
	return cols
}

// TestSQLiteStore_SchemaTimestampsAndSQLiteDefaults verifies that all
// user-facing entities expose created_at, updated_at, and deleted_at with
// SQLite RFC3339 defaults, while token tables expose created_at and expires_at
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
			if !cols[want] {
				t.Errorf("table %s missing column %s (got %v)", tbl, want, cols)
			}
		}
	}

	// Ephemeral token tables must carry created_at and expires_at, and must NOT
	// carry updated_at or deleted_at.
	for _, tbl := range []string{"sessions", "password_resets", "invites"} {
		cols := tableColumns(t, rawDB, tbl)
		for _, want := range []string{"created_at", "expires_at"} {
			if !cols[want] {
				t.Errorf("table %s missing column %s (got %v)", tbl, want, cols)
			}
		}
		for _, forbidden := range []string{"updated_at", "deleted_at"} {
			if cols[forbidden] {
				t.Errorf("table %s should not have column %s", tbl, forbidden)
			}
		}
	}

	// Verify SQLite DEFAULT expressions populate valid RFC3339 timestamps when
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
		INSERT INTO band_members (user_id, band_id, role)
		VALUES ('u-default', 'b-default', 'owner')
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
			createdAt string
			updatedAt string
			deletedAt sql.NullString
		)
		if err := rawDB.QueryRow(tc.query).Scan(&createdAt, &updatedAt, &deletedAt); err != nil {
			t.Fatalf("query %s defaults: %v", tc.label, err)
		}
		if _, err := time.Parse(time.RFC3339Nano, createdAt); err != nil {
			t.Errorf("%s default created_at %q is not RFC3339: %v", tc.label, createdAt, err)
		}
		if _, err := time.Parse(time.RFC3339Nano, updatedAt); err != nil {
			t.Errorf("%s default updated_at %q is not RFC3339: %v", tc.label, updatedAt, err)
		}
		if deletedAt.Valid {
			t.Errorf("%s default deleted_at = %q, want NULL", tc.label, deletedAt.String)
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

	tokenChecks := []tsCheck{
		{`SELECT created_at, expires_at FROM sessions WHERE token = 'tok-default'`, "sessions"},
		{`SELECT created_at, expires_at FROM password_resets WHERE token_hash = 'rst-default'`, "password_resets"},
		{`SELECT created_at, expires_at FROM invites WHERE token = 'inv123'`, "invites"},
	}
	for _, tc := range tokenChecks {
		var createdStr, expiresStr string
		if err := rawDB.QueryRow(tc.query).Scan(&createdStr, &expiresStr); err != nil {
			t.Fatalf("query %s defaults: %v", tc.label, err)
		}
		createdTime, err := time.Parse(time.RFC3339Nano, createdStr)
		if err != nil {
			t.Fatalf("%s default created_at %q is not RFC3339: %v", tc.label, createdStr, err)
		}
		expiresTime, err := time.Parse(time.RFC3339Nano, expiresStr)
		if err != nil {
			t.Fatalf("%s default expires_at %q is not RFC3339: %v", tc.label, expiresStr, err)
		}
		if !expiresTime.After(createdTime) {
			t.Errorf("%s default expires_at (%s) must be after created_at (%s)", tc.label, expiresStr, createdStr)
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
		VALUES ('u1', 'alice@example.com', '+5511999999999', 'Alice', 'hash1', '2026-06-01T10:00:00Z', 1);

		INSERT INTO bands (id, name, created_at)
		VALUES ('b1', 'Os Mutantes', '2026-06-02T12:00:00Z');

		INSERT INTO band_members (user_id, band_id, role)
		VALUES ('u1', 'b1', 'owner');

		INSERT INTO songs (id, band_id, name, duration, key_sig, position, created_at, lyrics)
		VALUES ('s1', 'b1', 'Balada do Louco', '04:01', 'C', 0, '2026-06-03T15:00:00Z', 'Dizem que sou louco...');

		INSERT INTO sessions (token, user_id, expires_at, current_band_id)
		VALUES ('sess1', 'u1', '2026-12-30T10:00:00Z', 'b1');

		INSERT INTO invites (token, band_id, email, expires_at, created_at, created_by)
		VALUES ('inv001', 'b1', 'bob@example.com', '2026-12-30T10:00:00Z', '2026-12-23T10:00:00Z', 'u1');

		INSERT INTO password_resets (token_hash, user_id, expires_at, used_at, created_at)
		VALUES ('hash001', 'u1', '2026-12-23T11:00:00Z', '', '2026-12-23T10:00:00Z');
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

	var userUpdated string
	if err := verifyDB.QueryRow(`SELECT updated_at FROM users WHERE id = 'u1'`).Scan(&userUpdated); err != nil {
		t.Fatalf("query migrated user: %v", err)
	}
	if userUpdated != "2026-06-01T10:00:00Z" {
		t.Errorf("migrated user updated_at = %q, want %q", userUpdated, "2026-06-01T10:00:00Z")
	}

	var memberCreated, memberUpdated string
	if err := verifyDB.QueryRow(`SELECT created_at, updated_at FROM band_members WHERE user_id = 'u1' AND band_id = 'b1'`).Scan(&memberCreated, &memberUpdated); err != nil {
		t.Fatalf("query migrated band_member: %v", err)
	}
	if _, err := time.Parse(time.RFC3339Nano, memberCreated); err != nil {
		t.Errorf("migrated band_member created_at %q is not RFC3339: %v", memberCreated, err)
	}
	if _, err := time.Parse(time.RFC3339Nano, memberUpdated); err != nil {
		t.Errorf("migrated band_member updated_at %q is not RFC3339: %v", memberUpdated, err)
	}

	var sessCreated, sessBand string
	if err := verifyDB.QueryRow(`SELECT created_at, current_band_id FROM sessions WHERE token = 'sess1'`).Scan(&sessCreated, &sessBand); err != nil {
		t.Fatalf("query migrated session: %v", err)
	}
	if _, err := time.Parse(time.RFC3339Nano, sessCreated); err != nil {
		t.Errorf("migrated session created_at %q is not RFC3339: %v", sessCreated, err)
	}
	if sessBand != "b1" {
		t.Errorf("migrated session current_band_id = %q, want b1", sessBand)
	}
}
