// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"errors"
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

// accessibleSongs keeps the IDs the caller may modify, preserving their order.
// Unknown IDs are dropped rather than rejected because the client can briefly
// send songs that are still being created or were just deleted elsewhere.
func (s *Server) accessibleSongs(r *http.Request, ids []string) ([]string, error) {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		err := s.checkSongAccess(r, id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	if len(out) == 0 && len(ids) > 0 {
		return nil, store.ErrNotFound
	}
	return out, nil
}
