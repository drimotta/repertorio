// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"software.drimotta.dev/repertorio/internal/auth"
	"software.drimotta.dev/repertorio/internal/server"
	"software.drimotta.dev/repertorio/internal/store"
)

// bandFixture bundles a server with one band (owner + member) and an outsider,
// covering the three access levels every band endpoint must distinguish.
type bandFixture struct {
	st                       *store.SQLiteStore
	h                        http.Handler
	band                     auth.Band
	owner, member, outsider  auth.User
	ownerC, memberC, outsidC *http.Cookie
}

func newBandFixture(t *testing.T) bandFixture {
	t.Helper()
	ctx := context.Background()
	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	f := bandFixture{st: st, h: server.New(st, nil).WithAuthRequired(true).WithSecureCookies(false).Handler()}
	mustUser := func(email, name string) auth.User {
		u, err := st.CreateUser(ctx, email, "+5511999990000", name, "Str0ng!Pass")
		if err != nil {
			t.Fatalf("CreateUser(%s): %v", email, err)
		}
		return u
	}
	f.owner = mustUser("owner@example.com", "Rita")
	f.member = mustUser("member@example.com", "Arnaldo")
	f.outsider = mustUser("outsider@example.com", "Liminha")
	if f.band, err = st.CreateBand(ctx, f.owner.ID, "Os Mutantes"); err != nil {
		t.Fatalf("CreateBand: %v", err)
	}
	if err := st.AddBandMemberByEmail(ctx, f.band.ID, f.member.Email, "member"); err != nil {
		t.Fatalf("AddBandMemberByEmail: %v", err)
	}
	f.ownerC = loginAs(t, f.h, f.owner.Email, "Str0ng!Pass")
	f.memberC = loginAs(t, f.h, f.member.Email, "Str0ng!Pass")
	f.outsidC = loginAs(t, f.h, f.outsider.Email, "Str0ng!Pass")
	return f
}

// do sends a request with an optional JSON body and session cookie.
func (f bandFixture) do(method, path, body string, c *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Accept-Language", "en")
	if c != nil {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

func TestServer_BandPermissions(t *testing.T) {
	t.Parallel()
	f := newBandFixture(t)
	base := "/api/bands/" + f.band.ID
	ownerPath := base + "/members/" + f.owner.ID
	memberPath := base + "/members/" + f.member.ID

	// Order matters: denied requests run first so state stays intact for the
	// allowed ones that follow.
	cases := []struct {
		name, method, path, body string
		cookie                   *http.Cookie
		want                     int
	}{
		{"anonymous cannot view", "GET", base, "", nil, 401},
		{"outsider sees 404", "GET", base, "", f.outsidC, 404},
		{"member views", "GET", base, "", f.memberC, 200},
		{"outsider cannot rename", "PUT", base, `{"name":"X"}`, f.outsidC, 404},
		{"member cannot rename", "PUT", base, `{"name":"X"}`, f.memberC, 403},
		{"blank name rejected", "PUT", base, `{"name":"  "}`, f.ownerC, 400},
		{"owner renames", "PUT", base, `{"name":"Tutti Frutti"}`, f.ownerC, 200},
		{"member cannot edit others", "PUT", ownerPath, `{"stageName":"X"}`, f.memberC, 403},
		{"member cannot promote self", "PUT", memberPath, `{"role":"owner"}`, f.memberC, 403},
		{"member edits own persona", "PUT", memberPath, `{"stageName":"Loki","instrument":"Bass"}`, f.memberC, 200},
		{"invalid role rejected", "PUT", memberPath, `{"role":"boss"}`, f.ownerC, 400},
		{"last owner cannot be demoted", "PUT", ownerPath, `{"role":"member"}`, f.ownerC, 409},
		{"last owner cannot be removed", "DELETE", ownerPath, "", f.ownerC, 409},
		{"member cannot remove", "DELETE", ownerPath, "", f.memberC, 403},
		{"member cannot invite", "POST", base + "/invites", "", f.memberC, 403},
		{"member cannot invite via active band", "POST", "/api/invites", "", f.memberC, 403},
		{"owner invites via active band", "POST", "/api/invites", "", f.ownerC, 201},
		{"owner invites", "POST", base + "/invites", "", f.ownerC, 201},
		{"owner removes unknown member", "DELETE", base + "/members/nope", "", f.ownerC, 404},
		{"owner removes member", "DELETE", memberPath, "", f.ownerC, 200},
		{"removed member loses access", "GET", base, "", f.memberC, 404},
	}
	for _, tc := range cases {
		if rec := f.do(tc.method, tc.path, tc.body, tc.cookie); rec.Code != tc.want {
			t.Errorf("%s: %s %s = %d, want %d (%s)", tc.name, tc.method, tc.path, rec.Code, tc.want, rec.Body.String())
		}
	}
}

func TestServer_BandViewHidesInvitesFromMembers(t *testing.T) {
	t.Parallel()
	f := newBandFixture(t)
	base := "/api/bands/" + f.band.ID

	inv := f.do("POST", base+"/invites", "", f.ownerC)
	var created struct{ Token string }
	if err := json.Unmarshal(inv.Body.Bytes(), &created); err != nil || created.Token == "" {
		t.Fatalf("invite response: %v (%s)", err, inv.Body.String())
	}

	var view struct {
		Band    auth.Band
		Members []auth.Membership
		Invites []store.Invite
	}
	rec := f.do("GET", base, "", f.ownerC)
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode band: %v", err)
	}
	if view.Band.Role != "owner" || len(view.Members) != 2 || len(view.Invites) != 1 {
		t.Fatalf("unexpected owner view: %+v", view)
	}
	if m := view.Members[1]; m.Email != f.member.Email || m.Phone == "" {
		t.Fatalf("expected full member details, got %+v", m)
	}

	// An invite token grants membership, so it must never reach non-owners.
	if body := f.do("GET", base, "", f.memberC).Body.String(); strings.Contains(body, created.Token) {
		t.Fatalf("member response leaks invite token: %s", body)
	}

	if rec := f.do("DELETE", base+"/invites/"+created.Token, "", f.memberC); rec.Code != 403 {
		t.Fatalf("member revoke = %d, want 403", rec.Code)
	}
	if rec := f.do("DELETE", base+"/invites/"+created.Token, "", f.ownerC); rec.Code != 200 {
		t.Fatalf("owner revoke = %d, want 200", rec.Code)
	}
	if rec := f.do("GET", "/signup/"+created.Token, "", nil); rec.Code != http.StatusGone {
		t.Fatalf("revoked invite page = %d, want 410", rec.Code)
	}
}

func TestServer_ExistingUserJoinsThroughInvite(t *testing.T) {
	t.Parallel()
	f := newBandFixture(t)
	ctx := context.Background()
	inv, err := f.st.CreateInviteBy(ctx, f.band.ID, "", f.owner.ID, time.Hour)
	if err != nil {
		t.Fatalf("CreateInviteBy: %v", err)
	}
	accept := "/api/invites/" + inv.Token + "/accept"

	// Visitors get the registration form plus a way to sign in and come back.
	anon := f.do("GET", "/signup/"+inv.Token, "", nil).Body.String()
	for _, want := range []string{`id="signup-form"`, `id="signup-stage-name"`, `href="/login?next=/signup/` + inv.Token} {
		if !strings.Contains(anon, want) {
			t.Errorf("anonymous invite page missing %q", want)
		}
	}
	// Signed-in users skip registration.
	signedIn := f.do("GET", "/signup/"+inv.Token, "", f.outsidC).Body.String()
	if !strings.Contains(signedIn, `id="join-form"`) || strings.Contains(signedIn, `id="signup-password"`) {
		t.Errorf("signed-in invite page should offer joining without registration")
	}

	if rec := f.do("POST", accept, `{}`, nil); rec.Code != 401 {
		t.Fatalf("anonymous accept = %d, want 401", rec.Code)
	}
	if rec := f.do("POST", accept, `{}`, f.memberC); rec.Code != 409 {
		t.Fatalf("existing member accept = %d, want 409", rec.Code)
	}
	if rec := f.do("POST", accept, `{"stageName":"Lima","instrument":"Bass"}`, f.outsidC); rec.Code != 200 {
		t.Fatalf("accept = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	m, err := f.st.GetBandMembership(ctx, f.band.ID, f.outsider.ID)
	if err != nil || m.StageName != "Lima" || m.Instrument != "Bass" || m.Role != "member" {
		t.Fatalf("membership after accept = %+v, %v", m, err)
	}
	if rec := f.do("POST", accept, `{}`, f.outsidC); rec.Code != http.StatusGone {
		t.Fatalf("reused invite = %d, want 410", rec.Code)
	}
}

func TestServer_SignupStoresBandPersona(t *testing.T) {
	t.Parallel()
	f := newBandFixture(t)
	ctx := context.Background()
	inv, err := f.st.CreateInviteBy(ctx, f.band.ID, "", f.owner.ID, time.Hour)
	if err != nil {
		t.Fatalf("CreateInviteBy: %v", err)
	}
	rec := f.do("POST", "/api/auth/signup/"+inv.Token, `{"name":"Dinho","email":"dinho@example.com",
		"password":"Str0ng!Pass","passwordConfirm":"Str0ng!Pass","stageName":"Dinho Leme","instrument":"Drums"}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("signup = %d (%s)", rec.Code, rec.Body.String())
	}
	var body struct{ User auth.User }
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	m, err := f.st.GetBandMembership(ctx, f.band.ID, body.User.ID)
	if err != nil || m.StageName != "Dinho Leme" || m.Instrument != "Drums" {
		t.Fatalf("membership after signup = %+v, %v", m, err)
	}
}
