// SPDX-License-Identifier: AGPL-3.0-or-later

package view_test

import (
	"os"
	"path/filepath"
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

// TestStylesheetsHaveNoDeadRules checks that every class styled is used by a
// template or script, and every token by a stylesheet.
func TestStylesheetsHaveNoDeadRules(t *testing.T) {
	t.Parallel()
	var markup, styles strings.Builder
	for _, pattern := range []string{"*.templ", "../../cmd/repertorio/web/*.js"} {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			t.Fatalf("no files match %s: %v", pattern, err)
		}
		for _, file := range files {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			markup.Write(raw)
		}
	}
	for _, name := range ownStylesheets {
		styles.WriteString(readCSS(t, name))
	}
	css := styles.String()

	used := map[string]bool{}
	for _, word := range regexp.MustCompile(`[\w-]+`).FindAllString(markup.String(), -1) {
		used[word] = true
	}
	// Selectors only: file names in url() also contain dots.
	for _, selector := range regexp.MustCompile(`[^{};]+\{`).FindAllString(css, -1) {
		for _, class := range regexp.MustCompile(`\.([a-zA-Z][\w-]*)`).FindAllStringSubmatch(selector, -1) {
			if !used[class[1]] {
				t.Errorf("no template or script uses .%s", class[1])
			}
		}
	}
	for _, token := range regexp.MustCompile(`(?m)^\s+(--[\w-]+):`).FindAllStringSubmatch(css, -1) {
		if !strings.Contains(css, "var("+token[1]+")") {
			t.Errorf("no rule uses the token %s", token[1])
		}
	}
}

// TestRulesDoNotRepeatEachOther checks that no two rules share most of a
// component. Give the elements a common class, or group the selectors, instead.
func TestRulesDoNotRepeatEachOther(t *testing.T) {
	t.Parallel()
	const tooMany = 8 // Fewer are common idioms, such as a bare button with a centered icon.
	type rule struct {
		selector string
		body     map[string]bool
	}
	var rules []rule
	for _, name := range ownStylesheets {
		// Rules inside @media are indented, so this matches only the main ones.
		for _, m := range regexp.MustCompile(`(?m)^([^\s@{}][^{}]*)\{([^{}]*)\}`).FindAllStringSubmatch(readCSS(t, name), -1) {
			r := rule{strings.Join(strings.Fields(m[1]), " "), map[string]bool{}}
			for _, declaration := range strings.Split(m[2], ";\n") {
				if declaration = strings.Join(strings.Fields(declaration), " "); declaration != "" {
					r.body[declaration] = true
				}
			}
			rules = append(rules, r)
		}
	}
	for i, a := range rules {
		for _, b := range rules[i+1:] {
			shared := 0
			for declaration := range a.body {
				if b.body[declaration] {
					shared++
				}
			}
			if shared >= tooMany {
				t.Errorf("%q and %q share %d declarations", a.selector, b.selector, shared)
			}
		}
	}
}
