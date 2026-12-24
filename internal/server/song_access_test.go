// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"context"
	"net/http"
	"testing"

	"software.drimotta.dev/repertorio/internal/song"
)

// TestServer_SongsRequireBandMembership attacks every song route as a user who
// belongs to a different band and as a member who was removed, then checks the
// songs are untouched and that current members still have full access.
func TestServer_SongsRequireBandMembership(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newBandFixture(t)

	own, err := f.st.CreateBand(ctx, f.outsider.ID, "Outra Banda")
	if err != nil {
		t.Fatal(err)
	}
	mustSong := func(bandID, name string) song.Song {
		s, err := f.st.Create(ctx, song.CreateInput{BandID: bandID, Name: name})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	first := mustSong(f.band.ID, "Panis et Circenses")
	second := mustSong(f.band.ID, "Bat Macumba")
	foreign := mustSong(own.ID, "Alheia")
	deleted := mustSong(f.band.ID, "Apagada")
	if _, err := f.st.Delete(ctx, deleted.ID); err != nil {
		t.Fatal(err)
	}
	path := "/api/songs/" + first.ID

	type attempt struct{ name, method, path, body string }
	denied := []attempt{
		{"read details", "GET", path, ""},
		{"edit details", "PUT", path + "/details", `{"name":"Hacked"}`},
		{"edit field", "PATCH", path, `{"field":"name","value":"Hacked"}`},
		{"delete", "DELETE", path, ""},
		{"reorder", "PUT", "/api/songs/reorder", `{"orderedIds":["` + second.ID + `","` + first.ID + `"]}`},
		{"create", "POST", "/api/songs", `{"bandId":"` + f.band.ID + `","name":"Injected"}`},
		{"restore", "POST", "/api/songs/restore", `{"id":"new-id","bandId":"` + f.band.ID + `","name":"Injected"}`},
	}
	steal := func(name, id string) attempt {
		return attempt{name, "POST", "/api/songs/restore", `{"id":"` + id + `","bandId":"` + own.ID + `","name":"Stolen"}`}
	}
	checkUntouched := func(who string) {
		t.Helper()
		songs, err := f.st.ListByBand(ctx, f.band.ID)
		if err != nil || len(songs) != 2 || songs[0] != first || songs[1] != second {
			t.Fatalf("%s changed the band's songs: %+v (%v)", who, songs, err)
		}
	}

	// Naming a band the caller is in must not let them claim another's song.
	for _, a := range append([]attempt{steal("steal active", first.ID), steal("steal deleted", deleted.ID)}, denied...) {
		if rec := f.do(a.method, a.path, a.body, f.outsidC); rec.Code != http.StatusNotFound {
			t.Errorf("outsider: %s = %d, want 404 (%s)", a.name, rec.Code, rec.Body.String())
		}
	}
	checkUntouched("outsider")

	// A mixed reorder applies to the caller's own songs only.
	if rec := f.do("PUT", "/api/songs/reorder", `{"orderedIds":["`+second.ID+`","`+first.ID+`","`+foreign.ID+`"]}`, f.outsidC); rec.Code != 200 {
		t.Errorf("mixed reorder = %d, want 200", rec.Code)
	}
	checkUntouched("mixed reorder")

	for _, a := range []struct {
		attempt
		want int
	}{
		{attempt{"read details", "GET", path, ""}, 200},
		{attempt{"edit details", "PUT", path + "/details", `{"name":"Panis"}`}, 200},
		{attempt{"edit field", "PATCH", path, `{"field":"key","value":"C"}`}, 200},
		{attempt{"reorder, ignoring unknown IDs", "PUT", "/api/songs/reorder", `{"orderedIds":["temp-1","` + second.ID + `","` + first.ID + `"]}`}, 200},
		{attempt{"delete", "DELETE", path, ""}, 200},
		{attempt{"undo delete", "POST", "/api/songs/restore", `{"id":"` + first.ID + `","bandId":"` + f.band.ID + `","name":"Panis"}`}, 201},
		{attempt{"create in active band", "POST", "/api/songs", `{"name":"Nova"}`}, 201},
	} {
		if rec := f.do(a.method, a.path, a.body, f.memberC); rec.Code != a.want {
			t.Errorf("member: %s = %d, want %d (%s)", a.name, rec.Code, a.want, rec.Body.String())
		}
	}

	if err := f.st.RemoveBandMember(ctx, f.band.ID, f.member.ID); err != nil {
		t.Fatal(err)
	}
	for _, a := range denied {
		if rec := f.do(a.method, a.path, a.body, f.memberC); rec.Code != http.StatusNotFound {
			t.Errorf("removed member: %s = %d, want 404 (%s)", a.name, rec.Code, rec.Body.String())
		}
	}
}
