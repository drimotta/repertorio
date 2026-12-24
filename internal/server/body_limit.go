// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	// maxBodyBytes leaves ample room for the largest request, a song with its
	// lyrics and notes.
	maxBodyBytes = 1 << 20
	// defaultBodyTimeout is how long a client may take to send its request.
	defaultBodyTimeout = 30 * time.Second
)

// WithBodyTimeout changes how long clients may take to send a request body.
func (s *Server) WithBodyTimeout(d time.Duration) *Server {
	s.bodyTimeout = d
	return s
}

// limitBodies reads each request body before handing the request on, refusing
// those that are too large or too slow. Otherwise anyone could fill the memory
// or keep connections busy without signing in.
//
// Reading ahead also lets the time limit cover the body alone: left in place, it
// would cut off handlers that wait for Google or the mail relay.
func (s *Server) limitBodies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body == nil || r.Body == http.NoBody || isFileUpload(r) {
			next.ServeHTTP(w, r)
			return
		}
		// Only real connections support deadlines; test recorders do not.
		conn := http.NewResponseController(w)
		_ = conn.SetReadDeadline(time.Now().Add(s.bodyTimeout))
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
		if err != nil {
			status := http.StatusRequestTimeout
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				status = http.StatusRequestEntityTooLarge
			}
			w.Header().Set("Connection", "close")
			writeError(w, status, "", reqMsg(r, "http.bad_request"))
			return
		}
		_ = conn.SetReadDeadline(time.Time{})

		buffered := r.Clone(r.Context())
		buffered.Body = io.NopCloser(bytes.NewReader(body))
		next.ServeHTTP(w, buffered)
	})
}

// isFileUpload recognizes the one route that streams files. It checks who is
// asking first and then applies its own size limit.
func isFileUpload(r *http.Request) bool {
	return r.Method == http.MethodPost &&
		strings.HasPrefix(r.URL.Path, "/api/songs/") && strings.HasSuffix(r.URL.Path, "/links/upload")
}
