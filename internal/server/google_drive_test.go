// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"software.drimotta.dev/repertorio/internal/gdrive"
	"software.drimotta.dev/repertorio/internal/gdrive/gdrivetest"
	"software.drimotta.dev/repertorio/internal/link"
	"software.drimotta.dev/repertorio/internal/sealed"
	"software.drimotta.dev/repertorio/internal/server"
	"software.drimotta.dev/repertorio/internal/song"
)

// driveMaxUpload is a small limit so tests can exceed it cheaply.
const driveMaxUpload = 1000

// driveFixture is a band with one song on a server connected to a fake Google.
type driveFixture struct {
	bandFixture
	google *gdrivetest.Google
	song   song.Song
}

func newDriveFixture(t *testing.T) driveFixture {
	t.Helper()
	f := driveFixture{bandFixture: newBandFixture(t), google: gdrivetest.New()}
	t.Cleanup(f.google.Close)
	box, err := sealed.NewBox(bytes.Repeat([]byte{7}, sealed.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	client := gdrive.New(gdrive.Config{
		ClientID: gdrivetest.ClientID, ClientSecret: gdrivetest.ClientSecret,
		RedirectURL: "https://app.example" + gdrive.CallbackPath, Endpoints: f.google.Endpoints(),
	})
	// Session cookies live in the database, so the fixture's logins still work.
	f.h = server.New(f.st, nil).WithAuthRequired(true).WithSecureCookies(false).
		WithGoogleDrive(client, box, driveMaxUpload).Handler()
	if f.song, err = f.st.Create(context.Background(), song.CreateInput{BandID: f.band.ID, Name: "Panis"}); err != nil {
		t.Fatal(err)
	}
	return f
}

// get sends a GET request carrying several cookies.
func (f driveFixture) get(path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", path, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

// startConnect opens the consent screen and returns the callback path Google
// sends the user to, with the state cookie set on the way.
func (f driveFixture) startConnect(t *testing.T, session *http.Cookie) (callback string, state *http.Cookie) {
	t.Helper()
	rec := f.get("/api/google-drive/connect?song="+f.song.ID, session)
	if rec.Code != http.StatusFound || len(rec.Result().Cookies()) != 1 {
		t.Fatalf("connect = %d, cookies %v", rec.Code, rec.Result().Cookies())
	}
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := noFollow.Get(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	u, err := url.Parse(res.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	return u.RequestURI(), rec.Result().Cookies()[0]
}

// connect runs the whole flow and returns where the user lands.
func (f driveFixture) connect(t *testing.T, session *http.Cookie) string {
	t.Helper()
	callback, state := f.startConnect(t, session)
	rec := f.get(callback, session, state)
	if rec.Code != http.StatusFound {
		t.Fatalf("callback = %d %s", rec.Code, rec.Body.String())
	}
	return rec.Header().Get("Location")
}

// landing is the page the user returns to with an outcome.
func (f driveFixture) landing(outcome string) string {
	return "/details?drive=" + outcome + "&id=" + f.song.ID
}

type driveStatus struct {
	Configured, Connected, NeedsReconnect bool
	Email                                 string
	MaxUploadBytes                        int64
}

func (f driveFixture) status(t *testing.T, session *http.Cookie) driveStatus {
	t.Helper()
	rec := f.do("GET", "/api/google-drive", "", session)
	var got driveStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 200 {
		t.Fatalf("status = %d %s", rec.Code, rec.Body.String())
	}
	return got
}

// upload posts a file the way details.js does; size is what the form claims.
func (f driveFixture) upload(category, name, content string, size int, c *http.Cookie) *httptest.ResponseRecorder {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	_ = form.WriteField("category", category)
	_ = form.WriteField("size", strconv.Itoa(size))
	part, _ := form.CreateFormFile("file", name)
	_, _ = part.Write([]byte(content))
	_ = form.Close()
	req := httptest.NewRequest("POST", "/api/songs/"+f.song.ID+"/links/upload", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Accept-Language", "en")
	if c != nil {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

// TestServer_DriveUpload connects an account, uploads a file, and checks both
// the file in Drive and the link the band sees.
func TestServer_DriveUpload(t *testing.T) {
	t.Parallel()
	f := newDriveFixture(t)

	if got := f.status(t, f.memberC); got != (driveStatus{Configured: true, MaxUploadBytes: driveMaxUpload}) {
		t.Errorf("status before connecting = %+v", got)
	}
	if got := f.connect(t, f.memberC); got != f.landing("connected") {
		t.Errorf("landed on %q", got)
	}
	want := driveStatus{Configured: true, Connected: true, Email: gdrivetest.Email, MaxUploadBytes: driveMaxUpload}
	if got := f.status(t, f.memberC); got != want {
		t.Errorf("status = %+v, want %+v", got, want)
	}
	if got := f.status(t, f.ownerC); got.Connected {
		t.Error("one member's connection shows up for another")
	}
	conn, err := f.st.GetGoogleConnection(context.Background(), f.member.ID)
	if err != nil || strings.Contains(conn.SealedToken, "refresh") {
		t.Errorf("stored token is not encrypted: %+v (%v)", conn, err)
	}

	rec := f.upload("recordings", "Ensaio.mp3", "notes", 5, f.memberC)
	var got struct {
		Link   link.Link
		Shared bool
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("upload = %d %s", rec.Code, rec.Body.String())
	}
	files := f.google.Files()
	file := files[len(files)-1]
	if file.Name != "Ensaio.mp3" || string(file.Content) != "notes" || !file.Shared || !got.Shared {
		t.Errorf("file = %+v, shared = %v", file, got.Shared)
	}
	if got.Link.Category != link.Recordings || got.Link.Name != "Ensaio.mp3" || got.Link.DriveFileID != file.ID {
		t.Errorf("link = %+v", got.Link)
	}

	// Removing the link must leave the file alone.
	if rec := f.do("DELETE", "/api/songs/"+f.song.ID+"/links/"+got.Link.ID, "", f.ownerC); rec.Code != 200 {
		t.Errorf("delete link = %d", rec.Code)
	}
	if len(f.google.Files()) != len(files) {
		t.Error("deleting the link touched the files in Drive")
	}
}

// TestServer_DriveUploadRejections checks each refusal and that none of them
// leaves a link behind.
func TestServer_DriveUploadRejections(t *testing.T) {
	t.Parallel()
	f := newDriveFixture(t)
	check := func(name string, rec *httptest.ResponseRecorder, status int, code, message string) {
		t.Helper()
		var body struct{ Code, Error string }
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != status || body.Code != code || !strings.Contains(body.Error, message) {
			t.Errorf("%s = %d %s, want %d %q %q", name, rec.Code, rec.Body.String(), status, code, message)
		}
	}

	check("not connected", f.upload("tabs", "a.pdf", "x", 1, f.memberC), 409, "not_connected", "Connect your Google Drive")
	f.connect(t, f.memberC)
	check("anonymous", f.upload("tabs", "a.pdf", "x", 1, nil), 401, "", "")
	check("outsider", f.upload("tabs", "a.pdf", "x", 1, f.outsidC), 404, "", "")
	check("bad category", f.upload("photos", "a.pdf", "x", 1, f.memberC), 400, "", "valid category")
	check("empty file", f.upload("tabs", "a.pdf", "", 0, f.memberC), 400, "", "empty")
	check("too large", f.upload("tabs", "a.pdf", "x", driveMaxUpload+1, f.memberC), 413, "", "larger than")
	check("understated size", f.upload("tabs", "a.pdf", strings.Repeat("x", 200), 5, f.memberC), 502, "", "Could not upload")
	check("not a form", f.do("POST", "/api/songs/"+f.song.ID+"/links/upload", "{}", f.memberC), 400, "", "Invalid request")

	f.google.FillStorage(true)
	check("full", f.upload("tabs", "a.pdf", "x", 1, f.memberC), 507, "", "full")
	f.google.FillStorage(false)

	f.google.RevokeAll()
	check("revoked", f.upload("tabs", "a.pdf", "x", 1, f.memberC), 409, "reconnect", "Reconnect")
	if got := f.status(t, f.memberC); !got.NeedsReconnect || !got.Connected {
		t.Errorf("status after revocation = %+v", got)
	}
	check("still revoked", f.upload("tabs", "a.pdf", "x", 1, f.memberC), 409, "reconnect", "Reconnect")
	if got := f.linksOf(t, f.song.ID); len(got) != 0 {
		t.Errorf("rejected uploads left links: %+v", got)
	}

	f.connect(t, f.memberC)
	if rec := f.upload("tabs", "a.pdf", "x", 1, f.memberC); rec.Code != 201 {
		t.Errorf("after reconnecting = %d %s", rec.Code, rec.Body.String())
	}
}

// TestServer_DriveSharingRefused keeps the link but tells the uploader that the
// band cannot open the file yet.
func TestServer_DriveSharingRefused(t *testing.T) {
	t.Parallel()
	f := newDriveFixture(t)
	f.connect(t, f.memberC)
	f.google.RefuseSharing(true)

	rec := f.upload("tabs", "a.pdf", "x", 1, f.memberC)
	if rec.Code != 201 || !strings.Contains(rec.Body.String(), `"shared":false`) || len(f.linksOf(t, f.song.ID)) != 1 {
		t.Errorf("upload = %d %s", rec.Code, rec.Body.String())
	}
}

// TestServer_DriveCallbackRejections checks that only the person who started
// the flow can finish it, so nobody can plant their Drive in another account.
func TestServer_DriveCallbackRejections(t *testing.T) {
	t.Parallel()
	f := newDriveFixture(t)
	callback, state := f.startConnect(t, f.memberC)
	otherCallback, _ := f.startConnect(t, f.memberC)

	for _, tc := range []struct {
		name, path string
		cookies    []*http.Cookie
		want       string
	}{
		{"signed out", callback, []*http.Cookie{state}, "/login"},
		{"no state cookie", callback, []*http.Cookie{f.memberC}, "/"},
		{"another user", callback, []*http.Cookie{f.ownerC, state}, "/"},
		{"another flow", otherCallback, []*http.Cookie{f.memberC, state}, f.landing("failed")},
		{"no state", gdrive.CallbackPath + "?code=x", []*http.Cookie{f.memberC, state}, f.landing("failed")},
		{"bad code", strings.Replace(callback, "code=", "code=bad", 1), []*http.Cookie{f.memberC, state}, f.landing("failed")},
	} {
		if rec := f.get(tc.path, tc.cookies...); rec.Code != 302 || rec.Header().Get("Location") != tc.want {
			t.Errorf("%s = %d %q, want %q", tc.name, rec.Code, rec.Header().Get("Location"), tc.want)
		}
	}

	f.google.DenyConsent(true)
	if got := f.connect(t, f.memberC); got != f.landing("denied") {
		t.Errorf("cancelled consent landed on %q", got)
	}
	f.google.DenyConsent(false)
	f.google.WithholdScope(true)
	if got := f.connect(t, f.memberC); got != f.landing("denied") {
		t.Errorf("unticked permission landed on %q", got)
	}
	for _, c := range []*http.Cookie{f.memberC, f.ownerC} {
		if f.status(t, c).Connected {
			t.Error("a rejected callback connected an account")
		}
	}
	if rec := f.get("/api/google-drive/connect"); rec.Header().Get("Location") != "/login" {
		t.Errorf("signed-out connect = %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

// TestServer_DriveDisconnect checks that access is withdrawn at Google too.
func TestServer_DriveDisconnect(t *testing.T) {
	t.Parallel()
	f := newDriveFixture(t)
	f.connect(t, f.memberC)

	rec := f.do("DELETE", "/api/google-drive", "", f.memberC)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"revoked":true`) || f.google.LiveTokens() != 0 {
		t.Errorf("disconnect = %d %s, live tokens %d", rec.Code, rec.Body.String(), f.google.LiveTokens())
	}
	if f.status(t, f.memberC).Connected {
		t.Error("still connected")
	}
	if rec := f.do("DELETE", "/api/google-drive", "", f.memberC); rec.Code != 200 {
		t.Errorf("second disconnect = %d", rec.Code)
	}

	// With Google unreachable the local copy must still go away.
	f.connect(t, f.memberC)
	f.google.Close()
	rec = f.do("DELETE", "/api/google-drive", "", f.memberC)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"revoked":false`) || f.status(t, f.memberC).Connected {
		t.Errorf("offline disconnect = %d %s", rec.Code, rec.Body.String())
	}
}

// TestServer_DriveNotConfigured checks the app without Google credentials.
func TestServer_DriveNotConfigured(t *testing.T) {
	t.Parallel()
	f := driveFixture{bandFixture: newBandFixture(t)}
	var err error
	if f.song, err = f.st.Create(context.Background(), song.CreateInput{BandID: f.band.ID, Name: "Panis"}); err != nil {
		t.Fatal(err)
	}

	if got := f.status(t, f.memberC); got != (driveStatus{}) {
		t.Errorf("status = %+v", got)
	}
	if rec := f.upload("tabs", "a.pdf", "x", 1, f.memberC); rec.Code != 501 || !strings.Contains(rec.Body.String(), "not set up") {
		t.Errorf("upload = %d %s", rec.Code, rec.Body.String())
	}
	if rec := f.get("/api/google-drive/connect?song="+f.song.ID, f.memberC); rec.Header().Get("Location") != f.landing("unavailable") {
		t.Errorf("connect = %d %q", rec.Code, rec.Header().Get("Location"))
	}
}
