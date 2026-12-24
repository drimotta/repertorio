// SPDX-License-Identifier: AGPL-3.0-or-later

package gdrive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
)

// FolderName is the folder created in the user's Drive to hold uploads.
const FolderName = "Repertório"

const folderMIMEType = "application/vnd.google-apps.folder"

// File describes a file about to be stored in the user's Drive.
type File struct {
	Name        string
	ContentType string
	// Size must be the exact length of the content.
	Size int64
}

// Session is an upload the browser can complete by sending the content to URL.
type Session struct {
	// FileID is the ID the file will have once the content arrives.
	FileID string
	// URL accepts this one file without further credentials, so it must only
	// reach the user who is uploading.
	URL string
}

// Uploaded describes a stored file.
type Uploaded struct {
	FileID string
	// URL opens the file in the browser.
	URL string
	// Shared is false when Google refused to let anyone with the link view the
	// file, as some organizations require.
	Shared bool
}

// StartUpload prepares an upload into the app's folder whose content the
// browser sends straight to Google. Call FinishUpload once it has.
//
// To retry an upload without storing the file twice, pass the FileID of the
// earlier session as resume. If its content did arrive, the returned session has
// no URL, as there is nothing left to send. A file that cannot be resumed, for
// example because its owner threw it away, gets a new ID.
func (c *Client) StartUpload(ctx context.Context, refreshToken string, file File, resume string) (Session, error) {
	token, err := c.accessToken(ctx, refreshToken)
	if err != nil {
		return Session{}, err
	}
	if resume != "" {
		session, err := c.resumeUpload(ctx, credentials{refreshToken, token}, file, resume)
		if !errors.Is(err, errFileExists) {
			return session, err
		}
	}
	// Choosing the ID now lets FinishUpload find the file on its own, instead of
	// trusting an ID reported by the browser, and makes Google refuse duplicates.
	var generated struct {
		IDs []string `json:"ids"`
	}
	if err := c.callDrive(ctx, token, http.MethodGet, "/files/generateIds?count=1", nil, &generated); err != nil {
		return Session{}, err
	}
	if len(generated.IDs) == 0 {
		return Session{}, errors.New("gdrive: Google returned no file ID")
	}
	address, err := c.openSession(ctx, credentials{refreshToken, token}, generated.IDs[0], file)
	if err != nil {
		return Session{}, err
	}
	return Session{FileID: generated.IDs[0], URL: address}, nil
}

// resumeUpload continues the upload of fileID. It returns errFileExists when the
// ID is taken by a file that is no longer usable.
func (c *Client) resumeUpload(ctx context.Context, user credentials, file File, fileID string) (Session, error) {
	stored, err := c.findFile(ctx, user.access, fileID)
	if errors.Is(err, ErrFileMissing) {
		var address string
		address, err = c.openSession(ctx, user, fileID, file)
		if err == nil {
			return Session{FileID: fileID, URL: address}, nil
		}
		if !errors.Is(err, errFileExists) {
			return Session{}, err
		}
		// The first attempt may have completed between the two calls.
		stored, err = c.findFile(ctx, user.access, fileID)
	}
	if errors.Is(err, ErrFileMissing) || err == nil && stored.Trashed {
		return Session{}, errFileExists
	}
	if err != nil {
		return Session{}, err
	}
	return Session{FileID: fileID}, nil
}

// findFile looks a file up by ID, including in the trash.
func (c *Client) findFile(ctx context.Context, token, fileID string) (storedFile, error) {
	var stored storedFile
	path := "/files/" + url.PathEscape(fileID) + "?fields=id,webViewLink,trashed"
	err := c.callDrive(ctx, token, http.MethodGet, path, nil, &stored)
	return stored, err
}

// FinishUpload confirms that the content of fileID arrived and lets anyone with
// the link view it. It returns ErrFileMissing when there is no such file.
// Repeating it is harmless.
func (c *Client) FinishUpload(ctx context.Context, refreshToken, fileID string) (Uploaded, error) {
	token, err := c.accessToken(ctx, refreshToken)
	if err != nil {
		return Uploaded{}, err
	}
	stored, err := c.findFile(ctx, token, fileID)
	if err != nil {
		return Uploaded{}, err
	}
	if stored.Trashed {
		return Uploaded{}, ErrFileMissing
	}
	return c.share(ctx, token, stored), nil
}

// Upload sends content through this server, in a single stream that is never
// held in memory or on disk.
func (c *Client) Upload(ctx context.Context, refreshToken string, file File, content io.Reader) (Uploaded, error) {
	token, err := c.accessToken(ctx, refreshToken)
	if err != nil {
		return Uploaded{}, err
	}
	address, err := c.openSession(ctx, credentials{refreshToken, token}, "", file)
	if err != nil {
		return Uploaded{}, err
	}
	stored, err := c.sendContent(ctx, address, file, content)
	if err != nil {
		return Uploaded{}, err
	}
	return c.share(ctx, token, stored), nil
}

// storedFile is the part of a Drive file in use.
type storedFile struct {
	ID          string `json:"id"`
	WebViewLink string `json:"webViewLink"`
	Trashed     bool   `json:"trashed"`
}

// share lets anyone with the link view the file. The file exists by now, so it
// finishes even if the browser goes away, and reports a refusal instead of
// failing the upload.
func (c *Client) share(ctx context.Context, token string, file storedFile) Uploaded {
	err := c.callDrive(context.WithoutCancel(ctx), token, http.MethodPost, "/files/"+url.PathEscape(file.ID)+"/permissions",
		map[string]string{"type": "anyone", "role": "reader"}, nil)
	return Uploaded{FileID: file.ID, URL: file.WebViewLink, Shared: err == nil}
}

// credentials are the two tokens of one user. Only the refresh token identifies
// them across requests: Google issues a new access token every time.
type credentials struct{ refresh, access string }

// sharedFolder is ensureFolder for simultaneous uploads: without it, a user's
// first ones would each miss the folder and create their own. This covers a
// single server process, which is how the app runs.
func (c *Client) sharedFolder(ctx context.Context, user credentials) (string, error) {
	id, err, _ := c.folders.Do(user.refresh, func() (any, error) {
		// Others may be waiting for this answer, so one of them leaving must not
		// cancel it. Each call to Google has its own time limit.
		return c.ensureFolder(context.WithoutCancel(ctx), user.access)
	})
	if err != nil {
		return "", err
	}
	return id.(string), nil
}

// ensureFolder returns the ID of the app's folder, creating it when missing.
// It is looked up every time because the user can delete it or connect another
// account. With the drive.file scope only folders made by this app are found.
func (c *Client) ensureFolder(ctx context.Context, token string) (string, error) {
	query := url.Values{
		"q":      {"name = '" + FolderName + "' and mimeType = '" + folderMIMEType + "' and trashed = false"},
		"fields": {"files(id)"},
	}
	var found struct {
		Files []struct {
			ID string `json:"id"`
		} `json:"files"`
	}
	if err := c.callDrive(ctx, token, http.MethodGet, "/files?"+query.Encode(), nil, &found); err != nil {
		return "", err
	}
	if len(found.Files) > 0 {
		return found.Files[0].ID, nil
	}

	var created struct {
		ID string `json:"id"`
	}
	err := c.callDrive(ctx, token, http.MethodPost, "/files?fields=id",
		map[string]string{"name": FolderName, "mimeType": folderMIMEType}, &created)
	return created.ID, err
}

// openSession opens a resumable upload in the app's folder, the kind Google
// recommends above 5 MB, and returns the address that takes the content.
// Without a fileID, Google picks one.
func (c *Client) openSession(ctx context.Context, user credentials, fileID string, file File) (string, error) {
	folderID, err := c.sharedFolder(ctx, user)
	if err != nil {
		return "", err
	}
	metadata := map[string]any{"name": file.Name, "parents": []string{folderID}}
	if fileID != "" {
		metadata["id"] = fileID
	}

	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := jsonRequest(ctx, user.access, http.MethodPost, c.cfg.Endpoints.Upload+"/files?uploadType=resumable&fields=id,webViewLink", metadata)
	if err != nil {
		return "", err
	}
	req.Header.Set("X-Upload-Content-Type", file.ContentType)
	req.Header.Set("X-Upload-Content-Length", strconv.FormatInt(file.Size, 10))
	// Google ties a session to the site that opened it: without this header,
	// browsers may refuse to send the content from our pages.
	req.Header.Set("Origin", c.origin())
	res, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("gdrive: %w", err)
	}
	defer res.Body.Close()
	if err := decodeDrive(res, nil); err != nil {
		return "", err
	}
	address := res.Header.Get("Location")
	if address == "" {
		return "", errors.New("gdrive: Google returned no upload address")
	}
	return address, nil
}

// origin returns the scheme and host of this app. Users are on the same site as
// the redirect URL, or connecting their account would not have worked.
func (c *Client) origin() string {
	u, err := url.Parse(c.cfg.RedirectURL)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// sendContent sends the whole content in one request. An interrupted upload is
// not resumed, because the content streams from the browser and cannot be
// replayed; Google discards the unfinished session.
func (c *Client) sendContent(ctx context.Context, address string, file File, content io.Reader) (storedFile, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, address, content)
	if err != nil {
		return storedFile{}, fmt.Errorf("gdrive: %w", err)
	}
	req.ContentLength = file.Size
	req.Header.Set("Content-Type", file.ContentType)
	res, err := c.http.Do(req)
	if err != nil {
		// Callers log this error; the upload address in it works as a password
		// for the session, so keep only the cause.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return storedFile{}, fmt.Errorf("gdrive: send file: %w", err)
	}
	defer res.Body.Close()
	var stored storedFile
	err = decodeDrive(res, &stored)
	return stored, err
}
