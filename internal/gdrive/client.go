// SPDX-License-Identifier: AGPL-3.0-or-later

package gdrive

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"
)

// Scope limits the app to files it creates or that the user opens with it. It
// cannot see the rest of the user's Drive, and Google classifies it as
// non-sensitive, so publishing the app needs no security review.
const Scope = "https://www.googleapis.com/auth/drive.file"

const (
	// requestTimeout bounds every call except sending the file itself.
	requestTimeout = 30 * time.Second
	// maxReplyBytes caps how much of a Google reply is read into memory.
	maxReplyBytes = 1 << 20
)

var (
	// ErrAccessRevoked means the stored authorization stopped working and the
	// user has to connect again.
	ErrAccessRevoked = errors.New("gdrive: access expired or revoked")
	// ErrScopeDenied means the user signed in without allowing Drive access.
	ErrScopeDenied = errors.New("gdrive: Drive permission not granted")
	// ErrStorageFull means the user's Google account has no space left.
	ErrStorageFull = errors.New("gdrive: storage quota exceeded")
	// ErrFileMissing means the file is not in the user's Drive.
	ErrFileMissing = errors.New("gdrive: file not found")
	// errFileExists means the chosen file ID is already taken.
	errFileExists = errors.New("gdrive: file already exists")
)

// Client talks to Google on behalf of users identified by refresh tokens.
type Client struct {
	cfg  Config
	http *http.Client
	// folders joins simultaneous searches for the same user's folder.
	folders singleflight.Group
}

// New creates a Client from cfg.
func New(cfg Config) *Client {
	if cfg.Endpoints == (Endpoints{}) {
		cfg.Endpoints = googleEndpoints
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// No overall client timeout: a large file may legitimately take minutes.
	// This one only starts counting once the whole request has been sent.
	transport.ResponseHeaderTimeout = 2 * requestTimeout
	return &Client{cfg: cfg, http: &http.Client{Transport: transport}}
}

// Grant is the lasting access obtained from the consent screen.
type Grant struct {
	RefreshToken string
	// Email names the connected Google account, or is empty if unknown.
	Email string
}

// AuthURL returns the consent screen address. state comes back unchanged in the
// callback and must be checked there to stop forged callbacks.
func (c *Client) AuthURL(state string) string {
	return c.cfg.Endpoints.Auth + "?" + url.Values{
		"client_id":     {c.cfg.ClientID},
		"redirect_uri":  {c.cfg.RedirectURL},
		"response_type": {"code"},
		"scope":         {Scope},
		"access_type":   {"offline"},
		// Google only sends a refresh token on first consent, so reconnecting
		// must ask for consent again.
		"prompt": {"consent"},
		"state":  {state},
	}.Encode()
}

// tokenReply is the part of Google's token response in use.
type tokenReply struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
	Error        string `json:"error"`
}

// Exchange trades the code received in the callback for lasting access.
func (c *Client) Exchange(ctx context.Context, code string) (Grant, error) {
	tokens, err := c.requestToken(ctx, url.Values{
		"grant_type":   {"authorization_code"},
		"code":         {code},
		"redirect_uri": {c.cfg.RedirectURL},
	})
	if err != nil {
		return Grant{}, err
	}
	// The consent screen lets people sign in with the permission unticked.
	if !slices.Contains(strings.Fields(tokens.Scope), Scope) {
		return Grant{}, ErrScopeDenied
	}
	if tokens.RefreshToken == "" {
		return Grant{}, errors.New("gdrive: Google returned no refresh token")
	}

	grant := Grant{RefreshToken: tokens.RefreshToken}
	var about struct {
		User struct {
			EmailAddress string `json:"emailAddress"`
		} `json:"user"`
	}
	// The address is only a label, so failing to read it does not matter.
	if err := c.callDrive(ctx, tokens.AccessToken, http.MethodGet, "/about?fields=user(emailAddress)", nil, &about); err == nil {
		grant.Email = about.User.EmailAddress
	}
	return grant, nil
}

// accessToken obtains a short-lived token from a refresh token.
func (c *Client) accessToken(ctx context.Context, refreshToken string) (string, error) {
	tokens, err := c.requestToken(ctx, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
	})
	return tokens.AccessToken, err
}

// requestToken calls the token endpoint with the client credentials added.
func (c *Client) requestToken(ctx context.Context, form url.Values) (tokenReply, error) {
	form.Set("client_id", c.cfg.ClientID)
	form.Set("client_secret", c.cfg.ClientSecret)
	status, body, err := c.postForm(ctx, c.cfg.Endpoints.Token, form)
	if err != nil {
		return tokenReply{}, err
	}
	var tokens tokenReply
	if err := json.Unmarshal(body, &tokens); err != nil {
		return tokenReply{}, fmt.Errorf("gdrive: token reply (status %d): %w", status, err)
	}
	if tokens.Error == "invalid_grant" {
		return tokenReply{}, ErrAccessRevoked
	}
	if status != http.StatusOK || tokens.AccessToken == "" {
		return tokenReply{}, fmt.Errorf("gdrive: token request failed: status %d, %s", status, tokens.Error)
	}
	return tokens, nil
}

// Revoke withdraws the app's access. A token that no longer works counts as
// success, since the outcome is the same.
func (c *Client) Revoke(ctx context.Context, refreshToken string) error {
	status, body, err := c.postForm(ctx, c.cfg.Endpoints.Revoke, url.Values{"token": {refreshToken}})
	if err != nil {
		return err
	}
	var reply tokenReply
	_ = json.Unmarshal(body, &reply)
	if status == http.StatusOK || reply.Error == "invalid_token" {
		return nil
	}
	return fmt.Errorf("gdrive: revoke failed: status %d, %s", status, reply.Error)
}

// postForm sends a form and returns the reply's status and body.
func (c *Client) postForm(ctx context.Context, endpoint string, form url.Values) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, nil, fmt.Errorf("gdrive: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := c.http.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("gdrive: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxReplyBytes))
	if err != nil {
		return 0, nil, fmt.Errorf("gdrive: read reply: %w", err)
	}
	return res.StatusCode, body, nil
}

// callDrive sends an optional JSON body to a Drive API path and decodes the
// reply into out.
func (c *Client) callDrive(ctx context.Context, accessToken, method, path string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := jsonRequest(ctx, accessToken, method, c.cfg.Endpoints.Drive+path, in)
	if err != nil {
		return err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("gdrive: %w", err)
	}
	defer res.Body.Close()
	return decodeDrive(res, out)
}

// jsonRequest builds an authorized request with in, if any, as its JSON body.
func jsonRequest(ctx context.Context, accessToken, method, endpoint string, in any) (*http.Request, error) {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return nil, fmt.Errorf("gdrive: %w", err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, fmt.Errorf("gdrive: %w", err)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	return req, nil
}

// decodeDrive reads a Drive API reply into out, turning failures into errors.
func decodeDrive(res *http.Response, out any) error {
	body, err := io.ReadAll(io.LimitReader(res.Body, maxReplyBytes))
	if err != nil {
		return fmt.Errorf("gdrive: read reply: %w", err)
	}
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated {
		return driveError(res.StatusCode, body)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("gdrive: decode reply: %w", err)
	}
	return nil
}

// driveError maps a Drive API failure to one of the package errors when the
// user can do something about it.
func driveError(status int, body []byte) error {
	var reply struct {
		Error struct {
			Errors []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &reply)
	reason := ""
	if len(reply.Error.Errors) > 0 {
		reason = reply.Error.Errors[0].Reason
	}
	switch {
	case status == http.StatusUnauthorized:
		return ErrAccessRevoked
	case reason == "storageQuotaExceeded":
		return ErrStorageFull
	case status == http.StatusNotFound:
		return ErrFileMissing
	case status == http.StatusConflict:
		return errFileExists
	}
	return fmt.Errorf("gdrive: Drive request failed: status %d, reason %q", status, reason)
}
