// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// iconSources returns the hand-written templates and scripts that may render
// icons, keyed by path.
func iconSources(t *testing.T) map[string]string {
	t.Helper()
	sources := make(map[string]string)
	for _, pattern := range []string{"web/*.js", "../../internal/view/*.templ"} {
		paths, err := filepath.Glob(pattern)
		if err != nil || len(paths) == 0 {
			t.Fatalf("glob %s: paths=%v err=%v", pattern, paths, err)
		}
		for _, p := range paths {
			sources[p] = readFile(t, p)
		}
	}
	return sources
}

// readFile returns the content of path or fails the test.
func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestIconsComeFromFontAwesome keeps Font Awesome the only icon source: no
// inline SVG and no text characters standing in for icons.
func TestIconsComeFromFontAwesome(t *testing.T) {
	t.Parallel()

	forbidden := regexp.MustCompile(`<svg|createElementNS|[×↗↑↓←→▾]`)
	for path, src := range iconSources(t) {
		for i, line := range strings.Split(src, "\n") {
			if m := forbidden.FindString(line); m != "" {
				t.Errorf("%s:%d uses %q instead of a Font Awesome icon", path, i+1, m)
			}
		}
	}
}

// TestFontAwesomeClassesExist catches misspelled or Pro-only icon names, which
// would otherwise render as blank space.
func TestFontAwesomeClassesExist(t *testing.T) {
	t.Parallel()

	css := readFile(t, "web/fontawesome.css")
	classes := regexp.MustCompile(`\bfa-[a-z0-9-]+`)
	found := 0
	for path, src := range iconSources(t) {
		for _, class := range classes.FindAllString(src, -1) {
			found++
			if !regexp.MustCompile(`\.` + class + `[,{:]`).MatchString(css) {
				t.Errorf("%s uses %q, which fontawesome.css does not define", path, class)
			}
		}
	}
	if found == 0 {
		t.Error("no Font Awesome classes found in templates or scripts")
	}
}

// TestFontAwesomeFontsAreBundled checks that every font the stylesheet loads
// ships with the app, so no page depends on a third-party CDN.
func TestFontAwesomeFontsAreBundled(t *testing.T) {
	t.Parallel()

	css := readFile(t, "web/fontawesome.css")
	for _, m := range regexp.MustCompile(`url\(([^)]*)\)`).FindAllStringSubmatch(css, -1) {
		name, ok := strings.CutPrefix(m[1], "../webfonts/")
		if !ok {
			t.Errorf("unexpected font URL %q", m[1])
			continue
		}
		if _, err := os.Stat(filepath.Join("web", "webfonts", name)); err != nil {
			t.Errorf("font %q is not bundled: %v", name, err)
		}
	}
}
