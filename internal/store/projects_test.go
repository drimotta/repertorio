// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"errors"
	"testing"

	"software.drimotta.dev/repertorio/internal/project"
	"software.drimotta.dev/repertorio/internal/song"
	"software.drimotta.dev/repertorio/internal/store"
)

func mustProject(t *testing.T, st *store.SQLiteStore, bandID string, in project.Input) project.Project {
	t.Helper()
	p, err := st.CreateProject(context.Background(), bandID, in)
	if err != nil {
		t.Fatalf("CreateProject(%+v): %v", in, err)
	}
	return p
}

// wantInvalid fails unless err is a validation error on field.
func wantInvalid(t *testing.T, err error, field string) {
	t.Helper()
	var valErr *song.ValidationError
	if !errors.As(err, &valErr) || valErr.Field != field {
		t.Errorf("got %v, want a validation error on %q", err, field)
	}
}

func TestSQLiteStore_ProjectsAndTours(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newTestStore(t)
	bandID, otherID := newBands(t, st)
	venue := mustVenue(t, st, bandID, "Circo Voador")

	tour := mustProject(t, st, bandID, project.Input{Kind: "tour", Name: "Verão"})
	show := mustProject(t, st, bandID, project.Input{Kind: "show", StartsAt: "2027-03-14T21:00", VenueID: venue.ID, TourID: tour.ID})
	rehearsal := mustProject(t, st, bandID, project.Input{Kind: "rehearsal", StartsAt: "2027-03-01T19:30", VenueID: venue.ID})

	if show.TourID != tour.ID || show.StartsAt != "2027-03-14T21:00" || show.Venue == nil || show.Venue.Name != "Circo Voador" {
		t.Fatalf("unexpected show: %+v", show)
	}
	if tour.Venue != nil || tour.StartsAt != "" || tour.Setlist == nil {
		t.Fatalf("unexpected tour: %+v", tour)
	}

	list, err := st.ListProjects(ctx, bandID)
	if err != nil || len(list) != 3 {
		t.Fatalf("ListProjects = %+v, %v", list, err)
	}
	if list[1].ID != rehearsal.ID || list[2].ID != show.ID {
		t.Fatalf("expected rehearsals and shows in date order, got %+v", list)
	}
	if other, _ := st.ListProjects(ctx, otherID); len(other) != 0 {
		t.Fatalf("other band sees projects: %+v", other)
	}

	// Move the rehearsal into the tour and give it a name.
	rehearsal, err = st.UpdateProject(ctx, bandID, rehearsal.ID, project.Input{
		Kind: "rehearsal", Name: "Geral", StartsAt: "2027-03-02T20:00", VenueID: venue.ID, TourID: tour.ID,
	})
	if err != nil || rehearsal.Name != "Geral" || rehearsal.TourID != tour.ID {
		t.Fatalf("UpdateProject = %+v, %v", rehearsal, err)
	}

	// Deleting the tour keeps its rehearsals and shows as standalone.
	if err := st.DeleteProject(ctx, bandID, tour.ID); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	list, _ = st.ListProjects(ctx, bandID)
	if len(list) != 2 || list[0].TourID != "" || list[1].TourID != "" {
		t.Fatalf("expected two standalone projects, got %+v", list)
	}
}

func TestSQLiteStore_ProjectReferencesStayInBand(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newTestStore(t)
	bandID, otherID := newBands(t, st)
	venue, otherVenue := mustVenue(t, st, bandID, "A"), mustVenue(t, st, otherID, "B")
	otherTour := mustProject(t, st, otherID, project.Input{Kind: "tour", Name: "Outra"})
	valid := project.Input{Kind: "show", StartsAt: "2027-03-14T21:00", VenueID: venue.ID}
	show := mustProject(t, st, bandID, valid)

	foreignVenue := valid
	foreignVenue.VenueID = otherVenue.ID
	_, err := st.CreateProject(ctx, bandID, foreignVenue)
	wantInvalid(t, err, "venueId")

	foreignTour := valid
	foreignTour.TourID = otherTour.ID
	_, err = st.CreateProject(ctx, bandID, foreignTour)
	wantInvalid(t, err, "tourId")

	// A show is not a tour, so nothing can be grouped under it.
	underShow := valid
	underShow.TourID = show.ID
	_, err = st.CreateProject(ctx, bandID, underShow)
	wantInvalid(t, err, "tourId")

	// Changing kind would leave a tour's stops or a show's date dangling.
	_, err = st.UpdateProject(ctx, bandID, show.ID, project.Input{Kind: "tour", Name: "X"})
	wantInvalid(t, err, "kind")

	if _, err := st.UpdateProject(ctx, otherID, show.ID, valid); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("update from another band: got %v, want ErrNotFound", err)
	}
	if err := st.DeleteProject(ctx, otherID, show.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("delete from another band: got %v, want ErrNotFound", err)
	}
}

func TestSQLiteStore_ProjectKeepsDeletedVenue(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newTestStore(t)
	bandID, _ := newBands(t, st)
	venue := mustVenue(t, st, bandID, "Circo Voador")
	in := project.Input{Kind: "show", StartsAt: "2027-03-14T21:00", VenueID: venue.ID}
	show := mustProject(t, st, bandID, in)
	if err := st.DeleteVenue(ctx, bandID, venue.ID); err != nil {
		t.Fatalf("DeleteVenue: %v", err)
	}

	in.Name = "Lançamento"
	got, err := st.UpdateProject(ctx, bandID, show.ID, in)
	if err != nil || got.Venue == nil || got.Venue.Name != "Circo Voador" {
		t.Fatalf("show should keep its deleted venue: %+v, %v", got, err)
	}
	_, err = st.CreateProject(ctx, bandID, in)
	wantInvalid(t, err, "venueId")
}
