// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"time"

	"software.drimotta.dev/repertorio/internal/gdrive"
	"software.drimotta.dev/repertorio/internal/sealed"
	"software.drimotta.dev/repertorio/internal/store"
)

const (
	driveStateCookie = "repertorio_drive_state"
	// driveStateTTL is how long a user may take on Google's consent screen.
	driveStateTTL = 15 * time.Minute
)

// Outcomes of connecting an account, passed to the details page in its URL so
// details.js can show the matching message.
const (
	driveConnected   = "connected"
	driveDenied      = "denied"
	driveFailed      = "failed"
	driveUnavailable = "unavailable"
)

// GoogleConnectionRepository stores the Google Drive account of each user.
type GoogleConnectionRepository interface {
	GetGoogleConnection(ctx context.Context, userID string) (store.GoogleConnection, error)
	SaveGoogleConnection(ctx context.Context, userID, email, sealedToken string) error
	FlagGoogleReconnect(ctx context.Context, userID, sealedToken string) error
	DeleteGoogleConnection(ctx context.Context, userID string) error
}

// driveIntegration bundles what the Google Drive handlers need.
type driveIntegration struct {
	client    *gdrive.Client
	box       *sealed.Box
	maxUpload int64
}

// WithGoogleDrive turns on Google Drive uploads of up to maxUpload bytes. box
// encrypts the refresh tokens kept in the database.
func (s *Server) WithGoogleDrive(client *gdrive.Client, box *sealed.Box, maxUpload int64) *Server {
	s.drive = &driveIntegration{client: client, box: box, maxUpload: maxUpload}
	return s
}

// driveEnabled reports whether uploads can work on this server.
func (s *Server) driveEnabled() bool {
	return s.drive != nil && s.connRepo != nil && s.linkRepo != nil
}

// registerDriveRoutes mounts the Google Drive connection and upload routes.
func (s *Server) registerDriveRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/google-drive", s.requireAuth(s.handleDriveStatus))
	mux.HandleFunc("DELETE /api/google-drive", s.requireAuth(s.handleDriveDisconnect))
	// These two are opened as pages, so they redirect instead of answering JSON.
	mux.HandleFunc("GET /api/google-drive/connect/{songId}", s.handleDriveConnect)
	mux.HandleFunc("GET "+gdrive.CallbackPath, s.handleDriveCallback)
	mux.HandleFunc("POST /api/songs/{id}/links/upload", s.requireSongAccess(s.handleDriveUpload))
	s.registerDirectUploadRoutes(mux)
}

// tokenOwner and stateOwner name what a sealed value belongs to, so neither can
// be used for another user or in place of the other.
func tokenOwner(userID string) string { return "drive-token:" + userID }
func stateOwner(userID string) string { return "drive-state:" + userID }

// driveState travels in an encrypted cookie while the user is at Google.
type driveState struct {
	Nonce   string `json:"nonce"`
	SongID  string `json:"songId"`
	Expires int64  `json:"expires"`
}

// handleDriveStatus tells the page which Google Drive controls to offer.
func (s *Server) handleDriveStatus(w http.ResponseWriter, r *http.Request) {
	status := struct {
		Configured     bool   `json:"configured"`
		Connected      bool   `json:"connected"`
		NeedsReconnect bool   `json:"needsReconnect"`
		Email          string `json:"email"`
		MaxUploadBytes int64  `json:"maxUploadBytes"`
	}{}
	user, ok := s.currentUser(r)
	if !ok || !s.driveEnabled() {
		writeJSON(w, http.StatusOK, status)
		return
	}
	status.Configured = true
	status.MaxUploadBytes = s.drive.maxUpload

	conn, err := s.connRepo.GetGoogleConnection(r.Context(), user.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		handleRepoError(w, r, err)
		return
	}
	if err == nil {
		status.Connected = true
		status.NeedsReconnect = conn.NeedsReconnect
		status.Email = conn.Email
	}
	writeJSON(w, http.StatusOK, status)
}

// redirectToSong sends the browser back to the song it came from with the
// outcome of connecting. The outcome goes in the fragment because it is a
// one-time message for drive.js, not part of the page's address.
func redirectToSong(w http.ResponseWriter, r *http.Request, songID, outcome string) {
	http.Redirect(w, r, "/details/"+url.PathEscape(songID)+"#drive="+outcome, http.StatusFound)
}

// handleDriveConnect sends the user to Google's consent screen.
func (s *Server) handleDriveConnect(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	songID := r.PathValue("songId")
	if !s.driveEnabled() {
		redirectToSong(w, r, songID, driveUnavailable)
		return
	}
	state := driveState{Nonce: rand.Text(), SongID: songID, Expires: time.Now().Add(driveStateTTL).Unix()}
	raw, err := json.Marshal(state)
	if err != nil {
		redirectToSong(w, r, songID, driveFailed)
		return
	}
	s.setDriveStateCookie(w, s.drive.box.Seal(string(raw), stateOwner(user.ID)), int((2 * driveStateTTL).Seconds()))
	http.Redirect(w, r, s.drive.client.AuthURL(state.Nonce), http.StatusFound)
}

// setDriveStateCookie stores or, with a negative maxAge, clears the state. Lax
// lets the cookie through on the redirect back from Google.
func (s *Server) setDriveStateCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     driveStateCookie,
		Value:    value,
		Path:     gdrive.CallbackPath,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   s.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

// readDriveState opens the state cookie of userID.
func (s *Server) readDriveState(r *http.Request, userID string) (driveState, bool) {
	var state driveState
	c, err := r.Cookie(driveStateCookie)
	if err != nil {
		return state, false
	}
	raw, err := s.drive.box.Open(c.Value, stateOwner(userID))
	if err != nil {
		return state, false
	}
	return state, json.Unmarshal([]byte(raw), &state) == nil
}

// handleDriveCallback finishes connecting once Google sends the user back. The
// state proves that this browser and user started the flow: without it, an
// attacker could trick someone into uploading to the attacker's Drive.
func (s *Server) handleDriveCallback(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	if !s.driveEnabled() {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	s.setDriveStateCookie(w, "", -1)
	state, ok := s.readDriveState(r, user.ID)
	if !ok {
		// Without a trustworthy state there is no song to go back to.
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	query := r.URL.Query()
	if subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(state.Nonce)) != 1 || time.Now().Unix() >= state.Expires {
		redirectToSong(w, r, state.SongID, driveFailed)
		return
	}
	redirectToSong(w, r, state.SongID, s.finishDriveConnect(r.Context(), user.ID, query))
}

// finishDriveConnect stores the access granted at Google and returns the
// outcome to show.
func (s *Server) finishDriveConnect(ctx context.Context, userID string, query url.Values) string {
	if query.Get("error") == "access_denied" {
		return driveDenied
	}
	grant, err := s.drive.client.Exchange(ctx, query.Get("code"))
	if errors.Is(err, gdrive.ErrScopeDenied) {
		return driveDenied
	}
	if err != nil {
		log.Printf("connect Google Drive: %v", err)
		return driveFailed
	}
	token := s.drive.box.Seal(grant.RefreshToken, tokenOwner(userID))
	if err := s.connRepo.SaveGoogleConnection(ctx, userID, grant.Email, token); err != nil {
		log.Printf("save Google Drive connection: %v", err)
		return driveFailed
	}
	return driveConnected
}

// handleDriveDisconnect forgets the account and asks Google to withdraw access.
// The local token goes away even when Google cannot be reached; "revoked" then
// tells the user to finish in their Google Account.
func (s *Server) handleDriveDisconnect(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok || !s.driveEnabled() {
		writeError(w, http.StatusNotImplemented, "", reqMsg(r, "drive.unavailable"))
		return
	}
	conn, err := s.connRepo.GetGoogleConnection(r.Context(), user.ID)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, map[string]bool{"revoked": true})
		return
	}
	if err != nil {
		handleRepoError(w, r, err)
		return
	}
	token, err := s.drive.box.Open(conn.SealedToken, tokenOwner(user.ID))
	if err == nil {
		err = s.drive.client.Revoke(r.Context(), token)
	}
	if err != nil {
		log.Printf("revoke Google Drive access: %v", err)
	}
	if err := s.connRepo.DeleteGoogleConnection(r.Context(), user.ID); err != nil {
		handleRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"revoked": err == nil})
}
