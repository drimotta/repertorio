// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"software.drimotta.dev/repertorio/internal/mailer"
	"software.drimotta.dev/repertorio/internal/server"
	"software.drimotta.dev/repertorio/internal/store"
)

type spyMailer struct {
	mu   sync.Mutex
	sent []mailer.Message
}

func (m *spyMailer) Send(_ context.Context, msg mailer.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, msg)
	return nil
}

func (m *spyMailer) messages() []mailer.Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]mailer.Message, len(m.sent))
	copy(out, m.sent)
	return out
}

func TestServer_PasswordRecoveryAntiEnumerationAndResetFlow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatalf("OpenSQLite failed: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	if _, err := st.CreateUser(ctx, "alice@example.com", "", "Alice", "old-password-123"); err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}

	spy := &spyMailer{}
	h := server.New(st, fstest.MapFS{}).
		WithAuthRequired(true).
		WithMailer(spy).
		WithBaseURL("https://repertorio.drimotta.dev").
		Handler()

	// 1. Existing and non-existent emails both return HTTP 200 OK with the
	// exact same response body to prevent account enumeration.
	missingReq := httptest.NewRequest(http.MethodPost, "/api/auth/forgot-password",
		bytes.NewBufferString(`{"email":"ghost@example.com"}`))
	missingReq.RemoteAddr = "203.0.113.10:1234"
	missingRec := httptest.NewRecorder()
	h.ServeHTTP(missingRec, missingReq)

	existingReq := httptest.NewRequest(http.MethodPost, "/api/auth/forgot-password",
		bytes.NewBufferString(`{"email":"alice@example.com"}`))
	existingReq.RemoteAddr = "203.0.113.11:1234"
	existingRec := httptest.NewRecorder()
	h.ServeHTTP(existingRec, existingReq)

	if missingRec.Code != http.StatusOK || existingRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for both requests, got missing=%d existing=%d", missingRec.Code, existingRec.Code)
	}
	if missingRec.Body.String() != existingRec.Body.String() {
		t.Fatalf("anti-enumeration response bodies differ:\n  missing:  %s\n  existing: %s",
			missingRec.Body.String(), existingRec.Body.String())
	}

	// Only the existing user should actually receive an email.
	msgs := spy.messages()
	if len(msgs) != 1 {
		t.Fatalf("sent emails = %d, want 1", len(msgs))
	}
	if msgs[0].To != "alice@example.com" {
		t.Fatalf("email To = %q, want alice@example.com", msgs[0].To)
	}
	if !strings.Contains(msgs[0].Body, "https://repertorio.drimotta.dev/reset-password?token=") {
		t.Fatalf("email body missing reset link:\n%s", msgs[0].Body)
	}

	// Extract token from the sent email link.
	token := extractTokenFromBody(t, msgs[0].Body)

	// 1b. Recovery pages render cleanly for /forgot-password and /reset-password.
	forgotPageRec := httptest.NewRecorder()
	h.ServeHTTP(forgotPageRec, httptest.NewRequest(http.MethodGet, "/forgot-password", nil))
	if forgotPageRec.Code != http.StatusOK || !strings.Contains(forgotPageRec.Body.String(), `id="forgot-form"`) {
		t.Fatalf("GET /forgot-password = %d, expected forgot-form", forgotPageRec.Code)
	}

	resetPageRec := httptest.NewRecorder()
	h.ServeHTTP(resetPageRec, httptest.NewRequest(http.MethodGet, "/reset-password?token="+token, nil))
	if resetPageRec.Code != http.StatusOK || !strings.Contains(resetPageRec.Body.String(), `id="reset-form"`) {
		t.Fatalf("GET /reset-password (valid) = %d, expected reset-form", resetPageRec.Code)
	}

	invalidPageRec := httptest.NewRecorder()
	h.ServeHTTP(invalidPageRec, httptest.NewRequest(http.MethodGet, "/reset-password?token=bogus", nil))
	if invalidPageRec.Code != http.StatusOK || strings.Contains(invalidPageRec.Body.String(), `id="reset-form"`) {
		t.Fatalf("GET /reset-password (invalid) = %d, should not render reset-form", invalidPageRec.Code)
	}

	// 2. Weak password (< 8 chars) is rejected with 400.
	shortRec := httptest.NewRecorder()
	h.ServeHTTP(shortRec, httptest.NewRequest(http.MethodPost, "/api/auth/reset-password",
		bytes.NewBufferString(`{"token":"`+token+`","password":"short"}`)))
	if shortRec.Code != http.StatusBadRequest {
		t.Fatalf("short password reset = %d, want 400", shortRec.Code)
	}

	// 3. Valid reset completes with 200 OK.
	resetRec := httptest.NewRecorder()
	h.ServeHTTP(resetRec, httptest.NewRequest(http.MethodPost, "/api/auth/reset-password",
		bytes.NewBufferString(`{"token":"`+token+`","password":"new-password-456"}`)))
	if resetRec.Code != http.StatusOK {
		t.Fatalf("valid password reset = %d, want 200 (%s)", resetRec.Code, resetRec.Body.String())
	}

	// 4. Reusing the token fails with 400.
	reuseRec := httptest.NewRecorder()
	h.ServeHTTP(reuseRec, httptest.NewRequest(http.MethodPost, "/api/auth/reset-password",
		bytes.NewBufferString(`{"token":"`+token+`","password":"another-password-789"}`)))
	if reuseRec.Code != http.StatusBadRequest {
		t.Fatalf("reused token reset = %d, want 400", reuseRec.Code)
	}

	// 5. User can log in with the new password.
	loginRec := httptest.NewRecorder()
	h.ServeHTTP(loginRec, httptest.NewRequest(http.MethodPost, "/api/auth/login",
		bytes.NewBufferString(`{"email":"alice@example.com","password":"new-password-456"}`)))
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login with new password = %d, want 200 (%s)", loginRec.Code, loginRec.Body.String())
	}
}

func TestServer_ForgotPasswordRateLimiting(t *testing.T) {
	t.Parallel()

	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatalf("OpenSQLite failed: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	h := server.New(st, fstest.MapFS{}).
		WithMailer(&spyMailer{}).
		Handler()

	// Exceeding the per-IP window should return 429 Too Many Requests.
	var lastCode int
	for i := 0; i < 6; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/forgot-password",
			bytes.NewBufferString(`{"email":"someone@example.com"}`))
		req.RemoteAddr = "198.51.100.42:9999"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		lastCode = rec.Code
	}
	if lastCode != http.StatusTooManyRequests {
		t.Fatalf("6th forgot-password request from same IP = %d, want 429", lastCode)
	}
}

func extractTokenFromBody(t *testing.T, body string) string {
	t.Helper()
	for _, field := range strings.Fields(body) {
		if strings.Contains(field, "/reset-password?token=") {
			u, err := url.Parse(field)
			if err != nil {
				t.Fatalf("parse reset URL %q: %v", field, err)
			}
			tok := u.Query().Get("token")
			if tok == "" {
				t.Fatalf("empty token in URL %q", field)
			}
			return tok
		}
	}
	t.Fatalf("no reset URL found in body:\n%s", body)
	return ""
}
