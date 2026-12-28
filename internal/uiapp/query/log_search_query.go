package query

import (
	"regexp"
	"strings"
)

// 仅对具有可识别语法的表达式推断为 revset。特别是裸书签名
// 以及类似 "fix(ui): title" 的约定式提交标题均视为纯文本。
// revset 由 JJ 自身解析；遇到非常规别名时可使用 revset: 前缀绕过推断。
const logSymbol = `[a-zA-Z0-9_@./-]+`

var (
	logFunction     = regexp.MustCompile(`[a-zA-Z_][a-zA-Z0-9_]*\(`)
	logTraversal    = regexp.MustCompile(`^(?:` + logSymbol + `)?(?:::|\.\.)(?:` + logSymbol + `)?[+-]*$`)
	logUnary        = regexp.MustCompile(`^(?:` + logSymbol + `[+-]+|~` + logSymbol + `|[a-zA-Z0-9_./-]*@|[k-z]+/[0-9]+)$`)
	logSetExpr      = regexp.MustCompile(`^` + logSymbol + `(?:\s*[|&~]\s*` + logSymbol + `)+$`)
	logCommitPrefix = regexp.MustCompile(`^[0-9a-fA-F]{1,64}$`)
	logChangePrefix = regexp.MustCompile(`^[k-zK-Z]{1,32}$`)
)

// logSearchRevset 返回单个 -r 参数。切勿将该值拼接到 shell 命令中。
// 正则模式使用的是 JJ 的正则引擎，而非 Go 的正则引擎。
func logSearchRevset(text string, regex, matchCase bool) string {
	return LogSearchRevsetWithScope(text, regex, matchCase, false)
}

// LogSearchRevsetWithScope 根据搜索作用域（提交说明/ID 或 diff_contains）生成安全的 JJ revset 查询。
func LogSearchRevsetWithScope(text string, regex, matchCase, diffContents bool) string {
	s := strings.TrimSpace(text)
	if s == "" {
		return ""
	}
	if !regex && ((!diffContents && IsLogRevset(s)) || strings.HasPrefix(s, "revset:")) {
		return strings.TrimSpace(strings.TrimPrefix(s, "revset:"))
	}
	pattern := "substring"
	if regex {
		pattern = "regex"
		s = text
	}
	if !matchCase {
		pattern += "-i"
	}
	if diffContents {
		return "diff_contains(" + pattern + ":" + quoteLogLiteral(s) + ")"
	}
	q := "description(" + pattern + ":" + quoteLogLiteral(s) + ")"
	if !regex {
		// 与裸符号不同，*_id() 会将未知 ID 解析为空集。
		switch {
		case logCommitPrefix.MatchString(s):
			q += " | commit_id(" + quoteLogLiteral(strings.ToLower(s)) + ")"
		case logChangePrefix.MatchString(s):
			q += " | change_id(" + quoteLogLiteral(strings.ToLower(s)) + ")"
		}
	}
	return q
}

// IsLogRevset 判断输入文本是否具备可识别的 JJ revset 语法。
func IsLogRevset(text string) bool {
	s := strings.TrimSpace(text)
	if strings.HasPrefix(s, "revset:") {
		return true
	}
	// 将完整的函数调用归约为占位符符号。这样可识别 tags()..@ 等组合，
	// 同时将 "fix(ui): description" 保留为纯文本。
	var reduced strings.Builder
	for {
		loc := logFunction.FindStringIndex(s)
		if loc == nil {
			break
		}
		reduced.WriteString(s[:loc[0]])
		depth := 1
		var quote byte
		end := loc[1]
		for ; end < len(s) && depth > 0; end++ {
			ch := s[end]
			if quote != 0 {
				if ch == '\\' && quote == '"' && end+1 < len(s) {
					end++
				} else if ch == quote {
					quote = 0
				}
				continue
			}
			switch ch {
			case '\'', '"':
				quote = ch
			case '(':
				depth++
			case ')':
				depth--
			}
		}
		if depth != 0 {
			return false
		}
		reduced.WriteByte('@')
		s = s[end:]
	}
	reduced.WriteString(s)
	s = reduced.String()
	return logTraversal.MatchString(s) || logUnary.MatchString(s) || logSetExpr.MatchString(s)
}

// quoteLogLiteral 使用 JJ 支持的字面量转义（JJ 不支持 Go 的 \u、\a 或 \v 转义）。
func quoteLogLiteral(s string) string {
	const hex = "0123456789abcdef"
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c < 0x20 || c == 0x7f:
			b.WriteString(`\x`)
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}
