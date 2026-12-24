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
	"testing/fstest"

	"software.drimotta.dev/repertorio/internal/server"
	"software.drimotta.dev/repertorio/internal/song"
	"software.drimotta.dev/repertorio/internal/store"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatalf("OpenSQLite failed: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.SeedIfEmpty(context.Background()); err != nil {
		t.Fatalf("SeedIfEmpty failed: %v", err)
	}

	staticFS := fstest.MapFS{
		"styles.css": &fstest.MapFile{Data: []byte("body { color: #0B2538; }")},
	}
	return server.New(st, staticFS).Handler()
}

func TestServer_CleanPageRoutes(t *testing.T) {
	t.Parallel()
	h := newTestServer(t)

	pageCases := []struct {
		path   string
		lang   string
		cookie string
		wants  []string
	}{
		{
			path:  "/",
			wants: []string{`<html lang="pt-BR">`, `id="song-composer"`, `id="song-list"`},
		},
		{
			path:  "/",
			lang:  "en-US,en;q=0.9",
			wants: []string{`<html lang="en">`, `<title>Repertoire</title>`, `Add song...`},
		},
		{
			path:   "/",
			lang:   "en-US",
			cookie: "es",
			wants:  []string{`<html lang="es">`, `Añadir canción...`},
		},
		{
			path:  "/details",
			wants: []string{`id="details-form"`, `href="/"`},
		},
		{
			path:  "/login",
			wants: []string{`id="login-form"`, `class="page login-page"`},
		},
	}

	for _, tc := range pageCases {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		if tc.lang != "" {
			req.Header.Set("Accept-Language", tc.lang)
		}
		if tc.cookie != "" {
			req.AddCookie(&http.Cookie{Name: "repertorio_lang", Value: tc.cookie})
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s (lang=%q cookie=%q) status = %d, want 200", tc.path, tc.lang, tc.cookie, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
			t.Fatalf("GET %s Content-Type = %q, want text/html", tc.path, ct)
		}
		body := rec.Body.String()
		for _, want := range tc.wants {
			if !strings.Contains(body, want) {
				t.Errorf("GET %s missing %q", tc.path, want)
			}
		}
	}

	// Legacy .html paths should not be served once clean routes are active.
	for _, legacy := range []string{"/index.html", "/details.html", "/login.html"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, legacy, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want 404", legacy, rec.Code)
		}
	}

	// Static assets continue to be served from staticFS.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/styles.css", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "#0B2538") {
		t.Fatalf("GET /styles.css failed: status=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestServer_APILifecycle(t *testing.T) {
	t.Parallel()
	h := newTestServer(t)

	// GET /api/songs returns seeded tracks.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/songs", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/songs status = %d, want 200", rec.Code)
	}
	var listResp struct {
		Songs   []song.Song  `json:"songs"`
		Summary song.Summary `json:"summary"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list response: %v", err)
	}
	if len(listResp.Songs) != len(song.SeedSongs) {
		t.Fatalf("got %d songs, want %d", len(listResp.Songs), len(song.SeedSongs))
	}

	// POST /api/songs creates a new band-scoped song.
	body := bytes.NewBufferString(`{"bandId":"seed-band-1","name":"Pais e Filhos","duration":"5:08","key":"f#m"}`)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/songs", body))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/songs status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var created song.Song
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created song: %v", err)
	}
	if created.Duration != "05:08" || created.Key != "F#m" {
		t.Fatalf("unexpected created song: %+v", created)
	}

	// PATCH /api/songs/{id} updates a field.
	patchBody := bytes.NewBufferString(`{"field":"key","value":"em"}`)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/api/songs/"+created.ID, patchBody))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var updated song.Song
	if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
		t.Fatalf("decode updated song: %v", err)
	}
	if updated.Key != "Em" {
		t.Fatalf("got key %q, want %q", updated.Key, "Em")
	}

	// DELETE /api/songs/{id} removes the song.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/songs/"+created.ID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE status = %d, want 200", rec.Code)
	}

	// POST /api/songs/restore brings it back.
	restoreBytes, _ := json.Marshal(updated)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/songs/restore", bytes.NewReader(restoreBytes)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/songs/restore status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}

	// The demo reset wiped every band's songs, so its route must stay gone.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/songs/reset", nil))
	if rec.Code == http.StatusOK {
		t.Fatalf("POST /api/songs/reset must not exist, got 200")
	}
}

func TestServer_DetailsEndpoints(t *testing.T) {
	t.Parallel()
	h := newTestServer(t)

	// PUT /api/songs/{id}/details updates extended metadata and attachments.
	payload := `{"name":"Caos Honesto","duration":"4:20","key":"em","isCover":true,"coverArtist":"Artista Teste","bpm":"120","tuning":"Drop F#","streamingUrl":"https://open.spotify.com/track/1","lyrics":"Linha 1","notes":"Nota 1","attachments":[{"id":"a1","category":"ideias","name":"Demo","url":"https://drive.google.com/"}]}`
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/songs/seed-1/details", bytes.NewBufferString(payload)))
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT details status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	// GET /api/songs/{id} returns saved details.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/songs/seed-1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET details status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var got song.Details
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode details: %v", err)
	}
	if !got.IsCover || got.CoverArtist != "Artista Teste" || got.Tuning != "Drop F#" || len(got.Attachments) != 1 {
		t.Fatalf("unexpected details response: %+v", got)
	}
}
