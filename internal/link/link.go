// SPDX-License-Identifier: AGPL-3.0-or-later

// Package link defines the links and files attached to a song, their
// categories, and the validation rules shared by the store and HTTP API.
package link

import (
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"software.drimotta.dev/repertorio/internal/song"
)

// Category groups links by what they hold. The values are stored and sent over
// the API; the interface shows translated labels.
type Category string

// Every category a link can have.
const (
	Recordings Category = "recordings"
	Tabs       Category = "tabs"
	Ideas      Category = "ideas"
	Others     Category = "others"
)

// Categories lists every category in display order.
var Categories = []Category{Recordings, Tabs, Ideas, Others}

// Limits on user-supplied text, counted in characters.
const (
	MaxNameLength = 255
	MaxURLLength  = 2048
)

// Link is a named URL attached to one song.
type Link struct {
	ID       string   `json:"id"`
	SongID   string   `json:"songId"`
	Category Category `json:"category"`
	Name     string   `json:"name"`
	// URL is empty for some links saved before URLs became mandatory.
	URL string `json:"url"`
	// DriveFileID is set when the app uploaded the file to Google Drive, and
	// empty when someone pasted the URL.
	DriveFileID string `json:"driveFileId,omitempty"`
	CreatedAt   int64  `json:"createdAt"`
}

// Input holds the raw fields used to create a link.
type Input struct {
	Category string `json:"category"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	// ID, when set, makes creating the link repeatable. A new one is picked
	// otherwise. Like the fields below, it never comes from a request.
	ID string `json:"-"`
	// DriveFileID and CreatedBy come from the server, never from a request.
	DriveFileID string `json:"-"`
	CreatedBy   string `json:"-"`
}

// NormalizeCategory validates a category identifier.
func NormalizeCategory(raw string) (Category, error) {
	category := Category(strings.TrimSpace(raw))
	if !slices.Contains(Categories, category) {
		return "", &song.ValidationError{
			Field:   "category",
			Key:     "link.invalid_category",
			Message: "Selecione uma categoria válida.",
		}
	}
	return category, nil
}

// Normalize trims and validates in, naming the link after its URL when no name
// was given.
func Normalize(in Input) (Input, error) {
	category, err := NormalizeCategory(in.Category)
	if err != nil {
		return Input{}, err
	}
	in.Category = string(category)

	in.URL = strings.TrimSpace(in.URL)
	if !isWebURL(in.URL) {
		return Input{}, &song.ValidationError{
			Field:   "url",
			Key:     "link.invalid_url",
			Message: "Informe um link completo, começando com https://.",
		}
	}

	in.Name = strings.TrimSpace(in.Name)
	if utf8.RuneCountInString(in.Name) > MaxNameLength {
		return Input{}, &song.ValidationError{
			Field:   "name",
			Key:     "link.name_too_long",
			Message: "Use um nome mais curto.",
		}
	}
	if in.Name == "" {
		in.Name = in.URL
	}
	return in, nil
}

// isWebURL reports whether raw is an absolute http(s) URL of acceptable length.
// Other schemes are refused because band mates click these links, and
// "javascript:" would run in their session.
func isWebURL(raw string) bool {
	if utf8.RuneCountInString(raw) > MaxURLLength {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
