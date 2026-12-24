// SPDX-License-Identifier: AGPL-3.0-or-later

package view_test

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"software.drimotta.dev/repertorio/internal/i18n"
)

// readWebAsset returns a browser source file from cmd/repertorio/web.
func readWebAsset(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile("../../cmd/repertorio/web/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// TestAdminScriptHasNoHardcodedText guards against user-visible text written
// directly in admin.js, which would show in one language for every user.
func TestAdminScriptHasNoHardcodedText(t *testing.T) {
	t.Parallel()

	// Comments are prose, so they are dropped before looking for text.
	script := regexp.MustCompile(`(?s)/\*.*?\*/|(?m:^[ \t]*//[^\n]*$)`).ReplaceAllString(readWebAsset(t, "admin.js"), "")
	for name, pattern := range map[string]string{
		"accented text":       `[À-ÖØ-öø-ÿ]`,
		"text inside markup":  `>\s*\pL[\pL ]*[.<]`,
		"literal tooltip":     `title="\pL`,
		"literal toast":       `showToast\(\s*["']`,
		"literal textContent": `textContent = (?:[^;"(]*\? )?"\pL`,
		"literal plural":      `' \pL+\(s\)`,
		"fixed date locale":   `toLocaleDateString\("`,
	} {
		for _, match := range regexp.MustCompile(pattern).FindAllString(script, -1) {
			t.Errorf("admin.js contains %s: %q", name, match)
		}
	}
}

// TestAdminScriptKeysAreInBothCatalogs checks every admin key used by admin.js
// against the server catalog and i18n.js, whose translations must agree.
func TestAdminScriptKeysAreInBothCatalogs(t *testing.T) {
	t.Parallel()

	// "app.title" is the first key of every locale table in i18n.js.
	tables := strings.Split(readWebAsset(t, "i18n.js"), `"app.title":`)[1:]
	locales := []string{"pt-BR", "en", "es"}
	if len(tables) != len(locales) {
		t.Fatalf("i18n.js has %d locale tables, want %d", len(tables), len(locales))
	}
	keys := regexp.MustCompile(`"(admin\.[a-z_]+)"`).FindAllStringSubmatch(readWebAsset(t, "admin.js"), -1)
	if len(keys) == 0 {
		t.Fatal("admin.js uses no admin keys")
	}
	for _, match := range keys {
		key := match[1]
		for i, locale := range locales {
			text := i18n.T(locale, key)
			if text == key {
				t.Errorf("%s catalog is missing %q", locale, key)
			}
			if entry := `"` + key + `": ` + strconv.Quote(text); !strings.Contains(tables[i], entry) {
				t.Errorf("i18n.js (%s) missing %s", locale, entry)
			}
		}
	}
}

// TestAdminRerendersOnLanguageChange checks that rows built by admin.js, which
// carry no data-i18n attributes, are rebuilt when the language is switched.
func TestAdminRerendersOnLanguageChange(t *testing.T) {
	t.Parallel()

	_, rest, _ := strings.Cut(readWebAsset(t, "admin.js"), `addEventListener("repertorio:lang", function () {`)
	handler, _, _ := strings.Cut(rest, "\n  });")
	if !strings.Contains(handler, "renderAll()") {
		t.Error("admin.js does not re-render its tables on repertorio:lang")
	}
}
