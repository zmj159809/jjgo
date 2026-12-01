package preview

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"strings"
)

// FormatStructured pretty-prints JSON or normalizes line endings for TOML/YAML structured configs.
// It returns the formatted text and a short language identifier ("json", "toml", "yaml").
func FormatStructured(filePath string, data []byte) (string, string) {
	ext := strings.ToLower(path.Ext(strings.ReplaceAll(strings.TrimSpace(filePath), `\`, `/`)))
	text := strings.ReplaceAll(string(data), "\r\n", "\n")

	switch ext {
	case ".json":
		var buf bytes.Buffer
		if err := json.Indent(&buf, data, "", "  "); err == nil {
			return buf.String(), "json"
		}
		return text, "json"
	case ".toml":
		return text, "toml"
	case ".yaml", ".yml":
		return text, "yaml"
	default:
		return text, ""
	}
}

// FormatByteSize renders a human-readable size string (B / KB / MB).
func FormatByteSize(n int) string {
	if n < 0 {
		n = 0
	}
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.2f MB", float64(n)/(1024*1024))
	}
}
