// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"errors"
	"testing"

	"software.drimotta.dev/repertorio/internal/project"
	"software.drimotta.dev/repertorio/internal/store"
)

// newBands creates two bands, so tests can check that data never crosses over.
func newBands(t *testing.T, st *store.SQLiteStore) (bandID, otherID string) {
	t.Helper()
	ctx := context.Background()
	owner, err := st.CreateUser(ctx, "rita@example.com", "", "Rita Lee", "Str0ng!Pass")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	ids := make([]string, 0, 2)
	for _, name := range []string{"Os Mutantes", "Tutti Frutti"} {
		band, err := st.CreateBand(ctx, owner.ID, name)
		if err != nil {
			t.Fatalf("CreateBand: %v", err)
		}
		ids = append(ids, band.ID)
	}
	return ids[0], ids[1]
}

func mustVenue(t *testing.T, st *store.SQLiteStore, bandID, name string) project.Venue {
	t.Helper()
	v, err := st.CreateVenue(context.Background(), bandID, project.VenueInput{Name: name})
	if err != nil {
		t.Fatalf("CreateVenue(%s): %v", name, err)
	}
	return v
}

func TestSQLiteStore_VenuesAreScopedToTheirBand(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newTestStore(t)
	bandID, otherID := newBands(t, st)

	mustVenue(t, st, bandID, "Sala B")
	circo := mustVenue(t, st, bandID, "Circo Voador")

	if _, err := st.UpdateVenue(ctx, otherID, circo.ID, project.VenueInput{Name: "X"}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("update from another band: got %v, want ErrNotFound", err)
	}
	if err := st.DeleteVenue(ctx, otherID, circo.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("delete from another band: got %v, want ErrNotFound", err)
	}
	got, err := st.UpdateVenue(ctx, bandID, circo.ID, project.VenueInput{Name: "Circo Voador", City: "Rio"})
	if err != nil || got.City != "Rio" || got.BandID != bandID {
		t.Fatalf("UpdateVenue = %+v, %v", got, err)
	}

	list, err := st.ListVenues(ctx, bandID)
	if err != nil || len(list) != 2 || list[0].Name != "Circo Voador" {
		t.Fatalf("expected two venues ordered by name, got %+v, %v", list, err)
	}
	if err := st.DeleteVenue(ctx, bandID, circo.ID); err != nil {
		t.Fatalf("DeleteVenue: %v", err)
	}
	if err := st.DeleteVenue(ctx, bandID, circo.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("second delete: got %v, want ErrNotFound", err)
	}
	if list, _ = st.ListVenues(ctx, bandID); len(list) != 1 {
		t.Fatalf("deleted venue still listed: %+v", list)
	}
	if list, _ = st.ListVenues(ctx, otherID); len(list) != 0 {
		t.Fatalf("other band sees venues: %+v", list)
	}
}
