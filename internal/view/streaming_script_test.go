// SPDX-License-Identifier: AGPL-3.0-or-later

package view_test

import (
	"strings"
	"testing"

	"software.drimotta.dev/repertorio/internal/view"
)

// TestDetailsPageHasPlayerSlot checks the parts details.js needs to swap the
// streaming link for its player, all hidden until a song with one is loaded.
func TestDetailsPageHasPlayerSlot(t *testing.T) {
	t.Parallel()

	html := renderComponent(t, view.DetailsPage("en", "abc-1"))
	for _, want := range []string{
		`<div id="streaming-player" class="streaming-player" hidden></div>`,
		`id="remove-streaming-btn" class="delete-button" hidden`,
		`data-i18n-label="details.remove_player"`,
		`aria-label="Remove player"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("DetailsPage(en) missing %q", want)
		}
	}
}

// TestPlayerFrameSendsReferrer guards against dropping the referrer policy: the
// site only sends referrers to itself, and YouTube refuses to play without one.
func TestPlayerFrameSendsReferrer(t *testing.T) {
	t.Parallel()

	if !strings.Contains(pageScripts(t)["details.js"], `referrerPolicy = "strict-origin-when-cross-origin"`) {
		t.Error("details.js embeds players without a referrer policy")
	}
}
