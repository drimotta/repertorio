// SPDX-License-Identifier: AGPL-3.0-or-later

package view_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"software.drimotta.dev/repertorio/internal/view"
)

// inviteModal returns only the invitation dialog of the rendered admin page,
// so assertions cannot be satisfied by the neighbouring dialogs.
func inviteModal(t *testing.T, locale string) string {
	t.Helper()
	html := renderComponent(t, view.AdminPage(locale))
	_, rest, found := strings.Cut(html, `id="modal-invite"`)
	if !found {
		t.Fatal("AdminPage is missing the invitation modal")
	}
	modal, _, _ := strings.Cut(rest, `id="admin-toast"`)
	return modal
}

// TestInviteModalUsesSharedFormStyles guards against class names that no
// stylesheet defines, which leave the browser's default controls showing.
func TestInviteModalUsesSharedFormStyles(t *testing.T) {
	t.Parallel()

	modal := inviteModal(t, "pt-BR")
	for _, want := range []string{
		`<form id="form-invite" class="modal-form"`,
		`<select id="invite-band-select" class="field-input"`,
		`<input id="invite-email-input" type="email" class="field-input"`,
		`<input id="invite-link-output" type="text" class="field-input"`,
		`<label for="invite-band-select" class="field-label"`,
		`<label for="invite-email-input" class="field-label"`,
		`id="pending-invites-list" class="band-invites`,
	} {
		if !strings.Contains(modal, want) {
			t.Errorf("invite modal missing %q", want)
		}
	}
	for _, banned := range []string{"style=", "form-field", "form-input"} {
		if strings.Contains(modal, banned) {
			t.Errorf("invite modal should not contain %q", banned)
		}
	}
	if strings.Index(modal, "modal-footer") < strings.Index(modal, "pending-invites-list") {
		t.Error("invite modal footer should come after the pending invitations")
	}
}

// TestInviteModalIsLocalized checks that the dialog follows the page locale.
func TestInviteModalIsLocalized(t *testing.T) {
	t.Parallel()

	cases := map[string][]string{
		"pt-BR": {"Criar convite", "Nenhuma (nova banda ou artista solo)", "Convites pendentes"},
		"en":    {"Create invitation", "None (new band or solo artist)", "Pending invitations"},
		"es":    {"Crear invitación", "Ninguna (nueva banda o artista solista)", "Invitaciones pendientes"},
	}
	for locale, texts := range cases {
		modal := inviteModal(t, locale)
		for _, want := range texts {
			if !strings.Contains(modal, want) {
				t.Errorf("invite modal (%s) missing %q", locale, want)
			}
		}
	}
}

// TestInviteModalKeysExistInBrowserCatalog checks each key against i18n.js,
// whose copy of the translations is separate from the server's.
func TestInviteModalKeysExistInBrowserCatalog(t *testing.T) {
	t.Parallel()

	catalog, err := os.ReadFile("../../cmd/repertorio/web/i18n.js")
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{"admin.invite_any_band"} // Used only by admin.js rows.
	for _, match := range regexp.MustCompile(`data-i18n="([^"]+)"`).FindAllStringSubmatch(inviteModal(t, "en"), -1) {
		keys = append(keys, match[1])
	}
	for _, key := range keys {
		// One entry each for pt-BR, en, and es.
		if got := strings.Count(string(catalog), `"`+key+`":`); got != 3 {
			t.Errorf("i18n.js defines %q %d times, want 3", key, got)
		}
	}
}
