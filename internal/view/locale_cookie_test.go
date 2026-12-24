// SPDX-License-Identifier: AGPL-3.0-or-later

package view_test

import (
	"strings"
	"testing"
)

// TestBrowserLocaleCookieStaysInSync checks that i18n.js tells the server its
// language on every page load, not only when a language button is clicked.
// Otherwise the page and the API messages can end up in different languages.
func TestBrowserLocaleCookieStaysInSync(t *testing.T) {
	t.Parallel()

	script := readWebAsset(t, "i18n.js")
	_, rest, found := strings.Cut(script, "function writeLocaleCookie() {")
	if !found {
		t.Fatal("i18n.js has no writeLocaleCookie function")
	}
	body, _, _ := strings.Cut(rest, "\n  }")
	if !strings.Contains(body, "max-age=") {
		t.Error("the language cookie should outlive the browser session")
	}
	// Two-space indentation is the top level of the script's wrapper function.
	if !strings.Contains(script, "\n  writeLocaleCookie();") {
		t.Error("i18n.js should write the language cookie when it loads")
	}
}
