// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"software.drimotta.dev/repertorio/internal/gdrive"
	"software.drimotta.dev/repertorio/internal/link"
)

// uploadTicketTTL leaves time for a large file on a slow connection.
const uploadTicketTTL = 24 * time.Hour

// maxUploadRequestBytes bounds the small JSON bodies of this file.
const maxUploadRequestBytes = 16 << 10

// uploadTicket remembers an upload between its start and finish. The browser
// keeps it encrypted, so there is nothing to store or clean up for uploads that
// are abandoned.
type uploadTicket struct {
	SongID string `json:"songId"`
	// Account is the Google account the file goes to.
	Account string `json:"account"`
	FileID  string `json:"fileId"`
	// LinkID is chosen in advance too, so confirming twice adds one link.
	LinkID   string `json:"linkId"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Expires  int64  `json:"expires"`
}

// ticketOwner names the user a sealed ticket belongs to.
func ticketOwner(userID string) string { return "drive-upload:" + userID }

// registerDirectUploadRoutes mounts the calls around an upload that goes from
// the browser straight to Google.
func (s *Server) registerDirectUploadRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/songs/{id}/links/uploads", s.requireSongAccess(s.handleStartUpload))
	mux.HandleFunc("POST /api/songs/{id}/links/uploads/finish", s.requireSongAccess(s.handleFinishUpload))
}

// handleStartUpload checks the file's description and returns where the browser
// must send its content. A browser retrying an upload sends the ticket of the
// earlier attempt, so the file is not stored twice; the reply has no address if
// the content had arrived after all.
func (s *Server) handleStartUpload(w http.ResponseWriter, r *http.Request) {
	account, ok := s.requireDrive(w, r)
	if !ok {
		return
	}
	var in struct {
		Category string `json:"category"`
		Name     string `json:"name"`
		Type     string `json:"type"`
		Size     int64  `json:"size"`
		Ticket   string `json:"ticket"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxUploadRequestBytes)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	category, err := link.NormalizeCategory(in.Category)
	if err != nil {
		handleRepoError(w, r, err)
		return
	}
	if !s.checkUploadSize(w, r, in.Size) {
		return
	}

	// An expired or foreign ticket is no error: the upload just starts over.
	earlier, _ := s.openUploadTicket(in.Ticket, account.userID, r.PathValue("id"))
	if earlier.Account != account.email {
		earlier = uploadTicket{} // Its file belongs to another Google account.
	}
	name := normalizeFileName(in.Name)
	session, err := s.drive.client.StartUpload(r.Context(), account.token, gdrive.File{
		Name: name, ContentType: normalizeContentType(in.Type), Size: in.Size,
	}, earlier.FileID)
	if err != nil {
		s.writeUploadError(w, r, account, err)
		return
	}
	linkID := earlier.LinkID
	if session.FileID != earlier.FileID {
		id, err := uuid.NewV7()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "", reqMsg(r, "http.internal_error"))
			return
		}
		linkID = id.String()
	}
	ticket, err := json.Marshal(uploadTicket{
		SongID: r.PathValue("id"), Account: account.email, FileID: session.FileID, LinkID: linkID, Name: name, Category: string(category),
		Expires: time.Now().Add(uploadTicketTTL).Unix(),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "", reqMsg(r, "http.internal_error"))
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{
		"uploadUrl": session.URL,
		"ticket":    s.drive.box.Seal(string(ticket), ticketOwner(account.userID)),
	})
}

// handleFinishUpload links the file to the song once Google confirms it is
// there. Repeating the call returns the same link, because the browser retries
// when it did not see the reply.
func (s *Server) handleFinishUpload(w http.ResponseWriter, r *http.Request) {
	account, ok := s.requireDrive(w, r)
	if !ok {
		return
	}
	var in struct {
		Ticket string `json:"ticket"`
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxUploadRequestBytes)).Decode(&in)
	ticket, valid := s.openUploadTicket(in.Ticket, account.userID, r.PathValue("id"))
	if err != nil || !valid {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	uploaded, err := s.drive.client.FinishUpload(r.Context(), account.token, ticket.FileID)
	if errors.Is(err, gdrive.ErrFileMissing) {
		writeDriveError(w, r, http.StatusConflict, codeIncomplete, "drive.upload_failed")
		return
	}
	if err != nil {
		s.writeUploadError(w, r, account, err)
		return
	}

	// The file is in Drive and shared, so record it even if the browser left.
	ctx := context.WithoutCancel(r.Context())
	created, err := s.linkRepo.CreateLink(ctx, ticket.SongID, link.Input{
		ID: ticket.LinkID, Category: ticket.Category, Name: ticket.Name, URL: uploaded.URL, DriveFileID: uploaded.FileID, CreatedBy: account.userID,
	})
	if err != nil {
		handleRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"link": created, "shared": uploaded.Shared})
}

// openUploadTicket reads a sealed ticket, reporting whether it was issued to
// userID for songID and is still valid. Otherwise the ticket returned is empty.
func (s *Server) openUploadTicket(sealed, userID, songID string) (uploadTicket, bool) {
	raw, err := s.drive.box.Open(sealed, ticketOwner(userID))
	if err != nil {
		return uploadTicket{}, false
	}
	var ticket uploadTicket
	if err := json.Unmarshal([]byte(raw), &ticket); err != nil ||
		ticket.SongID != songID || time.Now().Unix() >= ticket.Expires {
		return uploadTicket{}, false
	}
	return ticket, true
}
