// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"net/http"
	"strings"

	"software.drimotta.dev/repertorio/internal/streaming"
)

// contentPolicy tells browsers what pages may load and do. Scripts and styles
// only come from this site and never inline, so injected markup cannot run code.
// Google is there because browsers upload files straight to Google Drive, and
// the frame sources are the players of the supported streaming services.
var contentPolicy = strings.Join([]string{
	"default-src 'self'",
	"img-src 'self' data:",
	"connect-src 'self' https://www.googleapis.com",
	"frame-src " + strings.Join(streaming.Origins(), " "),
	"object-src 'none'",
	"base-uri 'none'",
	"form-action 'self'",
	"frame-ancestors 'none'",
}, "; ")

// securityHeaders adds the protections browsers only apply when asked to.
// Handlers may replace any of them with a stricter value.
func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY") // For browsers without frame-ancestors.
		h.Set("Referrer-Policy", "same-origin")
		// Browsers remember this one, so it must not reach a local http:// server.
		// Subdomains are left out because other sites may live there.
		if s.secureCookies {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}
