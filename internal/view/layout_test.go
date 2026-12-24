// SPDX-License-Identifier: AGPL-3.0-or-later

package view_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"

	"software.drimotta.dev/repertorio/internal/view"
)

// renderComponent executes a templ.Component into a string for test assertions.
func renderComponent(t *testing.T, c templ.Component) string {
	t.Helper()
	var buf bytes.Buffer
	if err := c.Render(context.Background(), &buf); err != nil {
		t.Fatalf("render component failed: %v", err)
	}
	return buf.String()
}

func TestLayout(t *testing.T) {
	t.Parallel()

	// Wrap a simple child fragment to verify Layout renders locale, head
	// metadata, Font Awesome stylesheet, slotted body content, and scripts.
	child := templ.Raw(`<main id="probe">hello</main>`)
	ctx := templ.WithChildren(context.Background(), child)
	ctx = view.WithAssetResolver(ctx, func(p string) string { return p + "?v=deadbeef1234" })

	var buf bytes.Buffer
	if err := view.Layout("en", "Test — Repertoire", "/i18n.js", "/app.js").Render(ctx, &buf); err != nil {
		t.Fatalf("Layout.Render failed: %v", err)
	}
	html := buf.String()

	required := []string{
		"<!doctype html>",
		`<html lang="en">`,
		`<meta charset="UTF-8">`,
		`<meta name="viewport" content="width=device-width, initial-scale=1.0">`,
		`<title>Test — Repertoire</title>`,
		`<link rel="stylesheet" href="/fontawesome.css?v=deadbeef1234">`,
		`<link rel="stylesheet" href="/styles.css?v=deadbeef1234">`,
		`<main id="probe">hello</main>`,
		`<script defer src="/i18n.js?v=deadbeef1234"></script>`,
		`<script defer src="/app.js?v=deadbeef1234"></script>`,
	}
	for _, want := range required {
		if !strings.Contains(html, want) {
			t.Errorf("Layout output missing %q\nfull output:\n%s", want, html)
		}
	}
	if strings.Contains(html, "//cdnjs.") {
		t.Errorf("Layout should serve Font Awesome itself, not from a CDN\nfull output:\n%s", html)
	}
}

func TestIcons(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		component templ.Component
		wantClass string
	}{
		{"IconPlus", view.IconPlus(), "fa-solid fa-plus"},
		{"IconChevronDown", view.IconChevronDown(), "fa-solid fa-chevron-down"},
		{"IconTrash", view.IconTrash(), "fa-regular fa-trash-can"},
		{"IconGoogleDrive", view.IconGoogleDrive(), "fa-brands fa-google-drive"},
		{"IconArrowUp", view.IconArrowUp(), "fa-solid fa-arrow-up"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			out := renderComponent(t, tc.component)
			if !strings.Contains(out, tc.wantClass) {
				t.Errorf("%s output missing class %q\ngot: %s", tc.name, tc.wantClass, out)
			}
			if !strings.Contains(out, `aria-hidden="true"`) {
				t.Errorf("%s output missing aria-hidden=\"true\"\ngot: %s", tc.name, out)
			}
			if strings.Contains(out, "<svg") {
				t.Errorf("%s should use the icon font, not inline SVG\ngot: %s", tc.name, out)
			}
		})
	}
}
