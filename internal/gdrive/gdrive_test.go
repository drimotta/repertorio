// SPDX-License-Identifier: AGPL-3.0-or-later

package gdrive_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"software.drimotta.dev/repertorio/internal/gdrive"
	"software.drimotta.dev/repertorio/internal/gdrive/gdrivetest"
)

// testKey is a valid base64 token key.
var testKey = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))

// newClient returns a client wired to a fresh fake Google.
func newClient(t *testing.T) (*gdrive.Client, *gdrivetest.Google) {
	t.Helper()
	google := gdrivetest.New()
	t.Cleanup(google.Close)
	return gdrive.New(gdrive.Config{
		ClientID:     gdrivetest.ClientID,
		ClientSecret: gdrivetest.ClientSecret,
		RedirectURL:  "https://app.example/callback",
		Endpoints:    google.Endpoints(),
	}), google
}

// connect exchanges a fresh code for a refresh token.
func connect(t *testing.T, c *gdrive.Client, g *gdrivetest.Google) string {
	t.Helper()
	grant, err := c.Exchange(context.Background(), g.Code())
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	return grant.RefreshToken
}

func upload(c *gdrive.Client, token, name string) (gdrive.Uploaded, error) {
	return c.Upload(context.Background(), token, gdrive.File{Name: name, ContentType: "audio/mpeg", Size: 5}, strings.NewReader("notes"))
}

func TestLoadConfig(t *testing.T) {
	t.Parallel()

	full := map[string]string{
		"GOOGLE_DRIVE_API_CLIENT_ID":     " id ",
		"GOOGLE_DRIVE_API_CLIENT_SECRET": "secret",
		"GOOGLE_DRIVE_API_TOKEN_KEY":     testKey,
		"REPERTORIO_BASE_URL":            "https://app.example/",
	}
	load := func(changes map[string]string) (*gdrive.Config, error) {
		return gdrive.LoadConfig(func(name string) string {
			if v, ok := changes[name]; ok {
				return v
			}
			return full[name]
		})
	}

	cfg, err := load(nil)
	if err != nil || cfg == nil {
		t.Fatalf("LoadConfig = %v, %v", cfg, err)
	}
	if cfg.ClientID != "id" || cfg.RedirectURL != "https://app.example/api/google-drive/callback" ||
		len(cfg.TokenKey) != 32 || cfg.MaxUploadBytes != 200<<20 {
		t.Errorf("config = %+v", cfg)
	}
	if cfg, err := load(map[string]string{"GOOGLE_DRIVE_API_MAX_UPLOAD_MB": "50"}); err != nil || cfg.MaxUploadBytes != 50<<20 {
		t.Errorf("custom limit = %+v (%v)", cfg, err)
	}
	// The app must run without the integration.
	if cfg, err := gdrive.LoadConfig(func(string) string { return "" }); cfg != nil || err != nil {
		t.Errorf("empty environment = %v, %v, want nil, nil", cfg, err)
	}
	for name, value := range map[string]string{
		"GOOGLE_DRIVE_API_CLIENT_ID":     "",
		"GOOGLE_DRIVE_API_CLIENT_SECRET": "",
		"GOOGLE_DRIVE_API_TOKEN_KEY":     "dG9vIHNob3J0",
		"REPERTORIO_BASE_URL":            "",
		"GOOGLE_DRIVE_API_MAX_UPLOAD_MB": "-1",
	} {
		if _, err := load(map[string]string{name: value}); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s=%q: err = %v, want one naming the variable", name, value, err)
		} else if strings.Contains(err.Error(), "secret ") {
			t.Errorf("%s: error leaks a value: %v", name, err)
		}
	}
}

func TestClient_AuthURL(t *testing.T) {
	t.Parallel()
	c, _ := newClient(t)

	u, err := url.Parse(c.AuthURL("the state"))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"client_id":     gdrivetest.ClientID,
		"redirect_uri":  "https://app.example/callback",
		"response_type": "code",
		"scope":         "https://www.googleapis.com/auth/drive.file",
		"access_type":   "offline",
		"prompt":        "consent",
		"state":         "the state",
	} {
		if got := u.Query().Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestClient_Exchange(t *testing.T) {
	t.Parallel()
	c, google := newClient(t)
	ctx := context.Background()

	grant, err := c.Exchange(ctx, google.Code())
	if err != nil || grant.RefreshToken == "" || grant.Email != gdrivetest.Email {
		t.Fatalf("Exchange = %+v, %v", grant, err)
	}
	if _, err := c.Exchange(ctx, "bogus"); err == nil {
		t.Error("Exchange accepted an unknown code")
	}
	google.WithholdScope(true)
	if _, err := c.Exchange(ctx, google.Code()); !errors.Is(err, gdrive.ErrScopeDenied) {
		t.Errorf("without the Drive scope: %v, want ErrScopeDenied", err)
	}
}

// TestClient_Upload checks the stored file, its folder, and its sharing, and
// that later uploads reuse the folder.
func TestClient_Upload(t *testing.T) {
	t.Parallel()
	c, google := newClient(t)
	token := connect(t, c, google)

	got, err := upload(c, token, "Ensaio.mp3")
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	if got.FileID == "" || !strings.Contains(got.URL, got.FileID) || !got.Shared {
		t.Errorf("uploaded = %+v", got)
	}
	if _, err := upload(c, token, "Outro.mp3"); err != nil {
		t.Fatalf("second Upload: %v", err)
	}
	files := google.Files()
	if len(files) != 3 {
		t.Fatalf("files = %+v, want one folder and two files", files)
	}
	folder, file := files[0], files[1]
	if folder.Name != gdrive.FolderName || folder.Shared {
		t.Errorf("folder = %+v, want it private", folder)
	}
	if file.Name != "Ensaio.mp3" || file.MIMEType != "audio/mpeg" || string(file.Content) != "notes" || !file.Shared {
		t.Errorf("file = %+v", file)
	}
	if file.Parent != folder.ID || files[2].Parent != folder.ID {
		t.Error("files are not in the shared app folder")
	}
}

func TestClient_UploadFailures(t *testing.T) {
	t.Parallel()
	c, google := newClient(t)
	token := connect(t, c, google)

	// The file exists by then, so a refused share must not look like a failure.
	google.RefuseSharing(true)
	if got, err := upload(c, token, "a.mp3"); err != nil || got.Shared || got.URL == "" {
		t.Errorf("sharing refused: %+v, %v, want an unshared upload", got, err)
	}
	google.FillStorage(true)
	if _, err := upload(c, token, "b.mp3"); !errors.Is(err, gdrive.ErrStorageFull) {
		t.Errorf("full account: %v, want ErrStorageFull", err)
	}
	google.RevokeAll()
	if _, err := upload(c, token, "c.mp3"); !errors.Is(err, gdrive.ErrAccessRevoked) {
		t.Errorf("revoked access: %v, want ErrAccessRevoked", err)
	}
}

// TestClient_UploadErrorHidesSession checks that a failed transfer does not leak
// the upload address, which grants write access on its own.
func TestClient_UploadErrorHidesSession(t *testing.T) {
	t.Parallel()
	c, google := newClient(t)
	token := connect(t, c, google)

	_, err := c.Upload(context.Background(), token, gdrive.File{Name: "a.mp3", ContentType: "audio/mpeg", Size: 50}, strings.NewReader("short"))
	if err == nil || strings.Contains(err.Error(), "/session/") {
		t.Errorf("err = %v, want a failure without the upload address", err)
	}
}

// TestClient_DirectUpload has the browser's part done by a plain HTTP client:
// it sends the content to the session address without any Google credentials.
func TestClient_DirectUpload(t *testing.T) {
	t.Parallel()
	c, google := newClient(t)
	token := connect(t, c, google)
	ctx := context.Background()

	session, err := c.StartUpload(ctx, token, gdrive.File{Name: "Ensaio.mp3", ContentType: "audio/mpeg", Size: 5}, "")
	if err != nil || session.FileID == "" || session.URL == "" {
		t.Fatalf("StartUpload = %+v, %v", session, err)
	}
	if _, err := c.FinishUpload(ctx, token, session.FileID); !errors.Is(err, gdrive.ErrFileMissing) {
		t.Errorf("finishing before the content arrived: %v, want ErrFileMissing", err)
	}

	req, _ := http.NewRequest(http.MethodPut, session.URL, strings.NewReader("notes"))
	req.Header.Set("Origin", "https://app.example")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if got := res.Header.Get("Access-Control-Allow-Origin"); res.StatusCode != 200 || got != "https://app.example" {
		t.Errorf("PUT = %d, allowed origin %q: the browser would be blocked", res.StatusCode, got)
	}

	got, err := c.FinishUpload(ctx, token, session.FileID)
	if err != nil || got.FileID != session.FileID || !strings.Contains(got.URL, session.FileID) || !got.Shared {
		t.Errorf("FinishUpload = %+v, %v", got, err)
	}
	files := google.Files()
	if len(files) != 2 || files[1].Name != "Ensaio.mp3" || files[1].Parent != files[0].ID || !files[1].Shared {
		t.Errorf("files = %+v", files)
	}

	google.RefuseSharing(true)
	if got, err := c.FinishUpload(ctx, token, session.FileID); err != nil || got.Shared {
		t.Errorf("sharing refused: %+v, %v, want an unshared upload", got, err)
	}
	google.FillStorage(true)
	if _, err := c.StartUpload(ctx, token, gdrive.File{Name: "b", ContentType: "a/b", Size: 1}, ""); !errors.Is(err, gdrive.ErrStorageFull) {
		t.Errorf("full account: %v, want ErrStorageFull", err)
	}
	google.RevokeAll()
	if _, err := c.FinishUpload(ctx, token, session.FileID); !errors.Is(err, gdrive.ErrAccessRevoked) {
		t.Errorf("revoked access: %v, want ErrAccessRevoked", err)
	}
}

// put sends content to an upload session, as the browser does.
func put(t *testing.T, address string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPut, address, strings.NewReader("notes"))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
}

// TestClient_ResumeUpload retries an upload before and after its content
// arrived, and after the owner threw the file away.
func TestClient_ResumeUpload(t *testing.T) {
	t.Parallel()
	c, google := newClient(t)
	token := connect(t, c, google)
	start := func(resume string) gdrive.Session {
		t.Helper()
		s, err := c.StartUpload(context.Background(), token, gdrive.File{Name: "a.mp3", ContentType: "audio/mpeg", Size: 5}, resume)
		if err != nil {
			t.Fatalf("StartUpload(%q): %v", resume, err)
		}
		return s
	}

	first := start("")
	second := start(first.FileID)
	if second.FileID != first.FileID || second.URL == "" {
		t.Errorf("retry before the content arrived = %+v, want the same file and an address", second)
	}
	put(t, second.URL)
	if third := start(first.FileID); third.FileID != first.FileID || third.URL != "" {
		t.Errorf("retry after the content arrived = %+v, want nothing left to send", third)
	}
	if files := google.Files(); len(files) != 2 { // The folder and the file.
		t.Errorf("files = %+v, want one upload", files)
	}

	google.Trash(first.FileID)
	if s := start(first.FileID); s.FileID == first.FileID || s.URL == "" {
		t.Errorf("retry after trashing = %+v, want a new file", s)
	}
	if _, err := c.FinishUpload(context.Background(), token, first.FileID); !errors.Is(err, gdrive.ErrFileMissing) {
		t.Errorf("finishing a trashed file: %v, want ErrFileMissing", err)
	}
}

// TestClient_ConcurrentUploadsShareFolder starts first uploads together, which
// must not leave the user with several folders.
func TestClient_ConcurrentUploadsShareFolder(t *testing.T) {
	t.Parallel()
	c, google := newClient(t)
	token := connect(t, c, google)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := c.StartUpload(context.Background(), token, gdrive.File{Name: "a", ContentType: "a/b", Size: 1}, ""); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if files := google.Files(); len(files) != 1 {
		t.Errorf("%d folders, want 1", len(files))
	}
}

func TestClient_Revoke(t *testing.T) {
	t.Parallel()
	c, google := newClient(t)
	token := connect(t, c, google)

	if err := c.Revoke(context.Background(), token); err != nil || google.LiveTokens() != 0 {
		t.Errorf("Revoke: %v, live tokens = %d", err, google.LiveTokens())
	}
	// Already revoked from the Google Account page: the goal is met.
	if err := c.Revoke(context.Background(), token); err != nil {
		t.Errorf("second Revoke: %v", err)
	}
}
