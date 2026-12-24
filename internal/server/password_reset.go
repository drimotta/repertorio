// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"software.drimotta.dev/repertorio/internal/auth"
	"software.drimotta.dev/repertorio/internal/i18n"
	"software.drimotta.dev/repertorio/internal/mailer"
	"software.drimotta.dev/repertorio/internal/store"
)

const (
	resetRateMaxReqs = 5
)

// PasswordResetRepository defines the persistence operations required by the
// password recovery HTTP handlers.
type PasswordResetRepository interface {
	CreatePasswordReset(ctx context.Context, email string) (string, auth.User, error)
	ValidatePasswordResetToken(ctx context.Context, token string) (auth.User, error)
	CompletePasswordReset(ctx context.Context, token, newPassword string) error
}

// handleForgotPassword initiates a password recovery email for the requested
// address. It always returns HTTP 200 OK with an identical payload, before looking
// for the account, so callers cannot enumerate registered users.
func (s *Server) handleForgotPassword(w http.ResponseWriter, r *http.Request) {
	locale := s.requestLocale(r)

	if s.resetLimiter != nil && !s.resetLimiter.allow(clientIP(r), time.Now()) {
		writeError(w, http.StatusTooManyRequests, "", i18n.T(locale, "recovery.rate_limited"))
		return
	}

	var payload struct {
		Email string `json:"email"`
	}
	_ = json.NewDecoder(r.Body).Decode(&payload)

	sentPayload := map[string]any{
		"ok":      true,
		"message": i18n.T(locale, "recovery.sent"),
	}

	email := strings.TrimSpace(payload.Email)
	if email == "" || s.resetRepo == nil || s.mailer == nil {
		if s.mailer == nil {
			log.Printf("password recovery requested but SMTP mailer is not configured")
		}
		writeJSON(w, http.StatusOK, sentPayload)
		return
	}

	// The request must not be used after the reply, so read it now.
	linkBase := s.absoluteURL(r, "/reset-password/")
	// Only real accounts get a link and an email, which takes time. Doing that
	// after the reply keeps the delay from revealing who has an account.
	if !s.background.start(func(ctx context.Context) { s.sendPasswordReset(ctx, email, locale, linkBase) }) {
		log.Printf("password recovery skipped: too many emails being sent")
	}
	writeJSON(w, http.StatusOK, sentPayload)
}

// sendPasswordReset emails a reset link, made by adding the token to linkBase, if
// email belongs to an account. Failures are only logged, as the reply is gone.
func (s *Server) sendPasswordReset(ctx context.Context, email, locale, linkBase string) {
	token, user, err := s.resetRepo.CreatePasswordReset(ctx, email)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			log.Printf("create password reset for %q: %v", email, err)
		}
		return
	}
	msg := mailer.Message{
		To:      user.Email,
		Subject: i18n.T(locale, "recovery.email_subject"),
		Body:    fmt.Sprintf(i18n.T(locale, "recovery.email_body"), linkBase+url.PathEscape(token)),
	}
	if err := s.mailer.Send(ctx, msg); err != nil {
		log.Printf("send password recovery email to %q: %v", user.Email, err)
	}
}

// handleResetPassword validates a recovery token and updates the user's
// password, revoking any existing sessions.
func (s *Server) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	locale := s.requestLocale(r)
	if s.resetRepo == nil {
		writeError(w, http.StatusNotImplemented, "", i18n.T(locale, "auth.not_configured"))
		return
	}

	var payload struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "", i18n.T(locale, "http.bad_request"))
		return
	}

	if err := s.resetRepo.CompletePasswordReset(r.Context(), payload.Token, payload.Password); err != nil {
		if errors.Is(err, auth.ErrWeakPassword) {
			writeError(w, http.StatusBadRequest, "password", i18n.T(locale, "signup.password_weak"))
			return
		}
		if errors.Is(err, store.ErrInvalidResetToken) {
			writeError(w, http.StatusBadRequest, "token", i18n.T(locale, "recovery.invalid_token"))
			return
		}
		writeError(w, http.StatusInternalServerError, "", i18n.T(locale, "http.internal_error"))
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": i18n.T(locale, "recovery.reset_success"),
	})
}

// absoluteURL turns a path of this site into a URL that can be emailed, using
// the configured REPERTORIO_BASE_URL when available and falling back to the
// incoming request's scheme and Host header for local development.
func (s *Server) absoluteURL(r *http.Request, path string) string {
	base := strings.TrimRight(strings.TrimSpace(s.baseURL), "/")
	if base == "" {
		scheme := "https"
		if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
			scheme = strings.TrimSpace(strings.Split(proto, ",")[0])
		} else if r.TLS == nil {
			scheme = "http"
		}
		host := r.Host
		if host == "" {
			host = "localhost:8080"
		}
		base = scheme + "://" + host
	}
	return base + path
}
