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
