// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestServer_DetailsPagePath checks that a song page is addressed by its path
// and that links shared before that change still lead to it.
func TestServer_DetailsPagePath(t *testing.T) {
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

	for path, want := range map[string]string{
		"/details?id=abc-1":         "/details/abc-1",
		"/details?id=%2F%2Fevil.io": "/details/%2F%2Fevil.io",
		"/details":                  "/",
	} {
		rec := get(path)
		if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != want {
			t.Errorf("GET %s = %d to %q, want 301 to %q", path, rec.Code, rec.Header().Get("Location"), want)
		}
	}
}
