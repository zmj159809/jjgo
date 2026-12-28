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

// Translator 解析本地化界面文案，并支持运行时切换语言。
type Translator struct {
	mu     sync.RWMutex
	locale string
}

// NewTranslator 创建使用已解析语言初始化的 Translator。
func NewTranslator(locale string) *Translator {
	return &Translator{locale: ResolveLocale(locale, nil)}
}

// ResolveLocale 将显式语言偏好或系统首选语言列表解析为受支持的语言标签。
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

// Locale 返回当前生效的语言标签（"zh-Hans" 或 "en"）。
func (t *Translator) Locale() string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.locale
}

// SetLocale 在运行时切换当前生效语言。
func (t *Translator) SetLocale(locale string) {
	resolved := ResolveLocale(locale, nil)
	t.mu.Lock()
	t.locale = resolved
	t.mu.Unlock()
}

// T 返回 key 对应的翻译文本，缺失时依次回退到英文与 key 本身。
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

// Tf 使用 fmt.Sprintf 格式化翻译模板字符串。
func (t *Translator) Tf(key string, args ...any) string {
	return fmt.Sprintf(t.T(key), args...)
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
