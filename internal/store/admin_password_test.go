// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"testing"

	"software.drimotta.dev/repertorio/internal/store"
)

// TestSQLiteStore_AdminUpdateUserRevokesAccess checks that changing a password
// or an email from the admin panel shuts out whoever had access before.
func TestSQLiteStore_AdminUpdateUserRevokesAccess(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		email, password         string
		keepSession, keepTokens bool
	}{
		"new password":  {password: "N3w!Password"},
		"new email":     {email: "moved@example.com", keepSession: true},
		"other changes": {keepSession: true, keepTokens: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			st, user := newAccountStore(t)
			session, err := st.CreateSession(ctx, user.ID)
			if err != nil {
				t.Fatalf("CreateSession: %v", err)
			}
			reset, _, err := st.CreatePasswordReset(ctx, user.Email)
			if err != nil {
				t.Fatalf("CreatePasswordReset: %v", err)
			}
			change, _, err := st.CreateEmailChange(ctx, user.ID, "thief@example.com", accountPassword)
			if err != nil {
				t.Fatalf("CreateEmailChange: %v", err)
			}

			in := store.AdminUserUpdateInput{Name: "Renamed", Email: user.Email, Password: tc.password}
			if tc.email != "" {
				in.Email = tc.email
			}
			if _, err := st.AdminUpdateUser(ctx, user.ID, in); err != nil {
				t.Fatalf("AdminUpdateUser: %v", err)
			}

			if _, err := st.GetUserBySession(ctx, session); (err == nil) != tc.keepSession {
				t.Errorf("session kept = %v, want %v", err == nil, tc.keepSession)
			}
			if _, err := st.ValidatePasswordResetToken(ctx, reset); (err == nil) != tc.keepTokens {
				t.Errorf("reset link kept = %v, want %v", err == nil, tc.keepTokens)
			}
			if _, err := st.GetEmailChange(ctx, change); (err == nil) != tc.keepTokens {
				t.Errorf("email change kept = %v, want %v", err == nil, tc.keepTokens)
			}
		})
	}
}
