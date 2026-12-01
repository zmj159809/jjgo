package i18n

import (
	"fmt"
	"strings"
	"sync"
)

const (
	LocaleZhHans = "zh-Hans"
	LocaleEn     = "en"
)

// ResolveLocale resolves an explicit preference or system language list to a supported locale.
func ResolveLocale(pref string, systemPreferred []string) string {
	if loc := matchSupported(pref); loc != "" {
		return loc
	}
	for _, tag := range systemPreferred {
		if loc := matchSupported(tag); loc != "" {
			return loc
		}
	}
	return LocaleEn
}

func matchSupported(tag string) string {
	norm := strings.ToLower(strings.TrimSpace(tag))
	switch {
	case norm == "":
		return ""
	case strings.HasPrefix(norm, "zh"):
		return LocaleZhHans
	case strings.HasPrefix(norm, "en"):
		return LocaleEn
	default:
		return ""
	}
}

// Translator resolves localized UI strings and supports runtime locale switching.
type Translator struct {
	mu     sync.RWMutex
	locale string
}

// NewTranslator builds a Translator initialized with the resolved locale.
func NewTranslator(locale string) *Translator {
	return &Translator{locale: ResolveLocale(locale, nil)}
}

// Locale returns the active locale tag ("zh-Hans" or "en").
func (t *Translator) Locale() string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.locale
}

// SetLocale switches the active locale at runtime.
func (t *Translator) SetLocale(locale string) {
	resolved := ResolveLocale(locale, nil)
	t.mu.Lock()
	t.locale = resolved
	t.mu.Unlock()
}

// T returns the translated string for key, falling back to English then key.
func (t *Translator) T(key string) string {
	t.mu.RLock()
	loc := t.locale
	t.mu.RUnlock()

	if loc == LocaleZhHans {
		if v, ok := zhHansMessages[key]; ok {
			return v
		}
	}
	if v, ok := enMessages[key]; ok {
		return v
	}
	return key
}

// Tf formats a translated template string using fmt.Sprintf.
func (t *Translator) Tf(key string, args ...any) string {
	return fmt.Sprintf(t.T(key), args...)
}
