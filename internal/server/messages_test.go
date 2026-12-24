// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"software.drimotta.dev/repertorio/internal/i18n"
	"software.drimotta.dev/repertorio/internal/server"
	"software.drimotta.dev/repertorio/internal/store"
)

// TestServer_MemberErrorsAreLocalized checks the song, band, and sign-up errors
// that people without admin access can run into, in all three languages.
func TestServer_MemberErrorsAreLocalized(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	user, err := st.CreateUser(ctx, "ana@example.com", "", "Ana", "pass")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if _, err := st.CreateUser(ctx, "solo@example.com", "", "Solo", "pass"); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	band, err := st.CreateBand(ctx, user.ID, "Banda")
	if err != nil {
		t.Fatalf("CreateBand: %v", err)
	}
	inv, err := st.CreateInvite(ctx, band.ID, "", time.Hour)
	if err != nil {
		t.Fatalf("CreateInvite: %v", err)
	}
	h := server.New(st, fstest.MapFS{}).WithAuthRequired(true).Handler()
	member := loginAs(t, h, "ana@example.com", "pass")
	bandless := loginAs(t, h, "solo@example.com", "pass")

	call := func(session *http.Cookie, locale, method, path, body string) (int, string) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if session != nil {
			req.AddCookie(session)
		}
		req.AddCookie(&http.Cookie{Name: "repertorio_lang", Value: locale})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var got struct{ Error, ID string }
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		return rec.Code, got.Error + got.ID
	}
	status, songID := call(member, "en", "POST", "/api/songs", `{"name":"S"}`)
	if status != http.StatusCreated {
		t.Fatalf("create song = %d %s", status, songID)
	}
	song, signup := "/api/songs/"+songID, "/api/auth/signup/"+inv.Token
	signupBody := func(name, email, phone string) string {
		return `{"name":"` + name + `","email":"` + email + `","phone":"` + phone +
			`","password":"Str0ng!Pass","passwordConfirm":"Str0ng!Pass"}`
	}

	cases := []struct {
		name               string
		session            *http.Cookie
		method, path, body string
		status             int
		key                string
	}{
		{"signed out", nil, "GET", "/api/songs", "", 401, "auth.unauthorized"},
		{"signed out profile", nil, "GET", "/api/auth/me", "", 401, "auth.unauthorized"},

		{"malformed song", member, "POST", "/api/songs", `{`, 400, "http.bad_request"},
		{"malformed field", member, "PATCH", song, `{`, 400, "http.bad_request"},
		{"malformed details", member, "PUT", song + "/details", `{`, 400, "http.bad_request"},
		{"malformed order", member, "PUT", "/api/songs/reorder", `{`, 400, "http.bad_request"},
		{"malformed restore", member, "POST", "/api/songs/restore", `{`, 400, "http.bad_request"},
		{"song without name", member, "POST", "/api/songs", `{}`, 400, "song.name_required"},
		{"song without band", bandless, "POST", "/api/songs", `{"name":"S"}`, 400, "song.band_required"},
		{"blank name", member, "PATCH", song, `{"field":"name","value":" "}`, 400, "song.name_empty"},
		{"bad duration", member, "PATCH", song, `{"field":"duration","value":"abc"}`, 400, "song.invalid_duration"},
		{"bad key", member, "PATCH", song, `{"field":"key","value":"H##"}`, 400, "song.invalid_key"},
		{"unknown field", member, "PATCH", song, `{"field":"nope","value":"x"}`, 400, "song.invalid_field"},
		{"details without name", member, "PUT", song + "/details", `{}`, 400, "song.name_empty"},
		{"unknown song", member, "GET", "/api/songs/nope", "", 404, "song.not_found"},
		{"song of another band", bandless, "DELETE", song, "", 404, "song.not_found"},

		{"malformed band switch", member, "POST", "/api/auth/band", `{`, 400, "http.bad_request"},
		{"switch to another band", member, "POST", "/api/auth/band", `{"bandId":"nope"}`, 403, "band.not_member"},
		{"malformed band", member, "POST", "/api/bands", `{`, 400, "http.bad_request"},
		{"band without name", member, "POST", "/api/bands", `{}`, 400, "band.name_required"},

		{"sign up without name", nil, "POST", signup, signupBody("", "bia@example.com", ""), 400, "signup.name_required"},
		{"sign up with bad email", nil, "POST", signup, signupBody("Bia", "bia", ""), 400, "signup.email_invalid"},
		{"sign up with bad phone", nil, "POST", signup, signupBody("Bia", "bia@example.com", "abc"), 400, "signup.phone_invalid"},
		{"sign up with used email", nil, "POST", signup, signupBody("Ana", "ana@example.com", "+5511988887777"), 409, "signup.email_taken"},
	}
	for _, tc := range cases {
		for _, locale := range []string{"pt-BR", "en", "es"} {
			want := i18n.T(locale, tc.key)
			if want == tc.key {
				t.Errorf("%s catalog is missing %q", locale, tc.key)
			}
			if status, got := call(tc.session, locale, tc.method, tc.path, tc.body); status != tc.status || got != want {
				t.Errorf("%s (%s) = %d %q, want %d %q", tc.name, locale, status, got, tc.status, want)
			}
		}
	}
}

// TestServerSourceSendsNoFixedText covers the errors no request can provoke,
// such as database failures, by checking the source of every handler and of
// every validation error.
func TestServerSourceSendsNoFixedText(t *testing.T) {
	t.Parallel()

	source := func(patterns ...string) map[string]string {
		out := map[string]string{}
		for _, pattern := range patterns {
			files, err := filepath.Glob(pattern)
			if err != nil || len(files) == 0 {
				t.Fatalf("no files match %s: %v", pattern, err)
			}
			for _, file := range files {
				if strings.HasSuffix(file, "_test.go") {
					continue
				}
				raw, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				out[file] = string(raw)
			}
		}
		return out
	}

	translated := regexp.MustCompile(`reqMsg\(|bandMsg\(|validationMsg\(|i18n\.T\(`)
	for file, code := range source("*.go") {
		for _, call := range regexp.MustCompile(`(?m)^\s+(?:writeError|http\.Error)\(.*$`).FindAllString(code, -1) {
			if !translated.MatchString(call) {
				t.Errorf("%s sends fixed text: %s", file, strings.TrimSpace(call))
			}
		}
	}
	// project.go translates these by field, through projectFieldMessages.
	byField := map[string]bool{"../store/projects.go": true, "../store/setlists.go": true}
	for file, code := range source("../store/*.go", "../song/*.go") {
		if byField[file] {
			continue
		}
		raised := len(regexp.MustCompile(`&(?:song\.)?ValidationError\{`).FindAllString(code, -1))
		keyed := len(regexp.MustCompile(`\bKey:\s+"[a-z]+\.`).FindAllString(code, -1))
		if raised != keyed {
			t.Errorf("%s raises %d validation errors but %d carry a message key", file, raised, keyed)
		}
	}
	keys := regexp.MustCompile(`(?:\bKey:\s+|(?:reqMsg|bandMsg)\(r, )"([a-z]+\.[a-z_]+)"`)
	for file, code := range source("*.go", "../store/*.go", "../song/*.go") {
		for _, match := range keys.FindAllStringSubmatch(code, -1) {
			for _, locale := range []string{"pt-BR", "en", "es"} {
				if i18n.T(locale, match[1]) == match[1] {
					t.Errorf("%s: %s catalog is missing %q", file, locale, match[1])
				}
			}
		}
	}
}
