// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"software.drimotta.dev/repertorio/internal/auth"
	"software.drimotta.dev/repertorio/internal/i18n"
	"software.drimotta.dev/repertorio/internal/song"
	"software.drimotta.dev/repertorio/internal/store"
)

const (
	sessionCookieName = "repertorio_session"
)

// reqMsg translates key into the language of the page that sent the request.
func reqMsg(r *http.Request, key string) string {
	return i18n.T(localeFromRequest(r), key)
}

// validationMsg translates a validation error, falling back to its built-in
// text when it carries no catalog key.
func validationMsg(r *http.Request, err *song.ValidationError) string {
	if err.Key == "" {
		return err.Message
	}
	return reqMsg(r, err.Key)
}

type userContextKey struct{}

// AuthRepository defines the user and session operations required by the
// authentication endpoints and session middleware.
type AuthRepository interface {
	AuthenticateUser(ctx context.Context, email, password string) (auth.User, error)
	CreateSession(ctx context.Context, userID string) (string, error)
	GetUserBySession(ctx context.Context, token string) (auth.User, error)
	DeleteSession(ctx context.Context, token string) error
	ListBandsForUser(ctx context.Context, userID string) ([]auth.Band, error)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if s.authRepo == nil {
		writeError(w, http.StatusNotImplemented, "", reqMsg(r, "auth.not_configured"))
		return
	}

	var payload struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusUnauthorized, "", reqMsg(r, "auth.invalid_credentials"))
		return
	}

	refund, ok := s.allowLogin(r, payload.Email)
	if !ok {
		writeError(w, http.StatusTooManyRequests, "", reqMsg(r, "recovery.rate_limited"))
		return
	}
	user, err := s.authRepo.AuthenticateUser(r.Context(), payload.Email, payload.Password)
	if err != nil {
		// Return the exact same status code and message whether the email does
		// not exist or the password is wrong to prevent account enumeration.
		writeError(w, http.StatusUnauthorized, "", reqMsg(r, "auth.invalid_credentials"))
		return
	}
	refund()

	if !s.startSession(w, r, user.ID) {
		return
	}

	bands, _ := s.authRepo.ListBandsForUser(r.Context(), user.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":  user,
		"bands": bands,
	})
}

// startSession signs userID in on this browser. When it cannot, it answers with
// an error and returns false.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, userID string) bool {
	token, err := s.authRepo.CreateSession(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "", reqMsg(r, "auth.session_error"))
		return false
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
	return true
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if s.authRepo != nil {
		if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
			_ = s.authRepo.DeleteSession(r.Context(), c.Value)
		}
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) activeBandID(r *http.Request, user auth.User) (string, []auth.Band, error) {
	bands, err := s.authRepo.ListBandsForUser(r.Context(), user.ID)
	if err != nil {
		return "", nil, err
	}
	if len(bands) == 0 {
		return "", bands, nil
	}
	if len(bands) == 1 {
		return bands[0].ID, bands, nil
	}
	if st, ok := s.authRepo.(*store.SQLiteStore); ok {
		if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
			if saved, err := st.GetSessionBand(r.Context(), c.Value); err == nil && saved != "" {
				for _, b := range bands {
					if b.ID == saved {
						return saved, bands, nil
					}
				}
			}
		}
	}
	return bands[0].ID, bands, nil
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "", reqMsg(r, "auth.unauthorized"))
		return
	}
	currentBandID, bands, _ := s.activeBandID(r, user)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":          user,
		"bands":         bands,
		"currentBandId": currentBandID,
	})
}

func (s *Server) handleSwitchBand(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "", reqMsg(r, "auth.unauthorized"))
		return
	}
	var payload struct {
		BandID string `json:"bandId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	targetID := strings.TrimSpace(payload.BandID)
	bands, err := s.authRepo.ListBandsForUser(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "", reqMsg(r, "http.internal_error"))
		return
	}
	found := false
	for _, b := range bands {
		if b.ID == targetID {
			found = true
			break
		}
	}
	if !found {
		writeError(w, http.StatusForbidden, "", reqMsg(r, "band.not_member"))
		return
	}
	if st, ok := s.authRepo.(*store.SQLiteStore); ok {
		if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
			if err := st.SetSessionBand(r.Context(), c.Value, targetID); err != nil {
				writeError(w, http.StatusInternalServerError, "", reqMsg(r, "http.internal_error"))
				return
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"currentBandId": targetID,
		"bands":         bands,
	})
}

func (s *Server) handleCreateBand(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "", reqMsg(r, "auth.unauthorized"))
		return
	}
	st, ok := s.authRepo.(*store.SQLiteStore)
	if !ok {
		writeError(w, http.StatusNotImplemented, "", reqMsg(r, "auth.not_configured"))
		return
	}
	var payload struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	band, err := st.CreateBand(r.Context(), user.ID, payload.Name)
	if err != nil {
		s.writeBandError(w, r, err)
		return
	}
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		_ = st.SetSessionBand(r.Context(), c.Value, band.ID)
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"band":          band,
		"currentBandId": band.ID,
	})
}

func (s *Server) currentUser(r *http.Request) (auth.User, bool) {
	if u, ok := r.Context().Value(userContextKey{}).(auth.User); ok {
		return u, true
	}
	if s.authRepo == nil {
		return auth.User{}, false
	}
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return auth.User{}, false
	}
	u, err := s.authRepo.GetUserBySession(r.Context(), c.Value)
	if err != nil {
		return auth.User{}, false
	}
	return u, true
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.authRequired {
			next(w, r)
			return
		}
		user, ok := s.currentUser(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "", reqMsg(r, "auth.unauthorized"))
			return
		}
		ctx := context.WithValue(r.Context(), userContextKey{}, user)
		next(w, r.WithContext(ctx))
	}
}
