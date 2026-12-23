// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"software.drimotta.dev/repertorio/internal/auth"
	"software.drimotta.dev/repertorio/internal/store"
)

func TestAcceptInviteCreatesBandForUnboundInvite(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newTestStore(t)

	inv, err := st.CreateInvite(ctx, "", "new@example.com", time.Hour)
	if err != nil {
		t.Fatalf("CreateInvite: %v", err)
	}
	if len(inv.Token) != 6 {
		t.Fatalf("expected 6-character invite token, got %q (%d chars)", inv.Token, len(inv.Token))
	}

	user, band, err := st.AcceptInvite(ctx, store.AcceptInviteInput{
		Token:           inv.Token,
		Name:            "Alice",
		Email:           "new@example.com",
		Phone:           "+5511999999999",
		Password:        "Str0ng!Pass",
		PasswordConfirm: "Str0ng!Pass",
		BandName:        "The Sparks",
	})
	if err != nil {
		t.Fatalf("AcceptInvite: %v", err)
	}
	if user.Email != "new@example.com" || user.Name != "Alice" || user.Phone != "+5511999999999" {
		t.Fatalf("unexpected user: %+v", user)
	}
	if band.Name != "The Sparks" || band.Role != "owner" {
		t.Fatalf("unexpected band: %+v", band)
	}

	if _, err := st.GetInvite(ctx, inv.Token); !errors.Is(err, store.ErrInviteUsed) {
		t.Fatalf("expected ErrInviteUsed, got %v", err)
	}
}

func TestAcceptInviteSoloArtistUsesUserName(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newTestStore(t)

	inv, err := st.CreateInvite(ctx, "", "", time.Hour)
	if err != nil {
		t.Fatalf("CreateInvite: %v", err)
	}

	_, band, err := st.AcceptInvite(ctx, store.AcceptInviteInput{
		Token:           inv.Token,
		Name:            "Bob Solo",
		Email:           "bob@example.com",
		Password:        "Str0ng!Pass",
		PasswordConfirm: "Str0ng!Pass",
		SoloArtist:      true,
	})
	if err != nil {
		t.Fatalf("AcceptInvite: %v", err)
	}
	if band.Name != "Bob Solo" || band.Role != "owner" {
		t.Fatalf("expected solo band named Bob Solo, got %+v", band)
	}
}

func TestAcceptInviteBoundToExistingBand(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newTestStore(t)

	owner, err := st.CreateUser(ctx, "owner@example.com", "", "Owner", "Str0ng!Pass")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	existingBand, err := st.CreateBand(ctx, owner.ID, "Existing Band")
	if err != nil {
		t.Fatalf("CreateBand: %v", err)
	}
	inv, err := st.CreateInvite(ctx, existingBand.ID, "", time.Hour)
	if err != nil {
		t.Fatalf("CreateInvite: %v", err)
	}

	_, band, err := st.AcceptInvite(ctx, store.AcceptInviteInput{
		Token:           inv.Token,
		Name:            "Carol",
		Email:           "carol@example.com",
		Password:        "Str0ng!Pass",
		PasswordConfirm: "Str0ng!Pass",
	})
	if err != nil {
		t.Fatalf("AcceptInvite: %v", err)
	}
	if band.ID != existingBand.ID || band.Name != "Existing Band" || band.Role != "member" {
		t.Fatalf("unexpected band: %+v", band)
	}
}

func TestAcceptInviteValidatesPasswordAndBandName(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newTestStore(t)

	inv, err := st.CreateInvite(ctx, "", "", time.Hour)
	if err != nil {
		t.Fatalf("CreateInvite: %v", err)
	}

	if _, _, err := st.AcceptInvite(ctx, store.AcceptInviteInput{
		Token: inv.Token, Name: "A", Email: "a@b.com",
		Password: "weak", PasswordConfirm: "weak", BandName: "X",
	}); !errors.Is(err, auth.ErrWeakPassword) {
		t.Fatalf("expected ErrWeakPassword, got %v", err)
	}

	if _, _, err := st.AcceptInvite(ctx, store.AcceptInviteInput{
		Token: inv.Token, Name: "A", Email: "a@b.com",
		Password: "Str0ng!Pass", PasswordConfirm: "Different1!", BandName: "X",
	}); !errors.Is(err, store.ErrPasswordMismatch) {
		t.Fatalf("expected ErrPasswordMismatch, got %v", err)
	}

	if _, _, err := st.AcceptInvite(ctx, store.AcceptInviteInput{
		Token: inv.Token, Name: "A", Email: "a@b.com",
		Password: "Str0ng!Pass", PasswordConfirm: "Str0ng!Pass",
	}); !errors.Is(err, store.ErrBandNameRequired) {
		t.Fatalf("expected ErrBandNameRequired, got %v", err)
	}
}
