// Package i18n holds the agent's message catalog in five languages (en, tr, de, fr, es). The CLI prints through it
// and the local API uses it to localize collector reasons and delivery errors. The web UI has its own catalog under
// ui/src/locales; this one only covers text produced by Go code.
//
// Messages use named placeholders: "Enrolled into {environment}". Logs (slog) stay in English on purpose: they are
// read by operators and searched in tickets, so they must be stable.
package i18n

import (
	"embed"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
)

//go:embed locales/*.json
var files embed.FS

// Language is a supported interface language.
type Language struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// Languages are the supported languages, the fallback (English) first.
var Languages = []Language{{"en", "English"}, {"tr", "Türkçe"}, {"de", "Deutsch"}, {"fr", "Français"}, {"es", "Español"}}

// Fallback is used when a language or a key is missing.
const Fallback = "en"

var (
	loadOnce sync.Once
	catalogs map[string]map[string]string
)

// catalog returns the parsed catalogs; they are embedded, so a parse error is a build bug and panics.
func catalog() map[string]map[string]string {
	loadOnce.Do(func() {
		catalogs = map[string]map[string]string{}
		for _, language := range Languages {
			data, err := files.ReadFile("locales/" + language.Code + ".json")
			if err != nil {
				panic(err)
			}
			messages := map[string]string{}
			if err := json.Unmarshal(data, &messages); err != nil {
				panic("i18n: " + language.Code + ": " + err.Error())
			}
			catalogs[language.Code] = messages
		}
	})
	return catalogs
}

// Supported reports whether the language code has a catalog.
func Supported(lang string) bool {
	_, ok := catalog()[lang]
	return ok
}

// T returns the message in the given language with placeholders filled from name/value pairs.
// Unknown languages fall back to English; unknown keys return the key itself so a missing translation is visible.
func T(lang, key string, pairs ...string) string {
	message, ok := catalog()[lang][key]
	if !ok {
		if message, ok = catalog()[Fallback][key]; !ok {
			return key
		}
	}
	for i := 0; i+1 < len(pairs); i += 2 {
		message = strings.ReplaceAll(message, "{"+pairs[i]+"}", pairs[i+1])
	}
	return message
}

// Message is an error that carries a catalog key, so it can be shown in the reader's language.
// Error() returns the English text; that is what goes into logs and over the wire.
type Message struct {
	Key  string            `json:"key"`
	Args map[string]string `json:"args,omitempty"`
}

// New builds a localizable error from a key and name/value pairs.
func New(key string, pairs ...string) *Message {
	message := &Message{Key: key}
	if len(pairs) > 1 {
		message.Args = map[string]string{}
		for i := 0; i+1 < len(pairs); i += 2 {
			message.Args[pairs[i]] = pairs[i+1]
		}
	}
	return message
}

// Error returns the English text.
func (m *Message) Error() string { return m.In(Fallback) }

// In returns the text in the given language.
func (m *Message) In(lang string) string {
	pairs := make([]string, 0, len(m.Args)*2)
	for name, value := range m.Args {
		pairs = append(pairs, name, value)
	}
	return T(lang, m.Key, pairs...)
}

// Localize returns err's text in the given language: catalog messages are translated, anything else
// (operating system errors and the like) is shown as is.
func Localize(lang string, err error) string {
	if err == nil {
		return ""
	}
	var message *Message
	if errors.As(err, &message) {
		return message.In(lang)
	}
	return err.Error()
}

// Wrap turns any error into a Message: catalog messages pass through, others become fallbackKey with {detail}.
func Wrap(err error, fallbackKey string) *Message {
	var message *Message
	if errors.As(err, &message) {
		return message
	}
	return New(fallbackKey, "detail", err.Error())
}

// Detect picks the CLI language: VALTOPO_LANG, then the POSIX locale variables, then the operating system's
// user language (Windows), then English. "tr_TR.UTF-8" and "tr-TR" both resolve to "tr".
func Detect() string {
	for _, name := range []string{"VALTOPO_LANG", "LC_ALL", "LC_MESSAGES", "LANG"} {
		if lang := Normalize(os.Getenv(name)); lang != "" {
			return lang
		}
	}
	if lang := Normalize(systemLocale()); lang != "" {
		return lang
	}
	return Fallback
}

// Normalize reduces a locale string to a supported language code, or "" when it is not supported.
func Normalize(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" || value == "c" || value == "posix" {
		return ""
	}
	code := strings.FieldsFunc(value, func(r rune) bool { return r == '_' || r == '-' || r == '.' || r == '@' })
	if len(code) > 0 && Supported(code[0]) {
		return code[0]
	}
	return ""
}
