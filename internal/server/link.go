// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"software.drimotta.dev/repertorio/internal/link"
	"software.drimotta.dev/repertorio/internal/store"
)

// LinkRepository defines the operations behind the links and files of a song.
type LinkRepository interface {
	ListLinks(ctx context.Context, songID string) ([]link.Link, error)
	CreateLink(ctx context.Context, songID string, in link.Input) (link.Link, error)
	DeleteLink(ctx context.Context, songID, id string) error
}

// registerLinkRoutes mounts the links API. Any member of the song's band can
// use it, as with the rest of the song's details.
func (s *Server) registerLinkRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/songs/{id}/links", s.requireSongAccess(s.withLinks(s.handleListLinks)))
	mux.HandleFunc("POST /api/songs/{id}/links", s.requireSongAccess(s.withLinks(s.handleCreateLink)))
	mux.HandleFunc("DELETE /api/songs/{id}/links/{linkId}", s.requireSongAccess(s.withLinks(s.handleDeleteLink)))
}

// withLinks answers 501 when the repository does not support links.
func (s *Server) withLinks(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.linkRepo == nil {
			writeError(w, http.StatusNotImplemented, "", reqMsg(r, "auth.not_configured"))
			return
		}
		next(w, r)
	}
}

// handleListLinks returns the song's links, oldest first.
func (s *Server) handleListLinks(w http.ResponseWriter, r *http.Request) {
	items, err := s.linkRepo.ListLinks(r.Context(), r.PathValue("id"))
	if err != nil {
		handleRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"links": items})
}

// handleCreateLink attaches a pasted URL to the song.
func (s *Server) handleCreateLink(w http.ResponseWriter, r *http.Request) {
	var in link.Input
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	if user, ok := s.currentUser(r); ok {
		in.CreatedBy = user.ID
	}
	created, err := s.linkRepo.CreateLink(r.Context(), r.PathValue("id"), in)
	if err != nil {
		handleRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

// handleDeleteLink removes a link from the song. Files in Google Drive are
// never touched: they belong to whoever uploaded them.
func (s *Server) handleDeleteLink(w http.ResponseWriter, r *http.Request) {
	err := s.linkRepo.DeleteLink(r.Context(), r.PathValue("id"), r.PathValue("linkId"))
	if errors.Is(err, store.ErrNotFound) {
		// The song was already checked, so only the link can be missing.
		writeError(w, http.StatusNotFound, "", reqMsg(r, "link.not_found"))
		return
	}
	if err != nil {
		handleRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
