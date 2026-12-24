// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"context"
	"net/http"
	"testing"
)

// TestServer_AdminKeepsWorkingAfterChangingOwnPassword checks that admins who
// change their own password stay signed in here but nowhere else.
func TestServer_AdminKeepsWorkingAfterChangingOwnPassword(t *testing.T) {
	t.Parallel()
	f := newBandFixture(t)
	admin, err := f.st.CreateAdminUser(context.Background(), "root@example.com", "", "Root", "Str0ng!Pass")
	if err != nil {
		t.Fatalf("CreateAdminUser: %v", err)
	}
	here, elsewhere := loginAs(t, f.h, admin.Email, "Str0ng!Pass"), loginAs(t, f.h, admin.Email, "Str0ng!Pass")

	rec := f.do("PUT", "/api/admin/users/"+admin.ID,
		`{"name":"Root","email":"root@example.com","password":"N3w!Password","isAdmin":true}`, here)
	if rec.Code != http.StatusOK {
		t.Fatalf("update own password = %d %s", rec.Code, rec.Body)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want a new session", len(cookies))
	}
	if code := f.do("GET", "/api/admin/stats", "", cookies[0]).Code; code != http.StatusOK {
		t.Errorf("admin panel with the new session = %d, want 200", code)
	}
	if code := f.do("GET", "/api/auth/me", "", elsewhere).Code; code != http.StatusUnauthorized {
		t.Errorf("old session elsewhere = %d, want 401", code)
	}

	// Changing someone else's password must not sign the admin in as them.
	rec = f.do("PUT", "/api/admin/users/"+f.member.ID,
		`{"name":"Arnaldo","email":"member@example.com","password":"N3w!Password"}`, cookies[0])
	if rec.Code != http.StatusOK || len(rec.Result().Cookies()) != 0 {
		t.Errorf("update another user = %d with %d cookies, want 200 with none", rec.Code, len(rec.Result().Cookies()))
	}
	if code := f.do("GET", "/api/auth/me", "", f.memberC).Code; code != http.StatusUnauthorized {
		t.Errorf("member's old session = %d, want 401", code)
	}
}
