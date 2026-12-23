// SPDX-License-Identifier: AGPL-3.0-or-later

// Package i18n provides lightweight message translation for Repertório in
// Brazilian Portuguese (default), English, and Spanish.
package i18n

import "strings"

const (
	// DefaultLocale is Brazilian Portuguese.
	DefaultLocale = "pt-BR"
	LocaleEN      = "en"
	LocaleES      = "es"
)

var messages = map[string]map[string]string{
	DefaultLocale: {
		"auth.invalid_credentials": "E-mail ou senha inválidos.",
		"auth.unauthorized":        "Não autenticado.",
		"auth.not_configured":      "Autenticação não configurada.",
		"auth.session_error":       "Erro ao iniciar sessão.",
		"song.not_found":           "Música não encontrada.",
		"song.name_required":       "Informe o nome da música.",
		"song.name_empty":          "O nome da música não pode ficar vazio.",
		"song.invalid_duration":    "Use o formato MM:SS para a duração (ex: 04:20).",
		"song.invalid_key":         "Selecione um tom válido da lista (maiores e menores).",
		"song.invalid_field":       "Campo inválido.",
		"http.bad_request":         "Corpo da requisição inválido.",
		"http.load_error":          "Erro ao carregar o repertório.",
		"http.reset_error":         "Erro ao restaurar o exemplo.",
		"http.internal_error":      "Erro interno ao acessar o banco de dados.",
	},
	LocaleEN: {
		"auth.invalid_credentials": "Invalid email or password.",
		"auth.unauthorized":        "Not authenticated.",
		"auth.not_configured":      "Authentication is not configured.",
		"auth.session_error":       "Failed to start session.",
		"song.not_found":           "Song not found.",
		"song.name_required":       "Enter the song name.",
		"song.name_empty":          "Song name cannot be empty.",
		"song.invalid_duration":    "Use MM:SS format for duration (e.g. 04:20).",
		"song.invalid_key":         "Select a valid key from the list (major and minor).",
		"song.invalid_field":       "Invalid field.",
		"http.bad_request":         "Invalid request body.",
		"http.load_error":          "Failed to load repertoire.",
		"http.reset_error":         "Failed to restore example songs.",
		"http.internal_error":      "Internal database error.",
	},
	LocaleES: {
		"auth.invalid_credentials": "Correo o contraseña inválidos.",
		"auth.unauthorized":        "No autenticado.",
		"auth.not_configured":      "La autenticación no está configurada.",
		"auth.session_error":       "Error al iniciar sesión.",
		"song.not_found":           "Canción no encontrada.",
		"song.name_required":       "Introduce el nombre de la canción.",
		"song.name_empty":          "El nombre de la canción no puede estar vacío.",
		"song.invalid_duration":    "Usa el formato MM:SS para la duración (ej: 04:20).",
		"song.invalid_key":         "Selecciona una tonalidad válida de la lista (mayores y menores).",
		"song.invalid_field":       "Campo inválido.",
		"http.bad_request":         "Cuerpo de solicitud inválido.",
		"http.load_error":          "Error al cargar el repertorio.",
		"http.reset_error":         "Error al restaurar los ejemplos.",
		"http.internal_error":      "Error interno al acceder a la base de datos.",
	},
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

// T looks up a localized message by key, falling back to pt-BR and then key.
func T(locale, key string) string {
	if table, ok := messages[locale]; ok {
		if val, found := table[key]; found {
			return val
		}
	}
	if def, ok := messages[DefaultLocale]; ok {
		if val, found := def[key]; found {
			return val
		}
	}
	return key
}
