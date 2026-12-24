// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

// TestServer_EveryNewPasswordFollowsTheSignupRules covers the ways to set a
// password other than signing up and the settings page.
func TestServer_EveryNewPasswordFollowsTheSignupRules(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newBandFixture(t)
	if _, err := f.st.CreateAdminUser(ctx, "root@example.com", "", "Root", "Str0ng!Pass"); err != nil {
		t.Fatalf("CreateAdminUser: %v", err)
	}
	admin := loginAs(t, f.h, "root@example.com", "Str0ng!Pass")
	token, _, err := f.st.CreatePasswordReset(ctx, f.member.Email)
	if err != nil {
		t.Fatalf("CreatePasswordReset: %v", err)
	}

	for name, tc := range map[string]struct {
		method, path, body string
		cookie             *http.Cookie
		ok                 int
	}{
		"reset":        {"POST", "/api/auth/reset-password", `{"token":"` + token + `","password":%q}`, nil, 200},
		"admin create": {"POST", "/api/admin/users", `{"name":"New","email":"new@example.com","password":%q}`, admin, 201},
		"admin update": {"PUT", "/api/admin/users/" + f.outsider.ID, `{"name":"Liminha","email":"outsider@example.com","password":%q}`, admin, 200},
	} {
		for _, weak := range []string{"a", "aaaaaaaa", "Sh0rt!", "NoDigits!!"} {
			rec := f.do(tc.method, tc.path, fmt.Sprintf(tc.body, weak), tc.cookie)
			var reply struct{ Field, Error string }
			_ = json.Unmarshal(rec.Body.Bytes(), &reply)
			if rec.Code != http.StatusBadRequest || reply.Field != "password" || reply.Error == "" {
				t.Errorf("%s with %q = %d %s, want 400 on the password", name, weak, rec.Code, rec.Body)
			}
		}
		// The weak attempts must not have used up the reset link.
		if rec := f.do(tc.method, tc.path, fmt.Sprintf(tc.body, "N3w!Password"), tc.cookie); rec.Code != tc.ok {
			t.Errorf("%s with a strong password = %d %s, want %d", name, rec.Code, rec.Body, tc.ok)
		}
	}
}
