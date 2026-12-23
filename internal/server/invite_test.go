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
	"time"

	"software.drimotta.dev/repertorio/internal/server"
	"software.drimotta.dev/repertorio/internal/store"
)

func TestInviteSignupPageAndSubmitFlow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer st.Close()

	srv := server.New(st, nil).WithAuthRequired(true).WithSecureCookies(false)
	handler := srv.Handler()

	// Invalid token returns 404.
	req := httptest.NewRequest(http.MethodGet, "/signup/does-not-exist", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for invalid invite, got %d", rec.Code)
	}

	// Valid unbound invite renders sign-up form with band name and solo toggle.
	inv, err := st.CreateInvite(ctx, "", "invitee@example.com", time.Hour)
	if err != nil {
		t.Fatalf("CreateInvite: %v", err)
	}
	req = httptest.NewRequest(http.MethodGet, "/signup/"+inv.Token, nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid invite, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `id="signup-band-name"`) || !strings.Contains(body, `id="signup-solo"`) {
		t.Fatalf("expected band name and solo toggle for unbound invite")
	}

	// Submit valid sign-up payload -> 201 + session cookie.
	payload, _ := json.Marshal(map[string]any{
		"name":            "Dana",
		"email":           "invitee@example.com",
		"phone":           "+5511999999999",
		"password":        "Str0ng!Pass",
		"passwordConfirm": "Str0ng!Pass",
		"bandName":        "Dana & The Keys",
		"soloArtist":      false,
	})
	req = httptest.NewRequest(http.MethodPost, "/api/auth/signup/"+inv.Token, bytes.NewReader(payload))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on valid signup, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(rec.Result().Cookies()) == 0 {
		t.Fatalf("expected session cookie to be set after signup")
	}

	// Reusing the same invite link returns 410 Gone (expired at end of process).
	req = httptest.NewRequest(http.MethodGet, "/signup/"+inv.Token, nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusGone {
		t.Fatalf("expected 410 for used invite, got %d", rec.Code)
	}
}
