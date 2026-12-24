// SPDX-License-Identifier: AGPL-3.0-or-later

package project_test

import (
	"errors"
	"testing"

	"software.drimotta.dev/repertorio/internal/project"
	"software.drimotta.dev/repertorio/internal/song"
)

func TestNormalizeInput(t *testing.T) {
	t.Parallel()

	show := project.Input{Kind: "show", StartsAt: "2027-03-14T21:00", VenueID: "v1"}
	with := func(base project.Input, edit func(*project.Input)) project.Input {
		edit(&base)
		return base
	}
	cases := []struct {
		name      string
		in        project.Input
		wantField string // Empty when the input is valid.
	}{
		{"show without a name", show, ""},
		{"rehearsal in a tour", with(show, func(in *project.Input) { in.Kind, in.TourID = "rehearsal", "t1" }), ""},
		{"tour with only a name", project.Input{Kind: "tour", Name: "Verão"}, ""},
		{"unknown kind", with(show, func(in *project.Input) { in.Kind = "party" }), "kind"},
		{"show without date", with(show, func(in *project.Input) { in.StartsAt = "" }), "startsAt"},
		{"impossible date", with(show, func(in *project.Input) { in.StartsAt = "2027-02-30T21:00" }), "startsAt"},
		{"date without time", with(show, func(in *project.Input) { in.StartsAt = "2027-03-14" }), "startsAt"},
		{"rehearsal without venue", with(show, func(in *project.Input) { in.Kind, in.VenueID = "rehearsal", " " }), "venueId"},
		{"tour without name", project.Input{Kind: "tour", Name: "  "}, "name"},
		{"tour inside a tour", project.Input{Kind: "tour", Name: "Verão", TourID: "t1"}, "tourId"},
		{"tour with a date", project.Input{Kind: "tour", Name: "Verão", StartsAt: "2027-03-14T21:00"}, "startsAt"},
		{"tour with a venue", project.Input{Kind: "tour", Name: "Verão", VenueID: "v1"}, "venueId"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := project.NormalizeInput(tc.in)
			if tc.wantField == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			var valErr *song.ValidationError
			if !errors.As(err, &valErr) || valErr.Field != tc.wantField {
				t.Fatalf("got %v, want a validation error on %q", err, tc.wantField)
			}
		})
	}
}

func TestNormalizeInput_TrimsText(t *testing.T) {
	t.Parallel()
	got, err := project.NormalizeInput(project.Input{Kind: " tour ", Name: "  Verão 2027 "})
	if err != nil || got.Kind != project.KindTour || got.Name != "Verão 2027" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestNormalizeVenue(t *testing.T) {
	t.Parallel()
	got, err := project.NormalizeVenue(project.VenueInput{Name: " Circo Voador ", City: " Rio "})
	if err != nil || got.Name != "Circo Voador" || got.City != "Rio" {
		t.Fatalf("got %+v, %v", got, err)
	}
	var valErr *song.ValidationError
	if _, err := project.NormalizeVenue(project.VenueInput{City: "Rio"}); !errors.As(err, &valErr) || valErr.Field != "name" {
		t.Fatalf("expected a name validation error, got %v", err)
	}
}
