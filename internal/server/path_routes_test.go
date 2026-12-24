// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestServer_PathRoutes checks that pages are addressed by path and that links
// shared or emailed before that change still work.
func TestServer_PathRoutes(t *testing.T) {
	t.Parallel()
	h := newTestServer(t)
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	rec := get("/details/abc-1")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `data-song-id="abc-1"`) {
		t.Fatalf("GET /details/abc-1 = %d, want the page of song abc-1", rec.Code)
	}

	// Signing in from an invite leads back to it; a plain sign-in leads home.
	for path, want := range map[string]string{
		"/login/signup/tok1": `data-next="/signup/tok1"`,
		"/login":             `data-next="/"`,
	} {
		if body := get(path).Body.String(); !strings.Contains(body, want) {
			t.Errorf("GET %s missing %q", path, want)
		}
	}

	for path, want := range map[string]string{
		"/details?id=abc-1":         "/details/abc-1",
		"/details?id=%2F%2Fevil.io": "/details/%2F%2Fevil.io",
		"/details":                  "/",
		"/reset-password?token=tok": "/reset-password/tok",
		"/reset-password":           "/forgot-password",
	} {
		rec := get(path)
		if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != want {
			t.Errorf("GET %s = %d to %q, want 301 to %q", path, rec.Code, rec.Header().Get("Location"), want)
		}
	}
}
