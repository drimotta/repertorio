// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"software.drimotta.dev/repertorio/internal/song"
	"software.drimotta.dev/repertorio/internal/store"
)

func TestSQLiteStore_EmailChangeLifecycle(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, user := newAccountStore(t)

	first, _, err := st.CreateEmailChange(ctx, user.ID, "typo@example.com", accountPassword)
	if err != nil {
		t.Fatalf("CreateEmailChange: %v", err)
	}
	token, address, err := st.CreateEmailChange(ctx, user.ID, " Alice.New@Example.com ", accountPassword)
	if err != nil || address != "alice.new@example.com" {
		t.Fatalf("second CreateEmailChange = %q, %v", address, err)
	}
	if _, err := st.GetEmailChange(ctx, first); !errors.Is(err, store.ErrInvalidEmailToken) {
		t.Errorf("superseded token err = %v, want ErrInvalidEmailToken", err)
	}
	if got, err := st.GetEmailChange(ctx, token); err != nil || got != address {
		t.Fatalf("GetEmailChange = %q, %v", got, err)
	}

	// The old address stays in use until the new one is confirmed.
	if _, err := st.AuthenticateUser(ctx, user.Email, accountPassword); err != nil {
		t.Fatalf("the old email stopped working early: %v", err)
	}
	resetToken, _, err := st.CreatePasswordReset(ctx, user.Email)
	if err != nil {
		t.Fatalf("CreatePasswordReset: %v", err)
	}

	if got, err := st.ConfirmEmailChange(ctx, token); err != nil || got != address {
		t.Fatalf("ConfirmEmailChange = %q, %v", got, err)
	}
	if _, err := st.AuthenticateUser(ctx, address, accountPassword); err != nil {
		t.Errorf("the new email does not work: %v", err)
	}
	if _, err := st.AuthenticateUser(ctx, user.Email, accountPassword); err == nil {
		t.Error("the old email still works")
	}
	if _, err := st.ConfirmEmailChange(ctx, token); !errors.Is(err, store.ErrInvalidEmailToken) {
		t.Errorf("reused token err = %v, want ErrInvalidEmailToken", err)
	}
	// That link sits in the mailbox of an address no longer on the account.
	if _, err := st.ValidatePasswordResetToken(ctx, resetToken); !errors.Is(err, store.ErrInvalidResetToken) {
		t.Errorf("reset link sent to the old email err = %v, want ErrInvalidResetToken", err)
	}
}

func TestSQLiteStore_EmailChangeRefusals(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, user := newAccountStore(t)
	if _, err := st.CreateUser(ctx, "bia@example.com", "", "Bia", accountPassword); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	if _, _, err := st.CreateEmailChange(ctx, user.ID, "new@example.com", "wrong"); !errors.Is(err, store.ErrWrongPassword) {
		t.Errorf("wrong password err = %v, want ErrWrongPassword", err)
	}
	if _, _, err := st.CreateEmailChange(ctx, user.ID, "BIA@example.com", accountPassword); !errors.Is(err, store.ErrConflict) {
		t.Errorf("taken email err = %v, want ErrConflict", err)
	}
	for _, address := range []string{"", "alice", "a@b\r\nBcc: x@y.z", "Alice <a@b.com>", user.Email} {
		var valErr *song.ValidationError
		if _, _, err := st.CreateEmailChange(ctx, user.ID, address, accountPassword); !errors.As(err, &valErr) || valErr.Field != "email" {
			t.Errorf("CreateEmailChange(%q) err = %v, want an email validation error", address, err)
		}
	}

	// Someone else can register the address before the link is opened.
	token, _, err := st.CreateEmailChange(ctx, user.ID, "new@example.com", accountPassword)
	if err != nil {
		t.Fatalf("CreateEmailChange: %v", err)
	}
	if _, err := st.CreateUser(ctx, "new@example.com", "", "Caio", accountPassword); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if _, err := st.ConfirmEmailChange(ctx, token); !errors.Is(err, store.ErrConflict) {
		t.Errorf("confirming a taken email err = %v, want ErrConflict", err)
	}
}

// TestSQLiteStore_NewPasswordCancelsEmailChange covers a stolen password: once
// the owner replaces it, a change the thief started must not go through.
func TestSQLiteStore_NewPasswordCancelsEmailChange(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	for name, replace := range map[string]func(*store.SQLiteStore, string, string) error{
		"change": func(st *store.SQLiteStore, userID, _ string) error {
			return st.ChangePassword(ctx, userID, "", accountPassword, "N3w!Password")
		},
		"reset": func(st *store.SQLiteStore, _, email string) error {
			token, _, err := st.CreatePasswordReset(ctx, email)
			if err != nil {
				return err
			}
			return st.CompletePasswordReset(ctx, token, "N3w!Password")
		},
	} {
		st, user := newAccountStore(t)
		token, _, err := st.CreateEmailChange(ctx, user.ID, "thief@example.com", accountPassword)
		if err != nil {
			t.Fatalf("CreateEmailChange: %v", err)
		}
		if err := replace(st, user.ID, user.Email); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := st.ConfirmEmailChange(ctx, token); !errors.Is(err, store.ErrInvalidEmailToken) {
			t.Errorf("after password %s, confirm err = %v, want ErrInvalidEmailToken", name, err)
		}
	}
}

func TestSQLiteStore_EmailChangeExpires(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "expiry.db")
	st, err := store.OpenSQLite(path)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	user, err := st.CreateUser(ctx, "alice@example.com", "", "Alice", accountPassword)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	token, _, err := st.CreateEmailChange(ctx, user.ID, "new@example.com", accountPassword)
	if err != nil {
		t.Fatalf("CreateEmailChange: %v", err)
	}

	raw := openRaw(t, path)
	if _, err := raw.Exec(`UPDATE email_changes SET expires_at = unixepoch() - 1`); err != nil {
		t.Fatalf("expire token: %v", err)
	}
	if _, err := st.GetEmailChange(ctx, token); !errors.Is(err, store.ErrInvalidEmailToken) {
		t.Errorf("GetEmailChange err = %v, want ErrInvalidEmailToken", err)
	}
	if _, err := st.ConfirmEmailChange(ctx, token); !errors.Is(err, store.ErrInvalidEmailToken) {
		t.Errorf("ConfirmEmailChange err = %v, want ErrInvalidEmailToken", err)
	}
}
