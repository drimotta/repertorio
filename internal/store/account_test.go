// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"errors"
	"testing"

	"software.drimotta.dev/repertorio/internal/auth"
	"software.drimotta.dev/repertorio/internal/song"
	"software.drimotta.dev/repertorio/internal/store"
)

const accountPassword = "Str0ng!Pass"

// newAccountStore opens an empty store with one registered user.
func newAccountStore(t *testing.T) (*store.SQLiteStore, auth.User) {
	t.Helper()
	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	user, err := st.CreateUser(context.Background(), "alice@example.com", "", "Alice", accountPassword)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	return st, user
}

func TestSQLiteStore_UpdateProfile(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, user := newAccountStore(t)

	got, err := st.UpdateProfile(ctx, user.ID, "  Alice Braga ", "+55 (11) 98888-7777")
	if err != nil {
		t.Fatalf("UpdateProfile: %v", err)
	}
	if got.Name != "Alice Braga" || got.Phone != "+5511988887777" || got.Email != user.Email {
		t.Fatalf("UpdateProfile returned %+v", got)
	}
	if saved, err := st.AuthenticateUser(ctx, user.Email, accountPassword); err != nil || saved.Name != got.Name || saved.Phone != got.Phone {
		t.Fatalf("saved user = %+v, %v", saved, err)
	}

	// The phone is optional, so clearing it is allowed.
	if got, err = st.UpdateProfile(ctx, user.ID, "Alice", ""); err != nil || got.Phone != "" {
		t.Fatalf("clearing the phone = %+v, %v", got, err)
	}

	var valErr *song.ValidationError
	if _, err := st.UpdateProfile(ctx, user.ID, " ", ""); !errors.As(err, &valErr) || valErr.Field != "name" {
		t.Errorf("blank name err = %v, want a name validation error", err)
	}
	if _, err := st.UpdateProfile(ctx, user.ID, "Alice", "abc"); !errors.Is(err, store.ErrInvalidPhone) {
		t.Errorf("bad phone err = %v, want ErrInvalidPhone", err)
	}
	if _, err := st.UpdateProfile(ctx, "nope", "Alice", ""); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown user err = %v, want ErrNotFound", err)
	}
}

func TestSQLiteStore_SetUserLocale(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, user := newAccountStore(t)

	// Nobody has a default until they choose one.
	if user.Locale != "" {
		t.Fatalf("new user locale = %q, want none", user.Locale)
	}
	if err := st.SetUserLocale(ctx, user.ID, "es"); err != nil {
		t.Fatalf("SetUserLocale: %v", err)
	}

	// Both ways of loading the signed-in user must carry the language.
	if got, err := st.AuthenticateUser(ctx, user.Email, accountPassword); err != nil || got.Locale != "es" {
		t.Errorf("AuthenticateUser locale = %q, %v", got.Locale, err)
	}
	token, err := st.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if got, err := st.GetUserBySession(ctx, token); err != nil || got.Locale != "es" {
		t.Errorf("GetUserBySession locale = %q, %v", got.Locale, err)
	}
	if err := st.SetUserLocale(ctx, "nope", "es"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown user err = %v, want ErrNotFound", err)
	}
}
