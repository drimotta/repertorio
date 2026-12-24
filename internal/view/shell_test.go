// SPDX-License-Identifier: AGPL-3.0-or-later

package view_test

import (
	"strings"
	"testing"

	"github.com/a-h/templ"

	"software.drimotta.dev/repertorio/internal/view"
)

// TestAppShellPages verifies that every signed-in page shares the sidebar, with
// account and band controls in its footer and the current page highlighted.
func TestAppShellPages(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		page   templ.Component
		active string
	}{
		"index":    {view.IndexPage("en"), `href="/" class="menu-item nav-item is-active" aria-current="page"`},
		"details":  {view.DetailsPage("en", "abc-1"), `href="/" class="menu-item nav-item is-active"`},
		"band":     {view.BandPage("en"), `href="/band" class="menu-item nav-item is-active" aria-current="page"`},
		"settings": {view.SettingsPage("en"), `href="/settings" id="shell-settings-link" class="icon-btn is-active" aria-current="page"`},
		"projects": {view.ProjectsPage("en"), `href="/projects" class="menu-item nav-item is-active" aria-current="page"`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			html := renderComponent(t, tc.page)
			if !strings.Contains(html, tc.active) {
				t.Errorf("missing active nav item %q", tc.active)
			}
			if strings.Contains(html, "/admin.css") || strings.Contains(html, "/admin.js") {
				t.Errorf("public page must not depend on admin-only assets")
			}
			for _, want := range []string{`href="/shell.css"`, `src="/shell.js"`, `data-sidebar-toggle`} {
				if !strings.Contains(html, want) {
					t.Errorf("missing %q", want)
				}
			}
			at := strings.Index(html, `class="sidebar-footer"`)
			if at < 0 {
				t.Fatal("missing sidebar footer")
			}
			footer := html[at:strings.Index(html, "</aside>")]
			for _, want := range []string{
				`id="band-switcher"`, `id="shell-invite-btn"`, `id="shell-admin-link"`,
				`id="lang-switcher-slot"`, `id="shell-user-name"`, `id="shell-logout-btn"`,
			} {
				if !strings.Contains(footer, want) {
					t.Errorf("sidebar footer missing %q", want)
				}
			}
		})
	}
}

// TestSignedOutPagesHaveNoShell keeps navigation off pages without a session.
func TestSignedOutPagesHaveNoShell(t *testing.T) {
	t.Parallel()
	for _, page := range []templ.Component{view.LoginPage("en", "/"), view.ForgotPasswordPage("en"), view.SignupPage("en", "t", "", "", "")} {
		if strings.Contains(renderComponent(t, page), "sidebar") {
			t.Error("signed-out page should not render the sidebar")
		}
	}
}

func TestBandPage(t *testing.T) {
	t.Parallel()
	html := renderComponent(t, view.BandPage("en"))
	for _, want := range []string{
		`<title>Band — Repertoire</title>`, `id="band-heading"`, `id="band-rename-btn"`, `id="band-members"`,
		`id="band-invites"`, `id="modal-member"`, `id="member-stage-name"`, `id="member-instrument"`,
		`id="member-role"`, `id="modal-remove"`, `id="modal-rename"`, `src="/ui.js"`, `src="/band.js"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("BandPage missing %q", want)
		}
	}
}

func TestProjectsPage(t *testing.T) {
	t.Parallel()
	html := renderComponent(t, view.ProjectsPage("en"))
	for _, want := range []string{
		`<title>Projects — Repertoire</title>`, `id="upcoming-rows"`, `id="past-rows"`, `id="tour-rows"`, `id="venue-rows"`,
		`id="modal-project"`, `type="datetime-local"`, `id="project-venue"`, `id="project-tour"`,
		`id="modal-setlist"`, `id="modal-venue"`, `id="modal-delete"`,
		`src="/ui.js"`, `src="/setlist.js"`, `src="/projects.js"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("ProjectsPage missing %q", want)
		}
	}
	// Editing controls stay hidden until the caller is known to be an owner.
	if !strings.Contains(html, `id="project-create-actions" class="row-actions" hidden`) {
		t.Error("create actions must start hidden")
	}
}
