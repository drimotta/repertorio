// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"software.drimotta.dev/repertorio/internal/server"
	"software.drimotta.dev/repertorio/internal/store"
)

// TestServer_APIMessagesFollowLanguageCookie checks that API messages use the
// language chosen in the page rather than the browser's own language.
func TestServer_APIMessagesFollowLanguageCookie(t *testing.T) {
	t.Parallel()

	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatalf("OpenSQLite failed: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	h := server.New(st, fstest.MapFS{}).WithAuthRequired(true).Handler()

	cases := []struct {
		name, method, path, body, want string
	}{
		{"recovery", http.MethodPost, "/api/auth/forgot-password", `{"email":"ghost@example.com"}`, "Se o e-mail estiver cadastrado"},
		{"login", http.MethodPost, "/api/auth/login", `{"email":"ghost@example.com","password":"nope"}`, "E-mail ou senha inválidos."},
		{"session", http.MethodGet, "/api/auth/me", "", "Não autenticado."},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Accept-Language", "en-US,en;q=0.9")
		req.AddCookie(&http.Cookie{Name: "repertorio_lang", Value: "pt-BR"})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s: body = %s, want it to contain %q", tc.name, rec.Body.String(), tc.want)
		}
	}
}
