// SPDX-License-Identifier: AGPL-3.0-or-later

package view_test

import (
	"regexp"
	"strings"
	"testing"

	"software.drimotta.dev/repertorio/internal/view"
)

// mobileRules returns what a stylesheet declares from its phone section to the
// end. The section comes last so that no later rule of the file overrides it.
func mobileRules(t *testing.T, name string) string {
	t.Helper()
	_, rules, found := strings.Cut(readWebAsset(t, name), "   Phones and touch screens\n")
	if !found {
		t.Fatalf("%s has no section for phones", name)
	}
	return rules
}

// TestPhoneStyles guards the rules that keep pages usable on a phone.
func TestPhoneStyles(t *testing.T) {
	t.Parallel()
	for name, wants := range map[string][]string{
		// Safari zooms into any focused field whose text is under 16px.
		"styles.css": {"font-size: 16px", ".details-row--meta"},
		"shell.css":  {"font-size: 16px", "content: attr(data-label)", "(pointer: coarse)", "min-height: 44px"},
		"admin.css":  {".member-row"},
	} {
		rules := mobileRules(t, name)
		for _, want := range wants {
			if !strings.Contains(rules, want) {
				t.Errorf("%s has no %q for phones", name, want)
			}
		}
	}
	// The admin toolbar takes the 16px text from .field-input, in shell.css.
	if regexp.MustCompile(`class="toolbar-(input|select)`).MatchString(readWebAsset(t, "../../../internal/view/admin.templ")) {
		t.Error("toolbar fields must also carry .field-input")
	}
	// Songs are not laid out in columns on phones, so column names would mislead.
	if !strings.Contains(mobileRules(t, "styles.css"), ".table-header {\n    display: none;") {
		t.Error("the song list header must be hidden on phones")
	}
	// A plain 1fr column grows with a long link name and widens the whole page.
	if strings.Contains(mobileRules(t, "styles.css"), "columns: 1fr;") {
		t.Error("one-column grids need minmax(0, 1fr) so that long names cannot widen the page")
	}
	// The drawer always has room for its labels, however the desktop sidebar was left.
	if !strings.Contains(readWebAsset(t, "shell.css"), "@media (min-width: 761px) {\n  .app-shell.is-collapsed") {
		t.Error("the collapsed sidebar must only apply to wide screens")
	}
}

// TestSongListHasNoManualOrder checks that songs are only sorted: the order in
// which a band plays them belongs to its setlists.
func TestSongListHasNoManualOrder(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"app.js", "store.js", "styles.css", "i18n.js"} {
		for _, gone := range []string{"drag", "reorder", "sort.custom", `"custom"`} {
			if strings.Contains(strings.ToLower(readWebAsset(t, name)), gone) {
				t.Errorf("%s still mentions %q", name, gone)
			}
		}
	}
	if !strings.Contains(readWebAsset(t, "store.js"), `let sortField = "name";`) {
		t.Error("songs do not start sorted by name")
	}
}

// TestTableCellsCarryTheirColumnName checks that shell.js names the cells, which
// phones show as a list without the header row.
func TestTableCellsCarryTheirColumnName(t *testing.T) {
	t.Parallel()
	if !strings.Contains(readWebAsset(t, "shell.js"), "dataset.label") {
		t.Error("shell.js does not label table cells")
	}
}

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
