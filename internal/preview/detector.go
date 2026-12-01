package preview

import (
	"bytes"
	"path"
	"strings"
)

// Kind identifies how a file should be previewed.
type Kind uint8

const (
	KindCode Kind = iota
	KindMarkdown
	KindImage
	KindSVG
	KindStructured
	KindBinary
)

// DetectKind classifies filePath (and optional sample bytes) into a preview Kind.
func DetectKind(filePath string, data []byte) Kind {
	ext := strings.ToLower(path.Ext(strings.ReplaceAll(strings.TrimSpace(filePath), `\`, `/`)))
	switch ext {
	case ".md", ".markdown", ".mdx":
		return KindMarkdown
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp":
		return KindImage
	case ".svg":
		return KindSVG
	case ".json", ".toml", ".yaml", ".yml":
		return KindStructured
	}
	if IsBinaryData(data) {
		return KindBinary
	}
	return KindCode
}

// SupportsRenderPreview reports whether kind has a rich non-diff rendered preview.
func SupportsRenderPreview(k Kind) bool {
	switch k {
	case KindMarkdown, KindImage, KindSVG, KindStructured:
		return true
	default:
		return false
	}
}

// IsBinaryData inspects up to the first 8 KiB for NUL bytes.
func IsBinaryData(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	sample := data
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	return bytes.IndexByte(sample, 0) >= 0
}

// ResolveMarkdownAssetPath resolves a relative image URL inside mdFilePath to a clean repository path.
// External URLs (http/https/data/mailto), fragments (#...), and paths escaping repo root return ok=false.
func ResolveMarkdownAssetPath(mdFilePath, imgURL string) (string, bool) {
	u := strings.TrimSpace(imgURL)
	if u == "" || strings.HasPrefix(u, "#") {
		return "", false
	}
	lower := strings.ToLower(u)
	for _, scheme := range []string{"http://", "https://", "data:", "mailto:", "file://", "//"} {
		if strings.HasPrefix(lower, scheme) {
			return "", false
		}
	}
	if idx := strings.IndexAny(u, "?#"); idx >= 0 {
		u = u[:idx]
	}
	u = strings.ReplaceAll(strings.TrimSpace(u), `\`, `/`)
	if u == "" {
		return "", false
	}

	var joined string
	if strings.HasPrefix(u, "/") {
		joined = path.Clean(strings.TrimPrefix(u, "/"))
	} else {
		baseDir := path.Dir(strings.ReplaceAll(strings.TrimSpace(mdFilePath), `\`, `/`))
		if baseDir == "." || baseDir == "/" {
			joined = path.Clean(u)
		} else {
			joined = path.Clean(path.Join(baseDir, u))
		}
	}

	if joined == "." || joined == "" || joined == ".." || strings.HasPrefix(joined, "../") {
		return "", false
	}
	return joined, true
}
