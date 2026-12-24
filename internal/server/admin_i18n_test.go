// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"software.drimotta.dev/repertorio/internal/i18n"
	"software.drimotta.dev/repertorio/internal/server"
	"software.drimotta.dev/repertorio/internal/store"
)

// TestServer_AdminErrorsAreLocalized checks the status and message of every
// admin API error a request can provoke, in all three languages.
func TestServer_AdminErrorsAreLocalized(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	admin, err := st.CreateAdminUser(ctx, "admin@example.com", "", "Admin", "pass")
	if err != nil {
		t.Fatalf("CreateAdminUser: %v", err)
	}
	other, err := st.CreateUser(ctx, "ana@example.com", "", "Ana", "pass")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	band, err := st.CreateBand(ctx, admin.ID, "Banda")
	if err != nil {
		t.Fatalf("CreateBand: %v", err)
	}
	h := server.New(st, fstest.MapFS{}).WithAuthRequired(true).Handler()
	session := loginAs(t, h, "admin@example.com", "pass")

	const users, bands, songs, invites = "/api/admin/users", "/api/admin/bands", "/api/admin/songs", "/api/admin/invites"
	cases := []struct {
		name, method, path, body string
		status                   int
		key                      string
	}{
		{"malformed user", "POST", users, `{`, 400, "http.bad_request"},
		{"malformed user update", "PUT", users + "/" + other.ID, `{`, 400, "http.bad_request"},
		{"malformed band", "POST", bands, `{`, 400, "http.bad_request"},
		{"malformed band update", "PUT", bands + "/" + band.ID, `{`, 400, "http.bad_request"},
		{"malformed member", "PUT", bands + "/" + band.ID + "/members/" + other.ID, `{`, 400, "http.bad_request"},
		{"malformed song", "POST", songs, `{`, 400, "http.bad_request"},
		{"malformed song update", "PUT", songs + "/x", `{`, 400, "http.bad_request"},

		{"create user without email", "POST", users, `{"name":"Bia","password":"pass"}`, 400, "admin.err_email_invalid"},
		{"create user without name", "POST", users, `{"email":"bia@example.com","password":"pass"}`, 400, "admin.err_name_required"},
		{"create user without password", "POST", users, `{"name":"Bia","email":"bia@example.com"}`, 400, "admin.err_password_invalid"},
		{"create duplicate user", "POST", users, `{"name":"Ana","email":"ana@example.com","password":"pass"}`, 409, "admin.err_conflict"},
		{"update user without email", "PUT", users + "/" + other.ID, `{"name":"Ana"}`, 400, "admin.err_email_invalid"},
		{"update user without name", "PUT", users + "/" + other.ID, `{"email":"ana@example.com"}`, 400, "admin.err_name_required"},
		{"update unknown user", "PUT", users + "/nope", `{"name":"X","email":"x@example.com"}`, 404, "admin.err_not_found"},
		{"demote self", "PUT", users + "/" + admin.ID, `{"name":"Admin","email":"admin@example.com"}`, 400, "admin.err_self_demote"},
		{"delete self", "DELETE", users + "/" + admin.ID, "", 400, "admin.err_self_delete"},

		{"create band without name", "POST", bands, `{}`, 400, "band.name_required"},
		{"update band without name", "PUT", bands + "/" + band.ID, `{}`, 400, "band.name_required"},
		{"create band with unknown owner", "POST", bands, `{"name":"X","ownerUserId":"nope"}`, 400, "admin.err_owner_not_found"},
		{"delete unknown band", "DELETE", bands + "/nope", "", 404, "admin.err_not_found"},

		{"song without name", "POST", songs, `{"bandId":"` + band.ID + `"}`, 400, "song.name_required"},
		{"song with bad duration", "POST", songs, `{"name":"S","duration":"abc"}`, 400, "song.invalid_duration"},
		{"song with bad key", "POST", songs, `{"name":"S","key":"H##"}`, 400, "song.invalid_key"},
		{"song without band", "POST", songs, `{"name":"S"}`, 400, "song.band_required"},
		{"song with unknown band", "POST", songs, `{"name":"S","bandId":"nope"}`, 400, "song.band_not_found"},
		{"song update without band", "PUT", songs + "/x", `{"name":"S"}`, 400, "song.band_required"},
		{"song update with unknown band", "PUT", songs + "/x", `{"name":"S","bandId":"nope"}`, 400, "song.band_not_found"},

		{"invite to unknown band", "POST", invites, `{"bandId":"nope"}`, 404, "admin.err_not_found"},
		{"expire unknown invite", "DELETE", invites + "/nope", "", 404, "admin.err_invite_not_found"},
	}
	for _, tc := range cases {
		for _, locale := range []string{"pt-BR", "en", "es"} {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.AddCookie(session)
			req.AddCookie(&http.Cookie{Name: "repertorio_lang", Value: locale})
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			var got struct{ Error string }
			_ = json.Unmarshal(rec.Body.Bytes(), &got)
			want := i18n.T(locale, tc.key)
			if want == tc.key {
				t.Errorf("%s catalog is missing %q", locale, tc.key)
			}
			if rec.Code != tc.status || got.Error != want {
				t.Errorf("%s (%s) = %d %q, want %d %q", tc.name, locale, rec.Code, got.Error, tc.status, want)
			}
		}
	}
}

// TestAdminSourceUsesKnownMessageKeys covers the errors no request can provoke,
// such as database failures, by checking the source for fixed text.
func TestAdminSourceUsesKnownMessageKeys(t *testing.T) {
	t.Parallel()

	read := func(path string) string {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	handlers := read("admin.go")
	for _, match := range regexp.MustCompile(`writeError\(.*(?:"[^"]*"|err\.Error\(\))\)\n`).FindAllString(handlers, -1) {
		if !strings.Contains(match, "reqMsg(") {
			t.Errorf("admin.go sends fixed text: %s", strings.TrimSpace(match))
		}
	}

	domain := read("../store/admin.go") + read("../song/song.go")
	if raised, keyed := strings.Count(domain, "&song.ValidationError{")+strings.Count(domain, "&ValidationError{"),
		len(regexp.MustCompile(`\bKey:\s+"[a-z]+\.`).FindAllString(domain, -1)); raised != keyed {
		t.Errorf("%d validation errors are raised but %d carry a message key", raised, keyed)
	}
	for _, match := range regexp.MustCompile(`(?:\bKey:\s+|reqMsg\(r, )"([a-z]+\.[a-z_]+)"`).FindAllStringSubmatch(handlers+domain, -1) {
		for _, locale := range []string{"pt-BR", "en", "es"} {
			if i18n.T(locale, match[1]) == match[1] {
				t.Errorf("%s catalog is missing %q", locale, match[1])
			}
		}
	}
}
