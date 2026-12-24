// SPDX-License-Identifier: AGPL-3.0-or-later

// Package project defines what a band works towards: rehearsals, shows, and
// the tours grouping them, plus the reusable venues where they take place. It
// holds the types and validation shared by the store and the HTTP API.
package project

import (
	"strings"
	"time"

	"software.drimotta.dev/repertorio/internal/song"
)

// Kind tells rehearsals, shows, and tours apart.
type Kind string

// Supported project kinds.
const (
	KindRehearsal Kind = "rehearsal"
	KindShow      Kind = "show"
	KindTour      Kind = "tour"
)

// StartsAtLayout is the format of Project.StartsAt, matching the value of an
// HTML datetime-local input.
//
// This is deliberately a wall-clock time without a zone, unlike the unix
// *_at audit columns: "doors at 21:00" means 21:00 at the venue, and must not
// shift when a band member opens the page from another time zone.
const StartsAtLayout = "2006-01-02T15:04"

// Venue is a place saved by a band for reuse across rehearsals and shows.
type Venue struct {
	ID      string `json:"id"`
	BandID  string `json:"bandId"`
	Name    string `json:"name"`
	Address string `json:"address"`
	City    string `json:"city"`
}

// VenueInput holds the user-supplied fields of a venue.
type VenueInput struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	City    string `json:"city"`
}

// Project is a rehearsal, show, or tour. Tours have neither StartsAt nor Venue;
// rehearsals and shows always have both, and TourID when they belong to a tour.
// Setlist lists songs of the band's repertoire in playing order.
type Project struct {
	ID       string       `json:"id"`
	BandID   string       `json:"bandId"`
	Kind     Kind         `json:"kind"`
	Name     string       `json:"name"`
	StartsAt string       `json:"startsAt,omitempty"`
	Venue    *Venue       `json:"venue,omitempty"`
	TourID   string       `json:"tourId,omitempty"`
	Setlist  []song.Song  `json:"setlist"`
	Summary  song.Summary `json:"summary"`
}

// Input holds the user-supplied fields of a project. The setlist is saved
// separately.
type Input struct {
	Kind     Kind   `json:"kind"`
	Name     string `json:"name"`
	StartsAt string `json:"startsAt"`
	VenueID  string `json:"venueId"`
	TourID   string `json:"tourId"`
}

// NormalizeInput trims in and checks the rules of its kind. It cannot tell
// whether the venue and tour exist; the store checks that.
func NormalizeInput(in Input) (Input, error) {
	out := Input{
		Kind:     Kind(strings.TrimSpace(string(in.Kind))),
		Name:     strings.TrimSpace(in.Name),
		StartsAt: strings.TrimSpace(in.StartsAt),
		VenueID:  strings.TrimSpace(in.VenueID),
		TourID:   strings.TrimSpace(in.TourID),
	}
	switch out.Kind {
	case KindTour:
		return out, validateTour(out)
	case KindRehearsal, KindShow:
		return out, validateStop(out)
	default:
		return out, invalid("kind", "Tipo de projeto inválido.")
	}
}

// validateTour requires a name and rejects fields that only its stops have.
func validateTour(in Input) error {
	switch {
	case in.Name == "":
		return invalid("name", "Informe o nome da turnê.")
	case in.StartsAt != "":
		return invalid("startsAt", "Uma turnê não tem data própria.")
	case in.VenueID != "":
		return invalid("venueId", "Uma turnê não tem local próprio.")
	case in.TourID != "":
		return invalid("tourId", "Uma turnê não pode pertencer a outra.")
	}
	return nil
}

// validateStop requires the date, time, and venue of a rehearsal or show. The
// name is optional because the venue and date already identify it.
func validateStop(in Input) error {
	if _, err := time.Parse(StartsAtLayout, in.StartsAt); err != nil {
		return invalid("startsAt", "Informe a data e a hora.")
	}
	if in.VenueID == "" {
		return invalid("venueId", "Selecione um local.")
	}
	return nil
}

// NormalizeVenue trims in and requires a name.
func NormalizeVenue(in VenueInput) (VenueInput, error) {
	out := VenueInput{
		Name:    strings.TrimSpace(in.Name),
		Address: strings.TrimSpace(in.Address),
		City:    strings.TrimSpace(in.City),
	}
	if out.Name == "" {
		return out, invalid("name", "Informe o nome do local.")
	}
	return out, nil
}

// invalid builds the field-level error type already understood by the API.
func invalid(field, message string) error {
	return &song.ValidationError{Field: field, Message: message}
}
