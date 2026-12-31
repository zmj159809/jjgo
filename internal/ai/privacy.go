package ai

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	// Common high-confidence token patterns replaced when RedactSecrets is enabled.
	secretTokenPatterns = []*regexp.Regexp{
		regexp.MustCompile(`\b(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9_]{20,}\b`),
		regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}\b`),
		regexp.MustCompile(`\bsk-(?:proj-|ant-|svcacct-|or-v1-)?[A-Za-z0-9_-]{16,}\b`),
		regexp.MustCompile(`\b(?:sk|rk)_(?:live|test)_[A-Za-z0-9]{16,}\b`),
		regexp.MustCompile(`\b(?:AKIA|ASIA|AROA|AIDA)[0-9A-Z]{16}\b`),
		regexp.MustCompile(`\bxox[baprs]-[A-Za-z0-9-]{10,}\b`),
		regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`),
		regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{20,}\b`),
		regexp.MustCompile(`\bhf_[A-Za-z0-9]{20,}\b`),
		regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b`),
	}

	authHeaderRe = regexp.MustCompile(`(?i)(\bAuthorization\s*:\s*(?:Bearer|Basic|Token)\s+)([^\s"'\x60,;]+)`)
	bearerRe     = regexp.MustCompile(`(?i)(\bBearer\s+)([A-Za-z0-9._~+/-]{20,}=*)`)
	urlCredsRe   = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://[^/\s:@]+:)([^/\s@]+)(@)`)

	// Credential assignments in code, config, env, YAML, or JSON.
	credentialAssignRe = regexp.MustCompile(`(?i)((?:^|[^A-Za-z0-9_])(?:api[_-]?key|secret[_-]?key|access[_-]?token|auth[_-]?token|refresh[_-]?token|private[_-]?key|client[_-]?secret|session[_-]?secret|aws_secret_access_key|database_url|password|passwd|pwd|secret|token)["']?\s*(:=|=|:)\s*)("[^"\r\n]{4,}"|'[^'\r\n]{4,}'|[^\s"',;\x60)}\]]{4,})`)

	hunkHeaderRe = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

	puttyMacRe        = regexp.MustCompile(`(?i)^Private-MAC:`)
	suspiciousMetaRe  = regexp.MustCompile(`(?i)^(?:Proc-Type:\s*4,\s*ENCRYPTED|DEK-Info:|Private-Lines:|Private-MAC:|PuTTY-User-Key-File-[23]:)`)
	opensshKeyMagicRe = regexp.MustCompile(`(?i)(?:b3BlbnNzaC1rZXktdjE|openssh-key-v1)`)

	nonSecretKeywords = map[string]struct{}{
		"string": {}, "bytes": {}, "bool": {}, "boolean": {}, "int": {}, "int64": {},
		"error": {}, "nil": {}, "null": {}, "true": {}, "false": {}, "none": {},
		"undefined": {}, "any": {}, "object": {}, "interface": {}, "empty": {},
		"example": {}, "changeme": {}, "placeholder": {}, "dummy": {}, "test": {},
		"redacted": {}, "disabled": {}, "required": {}, "optional": {},
	}
)

// RedactText replaces recognized API tokens, Authorization headers, URL
// credentials, and credential assignments with RedactedSecretMarker.
// It returns the sanitized text and the number of distinct replacements made.
func RedactText(text string) (string, int) {
	if text == "" {
		return "", 0
	}
	count := 0
	out := text

	for _, re := range secretTokenPatterns {
		out = re.ReplaceAllStringFunc(out, func(m string) string {
			if m == RedactedSecretMarker {
				return m
			}
			count++
			return RedactedSecretMarker
		})
	}

	out = replaceSubmatchGroup(authHeaderRe, out, 2, &count)
	out = replaceSubmatchGroup(bearerRe, out, 2, &count)
	out = replaceSubmatchGroup(urlCredsRe, out, 2, &count)

	matches := credentialAssignRe.FindAllStringSubmatchIndex(out, -1)
	if len(matches) > 0 {
		var b strings.Builder
		b.Grow(len(out))
		last := 0
		for _, idx := range matches {
			prefixStart, prefixEnd := idx[2], idx[3]
			opStart, opEnd := idx[4], idx[5]
			valStart, valEnd := idx[6], idx[7]
			val := out[valStart:valEnd]
			op := out[opStart:opEnd]

			// Skip comparisons (==, !=, <=, >=) and unquoted Go short declarations (:=).
			if op == ":=" {
				isQuoted := len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\''))
				if !isQuoted {
					continue
				}
			}
			if op == "=" {
				if opStart > 0 && (out[opStart-1] == '=' || out[opStart-1] == '!' || out[opStart-1] == '<' || out[opStart-1] == '>') {
					continue
				}
				if strings.HasPrefix(out[opEnd:], "=") {
					continue
				}
			}

			replacement, ok := redactAssignmentValue(val)
			if !ok {
				continue
			}
			b.WriteString(out[last:prefixStart])
			b.WriteString(out[prefixStart:prefixEnd])
			b.WriteString(replacement)
			last = valEnd
			count++
		}
		b.WriteString(out[last:])
		out = b.String()
	}

	return out, count
}

func replaceSubmatchGroup(re *regexp.Regexp, s string, group int, count *int) string {
	matches := re.FindAllStringSubmatchIndex(s, -1)
	if len(matches) == 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	last := 0
	for _, idx := range matches {
		gStart, gEnd := idx[2*group], idx[2*group+1]
		if gStart < 0 || gEnd < 0 {
			continue
		}
		val := s[gStart:gEnd]
		if val == RedactedSecretMarker || strings.Contains(val, RedactedSecretMarker) {
			continue
		}
		b.WriteString(s[last:gStart])
		b.WriteString(RedactedSecretMarker)
		last = gEnd
		*count++
	}
	b.WriteString(s[last:])
	return b.String()
}

func redactAssignmentValue(val string) (string, bool) {
	if strings.Contains(val, RedactedSecretMarker) {
		return "", false
	}
	if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
		quote := val[:1]
		inner := val[1 : len(val)-1]
		if strings.TrimSpace(inner) == "" || len(inner) < 4 {
			return "", false
		}
		if isEnvVarRef(inner) || isPlaceholderValue(inner) {
			return "", false
		}
		return quote + RedactedSecretMarker + quote, true
	}
	if isEnvVarRef(val) || isPlaceholderValue(val) {
		return "", false
	}
	lower := strings.ToLower(val)
	if _, ok := nonSecretKeywords[lower]; ok {
		return "", false
	}
	// Skip obvious code expressions / member references.
	if strings.ContainsAny(val, "()[]") {
		return "", false
	}
	if strings.Contains(val, ".") && !strings.ContainsAny(val, "/+@") {
		return "", false
	}
	hasDigitOrSym := false
	for _, r := range val {
		if (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '/' || r == '+' {
			hasDigitOrSym = true
			break
		}
	}
	if !hasDigitOrSym && len(val) < 8 {
		return "", false
	}
	return RedactedSecretMarker, true
}

func isEnvVarRef(s string) bool {
	if strings.HasPrefix(s, "$") || strings.HasPrefix(s, "{{") || strings.HasPrefix(s, "<") && strings.HasSuffix(s, ">") {
		return true
	}
	return false
}

func isPlaceholderValue(s string) bool {
	lower := strings.ToLower(strings.TrimSpace(s))
	if _, ok := nonSecretKeywords[lower]; ok {
		return true
	}
	if strings.HasPrefix(lower, "your_") || strings.HasPrefix(lower, "your-") {
		return true
	}
	allSame := len(lower) > 0
	for i := 1; i < len(lower); i++ {
		if lower[i] != lower[0] {
			allSame = false
			break
		}
	}
	if allSame && (lower[0] == 'x' || lower[0] == '*' || lower[0] == '.') {
		return true
	}
	return false
}

// IsSafeDisplayPath verifies that a path can be safely displayed in the summary
// and prompt headers without leaking secrets, private-key markers, or API keys.
func IsSafeDisplayPath(p string, currentAPIKey string, redactSecrets bool) bool {
	if p == "" {
		return true
	}
	if !utf8.ValidString(p) {
		return false
	}
	if IsSensitivePath(p) {
		return false
	}
	if ContainsAPIKey(p, currentAPIKey) {
		return false
	}
	if ContainsPrivateKeyMarker(p) {
		return false
	}
	if redactSecrets {
		if _, n := RedactText(p); n > 0 {
			return false
		}
	}
	return true
}

// ValidatePreparedContent performs the final privacy gate over prepared System
// and User prompt text before preview display or HTTP transmission.
func ValidatePreparedContent(system, user, currentAPIKey string) error {
	if ContainsAPIKey(system, currentAPIKey) || ContainsAPIKey(user, currentAPIKey) {
		return NewError(ErrPrivacyBlocked, "privacy", "current API key detected in prepared prompt")
	}
	if ContainsPrivateKeyMarker(system) || ContainsPrivateKeyMarker(user) {
		return NewError(ErrPrivacyBlocked, "privacy", "private key marker detected in prepared prompt")
	}
	return nil
}

// privateKeyInterval represents a closed 1-based line interval [start, end]
// belonging to a verified private-key block inside a source file.
type privateKeyInterval struct {
	start int
	end   int
}

type sourceKeyMap struct {
	lines     []string
	intervals []privateKeyInterval
	ambiguous bool
	binary    bool
}

func (m sourceKeyMap) isInKey(lineNum int) bool {
	if lineNum <= 0 {
		return false
	}
	for _, iv := range m.intervals {
		if lineNum >= iv.start && lineNum <= iv.end {
			return true
		}
	}
	return false
}

func (m sourceKeyMap) matchesLine(lineNum int, content string) bool {
	if lineNum < 1 || lineNum > len(m.lines) {
		return false
	}
	return normalizeCompareLine(m.lines[lineNum-1]) == normalizeCompareLine(content)
}

func normalizeCompareLine(s string) string {
	return strings.TrimRight(s, "\r\n")
}

func scanSourcePrivateKeyIntervals(data []byte) sourceKeyMap {
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return sourceKeyMap{binary: true, ambiguous: true}
	}
	text := string(data)
	rawLines := strings.Split(text, "\n")
	// Standard trailing newline does not add an extra logical line.
	if len(rawLines) > 0 && rawLines[len(rawLines)-1] == "" {
		rawLines = rawLines[:len(rawLines)-1]
	}

	m := sourceKeyMap{lines: rawLines}
	inPEM := false
	pemStart := 0
	pemKeyType := ""
	inPuTTY := false
	puttyStart := 0

	for i, raw := range rawLines {
		lineNum := i + 1
		line := strings.TrimRight(raw, "\r")

		if inPuTTY {
			if puttyMacRe.MatchString(strings.TrimSpace(line)) {
				m.intervals = append(m.intervals, privateKeyInterval{start: puttyStart, end: lineNum})
				inPuTTY = false
				puttyStart = 0
			}
			continue
		}

		beginLoc := privateKeyBeginRe.FindStringIndex(line)
		endLoc := privateKeyEndRe.FindStringIndex(line)

		if beginLoc != nil && endLoc != nil {
			bKind := normalizedKeyType(line[beginLoc[0]:beginLoc[1]])
			eKind := normalizedKeyType(line[endLoc[0]:endLoc[1]])
			if !inPEM && beginLoc[0] < endLoc[0] && bKind == eKind {
				m.intervals = append(m.intervals, privateKeyInterval{start: lineNum, end: lineNum})
				continue
			}
			m.ambiguous = true
			return m
		}

		if beginLoc != nil {
			if inPEM {
				m.ambiguous = true
				return m
			}
			inPEM = true
			pemStart = lineNum
			pemKeyType = normalizedKeyType(line[beginLoc[0]:beginLoc[1]])
			continue
		}

		if endLoc != nil {
			if !inPEM {
				m.ambiguous = true
				return m
			}
			eKind := normalizedKeyType(line[endLoc[0]:endLoc[1]])
			if eKind != pemKeyType {
				m.ambiguous = true
				return m
			}
			m.intervals = append(m.intervals, privateKeyInterval{start: pemStart, end: lineNum})
			inPEM = false
			pemStart = 0
			pemKeyType = ""
			continue
		}

		trimmed := strings.TrimSpace(line)
		if puttyKeyHeaderRe.MatchString(trimmed) {
			if inPEM {
				m.ambiguous = true
				return m
			}
			inPuTTY = true
			puttyStart = lineNum
			continue
		}
		if puttyMacRe.MatchString(trimmed) {
			m.ambiguous = true
			return m
		}
	}

	if inPEM || inPuTTY {
		m.ambiguous = true
	}
	return m
}

func normalizedKeyType(marker string) string {
	s := strings.ToUpper(strings.Join(strings.Fields(marker), " "))
	s = strings.TrimPrefix(s, "-----BEGIN ")
	s = strings.TrimPrefix(s, "-----END ")
	s = strings.TrimSuffix(s, "-----")
	return strings.TrimSpace(s)
}

func isSuspiciousKeyFragment(line string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return false
	}
	if IsPrivateKeyHeader(trimmed) {
		return true
	}
	if suspiciousMetaRe.MatchString(trimmed) {
		return true
	}
	if opensshKeyMagicRe.MatchString(trimmed) {
		return true
	}
	if strings.Contains(trimmed, "://") {
		return false
	}
	// Long single-token base64 line resembling a PEM/OpenSSH private key body.
	if len(trimmed) >= 40 && !strings.ContainsAny(trimmed, " \t_-") {
		hasUpper, hasLower, hasDigit := false, false, false
		allB64 := true
		for i := 0; i < len(trimmed); i++ {
			c := trimmed[i]
			switch {
			case c >= 'A' && c <= 'Z':
				hasUpper = true
			case c >= 'a' && c <= 'z':
				hasLower = true
			case c >= '0' && c <= '9':
				hasDigit = true
			case c == '+' || c == '/' || c == '=':
			default:
				allB64 = false
			}
			if !allB64 {
				break
			}
		}
		if allB64 && hasUpper && hasLower && hasDigit {
			return true
		}
	}
	return false
}

// sourceVerifier caches per-(file, side) source scans and enforces per-file and
// cumulative source reading budgets for a single Prepare invocation.
type sourceVerifier struct {
	reader    SourceReader
	usedBytes int64
	cache     map[sourceCacheKey]sourceFetchResult
}

type sourceCacheKey struct {
	path    string
	oldPath string
	side    FileSide
}

type sourceFetchResult struct {
	mapData sourceKeyMap
	err     error
	degrade bool
	binary  bool
	missing bool
}

func newSourceVerifier(reader SourceReader) *sourceVerifier {
	if reader == nil {
		return nil
	}
	return &sourceVerifier{
		reader: reader,
		cache:  make(map[sourceCacheKey]sourceFetchResult),
	}
}

func (v *sourceVerifier) get(ctx context.Context, file FileInput, side FileSide) sourceFetchResult {
	key := sourceCacheKey{path: file.Path, oldPath: file.OldPath, side: side}
	if cached, ok := v.cache[key]; ok {
		return cached
	}
	if v.usedBytes >= MaxSourceTotalBytes {
		res := sourceFetchResult{degrade: true}
		v.cache[key] = res
		return res
	}
	data, err := v.reader(ctx, file, side)
	if err != nil {
		res := sourceFetchResult{err: err, degrade: true}
		v.cache[key] = res
		return res
	}
	if data.BudgetExceeded || data.Truncated || data.BaselineAmbiguous {
		res := sourceFetchResult{degrade: true}
		v.cache[key] = res
		return res
	}
	if data.Missing {
		res := sourceFetchResult{missing: true}
		v.cache[key] = res
		return res
	}
	readBytes := int64(len(data.Data))
	if int64(data.SizeBytes) > readBytes {
		readBytes = int64(data.SizeBytes)
	}
	if readBytes > MaxSourceFileBytes || len(data.Data) > MaxSourceFileBytes {
		res := sourceFetchResult{degrade: true}
		v.cache[key] = res
		return res
	}
	if v.usedBytes+readBytes > MaxSourceTotalBytes {
		v.usedBytes = MaxSourceTotalBytes
		res := sourceFetchResult{degrade: true}
		v.cache[key] = res
		return res
	}
	v.usedBytes += readBytes

	scanned := scanSourcePrivateKeyIntervals(data.Data)
	// Ensure raw source bytes are never held in cache after interval scanning.
	res := sourceFetchResult{
		mapData: sourceKeyMap{
			lines:     scanned.lines,
			intervals: scanned.intervals,
			ambiguous: scanned.ambiguous,
			binary:    scanned.binary,
		},
		binary:  scanned.binary,
		degrade: scanned.ambiguous,
	}
	v.cache[key] = res
	return res
}

type sanitizedPatchResult struct {
	hunks                  []PatchHunk
	truncated              bool
	binary                 bool
	degraded               bool
	privateKeyLinesRemoved int
	redactedCount          int
}

func isBinaryPatchText(text string) bool {
	if strings.IndexByte(text, 0) >= 0 {
		return true
	}
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimRight(line, "\r")
		if trimmed == "GIT binary patch" {
			return true
		}
		if strings.HasPrefix(trimmed, "Binary files ") && strings.HasSuffix(trimmed, " differ") {
			return true
		}
	}
	return false
}

// dropTrailingIncompleteLine removes a final line fragment lacking a trailing
// newline when reading a truncated patch prefix.
func dropTrailingIncompleteLine(patch string) (string, bool) {
	if patch == "" || strings.HasSuffix(patch, "\n") {
		return patch, false
	}
	idx := strings.LastIndexByte(patch, '\n')
	if idx < 0 {
		return "", true
	}
	return patch[:idx+1], true
}

func parsePatchHunksFromText(patch string, truncated bool) ([]PatchHunk, bool, bool) {
	work := patch
	droppedTail := false
	if truncated {
		work, droppedTail = dropTrailingIncompleteLine(work)
	}
	if work == "" {
		return nil, droppedTail, false
	}

	var hunks []PatchHunk
	var cur *PatchHunk
	oldPos, newPos := 0, 0
	sawHeaderOrContent := false

	lines := strings.Split(work, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

lineLoop:
	for _, raw := range lines {
		line := strings.TrimRight(raw, "\r")
		if m := hunkHeaderRe.FindStringSubmatch(line); m != nil {
			oldStart, err1 := strconv.Atoi(m[1])
			oldLen := 1
			if m[2] != "" {
				oldLen, err1 = strconv.Atoi(m[2])
			}
			newStart, err2 := strconv.Atoi(m[3])
			newLen := 1
			if m[4] != "" {
				newLen, err2 = strconv.Atoi(m[4])
			}
			if err1 != nil || err2 != nil {
				return nil, droppedTail, false
			}
			if cur != nil {
				hunks = append(hunks, *cur)
			}
			cur = &PatchHunk{
				OldStart: oldStart,
				OldLines: oldLen,
				NewStart: newStart,
				NewLines: newLen,
			}
			oldPos = oldStart
			if oldLen == 0 {
				oldPos = 0
			}
			newPos = newStart
			if newLen == 0 {
				newPos = 0
			}
			sawHeaderOrContent = true
			continue
		}

		if cur == nil {
			if isDiffFileHeaderLine(line) {
				sawHeaderOrContent = true
				continue
			}
			if line == "" {
				continue
			}
			// Non-header content outside a hunk cannot be safely line-verified.
			return nil, droppedTail, false
		}

		if strings.HasPrefix(line, `\`) {
			// "\ No newline at end of file" metadata marker.
			cur.Lines = append(cur.Lines, PatchLine{Text: line})
			continue
		}

		prefix, _ := StripSingleDiffPrefix(line)
		switch prefix {
		case ' ':
			cur.Lines = append(cur.Lines, PatchLine{Text: line, OldLine: oldPos, NewLine: newPos})
			oldPos++
			newPos++
		case '-':
			cur.Lines = append(cur.Lines, PatchLine{Text: line, OldLine: oldPos})
			oldPos++
		case '+':
			cur.Lines = append(cur.Lines, PatchLine{Text: line, NewLine: newPos})
			newPos++
		default:
			if isDiffFileHeaderLine(line) {
				// Start of another file header (shouldn't happen for single-file patch).
				return nil, droppedTail, false
			}
			if truncated {
				droppedTail = true
				break lineLoop
			}
			return nil, droppedTail, false
		}
	}
	if cur != nil {
		hunks = append(hunks, *cur)
	}
	if !sawHeaderOrContent {
		return nil, droppedTail, false
	}
	return hunks, droppedTail, true
}

func isDiffFileHeaderLine(line string) bool {
	for _, prefix := range []string{
		"diff --git ", "diff --jj ", "index ", "old mode ", "new mode ",
		"deleted file mode ", "new file mode ", "similarity index ",
		"dissimilarity index ", "rename from ", "rename to ",
		"copy from ", "copy to ", "--- ", "+++ ",
	} {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}

func checkPatchHeaders(patch string, currentAPIKey string, redactSecrets bool) (safe bool) {
	for _, raw := range strings.Split(patch, "\n") {
		line := strings.TrimRight(raw, "\r")
		if hunkHeaderRe.MatchString(line) {
			// Check hunk section trailer (text after closing "@@") for secrets/markers.
			if idx := strings.Index(line[3:], "@@"); idx >= 0 {
				trailer := line[3+idx+2:]
				if ContainsAPIKey(trailer, currentAPIKey) || ContainsPrivateKeyMarker(trailer) {
					return false
				}
			}
			continue
		}
		if !isDiffFileHeaderLine(line) {
			continue
		}
		if ContainsAPIKey(line, currentAPIKey) || ContainsPrivateKeyMarker(line) {
			return false
		}
		if strings.HasPrefix(line, "rename from ") {
			p := strings.TrimSpace(strings.TrimPrefix(line, "rename from "))
			if !IsSafeDisplayPath(p, currentAPIKey, redactSecrets) {
				return false
			}
		} else if strings.HasPrefix(line, "rename to ") {
			p := strings.TrimSpace(strings.TrimPrefix(line, "rename to "))
			if !IsSafeDisplayPath(p, currentAPIKey, redactSecrets) {
				return false
			}
		} else if strings.HasPrefix(line, "copy from ") {
			p := strings.TrimSpace(strings.TrimPrefix(line, "copy from "))
			if !IsSafeDisplayPath(p, currentAPIKey, redactSecrets) {
				return false
			}
		} else if strings.HasPrefix(line, "copy to ") {
			p := strings.TrimSpace(strings.TrimPrefix(line, "copy to "))
			if !IsSafeDisplayPath(p, currentAPIKey, redactSecrets) {
				return false
			}
		}
	}
	return true
}

func sanitizePatch(
	ctx context.Context,
	file FileInput,
	patch PatchData,
	verifier *sourceVerifier,
	redactSecrets bool,
	currentAPIKey string,
) (sanitizedPatchResult, error) {
	res := sanitizedPatchResult{truncated: patch.Truncated}
	if patch.Binary || isBinaryPatchText(patch.Patch) {
		res.binary = true
		return res, nil
	}

	if patch.Patch != "" && !utf8.ValidString(patch.Patch) {
		if patch.Truncated {
			trimmed := trimInvalidTrailingUTF8(patch.Patch)
			if !utf8.ValidString(trimmed) {
				res.degraded = true
				return res, nil
			}
			patch.Patch = trimmed
			res.truncated = true
		} else {
			res.degraded = true
			return res, nil
		}
	}

	if patch.Patch != "" && !checkPatchHeaders(patch.Patch, currentAPIKey, redactSecrets) {
		res.degraded = true
		return res, nil
	}

	var hunks []PatchHunk
	if len(patch.Hunks) > 0 {
		hunks = patch.Hunks
	} else if patch.Patch != "" {
		parsed, droppedTail, ok := parsePatchHunksFromText(patch.Patch, patch.Truncated)
		if droppedTail {
			res.truncated = true
		}
		if !ok {
			res.degraded = true
			return res, nil
		}
		hunks = parsed
	} else {
		return res, nil
	}

	// Determine which sides must be verified against full source content.
	needOld, needNew := false, false
	hasChangeLine := false
	for _, h := range hunks {
		for _, ln := range h.Lines {
			if strings.HasPrefix(ln.Text, `\`) {
				continue
			}
			if !utf8.ValidString(ln.Text) {
				res.degraded = true
				return res, nil
			}
			prefix, _ := StripSingleDiffPrefix(ln.Text)
			switch prefix {
			case '-':
				needOld = true
				hasChangeLine = true
			case '+':
				needNew = true
				hasChangeLine = true
			case ' ':
				needOld = true
				needNew = true
			default:
				res.degraded = true
				return res, nil
			}
		}
	}

	if !hasChangeLine {
		return res, nil
	}

	// Verify file status consistency before source lookup.
	if file.Status == FileStatusAdded && needOld {
		res.degraded = true
		return res, nil
	}
	if file.Status == FileStatusDeleted && needNew {
		res.degraded = true
		return res, nil
	}

	if verifier != nil {
		var oldRes, newRes sourceFetchResult
		if needOld {
			oldRes = verifier.get(ctx, file, FileSideOld)
			if oldRes.err != nil {
				if isContextErr(ctx, oldRes.err) {
					return res, classifyContextErr(ctx, oldRes.err)
				}
				res.degraded = true
				return res, nil
			}
			if oldRes.binary {
				res.binary = true
				return res, nil
			}
			if oldRes.degrade || oldRes.missing {
				res.degraded = true
				return res, nil
			}
		}
		if needNew {
			newRes = verifier.get(ctx, file, FileSideNew)
			if newRes.err != nil {
				if isContextErr(ctx, newRes.err) {
					return res, classifyContextErr(ctx, newRes.err)
				}
				res.degraded = true
				return res, nil
			}
			if newRes.binary {
				res.binary = true
				return res, nil
			}
			if newRes.degrade || newRes.missing {
				res.degraded = true
				return res, nil
			}
		}

		// Filter lines using verified old/new source intervals and validate
		// every line number and content verbatim before admitting any line.
		cleanedHunks := make([]PatchHunk, 0, len(hunks))
		for _, h := range hunks {
			kept := make([]PatchLine, 0, len(h.Lines))
			hunkHasChange := false
			for _, ln := range h.Lines {
				if strings.HasPrefix(ln.Text, `\`) {
					kept = append(kept, ln)
					continue
				}
				prefix, content := StripSingleDiffPrefix(ln.Text)
				if ContainsAPIKey(content, currentAPIKey) {
					res.degraded = true
					return res, nil
				}
				inKey := false
				switch prefix {
				case '-':
					if !oldRes.mapData.matchesLine(ln.OldLine, content) {
						res.degraded = true
						return res, nil
					}
					inKey = oldRes.mapData.isInKey(ln.OldLine)
				case '+':
					if !newRes.mapData.matchesLine(ln.NewLine, content) {
						res.degraded = true
						return res, nil
					}
					inKey = newRes.mapData.isInKey(ln.NewLine)
				case ' ':
					if !oldRes.mapData.matchesLine(ln.OldLine, content) || !newRes.mapData.matchesLine(ln.NewLine, content) {
						res.degraded = true
						return res, nil
					}
					inKey = oldRes.mapData.isInKey(ln.OldLine) || newRes.mapData.isInKey(ln.NewLine)
				}
				if inKey {
					res.privateKeyLinesRemoved++
					continue
				}
				if ContainsPrivateKeyMarker(content) || opensshKeyMagicRe.MatchString(content) || suspiciousMetaRe.MatchString(strings.TrimSpace(content)) {
					res.degraded = true
					return res, nil
				}
				if redactSecrets {
					redacted, n := RedactText(content)
					if n > 0 {
						res.redactedCount += n
						ln.Text = string(prefix) + redacted
					}
				}
				if prefix == '+' || prefix == '-' {
					hunkHasChange = true
				}
				kept = append(kept, ln)
			}
			if hunkHasChange {
				cleanedHunks = append(cleanedHunks, rebuildHunkHeader(h, kept))
			}
		}
		if len(cleanedHunks) == 0 {
			res.degraded = true
			return res, nil
		}
		res.hunks = cleanedHunks
		return res, nil
	}

	// No SourceReader provided: fail-closed on any orphaned/unclosed marker or
	// suspicious key fragment, while removing complete balanced PEM blocks.
	cleanedHunks, removed, ok := sanitizeHunksWithoutSource(hunks, redactSecrets, currentAPIKey, &res.redactedCount)
	if !ok {
		res.degraded = true
		return res, nil
	}
	res.privateKeyLinesRemoved += removed
	if len(cleanedHunks) == 0 {
		res.degraded = true
		return res, nil
	}
	res.hunks = cleanedHunks
	return res, nil
}

func sanitizeHunksWithoutSource(
	hunks []PatchHunk,
	redactSecrets bool,
	currentAPIKey string,
	redactedCount *int,
) ([]PatchHunk, int, bool) {
	removed := 0
	cleanedHunks := make([]PatchHunk, 0, len(hunks))

	for _, h := range hunks {
		inPEM := false
		pemKeyType := ""
		kept := make([]PatchLine, 0, len(h.Lines))
		hunkHasChange := false

		for _, ln := range h.Lines {
			if strings.HasPrefix(ln.Text, `\`) {
				if !inPEM {
					kept = append(kept, ln)
				}
				continue
			}
			prefix, content := StripSingleDiffPrefix(ln.Text)
			if ContainsAPIKey(content, currentAPIKey) {
				return nil, removed, false
			}

			beginLoc := privateKeyBeginRe.FindStringIndex(content)
			endLoc := privateKeyEndRe.FindStringIndex(content)

			if beginLoc != nil && endLoc != nil {
				bKind := normalizedKeyType(content[beginLoc[0]:beginLoc[1]])
				eKind := normalizedKeyType(content[endLoc[0]:endLoc[1]])
				if !inPEM && beginLoc[0] < endLoc[0] && bKind == eKind {
					removed++
					continue
				}
				return nil, removed, false
			}
			if beginLoc != nil {
				if inPEM {
					return nil, removed, false
				}
				inPEM = true
				pemKeyType = normalizedKeyType(content[beginLoc[0]:beginLoc[1]])
				removed++
				continue
			}
			if endLoc != nil {
				if !inPEM || normalizedKeyType(content[endLoc[0]:endLoc[1]]) != pemKeyType {
					return nil, removed, false
				}
				inPEM = false
				pemKeyType = ""
				removed++
				continue
			}
			if inPEM {
				removed++
				continue
			}
			if isSuspiciousKeyFragment(content) {
				return nil, removed, false
			}
			if redactSecrets {
				redacted, n := RedactText(content)
				if n > 0 {
					*redactedCount += n
					ln.Text = string(prefix) + redacted
				}
			}
			if prefix == '+' || prefix == '-' {
				hunkHasChange = true
			}
			kept = append(kept, ln)
		}

		if inPEM {
			return nil, removed, false
		}
		if hunkHasChange {
			cleanedHunks = append(cleanedHunks, rebuildHunkHeader(h, kept))
		}
	}

	return cleanedHunks, removed, true
}

func rebuildHunkHeader(orig PatchHunk, lines []PatchLine) PatchHunk {
	oldCount, newCount := 0, 0
	oldStart, newStart := orig.OldStart, orig.NewStart
	gotOldStart, gotNewStart := false, false
	for _, ln := range lines {
		if strings.HasPrefix(ln.Text, `\`) {
			continue
		}
		prefix, _ := StripSingleDiffPrefix(ln.Text)
		if prefix == '-' || prefix == ' ' {
			if !gotOldStart && ln.OldLine > 0 {
				oldStart = ln.OldLine
				gotOldStart = true
			}
			oldCount++
		}
		if prefix == '+' || prefix == ' ' {
			if !gotNewStart && ln.NewLine > 0 {
				newStart = ln.NewLine
				gotNewStart = true
			}
			newCount++
		}
	}
	if oldCount == 0 {
		oldStart = 0
	}
	if newCount == 0 {
		newStart = 0
	}
	return PatchHunk{
		OldStart: oldStart,
		OldLines: oldCount,
		NewStart: newStart,
		NewLines: newCount,
		Lines:    lines,
	}
}

func formatHunkHeader(h PatchHunk) string {
	return fmt.Sprintf("@@ -%d,%d +%d,%d @@", h.OldStart, h.OldLines, h.NewStart, h.NewLines)
}

func trimInvalidTrailingUTF8(s string) string {
	b := []byte(s)
	for len(b) > 0 && !utf8.Valid(b) && len(s)-len(b) < utf8.UTFMax {
		b = b[:len(b)-1]
	}
	return string(b)
}

func isContextErr(ctx context.Context, err error) bool {
	if ctx != nil && ctx.Err() != nil {
		return true
	}
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func classifyContextErr(ctx context.Context, err error) error {
	if errors.Is(err, context.DeadlineExceeded) || (ctx != nil && errors.Is(ctx.Err(), context.DeadlineExceeded)) {
		cause := err
		if cause == nil && ctx != nil {
			cause = ctx.Err()
		}
		return WrapError(ErrTimeout, "prepare", "context deadline exceeded", cause)
	}
	cause := err
	if cause == nil && ctx != nil {
		cause = ctx.Err()
	}
	return WrapError(ErrCanceled, "prepare", "context canceled", cause)
}
