// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"software.drimotta.dev/repertorio/internal/project"
	"software.drimotta.dev/repertorio/internal/song"
	"software.drimotta.dev/repertorio/internal/store"
)

func mustSong(t *testing.T, st *store.SQLiteStore, bandID, name string) song.Song {
	t.Helper()
	s, err := st.Create(context.Background(), song.CreateInput{BandID: bandID, Name: name, Duration: "03:00"})
	if err != nil {
		t.Fatalf("Create song %s: %v", name, err)
	}
	return s
}

func setlistNames(p project.Project) []string {
	names := make([]string, 0, len(p.Setlist))
	for _, s := range p.Setlist {
		names = append(names, s.Name)
	}
	return names
}

func TestSQLiteStore_Setlists(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newTestStore(t)
	bandID, otherID := newBands(t, st)
	a, b, c := mustSong(t, st, bandID, "A"), mustSong(t, st, bandID, "B"), mustSong(t, st, bandID, "C")
	foreign := mustSong(t, st, otherID, "X")
	venue := mustVenue(t, st, bandID, "Sala")
	tour := mustProject(t, st, bandID, project.Input{Kind: "tour", Name: "Verão"})
	show := mustProject(t, st, bandID, project.Input{Kind: "show", StartsAt: "2027-03-14T21:00", VenueID: venue.ID, TourID: tour.ID})

	got, err := st.SetSetlist(ctx, bandID, tour.ID, []string{c.ID, a.ID})
	if err != nil || !slices.Equal(setlistNames(got), []string{"C", "A"}) {
		t.Fatalf("SetSetlist = %v, %v", setlistNames(got), err)
	}
	if got.Summary.Count != 2 || got.Summary.TotalDuration != "06:00" {
		t.Fatalf("unexpected summary: %+v", got.Summary)
	}

	// A tour's setlist does not reach its shows.
	if show, err = st.GetProject(ctx, bandID, show.ID); err != nil || len(show.Setlist) != 0 {
		t.Fatalf("show should start with its own empty setlist: %v, %v", setlistNames(show), err)
	}
	if _, err := st.SetSetlist(ctx, bandID, show.ID, []string{a.ID, b.ID, c.ID}); err != nil {
		t.Fatalf("SetSetlist show: %v", err)
	}

	// Rejected setlists leave the saved one untouched.
	for name, ids := range map[string][]string{
		"song of another band": {a.ID, foreign.ID},
		"unknown song":         {"nope"},
		"repeated song":        {a.ID, b.ID, a.ID},
	} {
		_, err := st.SetSetlist(ctx, bandID, show.ID, ids)
		t.Log(name)
		wantInvalid(t, err, "songIds")
	}
	if _, err := st.SetSetlist(ctx, otherID, show.ID, nil); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("setlist from another band: got %v, want ErrNotFound", err)
	}

	// Songs deleted from the repertoire leave setlists, and undo brings them back.
	deleted, err := st.Delete(ctx, b.ID)
	if err != nil {
		t.Fatalf("Delete song: %v", err)
	}
	show, _ = st.GetProject(ctx, bandID, show.ID)
	if !slices.Equal(setlistNames(show), []string{"A", "C"}) || show.Summary.Count != 2 {
		t.Fatalf("deleted song still in setlist: %v", setlistNames(show))
	}
	if err := st.Restore(ctx, deleted); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	show, _ = st.GetProject(ctx, bandID, show.ID)
	if !slices.Equal(setlistNames(show), []string{"A", "B", "C"}) {
		t.Fatalf("restored song missing from setlist: %v", setlistNames(show))
	}

	list, err := st.ListProjects(ctx, bandID)
	if err != nil || !slices.Equal(setlistNames(list[0]), []string{"C", "A"}) || len(list[1].Setlist) != 3 {
		t.Fatalf("ListProjects setlists = %+v, %v", list, err)
	}
	if got, err = st.SetSetlist(ctx, bandID, show.ID, nil); err != nil || len(got.Setlist) != 0 {
		t.Fatalf("clearing setlist = %v, %v", setlistNames(got), err)
	}
}
