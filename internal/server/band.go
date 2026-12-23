// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"software.drimotta.dev/repertorio/internal/auth"
	"software.drimotta.dev/repertorio/internal/i18n"
	"software.drimotta.dev/repertorio/internal/song"
	"software.drimotta.dev/repertorio/internal/store"
)

const roleOwner = "owner"

// BandRepository defines the band membership and invite operations required by
// the band management page and its API.
type BandRepository interface {
	GetBandMembership(ctx context.Context, bandID, userID string) (auth.Membership, error)
	ListBandMemberships(ctx context.Context, bandID string) ([]auth.Membership, error)
	UpdateBandName(ctx context.Context, bandID, name string) (auth.Band, error)
	UpdateBandMember(ctx context.Context, bandID, userID string, in store.BandMemberUpdateInput) (auth.Membership, error)
	RemoveBandMember(ctx context.Context, bandID, userID string) error
	CreateInviteBy(ctx context.Context, bandID, email, createdBy string, ttl time.Duration) (store.Invite, error)
	ListPendingBandInvites(ctx context.Context, bandID string) ([]store.Invite, error)
	ExpireBandInvite(ctx context.Context, bandID, token string) error
	AcceptBandInviteForUser(ctx context.Context, token, userID, stageName, instrument string) (auth.Band, error)
	SetSessionBand(ctx context.Context, token, bandID string) error
}

// bandHandler handles a request already authorized for a band. m is the
// caller's own membership, carrying both the band ID and the caller's role.
type bandHandler func(w http.ResponseWriter, r *http.Request, m auth.Membership)

// registerBandRoutes mounts the band management API. Handlers wrapped in
// ownerOnly additionally require the owner role.
//
// Routes carry the band ID explicitly instead of using the session's active
// band, so switching bands in another tab cannot redirect an edit.
func (s *Server) registerBandRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/bands/{id}", s.requireAuth(s.withMembership(s.handleGetBand)))
	mux.HandleFunc("PUT /api/bands/{id}", s.requireAuth(s.withMembership(s.ownerOnly(s.handleRenameBand))))
	mux.HandleFunc("PUT /api/bands/{id}/members/{userId}", s.requireAuth(s.withMembership(s.handleUpdateBandMember)))
	mux.HandleFunc("DELETE /api/bands/{id}/members/{userId}", s.requireAuth(s.withMembership(s.ownerOnly(s.handleRemoveBandMember))))
	mux.HandleFunc("POST /api/bands/{id}/invites", s.requireAuth(s.withMembership(s.ownerOnly(s.handleCreateBandInvite))))
	mux.HandleFunc("DELETE /api/bands/{id}/invites/{token}", s.requireAuth(s.withMembership(s.ownerOnly(s.handleRevokeBandInvite))))
	// Shortcut that invites to the session's active band.
	mux.HandleFunc("POST /api/invites", s.requireAuth(s.withMembership(s.ownerOnly(s.handleCreateBandInvite))))
	mux.HandleFunc("POST /api/invites/{token}/accept", s.requireAuth(s.handleAcceptBandInvite))
}

// bandMsg translates key using the same locale the page was rendered in.
func (s *Server) bandMsg(r *http.Request, key string) string {
	return i18n.T(s.requestLocale(r), key)
}

// withMembership resolves the caller's membership in the {id} band, falling
// back to the active band on routes without an {id}. Non-members get a 404 so
// band IDs cannot be probed.
func (s *Server) withMembership(next bandHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.bandRepo == nil || s.authRepo == nil {
			writeError(w, http.StatusNotImplemented, "", s.bandMsg(r, "auth.not_configured"))
			return
		}
		user, ok := s.currentUser(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "", s.bandMsg(r, "auth.unauthorized"))
			return
		}
		bandID := r.PathValue("id")
		if bandID == "" {
			active, _, err := s.activeBandID(r, user)
			if err != nil {
				s.writeBandError(w, r, err)
				return
			}
			if active == "" {
				writeError(w, http.StatusBadRequest, "", s.bandMsg(r, "band.no_active"))
				return
			}
			bandID = active
		}
		m, err := s.bandRepo.GetBandMembership(r.Context(), bandID, user.ID)
		if err != nil {
			s.writeBandError(w, r, err)
			return
		}
		next(w, r, m)
	}
}

// ownerOnly rejects callers whose membership does not carry the owner role.
func (s *Server) ownerOnly(next bandHandler) bandHandler {
	return func(w http.ResponseWriter, r *http.Request, m auth.Membership) {
		if m.Role != roleOwner {
			writeError(w, http.StatusForbidden, "", s.bandMsg(r, "band.owner_only"))
			return
		}
		next(w, r, m)
	}
}

// handleGetBand returns the band, its members, and (for owners) open invites.
func (s *Server) handleGetBand(w http.ResponseWriter, r *http.Request, m auth.Membership) {
	bands, err := s.authRepo.ListBandsForUser(r.Context(), m.UserID)
	if err != nil {
		s.writeBandError(w, r, err)
		return
	}
	band := auth.Band{ID: m.BandID, Role: m.Role}
	for _, b := range bands {
		if b.ID == m.BandID {
			band = b
		}
	}
	members, err := s.bandRepo.ListBandMemberships(r.Context(), m.BandID)
	if err != nil {
		s.writeBandError(w, r, err)
		return
	}
	out := map[string]any{"band": band, "members": members}
	// Anyone holding a token can join, so only owners may see open invites.
	if m.Role == roleOwner {
		invites, err := s.bandRepo.ListPendingBandInvites(r.Context(), m.BandID)
		if err != nil {
			s.writeBandError(w, r, err)
			return
		}
		out["invites"] = invites
	}
	writeJSON(w, http.StatusOK, out)
}

// handleRenameBand changes the band's display name.
func (s *Server) handleRenameBand(w http.ResponseWriter, r *http.Request, m auth.Membership) {
	var payload struct {
		Name string `json:"name"`
	}
	if !s.decodeBandBody(w, r, &payload) {
		return
	}
	band, err := s.bandRepo.UpdateBandName(r.Context(), m.BandID, payload.Name)
	if err != nil {
		s.writeBandError(w, r, err)
		return
	}
	band.Role = m.Role
	writeJSON(w, http.StatusOK, band)
}

// handleUpdateBandMember edits a member's stage name, instrument, and role.
// Members may edit their own persona; only owners may edit others or any role.
func (s *Server) handleUpdateBandMember(w http.ResponseWriter, r *http.Request, m auth.Membership) {
	var in store.BandMemberUpdateInput
	if !s.decodeBandBody(w, r, &in) {
		return
	}
	targetID := r.PathValue("userId")
	if m.Role != roleOwner && (targetID != m.UserID || strings.TrimSpace(in.Role) != "") {
		writeError(w, http.StatusForbidden, "", s.bandMsg(r, "band.owner_only"))
		return
	}
	updated, err := s.bandRepo.UpdateBandMember(r.Context(), m.BandID, targetID, in)
	if err != nil {
		s.writeBandError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// handleRemoveBandMember ends a member's access to the band.
func (s *Server) handleRemoveBandMember(w http.ResponseWriter, r *http.Request, m auth.Membership) {
	if err := s.bandRepo.RemoveBandMember(r.Context(), m.BandID, r.PathValue("userId")); err != nil {
		s.writeBandError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleCreateBandInvite creates a single-use invite link bound to the band and
// records which owner created it.
func (s *Server) handleCreateBandInvite(w http.ResponseWriter, r *http.Request, m auth.Membership) {
	inv, err := s.bandRepo.CreateInviteBy(r.Context(), m.BandID, "", m.UserID, 0)
	if err != nil {
		s.writeBandError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":     inv.Token,
		"url":       "/signup/" + inv.Token,
		"bandId":    inv.BandID,
		"bandName":  inv.BandName,
		"createdBy": m.UserID,
		"expiresAt": inv.ExpiresAt,
	})
}

// handleRevokeBandInvite expires one of the band's open invites.
func (s *Server) handleRevokeBandInvite(w http.ResponseWriter, r *http.Request, m auth.Membership) {
	if err := s.bandRepo.ExpireBandInvite(r.Context(), m.BandID, r.PathValue("token")); err != nil {
		s.writeBandError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleAcceptBandInvite adds the signed-in user to the invite's band and makes
// it their active band.
func (s *Server) handleAcceptBandInvite(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "", s.bandMsg(r, "auth.unauthorized"))
		return
	}
	if s.bandRepo == nil {
		writeError(w, http.StatusNotImplemented, "", s.bandMsg(r, "auth.not_configured"))
		return
	}
	var in store.BandMemberUpdateInput
	if !s.decodeBandBody(w, r, &in) {
		return
	}
	band, err := s.bandRepo.AcceptBandInviteForUser(r.Context(), r.PathValue("token"), user.ID, in.StageName, in.Instrument)
	if err != nil {
		s.writeBandError(w, r, err)
		return
	}
	// Joining already succeeded; failing to preselect the band is harmless.
	if c, err := r.Cookie(sessionCookieName); err == nil {
		_ = s.bandRepo.SetSessionBand(r.Context(), c.Value, band.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"band": band})
}

// decodeBandBody parses a JSON body into dst, answering 400 when malformed.
func (s *Server) decodeBandBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "", s.bandMsg(r, "http.bad_request"))
		return false
	}
	return true
}

// writeBandError maps store errors to localized HTTP responses.
func (s *Server) writeBandError(w http.ResponseWriter, r *http.Request, err error) {
	var valErr *song.ValidationError
	status, field, key := http.StatusInternalServerError, "", "http.internal_error"
	switch {
	case errors.As(err, &valErr):
		status, field, key = http.StatusBadRequest, valErr.Field, "http.bad_request"
		if valErr.Field == "name" {
			key = "band.name_required"
		} else if valErr.Field == "role" {
			key = "band.invalid_role"
		}
	case errors.Is(err, store.ErrNotFound):
		status, key = http.StatusNotFound, "band.not_found"
	case errors.Is(err, store.ErrLastOwner):
		status, key = http.StatusConflict, "band.last_owner"
	case errors.Is(err, store.ErrAlreadyBandMember):
		status, key = http.StatusConflict, "band.already_member"
	case errors.Is(err, store.ErrInviteNotFound), errors.Is(err, store.ErrInviteUnbound):
		status, key = http.StatusNotFound, "signup.invite_invalid"
	case errors.Is(err, store.ErrInviteExpired):
		status, key = http.StatusGone, "signup.invite_expired"
	case errors.Is(err, store.ErrInviteUsed):
		status, key = http.StatusGone, "signup.invite_used"
	}
	writeError(w, status, field, s.bandMsg(r, key))
}
