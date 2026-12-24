// SPDX-License-Identifier: AGPL-3.0-or-later

package view_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"software.drimotta.dev/repertorio/internal/i18n"
	"software.drimotta.dev/repertorio/internal/view"
)

func TestSettingsPage(t *testing.T) {
	t.Parallel()
	html := renderComponent(t, view.SettingsPage("en"))
	for _, want := range []string{
		`<title>Settings — Repertoire</title>`,
		`id="profile-form"`, `id="email-form"`, `id="password-form"`,
		`id="settings-name"`, `id="settings-phone"`, `id="settings-email"`, `id="settings-language"`,
		`<option value="en" selected>`, `autocomplete="current-password"`, `autocomplete="new-password"`,
		`src="/phone-input.js"`, `src="/settings.js"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("SettingsPage missing %q", want)
		}
	}
}

// TestSettingsEntryPoint checks that the gear sits left of the name and email in
// the sidebar and is marked while the settings page is open.
func TestSettingsEntryPoint(t *testing.T) {
	t.Parallel()
	html := renderComponent(t, view.IndexPage("en"))
	gear, name := strings.Index(html, `href="/settings"`), strings.Index(html, `id="shell-user-name"`)
	if account := strings.Index(html, `class="sidebar-account"`); account < 0 || gear < account || name < gear {
		t.Errorf("want account box, gear, name in this order; got %d, %d, %d", account, gear, name)
	}
	current := regexp.MustCompile(`<a href="/settings"[^>]*aria-current="page"`)
	if current.MatchString(html) {
		t.Error("the gear is marked as current on another page")
	}
	if !current.MatchString(renderComponent(t, view.SettingsPage("en"))) {
		t.Error("the gear is not marked as current on the settings page")
	}
}

func TestConfirmEmailPage(t *testing.T) {
	t.Parallel()
	valid := renderComponent(t, view.ConfirmEmailPage("en", "tok1", "new@example.com"))
	for _, want := range []string{`data-token="tok1"`, `new@example.com`, `src="/confirm-email.js"`} {
		if !strings.Contains(valid, want) {
			t.Errorf("ConfirmEmailPage missing %q", want)
		}
	}
	invalid := renderComponent(t, view.ConfirmEmailPage("en", "tok1", ""))
	if strings.Contains(invalid, "<form") || !strings.Contains(invalid, i18n.T("en", "settings.confirm_invalid")) {
		t.Error("an invalid link should show a notice and no form")
	}
}

// TestSettingsTextFollowsLanguageSwitch checks that i18n.js can translate every
// text of these pages, which change language without reloading.
func TestSettingsTextFollowsLanguageSwitch(t *testing.T) {
	t.Parallel()
	html := renderComponent(t, view.SettingsPage("en")) +
		renderComponent(t, view.ConfirmEmailPage("en", "t", "a@b.c")) + renderComponent(t, view.ConfirmEmailPage("en", "t", ""))
	tables := strings.Split(readWebAsset(t, "i18n.js"), `"app.title":`)[1:]
	for _, match := range regexp.MustCompile(`data-i18n(?:-label)?="((?:settings|signup|recovery|nav\.settings)[^"]*)"`).FindAllStringSubmatch(html, -1) {
		for i, locale := range []string{"pt-BR", "en", "es"} {
			if entry := `"` + match[1] + `": ` + strconv.Quote(i18n.T(locale, match[1])); !strings.Contains(tables[i], entry) {
				t.Errorf("i18n.js (%s) missing %s", locale, entry)
			}
		}
	}
}

// TestConfirmedEmailFormIsHidden guards against .login-fields, which sets a
// display value, keeping the form on screen after confirm-email.js hides it.
func TestConfirmedEmailFormIsHidden(t *testing.T) {
	t.Parallel()
	if !strings.Contains(readWebAsset(t, "styles.css"), ".login-fields[hidden] {\n  display: none;") {
		t.Error("styles.css does not hide .login-fields[hidden]")
	}
}

// TestPhoneFieldShowsNationalNumber checks that the flag alone stands for the
// country code on screen, while the number read from the field keeps the code.
func TestPhoneFieldShowsNationalNumber(t *testing.T) {
	t.Parallel()
	script := readWebAsset(t, "phone-input.js")
	if !strings.Contains(script, "nationalMode: true") {
		t.Error("the phone field shows the country code")
	}
	if !strings.Contains(script, "getSelectedCountryData().dialCode") {
		t.Error("the country code is lost when the formatting data has not loaded")
	}
}
