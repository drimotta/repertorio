// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"software.drimotta.dev/repertorio/internal/server"
	"software.drimotta.dev/repertorio/internal/store"
)

func TestServer_SessionAuthAndGating(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatalf("OpenSQLite failed: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.SeedIfEmpty(ctx); err != nil {
		t.Fatalf("SeedIfEmpty failed: %v", err)
	}
	if _, err := st.CreateUser(ctx, "alice@example.com", "", "Alice", "correct-password"); err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}

	h := server.New(st, fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("ok")},
		"login.html": &fstest.MapFile{Data: []byte("login")},
	}).WithAuthRequired(true).Handler()

	// 1. Unauthenticated API request is gated (401).
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/songs", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /api/songs = %d, want 401", rec.Code)
	}

	// 2. Failed login: non-existent user vs wrong password return identical status & body.
	badUserRec := httptest.NewRecorder()
	h.ServeHTTP(badUserRec, httptest.NewRequest(http.MethodPost, "/api/auth/login",
		bytes.NewBufferString(`{"email":"ghost@example.com","password":"wrong"}`)))

	badPassRec := httptest.NewRecorder()
	h.ServeHTTP(badPassRec, httptest.NewRequest(http.MethodPost, "/api/auth/login",
		bytes.NewBufferString(`{"email":"alice@example.com","password":"wrong"}`)))

	if badUserRec.Code != http.StatusUnauthorized || badPassRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for both failed logins, got %d and %d", badUserRec.Code, badPassRec.Code)
	}
	if badUserRec.Body.String() != badPassRec.Body.String() {
		t.Fatalf("failed login bodies differ:\n  non-existent: %s\n  bad password: %s",
			badUserRec.Body.String(), badPassRec.Body.String())
	}

	// 3. Valid login sets Secure + HttpOnly session cookie.
	loginRec := httptest.NewRecorder()
	h.ServeHTTP(loginRec, httptest.NewRequest(http.MethodPost, "/api/auth/login",
		bytes.NewBufferString(`{"email":"alice@example.com","password":"correct-password"}`)))
	if loginRec.Code != http.StatusOK {
		t.Fatalf("valid login = %d, want 200 (%s)", loginRec.Code, loginRec.Body.String())
	}

	cookies := loginRec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("expected session cookie on login")
	}
	sessCookie := cookies[0]
	if !sessCookie.HttpOnly || !sessCookie.Secure {
		t.Fatalf("expected HttpOnly and Secure cookie, got HttpOnly=%v Secure=%v",
			sessCookie.HttpOnly, sessCookie.Secure)
	}

	// 4. Authenticated request succeeds.
	authedReq := httptest.NewRequest(http.MethodGet, "/api/songs", nil)
	authedReq.AddCookie(sessCookie)
	authedRec := httptest.NewRecorder()
	h.ServeHTTP(authedRec, authedReq)
	if authedRec.Code != http.StatusOK {
		t.Fatalf("authenticated GET /api/songs = %d, want 200", authedRec.Code)
	}

	// 5. Logout invalidates session.
	logoutReq := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	logoutReq.AddCookie(sessCookie)
	logoutRec := httptest.NewRecorder()
	h.ServeHTTP(logoutRec, logoutReq)
	if logoutRec.Code != http.StatusOK {
		t.Fatalf("logout = %d, want 200", logoutRec.Code)
	}

	afterLogoutReq := httptest.NewRequest(http.MethodGet, "/api/songs", nil)
	afterLogoutReq.AddCookie(sessCookie)
	afterLogoutRec := httptest.NewRecorder()
	h.ServeHTTP(afterLogoutRec, afterLogoutReq)
	if afterLogoutRec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /api/songs after logout = %d, want 401", afterLogoutRec.Code)
	}
}
