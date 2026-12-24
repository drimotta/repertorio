// SPDX-License-Identifier: AGPL-3.0-or-later

package view_test

import (
	"strings"
	"testing"

	"software.drimotta.dev/repertorio/internal/view"
)

// TestDetailFieldLabelsAreTranslated covers labels that phones show, so they
// have to follow the language switcher.
func TestDetailFieldLabelsAreTranslated(t *testing.T) {
	t.Parallel()
	html, tables := renderComponent(t, view.DetailsPage("en", "s")), strings.Split(readWebAsset(t, "i18n.js"), `"app.title":`)[1:]
	for _, key := range []string{"composer.duration_label", "details.bpm_label", "composer.key_label", "details.tuning_label"} {
		if !strings.Contains(html, `data-i18n="`+key+`"`) {
			t.Errorf("DetailsPage does not mark the %q label", key)
		}
		for i, table := range tables {
			if !strings.Contains(table, `"`+key+`":`) {
				t.Errorf("i18n.js table %d is missing %q", i, key)
			}
		}
	}
}
