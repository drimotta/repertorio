// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"encoding/json"
	"net/http"

	"software.drimotta.dev/repertorio/internal/auth"
	"software.drimotta.dev/repertorio/internal/i18n"
)

const (
	sessionCookieName = "repertorio_session"
)

func reqMsg(r *http.Request, key string) string {
	return i18n.T(i18n.ResolveLocale(r.Header.Get("Accept-Language")), key)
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

	user, err := s.authRepo.AuthenticateUser(r.Context(), payload.Email, payload.Password)
	if err != nil {
		// Return the exact same status code and message whether the email does
		// not exist or the password is wrong to prevent account enumeration.
		writeError(w, http.StatusUnauthorized, "", reqMsg(r, "auth.invalid_credentials"))
		return
	}

	token, err := s.authRepo.CreateSession(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "", reqMsg(r, "auth.session_error"))
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})

	bands, _ := s.authRepo.ListBandsForUser(r.Context(), user.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":  user,
		"bands": bands,
	})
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

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "", "Não autenticado.")
		return
	}
	bands, _ := s.authRepo.ListBandsForUser(r.Context(), user.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":  user,
		"bands": bands,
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
			writeError(w, http.StatusUnauthorized, "", "Não autenticado.")
			return
		}
		ctx := context.WithValue(r.Context(), userContextKey{}, user)
		next(w, r.WithContext(ctx))
	}
}
