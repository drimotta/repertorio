// SPDX-License-Identifier: AGPL-3.0-or-later

// Package song defines the core Repertório domain types, musical key catalog,
// MM:SS duration formatting, and input validation rules shared by the SQL
// store and HTTP API layers.
package song

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Song represents a single entry in a band's musical repertoire, including
// lifecycle audit timestamps in unix seconds (DeletedAt is 0 while active).
type Song struct {
	ID        string `json:"id"`
	BandID    string `json:"bandId"`
	Name      string `json:"name"`
	Duration  string `json:"duration"`
	Key       string `json:"key"`
	Position  int    `json:"position"`
	CreatedAt int64  `json:"createdAt,omitempty"`
	UpdatedAt int64  `json:"updatedAt,omitempty"`
	DeletedAt int64  `json:"deletedAt,omitempty"`
}

// Attachment represents a file or link associated with a song (e.g. from the
// GDRIVE dropdown categories: "tab/partitura", "gravação", or "ideias").
type Attachment struct {
	ID       string `json:"id"`
	Category string `json:"category"`
	Name     string `json:"name"`
	URL      string `json:"url"`
}

// Details holds the extended metadata shown on the song details page.
type Details struct {
	Song
	IsCover      bool         `json:"isCover"`
	CoverArtist  string       `json:"coverArtist"`
	BPM          string       `json:"bpm"`
	Tuning       string       `json:"tuning"`
	StreamingURL string       `json:"streamingUrl"`
	Lyrics       string       `json:"lyrics"`
	Notes        string       `json:"notes"`
	Attachments  []Attachment `json:"attachments"`
}

// CreateInput holds raw user-supplied fields for creating a new song.
type CreateInput struct {
	BandID   string `json:"bandId"`
	Name     string `json:"name"`
	Duration string `json:"duration"`
	Key      string `json:"key"`
}

// Summary holds aggregate repertoire metrics displayed in the UI header.
type Summary struct {
	Count         int    `json:"count"`
	TotalDuration string `json:"totalDuration"`
}

// KeyEntry describes a musical key in the major/minor catalog.
type KeyEntry struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Group string `json:"group"`
}

// ValidationError reports a field-level validation failure. Key names the
// message in the i18n catalogs so the server can translate it; Message is the
// Portuguese text for callers without a locale, such as the CLI and logs.
type ValidationError struct {
	Field   string `json:"field"`
	Key     string `json:"-"`
	Message string `json:"message"`
}

// Error implements the error interface.
func (e *ValidationError) Error() string {
	return e.Message
}

// MusicalKeys lists all 12 chromatic pitches (plus standard sharp/flat
// enharmonic spellings) for both major and minor keys with Portuguese labels.
var MusicalKeys = []KeyEntry{
	{Value: "C", Label: "Dó maior", Group: "Maiores"},
	{Value: "C#", Label: "Dó# maior", Group: "Maiores"},
	{Value: "Db", Label: "Ré♭ maior", Group: "Maiores"},
	{Value: "D", Label: "Ré maior", Group: "Maiores"},
	{Value: "D#", Label: "Ré# maior", Group: "Maiores"},
	{Value: "Eb", Label: "Mi♭ maior", Group: "Maiores"},
	{Value: "E", Label: "Mi maior", Group: "Maiores"},
	{Value: "F", Label: "Fá maior", Group: "Maiores"},
	{Value: "F#", Label: "Fá# maior", Group: "Maiores"},
	{Value: "Gb", Label: "Sol♭ maior", Group: "Maiores"},
	{Value: "G", Label: "Sol maior", Group: "Maiores"},
	{Value: "G#", Label: "Sol# maior", Group: "Maiores"},
	{Value: "Ab", Label: "Lá♭ maior", Group: "Maiores"},
	{Value: "A", Label: "Lá maior", Group: "Maiores"},
	{Value: "A#", Label: "Lá# maior", Group: "Maiores"},
	{Value: "Bb", Label: "Si♭ maior", Group: "Maiores"},
	{Value: "B", Label: "Si maior", Group: "Maiores"},

	{Value: "Cm", Label: "Dó menor", Group: "Menores"},
	{Value: "C#m", Label: "Dó# menor", Group: "Menores"},
	{Value: "Dbm", Label: "Ré♭ menor", Group: "Menores"},
	{Value: "Dm", Label: "Ré menor", Group: "Menores"},
	{Value: "D#m", Label: "Ré# menor", Group: "Menores"},
	{Value: "Ebm", Label: "Mi♭ menor", Group: "Menores"},
	{Value: "Em", Label: "Mi menor", Group: "Menores"},
	{Value: "Fm", Label: "Fá menor", Group: "Menores"},
	{Value: "F#m", Label: "Fá# menor", Group: "Menores"},
	{Value: "Gbm", Label: "Sol♭ menor", Group: "Menores"},
	{Value: "Gm", Label: "Sol menor", Group: "Menores"},
	{Value: "G#m", Label: "Sol# menor", Group: "Menores"},
	{Value: "Abm", Label: "Lá♭ menor", Group: "Menores"},
	{Value: "Am", Label: "Lá menor", Group: "Menores"},
	{Value: "A#m", Label: "Lá# menor", Group: "Menores"},
	{Value: "Bbm", Label: "Si♭ menor", Group: "Menores"},
	{Value: "Bm", Label: "Si menor", Group: "Menores"},
}

// SeedSongs provides the sample repertoire inserted into an empty database.
var SeedSongs = []Song{
	{ID: "seed-1", Name: "Caos Honesto", Duration: "04:20", Key: "Em", Position: 0},
	{ID: "seed-2", Name: "Céu Azul", Duration: "03:19", Key: "A", Position: 1},
	{ID: "seed-3", Name: "Luz dos Olhos", Duration: "04:15", Key: "G", Position: 2},
	{ID: "seed-4", Name: "Por Enquanto", Duration: "04:05", Key: "Dm", Position: 3},
	{ID: "seed-5", Name: "Tempo Perdido", Duration: "05:02", Key: "C", Position: 4},
}

var (
	durationPattern = regexp.MustCompile(`^(\d{1,2}):([0-5]\d)$`)
	fourDigitMask   = regexp.MustCompile(`^\d{4}$`)
)

// foldText strips Portuguese diacritics, normalizes flat/sharp glyphs to ASCII,
// and lowercases the result for accent-insensitive key lookups without
// requiring an external unicode normalization dependency.
func foldText(text string) string {
	trimmed := strings.TrimSpace(text)
	var b strings.Builder
	b.Grow(len(trimmed))
	for _, r := range strings.ToLower(trimmed) {
		switch r {
		case 'á', 'à', 'â', 'ã', 'ä':
			b.WriteByte('a')
		case 'é', 'è', 'ê', 'ë':
			b.WriteByte('e')
		case 'í', 'ì', 'î', 'ï':
			b.WriteByte('i')
		case 'ó', 'ò', 'ô', 'õ', 'ö':
			b.WriteByte('o')
		case 'ú', 'ù', 'û', 'ü':
			b.WriteByte('u')
		case 'ç':
			b.WriteByte('c')
		case '♭':
			b.WriteByte('b')
		case '♯':
			b.WriteByte('#')
		default:
			if !unicode.Is(unicode.Mn, r) {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

// ParseDurationSeconds parses a "MM:SS" or "M:SS" string into total seconds.
// Returns (0, false) when empty or malformed.
func ParseDurationSeconds(duration string) (int, bool) {
	trimmed := strings.TrimSpace(duration)
	if trimmed == "" {
		return 0, false
	}
	match := durationPattern.FindStringSubmatch(trimmed)
	if match == nil {
		return 0, false
	}
	mins, err1 := strconv.Atoi(match[1])
	secs, err2 := strconv.Atoi(match[2])
	if err1 != nil || err2 != nil {
		return 0, false
	}
	return mins*60 + secs, true
}

// NormalizeDuration validates and formats a duration string into canonical
// zero-padded "MM:SS" notation. Accepts empty strings, "M:SS", "MM:SS", and
// continuous 4-digit shorthand (e.g. "0508" -> "05:08").
func NormalizeDuration(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	candidate := trimmed
	if fourDigitMask.MatchString(trimmed) {
		candidate = trimmed[:2] + ":" + trimmed[2:]
	}
	secs, ok := ParseDurationSeconds(candidate)
	if !ok {
		return "", &ValidationError{
			Field:   "duration",
			Key:     "song.invalid_duration",
			Message: "Use o formato MM:SS para a duração (ex: 04:20).",
		}
	}
	return fmt.Sprintf("%02d:%02d", secs/60, secs%60), nil
}

// NormalizeKey resolves a musical key symbol or Portuguese label against
// MusicalKeys. Empty strings are allowed; unrecognized values return a
// ValidationError.
func NormalizeKey(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	folded := foldText(trimmed)
	for _, entry := range MusicalKeys {
		if foldText(entry.Value) == folded || foldText(entry.Label) == folded {
			return entry.Value, nil
		}
	}
	return "", &ValidationError{
		Field:   "key",
		Key:     "song.invalid_key",
		Message: "Selecione um tom válido da lista (maiores e menores).",
	}
}

// FormatTotalDuration formats an accumulated total number of seconds into
// "MM:SS" or "H:MM:SS".
func FormatTotalDuration(totalSeconds int) string {
	if totalSeconds < 0 {
		totalSeconds = 0
	}
	hours := totalSeconds / 3600
	mins := (totalSeconds % 3600) / 60
	secs := totalSeconds % 60
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, mins, secs)
	}
	return fmt.Sprintf("%02d:%02d", mins, secs)
}

// ComputeSummary calculates the total song count and cumulative runtime.
func ComputeSummary(songs []Song) Summary {
	total := 0
	for _, s := range songs {
		if secs, ok := ParseDurationSeconds(s.Duration); ok {
			total += secs
		}
	}
	return Summary{
		Count:         len(songs),
		TotalDuration: FormatTotalDuration(total),
	}
}

// ValidateCreateInput trims and normalizes a CreateInput payload.
func ValidateCreateInput(in CreateInput) (CreateInput, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return CreateInput{}, &ValidationError{
			Field:   "name",
			Key:     "song.name_required",
			Message: "Informe o nome da música.",
		}
	}
	dur, err := NormalizeDuration(in.Duration)
	if err != nil {
		return CreateInput{}, err
	}
	key, err := NormalizeKey(in.Key)
	if err != nil {
		return CreateInput{}, err
	}
	return CreateInput{
		BandID:   strings.TrimSpace(in.BandID),
		Name:     name,
		Duration: dur,
		Key:      key,
	}, nil
}
