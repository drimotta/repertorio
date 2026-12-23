// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

const assetHashLen = 12

// AssetManifest holds content-derived short SHA-256 hashes for static files
// served from an fs.FS so HTML templates can emit cache-busting query strings
// ("/styles.css?v=<hash>") and HTTP responses can apply immutable caching.
type AssetManifest struct {
	versions map[string]string
}

// NewAssetManifest walks staticFS once at startup and hashes every regular
// file. Because embedded assets are immutable for the lifetime of the process,
// precomputing the map avoids per-request I/O and hashing overhead.
func NewAssetManifest(staticFS fs.FS) *AssetManifest {
	m := &AssetManifest{
		versions: make(map[string]string),
	}
	if staticFS == nil {
		return m
	}
	_ = fs.WalkDir(staticFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		data, err := fs.ReadFile(staticFS, p)
		if err != nil {
			return nil
		}
		sum := sha256.Sum256(data)
		key := "/" + strings.TrimPrefix(path.Clean(p), "/")
		m.versions[key] = hex.EncodeToString(sum[:])[:assetHashLen]
		return nil
	})
	return m
}

// URL appends "?v=<hash>" to a root-relative asset path when the file exists
// in the manifest, returning path unchanged otherwise.
func (m *AssetManifest) URL(assetPath string) string {
	if m == nil {
		return assetPath
	}
	key := "/" + strings.TrimPrefix(path.Clean(assetPath), "/")
	if hash, ok := m.versions[key]; ok {
		return assetPath + "?v=" + hash
	}
	return assetPath
}

// Middleware wraps a static file handler with Cache-Control headers: requests
// carrying the current content hash in "?v=" receive a 1-year immutable policy,
// while unversioned or stale requests receive "no-cache" to force revalidation.
func (m *AssetManifest) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := "/" + strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if hash, ok := m.versions[key]; ok && r.URL.Query().Get("v") == hash {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		next.ServeHTTP(w, r)
	})
}
