// SPDX-License-Identifier: AGPL-3.0-or-later

package view_test

import (
	"regexp"
	"strings"
	"testing"
)

// ownStylesheets are the stylesheets written for Repertório, unlike the vendored
// ones, in the order pages load them.
var ownStylesheets = []string{"styles.css", "shell.css", "admin.css"}

var cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)

// readCSS returns a stylesheet without its comments.
func readCSS(t *testing.T, name string) string {
	t.Helper()
	return cssComment.ReplaceAllString(readWebAsset(t, name), "")
}

// TestHiddenElementsShareOneRule checks that the hidden attribute works on every
// element, so components that set a display value need no rule of their own. The
// sign-in card depends on it: confirm-email.js hides it after confirming.
func TestHiddenElementsShareOneRule(t *testing.T) {
	t.Parallel()
	if !strings.Contains(readCSS(t, "styles.css"), "\n[hidden] {\n  display: none !important;\n}") {
		t.Error("styles.css has no rule hiding every [hidden] element")
	}
	own := regexp.MustCompile(`[^\s,{}]+\[hidden\](?:,[^{}]*)?\s*\{`)
	for _, name := range ownStylesheets {
		for _, rule := range own.FindAllString(readCSS(t, name), -1) {
			t.Errorf("%s repeats the shared [hidden] rule: %s", name, strings.TrimSpace(rule))
		}
	}
}

// TestRepeatedColorsAreTokens checks that a color used more than once is a token
// in :root, so that it can be reused by name and changed in one place.
func TestRepeatedColorsAreTokens(t *testing.T) {
	t.Parallel()
	root := regexp.MustCompile(`(?s):root \{.*?\n\}`)
	color := regexp.MustCompile(`#[0-9A-Fa-f]{3,8}\b|rgba\([^)]*\)`)
	tokens := map[string]bool{}
	for _, value := range color.FindAllString(root.FindString(readCSS(t, "styles.css")), -1) {
		tokens[strings.ToUpper(value)] = true
	}
	uses := map[string]int{}
	for _, name := range ownStylesheets {
		for _, value := range color.FindAllString(root.ReplaceAllString(readCSS(t, name), ""), -1) {
			uses[strings.ToUpper(value)]++
		}
	}
	for value, count := range uses {
		if tokens[value] {
			t.Errorf("%s has a token but is written out %d times", value, count)
		} else if count > 1 {
			t.Errorf("%s is written out %d times without a token", value, count)
		}
	}
}
