// SPDX-License-Identifier: AGPL-3.0-or-later

// Package i18n provides message translation for Repertório in Brazilian
// Portuguese (default), English, and Spanish backed by go-i18n/v2 and
// embedded JSON locale catalogs.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

const (
	// DefaultLocale is Brazilian Portuguese.
	DefaultLocale = "pt-BR"
	LocaleEN      = "en"
	LocaleES      = "es"
)

//go:embed locales/active.*.json
var localeFS embed.FS

// bundle holds the parsed go-i18n/v2 message catalogs loaded once at package
// initialization so HTTP handlers and templ views share a read-only registry.
var bundle = mustLoadBundle()

func mustLoadBundle() *goi18n.Bundle {
	b := goi18n.NewBundle(language.BrazilianPortuguese)
	b.RegisterUnmarshalFunc("json", json.Unmarshal)

	files := []string{
		"locales/active.pt-BR.json",
		"locales/active.en.json",
		"locales/active.es.json",
	}
	for _, f := range files {
		if _, err := b.LoadMessageFileFS(localeFS, f); err != nil {
			panic(fmt.Sprintf("i18n: load %s: %v", f, err))
		}
	}
	return b
}

// ResolveLocale maps an Accept-Language header or locale tag to one of the
// supported locales ("pt-BR", "en", "es"), defaulting to "pt-BR".
func ResolveLocale(acceptLanguage string) string {
	for _, part := range strings.Split(acceptLanguage, ",") {
		tag := strings.ToLower(strings.TrimSpace(strings.SplitN(part, ";", 2)[0]))
		switch {
		case strings.HasPrefix(tag, "en"):
			return LocaleEN
		case strings.HasPrefix(tag, "es"):
			return LocaleES
		case strings.HasPrefix(tag, "pt"):
			return DefaultLocale
		}
	}
	return DefaultLocale
}

// IsSupported reports whether locale is exactly one of the supported codes. Use
// it before saving a choice; ResolveLocale never refuses a value.
func IsSupported(locale string) bool {
	return locale == DefaultLocale || locale == LocaleEN || locale == LocaleES
}

// Localizer returns a go-i18n Localizer configured for the resolved locale
// with Brazilian Portuguese as the fallback language.
func Localizer(locale string) *goi18n.Localizer {
	resolved := ResolveLocale(locale)
	return goi18n.NewLocalizer(bundle, resolved, DefaultLocale)
}

// T looks up a localized message by key using go-i18n/v2, falling back to
// pt-BR and finally to key if no translation exists.
func T(locale, key string) string {
	loc := Localizer(locale)
	msg, err := loc.Localize(&goi18n.LocalizeConfig{MessageID: key})
	if err != nil || msg == "" {
		return key
	}
	return msg
}
