// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"errors"
	"testing"

	"software.drimotta.dev/repertorio/internal/store"
)

func TestSQLiteStore_AdminUsersCRUD(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newTestStore(t)

	// Create regular user and admin user.
	u1, err := s.AdminCreateUser(ctx, store.AdminUserCreateInput{
		Name:     "Alice",
		Email:    "Alice@Example.com",
		Phone:    "+55 11 91111-1111",
		Password: "Al1ce!Password",
		IsAdmin:  false,
	})
	if err != nil {
		t.Fatalf("AdminCreateUser u1 failed: %v", err)
	}
	if u1.Email != "alice@example.com" || u1.IsAdmin {
		t.Fatalf("unexpected u1: %+v", u1)
	}

	u2, err := s.AdminCreateUser(ctx, store.AdminUserCreateInput{
		Name:     "Bob Admin",
		Email:    "bob@example.com",
		Password: "B0b!Password",
		IsAdmin:  true,
	})
	if err != nil {
		t.Fatalf("AdminCreateUser u2 failed: %v", err)
	}
	if !u2.IsAdmin {
		t.Fatalf("expected u2.IsAdmin=true")
	}

	// Duplicate email returns ErrConflict.
	if _, err := s.AdminCreateUser(ctx, store.AdminUserCreateInput{
		Name:     "Dup",
		Email:    "alice@example.com",
		Password: "S3cret!Pass",
	}); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("expected ErrConflict on duplicate email, got %v", err)
	}

	// List users.
	users, err := s.AdminListUsers(ctx)
	if err != nil {
		t.Fatalf("AdminListUsers failed: %v", err)
	}
	if len(users) != 2 {
		t.Fatalf("len(users) = %d, want 2", len(users))
	}

	// Update user without changing password.
	updated, err := s.AdminUpdateUser(ctx, u1.ID, store.AdminUserUpdateInput{
		Name:    "Alice Updated",
		Email:   "alice.new@example.com",
		Phone:   "+55 11 92222-2222",
		IsAdmin: true,
	})
	if err != nil {
		t.Fatalf("AdminUpdateUser failed: %v", err)
	}
	if updated.Name != "Alice Updated" || updated.Email != "alice.new@example.com" || !updated.IsAdmin {
		t.Fatalf("unexpected updated user: %+v", updated)
	}
	// Original password should still authenticate.
	if _, err := s.AuthenticateUser(ctx, "alice.new@example.com", "Al1ce!Password"); err != nil {
		t.Fatalf("expected old password to keep working, got %v", err)
	}

	// Update user with new password.
	if _, err := s.AdminUpdateUser(ctx, u1.ID, store.AdminUserUpdateInput{
		Name:     "Alice Updated",
		Email:    "alice.new@example.com",
		Phone:    "+55 11 92222-2222",
		IsAdmin:  false,
		Password: "N3w!Password",
	}); err != nil {
		t.Fatalf("AdminUpdateUser password reset failed: %v", err)
	}
	if _, err := s.AuthenticateUser(ctx, "alice.new@example.com", "N3w!Password"); err != nil {
		t.Fatalf("expected new password to authenticate, got %v", err)
	}

	// Create session for u1, then delete u1 and ensure session is cleaned up.
	token, err := s.CreateSession(ctx, u1.ID)
	if err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}
	if err := s.AdminDeleteUser(ctx, u1.ID); err != nil {
		t.Fatalf("AdminDeleteUser failed: %v", err)
	}
	if _, err := s.GetUserBySession(ctx, token); err == nil {
		t.Fatalf("expected deleted user's session to be invalidated")
	}
	if err := s.AdminDeleteUser(ctx, u1.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound deleting missing user, got %v", err)
	}
}

func TestSQLiteStore_AdminBandsAndMembersCRUD(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newTestStore(t)

	u1, err := s.CreateUser(ctx, "owner@example.com", "", "Owner", "pass")
	if err != nil {
		t.Fatalf("CreateUser u1: %v", err)
	}
	u2, err := s.CreateUser(ctx, "member@example.com", "", "Member", "pass")
	if err != nil {
		t.Fatalf("CreateUser u2: %v", err)
	}

	// Create band with initial owner.
	band, err := s.AdminCreateBand(ctx, "Os Mutantes", u1.ID)
	if err != nil {
		t.Fatalf("AdminCreateBand failed: %v", err)
	}
	if band.Name != "Os Mutantes" || band.MemberCount != 1 {
		t.Fatalf("unexpected band: %+v", band)
	}

	// Add second member and promote/update role.
	if err := s.AdminUpsertBandMember(ctx, band.ID, u2.ID, "member"); err != nil {
		t.Fatalf("AdminUpsertBandMember failed: %v", err)
	}
	members, err := s.AdminListBandMembers(ctx, band.ID)
	if err != nil {
		t.Fatalf("AdminListBandMembers failed: %v", err)
	}
	if len(members) != 2 {
		t.Fatalf("len(members) = %d, want 2", len(members))
	}

	// Update band name.
	updated, err := s.AdminUpdateBand(ctx, band.ID, "Mutantes Ao Vivo")
	if err != nil {
		t.Fatalf("AdminUpdateBand failed: %v", err)
	}
	if updated.Name != "Mutantes Ao Vivo" || updated.MemberCount != 2 {
		t.Fatalf("unexpected updated band: %+v", updated)
	}

	// Remove member (soft-deletes membership; admin list retains row with DeletedAt set,
	// while active memberCount drops to 1).
	if err := s.AdminRemoveBandMember(ctx, band.ID, u2.ID); err != nil {
		t.Fatalf("AdminRemoveBandMember failed: %v", err)
	}
	members, err = s.AdminListBandMembers(ctx, band.ID)
	if err != nil {
		t.Fatalf("AdminListBandMembers after remove: %v", err)
	}
	if len(members) != 2 {
		t.Fatalf("len(members) = %d, want 2 (1 active + 1 soft-deleted)", len(members))
	}
	activeMembers := 0
	for _, m := range members {
		if m.DeletedAt == 0 {
			activeMembers++
		}
	}
	if activeMembers != 1 {
		t.Fatalf("activeMembers = %d, want 1", activeMembers)
	}

	// List bands.
	bands, err := s.AdminListBands(ctx)
	if err != nil {
		t.Fatalf("AdminListBands failed: %v", err)
	}
	if len(bands) != 1 || bands[0].ID != band.ID {
		t.Fatalf("unexpected bands list: %+v", bands)
	}

	// Delete band.
	if err := s.AdminDeleteBand(ctx, band.ID); err != nil {
		t.Fatalf("AdminDeleteBand failed: %v", err)
	}
	if err := s.AdminDeleteBand(ctx, band.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound deleting missing band, got %v", err)
	}
}

func TestSQLiteStore_AdminSongsCRUDAndStats(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newTestStore(t)

	admin, err := s.CreateAdminUser(ctx, "admin@example.com", "", "Admin", "pass")
	if err != nil {
		t.Fatalf("CreateAdminUser: %v", err)
	}
	if _, err := s.CreateSession(ctx, admin.ID); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	band, err := s.AdminCreateBand(ctx, "Banda A", admin.ID)
	if err != nil {
		t.Fatalf("AdminCreateBand: %v", err)
	}

	created, err := s.AdminCreateSong(ctx, store.AdminSongInput{
		BandID:      band.ID,
		Name:        "Tempo Perdido",
		Duration:    "5:02",
		Key:         "Em",
		IsCover:     true,
		CoverArtist: "Legião Urbana",
		BPM:         "128",
		Tuning:      "EADGBE",
	})
	if err != nil {
		t.Fatalf("AdminCreateSong failed: %v", err)
	}
	if created.Duration != "05:02" || created.BandID != band.ID || created.BandName != "Banda A" {
		t.Fatalf("unexpected created song: %+v", created)
	}

	updated, err := s.AdminUpdateSong(ctx, created.ID, store.AdminSongInput{
		BandID:   band.ID,
		Name:     "Tempo Perdido (Acústico)",
		Duration: "04:45",
		Key:      "Am",
		IsCover:  false,
		BPM:      "118",
		Tuning:   "Drop D",
	})
	if err != nil {
		t.Fatalf("AdminUpdateSong failed: %v", err)
	}
	if updated.Name != "Tempo Perdido (Acústico)" || updated.Key != "Am" || updated.IsCover {
		t.Fatalf("unexpected updated song: %+v", updated)
	}

	songs, err := s.AdminListSongs(ctx)
	if err != nil {
		t.Fatalf("AdminListSongs failed: %v", err)
	}
	if len(songs) != 1 {
		t.Fatalf("len(songs) = %d, want 1", len(songs))
	}

	stats, err := s.AdminGetStats(ctx)
	if err != nil {
		t.Fatalf("AdminGetStats failed: %v", err)
	}
	if stats.Users != 1 || stats.Admins != 1 || stats.Bands != 1 || stats.Songs != 1 || stats.ActiveSessions != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	if err := s.AdminDeleteSong(ctx, created.ID); err != nil {
		t.Fatalf("AdminDeleteSong failed: %v", err)
	}
	if err := s.AdminDeleteSong(ctx, created.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound deleting missing song, got %v", err)
	}
}
