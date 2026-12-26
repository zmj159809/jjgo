package uiapp

import (
	"regexp"
	"strings"
)

// Only infer revsets with recognizable syntax. In particular, bare bookmark
// names and Conventional Commit subjects like "fix(ui): title" are text.
// JJ itself parses revsets; revset: is the escape hatch for unusual aliases.
const logSymbol = `[a-zA-Z0-9_@./-]+`

var (
	logFunction     = regexp.MustCompile(`[a-zA-Z_][a-zA-Z0-9_]*\(`)
	logTraversal    = regexp.MustCompile(`^(?:` + logSymbol + `)?(?:::|\.\.)(?:` + logSymbol + `)?[+-]*$`)
	logUnary        = regexp.MustCompile(`^(?:` + logSymbol + `[+-]+|~` + logSymbol + `|[a-zA-Z0-9_./-]*@|[k-z]+/[0-9]+)$`)
	logSetExpr      = regexp.MustCompile(`^` + logSymbol + `(?:\s*[|&~]\s*` + logSymbol + `)+$`)
	logCommitPrefix = regexp.MustCompile(`^[0-9a-fA-F]{1,64}$`)
	logChangePrefix = regexp.MustCompile(`^[k-zK-Z]{1,32}$`)
)

func isLogRevset(text string) bool {
	s := strings.TrimSpace(text)
	if strings.HasPrefix(s, "revset:") {
		return true
	}
	// Reduce complete function calls to a placeholder symbol. This recognizes
	// combinations such as tags()..@ while leaving "fix(ui): description" as text.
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

// logSearchRevset returns a single -r argument. Never interpolate this value
// into a shell command. Regex mode uses JJ's regex engine, not Go's.
func logSearchRevset(text string, regex, matchCase bool) string {
	return logSearchRevsetWithScope(text, regex, matchCase, false)
}

func logSearchRevsetWithScope(text string, regex, matchCase, diffContents bool) string {
	s := strings.TrimSpace(text)
	if s == "" {
		return ""
	}
	if !regex && ((!diffContents && isLogRevset(s)) || strings.HasPrefix(s, "revset:")) {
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
		// Unlike a bare symbol, *_id() resolves an unknown ID to the empty set.
		switch {
		case logCommitPrefix.MatchString(s):
			q += " | commit_id(" + quoteLogLiteral(strings.ToLower(s)) + ")"
		case logChangePrefix.MatchString(s):
			q += " | change_id(" + quoteLogLiteral(strings.ToLower(s)) + ")"
		}
	}
	return q
}

// JJ accepts UTF-8 and byte escapes, but not Go's \\u, \\a or \\v escapes.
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
