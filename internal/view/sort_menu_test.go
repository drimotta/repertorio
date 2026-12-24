// SPDX-License-Identifier: AGPL-3.0-or-later

package view_test

import (
	"strings"
	"testing"

	"software.drimotta.dev/repertorio/internal/view"
)

// TestSortMenu covers the menu that sorts songs on phones, where the table
// header with its sort buttons is hidden.
func TestSortMenu(t *testing.T) {
	t.Parallel()
	html := renderComponent(t, view.IndexPage("en"))
	if !strings.Contains(html, `id="sort-menu"`) || !strings.Contains(html, `aria-label="Sort by"`) {
		t.Error("IndexPage has no labelled sort menu")
	}
	// Every order that the header offers, plus the way back to the manual one.
	for _, order := range []string{"custom:asc", "name:asc", "name:desc", "duration:asc", "duration:desc", "key:asc", "key:desc"} {
		if !strings.Contains(html, `value="`+order+`"`) {
			t.Errorf("the sort menu does not offer %q", order)
		}
	}
	for _, key := range []string{"sort.label", "sort.custom", "sort.name_asc", "sort.name_desc", "sort.duration_asc", "sort.duration_desc", "sort.key_asc", "sort.key_desc"} {
		if n := strings.Count(readWebAsset(t, "i18n.js"), `"`+key+`":`); n != 3 {
			t.Errorf("i18n.js has %q in %d languages, want 3", key, n)
		}
	}
	if !strings.Contains(readWebAsset(t, "app.js"), "store.setSort(") {
		t.Error("app.js does not apply the chosen order")
	}
	if !strings.Contains(mobileRules(t, "styles.css"), ".sort-menu {") {
		t.Error("the sort menu is not shown on phones")
	}
}
