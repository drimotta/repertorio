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

// Upload describes a file to store in the user's Drive.
type Upload struct {
	Name        string
	ContentType string
	// Size must be the exact length of Body.
	Size int64
	Body io.Reader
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

// Upload stores a file in the app's folder and lets anyone with the link view
// it. The body is streamed, never held in memory or on disk.
func (c *Client) Upload(ctx context.Context, refreshToken string, file Upload) (Uploaded, error) {
	token, err := c.accessToken(ctx, refreshToken)
	if err != nil {
		return Uploaded{}, err
	}
	folderID, err := c.ensureFolder(ctx, token)
	if err != nil {
		return Uploaded{}, err
	}
	session, err := c.startSession(ctx, token, folderID, file)
	if err != nil {
		return Uploaded{}, err
	}
	out, err := c.sendFile(ctx, session, file)
	if err != nil {
		return Uploaded{}, err
	}

	// From here on the file exists, so finish even if the browser goes away,
	// and report a refused share instead of failing the upload.
	err = c.callDrive(context.WithoutCancel(ctx), token, http.MethodPost, "/files/"+url.PathEscape(out.FileID)+"/permissions",
		map[string]string{"type": "anyone", "role": "reader"}, nil)
	out.Shared = err == nil
	return out, nil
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

// startSession opens a resumable upload, the kind Google recommends above 5 MB,
// and returns the address that takes the content.
func (c *Client) startSession(ctx context.Context, token, folderID string, file Upload) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := jsonRequest(ctx, token, http.MethodPost, c.cfg.Endpoints.Upload+"/files?uploadType=resumable&fields=id,webViewLink",
		map[string]any{"name": file.Name, "parents": []string{folderID}})
	if err != nil {
		return "", err
	}
	req.Header.Set("X-Upload-Content-Type", file.ContentType)
	req.Header.Set("X-Upload-Content-Length", strconv.FormatInt(file.Size, 10))
	res, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("gdrive: %w", err)
	}
	defer res.Body.Close()
	if err := decodeDrive(res, nil); err != nil {
		return "", err
	}
	session := res.Header.Get("Location")
	if session == "" {
		return "", errors.New("gdrive: Google returned no upload address")
	}
	return session, nil
}

// sendFile sends the whole content in one request. An interrupted upload is not
// resumed, because the content streams from the browser and cannot be replayed;
// Google discards the unfinished session.
func (c *Client) sendFile(ctx context.Context, session string, file Upload) (Uploaded, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, session, file.Body)
	if err != nil {
		return Uploaded{}, fmt.Errorf("gdrive: %w", err)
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
		return Uploaded{}, fmt.Errorf("gdrive: send file: %w", err)
	}
	defer res.Body.Close()
	var stored struct {
		ID          string `json:"id"`
		WebViewLink string `json:"webViewLink"`
	}
	if err := decodeDrive(res, &stored); err != nil {
		return Uploaded{}, err
	}
	return Uploaded{FileID: stored.ID, URL: stored.WebViewLink}, nil
}
