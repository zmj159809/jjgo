package preview

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

const (
	minFormattedJSONBytes = 1 * 1024 * 1024
	maxFormattedJSONBytes = 8 * 1024 * 1024
)

var (
	errInvalidJSON       = errors.New("invalid json")
	errFormattedTooLarge = errors.New("formatted json exceeds size limit")
	indentSpaces         = bytes.Repeat([]byte("  "), 64)
	newlineByte          = []byte{'\n'}
	colonSpace           = []byte(": ")
)

type cappedBuffer struct {
	buf   bytes.Buffer
	limit int
}

// FormatStructured 对 JSON 进行美化缩进，或对 TOML/YAML 结构化配置规范化换行符。
// 返回格式化后的文本及简短的语言标识符（"json"、"toml"、"yaml"）。
func FormatStructured(filePath string, data []byte) (string, string) {
	ext := strings.ToLower(path.Ext(strings.ReplaceAll(strings.TrimSpace(filePath), `\`, `/`)))

	switch ext {
	case ".json":
		if pretty, err := indentJSONBounded(data, jsonIndentLimit(len(data))); err == nil {
			return pretty, "json"
		}
		return normalizeLineEndings(data), "json"
	case ".toml":
		return normalizeLineEndings(data), "toml"
	case ".yaml", ".yml":
		return normalizeLineEndings(data), "yaml"
	default:
		return normalizeLineEndings(data), ""
	}
}

// FormatByteSize 将字节数渲染为易读的大小字符串（B / KB / MB）。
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

// --- JSON 有界缩进与换行规范化内部辅助 ---

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > b.limit {
		return 0, errFormattedTooLarge
	}
	return b.buf.Write(p)
}

func jsonIndentLimit(inputLen int) int {
	if inputLen <= 0 {
		return minFormattedJSONBytes
	}
	if inputLen >= maxFormattedJSONBytes/4 {
		return maxFormattedJSONBytes
	}
	return max(inputLen*4, minFormattedJSONBytes)
}

func normalizeLineEndings(data []byte) string {
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

func indentJSONBounded(data []byte, limit int) (string, error) {
	if !json.Valid(data) {
		return "", errInvalidJSON
	}
	dst := &cappedBuffer{limit: limit}
	if err := writeIndentedJSON(dst, data); err != nil {
		return "", err
	}
	return dst.buf.String(), nil
}

func writeIndentedJSON(w io.Writer, data []byte) error {
	depth := 0
	needIndent := false
	i := 0
	n := len(data)

	for i < n {
		c := data[i]
		switch c {
		case ' ', '\t', '\r', '\n':
			i++
			continue
		}

		if needIndent {
			needIndent = false
			if c == '}' || c == ']' {
				if _, err := w.Write(data[i : i+1]); err != nil {
					return err
				}
				i++
				continue
			}
			depth++
			if err := writeNewlineIndent(w, depth); err != nil {
				return err
			}
		}

		switch c {
		case '{', '[':
			if _, err := w.Write(data[i : i+1]); err != nil {
				return err
			}
			needIndent = true
			i++
		case '}', ']':
			if depth > 0 {
				depth--
			}
			if err := writeNewlineIndent(w, depth); err != nil {
				return err
			}
			if _, err := w.Write(data[i : i+1]); err != nil {
				return err
			}
			i++
		case ',':
			if _, err := w.Write(data[i : i+1]); err != nil {
				return err
			}
			if err := writeNewlineIndent(w, depth); err != nil {
				return err
			}
			i++
		case ':':
			if _, err := w.Write(colonSpace); err != nil {
				return err
			}
			i++
		case '"':
			start := i
			i++
			for i < n {
				if data[i] == '\\' {
					i += 2
					continue
				}
				if data[i] == '"' {
					i++
					break
				}
				i++
			}
			if i > n {
				i = n
			}
			if _, err := w.Write(data[start:i]); err != nil {
				return err
			}
		default:
			start := i
			i++
			for i < n {
				switch data[i] {
				case ' ', '\t', '\r', '\n', '{', '}', '[', ']', ',', ':', '"':
					goto flushLiteral
				}
				i++
			}
		flushLiteral:
			if _, err := w.Write(data[start:i]); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeNewlineIndent(w io.Writer, depth int) error {
	if _, err := w.Write(newlineByte); err != nil {
		return err
	}
	remaining := depth * 2
	for remaining > 0 {
		chunk := min(remaining, len(indentSpaces))
		if _, err := w.Write(indentSpaces[:chunk]); err != nil {
			return err
		}
		remaining -= chunk
	}
	return nil
}
