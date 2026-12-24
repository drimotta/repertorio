// SPDX-License-Identifier: AGPL-3.0-or-later

// Package streaming turns links to music services into the address of the
// player each service offers for other sites to embed.
package streaming

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Player describes an embeddable player for one streaming link.
type Player struct {
	// Service is the name shown to people, such as "Spotify".
	Service string `json:"service"`
	// URL is the address to load in an iframe.
	URL string `json:"url"`
	// Height is how tall the service draws its player, in pixels.
	Height int `json:"height"`
}

// service knows how to recognise the links of one streaming service.
type service struct {
	name   string
	hosts  []string // Hosts of the links people paste, without "www.".
	origin string   // Where the player is served from.
	// player returns the player's path and query below origin, and its height.
	// segments are the non-empty parts of the link's path.
	player func(u *url.URL, segments []string) (path string, height int, ok bool)
}

// services lists every supported service. Adding one here is enough: the
// content security policy takes its allowed origins from this list.
var services = []service{
	{"Spotify", []string{"open.spotify.com"}, "https://open.spotify.com", spotifyPlayer},
	{"Deezer", []string{"deezer.com"}, "https://widget.deezer.com", deezerPlayer},
	// This host sets no tracking cookies until someone presses play.
	{"YouTube", []string{"youtube.com", "m.youtube.com", "music.youtube.com", "youtu.be"}, "https://www.youtube-nocookie.com", youtubePlayer},
	{"TIDAL", []string{"tidal.com", "listen.tidal.com"}, "https://embed.tidal.com", tidalPlayer},
	{"Apple Music", []string{"music.apple.com"}, "https://embed.music.apple.com", applePlayer},
	{"SoundCloud", []string{"soundcloud.com", "m.soundcloud.com"}, "https://w.soundcloud.com", soundcloudPlayer},
}

// IDs are matched strictly because they become part of the player's address.
var (
	alphanumericID = regexp.MustCompile(`^[A-Za-z0-9]+$`)
	numericID      = regexp.MustCompile(`^[0-9]+$`)
	youtubeVideoID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	youtubeListID  = regexp.MustCompile(`^[A-Za-z0-9_-]{12,}$`)
	uuidID         = regexp.MustCompile(`^[0-9a-fA-F-]{36}$`)
	countryCode    = regexp.MustCompile(`^[a-z]{2}$`)
	soundcloudName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

// PlayerFor returns the player for raw, or nil when raw is not a link to
// something a supported service can play.
func PlayerFor(raw string) *Player {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return nil
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	segments := strings.FieldsFunc(u.Path, func(r rune) bool { return r == '/' })
	for _, s := range services {
		if !slices.Contains(s.hosts, host) {
			continue
		}
		path, height, ok := s.player(u, segments)
		if !ok {
			return nil
		}
		return &Player{Service: s.name, URL: s.origin + path, Height: height}
	}
	return nil
}

// Origins lists the origins players are served from, for the content security
// policy.
func Origins() []string {
	origins := make([]string, 0, len(services))
	for _, s := range services {
		origins = append(origins, s.origin)
	}
	return origins
}

// kindAndID returns the last two segments of paths such as /br/track/123,
// whose language prefix varies.
func kindAndID(segments []string) (kind, id string, ok bool) {
	if len(segments) < 2 {
		return "", "", false
	}
	return segments[len(segments)-2], segments[len(segments)-1], true
}

func spotifyPlayer(_ *url.URL, segments []string) (string, int, bool) {
	kind, id, ok := kindAndID(segments)
	kinds := []string{"track", "album", "playlist", "artist", "episode", "show"}
	if !ok || !slices.Contains(kinds, kind) || !alphanumericID.MatchString(id) {
		return "", 0, false
	}
	height := 352 // Lists the tracks.
	if kind == "track" {
		height = 152
	}
	return "/embed/" + kind + "/" + id, height, true
}

func deezerPlayer(_ *url.URL, segments []string) (string, int, bool) {
	kind, id, ok := kindAndID(segments)
	if !ok || !slices.Contains([]string{"track", "album", "playlist"}, kind) || !numericID.MatchString(id) {
		return "", 0, false
	}
	height := 300 // Lists the tracks.
	if kind == "track" {
		height = 150
	}
	return "/widget/auto/" + kind + "/" + id, height, true
}

func youtubePlayer(u *url.URL, segments []string) (string, int, bool) {
	const height = 240
	video := u.Query().Get("v")
	switch {
	case strings.EqualFold(u.Hostname(), "youtu.be") && len(segments) == 1:
		video = segments[0]
	case len(segments) == 2 && slices.Contains([]string{"shorts", "live", "embed"}, segments[0]):
		video = segments[1]
	}
	if youtubeVideoID.MatchString(video) {
		return "/embed/" + video, height, true
	}
	list := u.Query().Get("list")
	if len(segments) == 1 && segments[0] == "playlist" && youtubeListID.MatchString(list) {
		return "/embed/videoseries?list=" + list, height, true
	}
	return "", 0, false
}

func tidalPlayer(_ *url.URL, segments []string) (string, int, bool) {
	// Shared links look like /browse/track/1 or /track/1/u.
	if len(segments) > 0 && segments[0] == "browse" {
		segments = segments[1:]
	}
	if len(segments) < 2 {
		return "", 0, false
	}
	kind, id := segments[0], segments[1]
	switch {
	case kind == "track" && numericID.MatchString(id):
		return "/tracks/" + id, 120, true
	case kind == "album" && numericID.MatchString(id):
		return "/albums/" + id, 300, true
	case kind == "playlist" && uuidID.MatchString(id):
		return "/playlists/" + id, 300, true
	}
	return "", 0, false
}

func applePlayer(u *url.URL, segments []string) (string, int, bool) {
	// Links look like /br/album/some-name/123, plus ?i=456 for one of its songs.
	if len(segments) != 4 || !countryCode.MatchString(segments[0]) ||
		!slices.Contains([]string{"album", "song"}, segments[1]) ||
		segments[2] == "." || segments[2] == ".." || !numericID.MatchString(segments[3]) {
		return "", 0, false
	}
	path := "/" + segments[0] + "/" + segments[1] + "/" + url.PathEscape(segments[2]) + "/" + segments[3]
	if track := u.Query().Get("i"); numericID.MatchString(track) {
		return path + "?i=" + track, 175, true
	}
	if segments[1] == "song" {
		return path, 175, true
	}
	return path, 450, true
}

func soundcloudPlayer(_ *url.URL, segments []string) (string, int, bool) {
	// Tracks are /artist/track and playlists /artist/sets/playlist.
	isSet := len(segments) == 3 && segments[1] == "sets"
	isProfileTab := len(segments) == 2 &&
		slices.Contains([]string{"tracks", "albums", "sets", "reposts", "likes", "popular-tracks"}, segments[1])
	if (len(segments) != 2 && !isSet) || isProfileTab || segments[0] == "discover" {
		return "", 0, false
	}
	for _, segment := range segments {
		if !soundcloudName.MatchString(segment) {
			return "", 0, false
		}
	}
	height := 166
	if isSet {
		height = 300 // Lists the tracks.
	}
	// The player takes the page's address; tracking parameters are left behind.
	page := "https://soundcloud.com/" + strings.Join(segments, "/")
	return "/player/?url=" + url.QueryEscape(page), height, true
}
