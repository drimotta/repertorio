// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"errors"
	"testing"

	"software.drimotta.dev/repertorio/internal/store"
)

func TestSQLiteStore_PasswordResetLifecycle(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatalf("OpenSQLite failed: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	user, err := st.CreateUser(ctx, "alice@example.com", "", "Alice", "old-password")
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}

	// Create an active session to verify password reset invalidates existing sessions.
	sessToken, err := st.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}

	// Non-existent email returns ErrNotFound.
	if _, _, err := st.CreatePasswordReset(ctx, "ghost@example.com"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("CreatePasswordReset(ghost) err = %v, want ErrNotFound", err)
	}

	// Creating a reset token for an existing user succeeds (case-insensitive).
	token1, gotUser, err := st.CreatePasswordReset(ctx, "ALICE@example.com")
	if err != nil {
		t.Fatalf("CreatePasswordReset failed: %v", err)
	}
	if token1 == "" || gotUser.ID != user.ID {
		t.Fatalf("unexpected CreatePasswordReset result: token=%q user=%+v", token1, gotUser)
	}

	// Requesting a second token supersedes the first unused token.
	token2, _, err := st.CreatePasswordReset(ctx, "alice@example.com")
	if err != nil {
		t.Fatalf("second CreatePasswordReset failed: %v", err)
	}
	if _, err := st.ValidatePasswordResetToken(ctx, token1); !errors.Is(err, store.ErrInvalidResetToken) {
		t.Fatalf("superseded token1 err = %v, want ErrInvalidResetToken", err)
	}
	validatedUser, err := st.ValidatePasswordResetToken(ctx, token2)
	if err != nil || validatedUser.ID != user.ID {
		t.Fatalf("ValidatePasswordResetToken(token2) = (%+v, %v), want user %s", validatedUser, err, user.ID)
	}

	// Completing reset updates password, consumes token, and revokes existing sessions.
	if err := st.CompletePasswordReset(ctx, token2, "new-strong-password"); err != nil {
		t.Fatalf("CompletePasswordReset failed: %v", err)
	}

	// Token cannot be reused.
	if err := st.CompletePasswordReset(ctx, token2, "another-password"); !errors.Is(err, store.ErrInvalidResetToken) {
		t.Fatalf("reused token err = %v, want ErrInvalidResetToken", err)
	}

	// Old password fails; new password authenticates.
	if _, err := st.AuthenticateUser(ctx, "alice@example.com", "old-password"); err == nil {
		t.Fatalf("expected old password to fail after reset")
	}
	if _, err := st.AuthenticateUser(ctx, "alice@example.com", "new-strong-password"); err != nil {
		t.Fatalf("expected new password to succeed after reset: %v", err)
	}

	// Prior session was revoked.
	if _, err := st.GetUserBySession(ctx, sessToken); !errors.Is(err, store.ErrUnauthorized) {
		t.Fatalf("prior session after password reset err = %v, want ErrUnauthorized", err)
	}
}
