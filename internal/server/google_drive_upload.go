// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"errors"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"software.drimotta.dev/repertorio/internal/gdrive"
	"software.drimotta.dev/repertorio/internal/link"
	"software.drimotta.dev/repertorio/internal/store"
)

// Error codes drive.js acts on, sent along with the message.
const (
	codeNotConnected = "not_connected"
	codeReconnect    = "reconnect"
	// codeIncomplete means Google never received the whole file.
	codeIncomplete = "incomplete"
)

const (
	// maxFormOverhead leaves room for the form fields around the file.
	maxFormOverhead = 64 << 10
	maxFieldBytes   = 100
)

// errBadUploadForm means the request is not the form this endpoint expects.
var errBadUploadForm = errors.New("unexpected upload form")

// uploadForm is an upload request whose file has not been read yet.
type uploadForm struct {
	category string
	size     int64
	file     *multipart.Part
}

// readUploadForm reads the fields up to the file. The browser sends category
// and size first, so the file can then go straight to Google without being
// stored here: Google wants to know the size before the content.
func readUploadForm(r *http.Request) (uploadForm, error) {
	reader, err := r.MultipartReader()
	if err != nil {
		return uploadForm{}, errBadUploadForm
	}
	var form uploadForm
	for {
		part, err := reader.NextPart()
		if err != nil {
			return uploadForm{}, errBadUploadForm
		}
		if part.FormName() == "file" {
			form.file = part
			return form, nil
		}
		value, err := io.ReadAll(io.LimitReader(part, maxFieldBytes))
		if err != nil {
			return uploadForm{}, errBadUploadForm
		}
		switch part.FormName() {
		case "category":
			form.category = string(value)
		case "size":
			if form.size, err = strconv.ParseInt(string(value), 10, 64); err != nil {
				return uploadForm{}, errBadUploadForm
			}
		}
	}
}

// normalizeFileName cleans a name given by the browser and shortens it to what
// a link allows.
func normalizeFileName(raw string) string {
	name := []rune(strings.TrimSpace(strings.ToValidUTF8(raw, "")))
	if len(name) > link.MaxNameLength {
		name = name[:link.MaxNameLength]
	}
	if len(name) == 0 {
		return "file"
	}
	return string(name)
}

// normalizeContentType returns the type declared by the browser, or a neutral
// one when it is missing or malformed. It is only passed on to Google: this
// server never serves the file.
func normalizeContentType(raw string) string {
	mediaType, _, err := mime.ParseMediaType(raw)
	if err != nil {
		return "application/octet-stream"
	}
	return mediaType
}

// checkUploadSize refuses empty and oversized files, reporting whether the
// upload may go on.
func (s *Server) checkUploadSize(w http.ResponseWriter, r *http.Request, size int64) bool {
	if size <= 0 {
		writeError(w, http.StatusBadRequest, "file", reqMsg(r, "drive.empty_file"))
		return false
	}
	if size > s.drive.maxUpload {
		limit := strconv.FormatInt(s.drive.maxUpload>>20, 10)
		writeError(w, http.StatusRequestEntityTooLarge, "file", strings.ReplaceAll(reqMsg(r, "drive.too_large"), "{max}", limit))
		return false
	}
	return true
}

// driveAccount is the caller's usable Google Drive connection.
type driveAccount struct {
	// email is the Google account, not the one used to sign in here.
	userID, email string
	// token is the refresh token; sealedToken is the same as stored.
	token, sealedToken string
}

// requireDrive returns the caller's connection, or answers with what they have
// to do to get one.
func (s *Server) requireDrive(w http.ResponseWriter, r *http.Request) (driveAccount, bool) {
	user, ok := s.currentUser(r)
	if !ok || !s.driveEnabled() {
		writeError(w, http.StatusNotImplemented, "", reqMsg(r, "drive.unavailable"))
		return driveAccount{}, false
	}
	conn, err := s.connRepo.GetGoogleConnection(r.Context(), user.ID)
	if errors.Is(err, store.ErrNotFound) {
		writeDriveError(w, r, http.StatusConflict, codeNotConnected, "drive.not_connected")
		return driveAccount{}, false
	}
	if err != nil {
		handleRepoError(w, r, err)
		return driveAccount{}, false
	}
	account := driveAccount{userID: user.ID, email: conn.Email, sealedToken: conn.SealedToken}
	account.token, err = s.drive.box.Open(conn.SealedToken, tokenOwner(user.ID))
	if err != nil || conn.NeedsReconnect {
		// An unreadable token means the server's key changed: same remedy.
		s.askToReconnect(w, r, account)
		return driveAccount{}, false
	}
	return account, true
}

// handleDriveUpload relays a file to the caller's Google Drive and links it to
// the song. The pages upload directly instead (google_drive_direct.go); this
// stays as a fallback until that is proven against the real Google.
func (s *Server) handleDriveUpload(w http.ResponseWriter, r *http.Request) {
	account, ok := s.requireDrive(w, r)
	if !ok {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, s.drive.maxUpload+maxFormOverhead)
	form, err := readUploadForm(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	category, err := link.NormalizeCategory(form.category)
	if err != nil {
		handleRepoError(w, r, err)
		return
	}
	if !s.checkUploadSize(w, r, form.size) {
		return
	}

	name := normalizeFileName(form.file.FileName())
	uploaded, err := s.drive.client.Upload(r.Context(), account.token, gdrive.File{
		Name: name, ContentType: normalizeContentType(form.file.Header.Get("Content-Type")), Size: form.size,
	}, form.file)
	if err != nil {
		s.writeUploadError(w, r, account, err)
		return
	}
	// The file is already in Drive, so record it even if the browser left.
	created, err := s.linkRepo.CreateLink(context.WithoutCancel(r.Context()), r.PathValue("id"), link.Input{
		Category: string(category), Name: name, URL: uploaded.URL, DriveFileID: uploaded.FileID, CreatedBy: account.userID,
	})
	if err != nil {
		handleRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"link": created, "shared": uploaded.Shared})
}

// writeUploadError explains a failed upload in terms the user can act on.
func (s *Server) writeUploadError(w http.ResponseWriter, r *http.Request, account driveAccount, err error) {
	switch {
	case errors.Is(err, gdrive.ErrAccessRevoked):
		s.askToReconnect(w, r, account)
	case errors.Is(err, gdrive.ErrStorageFull):
		writeError(w, http.StatusInsufficientStorage, "", reqMsg(r, "drive.full"))
	default:
		log.Printf("upload to Google Drive: %v", err)
		writeError(w, http.StatusBadGateway, "", reqMsg(r, "drive.upload_failed"))
	}
}

// askToReconnect remembers that the stored access is useless, so the page keeps
// offering to reconnect, and tells the caller. The flag is written even if the
// browser gave up: it learns the reason from the status endpoint.
func (s *Server) askToReconnect(w http.ResponseWriter, r *http.Request, account driveAccount) {
	if err := s.connRepo.FlagGoogleReconnect(context.WithoutCancel(r.Context()), account.userID, account.sealedToken); err != nil {
		log.Printf("flag Google Drive connection: %v", err)
	}
	writeDriveError(w, r, http.StatusConflict, codeReconnect, "drive.needs_reconnect")
}

// writeDriveError writes a translated error with a code the page can act on.
func writeDriveError(w http.ResponseWriter, r *http.Request, status int, code, key string) {
	writeJSON(w, status, map[string]string{"field": "", "code": code, "error": reqMsg(r, key)})
}
