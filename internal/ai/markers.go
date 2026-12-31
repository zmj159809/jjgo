package ai

import (
	"encoding/json"
	"regexp"
	"strings"
)

var (
	privateKeyBeginRe = regexp.MustCompile(`(?i)-----BEGIN\s+(?:[A-Z0-9][A-Z0-9 _-]*\s+)?PRIVATE\s+KEY(?:\s+BLOCK)?-----`)
	privateKeyEndRe   = regexp.MustCompile(`(?i)-----END\s+(?:[A-Z0-9][A-Z0-9 _-]*\s+)?PRIVATE\s+KEY(?:\s+BLOCK)?-----`)
	puttyKeyHeaderRe  = regexp.MustCompile(`(?i)^PuTTY-User-Key-File-[23]:`)
)

// StripSingleDiffPrefix strips at most one leading unified-diff line prefix
// ('+', '-', or ' ') and returns the prefix byte (0 if none) and remaining text.
func StripSingleDiffPrefix(line string) (byte, string) {
	if len(line) == 0 {
		return 0, ""
	}
	switch line[0] {
	case '+', '-', ' ':
		return line[0], line[1:]
	default:
		return 0, line
	}
}

// PrivateKeyMarkerKind inspects a single line (optionally with a single diff
// prefix) and returns the normalized marker kind plus whether it marks the
// beginning or end of a private-key block.
func PrivateKeyMarkerKind(line string) (kind string, isBegin, isEnd bool) {
	trimmed := strings.TrimRight(line, "\r\n")
	if m := matchPrivateKeyLine(trimmed); m != "" {
		return m, isBeginKind(m), !isBeginKind(m)
	}
	if _, rest := StripSingleDiffPrefix(trimmed); rest != trimmed {
		if m := matchPrivateKeyLine(rest); m != "" {
			return m, isBeginKind(m), !isBeginKind(m)
		}
	}
	return "", false, false
}

func matchPrivateKeyLine(line string) string {
	s := strings.TrimSpace(line)
	if s == "" {
		return ""
	}
	if m := privateKeyBeginRe.FindString(s); m != "" {
		return strings.ToUpper(strings.Join(strings.Fields(m), " "))
	}
	if m := privateKeyEndRe.FindString(s); m != "" {
		return strings.ToUpper(strings.Join(strings.Fields(m), " "))
	}
	if puttyKeyHeaderRe.MatchString(s) {
		return "PUTTY-USER-KEY-FILE"
	}
	return ""
}

func isBeginKind(kind string) bool {
	return strings.HasPrefix(kind, "-----BEGIN ") || kind == "PUTTY-USER-KEY-FILE"
}

// IsPrivateKeyBegin reports whether line contains a private-key block header
// (with or without a single diff prefix).
func IsPrivateKeyBegin(line string) bool {
	_, isBegin, _ := PrivateKeyMarkerKind(line)
	return isBegin
}

// IsPrivateKeyEnd reports whether line contains a private-key block footer
// (with or without a single diff prefix).
func IsPrivateKeyEnd(line string) bool {
	_, _, isEnd := PrivateKeyMarkerKind(line)
	return isEnd
}

// IsPrivateKeyHeader reports whether line is a recognized private-key start or
// end boundary marker.
func IsPrivateKeyHeader(line string) bool {
	kind, _, _ := PrivateKeyMarkerKind(line)
	return kind != ""
}

// ContainsPrivateKeyMarker reports whether text contains any private-key begin,
// end, or PuTTY key header marker anywhere in text.
func ContainsPrivateKeyMarker(text string) bool {
	if text == "" {
		return false
	}
	if privateKeyBeginRe.MatchString(text) || privateKeyEndRe.MatchString(text) {
		return true
	}
	for _, line := range strings.Split(text, "\n") {
		if IsPrivateKeyHeader(line) {
			return true
		}
	}
	return false
}

// ContainsAPIKey reports whether text contains apiKey in raw form or JSON-escaped
// form. An empty apiKey always returns false.
func ContainsAPIKey(text, apiKey string) bool {
	if text == "" || apiKey == "" {
		return false
	}
	if strings.Contains(text, apiKey) {
		return true
	}
	if trimmed := strings.TrimSpace(apiKey); trimmed != "" && trimmed != apiKey && strings.Contains(text, trimmed) {
		return true
	}
	encoded, err := json.Marshal(apiKey)
	if err == nil && len(encoded) >= 2 {
		inner := string(encoded[1 : len(encoded)-1])
		if inner != "" && inner != apiKey && strings.Contains(text, inner) {
			return true
		}
	}
	return false
}
