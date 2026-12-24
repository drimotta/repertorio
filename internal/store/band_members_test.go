// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"software.drimotta.dev/repertorio/internal/store"
)

func TestSQLiteStore_BandMembershipsAndLastOwnerProtection(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newTestStore(t)

	owner, err := st.CreateUser(ctx, "rita@example.com", "+5511988887777", "Rita Lee", "Str0ng!Pass")
	if err != nil {
		t.Fatalf("CreateUser owner: %v", err)
	}
	band, err := st.CreateBand(ctx, owner.ID, "Os Mutantes")
	if err != nil {
		t.Fatalf("CreateBand: %v", err)
	}

	// New user joins via band invite with initial stage name and instrument.
	inv, err := st.CreateInviteBy(ctx, band.ID, "arnaldo@example.com", owner.ID, time.Hour)
	if err != nil {
		t.Fatalf("CreateInviteBy: %v", err)
	}
	member, joinedBand, err := st.AcceptInvite(ctx, store.AcceptInviteInput{
		Token:           inv.Token,
		Name:            "Arnaldo Baptista",
		Email:           "arnaldo@example.com",
		Phone:           "+5511977776666",
		Password:        "Str0ng!Pass",
		PasswordConfirm: "Str0ng!Pass",
		StageName:       "Loki",
		Instrument:      "Baixo / Teclado",
	})
	if err != nil {
		t.Fatalf("AcceptInvite: %v", err)
	}
	if joinedBand.ID != band.ID || joinedBand.Role != "member" {
		t.Fatalf("unexpected joinedBand: %+v", joinedBand)
	}

	// Existing user joins the band via a band-bound invite link.
	existing, err := st.CreateUser(ctx, "sergio@example.com", "+5511966665555", "Sérgio Dias", "Str0ng!Pass")
	if err != nil {
		t.Fatalf("CreateUser existing: %v", err)
	}
	inv2, err := st.CreateInviteBy(ctx, band.ID, "", owner.ID, time.Hour)
	if err != nil {
		t.Fatalf("CreateInviteBy 2: %v", err)
	}
	joinedExisting, err := st.AcceptBandInviteForUser(ctx, inv2.Token, existing.ID, "Serginho", "Guitarra")
	if err != nil {
		t.Fatalf("AcceptBandInviteForUser: %v", err)
	}
	if joinedExisting.ID != band.ID || joinedExisting.Role != "member" {
		t.Fatalf("unexpected joinedExisting: %+v", joinedExisting)
	}
	// Invite token is marked used after existing user joins.
	if _, err := st.GetInvite(ctx, inv2.Token); !errors.Is(err, store.ErrInviteUsed) {
		t.Fatalf("expected ErrInviteUsed after existing user redeemed invite, got %v", err)
	}

	// Already-member redeeming a fresh invite returns ErrAlreadyBandMember without burning the invite.
	inv3, err := st.CreateInviteBy(ctx, band.ID, "", owner.ID, time.Hour)
	if err != nil {
		t.Fatalf("CreateInviteBy 3: %v", err)
	}
	if _, err := st.AcceptBandInviteForUser(ctx, inv3.Token, existing.ID, "", ""); !errors.Is(err, store.ErrAlreadyBandMember) {
		t.Fatalf("expected ErrAlreadyBandMember, got %v", err)
	}
	if _, err := st.GetInvite(ctx, inv3.Token); err != nil {
		t.Fatalf("expected invite to remain valid when user was already a member, got %v", err)
	}

	// Unbound invite cannot be redeemed via AcceptBandInviteForUser.
	unboundInv, err := st.CreateInvite(ctx, "", "", time.Hour)
	if err != nil {
		t.Fatalf("CreateInvite unbound: %v", err)
	}
	outsider, err := st.CreateUser(ctx, "liminha@example.com", "", "Liminha", "Str0ng!Pass")
	if err != nil {
		t.Fatalf("CreateUser outsider: %v", err)
	}
	if _, err := st.AcceptBandInviteForUser(ctx, unboundInv.Token, outsider.ID, "", ""); !errors.Is(err, store.ErrInviteUnbound) {
		t.Fatalf("expected ErrInviteUnbound, got %v", err)
	}

	// ListBandMemberships returns combined user + band_member records with owners first.
	members, err := st.ListBandMemberships(ctx, band.ID)
	if err != nil {
		t.Fatalf("ListBandMemberships: %v", err)
	}
	if len(members) != 3 {
		t.Fatalf("expected 3 members, got %d: %+v", len(members), members)
	}
	if members[0].UserID != owner.ID || members[0].Role != "owner" || members[0].Phone != "+5511988887777" {
		t.Fatalf("expected owner first with user details, got %+v", members[0])
	}

	// Verify stage name and instrument persisted from invite redemption.
	arnaldoMem, err := st.GetBandMembership(ctx, band.ID, member.ID)
	if err != nil {
		t.Fatalf("GetBandMembership arnaldo: %v", err)
	}
	if arnaldoMem.StageName != "Loki" || arnaldoMem.Instrument != "Baixo / Teclado" || arnaldoMem.Email != "arnaldo@example.com" {
		t.Fatalf("unexpected arnaldo membership: %+v", arnaldoMem)
	}

	sergioMem, err := st.GetBandMembership(ctx, band.ID, existing.ID)
	if err != nil {
		t.Fatalf("GetBandMembership sergio: %v", err)
	}
	if sergioMem.StageName != "Serginho" || sergioMem.Instrument != "Guitarra" {
		t.Fatalf("unexpected sergio membership: %+v", sergioMem)
	}

	// Update owner's own stage name and instrument while preserving role when Role is empty.
	updatedOwner, err := st.UpdateBandMember(ctx, band.ID, owner.ID, store.BandMemberUpdateInput{
		StageName:  "Rainha do Rock",
		Instrument: "Voz / Flauta",
	})
	if err != nil {
		t.Fatalf("UpdateBandMember owner profile: %v", err)
	}
	if updatedOwner.Role != "owner" || updatedOwner.StageName != "Rainha do Rock" || updatedOwner.Instrument != "Voz / Flauta" {
		t.Fatalf("unexpected updatedOwner: %+v", updatedOwner)
	}

	// Cannot demote or remove the sole owner of a band.
	if _, err := st.UpdateBandMember(ctx, band.ID, owner.ID, store.BandMemberUpdateInput{
		StageName:  "Rainha do Rock",
		Instrument: "Voz / Flauta",
		Role:       "member",
	}); !errors.Is(err, store.ErrLastOwner) {
		t.Fatalf("expected ErrLastOwner when demoting sole owner, got %v", err)
	}
	if err := st.RemoveBandMember(ctx, band.ID, owner.ID); !errors.Is(err, store.ErrLastOwner) {
		t.Fatalf("expected ErrLastOwner when removing sole owner, got %v", err)
	}

	// Promoting another member to co-owner allows demoting or removing one owner.
	if _, err := st.UpdateBandMember(ctx, band.ID, member.ID, store.BandMemberUpdateInput{
		StageName:  "Loki",
		Instrument: "Teclado",
		Role:       "owner",
	}); err != nil {
		t.Fatalf("promote arnaldo to owner: %v", err)
	}
	if _, err := st.UpdateBandMember(ctx, band.ID, member.ID, store.BandMemberUpdateInput{
		StageName:  "Loki",
		Instrument: "Teclado",
		Role:       "member",
	}); err != nil {
		t.Fatalf("demote co-owner back to member: %v", err)
	}

	// Removing a regular member succeeds.
	if err := st.RemoveBandMember(ctx, band.ID, existing.ID); err != nil {
		t.Fatalf("RemoveBandMember existing: %v", err)
	}
	if _, err := st.GetBandMembership(ctx, band.ID, existing.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after removal, got %v", err)
	}

	// Band rename and band-scoped pending invites.
	renamed, err := st.UpdateBandName(ctx, band.ID, "Tutti Frutti")
	if err != nil {
		t.Fatalf("UpdateBandName: %v", err)
	}
	if renamed.Name != "Tutti Frutti" {
		t.Fatalf("expected renamed band 'Tutti Frutti', got %+v", renamed)
	}

	otherBand, err := st.CreateBand(ctx, outsider.ID, "Outra Banda")
	if err != nil {
		t.Fatalf("CreateBand other: %v", err)
	}
	otherInv, err := st.CreateInviteBy(ctx, otherBand.ID, "", outsider.ID, time.Hour)
	if err != nil {
		t.Fatalf("CreateInviteBy other: %v", err)
	}

	bandInvites, err := st.ListPendingBandInvites(ctx, band.ID)
	if err != nil {
		t.Fatalf("ListPendingBandInvites: %v", err)
	}
	if len(bandInvites) != 1 || bandInvites[0].Token != inv3.Token {
		t.Fatalf("expected only band's pending invite %s, got %+v", inv3.Token, bandInvites)
	}

	// Cannot expire another band's invite through ExpireBandInvite.
	if err := st.ExpireBandInvite(ctx, band.ID, otherInv.Token); !errors.Is(err, store.ErrInviteNotFound) {
		t.Fatalf("expected ErrInviteNotFound when expiring another band's invite, got %v", err)
	}
	if err := st.ExpireBandInvite(ctx, band.ID, inv3.Token); err != nil {
		t.Fatalf("ExpireBandInvite own invite: %v", err)
	}
	bandInvites, err = st.ListPendingBandInvites(ctx, band.ID)
	if err != nil {
		t.Fatalf("ListPendingBandInvites after expire: %v", err)
	}
	if len(bandInvites) != 0 {
		t.Fatalf("expected 0 pending invites after expire, got %+v", bandInvites)
	}
}

// TestSQLiteStore_RemovedOwnerRejoinsAsMember covers the soft-delete lifecycle:
// removed members disappear from every membership query, do not count as
// owners, and rejoin through a new invite without regaining their old role.
func TestSQLiteStore_RemovedOwnerRejoinsAsMember(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newTestStore(t)

	rita, err := st.CreateUser(ctx, "rita@example.com", "", "Rita", "Str0ng!Pass")
	if err != nil {
		t.Fatal(err)
	}
	loki, err := st.CreateUser(ctx, "loki@example.com", "", "Arnaldo", "Str0ng!Pass")
	if err != nil {
		t.Fatal(err)
	}
	band, err := st.CreateBand(ctx, rita.ID, "Os Mutantes")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddBandMemberByEmail(ctx, band.ID, loki.Email, "owner"); err != nil {
		t.Fatal(err)
	}
	if err := st.RemoveBandMember(ctx, band.ID, loki.ID); err != nil {
		t.Fatalf("RemoveBandMember: %v", err)
	}

	if members, err := st.ListBandMemberships(ctx, band.ID); err != nil || len(members) != 1 {
		t.Fatalf("members after removal = %+v, %v", members, err)
	}
	if err := st.RemoveBandMember(ctx, band.ID, loki.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("second removal = %v, want ErrNotFound", err)
	}
	if err := st.RemoveBandMember(ctx, band.ID, rita.ID); !errors.Is(err, store.ErrLastOwner) {
		t.Fatalf("removed owners must not count: got %v, want ErrLastOwner", err)
	}

	inv, err := st.CreateInviteBy(ctx, band.ID, "", rita.ID, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AcceptBandInviteForUser(ctx, inv.Token, loki.ID, "Loki", "Baixo"); err != nil {
		t.Fatalf("rejoin: %v", err)
	}
	m, err := st.GetBandMembership(ctx, band.ID, loki.ID)
	if err != nil || m.Role != "member" || m.StageName != "Loki" {
		t.Fatalf("membership after rejoin = %+v, %v", m, err)
	}
}
