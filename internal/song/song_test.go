// SPDX-License-Identifier: AGPL-3.0-or-later

package song_test

import (
	"testing"

	"software.drimotta.dev/repertorio/internal/song"
)

func TestNormalizeDuration(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "empty allowed", input: "", want: ""},
		{name: "spaces allowed", input: "   ", want: ""},
		{name: "canonical mm:ss", input: "04:20", want: "04:20"},
		{name: "single digit minute padded", input: "4:20", want: "04:20"},
		{name: "four digit shorthand", input: "0508", want: "05:08"},
		{name: "zero duration", input: "0:00", want: "00:00"},
		{name: "seconds >= 60 rejected", input: "04:60", wantErr: true},
		{name: "non-numeric rejected", input: "abc", wantErr: true},
		{name: "partial rejected", input: "04:", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := song.NormalizeDuration(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("NormalizeDuration(%q) expected error, got %q", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizeDuration(%q) unexpected error: %v", tc.input, err)
			}
			if got != tc.want {
				t.Fatalf("NormalizeDuration(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestNormalizeKey(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "empty allowed", input: "", want: ""},
		{name: "exact minor", input: "Em", want: "Em"},
		{name: "lowercase minor", input: "em", want: "Em"},
		{name: "sharp minor lowercase", input: "f#m", want: "F#m"},
		{name: "flat major", input: "bb", want: "Bb"},
		{name: "portuguese label without accent", input: "do maior", want: "C"},
		{name: "portuguese minor label", input: "Fá# menor", want: "F#m"},
		{name: "invalid key rejected", input: "H#", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := song.NormalizeKey(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("NormalizeKey(%q) expected error, got %q", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizeKey(%q) unexpected error: %v", tc.input, err)
			}
			if got != tc.want {
				t.Fatalf("NormalizeKey(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestParseDurationSeconds(t *testing.T) {
	t.Parallel()

	if secs, ok := song.ParseDurationSeconds("04:20"); !ok || secs != 260 {
		t.Fatalf("got (%d, %v), want (260, true)", secs, ok)
	}
	if _, ok := song.ParseDurationSeconds(""); ok {
		t.Fatalf("expected false for empty duration")
	}
}

func TestFormatTotalDuration(t *testing.T) {
	t.Parallel()

	if got := song.FormatTotalDuration(21*60 + 1); got != "21:01" {
		t.Fatalf("got %q, want %q", got, "21:01")
	}
	if got := song.FormatTotalDuration(3600 + 5*60 + 9); got != "1:05:09" {
		t.Fatalf("got %q, want %q", got, "1:05:09")
	}
}

func TestValidateCreateInput(t *testing.T) {
	t.Parallel()

	got, err := song.ValidateCreateInput(song.CreateInput{
		Name:     "  Caos Honesto  ",
		Duration: "4:20",
		Key:      "em",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Name != "Caos Honesto" || got.Duration != "04:20" || got.Key != "Em" {
		t.Fatalf("unexpected normalized song: %+v", got)
	}

	if _, err := song.ValidateCreateInput(song.CreateInput{Name: "   "}); err == nil {
		t.Fatalf("expected validation error for empty name")
	}
}
