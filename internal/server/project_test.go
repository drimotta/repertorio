// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"software.drimotta.dev/repertorio/internal/project"
	"software.drimotta.dev/repertorio/internal/song"
)

func TestServer_ProjectPermissions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newBandFixture(t)
	venue, err := f.st.CreateVenue(ctx, f.band.ID, project.VenueInput{Name: "Circo Voador"})
	if err != nil {
		t.Fatal(err)
	}
	tour, err := f.st.CreateProject(ctx, f.band.ID, project.Input{Kind: "tour", Name: "Summer"})
	if err != nil {
		t.Fatal(err)
	}
	item, err := f.st.Create(ctx, song.CreateInput{BandID: f.band.ID, Name: "Panis et Circenses"})
	if err != nil {
		t.Fatal(err)
	}

	base := "/api/bands/" + f.band.ID
	projects, venues := base+"/projects", base+"/venues"
	tourPath, venuePath := projects+"/"+tour.ID, venues+"/"+venue.ID
	show := fmt.Sprintf(`{"kind":"show","startsAt":"2027-03-14T21:00","venueId":%q,"tourId":%q}`, venue.ID, tour.ID)
	setlist := fmt.Sprintf(`{"songIds":[%q]}`, item.ID)

	// Order matters: denied requests run first, and deletions last.
	for _, tc := range []struct {
		name, method, path, body string
		cookie                   *http.Cookie
		want                     int
	}{
		{"anonymous cannot list", "GET", projects, "", nil, 401},
		{"outsider cannot list", "GET", projects, "", f.outsidC, 404},
		{"outsider cannot create", "POST", projects, show, f.outsidC, 404},
		{"outsider cannot list venues", "GET", venues, "", f.outsidC, 404},
		{"member lists", "GET", projects, "", f.memberC, 200},
		{"member lists venues", "GET", venues, "", f.memberC, 200},
		{"member cannot create", "POST", projects, show, f.memberC, 403},
		{"member cannot edit", "PUT", tourPath, `{"kind":"tour","name":"X"}`, f.memberC, 403},
		{"member cannot delete", "DELETE", tourPath, "", f.memberC, 403},
		{"member cannot change setlist", "PUT", tourPath + "/setlist", setlist, f.memberC, 403},
		{"member cannot create venue", "POST", venues, `{"name":"X"}`, f.memberC, 403},
		{"member cannot edit venue", "PUT", venuePath, `{"name":"X"}`, f.memberC, 403},
		{"member cannot delete venue", "DELETE", venuePath, "", f.memberC, 403},
		{"owner creates show", "POST", projects, show, f.ownerC, 201},
		{"malformed body", "POST", projects, `{`, f.ownerC, 400},
		{"owner edits tour", "PUT", tourPath, `{"kind":"tour","name":"Winter"}`, f.ownerC, 200},
		{"owner sets setlist", "PUT", tourPath + "/setlist", setlist, f.ownerC, 200},
		{"song outside repertoire", "PUT", tourPath + "/setlist", `{"songIds":["nope"]}`, f.ownerC, 400},
		{"owner creates venue", "POST", venues, `{"name":"Studio"}`, f.ownerC, 201},
		{"owner edits venue", "PUT", venuePath, `{"name":"Circo","city":"Rio"}`, f.ownerC, 200},
		{"unknown project", "DELETE", projects + "/nope", "", f.ownerC, 404},
		{"owner deletes tour", "DELETE", tourPath, "", f.ownerC, 200},
		{"owner deletes venue", "DELETE", venuePath, "", f.ownerC, 200},
	} {
		if rec := f.do(tc.method, tc.path, tc.body, tc.cookie); rec.Code != tc.want {
			t.Errorf("%s: got %d (%s), want %d", tc.name, rec.Code, rec.Body, tc.want)
		}
	}

	rec := f.do("GET", projects, "", f.memberC)
	var body struct {
		Projects []project.Project `json:"projects"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Projects) != 1 || body.Projects[0].TourID != "" || body.Projects[0].Venue.City != "Rio" {
		t.Fatalf("expected the show to outlive its tour and venue, got %s", rec.Body)
	}
}

func TestServer_ProjectErrorsAreLocalized(t *testing.T) {
	t.Parallel()
	f := newBandFixture(t)
	base := "/api/bands/" + f.band.ID
	for _, tc := range []struct{ path, body, field, message string }{
		{"/projects", `{"kind":"tour"}`, "name", "Enter a name."},
		{"/projects", `{"kind":"show"}`, "startsAt", "Enter the date and time."},
		{"/projects", `{"kind":"show","startsAt":"2027-03-14T21:00"}`, "venueId", "Choose a venue."},
		{"/venues", `{}`, "name", "Enter a name."},
	} {
		rec := f.do("POST", base+tc.path, tc.body, f.ownerC)
		var got struct{ Field, Error string }
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		if rec.Code != 400 || got.Field != tc.field || got.Error != tc.message {
			t.Errorf("POST %s %s = %d %s", tc.path, tc.body, rec.Code, rec.Body)
		}
	}
}
