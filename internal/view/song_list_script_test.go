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
