// SPDX-License-Identifier: AGPL-3.0-or-later

package view_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/a-h/templ"

	"software.drimotta.dev/repertorio/internal/view"
)

// TestPagesLoadNothingFromOtherSites keeps code from other sites, which could
// read passwords as they are typed, off every page.
func TestPagesLoadNothingFromOtherSites(t *testing.T) {
	t.Parallel()
	loads := regexp.MustCompile(`<(?:script|link|img|iframe)[^>]*(?:src|href)="(?:https?:)?//[^"]*"`)
	for name, page := range map[string]templ.Component{
		"signup":   view.SignupPage("en", "token", "", "", ""),
		"settings": view.SettingsPage("en"),
		"login":    view.LoginPage("en", "/"),
		"index":    view.IndexPage("en"),
		"details":  view.DetailsPage("en", "id"),
		"admin":    view.AdminPage("en"),
	} {
		var b strings.Builder
		if err := page.Render(context.Background(), &b); err != nil {
			t.Fatalf("render %s: %v", name, err)
		}
		if found := loads.FindString(b.String()); found != "" {
			t.Errorf("%s loads from another site: %s", name, found)
		}
	}

	scripts, err := filepath.Glob("../../cmd/repertorio/web/*.js")
	if err != nil || len(scripts) == 0 {
		t.Fatalf("no scripts found: %v", err)
	}
	imports := regexp.MustCompile(`import\(\s*["'](?:https?:)?//`)
	for _, path := range scripts {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if imports.Match(src) {
			t.Errorf("%s imports code from another site", filepath.Base(path))
		}
	}
}

// TestPhoneInputAssetsExist checks that the files the phone field asks for ship
// with the app, including the images named by its stylesheet.
func TestPhoneInputAssetsExist(t *testing.T) {
	t.Parallel()
	const web = "../../cmd/repertorio/web/"
	css, err := os.ReadFile(web + "intl-tel-input.css")
	if err != nil {
		t.Fatal(err)
	}
	files := []string{"intl-tel-input.js", "intl-tel-input-utils.js", "licenses/intl-tel-input.txt"}
	for _, m := range regexp.MustCompile(`url\("\.\./([^"]+)"\)`).FindAllStringSubmatch(string(css), -1) {
		files = append(files, m[1])
	}
	if len(files) < 7 {
		t.Errorf("stylesheet names %d images, want 4", len(files)-3)
	}
	for _, f := range files {
		if _, err := os.Stat(web + f); err != nil {
			t.Error(err)
		}
	}
}
