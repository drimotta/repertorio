// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"software.drimotta.dev/repertorio/internal/link"
	"software.drimotta.dev/repertorio/internal/song"
)

// linksOf fetches a song's links as the band member.
func (f bandFixture) linksOf(t *testing.T, songID string) []link.Link {
	t.Helper()
	rec := f.do("GET", "/api/songs/"+songID+"/links", "", f.memberC)
	var body struct{ Links []link.Link }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK || body.Links == nil {
		t.Fatalf("GET links = %d %s (%v)", rec.Code, rec.Body.String(), err)
	}
	return body.Links
}

// TestServer_Links walks through a link's life as a band member and checks the
// translated errors.
func TestServer_Links(t *testing.T) {
	t.Parallel()
	f := newBandFixture(t)
	item, err := f.st.Create(context.Background(), song.CreateInput{BandID: f.band.ID, Name: "Panis"})
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/songs/" + item.ID + "/links"
	if got := f.linksOf(t, item.ID); len(got) != 0 {
		t.Fatalf("new song has links: %+v", got)
	}

	// A client must not be able to claim a link came from a Drive upload.
	rec := f.do("POST", path, `{"category":"tabs","name":"Tab","url":"https://example.com/tab","driveFileId":"forged"}`, f.memberC)
	var created link.Link
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("POST link = %d %s", rec.Code, rec.Body.String())
	}
	if created.Category != link.Tabs || created.Name != "Tab" || created.DriveFileID != "" {
		t.Errorf("created = %+v", created)
	}
	if got := f.linksOf(t, item.ID); len(got) != 1 || got[0] != created {
		t.Errorf("links = %+v, want %+v", got, created)
	}

	for _, tc := range []struct {
		name, method, path, body string
		status                   int
		message                  string
	}{
		{"bad body", "POST", path, `{`, 400, "Invalid request body."},
		{"bad category", "POST", path, `{"category":"x","url":"https://example.com"}`, 400, "Select a valid category."},
		{"bad URL", "POST", path, `{"category":"tabs","url":"javascript:alert(1)"}`, 400, "Enter a full link, starting with https://."},
		{"unknown link", "DELETE", path + "/nope", "", 404, "Link not found."},
	} {
		rec := f.do(tc.method, tc.path, tc.body, f.memberC)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.message) {
			t.Errorf("%s = %d %s, want %d %q", tc.name, rec.Code, rec.Body.String(), tc.status, tc.message)
		}
	}

	if rec := f.do("DELETE", path+"/"+created.ID, "", f.memberC); rec.Code != http.StatusOK {
		t.Errorf("DELETE link = %d %s", rec.Code, rec.Body.String())
	}
	if got := f.linksOf(t, item.ID); len(got) != 0 {
		t.Errorf("links after delete = %+v", got)
	}
}

// TestServer_LinksRequireBandMembership attacks a song's links from another
// band, both directly and through a song the attacker does own.
func TestServer_LinksRequireBandMembership(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newBandFixture(t)
	own, err := f.st.CreateBand(ctx, f.outsider.ID, "Outra Banda")
	if err != nil {
		t.Fatal(err)
	}
	target, err := f.st.Create(ctx, song.CreateInput{BandID: f.band.ID, Name: "Panis"})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := f.st.Create(ctx, song.CreateInput{BandID: own.ID, Name: "Alheia"})
	if err != nil {
		t.Fatal(err)
	}
	kept, err := f.st.CreateLink(ctx, target.ID, link.Input{Category: "tabs", Name: "Tab", URL: "https://example.com"})
	if err != nil {
		t.Fatal(err)
	}

	path := "/api/songs/" + target.ID + "/links"
	body := `{"category":"tabs","url":"https://example.com"}`
	for _, tc := range []struct {
		name, method, path, body string
		cookie                   *http.Cookie
		want                     int
	}{
		{"anonymous list", "GET", path, "", nil, 401},
		{"anonymous create", "POST", path, body, nil, 401},
		{"outsider list", "GET", path, "", f.outsidC, 404},
		{"outsider create", "POST", path, body, f.outsidC, 404},
		{"outsider delete", "DELETE", path + "/" + kept.ID, "", f.outsidC, 404},
		{"delete through own song", "DELETE", "/api/songs/" + foreign.ID + "/links/" + kept.ID, "", f.outsidC, 404},
	} {
		if rec := f.do(tc.method, tc.path, tc.body, tc.cookie); rec.Code != tc.want {
			t.Errorf("%s = %d, want %d", tc.name, rec.Code, tc.want)
		}
	}
	if got := f.linksOf(t, target.ID); len(got) != 1 || got[0] != kept {
		t.Errorf("links changed: %+v", got)
	}
}
