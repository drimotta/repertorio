// SPDX-License-Identifier: AGPL-3.0-or-later

package view_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"software.drimotta.dev/repertorio/internal/i18n"
)

// TestSongStoreErrorsAreLocalized checks the song checks store.js runs before
// calling the API: their messages must match the server's in every language.
func TestSongStoreErrorsAreLocalized(t *testing.T) {
	t.Parallel()

	script := readWebAsset(t, "store.js")
	for _, match := range regexp.MustCompile(`\berror: "[^"]*"`).FindAllString(script, -1) {
		t.Errorf("store.js contains fixed text: %s", match)
	}
	// "app.title" is the first key of every locale table in i18n.js.
	tables := strings.Split(readWebAsset(t, "i18n.js"), `"app.title":`)[1:]
	for _, key := range []string{
		"song.name_required", "song.name_empty", "song.invalid_duration",
		"song.invalid_key", "song.invalid_field", "song.not_found",
	} {
		if !strings.Contains(script, `t("`+key+`")`) {
			t.Errorf("store.js does not use %q", key)
		}
		for i, locale := range []string{"pt-BR", "en", "es"} {
			if entry := `"` + key + `": ` + strconv.Quote(i18n.T(locale, key)); !strings.Contains(tables[i], entry) {
				t.Errorf("i18n.js (%s) missing %s", locale, entry)
			}
		}
	}
}
