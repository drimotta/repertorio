// SPDX-License-Identifier: AGPL-3.0-or-later

package view_test

import (
	"strings"
	"testing"
)

// TestSongListDetailsLinkSkipsKeyEditor guards against the details arrow, which
// sits inside the key cell, opening the key dropdown while the page navigates.
func TestSongListDetailsLinkSkipsKeyEditor(t *testing.T) {
	t.Parallel()

	_, handler, found := strings.Cut(pageScripts(t)["app.js"], `elements.songList.addEventListener("click"`)
	if !found {
		t.Fatal("app.js has no click handler on the song list")
	}
	// Only the code that runs before the whole-cell fallback can prevent it.
	beforeFallback, _, found := strings.Cut(handler, `event.target.closest(".table-cell")`)
	if !found {
		t.Fatal("app.js song list handler has no whole-cell fallback")
	}
	if !strings.Contains(beforeFallback, `event.target.closest(".details-link")`) {
		t.Error("clicking the details link also starts editing the key")
	}
}

// TestSongListPlayLink checks the play icon next to song names: it must not
// start editing the name, nor link to anything but a web address.
func TestSongListPlayLink(t *testing.T) {
	t.Parallel()

	script := pageScripts(t)["app.js"]
	_, handler, found := strings.Cut(script, `elements.songList.addEventListener("click"`)
	if !found {
		t.Fatal("app.js has no click handler on the song list")
	}
	beforeFallback, _, _ := strings.Cut(handler, `event.target.closest(".table-cell")`)
	if !strings.Contains(beforeFallback, `event.target.closest(".play-link")`) {
		t.Error("clicking the play icon also starts editing the name")
	}
	// Links are stored as typed, and "javascript:" would run in this session.
	if !strings.Contains(script, `/^https?:\/\//i.test(song.streamingUrl`) {
		t.Error("app.js links to streaming addresses without checking their scheme")
	}
}
