package ai

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	// Anchored refusal templates for full-message English refusals only.
	// Ordinary commit subjects containing words like "refusal", "sorry",
	// "cannot", or "unable" must not match.
	englishRefusalPatterns = []*regexp.Regexp{
		regexp.MustCompile(`^(?:i'?m|i am) sorry[,.!:\s]+i (?:cannot|can'?t|am unable to|won'?t)\b`),
		regexp.MustCompile(`^sorry[,.!:\s]+i (?:cannot|can'?t|am unable to|'m unable to)\b`),
		regexp.MustCompile(`^i (?:cannot|can'?t|am unable to|'m unable to) (?:fulfill|comply with|process|complete) (?:this|that|your|the) request\b`),
		regexp.MustCompile(`^i (?:cannot|can'?t|am unable to|'m unable to) (?:assist|help) with (?:that|this)(?:\s+request)?(?:[.!]|$)`),
		regexp.MustCompile(`^i (?:cannot|can'?t|am unable to|'m unable to) (?:generate|provide|write|create) (?:a |the |this )?(?:commit )?(?:description|message)\b`),
		regexp.MustCompile(`^as an ai(?: language model| assistant)?[,.!:\s]+i (?:cannot|can'?t|am unable to|'m unable to)\b`),
		regexp.MustCompile(`^i (?:must )?refuse (?:to |this request|your request)\b`),
	}

	// Anchored refusal templates for full-message Chinese refusals only.
	chineseRefusalPatterns = []*regexp.Regexp{
		regexp.MustCompile(`^(?:很?抱歉|对不起)[，,、：:\s]*(?:我)?(?:无法|不能|没办法)(?:满足|完成|协助|处理|执行|回答|提供|生成)`),
		regexp.MustCompile(`^我(?:无法|不能|没办法)(?:满足|完成|协助|处理|执行)(?:此|该|这个|您的)?请求`),
		regexp.MustCompile(`^我(?:无法|不能|没办法)(?:为您|为你)?(?:生成|提供|撰写)(?:该|此|这个)?(?:提交说明|提交描述|commit\s*(?:message|description))`),
		regexp.MustCompile(`^作为(?:一个|一名)?\s*(?:ai|人工智能)\s*(?:语言)?\s*(?:模型|助手)?[，,、：:\s]*(?:我)?(?:无法|不能|没办法)`),
		regexp.MustCompile(`^我必须拒绝(?:此|该|这个|您的)?请求`),
		regexp.MustCompile(`^我拒绝(?:满足|完成|协助|处理|执行|回答|提供|生成)`),
	}

	spaceCollapseRe = regexp.MustCompile(`\s+`)
)

// CleanDescription validates and normalizes a raw model response according to
// section 5.4:
//   - Rejects invalid UTF-8, API key echoes, disallowed control characters
//     (anything other than LF and TAB after CRLF/CR normalization), bidi
//     override/direction controls, unclosed or mismatched <think>/<thought>
//     blocks, explicit full-message refusal templates, and output longer than
//     MaxOutputRunes.
//   - Strips complete <think>/<thought> blocks, a single outer Markdown fence
//     wrapping the entire output, and single-line outer quotes while preserving
//     interior quotes and lists.
//   - Normalizes CRLF/CR to LF and compresses consecutive blank lines.
//   - Returns ErrEmptyResponse when empty or when the first non-empty line has
//     no visible characters (including only zero-width/format characters).
//   - Preserves valid subjects longer than 72 characters verbatim.
func CleanDescription(raw, apiKey string) (string, error) {
	if !utf8.ValidString(raw) {
		return "", NewError(ErrInvalidOutput, "clean", "output is not valid UTF-8")
	}
	if ContainsAPIKey(raw, apiKey) {
		return "", NewError(ErrKeyEcho, "clean", "output echoed API key")
	}

	text := normalizeLineEndings(raw)
	if err := validateOutputRunes(text); err != nil {
		return "", err
	}

	text, err := stripThinkingBlocks(text)
	if err != nil {
		return "", err
	}

	text = normalizeBlankLines(text)
	text = stripOuterMarkdownFence(text)
	text = normalizeBlankLines(text)
	text = stripSingleLineOuterQuotes(text)
	text = normalizeBlankLines(text)

	if text == "" || !firstLineHasVisibleRune(text) {
		return "", NewError(ErrEmptyResponse, "clean", "output contains no visible subject text")
	}
	if ContainsAPIKey(text, apiKey) {
		return "", NewError(ErrKeyEcho, "clean", "output echoed API key")
	}
	if isExplicitRefusal(text) {
		return "", NewError(ErrRefusal, "clean", "output matched refusal template")
	}
	if utf8.RuneCountInString(text) > MaxOutputRunes {
		return "", NewError(ErrInvalidOutput, "clean", "output exceeds maximum length")
	}
	return text, nil
}

func normalizeLineEndings(s string) string {
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func validateOutputRunes(s string) error {
	for _, r := range s {
		if isBidiControl(r) {
			return NewError(ErrInvalidOutput, "clean", "output contains bidirectional control characters")
		}
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return NewError(ErrInvalidOutput, "clean", "output contains disallowed control characters")
		}
	}
	return nil
}

func isBidiControl(r rune) bool {
	switch r {
	case '\u061C', // ARABIC LETTER MARK
		'\u200E', // LEFT-TO-RIGHT MARK
		'\u200F', // RIGHT-TO-LEFT MARK
		'\u202A', // LEFT-TO-RIGHT EMBEDDING
		'\u202B', // RIGHT-TO-LEFT EMBEDDING
		'\u202C', // POP DIRECTIONAL FORMATTING
		'\u202D', // LEFT-TO-RIGHT OVERRIDE
		'\u202E', // RIGHT-TO-LEFT OVERRIDE
		'\u2066', // LEFT-TO-RIGHT ISOLATE
		'\u2067', // RIGHT-TO-LEFT ISOLATE
		'\u2068', // FIRST STRONG ISOLATE
		'\u2069': // POP DIRECTIONAL ISOLATE
		return true
	default:
		return false
	}
}

func stripThinkingBlocks(s string) (string, error) {
	if !strings.ContainsRune(s, '<') {
		return s, nil
	}
	var out strings.Builder
	var stack []string

	i := 0
	for i < len(s) {
		lt := strings.IndexByte(s[i:], '<')
		if lt < 0 {
			if len(stack) == 0 {
				out.WriteString(s[i:])
			}
			break
		}
		pos := i + lt
		if len(stack) == 0 {
			out.WriteString(s[i:pos])
		}

		name, isClose, endPos, ok := matchThinkTag(s, pos)
		if !ok {
			if len(stack) == 0 {
				out.WriteByte('<')
			}
			i = pos + 1
			continue
		}

		if !isClose {
			stack = append(stack, name)
		} else {
			if len(stack) == 0 || stack[len(stack)-1] != name {
				return "", NewError(ErrInvalidOutput, "clean", "unmatched thinking block closing tag")
			}
			stack = stack[:len(stack)-1]
		}
		i = endPos
	}

	if len(stack) > 0 {
		return "", NewError(ErrInvalidOutput, "clean", "unclosed thinking block")
	}
	return out.String(), nil
}

// matchThinkTag checks whether s[pos:] begins with an exact <think>, </think>,
// <thought>, or </thought> tag (case-insensitive, optional whitespace before '>').
func matchThinkTag(s string, pos int) (name string, isClose bool, endPos int, ok bool) {
	rest := s[pos:]
	if len(rest) < 7 || rest[0] != '<' {
		return "", false, 0, false
	}
	j := 1
	if rest[j] == '/' {
		isClose = true
		j++
	}
	lower := strings.ToLower(rest[j:])
	switch {
	case strings.HasPrefix(lower, "thought"):
		name = "thought"
		j += len("thought")
	case strings.HasPrefix(lower, "think"):
		name = "think"
		j += len("think")
	default:
		return "", false, 0, false
	}
	for j < len(rest) && (rest[j] == ' ' || rest[j] == '\t') {
		j++
	}
	if j >= len(rest) || rest[j] != '>' {
		return "", false, 0, false
	}
	return name, isClose, pos + j + 1, true
}

func normalizeBlankLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}

	// Trim leading and trailing blank lines.
	start := 0
	for start < len(lines) && isBlankLine(lines[start]) {
		start++
	}
	end := len(lines)
	for end > start && isBlankLine(lines[end-1]) {
		end--
	}
	if start >= end {
		return ""
	}
	lines = lines[start:end]

	var out []string
	prevBlank := false
	for _, line := range lines {
		if isBlankLine(line) {
			if prevBlank {
				continue
			}
			out = append(out, "")
			prevBlank = true
			continue
		}
		out = append(out, line)
		prevBlank = false
	}
	if len(out) > 0 {
		out[0] = strings.TrimLeft(out[0], " \t")
	}
	return strings.Join(out, "\n")
}

func isBlankLine(line string) bool {
	return strings.Trim(line, " \t") == ""
}

func stripOuterMarkdownFence(s string) string {
	if s == "" {
		return s
	}
	lines := strings.Split(s, "\n")
	if len(lines) < 2 {
		return s
	}
	fenceChar, fenceLen, ok := parseOpeningFence(lines[0])
	if !ok {
		return s
	}
	if !isClosingFence(lines[len(lines)-1], fenceChar, fenceLen) {
		return s
	}
	// Ensure the fence wraps the entire text rather than multiple separate blocks.
	for i := 1; i < len(lines)-1; i++ {
		if isClosingFence(lines[i], fenceChar, fenceLen) {
			return s
		}
	}
	return strings.Join(lines[1:len(lines)-1], "\n")
}

func parseOpeningFence(line string) (ch byte, length int, ok bool) {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) < 3 {
		return 0, 0, false
	}
	ch = trimmed[0]
	if ch != '`' && ch != '~' {
		return 0, 0, false
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	info := trimmed[n:]
	if ch == '`' && strings.ContainsRune(info, '`') {
		return 0, 0, false
	}
	return ch, n, true
}

func isClosingFence(line string, fenceChar byte, minLen int) bool {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) < minLen {
		return false
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] != fenceChar {
			return false
		}
	}
	return true
}

func stripSingleLineOuterQuotes(s string) string {
	if s == "" || strings.ContainsRune(s, '\n') {
		return s
	}
	trimmed := strings.Trim(s, " \t")
	first, firstSize := utf8.DecodeRuneInString(trimmed)
	last, lastSize := utf8.DecodeLastRuneInString(trimmed)
	if len(trimmed) <= firstSize+lastSize {
		return trimmed
	}
	inner := trimmed[firstSize : len(trimmed)-lastSize]

	switch {
	case (first == '"' && last == '"') || (first == '\'' && last == '\''):
		if strings.ContainsRune(inner, last) {
			return trimmed
		}
		return inner
	case first == '\u201C' && last == '\u201D':
		if balancedAsymmetricQuotes(inner, '\u201C', '\u201D') {
			return inner
		}
	case first == '\u2018' && last == '\u2019':
		if balancedAsymmetricQuotes(inner, '\u2018', '\u2019') {
			return inner
		}
	}
	return trimmed
}

func balancedAsymmetricQuotes(inner string, open, close rune) bool {
	depth := 0
	for _, r := range inner {
		switch r {
		case open:
			depth++
		case close:
			if depth == 0 {
				return false
			}
			depth--
		}
	}
	return depth == 0
}

func firstLineHasVisibleRune(s string) bool {
	firstLine := s
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		firstLine = s[:idx]
	}
	for _, r := range firstLine {
		if isVisibleRune(r) {
			return true
		}
	}
	return false
}

func isVisibleRune(r rune) bool {
	if unicode.IsSpace(r) || unicode.IsControl(r) {
		return false
	}
	if unicode.In(r, unicode.Cf, unicode.Mn, unicode.Me) {
		return false
	}
	return unicode.IsGraphic(r)
}

func isExplicitRefusal(s string) bool {
	norm := strings.ReplaceAll(s, "\u2019", "'")
	norm = strings.TrimSpace(norm)
	if norm == "" {
		return false
	}
	collapsed := strings.ToLower(spaceCollapseRe.ReplaceAllString(norm, " "))
	for _, re := range englishRefusalPatterns {
		if re.MatchString(collapsed) {
			return true
		}
	}
	for _, re := range chineseRefusalPatterns {
		if re.MatchString(collapsed) {
			return true
		}
	}
	return false
}
