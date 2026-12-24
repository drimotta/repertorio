// SPDX-License-Identifier: AGPL-3.0-or-later

package streaming_test

import (
	"net/url"
	"slices"
	"testing"

	"software.drimotta.dev/repertorio/internal/streaming"
)

// TestPlayerFor_SupportedLinks covers the shapes of link each service hands out.
func TestPlayerFor_SupportedLinks(t *testing.T) {
	t.Parallel()
	const (
		spotifyID  = "4uLU6hMCjMI75M1A2tKUQC"
		playlistID = "PLFgquLnL59alCl_2TQvOiD5Vgm1hCaGSI"
		tidalList  = "36ea71a8-445e-41a4-82ab-6628c581535d"
	)
	for raw, want := range map[string]string{
		"https://open.spotify.com/track/" + spotifyID + "?si=abc":      "https://open.spotify.com/embed/track/" + spotifyID,
		"  https://open.spotify.com/track/" + spotifyID + "  ":         "https://open.spotify.com/embed/track/" + spotifyID,
		"https://open.spotify.com/intl-pt/track/" + spotifyID:          "https://open.spotify.com/embed/track/" + spotifyID,
		"https://open.spotify.com/album/" + spotifyID:                  "https://open.spotify.com/embed/album/" + spotifyID,
		"https://open.spotify.com/embed/track/" + spotifyID:            "https://open.spotify.com/embed/track/" + spotifyID,
		"https://www.deezer.com/track/3135556":                         "https://widget.deezer.com/widget/auto/track/3135556",
		"https://www.deezer.com/br/track/3135556?utm_source=x":         "https://widget.deezer.com/widget/auto/track/3135556",
		"https://deezer.com/pt-br/album/302127":                        "https://widget.deezer.com/widget/auto/album/302127",
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=10":             "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ",
		"https://m.youtube.com/watch?v=dQw4w9WgXcQ":                    "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ",
		"https://youtu.be/dQw4w9WgXcQ?si=abc":                          "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ",
		"https://www.youtube.com/shorts/dQw4w9WgXcQ":                   "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ",
		"https://music.youtube.com/watch?v=dQw4w9WgXcQ&list=RDAMVM":    "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ",
		"https://music.youtube.com/playlist?list=" + playlistID:        "https://www.youtube-nocookie.com/embed/videoseries?list=" + playlistID,
		"https://tidal.com/browse/track/1781887":                       "https://embed.tidal.com/tracks/1781887",
		"https://tidal.com/track/1781887/u":                            "https://embed.tidal.com/tracks/1781887",
		"https://listen.tidal.com/album/1781886":                       "https://embed.tidal.com/albums/1781886",
		"https://tidal.com/browse/playlist/" + tidalList:               "https://embed.tidal.com/playlists/" + tidalList,
		"https://music.apple.com/us/album/some-song/1559523357?i=155":  "https://embed.music.apple.com/us/album/some-song/1559523357?i=155",
		"https://music.apple.com/br/album/can%C3%A7%C3%A3o/1559523357": "https://embed.music.apple.com/br/album/can%C3%A7%C3%A3o/1559523357",
		"https://music.apple.com/br/song/some-song/1559523359":         "https://embed.music.apple.com/br/song/some-song/1559523359",
		"https://soundcloud.com/forss/flickermood?utm_source=x":        "https://w.soundcloud.com/player/?url=https%3A%2F%2Fsoundcloud.com%2Fforss%2Fflickermood",
		"https://m.soundcloud.com/forss/sets/soulhack":                 "https://w.soundcloud.com/player/?url=https%3A%2F%2Fsoundcloud.com%2Fforss%2Fsets%2Fsoulhack",
	} {
		player := streaming.PlayerFor(raw)
		if player == nil {
			t.Errorf("PlayerFor(%q) = nil, want %q", raw, want)
			continue
		}
		if player.URL != want {
			t.Errorf("PlayerFor(%q).URL = %q, want %q", raw, player.URL, want)
		}
		if player.Service == "" || player.Height <= 0 {
			t.Errorf("PlayerFor(%q) lacks a service name or height: %+v", raw, player)
		}
		// The content policy is built from Origins, so a missing one would
		// leave an empty box on the page.
		u, err := url.Parse(player.URL)
		if err != nil || !slices.Contains(streaming.Origins(), u.Scheme+"://"+u.Host) {
			t.Errorf("Origins() lacks the origin of %q", player.URL)
		}
	}
}

// TestPlayerFor_OtherLinks checks that nothing but a recognised link becomes a
// player, above all lookalike hosts and IDs that could rewrite the address.
func TestPlayerFor_OtherLinks(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{
		"",
		"not a link",
		"javascript:alert(1)",
		"ftp://open.spotify.com/track/4uLU6hMCjMI75M1A2tKUQC",
		"https://example.com/track/1",
		"https://open.spotify.com.evil.test/track/4uLU6hMCjMI75M1A2tKUQC",
		"https://evil.test@example.com/open.spotify.com/track/1",
		"https://open.spotify.com/",
		"https://open.spotify.com/track/",
		"https://open.spotify.com/user/someone",
		"https://open.spotify.com/track/..%2F..%2Fevil",
		"https://www.deezer.com/track/abc",
		"https://www.youtube.com/watch?v=short",
		"https://www.youtube.com/watch?v=dQw4w9WgXc%22",
		"https://www.youtube.com/@channel",
		"https://tidal.com/browse/track/abc",
		"https://music.apple.com/us/album/x/abc",
		"https://music.apple.com/us/album/../1559523357",
		"https://soundcloud.com/forss",
		"https://soundcloud.com/forss/tracks",
		"https://soundcloud.com/discover/sets/weekly",
	} {
		if player := streaming.PlayerFor(raw); player != nil {
			t.Errorf("PlayerFor(%q) = %+v, want none", raw, player)
		}
	}
}
