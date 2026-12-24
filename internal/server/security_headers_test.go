// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"software.drimotta.dev/repertorio/internal/server"
)

func TestServer_SecurityHeaders(t *testing.T) {
	t.Parallel()
	f := newBandFixture(t)
	get := func(h http.Handler, path string) http.Header {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec.Header()
	}
	production := server.New(f.st, nil).WithAuthRequired(true).Handler()

	// Pages, API replies, and errors alike.
	for _, path := range []string{"/login", "/api/auth/me", "/missing"} {
		h := get(production, path)
		for name, want := range map[string]string{
			"X-Content-Type-Options":    "nosniff",
			"X-Frame-Options":           "DENY",
			"Referrer-Policy":           "same-origin",
			"Strict-Transport-Security": "max-age=31536000",
		} {
			if got := h.Get(name); got != want {
				t.Errorf("%s: %s = %q, want %q", path, name, got, want)
			}
		}
		policy := h.Get("Content-Security-Policy")
		for _, want := range []string{
			"default-src 'self'", "frame-ancestors 'none'", "object-src 'none'", "base-uri 'none'", "form-action 'self'",
			// The browser sends files straight to Google Drive.
			"connect-src 'self' https://www.googleapis.com",
			// Only the players of the streaming services may be framed.
			"frame-src https://open.spotify.com https://widget.deezer.com ",
		} {
			if !strings.Contains(policy, want) {
				t.Errorf("%s: policy %q lacks %q", path, policy, want)
			}
		}
		if strings.Contains(policy, "unsafe") {
			t.Errorf("%s: policy %q allows inline code", path, policy)
		}
	}

	if got := get(production, "/confirm-email/x").Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("confirmation page Referrer-Policy = %q, want its stricter no-referrer", got)
	}
	// Browsers remember HSTS, which would break http://localhost for a year.
	if got := get(f.h, "/login").Get("Strict-Transport-Security"); got != "" {
		t.Errorf("development sends HSTS: %q", got)
	}
}
