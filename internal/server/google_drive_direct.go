// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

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
	SongID   string `json:"songId"`
	FileID   string `json:"fileId"`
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
// must send its content.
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

	name := normalizeFileName(in.Name)
	session, err := s.drive.client.StartUpload(r.Context(), account.token, gdrive.File{
		Name: name, ContentType: normalizeContentType(in.Type), Size: in.Size,
	})
	if err != nil {
		s.writeUploadError(w, r, account, err)
		return
	}
	ticket, err := json.Marshal(uploadTicket{
		SongID: r.PathValue("id"), FileID: session.FileID, Name: name, Category: string(category),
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
	ticket, ok := s.readUploadTicket(w, r, account.userID)
	if !ok {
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
	existing, err := s.linkRepo.ListLinks(ctx, ticket.SongID)
	if err != nil {
		handleRepoError(w, r, err)
		return
	}
	for _, l := range existing {
		if l.DriveFileID == uploaded.FileID {
			writeJSON(w, http.StatusCreated, map[string]any{"link": l, "shared": uploaded.Shared})
			return
		}
	}
	created, err := s.linkRepo.CreateLink(ctx, ticket.SongID, link.Input{
		Category: ticket.Category, Name: ticket.Name, URL: uploaded.URL, DriveFileID: uploaded.FileID, CreatedBy: account.userID,
	})
	if err != nil {
		handleRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"link": created, "shared": uploaded.Shared})
}

// readUploadTicket opens the ticket in the request body and checks that it was
// issued to userID for the song in the path and is still valid.
func (s *Server) readUploadTicket(w http.ResponseWriter, r *http.Request, userID string) (uploadTicket, bool) {
	var in struct {
		Ticket string `json:"ticket"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxUploadRequestBytes)).Decode(&in); err != nil {
		return uploadTicket{}, false
	}
	raw, err := s.drive.box.Open(in.Ticket, ticketOwner(userID))
	if err != nil {
		return uploadTicket{}, false
	}
	var ticket uploadTicket
	if err := json.Unmarshal([]byte(raw), &ticket); err != nil {
		return uploadTicket{}, false
	}
	return ticket, ticket.SongID == r.PathValue("id") && time.Now().Unix() < ticket.Expires
}
