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
	"software.drimotta.dev/repertorio/internal/store"
)

func loginAs(t *testing.T, h http.Handler, email, password string) *http.Cookie {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"email": email, "password": password})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("login(%s) = %d, want 200 (%s)", email, rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("login(%s) returned no session cookie", email)
	}
	return cookies[0]
}

func TestServer_AdminReturns404ForNonAdmins(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	if _, err := st.CreateUser(ctx, "regular@example.com", "", "Regular", "pass"); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if _, err := st.CreateAdminUser(ctx, "admin@example.com", "", "Admin", "pass"); err != nil {
		t.Fatalf("CreateAdminUser: %v", err)
	}

	h := server.New(st, fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("index")},
		"admin.html": &fstest.MapFile{Data: []byte("admin-ui")},
		"admin.js":   &fstest.MapFile{Data: []byte("console.log('admin')")},
		"admin.css":  &fstest.MapFile{Data: []byte("body{}")},
	}).WithAuthRequired(true).Handler()

	regularCookie := loginAs(t, h, "regular@example.com", "pass")
	adminCookie := loginAs(t, h, "admin@example.com", "pass")

	protectedPaths := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/admin"},
		{http.MethodGet, "/admin/"},
		{http.MethodGet, "/admin.html"},
		{http.MethodGet, "/admin.js"},
		{http.MethodGet, "/admin.css"},
		{http.MethodGet, "/api/admin/stats"},
		{http.MethodGet, "/api/admin/users"},
		{http.MethodPost, "/api/admin/users"},
		{http.MethodGet, "/api/admin/bands"},
		{http.MethodGet, "/api/admin/songs"},
	}

	for _, tc := range protectedPaths {
		// 1. Unauthenticated -> 404
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("unauthenticated %s %s = %d, want 404", tc.method, tc.path, rec.Code)
		}

		// 2. Non-admin authenticated user -> 404
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.AddCookie(regularCookie)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("non-admin %s %s = %d, want 404", tc.method, tc.path, rec.Code)
		}
	}

	// 3. Admin user can load /admin and /api/admin/stats.
	adminPageReq := httptest.NewRequest(http.MethodGet, "/admin", nil)
	adminPageReq.AddCookie(adminCookie)
	adminPageRec := httptest.NewRecorder()
	h.ServeHTTP(adminPageRec, adminPageReq)
	if adminPageRec.Code != http.StatusOK {
		t.Fatalf("admin GET /admin = %d, want 200", adminPageRec.Code)
	}
	if !strings.Contains(adminPageRec.Body.String(), `id="admin-shell"`) {
		t.Fatalf("admin GET /admin body missing admin-shell")
	}

	statsReq := httptest.NewRequest(http.MethodGet, "/api/admin/stats", nil)
	statsReq.AddCookie(adminCookie)
	statsRec := httptest.NewRecorder()
	h.ServeHTTP(statsRec, statsReq)
	if statsRec.Code != http.StatusOK {
		t.Fatalf("admin GET /api/admin/stats = %d, want 200", statsRec.Code)
	}
}

func TestServer_AdminCRUDFlows(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	adminUser, err := st.CreateAdminUser(ctx, "admin@example.com", "", "Admin", "pass")
	if err != nil {
		t.Fatalf("CreateAdminUser: %v", err)
	}

	h := server.New(st, fstest.MapFS{
		"admin.html": &fstest.MapFile{Data: []byte("admin")},
	}).WithAuthRequired(true).Handler()

	cookie := loginAs(t, h, "admin@example.com", "pass")
	doReq := func(method, path string, payload any) *httptest.ResponseRecorder {
		t.Helper()
		var body *bytes.Reader
		if payload != nil {
			b, _ := json.Marshal(payload)
			body = bytes.NewReader(b)
		} else {
			body = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, body)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// Users CRUD
	rec := doReq(http.MethodPost, "/api/admin/users", map[string]any{
		"name":     "Joao",
		"email":    "joao@example.com",
		"phone":    "+55 11 98888-7777",
		"password": "S3cret!Pass",
		"isAdmin":  false,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/admin/users = %d (%s)", rec.Code, rec.Body.String())
	}
	var createdUser store.AdminUser
	if err := json.Unmarshal(rec.Body.Bytes(), &createdUser); err != nil {
		t.Fatalf("decode created user: %v", err)
	}

	// Prevent self-deletion.
	if rec := doReq(http.MethodDelete, "/api/admin/users/"+adminUser.ID, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("self delete = %d, want 400", rec.Code)
	}

	// Update created user.
	rec = doReq(http.MethodPut, "/api/admin/users/"+createdUser.ID, map[string]any{
		"name":    "Joao Silva",
		"email":   "joao@example.com",
		"phone":   "+55 11 98888-7777",
		"isAdmin": true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/admin/users/%s = %d (%s)", createdUser.ID, rec.Code, rec.Body.String())
	}

	// Bands CRUD + Memberships
	rec = doReq(http.MethodPost, "/api/admin/bands", map[string]any{
		"name":        "Banda Nova",
		"ownerUserId": createdUser.ID,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/admin/bands = %d (%s)", rec.Code, rec.Body.String())
	}
	var createdBand store.AdminBand
	if err := json.Unmarshal(rec.Body.Bytes(), &createdBand); err != nil {
		t.Fatalf("decode created band: %v", err)
	}

	rec = doReq(http.MethodPut, "/api/admin/bands/"+createdBand.ID+"/members/"+adminUser.ID, map[string]any{
		"role": "member",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT band member = %d (%s)", rec.Code, rec.Body.String())
	}

	rec = doReq(http.MethodGet, "/api/admin/bands/"+createdBand.ID+"/members", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET band members = %d (%s)", rec.Code, rec.Body.String())
	}

	// Songs CRUD
	rec = doReq(http.MethodPost, "/api/admin/songs", map[string]any{
		"bandId":   createdBand.ID,
		"name":     "Pais e Filhos",
		"duration": "05:08",
		"key":      "G",
		"isCover":  true,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/admin/songs = %d (%s)", rec.Code, rec.Body.String())
	}
	var createdSong store.AdminSong
	if err := json.Unmarshal(rec.Body.Bytes(), &createdSong); err != nil {
		t.Fatalf("decode created song: %v", err)
	}

	rec = doReq(http.MethodPut, "/api/admin/songs/"+createdSong.ID, map[string]any{
		"bandId":   createdBand.ID,
		"name":     "Pais e Filhos (Ao Vivo)",
		"duration": "05:12",
		"key":      "G",
		"isCover":  true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/admin/songs = %d (%s)", rec.Code, rec.Body.String())
	}

	// Clean up entities via DELETE endpoints.
	if rec := doReq(http.MethodDelete, "/api/admin/songs/"+createdSong.ID, nil); rec.Code != http.StatusOK {
		t.Fatalf("DELETE song = %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodDelete, "/api/admin/bands/"+createdBand.ID+"/members/"+adminUser.ID, nil); rec.Code != http.StatusOK {
		t.Fatalf("DELETE band member = %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodDelete, "/api/admin/bands/"+createdBand.ID, nil); rec.Code != http.StatusOK {
		t.Fatalf("DELETE band = %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodDelete, "/api/admin/users/"+createdUser.ID, nil); rec.Code != http.StatusOK {
		t.Fatalf("DELETE user = %d (%s)", rec.Code, rec.Body.String())
	}
}
