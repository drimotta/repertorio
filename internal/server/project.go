// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"errors"
	"net/http"

	"software.drimotta.dev/repertorio/internal/auth"
	"software.drimotta.dev/repertorio/internal/project"
	"software.drimotta.dev/repertorio/internal/song"
	"software.drimotta.dev/repertorio/internal/store"
)

// ProjectRepository defines the operations behind rehearsals, shows, tours,
// their setlists, and venues. Every call is scoped to a band.
type ProjectRepository interface {
	ListProjects(ctx context.Context, bandID string) ([]project.Project, error)
	CreateProject(ctx context.Context, bandID string, in project.Input) (project.Project, error)
	UpdateProject(ctx context.Context, bandID, id string, in project.Input) (project.Project, error)
	DeleteProject(ctx context.Context, bandID, id string) error
	SetSetlist(ctx context.Context, bandID, projectID string, songIDs []string) (project.Project, error)
	ListVenues(ctx context.Context, bandID string) ([]project.Venue, error)
	CreateVenue(ctx context.Context, bandID string, in project.VenueInput) (project.Venue, error)
	UpdateVenue(ctx context.Context, bandID, id string, in project.VenueInput) (project.Venue, error)
	DeleteVenue(ctx context.Context, bandID, id string) error
}

// registerProjectRoutes mounts the project and venue API. Every member of the
// band can read; only owners can change anything.
func (s *Server) registerProjectRoutes(mux *http.ServeMux) {
	member := func(h bandHandler) http.HandlerFunc {
		return s.requireAuth(s.withMembership(s.withProjects(h)))
	}
	owner := func(h bandHandler) http.HandlerFunc { return member(s.ownerOnly(h)) }

	mux.HandleFunc("GET /api/bands/{id}/projects", member(s.handleListProjects))
	mux.HandleFunc("POST /api/bands/{id}/projects", owner(s.handleCreateProject))
	mux.HandleFunc("PUT /api/bands/{id}/projects/{projectId}", owner(s.handleUpdateProject))
	mux.HandleFunc("DELETE /api/bands/{id}/projects/{projectId}", owner(s.handleDeleteProject))
	mux.HandleFunc("PUT /api/bands/{id}/projects/{projectId}/setlist", owner(s.handleSetSetlist))
	mux.HandleFunc("GET /api/bands/{id}/venues", member(s.handleListVenues))
	mux.HandleFunc("POST /api/bands/{id}/venues", owner(s.handleCreateVenue))
	mux.HandleFunc("PUT /api/bands/{id}/venues/{venueId}", owner(s.handleUpdateVenue))
	mux.HandleFunc("DELETE /api/bands/{id}/venues/{venueId}", owner(s.handleDeleteVenue))
}

// withProjects answers 501 when the repository does not support projects.
func (s *Server) withProjects(next bandHandler) bandHandler {
	return func(w http.ResponseWriter, r *http.Request, m auth.Membership) {
		if s.projectRepo == nil {
			writeError(w, http.StatusNotImplemented, "", s.bandMsg(r, "auth.not_configured"))
			return
		}
		next(w, r, m)
	}
}

// handleListProjects returns the band's tours, rehearsals, and shows with their
// setlists.
func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request, m auth.Membership) {
	items, err := s.projectRepo.ListProjects(r.Context(), m.BandID)
	s.respondProject(w, r, http.StatusOK, map[string]any{"projects": items}, err)
}

// handleCreateProject creates a rehearsal, show, or tour.
func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request, m auth.Membership) {
	var in project.Input
	if !s.decodeBandBody(w, r, &in) {
		return
	}
	created, err := s.projectRepo.CreateProject(r.Context(), m.BandID, in)
	s.respondProject(w, r, http.StatusCreated, created, err)
}

// handleUpdateProject replaces a project's fields, leaving its setlist alone.
func (s *Server) handleUpdateProject(w http.ResponseWriter, r *http.Request, m auth.Membership) {
	var in project.Input
	if !s.decodeBandBody(w, r, &in) {
		return
	}
	updated, err := s.projectRepo.UpdateProject(r.Context(), m.BandID, r.PathValue("projectId"), in)
	s.respondProject(w, r, http.StatusOK, updated, err)
}

// handleDeleteProject deletes a project; a tour's stops become standalone.
func (s *Server) handleDeleteProject(w http.ResponseWriter, r *http.Request, m auth.Membership) {
	err := s.projectRepo.DeleteProject(r.Context(), m.BandID, r.PathValue("projectId"))
	s.respondProject(w, r, http.StatusOK, map[string]bool{"ok": true}, err)
}

// handleSetSetlist replaces a project's setlist with the given song order.
func (s *Server) handleSetSetlist(w http.ResponseWriter, r *http.Request, m auth.Membership) {
	var in struct {
		SongIDs []string `json:"songIds"`
	}
	if !s.decodeBandBody(w, r, &in) {
		return
	}
	updated, err := s.projectRepo.SetSetlist(r.Context(), m.BandID, r.PathValue("projectId"), in.SongIDs)
	s.respondProject(w, r, http.StatusOK, updated, err)
}

// handleListVenues returns the places the band can pick from.
func (s *Server) handleListVenues(w http.ResponseWriter, r *http.Request, m auth.Membership) {
	items, err := s.projectRepo.ListVenues(r.Context(), m.BandID)
	s.respondProject(w, r, http.StatusOK, map[string]any{"venues": items}, err)
}

// handleCreateVenue saves a new place for the band.
func (s *Server) handleCreateVenue(w http.ResponseWriter, r *http.Request, m auth.Membership) {
	var in project.VenueInput
	if !s.decodeBandBody(w, r, &in) {
		return
	}
	created, err := s.projectRepo.CreateVenue(r.Context(), m.BandID, in)
	s.respondProject(w, r, http.StatusCreated, created, err)
}

// handleUpdateVenue changes a saved place.
func (s *Server) handleUpdateVenue(w http.ResponseWriter, r *http.Request, m auth.Membership) {
	var in project.VenueInput
	if !s.decodeBandBody(w, r, &in) {
		return
	}
	updated, err := s.projectRepo.UpdateVenue(r.Context(), m.BandID, r.PathValue("venueId"), in)
	s.respondProject(w, r, http.StatusOK, updated, err)
}

// handleDeleteVenue removes a place from the band's list.
func (s *Server) handleDeleteVenue(w http.ResponseWriter, r *http.Request, m auth.Membership) {
	err := s.projectRepo.DeleteVenue(r.Context(), m.BandID, r.PathValue("venueId"))
	s.respondProject(w, r, http.StatusOK, map[string]bool{"ok": true}, err)
}

// projectFieldMessages maps invalid fields to translation keys, since the
// messages inside validation errors are in Portuguese only.
var projectFieldMessages = map[string]string{
	"name":     "project.name_required",
	"startsAt": "project.starts_at_required",
	"venueId":  "project.venue_required",
	"tourId":   "project.tour_invalid",
	"songIds":  "project.songs_invalid",
}

// respondProject writes payload with status, or a localized error when err is
// not nil.
func (s *Server) respondProject(w http.ResponseWriter, r *http.Request, status int, payload any, err error) {
	var valErr *song.ValidationError
	switch {
	case err == nil:
		writeJSON(w, status, payload)
	case errors.As(err, &valErr):
		key, ok := projectFieldMessages[valErr.Field]
		if !ok {
			key = "http.bad_request"
		}
		writeError(w, http.StatusBadRequest, valErr.Field, s.bandMsg(r, key))
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "", s.bandMsg(r, "project.not_found"))
	default:
		writeError(w, http.StatusInternalServerError, "", s.bandMsg(r, "http.internal_error"))
	}
}
