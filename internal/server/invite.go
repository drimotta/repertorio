// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"software.drimotta.dev/repertorio/internal/auth"
	"software.drimotta.dev/repertorio/internal/store"
	"software.drimotta.dev/repertorio/internal/view"
)

// InviteRepository defines the invite operations required by the invite-only
// sign-up page and registration endpoint.
type InviteRepository interface {
	GetInvite(ctx context.Context, token string) (store.Invite, error)
	AcceptInvite(ctx context.Context, in store.AcceptInviteInput) (auth.User, auth.Band, error)
}

func (s *Server) handleSignupPage(w http.ResponseWriter, r *http.Request) {
	locale := s.requestLocale(r)
	token := r.PathValue("token")
	if s.inviteRepo == nil {
		w.WriteHeader(http.StatusNotFound)
		s.renderPage(w, r, view.SignupInvalidPage(locale, "signup.invite_invalid"))
		return
	}

	inv, err := s.inviteRepo.GetInvite(r.Context(), token)
	if err != nil {
		status := http.StatusNotFound
		msgKey := "signup.invite_invalid"
		if errors.Is(err, store.ErrInviteExpired) {
			status = http.StatusGone
			msgKey = "signup.invite_expired"
		} else if errors.Is(err, store.ErrInviteUsed) {
			status = http.StatusGone
			msgKey = "signup.invite_used"
		}
		w.WriteHeader(status)
		s.renderPage(w, r, view.SignupInvalidPage(locale, msgKey))
		return
	}

	s.renderPage(w, r, view.SignupPage(locale, inv.Token, inv.BandID, inv.BandName, inv.Email))
}

func (s *Server) handleSignupSubmit(w http.ResponseWriter, r *http.Request) {
	if s.inviteRepo == nil || s.authRepo == nil {
		writeError(w, http.StatusNotImplemented, "", reqMsg(r, "auth.not_configured"))
		return
	}

	token := r.PathValue("token")
	var payload struct {
		Name            string `json:"name"`
		Email           string `json:"email"`
		Phone           string `json:"phone"`
		Password        string `json:"password"`
		PasswordConfirm string `json:"passwordConfirm"`
		BandName        string `json:"bandName"`
		SoloArtist      bool   `json:"soloArtist"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "signup.invalid_request"))
		return
	}

	user, band, err := s.inviteRepo.AcceptInvite(r.Context(), store.AcceptInviteInput{
		Token:           token,
		Name:            payload.Name,
		Email:           payload.Email,
		Phone:           payload.Phone,
		Password:        payload.Password,
		PasswordConfirm: payload.PasswordConfirm,
		BandName:        payload.BandName,
		SoloArtist:      payload.SoloArtist,
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInviteNotFound):
			writeError(w, http.StatusNotFound, "", reqMsg(r, "signup.invite_invalid"))
		case errors.Is(err, store.ErrInviteExpired):
			writeError(w, http.StatusGone, "", reqMsg(r, "signup.invite_expired"))
		case errors.Is(err, store.ErrInviteUsed):
			writeError(w, http.StatusGone, "", reqMsg(r, "signup.invite_used"))
		case errors.Is(err, store.ErrPasswordMismatch):
			writeError(w, http.StatusBadRequest, "passwordConfirm", reqMsg(r, "signup.password_mismatch"))
		case errors.Is(err, auth.ErrWeakPassword):
			writeError(w, http.StatusBadRequest, "password", reqMsg(r, "signup.password_weak"))
		case errors.Is(err, store.ErrBandNameRequired):
			writeError(w, http.StatusBadRequest, "bandName", reqMsg(r, "signup.band_required"))
		default:
			writeError(w, http.StatusBadRequest, "", err.Error())
		}
		return
	}

	sessionToken, err := s.authRepo.CreateSession(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "", reqMsg(r, "auth.session_error"))
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sessionToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})

	writeJSON(w, http.StatusCreated, map[string]any{
		"user":  user,
		"bands": []auth.Band{band},
	})
}

// handleCreateBandMateInvite creates a 6-character invite bound to the
// authenticated user's current band and records the creator's user ID.
func (s *Server) handleCreateBandMateInvite(w http.ResponseWriter, r *http.Request) {
	st, ok := s.inviteRepo.(*store.SQLiteStore)
	if !ok || s.authRepo == nil {
		writeError(w, http.StatusNotImplemented, "", reqMsg(r, "auth.not_configured"))
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "", reqMsg(r, "auth.unauthorized"))
		return
	}
	bands, err := s.authRepo.ListBandsForUser(r.Context(), user.ID)
	if err != nil || len(bands) == 0 {
		writeError(w, http.StatusBadRequest, "", "No band assigned to your account.")
		return
	}
	inv, err := st.CreateInviteBy(r.Context(), bands[0].ID, "", user.ID, 0)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "", "Failed to create invite.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":     inv.Token,
		"url":       "/signup/" + inv.Token,
		"bandId":    inv.BandID,
		"bandName":  inv.BandName,
		"createdBy": user.ID,
		"expiresAt": inv.ExpiresAt,
	})
}
