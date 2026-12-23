// SPDX-License-Identifier: AGPL-3.0-or-later

package i18n_test

import (
	"testing"

	"software.drimotta.dev/repertorio/internal/i18n"
)

func TestResolveLocale(t *testing.T) {
	t.Parallel()

	cases := []struct {
		header string
		want   string
	}{
		{"", "pt-BR"},
		{"pt-BR,pt;q=0.9", "pt-BR"},
		{"en-US,en;q=0.9", "en"},
		{"en", "en"},
		{"es-ES,es;q=0.9,en;q=0.8", "es"},
		{"fr-FR,fr;q=0.9", "pt-BR"},
	}

	for _, tc := range cases {
		if got := i18n.ResolveLocale(tc.header); got != tc.want {
			t.Fatalf("ResolveLocale(%q) = %q, want %q", tc.header, got, tc.want)
		}
	}
}

func TestTranslate(t *testing.T) {
	t.Parallel()

	if got := i18n.T("pt-BR", "auth.invalid_credentials"); got != "E-mail ou senha inválidos." {
		t.Fatalf("pt-BR mismatch: %q", got)
	}
	if got := i18n.T("en", "auth.invalid_credentials"); got != "Invalid email or password." {
		t.Fatalf("en mismatch: %q", got)
	}
	if got := i18n.T("es", "auth.invalid_credentials"); got != "Correo o contraseña inválidos." {
		t.Fatalf("es mismatch: %q", got)
	}
	// Fallback to pt-BR for unknown locale.
	if got := i18n.T("de", "auth.invalid_credentials"); got != "E-mail ou senha inválidos." {
		t.Fatalf("fallback mismatch: %q", got)
	}
	// Fallback to key for unknown key.
	if got := i18n.T("en", "missing.key"); got != "missing.key" {
		t.Fatalf("missing key fallback mismatch: %q", got)
	}
}

func TestTranslateUIKeys(t *testing.T) {
	t.Parallel()

	cases := []struct {
		locale string
		key    string
		want   string
	}{
		{"pt-BR", "app.title", "Repertório"},
		{"en", "app.title", "Repertoire"},
		{"es", "app.title", "Repertorio"},
		{"pt-BR", "composer.add_prompt", "Adicionar música..."},
		{"en", "composer.add_prompt", "Add song..."},
		{"es", "composer.add_prompt", "Añadir canción..."},
		{"en", "details.save", "Save"},
		{"es", "details.save", "Guardar"},
		{"en", "login.submit", "Sign in"},
		{"es", "login.email", "Correo"},
		{"pt-BR", "toast.undo", "Desfazer"},
		{"en", "toast.undo", "Undo"},
		{"es", "toast.undo", "Deshacer"},
	}

	for _, tc := range cases {
		if got := i18n.T(tc.locale, tc.key); got != tc.want {
			t.Errorf("T(%q, %q) = %q, want %q", tc.locale, tc.key, got, tc.want)
		}
	}
}
