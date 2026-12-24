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
	"time"

	"software.drimotta.dev/repertorio/internal/auth"
	"software.drimotta.dev/repertorio/internal/i18n"
	"software.drimotta.dev/repertorio/internal/mailer"
	"software.drimotta.dev/repertorio/internal/song"
	"software.drimotta.dev/repertorio/internal/store"
	"software.drimotta.dev/repertorio/internal/view"
)

// AccountRepository defines the operations behind the settings page, where users
// manage their own account.
type AccountRepository interface {
	UpdateProfile(ctx context.Context, userID, name, phone string) (auth.User, error)
	SetUserLocale(ctx context.Context, userID, locale string) error
	ChangePassword(ctx context.Context, userID, keepSession, current, next string) error
	CreateEmailChange(ctx context.Context, userID, newEmail, password string) (token, address string, err error)
	GetEmailChange(ctx context.Context, token string) (string, error)
	ConfirmEmailChange(ctx context.Context, token string) (string, error)
}

// registerAccountRoutes adds the settings page and its API. Confirming an email
// needs no session, because the link may be opened on another device.
func (s *Server) registerAccountRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /settings", s.handleSettingsPage)
	mux.HandleFunc("PUT /api/account/profile", s.requireAccount(s.handleUpdateProfile))
	mux.HandleFunc("PUT /api/account/language", s.requireAccount(s.handleUpdateLanguage))
	mux.HandleFunc("PUT /api/account/password", s.requireAccount(s.handleChangePassword))
	mux.HandleFunc("POST /api/account/email", s.requireAccount(s.handleRequestEmailChange))

	mux.HandleFunc("GET /confirm-email/{token}", s.handleConfirmEmailPage)
	mux.HandleFunc("POST /api/auth/confirm-email", s.handleConfirmEmail)
}

// requireAccount passes the signed-in user to next. Unlike requireAuth, it
// insists on a session even when the server runs without mandatory sign-in,
// since there is no account to manage otherwise.
func (s *Server) requireAccount(next func(http.ResponseWriter, *http.Request, auth.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.accountRepo == nil {
			writeError(w, http.StatusNotImplemented, "", reqMsg(r, "auth.not_configured"))
			return
		}
		user, ok := s.currentUser(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "", reqMsg(r, "auth.unauthorized"))
			return
		}
		next(w, r, user)
	}
}

func (s *Server) handleSettingsPage(w http.ResponseWriter, r *http.Request) {
	s.renderPage(w, r, view.SettingsPage(s.requestLocale(r)))
}

func (s *Server) handleUpdateProfile(w http.ResponseWriter, r *http.Request, user auth.User) {
	var payload struct {
		Name  string `json:"name"`
		Phone string `json:"phone"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	updated, err := s.accountRepo.UpdateProfile(r.Context(), user.ID, payload.Name, payload.Phone)
	if err != nil {
		writeAccountError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": updated})
}

func (s *Server) handleUpdateLanguage(w http.ResponseWriter, r *http.Request, user auth.User) {
	var payload struct {
		Locale string `json:"locale"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	if !i18n.IsSupported(payload.Locale) {
		writeError(w, http.StatusBadRequest, "locale", reqMsg(r, "settings.language_invalid"))
		return
	}
	if err := s.accountRepo.SetUserLocale(r.Context(), user.ID, payload.Locale); err != nil {
		writeAccountError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"locale": payload.Locale})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request, user auth.User) {
	var payload struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
		PasswordConfirm string `json:"passwordConfirm"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	// Mistakes in the new password reveal nothing about the current one, so they
	// are reported before an attempt is counted.
	if payload.NewPassword != payload.PasswordConfirm {
		writeError(w, http.StatusBadRequest, "passwordConfirm", reqMsg(r, "signup.password_mismatch"))
		return
	}
	if err := auth.ValidatePassword(payload.NewPassword); err != nil {
		writeAccountError(w, r, err)
		return
	}
	if !s.allowPasswordAttempt(w, r, user) {
		return
	}

	keep := ""
	if c, err := r.Cookie(sessionCookieName); err == nil {
		keep = c.Value
	}
	if err := s.accountRepo.ChangePassword(r.Context(), user.ID, keep, payload.CurrentPassword, payload.NewPassword); err != nil {
		writeAccountError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleRequestEmailChange emails a confirmation link to the new address. The
// account keeps its current email until that link is used.
func (s *Server) handleRequestEmailChange(w http.ResponseWriter, r *http.Request, user auth.User) {
	if s.mailer == nil {
		writeError(w, http.StatusServiceUnavailable, "", reqMsg(r, "settings.email_unavailable"))
		return
	}
	var payload struct {
		Email           string `json:"email"`
		CurrentPassword string `json:"currentPassword"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	if !s.allowPasswordAttempt(w, r, user) {
		return
	}

	token, address, err := s.accountRepo.CreateEmailChange(r.Context(), user.ID, payload.Email, payload.CurrentPassword)
	if err != nil {
		writeAccountError(w, r, err)
		return
	}
	err = s.mailer.Send(r.Context(), mailer.Message{
		To:      address,
		Subject: reqMsg(r, "settings.confirm_email_subject"),
		Body:    fmt.Sprintf(reqMsg(r, "settings.confirm_email_body"), s.absoluteURL(r, "/confirm-email/"+url.PathEscape(token))),
	})
	if err != nil {
		log.Printf("send email confirmation for user %s: %v", user.ID, err)
		writeError(w, http.StatusBadGateway, "", reqMsg(r, "settings.email_send_failed"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"email": address})
}

// handleConfirmEmailPage shows the address about to be confirmed. It changes
// nothing by itself, because mail scanners open the links they find.
func (s *Server) handleConfirmEmailPage(w http.ResponseWriter, r *http.Request) {
	token, address := r.PathValue("token"), ""
	if s.accountRepo != nil {
		// An empty address makes the page say that the link is not valid.
		address, _ = s.accountRepo.GetEmailChange(r.Context(), token)
	}
	w.Header().Set("Referrer-Policy", "no-referrer")
	s.renderPage(w, r, view.ConfirmEmailPage(s.requestLocale(r), token, address))
}

func (s *Server) handleConfirmEmail(w http.ResponseWriter, r *http.Request) {
	if s.accountRepo == nil {
		writeError(w, http.StatusNotImplemented, "", reqMsg(r, "auth.not_configured"))
		return
	}
	var payload struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	address, err := s.accountRepo.ConfirmEmailChange(r.Context(), payload.Token)
	if err != nil {
		writeAccountError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"email": address})
}

// allowPasswordAttempt limits how often a user can submit their current
// password, answering the request itself once they reach the limit. The password
// and email forms share the count, so neither gives extra guesses.
func (s *Server) allowPasswordAttempt(w http.ResponseWriter, r *http.Request, user auth.User) bool {
	if s.accountLimit.allow(user.ID, time.Now()) {
		return true
	}
	writeError(w, http.StatusTooManyRequests, "", reqMsg(r, "recovery.rate_limited"))
	return false
}

// writeAccountError maps account store errors to a response naming the form
// field at fault. A wrong password is 403 rather than 401, which the browser
// treats as an ended session.
func writeAccountError(w http.ResponseWriter, r *http.Request, err error) {
	var valErr *song.ValidationError
	switch {
	case errors.As(err, &valErr):
		writeError(w, http.StatusBadRequest, valErr.Field, validationMsg(r, valErr))
	case errors.Is(err, store.ErrInvalidPhone):
		writeError(w, http.StatusBadRequest, "phone", reqMsg(r, "signup.phone_invalid"))
	case errors.Is(err, store.ErrWrongPassword):
		writeError(w, http.StatusForbidden, "currentPassword", reqMsg(r, "settings.password_wrong"))
	case errors.Is(err, auth.ErrWeakPassword):
		writeError(w, http.StatusBadRequest, "newPassword", reqMsg(r, "signup.password_weak"))
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "email", reqMsg(r, "signup.email_taken"))
	case errors.Is(err, store.ErrInvalidEmailToken):
		writeError(w, http.StatusBadRequest, "token", reqMsg(r, "settings.confirm_invalid"))
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusUnauthorized, "", reqMsg(r, "auth.unauthorized"))
	default:
		log.Printf("account request: %v", err)
		writeError(w, http.StatusInternalServerError, "", reqMsg(r, "http.internal_error"))
	}
}
