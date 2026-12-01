package preview

import (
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
