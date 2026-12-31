package i18n

import (
	"strings"
	"testing"
)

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
		if base, ok := strings.CutSuffix(k, ".one"); ok {
			if _, hasBase := enMessages[base]; !hasBase {
				t.Errorf("singular key %q has no base key in enMessages", k)
			}
			if _, hasBase := zhHansMessages[base]; !hasBase {
				t.Errorf("singular key %q base %q missing from zhHansMessages", k, base)
			}
			continue
		}
		if _, ok := zhHansMessages[k]; !ok {
			t.Errorf("key %q missing from zhHansMessages", k)
		}
	}
	for k := range zhHansMessages {
		if base, ok := strings.CutSuffix(k, ".one"); ok {
			if _, hasBase := zhHansMessages[base]; !hasBase {
				t.Errorf("singular key %q has no base key in zhHansMessages", k)
			}
			if _, hasBase := enMessages[base]; !hasBase {
				t.Errorf("singular key %q base %q missing from enMessages", k, base)
			}
			continue
		}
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

func TestTranslatorTfCount(t *testing.T) {
	tr := NewTranslator(LocaleEn)
	enCases := []struct {
		key  string
		n    int
		want string
	}{
		{"diff.chunk_count", 0, "0 changes"},
		{"diff.chunk_count", 1, "1 change"},
		{"diff.chunk_count", 2, "2 changes"},
		{"diff.hunk_count", 1, "1 hunk"},
		{"diff.hunk_count", 3, "3 hunks"},
		{"status.conflicts", 1, "1 conflict"},
		{"status.conflicts", 4, "4 conflicts"},
		{"partial.line_count", 1, "1 changed line selected from the Diff"},
		{"partial.line_count", 2, "2 changed lines selected from the Diff"},
		{"conflict.expandLines", 1, "Expand 1 unchanged line"},
		{"history.limited", 1, "Showing the latest 1 version"},
		{"log.truncated_hint", 1, "Showing 1 revision — more available"},
	}
	for _, tc := range enCases {
		if got := tr.TfCount(tc.key, tc.n); got != tc.want {
			t.Errorf("en TfCount(%q, %d) = %q, want %q", tc.key, tc.n, got, tc.want)
		}
	}

	tr.SetLocale(LocaleZhHans)
	zhCases := []struct {
		key  string
		n    int
		want string
	}{
		{"diff.chunk_count", 1, "1 处变更"},
		{"diff.chunk_count", 2, "2 处变更"},
		{"diff.hunk_count", 1, "1 处差异"},
		{"status.conflicts", 1, "1 处冲突"},
		{"partial.line_count", 1, "已从 Diff 中选择 1 行改动"},
		{"conflict.expandLines", 1, "展开 1 行未冲突上下文"},
		{"history.limited", 1, "显示最近的 1 个版本"},
		{"log.truncated_hint", 1, "已显示前 1 条提交，还有更早记录"},
	}
	for _, tc := range zhCases {
		if got := tr.TfCount(tc.key, tc.n); got != tc.want {
			t.Errorf("zh-Hans TfCount(%q, %d) = %q, want %q", tc.key, tc.n, got, tc.want)
		}
	}
}

func TestChineseConflictBadgesLocalized(t *testing.T) {
	tr := NewTranslator(LocaleZhHans)
	cases := []struct {
		got  string
		want string
	}{
		{tr.T("conflict.badgeAddAdd"), "增/增"},
		{tr.T("conflict.badgeModDel"), "改/删"},
		{tr.Tf("conflict.badgeMultiSided", 3), "3 侧"},
		{tr.T("conflict.badgeNoEOL"), "无换行"},
		{tr.T("conflict.badgeUnsupported"), "暂不支持"},
		{tr.T("conflict.badgeExec"), "+x"},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}

func TestNoASCIIEllipsisInCatalogs(t *testing.T) {
	for name, cat := range map[string]map[string]string{
		"enMessages":     enMessages,
		"zhHansMessages": zhHansMessages,
	} {
		for k, v := range cat {
			if strings.Contains(v, "...") {
				t.Errorf("%s[%q] contains ASCII ellipsis: %q", name, k, v)
			}
		}
	}
}

func TestAICatalogKeysAndCompatibility(t *testing.T) {
	required := []string{
		// Backward compatibility
		"settings.int.pat_saved",
		"settings.int.pat_empty",
		"settings.int.clear_pat",
		// Secret backends & 5-state statuses
		"secret.backend.dpapi",
		"secret.backend.keychain",
		"secret.backend.secret_service",
		"secret.status.not_saved",
		"secret.status.saved",
		"secret.status.locked",
		"secret.status.unavailable",
		"secret.status.pending_cleanup",
		// AI presets & settings
		"settings.ai.enable",
		"settings.ai.preset.openai",
		"settings.ai.preset.deepseek",
		"settings.ai.preset.openrouter",
		"settings.ai.preset.anthropic",
		"settings.ai.preset.ollama",
		"settings.ai.preset.custom",
		"settings.ai.test_billing_hint",
		"settings.ai.privacy_limitation",
		// Scope & preview & mixed commit
		"ai.scope.all",
		"ai.scope.files",
		"ai.scope.hunks",
		"ai.scope.lines",
		"ai.scope.mixed",
		"ai.scope.invalidated",
		"ai.scope.empty",
		"ai.scope.stale_draft",
		"ai.scope.summary_only",
		"ai.preview.title",
		"ai.commit.mixed_split_ok_squash_failed",
		// Error classifications
		"ai.err.invalid_config",
		"ai.err.missing_api_key",
		"ai.err.invalid_api_key",
		"ai.err.target_mismatch",
		"ai.err.empty_scope",
		"ai.err.only_sensitive",
		"ai.err.no_usable_context",
		"ai.err.input_too_large",
		"ai.err.privacy_blocked",
		"ai.err.canceled",
		"ai.err.timeout",
		"ai.err.redirect",
		"ai.err.unauthorized",
		"ai.err.not_found",
		"ai.err.rate_limited",
		"ai.err.server_error",
		"ai.err.http_status",
		"ai.err.network",
		"ai.err.response_too_large",
		"ai.err.incompatible_protocol",
		"ai.err.incomplete_response",
		"ai.err.refusal",
		"ai.err.tool_call",
		"ai.err.invalid_output",
		"ai.err.key_echo",
		"ai.err.empty_response",
		"ai.err.endpoint_rejected",
		"ai.err.no_changes",
	}

	for _, key := range required {
		if strings.TrimSpace(enMessages[key]) == "" {
			t.Errorf("enMessages[%q] is missing or empty", key)
		}
		if strings.TrimSpace(zhHansMessages[key]) == "" {
			t.Errorf("zhHansMessages[%q] is missing or empty", key)
		}
	}

	tr := NewTranslator(LocaleEn)
	singularCases := []struct {
		key  string
		n    int
		want string
	}{
		{"ai.scope.all", 1, "All changes, 1 file"},
		{"ai.scope.all", 2, "All changes, 2 files"},
		{"ai.scope.files", 1, "1 file selected"},
		{"ai.scope.files", 3, "3 files selected"},
		{"ai.scope.hunks", 1, "1 hunk selected"},
		{"ai.scope.hunks", 2, "2 hunks selected"},
		{"ai.scope.lines", 1, "1 line selected"},
		{"ai.scope.lines", 4, "4 lines selected"},
	}
	for _, tc := range singularCases {
		if got := tr.TfCount(tc.key, tc.n); got != tc.want {
			t.Errorf("en TfCount(%q, %d) = %q, want %q", tc.key, tc.n, got, tc.want)
		}
	}
}
