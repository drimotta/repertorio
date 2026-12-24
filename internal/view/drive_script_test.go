// SPDX-License-Identifier: AGPL-3.0-or-later

package view_test

import (
	"strings"
	"testing"
)

// TestDriveScriptUploadsDirectly guards against files going through our server
// again, where the reverse proxy's size limit would reject most recordings.
func TestDriveScriptUploadsDirectly(t *testing.T) {
	t.Parallel()

	script := pageScripts(t)["drive.js"]
	for _, want := range []string{`/links/uploads"`, `uploadsURL + "/finish"`, `xhr.open("PUT", session.uploadUrl)`,
		"ticket: recallTicket(key)", "rememberTicket(key, session.ticket)"} {
		if !strings.Contains(script, want) {
			t.Errorf("drive.js is missing %s", want)
		}
	}
	for _, relay := range []string{`/links/upload"`, "FormData"} {
		if strings.Contains(script, relay) {
			t.Errorf("drive.js still sends files through the server: %s", relay)
		}
	}
}

// TestLinksScriptAddReplaces checks that a link confirmed twice is shown once.
func TestLinksScriptAddReplaces(t *testing.T) {
	t.Parallel()

	if !strings.Contains(pageScripts(t)["links.js"], "other.id !== link.id; }).concat(link)") {
		t.Error("links.js can list the same link twice")
	}
}
