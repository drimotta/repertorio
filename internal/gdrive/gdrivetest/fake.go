// SPDX-License-Identifier: AGPL-3.0-or-later

// Package gdrivetest provides an in-memory stand-in for the Google OAuth and
// Drive endpoints, so tests run without credentials or network access.
package gdrivetest

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"

	"software.drimotta.dev/repertorio/internal/gdrive"
)

// Credentials the fake accepts.
const (
	ClientID     = "test-client"
	ClientSecret = "test-secret"
	Email        = "rita@gmail.example"
)

// File is a file or folder stored in the fake Drive.
type File struct {
	ID, Name, MIMEType, Parent string
	Content                    []byte
	Shared                     bool
	// Trashed files still exist, but their owner threw them away.
	Trashed bool
}

// Google is a fake Google. Exported fields switch on failures and may be
// changed between requests while holding no other reference to the server.
type Google struct {
	*httptest.Server

	mu       sync.Mutex
	files    []*File
	pending  map[string]*File  // Upload sessions by ID.
	origins  map[string]string // Site allowed to use each session from a browser.
	refresh  map[string]bool   // Live refresh tokens.
	codes    map[string]bool   // Unused authorization codes.
	sequence int

	denyConsent, withholdScope, refuseSharing, storageFull bool
}

// New starts a fake Google; callers must Close it.
func New() *Google {
	g := &Google{pending: map[string]*File{}, origins: map[string]string{}, refresh: map[string]bool{}, codes: map[string]bool{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /auth", g.authorize)
	mux.HandleFunc("POST /token", g.token)
	mux.HandleFunc("POST /revoke", g.revoke)
	mux.HandleFunc("GET /drive/about", g.authorized(g.about))
	mux.HandleFunc("GET /drive/files", g.authorized(g.list))
	mux.HandleFunc("GET /drive/files/generateIds", g.authorized(g.generateID))
	mux.HandleFunc("GET /drive/files/{id}", g.authorized(g.get))
	mux.HandleFunc("POST /drive/files", g.authorized(g.createFolder))
	mux.HandleFunc("POST /drive/files/{id}/permissions", g.authorized(g.share))
	mux.HandleFunc("POST /upload/files", g.authorized(g.startUpload))
	mux.HandleFunc("PUT /upload/session/{id}", g.finishUpload)
	mux.HandleFunc("OPTIONS /upload/session/{id}", g.preflight)
	g.Server = httptest.NewServer(mux)
	return g
}

// Endpoints points a gdrive.Client at the fake.
func (g *Google) Endpoints() gdrive.Endpoints {
	return gdrive.Endpoints{
		Auth:   g.URL + "/auth",
		Token:  g.URL + "/token",
		Revoke: g.URL + "/revoke",
		Drive:  g.URL + "/drive",
		Upload: g.URL + "/upload",
	}
}

// set changes a failure switch under the lock.
func (g *Google) set(field *bool, on bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	*field = on
}

// DenyConsent makes the user press "Cancel" on the consent screen.
func (g *Google) DenyConsent(on bool) { g.set(&g.denyConsent, on) }

// WithholdScope makes the user leave the Drive permission unticked.
func (g *Google) WithholdScope(on bool) { g.set(&g.withholdScope, on) }

// RefuseSharing imitates an organization that forbids link sharing.
func (g *Google) RefuseSharing(on bool) { g.set(&g.refuseSharing, on) }

// FillStorage makes uploads fail because the account has no space left.
func (g *Google) FillStorage(on bool) { g.set(&g.storageFull, on) }

// RevokeAll removes the app's access, as a user can from their Google Account.
func (g *Google) RevokeAll() {
	g.mu.Lock()
	defer g.mu.Unlock()
	clear(g.refresh)
}

// LiveTokens counts the refresh tokens that still work.
func (g *Google) LiveTokens() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.refresh)
}

// Files returns a copy of everything stored, folders included.
func (g *Google) Files() []File {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]File, 0, len(g.files))
	for _, f := range g.files {
		out = append(out, *f)
	}
	return out
}

// Code issues an authorization code, as if the user had just consented.
func (g *Google) Code() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	code := g.nextID("code")
	g.codes[code] = true
	return code
}

// nextID returns a new identifier. Callers hold the lock.
func (g *Google) nextID(kind string) string {
	g.sequence++
	return fmt.Sprintf("%s-%d", kind, g.sequence)
}

func (g *Google) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	back := url.Values{"state": {q.Get("state")}}
	g.mu.Lock()
	deny := g.denyConsent
	g.mu.Unlock()
	if deny {
		back.Set("error", "access_denied")
	} else {
		back.Set("code", g.Code())
	}
	http.Redirect(w, r, q.Get("redirect_uri")+"?"+back.Encode(), http.StatusFound)
}

func (g *Google) token(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if r.FormValue("client_id") != ClientID || r.FormValue("client_secret") != ClientSecret {
		reply(w, http.StatusUnauthorized, map[string]any{"error": "invalid_client"})
		return
	}
	scope := gdrive.Scope
	if g.withholdScope {
		scope = "openid"
	}
	body := map[string]any{"access_token": g.nextID("access"), "expires_in": 3599, "token_type": "Bearer", "scope": scope}
	switch r.FormValue("grant_type") {
	case "authorization_code":
		code := r.FormValue("code")
		if !g.codes[code] || r.FormValue("redirect_uri") == "" {
			reply(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant"})
			return
		}
		delete(g.codes, code)
		token := g.nextID("refresh")
		g.refresh[token] = true
		body["refresh_token"] = token
	case "refresh_token":
		if !g.refresh[r.FormValue("refresh_token")] {
			reply(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant"})
			return
		}
	default:
		reply(w, http.StatusBadRequest, map[string]any{"error": "unsupported_grant_type"})
		return
	}
	reply(w, http.StatusOK, body)
}

func (g *Google) revoke(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	token := r.FormValue("token")
	if !g.refresh[token] {
		reply(w, http.StatusBadRequest, map[string]any{"error": "invalid_token"})
		return
	}
	delete(g.refresh, token)
	reply(w, http.StatusOK, map[string]any{})
}

// authorized rejects Drive calls without an access token from the fake. Like
// Google, it hands out a different one each time.
func (g *Google) authorized(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer access") {
			fail(w, http.StatusUnauthorized, "authError")
			return
		}
		next(w, r)
	}
}

func (g *Google) about(w http.ResponseWriter, r *http.Request) {
	if r.FormValue("fields") == "" {
		fail(w, http.StatusBadRequest, "required")
		return
	}
	reply(w, http.StatusOK, map[string]any{"user": map[string]string{"emailAddress": Email}})
}

func (g *Google) list(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	found := []map[string]string{}
	for _, f := range g.files {
		if f.MIMEType == "application/vnd.google-apps.folder" && strings.Contains(r.FormValue("q"), "'"+f.Name+"'") {
			found = append(found, map[string]string{"id": f.ID})
		}
	}
	reply(w, http.StatusOK, map[string]any{"files": found})
}

func (g *Google) createFolder(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name, MIMEType string }
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "badRequest")
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	f := &File{ID: g.nextID("folder"), Name: in.Name, MIMEType: in.MIMEType}
	g.files = append(g.files, f)
	reply(w, http.StatusOK, map[string]string{"id": f.ID})
}

func (g *Google) startUpload(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID, Name string
		Parents  []string
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.Parents) != 1 || r.FormValue("uploadType") != "resumable" {
		fail(w, http.StatusBadRequest, "badRequest")
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.storageFull {
		fail(w, http.StatusForbidden, "storageQuotaExceeded")
		return
	}
	if in.ID == "" {
		in.ID = g.nextID("file")
	}
	if g.stored(in.ID) != nil {
		fail(w, http.StatusConflict, "fileIdInUse")
		return
	}
	f := &File{ID: in.ID, Name: in.Name, MIMEType: r.Header.Get("X-Upload-Content-Type"), Parent: in.Parents[0]}
	g.pending[f.ID] = f
	g.origins[f.ID] = r.Header.Get("Origin")
	w.Header().Set("Location", g.URL+"/upload/session/"+f.ID)
	w.WriteHeader(http.StatusOK)
}

func (g *Google) generateID(w http.ResponseWriter, _ *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	reply(w, http.StatusOK, map[string]any{"ids": []string{g.nextID("file")}})
}

func (g *Google) get(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if f := g.stored(r.PathValue("id")); f != nil {
		reply(w, http.StatusOK, map[string]any{"id": f.ID, "webViewLink": viewLink(f.ID), "trashed": f.Trashed})
		return
	}
	fail(w, http.StatusNotFound, "notFound")
}

// stored returns the file with the given ID, or nil. Callers hold the lock.
func (g *Google) stored(id string) *File {
	for _, f := range g.files {
		if f.ID == id {
			return f
		}
	}
	return nil
}

// Trash moves a file to the trash, as its owner can do in Google Drive.
func (g *Google) Trash(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if f := g.stored(id); f != nil {
		f.Trashed = true
	}
}

// viewLink is the address that opens a stored file.
func viewLink(id string) string { return "https://drive.google.com/file/d/" + id + "/view" }

// allowOrigin lets a browser use a session only from the site named when the
// session was started, the strictest behavior reported for Google's uploads.
func (g *Google) allowOrigin(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if origin := g.origins[r.PathValue("id")]; origin != "" && origin == r.Header.Get("Origin") {
		w.Header().Set("Access-Control-Allow-Origin", origin)
	}
}

func (g *Google) preflight(w http.ResponseWriter, r *http.Request) {
	g.allowOrigin(w, r)
	w.Header().Set("Access-Control-Allow-Methods", "PUT")
	w.Header().Set("Access-Control-Allow-Headers", "content-type")
}

func (g *Google) finishUpload(w http.ResponseWriter, r *http.Request) {
	g.allowOrigin(w, r)
	content, err := io.ReadAll(r.Body)
	if err != nil || r.ContentLength < 0 {
		fail(w, http.StatusBadRequest, "badRequest")
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	f := g.pending[r.PathValue("id")]
	if f == nil {
		fail(w, http.StatusNotFound, "notFound")
		return
	}
	delete(g.pending, f.ID)
	f.Content = content
	g.files = append(g.files, f)
	reply(w, http.StatusOK, map[string]string{"id": f.ID, "webViewLink": viewLink(f.ID)})
}

func (g *Google) share(w http.ResponseWriter, r *http.Request) {
	var in struct{ Type, Role string }
	_ = json.NewDecoder(r.Body).Decode(&in)
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.refuseSharing {
		fail(w, http.StatusBadRequest, "invalidSharingRequest")
		return
	}
	for _, f := range g.files {
		if f.ID == r.PathValue("id") && in.Type == "anyone" && in.Role == "reader" {
			f.Shared = true
			reply(w, http.StatusOK, map[string]string{"id": "anyoneWithLink"})
			return
		}
	}
	fail(w, http.StatusNotFound, "notFound")
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// fail replies with the error shape of the Drive API.
func fail(w http.ResponseWriter, status int, reason string) {
	reply(w, status, map[string]any{"error": map[string]any{
		"code": status, "message": reason, "errors": []map[string]string{{"domain": "global", "reason": reason}},
	}})
}
