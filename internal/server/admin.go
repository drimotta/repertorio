// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"software.drimotta.dev/repertorio/internal/auth"
	"software.drimotta.dev/repertorio/internal/song"
	"software.drimotta.dev/repertorio/internal/store"
	"software.drimotta.dev/repertorio/internal/view"
)

// AdminRepository defines the maintenance CRUD operations exposed under
// /api/admin/* for users with is_admin=true.
type AdminRepository interface {
	AdminGetStats(ctx context.Context) (store.AdminStats, error)

	AdminListUsers(ctx context.Context) ([]store.AdminUser, error)
	AdminCreateUser(ctx context.Context, in store.AdminUserCreateInput) (store.AdminUser, error)
	AdminUpdateUser(ctx context.Context, id string, in store.AdminUserUpdateInput) (store.AdminUser, error)
	AdminDeleteUser(ctx context.Context, id string) error

	AdminListBands(ctx context.Context) ([]store.AdminBand, error)
	AdminCreateBand(ctx context.Context, name, ownerUserID string) (store.AdminBand, error)
	AdminUpdateBand(ctx context.Context, id, name string) (store.AdminBand, error)
	AdminDeleteBand(ctx context.Context, id string) error
	AdminListBandMembers(ctx context.Context, bandID string) ([]store.AdminBandMember, error)
	AdminUpsertBandMember(ctx context.Context, bandID, userID, role string) error
	AdminRemoveBandMember(ctx context.Context, bandID, userID string) error

	AdminListSongs(ctx context.Context) ([]store.AdminSong, error)
	AdminCreateSong(ctx context.Context, in store.AdminSongInput) (store.AdminSong, error)
	AdminUpdateSong(ctx context.Context, id string, in store.AdminSongInput) (store.AdminSong, error)
	AdminDeleteSong(ctx context.Context, id string) error
}

// registerAdminRoutes mounts the templ-rendered /admin UI, its dedicated
// static assets (both logical and fingerprinted paths), and all /api/admin/*
// CRUD endpoints behind requireAdmin (returning 404 for non-admins).
func (s *Server) registerAdminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin", s.requireAdmin(s.handleAdminPage))
	mux.HandleFunc("GET /admin/", s.requireAdmin(s.handleAdminPage))
	// Clean routes only: /admin.html is never exposed.
	mux.HandleFunc("GET /admin.html", http.NotFound)

	// Gate both logical and fingerprinted admin assets behind requireAdmin so
	// the root FileServer cannot leak them to unauthenticated or non-admin callers.
	if s.staticFS != nil {
		assetServer := s.assets.Middleware(http.FileServer(http.FS(s.staticFS)))
		adminAssetHandler := s.requireAdmin(func(w http.ResponseWriter, r *http.Request) {
			assetServer.ServeHTTP(w, r)
		})
		seen := make(map[string]struct{})
		for _, logical := range []string{"/admin.js", "/admin.css"} {
			paths := []string{logical}
			if resolved := s.assets.URL(logical); resolved != "" {
				if idx := strings.IndexByte(resolved, '?'); idx >= 0 {
					resolved = resolved[:idx]
				}
				paths = append(paths, resolved)
			}
			for _, p := range paths {
				if _, dup := seen[p]; dup {
					continue
				}
				seen[p] = struct{}{}
				mux.HandleFunc("GET "+p, adminAssetHandler)
			}
		}
	}

	mux.HandleFunc("GET /api/admin/stats", s.requireAdmin(s.handleAdminStats))

	mux.HandleFunc("GET /api/admin/users", s.requireAdmin(s.handleAdminListUsers))
	mux.HandleFunc("POST /api/admin/users", s.requireAdmin(s.handleAdminCreateUser))
	mux.HandleFunc("PUT /api/admin/users/{id}", s.requireAdmin(s.handleAdminUpdateUser))
	mux.HandleFunc("DELETE /api/admin/users/{id}", s.requireAdmin(s.handleAdminDeleteUser))

	mux.HandleFunc("GET /api/admin/bands", s.requireAdmin(s.handleAdminListBands))
	mux.HandleFunc("POST /api/admin/bands", s.requireAdmin(s.handleAdminCreateBand))
	mux.HandleFunc("PUT /api/admin/bands/{id}", s.requireAdmin(s.handleAdminUpdateBand))
	mux.HandleFunc("DELETE /api/admin/bands/{id}", s.requireAdmin(s.handleAdminDeleteBand))
	mux.HandleFunc("GET /api/admin/bands/{id}/members", s.requireAdmin(s.handleAdminListBandMembers))
	mux.HandleFunc("PUT /api/admin/bands/{id}/members/{userId}", s.requireAdmin(s.handleAdminUpsertBandMember))
	mux.HandleFunc("DELETE /api/admin/bands/{id}/members/{userId}", s.requireAdmin(s.handleAdminRemoveBandMember))

	mux.HandleFunc("GET /api/admin/songs", s.requireAdmin(s.handleAdminListSongs))
	mux.HandleFunc("POST /api/admin/songs", s.requireAdmin(s.handleAdminCreateSong))
	mux.HandleFunc("PUT /api/admin/songs/{id}", s.requireAdmin(s.handleAdminUpdateSong))
	mux.HandleFunc("DELETE /api/admin/songs/{id}", s.requireAdmin(s.handleAdminDeleteSong))

	mux.HandleFunc("GET /api/admin/invites", s.requireAdmin(s.handleAdminListInvites))
	mux.HandleFunc("POST /api/admin/invites", s.requireAdmin(s.handleAdminCreateInvite))
	mux.HandleFunc("DELETE /api/admin/invites/{token}", s.requireAdmin(s.handleAdminExpireInvite))
}

// handleAdminListInvites returns all pending (unused, unexpired) invite tokens.
func (s *Server) handleAdminListInvites(w http.ResponseWriter, r *http.Request) {
	st, ok := s.inviteRepo.(*store.SQLiteStore)
	if !ok {
		writeError(w, http.StatusNotImplemented, "", reqMsg(r, "admin.err_invites_unavailable"))
		return
	}
	items, err := st.ListPendingInvites(r.Context())
	if err != nil {
		handleAdminRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invites": items})
}

// handleAdminExpireInvite immediately expires a pending invite token by hand.
func (s *Server) handleAdminExpireInvite(w http.ResponseWriter, r *http.Request) {
	st, ok := s.inviteRepo.(*store.SQLiteStore)
	if !ok {
		writeError(w, http.StatusNotImplemented, "", reqMsg(r, "admin.err_invites_unavailable"))
		return
	}
	token := r.PathValue("token")
	if err := st.ExpireInvite(r.Context(), token); err != nil {
		if errors.Is(err, store.ErrInviteNotFound) {
			writeError(w, http.StatusNotFound, "", reqMsg(r, "admin.err_invite_not_found"))
			return
		}
		handleAdminRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleAdminCreateInvite generates a new random 6-character invite link,
// optionally bound to an existing band or pre-filled email address.
func (s *Server) handleAdminCreateInvite(w http.ResponseWriter, r *http.Request) {
	if s.inviteRepo == nil {
		writeError(w, http.StatusNotImplemented, "", reqMsg(r, "admin.err_invites_unavailable"))
		return
	}
	var payload struct {
		BandID string `json:"bandId"`
		Email  string `json:"email"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&payload)
	}
	st, ok := s.inviteRepo.(*store.SQLiteStore)
	if !ok {
		writeError(w, http.StatusNotImplemented, "", reqMsg(r, "admin.err_invites_unavailable"))
		return
	}
	var createdBy string
	if u, ok := s.currentUser(r); ok {
		createdBy = u.ID
	}
	inv, err := st.CreateInviteBy(r.Context(), payload.BandID, payload.Email, createdBy, 0)
	if err != nil {
		handleAdminRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":     inv.Token,
		"url":       "/signup/" + inv.Token,
		"bandId":    inv.BandID,
		"bandName":  inv.BandName,
		"email":     inv.Email,
		"expiresAt": inv.ExpiresAt,
	})
}

// requireAdmin enforces that the request belongs to an authenticated user with
// is_admin=true. Non-admins and unauthenticated callers receive 404 Not Found
// so the existence of the maintenance panel is not disclosed.
func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.adminRepo == nil {
			http.NotFound(w, r)
			return
		}
		user, ok := s.currentUser(r)
		if !ok || !user.IsAdmin {
			http.NotFound(w, r)
			return
		}
		ctx := context.WithValue(r.Context(), userContextKey{}, user)
		next(w, r.WithContext(ctx))
	}
}

// handleAdminPage renders the localized templ AdminPage for authenticated admins.
func (s *Server) handleAdminPage(w http.ResponseWriter, r *http.Request) {
	s.renderPage(w, r, view.AdminPage(s.requestLocale(r)))
}

func (s *Server) handleAdminStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.adminRepo.AdminGetStats(r.Context())
	if err != nil {
		handleAdminRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.adminRepo.AdminListUsers(r.Context())
	if err != nil {
		handleAdminRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *Server) handleAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	var in store.AdminUserCreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	created, err := s.adminRepo.AdminCreateUser(r.Context(), in)
	if err != nil {
		handleAdminRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleAdminUpdateUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in store.AdminUserUpdateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	actor, ok := r.Context().Value(userContextKey{}).(auth.User)
	isSelf := ok && actor.ID == id
	if isSelf && !in.IsAdmin {
		writeError(w, http.StatusBadRequest, "isAdmin", reqMsg(r, "admin.err_self_demote"))
		return
	}
	updated, err := s.adminRepo.AdminUpdateUser(r.Context(), id, in)
	if err != nil {
		handleAdminRepoError(w, r, err)
		return
	}
	// A new password ended this session too, so admins changing their own get
	// another one instead of being thrown out of the panel.
	if isSelf && strings.TrimSpace(in.Password) != "" && !s.startSession(w, r, id) {
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if actor, ok := r.Context().Value(userContextKey{}).(auth.User); ok && actor.ID == id {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "admin.err_self_delete"))
		return
	}
	if err := s.adminRepo.AdminDeleteUser(r.Context(), id); err != nil {
		handleAdminRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminListBands(w http.ResponseWriter, r *http.Request) {
	bands, err := s.adminRepo.AdminListBands(r.Context())
	if err != nil {
		handleAdminRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"bands": bands})
}

func (s *Server) handleAdminCreateBand(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Name        string `json:"name"`
		OwnerUserID string `json:"ownerUserId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	created, err := s.adminRepo.AdminCreateBand(r.Context(), payload.Name, payload.OwnerUserID)
	if err != nil {
		handleAdminRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleAdminUpdateBand(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var payload struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	updated, err := s.adminRepo.AdminUpdateBand(r.Context(), id, payload.Name)
	if err != nil {
		handleAdminRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminDeleteBand(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.adminRepo.AdminDeleteBand(r.Context(), id); err != nil {
		handleAdminRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminListBandMembers(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	members, err := s.adminRepo.AdminListBandMembers(r.Context(), id)
	if err != nil {
		handleAdminRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": members})
}

func (s *Server) handleAdminUpsertBandMember(w http.ResponseWriter, r *http.Request) {
	bandID := r.PathValue("id")
	userID := r.PathValue("userId")
	var payload struct {
		Role string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	if err := s.adminRepo.AdminUpsertBandMember(r.Context(), bandID, userID, payload.Role); err != nil {
		handleAdminRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminRemoveBandMember(w http.ResponseWriter, r *http.Request) {
	bandID := r.PathValue("id")
	userID := r.PathValue("userId")
	if err := s.adminRepo.AdminRemoveBandMember(r.Context(), bandID, userID); err != nil {
		handleAdminRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminListSongs(w http.ResponseWriter, r *http.Request) {
	songs, err := s.adminRepo.AdminListSongs(r.Context())
	if err != nil {
		handleAdminRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"songs": songs})
}

func (s *Server) handleAdminCreateSong(w http.ResponseWriter, r *http.Request) {
	var in store.AdminSongInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	created, err := s.adminRepo.AdminCreateSong(r.Context(), in)
	if err != nil {
		handleAdminRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleAdminUpdateSong(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in store.AdminSongInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	updated, err := s.adminRepo.AdminUpdateSong(r.Context(), id, in)
	if err != nil {
		handleAdminRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminDeleteSong(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.adminRepo.AdminDeleteSong(r.Context(), id); err != nil {
		handleAdminRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleAdminRepoError maps store errors to HTTP responses in the caller's
// language. Unexpected errors get a generic message so no internals leak.
func handleAdminRepoError(w http.ResponseWriter, r *http.Request, err error) {
	var valErr *song.ValidationError
	if errors.As(err, &valErr) {
		writeError(w, http.StatusBadRequest, valErr.Field, validationMsg(r, valErr))
		return
	}
	if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, "email", reqMsg(r, "admin.err_conflict"))
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "", reqMsg(r, "admin.err_not_found"))
		return
	}
	writeError(w, http.StatusInternalServerError, "", reqMsg(r, "http.internal_error"))
}
