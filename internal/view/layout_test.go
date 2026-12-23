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

	// Wrap a simple child fragment to verify Layout renders both head metadata
	// and slotted body content alongside deferred scripts.
	child := templ.Raw(`<main id="probe">hello</main>`)
	ctx := templ.WithChildren(context.Background(), child)

	var buf bytes.Buffer
	if err := view.Layout("Teste — Repertório", "/i18n.js", "/app.js").Render(ctx, &buf); err != nil {
		t.Fatalf("Layout.Render failed: %v", err)
	}
	html := buf.String()

	required := []string{
		"<!doctype html>",
		`<html lang="pt-BR">`,
		`<meta charset="UTF-8">`,
		`<meta name="viewport" content="width=device-width, initial-scale=1.0">`,
		`<title>Teste — Repertório</title>`,
		`<link rel="stylesheet" href="/styles.css">`,
		`<main id="probe">hello</main>`,
		`<script defer src="/i18n.js"></script>`,
		`<script defer src="/app.js"></script>`,
	}
	for _, want := range required {
		if !strings.Contains(html, want) {
			t.Errorf("Layout output missing %q\nfull output:\n%s", want, html)
		}
	}
}

func TestIcons(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		component templ.Component
		wants     []string
	}{
		{
			name:      "IconPlus",
			component: view.IconPlus(22, "2"),
			wants:     []string{`<svg`, `width="22"`, `height="22"`, `stroke-width="2"`, `<line`},
		},
		{
			name:      "IconChevronDown",
			component: view.IconChevronDown(),
			wants:     []string{`<svg`, `aria-hidden="true"`, `<polyline points="4 6 8 10 12 6">`},
		},
		{
			name:      "IconTrash",
			component: view.IconTrash(),
			wants:     []string{`<svg`, `aria-hidden="true"`, `<path d="M4 7h16">`},
		},
		{
			name:      "IconGoogleDrive",
			component: view.IconGoogleDrive(),
			wants:     []string{`<svg`, `aria-hidden="true"`, `<path d="M8.5 4h7l6.5 11-3.5 6h-13L2 15 8.5 4z">`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			out := renderComponent(t, tc.component)
			for _, want := range tc.wants {
				if !strings.Contains(out, want) {
					t.Errorf("%s output missing %q\ngot: %s", tc.name, want, out)
				}
			}
		})
	}
}
