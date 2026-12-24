// SPDX-License-Identifier: AGPL-3.0-or-later

package link_test

import (
	"errors"
	"strings"
	"testing"

	"software.drimotta.dev/repertorio/internal/link"
	"software.drimotta.dev/repertorio/internal/song"
)

// TestNormalize_Accepts checks that valid input is trimmed and that a link
// without a name falls back to its URL.
func TestNormalize_Accepts(t *testing.T) {
	t.Parallel()

	for _, category := range link.Categories {
		got, err := link.Normalize(link.Input{
			Category: " " + string(category) + " ", Name: "  Demo ", URL: " https://example.com/a?b=c ",
		})
		if err != nil {
			t.Fatalf("Normalize(%s): %v", category, err)
		}
		want := link.Input{Category: string(category), Name: "Demo", URL: "https://example.com/a?b=c"}
		if got != want {
			t.Errorf("Normalize(%s) = %+v, want %+v", category, got, want)
		}
	}

	got, err := link.Normalize(link.Input{Category: "others", URL: "http://example.com"})
	if err != nil || got.Name != "http://example.com" {
		t.Errorf("unnamed link = %+v (%v), want its URL as the name", got, err)
	}
}

// TestNormalize_Rejects checks each invalid field, including URL schemes that
// would run code when a band mate clicks the link.
func TestNormalize_Rejects(t *testing.T) {
	t.Parallel()

	valid := link.Input{Category: "tabs", Name: "Tab", URL: "https://example.com"}
	cases := []struct {
		name  string
		edit  func(*link.Input)
		field string
	}{
		{"missing category", func(in *link.Input) { in.Category = "" }, "category"},
		{"unknown category", func(in *link.Input) { in.Category = "gravação" }, "category"},
		{"missing URL", func(in *link.Input) { in.URL = " " }, "url"},
		{"relative URL", func(in *link.Input) { in.URL = "example.com/file" }, "url"},
		{"script URL", func(in *link.Input) { in.URL = "javascript:alert(1)" }, "url"},
		{"no host", func(in *link.Input) { in.URL = "https:///file" }, "url"},
		{"long URL", func(in *link.Input) { in.URL = "https://example.com/" + strings.Repeat("a", link.MaxURLLength) }, "url"},
		{"long name", func(in *link.Input) { in.Name = strings.Repeat("é", link.MaxNameLength+1) }, "name"},
	}
	for _, tc := range cases {
		in := valid
		tc.edit(&in)
		_, err := link.Normalize(in)
		var valErr *song.ValidationError
		if !errors.As(err, &valErr) || valErr.Field != tc.field || valErr.Key == "" {
			t.Errorf("%s: err = %#v, want a translatable error on %q", tc.name, err, tc.field)
		}
	}
}
