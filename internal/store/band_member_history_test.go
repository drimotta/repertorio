// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"software.drimotta.dev/repertorio/internal/store"
)

// TestSQLiteStore_RejoiningCreatesNewMembership verifies that every way back
// into a band inserts a new record, leaves the ended ones untouched, and allows
// only one active record per user and band.
func TestSQLiteStore_RejoiningCreatesNewMembership(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "history.db")
	st, err := store.OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })

	rita, err := st.CreateUser(ctx, "rita@example.com", "", "Rita", "Str0ng!Pass")
	if err != nil {
		t.Fatal(err)
	}
	loki, err := st.CreateUser(ctx, "loki@example.com", "", "Arnaldo", "Str0ng!Pass")
	if err != nil {
		t.Fatal(err)
	}
	band, err := st.CreateBand(ctx, rita.ID, "Os Mutantes")
	if err != nil {
		t.Fatal(err)
	}

	join := map[string]func() error{
		"invite": func() error {
			inv, err := st.CreateInviteBy(ctx, band.ID, "", rita.ID, time.Hour)
			if err != nil {
				return err
			}
			_, err = st.AcceptBandInviteForUser(ctx, inv.Token, loki.ID, "Novo Nome", "Baixo")
			return err
		},
		"email": func() error { return st.AddBandMemberByEmail(ctx, band.ID, loki.Email, "member") },
		"admin": func() error { return st.AdminUpsertBandMember(ctx, band.ID, loki.ID, "member") },
	}
	count := func(where string) (n int) {
		t.Helper()
		if err := raw.QueryRow(`SELECT COUNT(*) FROM band_members WHERE user_id = ? AND `+where, loki.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if err := join["admin"](); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateBandMember(ctx, band.ID, loki.ID, store.BandMemberUpdateInput{StageName: "Loki", Role: "owner"}); err != nil {
		t.Fatal(err)
	}
	ended := 0
	for name, rejoin := range join {
		if err := st.RemoveBandMember(ctx, band.ID, loki.ID); err != nil {
			t.Fatalf("%s: remove: %v", name, err)
		}
		ended++
		if err := rejoin(); err != nil {
			t.Fatalf("%s: rejoin: %v", name, err)
		}
		if got := count("deleted_at IS NOT NULL"); got != ended {
			t.Fatalf("%s: %d ended records, want %d", name, got, ended)
		}
		if got := count("deleted_at IS NULL"); got != 1 {
			t.Fatalf("%s: %d active records, want 1", name, got)
		}
	}
	// The first membership still reads exactly as it ended.
	if got := count("deleted_at IS NOT NULL AND stage_name = 'Loki' AND role = 'owner'"); got != 1 {
		t.Fatalf("original membership was rewritten: %d matches, want 1", got)
	}

	// Changing the role of an active member edits it instead of adding a record.
	if err := st.AdminUpsertBandMember(ctx, band.ID, loki.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if got := count("1 = 1"); got != ended+1 {
		t.Fatalf("role change created a record: %d, want %d", got, ended+1)
	}

	if _, err := raw.Exec(`INSERT INTO band_members (id, user_id, band_id) VALUES ('m1', ?, ?)`, loki.ID, band.ID); err == nil {
		t.Fatal("a second active membership must violate the unique index")
	}
	if err := st.AdminRestoreBandMember(ctx, band.ID, loki.ID); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("restoring over an active membership = %v, want ErrConflict", err)
	}

	// Restoring revives only the most recent ended record.
	if err := st.RemoveBandMember(ctx, band.ID, loki.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.AdminRestoreBandMember(ctx, band.ID, loki.ID); err != nil {
		t.Fatalf("AdminRestoreBandMember: %v", err)
	}
	if active, m := count("deleted_at IS NULL"), count("deleted_at IS NOT NULL"); active != 1 || m != ended {
		t.Fatalf("after restore: %d active and %d ended, want 1 and %d", active, m, ended)
	}
	if m, err := st.GetBandMembership(ctx, band.ID, loki.ID); err != nil || m.Role != "owner" {
		t.Fatalf("restored the wrong record: %+v (%v)", m, err)
	}
}
