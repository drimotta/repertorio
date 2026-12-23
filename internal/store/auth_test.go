// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestSQLiteStore_UsersBandsAndSessions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newTestStore(t)

	// Register user 1 (phone optional).
	u1, err := s.CreateUser(ctx, "Alice@Example.com", "", "Alice", "secret-pass")
	if err != nil {
		t.Fatalf("CreateUser u1 failed: %v", err)
	}
	if parsed, err := uuid.Parse(u1.ID); err != nil || parsed.Version() != 7 {
		t.Fatalf("expected UUIDv7 user ID, got %q", u1.ID)
	}
	if u1.Email != "alice@example.com" {
		t.Fatalf("expected normalized email, got %q", u1.Email)
	}

	// Authenticate with correct and wrong passwords.
	authUser, err := s.AuthenticateUser(ctx, "alice@example.com", "secret-pass")
	if err != nil {
		t.Fatalf("AuthenticateUser failed: %v", err)
	}
	if authUser.ID != u1.ID {
		t.Fatalf("expected user %s, got %s", u1.ID, authUser.ID)
	}
	if _, err := s.AuthenticateUser(ctx, "alice@example.com", "wrong"); err == nil {
		t.Fatalf("expected auth error for wrong password")
	}

	// Create session and resolve user.
	token, err := s.CreateSession(ctx, u1.ID)
	if err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}
	sessUser, err := s.GetUserBySession(ctx, token)
	if err != nil || sessUser.ID != u1.ID {
		t.Fatalf("GetUserBySession = (%+v, %v), want user %s", sessUser, err, u1.ID)
	}

	// Create band and verify membership (owner).
	band, err := s.CreateBand(ctx, u1.ID, "Banda Teste")
	if err != nil {
		t.Fatalf("CreateBand failed: %v", err)
	}
	if parsed, err := uuid.Parse(band.ID); err != nil || parsed.Version() != 7 {
		t.Fatalf("expected UUIDv7 band ID, got %q", band.ID)
	}

	// Register user 2 (with phone) and add to same band (n-m relationship).
	u2, err := s.CreateUser(ctx, "bob@example.com", "+55 11 99999-0000", "Bob", "bob-pass")
	if err != nil {
		t.Fatalf("CreateUser u2 failed: %v", err)
	}
	if err := s.AddBandMemberByEmail(ctx, band.ID, u2.Email, "member"); err != nil {
		t.Fatalf("AddBandMemberByEmail failed: %v", err)
	}

	bands, err := s.ListBandsForUser(ctx, u2.ID)
	if err != nil {
		t.Fatalf("ListBandsForUser failed: %v", err)
	}
	if len(bands) != 1 || bands[0].ID != band.ID {
		t.Fatalf("unexpected bands for u2: %+v", bands)
	}

	// Delete session and verify it is no longer valid.
	if err := s.DeleteSession(ctx, token); err != nil {
		t.Fatalf("DeleteSession failed: %v", err)
	}
	if _, err := s.GetUserBySession(ctx, token); err == nil {
		t.Fatalf("expected deleted session to fail lookup")
	}
}

func TestSQLiteStore_UserIsAdmin(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newTestStore(t)

	admin, err := s.CreateAdminUser(ctx, "admin@example.com", "", "Admin", "admin-pass")
	if err != nil {
		t.Fatalf("CreateAdminUser failed: %v", err)
	}
	if !admin.IsAdmin {
		t.Fatalf("expected IsAdmin=true for admin user, got %+v", admin)
	}

	authed, err := s.AuthenticateUser(ctx, "admin@example.com", "admin-pass")
	if err != nil {
		t.Fatalf("AuthenticateUser failed: %v", err)
	}
	if !authed.IsAdmin {
		t.Fatalf("expected authenticated admin to have IsAdmin=true, got %+v", authed)
	}
}
