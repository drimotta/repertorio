// SPDX-License-Identifier: AGPL-3.0-or-later

// Package gdrive connects a user's Google Drive and uploads files to it, using
// the OAuth 2.0 web server flow and the Drive v3 REST API.
package gdrive

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"software.drimotta.dev/repertorio/internal/sealed"
)

// CallbackPath is where Google sends the user back after the consent screen.
const CallbackPath = "/api/google-drive/callback"

// defaultMaxUploadMB fits an uncompressed recording of a long rehearsal take.
const defaultMaxUploadMB = 200

// Endpoints holds the base URLs of the Google services in use, so tests can
// point the client at a fake.
type Endpoints struct {
	Auth, Token, Revoke, Drive, Upload string
}

// googleEndpoints are the real services, as documented by Google.
var googleEndpoints = Endpoints{
	Auth:   "https://accounts.google.com/o/oauth2/v2/auth",
	Token:  "https://oauth2.googleapis.com/token",
	Revoke: "https://oauth2.googleapis.com/revoke",
	Drive:  "https://www.googleapis.com/drive/v3",
	Upload: "https://www.googleapis.com/upload/drive/v3",
}

// Config holds the Google Cloud OAuth client and upload settings.
type Config struct {
	ClientID     string
	ClientSecret string
	// RedirectURL must match an authorized redirect URI of the client exactly.
	RedirectURL string
	// TokenKey encrypts refresh tokens at rest.
	TokenKey       []byte
	MaxUploadBytes int64
	// Endpoints overrides the Google URLs in tests; empty means the real ones.
	Endpoints Endpoints
}

// LoadConfig reads the Google Drive settings from environment variables using
// getenv. Without a client ID and secret it returns (nil, nil), so the server
// runs with the integration turned off. A partial setup is an error, because
// it would only surface later as a failure in front of a user.
func LoadConfig(getenv func(string) string) (*Config, error) {
	get := func(name string) string { return strings.TrimSpace(getenv(name)) }

	cfg := &Config{
		ClientID:     get("REPERTORIO_GOOGLE_CLIENT_ID"),
		ClientSecret: get("REPERTORIO_GOOGLE_CLIENT_SECRET"),
	}
	if cfg.ClientID == "" && cfg.ClientSecret == "" {
		return nil, nil
	}
	if cfg.ClientID == "" {
		return nil, fmt.Errorf("REPERTORIO_GOOGLE_CLIENT_ID is required for Google Drive")
	}
	if cfg.ClientSecret == "" {
		return nil, fmt.Errorf("REPERTORIO_GOOGLE_CLIENT_SECRET is required for Google Drive")
	}

	base := strings.TrimRight(get("REPERTORIO_BASE_URL"), "/")
	if base == "" {
		return nil, fmt.Errorf("REPERTORIO_BASE_URL is required for Google Drive")
	}
	cfg.RedirectURL = base + CallbackPath

	// The message leaves the value out: it is a secret and this ends up in logs.
	key, err := base64.StdEncoding.DecodeString(get("REPERTORIO_GOOGLE_TOKEN_KEY"))
	if err != nil || len(key) != sealed.KeySize {
		return nil, fmt.Errorf("REPERTORIO_GOOGLE_TOKEN_KEY must be %d random bytes in base64", sealed.KeySize)
	}
	cfg.TokenKey = key

	limit := defaultMaxUploadMB
	if raw := get("REPERTORIO_GOOGLE_MAX_UPLOAD_MB"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit <= 0 {
			return nil, fmt.Errorf("REPERTORIO_GOOGLE_MAX_UPLOAD_MB must be a positive whole number")
		}
	}
	cfg.MaxUploadBytes = int64(limit) << 20
	return cfg, nil
}
