// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"software.drimotta.dev/repertorio/internal/auth"
	"software.drimotta.dev/repertorio/internal/i18n"
	"software.drimotta.dev/repertorio/internal/mailer"
	"software.drimotta.dev/repertorio/internal/store"
)

const (
	minResetPasswordLen = 8
	resetRateMaxReqs    = 5
	resetRateWindow     = 15 * time.Minute
)

// PasswordResetRepository defines the persistence operations required by the
// password recovery HTTP handlers.
type PasswordResetRepository interface {
	CreatePasswordReset(ctx context.Context, email string) (string, auth.User, error)
	ValidatePasswordResetToken(ctx context.Context, token string) (auth.User, error)
	CompletePasswordReset(ctx context.Context, token, newPassword string) error
}

// resetRateLimiter enforces a fixed sliding-window request cap per client IP
// to protect the outbound SMTP relay from automated abuse.
type resetRateLimiter struct {
	mu      sync.Mutex
	maxReqs int
	window  time.Duration
	hits    map[string][]time.Time
}

func newResetRateLimiter(maxReqs int, window time.Duration) *resetRateLimiter {
	return &resetRateLimiter{
		maxReqs: maxReqs,
		window:  window,
		hits:    make(map[string][]time.Time),
	}
}

// allow records an attempt for key and reports whether the caller is still
// within the rate limit window.
func (l *resetRateLimiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	cutoff := now.Add(-l.window)
	prev := l.hits[key]
	kept := prev[:0]
	for _, ts := range prev {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= l.maxReqs {
		l.hits[key] = kept
		return false
	}
	l.hits[key] = append(kept, now)
	return true
}

// handleForgotPassword initiates a password recovery email for the requested
// address. It always returns HTTP 200 OK with an identical payload whether or
// not an account matches the email so callers cannot enumerate registered users.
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

	token, user, err := s.resetRepo.CreatePasswordReset(r.Context(), email)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			log.Printf("create password reset for %q: %v", email, err)
		}
		writeJSON(w, http.StatusOK, sentPayload)
		return
	}

	resetLink := s.buildResetLink(r, token)
	msg := mailer.Message{
		To:      user.Email,
		Subject: i18n.T(locale, "recovery.email_subject"),
		Body:    fmt.Sprintf(i18n.T(locale, "recovery.email_body"), resetLink),
	}
	if err := s.mailer.Send(r.Context(), msg); err != nil {
		// Log SMTP failures server-side while still returning the uniform 200 OK
		// response so transient mail errors cannot be used as an oracle.
		log.Printf("send password recovery email to %q: %v", user.Email, err)
	}

	writeJSON(w, http.StatusOK, sentPayload)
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
	if len(payload.Password) < minResetPasswordLen {
		writeError(w, http.StatusBadRequest, "password", i18n.T(locale, "recovery.password_too_short"))
		return
	}

	if err := s.resetRepo.CompletePasswordReset(r.Context(), payload.Token, payload.Password); err != nil {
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

// buildResetLink constructs the absolute password reset URL.
func (s *Server) buildResetLink(r *http.Request, token string) string {
	return s.absoluteURL(r, "/reset-password/"+url.PathEscape(token))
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

// clientIP extracts the caller IP for rate limiting, preferring the first
// address in X-Forwarded-For when running behind a reverse proxy.
func clientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		return strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}
