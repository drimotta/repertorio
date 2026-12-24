// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"errors"
	"testing"

	"software.drimotta.dev/repertorio/internal/store"
)

func TestSQLiteStore_GoogleConnection(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newTestStore(t)
	user, err := st.CreateUser(ctx, "rita@example.com", "", "Rita", "Str0ng!Pass")
	if err != nil {
		t.Fatal(err)
	}
	want := func(step string, want store.GoogleConnection) {
		t.Helper()
		if got, err := st.GetGoogleConnection(ctx, user.ID); err != nil || got != want {
			t.Errorf("%s: connection = %+v (%v), want %+v", step, got, err, want)
		}
	}
	save := func(email, token string) {
		t.Helper()
		if err := st.SaveGoogleConnection(ctx, user.ID, email, token); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := st.GetGoogleConnection(ctx, user.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("before connecting: %v, want ErrNotFound", err)
	}
	save("rita@gmail.example", "one")
	want("connected", store.GoogleConnection{Email: "rita@gmail.example", SealedToken: "one"})

	if err := st.FlagGoogleReconnect(ctx, user.ID, "one"); err != nil {
		t.Fatal(err)
	}
	want("flagged", store.GoogleConnection{Email: "rita@gmail.example", SealedToken: "one", NeedsReconnect: true})

	save("other@gmail.example", "two")
	want("reconnected", store.GoogleConnection{Email: "other@gmail.example", SealedToken: "two"})

	// An upload that started with the old token must not flag the new one.
	if err := st.FlagGoogleReconnect(ctx, user.ID, "one"); err != nil {
		t.Fatal(err)
	}
	want("late failure", store.GoogleConnection{Email: "other@gmail.example", SealedToken: "two"})

	if err := st.DeleteGoogleConnection(ctx, user.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetGoogleConnection(ctx, user.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("after disconnecting: %v, want ErrNotFound", err)
	}

	// Access to someone's Drive must not outlive their account.
	save("rita@gmail.example", "three")
	if err := st.AdminDeleteUser(ctx, user.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetGoogleConnection(ctx, user.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("after deleting the user: %v, want ErrNotFound", err)
	}
}
