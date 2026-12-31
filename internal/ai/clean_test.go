package ai

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCleanDescriptionValidNormalization(t *testing.T) {
	longSubject := "feat(ai): implement a complete dual-protocol commit description generator with thorough safety validation"
	if utf8.RuneCountInString(longSubject) <= 72 {
		t.Fatal("test fixture longSubject must exceed 72 runes")
	}

	tests := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "plain subject",
			raw:  "feat: add cache invalidation",
			want: "feat: add cache invalidation",
		},
		{
			name: "preserves subject longer than 72 chars",
			raw:  longSubject,
			want: longSubject,
		},
		{
			name: "strips think block and normalizes whitespace",
			raw:  "<think>internal reasoning\nwith multiple lines</think>\n\n  feat: add parser  \r\n\r\n\r\n- handle empty input\r- preserve order\n\n",
			want: "feat: add parser\n\n- handle empty input\n- preserve order",
		},
		{
			name: "strips thought block case-insensitively and nested think blocks",
			raw:  "<THOUGHT>outer <thought>inner</thought> done</THOUGHT>\n<think>more</think>\nfix: resolve race condition",
			want: "fix: resolve race condition",
		},
		{
			name: "preserves non-think angle brackets and thinking tag name",
			raw:  "feat: support <T> generics and <thinking> indicator",
			want: "feat: support <T> generics and <thinking> indicator",
		},
		{
			name: "strips outer markdown backtick fence with info string",
			raw:  "```markdown\nfeat: add login\n\n- validate token\n- keep session\n```",
			want: "feat: add login\n\n- validate token\n- keep session",
		},
		{
			name: "strips outer tilde fence",
			raw:  "~~~text\nfix: trim trailing slash\n~~~",
			want: "fix: trim trailing slash",
		},
		{
			name: "does not strip multiple fenced blocks",
			raw:  "```text\nfirst\n```\n\n```text\nsecond\n```",
			want: "```text\nfirst\n```\n\n```text\nsecond\n```",
		},
		{
			name: "strips single-line outer double quotes after fence",
			raw:  "```\n\"feat: add timeout handling\"\n```",
			want: "feat: add timeout handling",
		},
		{
			name: "strips single-line outer single quotes",
			raw:  "'fix: handle nil pointer'",
			want: "fix: handle nil pointer",
		},
		{
			name: "strips single-line smart quotes",
			raw:  "\u201cfeat: \u652f\u6301\u4e2d\u6587\u6807\u9898\u201d",
			want: "feat: \u652f\u6301\u4e2d\u6587\u6807\u9898",
		},
		{
			name: "strips outer double quotes when interior uses single quotes",
			raw:  "\"fix: handle 'nil' response\"",
			want: "fix: handle 'nil' response",
		},
		{
			name: "preserves single line with two quoted phrases",
			raw:  "\"alpha\" and \"beta\"",
			want: "\"alpha\" and \"beta\"",
		},
		{
			name: "preserves multiline quotes and bullet list indentation",
			raw:  "\"feat: keep \"quotes\"\"\n\n- keep \"quoted\" detail\n  - nested item\n\t- tabbed item",
			want: "\"feat: keep \"quotes\"\"\n\n- keep \"quoted\" detail\n  - nested item\n\t- tabbed item",
		},
		{
			name: "allows tab and LF",
			raw:  "feat: tabular format\n\ncol1\tcol2",
			want: "feat: tabular format\n\ncol1\tcol2",
		},
		{
			name: "allows exact MaxOutputRunes",
			raw:  strings.Repeat("a", MaxOutputRunes),
			want: strings.Repeat("a", MaxOutputRunes),
		},
		{
			name: "allows commit subjects containing refusal keywords",
			raw:  "fix: handle refusal response when API cannot parse sorry payload",
			want: "fix: handle refusal response when API cannot parse sorry payload",
		},
		{
			name: "allows unable keyword in commit subject",
			raw:  "refactor: unable to connect retry backoff logic",
			want: "refactor: unable to connect retry backoff logic",
		},
		{
			name: "allows Chinese commit subjects containing refusal-like keywords",
			raw:  "fix: \u4fee\u590d\u65e0\u6cd5\u751f\u6210\u63d0\u4ea4\u63cf\u8ff0\u4e0e\u62b1\u6b49\u9875\u62d2\u7edd\u63d0\u793a",
			want: "fix: \u4fee\u590d\u65e0\u6cd5\u751f\u6210\u63d0\u4ea4\u63cf\u8ff0\u4e0e\u62b1\u6b49\u9875\u62d2\u7edd\u63d0\u793a",
		},
		{
			name: "allows Chinese subject starting with keyword without refusal phrasing",
			raw:  "\u62d2\u7edd\u975e\u6cd5\u91cd\u5b9a\u5411\u8bf7\u6c42",
			want: "\u62d2\u7edd\u975e\u6cd5\u91cd\u5b9a\u5411\u8bf7\u6c42",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := CleanDescription(tc.raw, "sk-test-secret-12345")
			if err != nil {
				t.Fatalf("CleanDescription unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("CleanDescription = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCleanDescriptionRejections(t *testing.T) {
	const apiKey = "sk-echo&secret-999"

	tests := []struct {
		name string
		raw  string
		want error
	}{
		{
			name: "invalid utf8",
			raw:  "feat: bad\xffbyte",
			want: ErrInvalidOutput,
		},
		{
			name: "api key echo raw",
			raw:  "feat: leak " + apiKey,
			want: ErrKeyEcho,
		},
		{
			name: "api key echo inside think block",
			raw:  "<think>" + apiKey + "</think>\nfeat: clean",
			want: ErrKeyEcho,
		},
		{
			name: "api key echo json escaped",
			raw:  `feat: leak sk-echo\u0026secret-999`,
			want: ErrKeyEcho,
		},
		{
			name: "unclosed think block",
			raw:  "<think>still thinking\nfeat: never closed",
			want: ErrInvalidOutput,
		},
		{
			name: "unclosed thought block",
			raw:  "<thought>draft",
			want: ErrInvalidOutput,
		},
		{
			name: "unmatched closing think tag",
			raw:  "feat: ok</think>",
			want: ErrInvalidOutput,
		},
		{
			name: "mismatched nested think and thought tags",
			raw:  "<think><thought>x</think></thought>\nfeat: ok",
			want: ErrInvalidOutput,
		},
		{
			name: "NUL control character",
			raw:  "feat: bad\x00char",
			want: ErrInvalidOutput,
		},
		{
			name: "BEL control character",
			raw:  "feat: bad\x07char",
			want: ErrInvalidOutput,
		},
		{
			name: "ESC control character",
			raw:  "feat: \x1b[31mred\x1b[0m",
			want: ErrInvalidOutput,
		},
		{
			name: "DEL control character",
			raw:  "feat: bad\x7fchar",
			want: ErrInvalidOutput,
		},
		{
			name: "C1 control character",
			raw:  "feat: bad\u0085line",
			want: ErrInvalidOutput,
		},
		{
			name: "bidi RLO override",
			raw:  "feat: safe\u202eoverride",
			want: ErrInvalidOutput,
		},
		{
			name: "bidi isolate",
			raw:  "feat: \u2066isolated\u2069",
			want: ErrInvalidOutput,
		},
		{
			name: "bidi LRM/RLM mark",
			raw:  "feat: \u200emark",
			want: ErrInvalidOutput,
		},
		{
			name: "bidi arabic letter mark",
			raw:  "feat: \u061cmark",
			want: ErrInvalidOutput,
		},
		{
			name: "exceeds MaxOutputRunes",
			raw:  strings.Repeat("x", MaxOutputRunes+1),
			want: ErrInvalidOutput,
		},
		{
			name: "empty string",
			raw:  "",
			want: ErrEmptyResponse,
		},
		{
			name: "whitespace only",
			raw:  "   \t\r\n  \n",
			want: ErrEmptyResponse,
		},
		{
			name: "think block only",
			raw:  "<think>only reasoning here</think>",
			want: ErrEmptyResponse,
		},
		{
			name: "empty markdown fence",
			raw:  "```\n   \n```",
			want: ErrEmptyResponse,
		},
		{
			name: "zero width chars only",
			raw:  "\u200b\u200c\u200d\ufeff",
			want: ErrEmptyResponse,
		},
		{
			name: "first line only zero width chars before body",
			raw:  "\u200b\u2060\u00ad\n- bullet detail",
			want: ErrEmptyResponse,
		},
		{
			name: "english refusal template sorry cannot",
			raw:  "I'm sorry, I cannot fulfill this request.",
			want: ErrRefusal,
		},
		{
			name: "english refusal template smart apostrophe",
			raw:  "Sorry, I can\u2019t assist with that.",
			want: ErrRefusal,
		},
		{
			name: "english refusal template cannot generate commit description",
			raw:  "I cannot generate a commit description without more context.",
			want: ErrRefusal,
		},
		{
			name: "english refusal template as an ai",
			raw:  "As an AI language model, I am unable to comply with this request.",
			want: ErrRefusal,
		},
		{
			name: "chinese refusal template sorry cannot",
			raw:  "\u62b1\u6b49\uff0c\u6211\u65e0\u6cd5\u534f\u52a9\u5904\u7406\u6b64\u8bf7\u6c42\u3002",
			want: ErrRefusal,
		},
		{
			name: "chinese refusal template cannot generate commit message",
			raw:  "\u6211\u65e0\u6cd5\u4e3a\u60a8\u751f\u6210\u63d0\u4ea4\u63cf\u8ff0\u3002",
			want: ErrRefusal,
		},
		{
			name: "chinese refusal template as an ai",
			raw:  "\u4f5c\u4e3a\u4e00\u4e2a AI \u6a21\u578b\uff0c\u6211\u4e0d\u80fd\u6ee1\u8db3\u8be5\u8bf7\u6c42\u3002",
			want: ErrRefusal,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := CleanDescription(tc.raw, apiKey)
			if err == nil {
				t.Fatalf("CleanDescription(%q) = %q, want error %v", tc.raw, got, tc.want)
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("CleanDescription error = %v, want %v", err, tc.want)
			}
			if strings.Contains(err.Error(), apiKey) {
				t.Fatalf("error leaked API key: %v", err)
			}
		})
	}
}
