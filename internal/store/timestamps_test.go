// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"software.drimotta.dev/repertorio/internal/song"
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
	if created.CreatedAt == "" || created.UpdatedAt == "" || created.DeletedAt != "" {
		t.Fatalf("expected CreatedAt and UpdatedAt set and DeletedAt empty, got %+v", created)
	}

	// Ensure a measurable clock tick before updating so updated_at > created_at.
	time.Sleep(2 * time.Millisecond)

	detailed, err := st.UpdateDetails(ctx, created.ID, song.Details{
		Song:   song.Song{Name: "Música Editada", Duration: "03:45", Key: "Em"},
		Lyrics: "Letra preservada no soft delete",
		Notes:  "Arranjo acústico",
		BPM:    "112",
	})
	if err != nil {
		t.Fatalf("UpdateDetails: %v", err)
	}
	if detailed.UpdatedAt <= created.UpdatedAt {
		t.Errorf("expected UpdatedAt to advance on UpdateDetails: before=%s after=%s", created.UpdatedAt, detailed.UpdatedAt)
	}

	// Soft-delete via public Delete method.
	time.Sleep(2 * time.Millisecond)
	removed, err := st.Delete(ctx, created.ID)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if removed.DeletedAt == "" {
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
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() { _ = rawDB.Close() })

	var rawDeletedAt sql.NullString
	if err := rawDB.QueryRow(`SELECT deleted_at FROM songs WHERE id = ?`, created.ID).Scan(&rawDeletedAt); err != nil {
		t.Fatalf("expected soft-deleted song row to remain in SQLite: %v", err)
	}
	if !rawDeletedAt.Valid || rawDeletedAt.String == "" {
		t.Fatalf("expected deleted_at to be non-null in SQLite")
	}

	// Admin listing must still include the soft-deleted song with DeletedAt set.
	adminSongs, err := st.AdminListSongs(ctx)
	if err != nil {
		t.Fatalf("AdminListSongs: %v", err)
	}
	if len(adminSongs) != 1 || adminSongs[0].DeletedAt == "" {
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
	if restoredDetails.CreatedAt != created.CreatedAt {
		t.Errorf("expected Restore to preserve original CreatedAt (%s), got %s", created.CreatedAt, restoredDetails.CreatedAt)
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
		if m.UserID == member.ID && m.DeletedAt != "" && m.CreatedAt != "" && m.UpdatedAt != "" {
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
	if restoredUser.DeletedAt != "" {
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
	if restoredBand.DeletedAt != "" || restoredBand.SongCount != 1 {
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
	if restoredSong.DeletedAt != "" {
		t.Fatalf("expected restored song DeletedAt empty, got %+v", restoredSong)
	}
}

