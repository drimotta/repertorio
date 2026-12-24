// SPDX-License-Identifier: AGPL-3.0-or-later

package view_test

import (
	"strings"
	"testing"

	"software.drimotta.dev/repertorio/internal/view"
)

func TestIndexPage(t *testing.T) {
	t.Parallel()

	ptHTML := renderComponent(t, view.IndexPage("pt-BR"))
	required := []string{
		`<html lang="pt-BR">`,
		`<title>Repertório</title>`,
		`<link rel="stylesheet" href="/styles.css">`,
		`icon-plus`,
		`icon-chevron-down`,
		`id="repertoire-meta"`,
		`id="song-composer"`,
		`id="composer-trigger"`,
		`id="composer-fields"`,
		`id="input-name"`,
		`id="input-duration"`,
		`id="input-key"`,
		`id="composer-key-toggle"`,
		`id="composer-submit"`,
		`id="composer-feedback"`,
		`data-sort="name"`,
		`data-sort="duration"`,
		`data-sort="key"`,
		`id="song-list"`,
		`id="key-dropdown"`,
		`id="toast"`,
		`id="toast-message"`,
		`id="toast-undo"`,
		`<script defer src="/i18n.js"></script>`,
		`<script defer src="/store.js"></script>`,
		`<script defer src="/app.js"></script>`,
	}
	for _, want := range required {
		if !strings.Contains(ptHTML, want) {
			t.Errorf("IndexPage(pt-BR) missing %q", want)
		}
	}
	if strings.Contains(ptHTML, "font-awesome") || strings.Contains(ptHTML, "fa-") {
		t.Errorf("IndexPage should use inline SVG icons instead of Font Awesome")
	}

	enHTML := renderComponent(t, view.IndexPage("en"))
	for _, want := range []string{`<html lang="en">`, `<title>Repertoire</title>`, `Add song...`} {
		if !strings.Contains(enHTML, want) {
			t.Errorf("IndexPage(en) missing localized text %q", want)
		}
	}
}

func TestDetailsPage(t *testing.T) {
	t.Parallel()

	ptHTML := renderComponent(t, view.DetailsPage("pt-BR"))
	required := []string{
		`<html lang="pt-BR">`,
		`<title>Detalhes — Repertório</title>`,
		`<a href="/" class="back-link"`,
		`icon-trash`,
		`icon-gdrive`,
		`id="save-status"`,
		`id="save-details-btn"`,
		`id="details-form"`,
		`id="detail-name"`,
		`id="cover-cell"`,
		`id="detail-is-cover"`,
		`id="cover-artist-wrap"`,
		`id="detail-cover-artist"`,
		`id="clear-cover-btn"`,
		`id="detail-duration"`,
		`id="detail-bpm"`,
		`id="detail-key"`,
		`id="details-key-list"`,
		`id="detail-tuning"`,
		`id="detail-streaming"`,
		`id="streaming-open-link"`,
		`id="gdrive-btn"`,
		`id="gdrive-dropdown"`,
		`data-category="tab/partitura"`,
		`data-category="gravação"`,
		`data-category="ideias"`,
		`id="detail-lyrics"`,
		`id="detail-notes"`,
		`id="attachments-list"`,
		`<script defer src="/i18n.js"></script>`,
		`<script defer src="/store.js"></script>`,
		`<script defer src="/details.js"></script>`,
	}
	for _, want := range required {
		if !strings.Contains(ptHTML, want) {
			t.Errorf("DetailsPage(pt-BR) missing %q", want)
		}
	}
	if strings.Contains(ptHTML, "index.html") {
		t.Errorf("DetailsPage should link to clean route '/', not index.html")
	}
	if strings.Contains(ptHTML, "font-awesome") || strings.Contains(ptHTML, "fa-") {
		t.Errorf("DetailsPage should use inline SVG icons instead of Font Awesome")
	}

	enHTML := renderComponent(t, view.DetailsPage("en"))
	for _, want := range []string{`<html lang="en">`, `<title>Details — Repertoire</title>`, `Lyrics`, `Save`} {
		if !strings.Contains(enHTML, want) {
			t.Errorf("DetailsPage(en) missing localized text %q", want)
		}
	}
}

// TestDetailsPageInlineCoverField verifies that the cover toggle and the
// original artist field are interchangeable states of a single row: the field
// takes over the toggle's "Cover?" text as its placeholder.
func TestDetailsPageInlineCoverField(t *testing.T) {
	t.Parallel()

	for locale, placeholder := range map[string]string{
		"pt-BR": "Cover?",
		"en":    "Cover?",
		"es":    "¿Cover?",
	} {
		html := renderComponent(t, view.DetailsPage(locale))
		for _, want := range []string{
			`<label class="cover-toggle" id="cover-toggle">`,
			`placeholder="` + placeholder + `" data-i18n-placeholder="details.cover"`,
		} {
			if !strings.Contains(html, want) {
				t.Errorf("DetailsPage(%s) missing %q", locale, want)
			}
		}
	}
}

func TestLoginPage(t *testing.T) {
	t.Parallel()

	ptHTML := renderComponent(t, view.LoginPage("pt-BR"))
	required := []string{
		`<html lang="pt-BR">`,
		`<title>Entrar — Repertório</title>`,
		`class="page login-page"`,
		`class="page-header login-header"`,
		`id="login-form"`,
		`id="login-email"`,
		`id="login-password"`,
		`id="login-error"`,
		`id="login-submit"`,
		`href="/forgot-password"`,
		`<script defer src="/i18n.js"></script>`,
		`<script defer src="/login.js"></script>`,
	}
	for _, want := range required {
		if !strings.Contains(ptHTML, want) {
			t.Errorf("LoginPage(pt-BR) missing %q", want)
		}
	}
	if strings.Contains(ptHTML, "style=") {
		t.Errorf("LoginPage should use CSS classes in styles.css instead of inline style attributes")
	}

	esHTML := renderComponent(t, view.LoginPage("es"))
	for _, want := range []string{`<html lang="es">`, `<title>Iniciar sesión — Repertorio</title>`, `Correo`, `Contraseña`} {
		if !strings.Contains(esHTML, want) {
			t.Errorf("LoginPage(es) missing localized text %q", want)
		}
	}
}

func TestForgotPasswordPage(t *testing.T) {
	t.Parallel()

	ptHTML := renderComponent(t, view.ForgotPasswordPage("pt-BR"))
	required := []string{
		`<html lang="pt-BR">`,
		`<title>Recuperar senha — Repertório</title>`,
		`class="page login-page"`,
		`id="forgot-form"`,
		`id="forgot-email"`,
		`id="forgot-feedback"`,
		`id="forgot-submit"`,
		`href="/login"`,
		`<script defer src="/i18n.js"></script>`,
		`<script defer src="/forgot-password.js"></script>`,
	}
	for _, want := range required {
		if !strings.Contains(ptHTML, want) {
			t.Errorf("ForgotPasswordPage(pt-BR) missing %q", want)
		}
	}
	if strings.Contains(ptHTML, "style=") {
		t.Errorf("ForgotPasswordPage should use CSS classes instead of inline style attributes")
	}

	enHTML := renderComponent(t, view.ForgotPasswordPage("en"))
	for _, want := range []string{`<html lang="en">`, `<title>Recover password — Repertoire</title>`, `Send recovery link`} {
		if !strings.Contains(enHTML, want) {
			t.Errorf("ForgotPasswordPage(en) missing localized text %q", want)
		}
	}
}

func TestResetPasswordPage(t *testing.T) {
	t.Parallel()

	validHTML := renderComponent(t, view.ResetPasswordPage("pt-BR", "tok123", true))
	for _, want := range []string{
		`<html lang="pt-BR">`,
		`<title>Nova senha — Repertório</title>`,
		`id="reset-form"`,
		`id="reset-token"`,
		`value="tok123"`,
		`id="reset-password"`,
		`id="reset-password-confirm"`,
		`id="reset-feedback"`,
		`id="reset-submit"`,
		`<script defer src="/reset-password.js"></script>`,
	} {
		if !strings.Contains(validHTML, want) {
			t.Errorf("ResetPasswordPage(valid) missing %q", want)
		}
	}
	if strings.Contains(validHTML, "style=") {
		t.Errorf("ResetPasswordPage should use CSS classes instead of inline style attributes")
	}

	invalidHTML := renderComponent(t, view.ResetPasswordPage("en", "", false))
	for _, want := range []string{
		`<html lang="en">`,
		`This recovery link is invalid or has expired.`,
		`href="/forgot-password"`,
	} {
		if !strings.Contains(invalidHTML, want) {
			t.Errorf("ResetPasswordPage(invalid) missing %q", want)
		}
	}
}

func TestAdminPage(t *testing.T) {
	t.Parallel()

	ptHTML := renderComponent(t, view.AdminPage("pt-BR"))
	for _, want := range []string{
		`<html lang="pt-BR">`,
		`<title>Admin — Repertório</title>`,
		`<link rel="stylesheet" href="/styles.css">`,
		`<link rel="stylesheet" href="/admin.css">`,
		`<script defer src="/i18n.js"></script>`,
		`<script defer src="/admin.js"></script>`,
		`id="admin-shell"`,
		`id="section-users"`,
		`id="section-bands"`,
		`id="section-songs"`,
	} {
		if !strings.Contains(ptHTML, want) {
			t.Errorf("AdminPage(pt-BR) missing %q", want)
		}
	}
	if strings.Contains(ptHTML, "font-awesome") || strings.Contains(ptHTML, "fa-") {
		t.Errorf("AdminPage should not reference Font Awesome")
	}

	enHTML := renderComponent(t, view.AdminPage("en"))
	for _, want := range []string{`<html lang="en">`, `<title>Admin — Repertoire</title>`, `Overview`, `New band`, `New user`} {
		if !strings.Contains(enHTML, want) {
			t.Errorf("AdminPage(en) missing localized text %q", want)
		}
	}
}
