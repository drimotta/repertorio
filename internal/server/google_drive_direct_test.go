// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"software.drimotta.dev/repertorio/internal/link"
	"software.drimotta.dev/repertorio/internal/song"
)

// uploadSession is the reply that starts a direct upload.
type uploadSession struct{ UploadURL, Ticket string }

func (f driveFixture) uploadsPath() string { return "/api/songs/" + f.song.ID + "/links/uploads" }

// start asks for an upload session.
func (f driveFixture) start(category, name string, size int, c *http.Cookie) *httptest.ResponseRecorder {
	body := fmt.Sprintf(`{"category":%q,"name":%q,"type":"audio/mpeg","size":%d}`, category, name, size)
	return f.do("POST", f.uploadsPath(), body, c)
}

// mustStart starts an upload that is expected to be accepted.
func (f driveFixture) mustStart(t *testing.T, name string, size int, c *http.Cookie) uploadSession {
	t.Helper()
	rec := f.start("recordings", name, size, c)
	var got uploadSession
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 201 || got.UploadURL == "" || got.Ticket == "" {
		t.Fatalf("start = %d %s", rec.Code, rec.Body.String())
	}
	return got
}

// finish reports the content as sent.
func (f driveFixture) finish(path, ticket string, c *http.Cookie) *httptest.ResponseRecorder {
	return f.do("POST", path+"/finish", fmt.Sprintf(`{"ticket":%q}`, ticket), c)
}

// send plays the browser's part, going straight to Google.
func send(t *testing.T, address, content string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPut, address, strings.NewReader(content))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("send = %d", res.StatusCode)
	}
}

// TestServer_DirectUpload follows a file sent by the browser until the band
// sees its link.
func TestServer_DirectUpload(t *testing.T) {
	t.Parallel()
	f := newDriveFixture(t)
	f.connect(t, f.memberC)
	session := f.mustStart(t, "Ensaio.mp3", 5, f.memberC)

	if rec := f.finish(f.uploadsPath(), session.Ticket, f.memberC); rec.Code != 409 || !strings.Contains(rec.Body.String(), `"code":"incomplete"`) {
		t.Errorf("finish before sending = %d %s", rec.Code, rec.Body.String())
	}
	send(t, session.UploadURL, "notes")
	rec := f.finish(f.uploadsPath(), session.Ticket, f.memberC)
	var got struct {
		Link   link.Link
		Shared bool
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 201 {
		t.Fatalf("finish = %d %s", rec.Code, rec.Body.String())
	}
	files := f.google.Files()
	file := files[len(files)-1]
	if file.Name != "Ensaio.mp3" || !file.Shared || !got.Shared || got.Link.DriveFileID != file.ID ||
		got.Link.Category != link.Recordings || got.Link.Name != "Ensaio.mp3" {
		t.Errorf("file = %+v, reply = %+v", file, got)
	}

	// The browser repeats the request when it never saw the reply.
	if rec := f.finish(f.uploadsPath(), session.Ticket, f.memberC); rec.Code != 201 || !strings.Contains(rec.Body.String(), got.Link.ID) {
		t.Errorf("repeated finish = %d %s", rec.Code, rec.Body.String())
	}
	if links := f.linksOf(t, f.song.ID); len(links) != 1 {
		t.Errorf("links = %+v, want one", links)
	}
}

// TestServer_DirectUploadRejections checks each refusal, and that a ticket only
// works for the user and song it was issued to.
func TestServer_DirectUploadRejections(t *testing.T) {
	t.Parallel()
	f := newDriveFixture(t)
	other, err := f.st.Create(context.Background(), song.CreateInput{BandID: f.band.ID, Name: "Outra"})
	if err != nil {
		t.Fatal(err)
	}
	check := func(name string, rec *httptest.ResponseRecorder, status int, message string) {
		t.Helper()
		if rec.Code != status || !strings.Contains(rec.Body.String(), message) {
			t.Errorf("%s = %d %s, want %d %q", name, rec.Code, rec.Body.String(), status, message)
		}
	}

	check("not connected", f.start("tabs", "a.pdf", 1, f.memberC), 409, `"code":"not_connected"`)
	f.connect(t, f.memberC)
	f.connect(t, f.ownerC)
	check("anonymous", f.start("tabs", "a.pdf", 1, nil), 401, "")
	check("outsider", f.start("tabs", "a.pdf", 1, f.outsidC), 404, "")
	check("bad body", f.do("POST", f.uploadsPath(), "{", f.memberC), 400, "Invalid request")
	check("bad category", f.start("photos", "a.pdf", 1, f.memberC), 400, "valid category")
	check("empty file", f.start("tabs", "a.pdf", 0, f.memberC), 400, "empty")
	check("too large", f.start("tabs", "a.pdf", driveMaxUpload+1, f.memberC), 413, "larger than")
	f.google.FillStorage(true)
	check("full", f.start("tabs", "a.pdf", 1, f.memberC), 507, "full")
	f.google.FillStorage(false)

	session := f.mustStart(t, "a.pdf", 5, f.memberC)
	send(t, session.UploadURL, "notes")
	check("another user's ticket", f.finish(f.uploadsPath(), session.Ticket, f.ownerC), 400, "Invalid request")
	check("another song", f.finish("/api/songs/"+other.ID+"/links/uploads", session.Ticket, f.memberC), 400, "Invalid request")
	check("forged ticket", f.finish(f.uploadsPath(), "forged", f.memberC), 400, "Invalid request")
	check("outsider finish", f.finish(f.uploadsPath(), session.Ticket, f.outsidC), 404, "")

	f.google.RevokeAll()
	check("revoked finish", f.finish(f.uploadsPath(), session.Ticket, f.memberC), 409, `"code":"reconnect"`)
	check("revoked start", f.start("tabs", "a.pdf", 1, f.memberC), 409, `"code":"reconnect"`)
	if !f.status(t, f.memberC).NeedsReconnect {
		t.Error("revoked access was not remembered")
	}
	if links := f.linksOf(t, f.song.ID); len(links) != 0 {
		t.Errorf("rejected uploads left links: %+v", links)
	}
}

// TestServer_DirectUploadIsIdempotent retries every step of one upload, also
// simultaneously, and expects one file and one link.
func TestServer_DirectUploadIsIdempotent(t *testing.T) {
	t.Parallel()
	f := newDriveFixture(t)
	f.connect(t, f.memberC)
	restart := func(ticket string) uploadSession {
		t.Helper()
		body := fmt.Sprintf(`{"category":"recordings","name":"a.mp3","type":"audio/mpeg","size":5,"ticket":%q}`, ticket)
		rec := f.do("POST", f.uploadsPath(), body, f.memberC)
		var got uploadSession
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 201 || got.Ticket == "" {
			t.Fatalf("restart = %d %s", rec.Code, rec.Body.String())
		}
		return got
	}

	first := restart("")
	second := restart(first.Ticket) // The first transfer failed.
	send(t, second.UploadURL, "notes")
	third := restart(second.Ticket) // Google had the file, but nobody knew.
	if third.UploadURL != "" {
		t.Errorf("asked to send a stored file again: %+v", third)
	}

	var wg sync.WaitGroup
	for _, s := range []uploadSession{first, second, third, first, second, third} {
		wg.Go(func() {
			if rec := f.finish(f.uploadsPath(), s.Ticket, f.memberC); rec.Code != 201 {
				t.Errorf("finish = %d %s", rec.Code, rec.Body.String())
			}
		})
	}
	wg.Wait()
	if links := f.linksOf(t, f.song.ID); len(links) != 1 {
		t.Errorf("links = %+v, want one", links)
	}
	if files := f.google.Files(); len(files) != 2 { // The folder and the file.
		t.Errorf("files = %+v, want one upload", files)
	}

	// A ticket that cannot be used starts over instead of blocking the upload.
	if s := restart("forged"); s.UploadURL == "" {
		t.Error("an unusable ticket left nothing to send to")
	}
	// Uploading the same file again on purpose, without a ticket, is a new upload.
	if s := restart(""); s.UploadURL == "" {
		t.Error("a new upload was mistaken for a retry")
	}
}
