// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"software.drimotta.dev/repertorio/internal/store"
)

// TestSQLiteStore_SessionTokensAreNotStored checks that a copy of the database
// does not let anyone sign in as somebody else.
func TestSQLiteStore_SessionTokensAreNotStored(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "s.db")
	st, err := store.OpenSQLite(path)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	user, err := st.CreateUser(ctx, "rita@example.com", "", "Rita", "Str0ng!Pass")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	band, err := st.CreateBand(ctx, user.ID, "Os Mutantes")
	if err != nil {
		t.Fatalf("CreateBand: %v", err)
	}
	token, err := st.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	stored := queryStrings(t, openRaw(t, path), `SELECT token_hash FROM sessions`)
	if len(stored) != 1 || stored[0] == token {
		t.Fatalf("stored %q for the token, want one hash", stored)
	}
	if _, err := st.GetUserBySession(ctx, stored[0]); !errors.Is(err, store.ErrUnauthorized) {
		t.Errorf("the stored value signs in: err = %v", err)
	}

	// Everything else that takes the token must still find its session.
	if err := st.SetSessionBand(ctx, token, band.ID); err != nil {
		t.Fatalf("SetSessionBand: %v", err)
	}
	if got, err := st.GetSessionBand(ctx, token); err != nil || got != band.ID {
		t.Errorf("GetSessionBand = %q, %v, want %q", got, err, band.ID)
	}
	other, err := st.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := st.ChangePassword(ctx, user.ID, token, "Str0ng!Pass", "N3w!Password"); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if _, err := st.GetUserBySession(ctx, token); err != nil {
		t.Errorf("the session making the change ended: %v", err)
	}
	if _, err := st.GetUserBySession(ctx, other); err == nil {
		t.Error("the other session survived the password change")
	}
	if err := st.DeleteSession(ctx, token); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if _, err := st.GetUserBySession(ctx, token); err == nil {
		t.Error("the session survived signing out")
	}
}

// TestOpenSQLite_NewDatabaseIsPrivate checks that other accounts on the server
// cannot read the database, whichever program creates it.
func TestOpenSQLite_NewDatabaseIsPrivate(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "new.db")
	st, err := store.OpenSQLite(path)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("mode = %o, want 600", mode)
	}
}
