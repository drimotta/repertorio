// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"software.drimotta.dev/repertorio/internal/server"
	"software.drimotta.dev/repertorio/internal/store"
)

func TestServer_StaticAssetVersioning(t *testing.T) {
	t.Parallel()

	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatalf("OpenSQLite failed: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.SeedIfEmpty(context.Background()); err != nil {
		t.Fatalf("SeedIfEmpty failed: %v", err)
	}

	makeHandler := func(cssBody string) http.Handler {
		staticFS := fstest.MapFS{
			"styles.css": &fstest.MapFile{Data: []byte(cssBody)},
			"i18n.js":    &fstest.MapFile{Data: []byte("console.log('i18n');")},
			"store.js":   &fstest.MapFile{Data: []byte("console.log('store');")},
			"app.js":     &fstest.MapFile{Data: []byte("console.log('app');")},
		}
		return server.New(st, staticFS).Handler()
	}

	h1 := makeHandler("body { color: #0B2538; }")
	h2 := makeHandler("body { color: #00A9FF; }")

	rec1 := httptest.NewRecorder()
	h1.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec1.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rec1.Code)
	}
	body1 := rec1.Body.String()

	// Rendered HTML must append ?v=<12-hex-chars> to stylesheet and scripts.
	cssRe := regexp.MustCompile(`/styles\.css\?v=([0-9a-f]{12})`)
	match1 := cssRe.FindStringSubmatch(body1)
	if len(match1) != 2 {
		t.Fatalf("expected versioned /styles.css?v=<hash> in HTML, got:\n%s", body1)
	}
	for _, script := range []string{"i18n.js", "store.js", "app.js"} {
		re := regexp.MustCompile(`/` + regexp.QuoteMeta(script) + `\?v=[0-9a-f]{12}`)
		if !re.MatchString(body1) {
			t.Errorf("expected versioned /%s?v=<hash> in HTML", script)
		}
	}

	// Changing file contents must produce a different hash.
	rec2 := httptest.NewRecorder()
	h2.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/", nil))
	match2 := cssRe.FindStringSubmatch(rec2.Body.String())
	if len(match2) != 2 {
		t.Fatalf("expected versioned /styles.css?v=<hash> in second HTML")
	}
	if match1[1] == match2[1] {
		t.Fatalf("expected different hashes when styles.css content changes, both got %q", match1[1])
	}

	// Matching ?v=<hash> receives long-lived immutable Cache-Control.
	assetRec := httptest.NewRecorder()
	h1.ServeHTTP(assetRec, httptest.NewRequest(http.MethodGet, "/styles.css?v="+match1[1], nil))
	if assetRec.Code != http.StatusOK {
		t.Fatalf("GET versioned styles.css status = %d, want 200", assetRec.Code)
	}
	if cc := assetRec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("versioned asset Cache-Control = %q, want immutable", cc)
	}

	// Unversioned or stale-version asset requests receive no-cache.
	unverRec := httptest.NewRecorder()
	h1.ServeHTTP(unverRec, httptest.NewRequest(http.MethodGet, "/styles.css", nil))
	if cc := unverRec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("unversioned asset Cache-Control = %q, want %q", cc, "no-cache")
	}

	staleRec := httptest.NewRecorder()
	h1.ServeHTTP(staleRec, httptest.NewRequest(http.MethodGet, "/styles.css?v=000000000000", nil))
	if cc := staleRec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("stale-version asset Cache-Control = %q, want %q", cc, "no-cache")
	}
}

func TestServer_ManifestHashedFilenames(t *testing.T) {
	t.Parallel()

	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatalf("OpenSQLite failed: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.SeedIfEmpty(context.Background()); err != nil {
		t.Fatalf("SeedIfEmpty failed: %v", err)
	}

	staticFS := fstest.MapFS{
		"manifest.json": &fstest.MapFile{Data: []byte(`{
			"/styles.css": "/styles-ABCD1234.css",
			"/i18n.js": "/i18n-11112222.js",
			"/store.js": "/store-33334444.js",
			"/app.js": "/app-55556666.js"
		}`)},
		"styles-ABCD1234.css": &fstest.MapFile{Data: []byte("body{color:#0b2538}")},
		"i18n-11112222.js":    &fstest.MapFile{Data: []byte("console.log(1)")},
		"store-33334444.js":   &fstest.MapFile{Data: []byte("console.log(2)")},
		"app-55556666.js":     &fstest.MapFile{Data: []byte("console.log(3)")},
		"fonts/sample.otf":    &fstest.MapFile{Data: []byte("FONT")},
	}
	h := server.New(st, staticFS).Handler()

	// Rendered HTML replaces logical URLs with fingerprinted filenames.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`href="/styles-ABCD1234.css"`,
		`src="/i18n-11112222.js"`,
		`src="/store-33334444.js"`,
		`src="/app-55556666.js"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET / missing fingerprinted asset URL %q", want)
		}
	}

	// Fingerprinted assets receive immutable Cache-Control.
	cssRec := httptest.NewRecorder()
	h.ServeHTTP(cssRec, httptest.NewRequest(http.MethodGet, "/styles-ABCD1234.css", nil))
	if cssRec.Code != http.StatusOK {
		t.Fatalf("GET /styles-ABCD1234.css status = %d, want 200", cssRec.Code)
	}
	if cc := cssRec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("fingerprinted CSS Cache-Control = %q, want immutable", cc)
	}

	// Internal manifest.json must not be exposed publicly.
	manifestRec := httptest.NewRecorder()
	h.ServeHTTP(manifestRec, httptest.NewRequest(http.MethodGet, "/manifest.json", nil))
	if manifestRec.Code != http.StatusNotFound {
		t.Errorf("GET /manifest.json status = %d, want 404", manifestRec.Code)
	}
}
