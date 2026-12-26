package preview

import (
	"bytes"
	"path"
	"strings"
)

// Kind 标识文件的预览方式。
type Kind uint8

const (
	KindCode Kind = iota
	KindMarkdown
	KindImage
	KindSVG
	KindStructured
	KindBinary
)

// DetectKind 根据 filePath（及可选的采样字节）分类返回预览 Kind。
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

// SupportsRenderPreview 报告 kind 是否支持非差异的富文本/可视化渲染预览。
func SupportsRenderPreview(k Kind) bool {
	switch k {
	case KindMarkdown, KindImage, KindSVG, KindStructured:
		return true
	default:
		return false
	}
}

// IsBinaryData 检查前 8 KiB 数据中是否包含 NUL 字节。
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

// ResolveMarkdownAssetPath 将 mdFilePath 中的相对图片 URL 解析为规范的仓库内路径。
// 外部 URL（http/https/data/mailto）、页内锚点（#...）以及逃逸出仓库根目录的路径都会返回 ok=false。
func ResolveMarkdownAssetPath(mdFilePath, imgURL string) (string, bool) {
	u := strings.TrimSpace(imgURL)
	if u == "" || strings.HasPrefix(u, "#") {
		return "", false
	}
	if idx := strings.IndexAny(u, "?#"); idx >= 0 {
		u = u[:idx]
	}
	u = strings.ReplaceAll(strings.TrimSpace(u), `\`, `/`)
	if u == "" || strings.HasPrefix(u, "//") || strings.ContainsAny(u, ":\x00") {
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
