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

func TestSQLiteStore_ChangePassword(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, user := newAccountStore(t)
	other, err := st.CreateUser(ctx, "bia@example.com", "", "Bia", accountPassword)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	session := func(userID string) string {
		token, err := st.CreateSession(ctx, userID)
		if err != nil {
			t.Fatalf("CreateSession: %v", err)
		}
		return token
	}
	here, elsewhere, stranger := session(user.ID), session(user.ID), session(other.ID)
	resetToken, _, err := st.CreatePasswordReset(ctx, user.Email)
	if err != nil {
		t.Fatalf("CreatePasswordReset: %v", err)
	}

	const next = "N3w!Password"
	if err := st.ChangePassword(ctx, user.ID, here, "wrong", next); !errors.Is(err, store.ErrWrongPassword) {
		t.Fatalf("wrong current password err = %v, want ErrWrongPassword", err)
	}
	if err := st.ChangePassword(ctx, user.ID, here, accountPassword, "weak"); !errors.Is(err, auth.ErrWeakPassword) {
		t.Fatalf("weak password err = %v, want ErrWeakPassword", err)
	}
	if _, err := st.GetUserBySession(ctx, elsewhere); err != nil {
		t.Fatalf("a refused change must not end sessions: %v", err)
	}

	if err := st.ChangePassword(ctx, user.ID, here, accountPassword, next); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if _, err := st.AuthenticateUser(ctx, user.Email, accountPassword); err == nil {
		t.Error("the old password still works")
	}
	if _, err := st.AuthenticateUser(ctx, user.Email, next); err != nil {
		t.Errorf("the new password does not work: %v", err)
	}
	if _, err := st.GetUserBySession(ctx, here); err != nil {
		t.Errorf("the session that made the change ended: %v", err)
	}
	if _, err := st.GetUserBySession(ctx, elsewhere); !errors.Is(err, store.ErrUnauthorized) {
		t.Errorf("other session err = %v, want ErrUnauthorized", err)
	}
	if _, err := st.GetUserBySession(ctx, stranger); err != nil {
		t.Errorf("another user's session ended: %v", err)
	}
	if _, err := st.ValidatePasswordResetToken(ctx, resetToken); !errors.Is(err, store.ErrInvalidResetToken) {
		t.Errorf("earlier reset link err = %v, want ErrInvalidResetToken", err)
	}
}
