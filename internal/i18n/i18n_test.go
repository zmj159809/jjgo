package i18n

import "testing"

func TestResolveLocale(t *testing.T) {
	cases := []struct {
		pref string
		sys  []string
		want string
	}{
		{"zh-Hans", []string{"en-US"}, LocaleZhHans},
		{"zh-CN", []string{"en-US"}, LocaleZhHans},
		{"en", []string{"zh-CN"}, LocaleEn},
		{"", []string{"zh-CN", "en-US"}, LocaleZhHans},
		{"", []string{"ja-JP", "zh-Hans"}, LocaleZhHans},
		{"", []string{"en-GB"}, LocaleEn},
		{"", []string{"fr-FR"}, LocaleEn},
		{"", nil, LocaleEn},
	}
	for _, tc := range cases {
		if got := ResolveLocale(tc.pref, tc.sys); got != tc.want {
			t.Errorf("ResolveLocale(%q, %v) = %q, want %q", tc.pref, tc.sys, got, tc.want)
		}
	}
}

func TestCatalogKeyParity(t *testing.T) {
	for k := range enMessages {
		if _, ok := zhHansMessages[k]; !ok {
			t.Errorf("key %q missing from zhHansMessages", k)
		}
	}
	for k := range zhHansMessages {
		if _, ok := enMessages[k]; !ok {
			t.Errorf("key %q missing from enMessages", k)
		}
	}
}

func TestTranslatorSwitchAndFormat(t *testing.T) {
	tr := NewTranslator(LocaleEn)
	if got := tr.T("toolbar.open_repo"); got != "Open Repo" {
		t.Fatalf("en translation = %q", got)
	}
	if got := tr.Tf("detail.files_header", 3); got != "Changed Files (3)" {
		t.Fatalf("en formatted = %q", got)
	}

	tr.SetLocale(LocaleZhHans)
	if got := tr.T("toolbar.open_repo"); got != "打开仓库" {
		t.Fatalf("zh-Hans translation = %q", got)
	}
	if got := tr.Tf("detail.files_header", 5); got != "变更文件 (5)" {
		t.Fatalf("zh-Hans formatted = %q", got)
	}
}
