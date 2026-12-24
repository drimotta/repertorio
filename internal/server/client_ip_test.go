// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"software.drimotta.dev/repertorio/internal/server"
	"software.drimotta.dev/repertorio/internal/store"
)

// TestServer_ClientIPForRateLimits checks which address the rate limits count,
// through the password recovery limit of 5 requests.
func TestServer_ClientIPForRateLimits(t *testing.T) {
	t.Parallel()
	const limit = 5

	for name, tc := range map[string]struct {
		remote    string
		forwarded func(i int) []string
		wantLast  int
	}{
		"invented entries before the proxy's do not help": {
			"@", func(i int) []string { return []string{fmt.Sprintf("10.0.0.%d, 203.0.113.9", i)} }, http.StatusTooManyRequests,
		},
		"an invented header line before the proxy's does not help": {
			"@", func(i int) []string { return []string{fmt.Sprintf("10.0.0.%d", i), "203.0.113.9"} }, http.StatusTooManyRequests,
		},
		"visitors behind the proxy are counted apart": {
			"127.0.0.1:4000", func(i int) []string { return []string{fmt.Sprintf("203.0.113.%d", i)} }, http.StatusOK,
		},
		"a direct visitor cannot use the header": {
			"198.51.100.7:4000", func(i int) []string { return []string{fmt.Sprintf("203.0.113.%d", i)} }, http.StatusTooManyRequests,
		},
		"addresses of one IPv6 network count as one visitor": {
			"@", func(i int) []string { return []string{fmt.Sprintf("2001:db8:1:2::%d", i)} }, http.StatusTooManyRequests,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st, err := store.OpenSQLite(":memory:")
			if err != nil {
				t.Fatalf("OpenSQLite: %v", err)
			}
			t.Cleanup(func() { _ = st.Close() })
			h := server.New(st, nil).WithMailer(&spyMailer{}).Handler()

			last := 0
			for i := 1; i <= limit+1; i++ {
				req := httptest.NewRequest(http.MethodPost, "/api/auth/forgot-password", bytes.NewBufferString(`{"email":"a@example.com"}`))
				req.RemoteAddr = tc.remote
				req.Header["X-Forwarded-For"] = tc.forwarded(i)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				last = rec.Code
			}
			if last != tc.wantLast {
				t.Errorf("request %d = %d, want %d", limit+1, last, tc.wantLast)
			}
		})
	}
}
