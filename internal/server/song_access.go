// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"net/http"

	"software.drimotta.dev/repertorio/internal/store"
)

// requireSongAccess wraps routes with a song {id}, letting only members of the
// song's band through. Missing songs and songs of other bands get the same 404,
// so IDs cannot be probed.
func (s *Server) requireSongAccess(next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if err := s.checkSongAccess(r, r.PathValue("id")); err != nil {
			handleRepoError(w, r, err)
			return
		}
		next(w, r)
	})
}

// checkSongAccess returns store.ErrNotFound unless the caller belongs to the
// band that owns songID.
func (s *Server) checkSongAccess(r *http.Request, songID string) error {
	if !s.authRequired {
		return nil
	}
	bandID, err := s.repo.SongBandID(r.Context(), songID)
	if err != nil {
		return err
	}
	return s.checkBandAccess(r, bandID)
}

// checkBandAccess returns store.ErrNotFound unless the caller is a member of
// bandID. Like requireAuth, it allows everything when auth is turned off, and
// it denies access when memberships cannot be looked up.
func (s *Server) checkBandAccess(r *http.Request, bandID string) error {
	if !s.authRequired {
		return nil
	}
	user, ok := s.currentUser(r)
	if !ok || s.bandRepo == nil {
		return store.ErrNotFound
	}
	_, err := s.bandRepo.GetBandMembership(r.Context(), bandID, user.ID)
	return err
}
