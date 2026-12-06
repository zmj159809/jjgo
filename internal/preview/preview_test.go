package preview

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestDetectKindAndRenderSupport(t *testing.T) {
	cases := []struct {
		path   string
		data   []byte
		want   Kind
		render bool
	}{
		{"README.md", []byte("# hi"), KindMarkdown, true},
		{"docs/guide.MDX", []byte("text"), KindMarkdown, true},
		{"assets/logo.PNG", []byte{0x89, 'P', 'N', 'G'}, KindImage, true},
		{"assets/icon.svg", []byte("<svg></svg>"), KindSVG, true},
		{"cfg/app.json", []byte(`{"a":1}`), KindStructured, true},
		{"jj-config.toml", []byte("a = 1\n"), KindStructured, true},
		{"ci.yml", []byte("name: ci\n"), KindStructured, true},
		{"main.go", []byte("package main\n"), KindCode, false},
		{"blob.dat", []byte{0x01, 0x00, 0x02}, KindBinary, false},
	}
	for _, tc := range cases {
		got := DetectKind(tc.path, tc.data)
		if got != tc.want {
			t.Errorf("DetectKind(%q) = %v, want %v", tc.path, got, tc.want)
		}
		if SupportsRenderPreview(got) != tc.render {
			t.Errorf("SupportsRenderPreview(%v) = %v, want %v", got, SupportsRenderPreview(got), tc.render)
		}
	}
}

func TestResolveMarkdownAssetPath(t *testing.T) {
	cases := []struct {
		md     string
		url    string
		want   string
		wantOK bool
	}{
		{"docs/guide/intro.md", "img/arch.png", "docs/guide/img/arch.png", true},
		{"docs/guide/intro.md", "../shared/logo.svg?raw=1#top", "docs/shared/logo.svg", true},
		{"README.md", "./assets/pic.webp", "assets/pic.webp", true},
		{"docs/intro.md", "/assets/root.png", "assets/root.png", true},
		{"docs/intro.md", "../../outside.png", "", false},
		{"docs/intro.md", "https://example.com/a.png", "", false},
		{"docs/intro.md", "data:image/png;base64,AAA", "", false},
		{"docs/intro.md", "#section-1", "", false},
		{"docs/intro.md", `\\host\share\logo.png`, "", false},
		{"docs/intro.md", `C:\assets\logo.png`, "", false},
		{"docs/intro.md", "file:logo.png", "", false},
		{"docs/intro.md", "ftp://host/logo.png", "", false},
	}
	for _, tc := range cases {
		got, ok := ResolveMarkdownAssetPath(tc.md, tc.url)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("ResolveMarkdownAssetPath(%q, %q) = (%q, %v), want (%q, %v)", tc.md, tc.url, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestFormatStructuredAndByteSize(t *testing.T) {
	pretty, lang := FormatStructured("pkg/data.json", []byte(`{"b":2,"a":1}`))
	if lang != "json" || !strings.Contains(pretty, "\n  \"b\": 2") {
		t.Fatalf("FormatStructured json = (%q, %q)", pretty, lang)
	}

	rawInvalid, langInvalid := FormatStructured("broken.json", []byte("{bad"))
	if langInvalid != "json" || rawInvalid != "{bad" {
		t.Fatalf("FormatStructured invalid json = (%q, %q)", rawInvalid, langInvalid)
	}

	tomlOut, tomlLang := FormatStructured("cfg.toml", []byte("a = 1\r\nb = 2\r\n"))
	if tomlLang != "toml" || strings.Contains(tomlOut, "\r") {
		t.Fatalf("FormatStructured toml = (%q, %q)", tomlOut, tomlLang)
	}

	if got := FormatByteSize(512); got != "512 B" {
		t.Fatalf("FormatByteSize(512) = %q", got)
	}
	if got := FormatByteSize(2048); got != "2.0 KB" {
		t.Fatalf("FormatByteSize(2048) = %q", got)
	}
	if got := FormatByteSize(2 * 1024 * 1024); got != "2.00 MB" {
		t.Fatalf("FormatByteSize(2MB) = %q", got)
	}
}

func TestFormatStructuredJSONMatchesStdlibIndent(t *testing.T) {
	samples := []string{
		`{}`,
		`[]`,
		`[{}]`,
		`[[]]`,
		`{"b":2,"a":1}`,
		`{"nested":{"emptyObj":{},"emptyArr":[],"list":[1,true,false,null,-3.14e+2]},"text":"quote:\" slash:\\ braces:{[}],: <tag>"}`,
		" \t\r\n { \"k\" : [ 1 , \n { \"x\" : \"y\" } ] } \r\n ",
		`"plain string"`,
		`12345`,
	}
	for _, sample := range samples {
		var wantBuf bytes.Buffer
		if err := json.Indent(&wantBuf, []byte(sample), "", "  "); err != nil {
			t.Fatalf("stdlib json.Indent failed on %q: %v", sample, err)
		}
		got, lang := FormatStructured("sample.json", []byte(sample))
		if lang != "json" {
			t.Fatalf("FormatStructured(%q) lang = %q, want json", sample, lang)
		}
		want := strings.TrimSpace(wantBuf.String())
		if got != want {
			t.Fatalf("FormatStructured(%q) mismatch:\ngot:\n%s\nwant:\n%s", sample, got, want)
		}
		if strings.Contains(got, "\r") {
			t.Fatalf("FormatStructured(%q) leaked CR in output: %q", sample, got)
		}
	}
}

func TestFormatStructuredJSONAmplificationBombFallsBackSafely(t *testing.T) {
	// 2000 nested arrays wrapping 1000 elements is ~6 KB raw valid JSON,
	// yet naive 2-space indentation amplifies it to >12 MiB (past both 1 MiB and 8 MiB caps).
	const depth = 2000
	const elems = 1000
	var b strings.Builder
	b.Grow(depth*2 + elems*2 + 16)
	for range depth {
		b.WriteByte('[')
	}
	for i := range elems {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('1')
	}
	for range depth {
		b.WriteByte(']')
	}
	payload := []byte(b.String())
	if !json.Valid(payload) {
		t.Fatal("crafted bomb payload must be valid JSON")
	}

	out, lang := FormatStructured("bomb.json", payload)
	if lang != "json" {
		t.Fatalf("FormatStructured bomb lang = %q, want json", lang)
	}
	if out != string(payload) {
		t.Fatalf("expected raw fallback for amplification bomb, got len=%d (raw len=%d)", len(out), len(payload))
	}

	// Verify CRLF line endings are normalized in fallback output when cap is exceeded.
	crlfPayload := append([]byte("\r\n"), payload...)
	crlfOut, crlfLang := FormatStructured("bomb-crlf.json", crlfPayload)
	if crlfLang != "json" || strings.Contains(crlfOut, "\r") || crlfOut != "\n"+string(payload) {
		t.Fatalf("expected CRLF-normalized fallback for bomb, got lang=%q len=%d", crlfLang, len(crlfOut))
	}

	// Verify cappedBuffer rejects output exceeding a small explicit cap immediately.
	if _, err := indentJSONBounded([]byte(`{"a":1,"b":2}`), 8); !errors.Is(err, errFormattedTooLarge) {
		t.Fatalf("indentJSONBounded with small cap err = %v, want %v", err, errFormattedTooLarge)
	}
}
