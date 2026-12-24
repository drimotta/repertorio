// SPDX-License-Identifier: AGPL-3.0-or-later

package view_test

import (
	"os"
	"strings"
	"testing"

	"software.drimotta.dev/repertorio/internal/i18n"
)

// TestAdminMemberRolesAreLocalized checks every role string of the band members
// dialog in both the server catalog and i18n.js, which hold separate copies.
func TestAdminMemberRolesAreLocalized(t *testing.T) {
	t.Parallel()

	catalog, err := os.ReadFile("../../cmd/repertorio/web/i18n.js")
	if err != nil {
		t.Fatal(err)
	}
	// Ordered as the locale tables appear in i18n.js, so each one can be cut out.
	locales := []string{"pt-BR", "en", "es"}
	want := map[string][]string{
		"admin.owner":        {"Proprietário", "Owner", "Propietario"},
		"admin.member":       {"Membro", "Member", "Miembro"},
		"admin.make_owner":   {"Tornar proprietário", "Make owner", "Hacer propietario"},
		"admin.make_member":  {"Tornar membro", "Make member", "Hacer miembro"},
		"admin.role_updated": {"Papel atualizado.", "Role updated.", "Rol actualizado."},
	}
	// "app.title" is the first key of every table.
	tables := strings.Split(string(catalog), `"app.title":`)[1:]
	if len(tables) != len(locales) {
		t.Fatalf("i18n.js has %d locale tables, want %d", len(tables), len(locales))
	}
	for key, texts := range want {
		for i, locale := range locales {
			if got := i18n.T(locale, key); got != texts[i] {
				t.Errorf("T(%q, %q) = %q, want %q", locale, key, got, texts[i])
			}
			if entry := `"` + key + `": "` + texts[i] + `"`; !strings.Contains(tables[i], entry) {
				t.Errorf("i18n.js (%s) missing %s", locale, entry)
			}
		}
	}
}

// TestAdminMemberRowsTranslateRoles guards against role text hardcoded in the
// rows admin.js builds, which data-i18n attributes in the template cannot reach.
func TestAdminMemberRowsTranslateRoles(t *testing.T) {
	t.Parallel()

	script, err := os.ReadFile("../../cmd/repertorio/web/admin.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{"Tornar owner", "Tornar membro", ">Owner<", ">Membro<", "Papel atualizado."} {
		if strings.Contains(string(script), banned) {
			t.Errorf("admin.js hardcodes %q", banned)
		}
	}
	for _, key := range []string{"admin.owner", "admin.member", "admin.make_owner", "admin.make_member", "admin.role_updated"} {
		if !strings.Contains(string(script), `"`+key+`"`) {
			t.Errorf("admin.js does not use %q", key)
		}
	}
}
