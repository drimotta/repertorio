// SPDX-License-Identifier: AGPL-3.0-or-later

package view_test

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"software.drimotta.dev/repertorio/internal/i18n"
)

// pageScripts returns every browser script except the catalog itself, by name.
func pageScripts(t *testing.T) map[string]string {
	t.Helper()
	files, err := filepath.Glob("../../cmd/repertorio/web/*.js")
	if err != nil || len(files) == 0 {
		t.Fatalf("no browser scripts found: %v", err)
	}
	comments := regexp.MustCompile(`(?s)/\*.*?\*/|(?m:^[ \t]*//[^\n]*$)`)
	out := map[string]string{}
	for _, file := range files {
		// Third-party code is not ours to translate.
		if name := filepath.Base(file); name != "i18n.js" && !strings.HasPrefix(name, "intl-tel-input") {
			out[name] = comments.ReplaceAllString(readWebAsset(t, name), "")
		}
	}
	return out
}

// TestPageScriptsHaveNoHardcodedText guards against user-visible text written
// directly in a script, which would show in one language for every user.
func TestPageScriptsHaveNoHardcodedText(t *testing.T) {
	t.Parallel()

	patterns := map[string]string{
		"literal property": `\.(?:textContent|title|placeholder|label) =\s+["']\pL`,
		"literal label":    `"aria-label", ["']\pL`,
		"literal call":     `(?:setStatus|showToast|showError|prompt|alert|confirm)\(["']\pL`,
		"literal fallback": `\|\| ["']\pL[^"']*["']`,
		"key name":         `(?:label|group): "\pL`,
		"accented text":    `["'][^"'\n]*[À-ÖØ-öø-ÿ][^"'\n]*["']`,
	}
	// Technical defaults that are never displayed.
	technical := regexp.MustCompile(`\|\| "(?:all|after|asc|desc|name|rgb[^"]*)"`)
	for name, script := range pageScripts(t) {
		// These two pass a fallback next to every key, for when i18n.js is absent.
		if name == "forgot-password.js" || name == "reset-password.js" {
			continue
		}
		for kind, pattern := range patterns {
			for _, match := range regexp.MustCompile(pattern).FindAllString(script, -1) {
				if !technical.MatchString(match) {
					t.Errorf("%s contains %s: %s", name, kind, match)
				}
			}
		}
	}
}

// TestPageScriptKeysAreInBothCatalogs checks every key the scripts use against
// the server catalog and i18n.js, whose translations must agree.
func TestPageScriptKeysAreInBothCatalogs(t *testing.T) {
	t.Parallel()

	// "app.title" is the first key of every locale table in i18n.js.
	tables := strings.Split(readWebAsset(t, "i18n.js"), `"app.title":`)
	keys := map[string]string{}
	for _, note := range []string{"C", "D", "E", "F", "G", "A", "B"} {
		keys["note."+note] = "store.js" // Built from the key's first letter.
	}
	used := regexp.MustCompile(`"((?:admin|app|auth|band|composer|details|drive|key|link|list|login|nav|project|recovery|settings|signup|song)\.[a-z_]*[a-z])"`)
	for name, script := range pageScripts(t) {
		for _, match := range used.FindAllStringSubmatch(script, -1) {
			keys[match[1]] = name
		}
	}
	for key, name := range keys {
		for i, locale := range []string{"pt-BR", "en", "es"} {
			text := i18n.T(locale, key)
			if text == key {
				t.Errorf("%s: %s catalog is missing %q", name, locale, key)
				continue
			}
			// The split removed "app.title" itself; its value starts each table.
			entry := `"` + key + `": ` + strconv.Quote(text)
			if key == "app.title" {
				entry = " " + strconv.Quote(text)
			}
			if !strings.Contains(tables[i+1], entry) {
				t.Errorf("%s: i18n.js (%s) missing %s", name, locale, entry)
			}
		}
	}
}

// TestSongPagesRerenderOnLanguageChange checks that text built by the scripts,
// which carries no data-i18n attributes, follows the language switcher.
func TestSongPagesRerenderOnLanguageChange(t *testing.T) {
	t.Parallel()

	scripts := pageScripts(t)
	for _, name := range []string{"app.js", "details.js", "links.js", "drive.js"} {
		if !strings.Contains(scripts[name], `addEventListener("repertorio:lang"`) {
			t.Errorf("%s does not react to repertorio:lang", name)
		}
	}
}

// TestPageScriptsAddressPagesByPath guards against pages or API routes that take
// their parameters from the query string instead of the path.
func TestPageScriptsAddressPagesByPath(t *testing.T) {
	t.Parallel()
	query := regexp.MustCompile(`URLSearchParams|location\.search|["']/[^"'\s]*\?[a-zA-Z]+=`)
	for name, script := range pageScripts(t) {
		for _, match := range query.FindAllString(script, -1) {
			t.Errorf("%s uses a query parameter: %s", name, match)
		}
	}
}
