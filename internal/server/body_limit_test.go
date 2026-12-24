// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"software.drimotta.dev/repertorio/internal/server"
)

func TestServer_RefusesHugeBodies(t *testing.T) {
	t.Parallel()
	f := newBandFixture(t)

	huge := `{"email":"` + strings.Repeat("a", 2<<20) + `"}`
	for _, path := range []string{"/api/auth/login", "/api/auth/forgot-password", "/api/auth/reset-password", "/api/auth/signup/abc"} {
		if code := f.do("POST", path, huge, nil).Code; code != http.StatusRequestEntityTooLarge {
			t.Errorf("huge POST %s = %d, want 413", path, code)
		}
	}

	// Long lyrics must keep working.
	lyrics := strings.Repeat("la ", 100_000)
	created := f.do("POST", "/api/songs", `{"name":"Panis et Circenses"}`, f.ownerC)
	id := decodeID(t, created)
	if rec := f.do("PUT", "/api/songs/"+id+"/details", `{"name":"Panis","lyrics":"`+lyrics+`"}`, f.ownerC); rec.Code != http.StatusOK {
		t.Errorf("saving long lyrics = %d, want 200", rec.Code)
	}
}

// TestServer_DropsStalledBodies checks that a client which never finishes its
// request cannot hold the connection open.
func TestServer_DropsStalledBodies(t *testing.T) {
	t.Parallel()
	f := newBandFixture(t)
	srv := httptest.NewServer(server.New(f.st, nil).WithAuthRequired(true).WithBodyTimeout(50 * time.Millisecond).Handler())
	t.Cleanup(srv.Close)

	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(conn, "POST /api/auth/login HTTP/1.1\r\nHost: x\r\nContent-Length: 100\r\n\r\n{"); err != nil {
		t.Fatalf("write: %v", err)
	}
	reply, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("connection still open: %v", err)
	}
	if !strings.HasPrefix(string(reply), "HTTP/1.1 408") {
		t.Errorf("reply = %.40q, want 408", reply)
	}
}

// decodeID returns the "id" of a JSON reply.
func decodeID(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.ID == "" {
		t.Fatalf("no id in reply %d %s", rec.Code, rec.Body)
	}
	return out.ID
}
