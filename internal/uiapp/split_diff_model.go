package uiapp

import (
	"fmt"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"

	"jjgo/internal/jj"
)

const (
	splitDiffContextLines = 3
	splitDiffMinFoldLines = 5
	splitDiffMaxWordToks  = 256
	splitDiffPivotRatio   = 0.35
)

type splitChunkKind uint8

const (
	splitChunkModified splitChunkKind = iota
	splitChunkAdded
	splitChunkDeleted
)

// splitWordSpan 表示某一行内的词级高亮字节范围（相对于该行起始字节）。
type splitWordSpan struct {
	line  int
	start int
	end   int
}

// splitDiffChunk 表示单个连续变更块，将旧侧与新侧行区间及补丁行索引一一关联。
type splitDiffChunk struct {
	index         int
	hunkIdx       int
	oldStart      int // 0-based inclusive line in old buffer
	oldEnd        int // 0-based exclusive line in old buffer
	newStart      int // 0-based inclusive line in new buffer
	newEnd        int // 0-based exclusive line in new buffer
	kind          splitChunkKind
	oldPatchLines []int // index inside patch.Hunks[hunkIdx].Lines for each old line
	newPatchLines []int // index inside patch.Hunks[hunkIdx].Lines for each new line
	oldWords      []splitWordSpan
	newWords      []splitWordSpan
}

// splitDiffGap 表示全文模式下可折叠的未修改代码区间（两侧隐藏行数严格相等）。
type splitDiffGap struct {
	id       int
	oldStart int // 0-based inclusive
	oldEnd   int // 0-based exclusive
	newStart int // 0-based inclusive
	newEnd   int // 0-based exclusive
	expanded bool
}

func (g splitDiffGap) lineCount() int {
	return max(0, g.oldEnd-g.oldStart)
}

// splitCompactHeader 表示紧凑补丁降级模式下的 hunk 标题分隔行。
type splitCompactHeader struct {
	oldLine int
	newLine int
	text    string
}

// splitDiffModel 保存双栏平滑 Diff 的纯数据模型，可在后台线程预构建。
type splitDiffModel struct {
	filePath       string
	patch          editor.FilePatch
	fullFile       bool
	hasRaw         bool
	rawOldText     string
	rawNewText     string
	oldText        string
	newText        string
	oldLineCount   int
	newLineCount   int
	oldFileNums    []int // compact mode only; fullFile mode uses 1-based line index directly
	newFileNums    []int // compact mode only; fullFile mode uses 1-based line index directly
	chunks         []splitDiffChunk
	gaps           []splitDiffGap
	compactHeaders []splitCompactHeader
	addedLines     int
	deletedLines   int
}

func (m *splitDiffModel) clearRawText() {
	m.rawOldText = ""
	m.rawNewText = ""
	m.hasRaw = false
}

// scrollAnchor 记录旧窗格与新窗格的对应垂直像素锚点（DIPs）。
type scrollAnchor struct {
	oldY float64
	newY float64
}

func normalizeDiffEOL(s string) string {
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// splitFileContentLines 将完整文本拆分为行列表（去除末尾单个换行符，避免 EOF 虚假空行）。
func splitFileContentLines(raw string) []string {
	if raw == "" {
		return nil
	}
	norm := normalizeDiffEOL(raw)
	norm = strings.TrimSuffix(norm, "\n")
	return strings.Split(norm, "\n")
}

// verifyPatchMatchesFullText 验证补丁能否精确地将 oldFull 转换为 newFull。
func verifyPatchMatchesFullText(patch editor.FilePatch, oldFull, newFull string) bool {
	if patch.Binary || len(patch.Hunks) == 0 {
		return false
	}
	if patch.OldName == "" && oldFull != "" {
		return false
	}
	if patch.NewName == "" && newFull != "" {
		return false
	}
	applied, err := patch.Apply(oldFull)
	if err != nil {
		// 若文件换行符与补丁不同（例如仓库混用 CRLF/LF），尝试统一为 LF 后再次校验。
		normOld := normalizeDiffEOL(oldFull)
		normNew := normalizeDiffEOL(newFull)
		if normOld == oldFull && normNew == newFull {
			return false
		}
		normPatch := normalizePatchLineEndings(patch)
		applied, err = normPatch.Apply(normOld)
		if err != nil {
			return false
		}
		return normalizeDiffEOL(applied) == normNew
	}
	return normalizeDiffEOL(applied) == normalizeDiffEOL(newFull)
}

func normalizePatchLineEndings(patch editor.FilePatch) editor.FilePatch {
	cp := patch
	cp.Hunks = make([]editor.PatchHunk, len(patch.Hunks))
	for i, h := range patch.Hunks {
		h.Lines = append([]string(nil), h.Lines...)
		for j, line := range h.Lines {
			h.Lines[j] = strings.TrimSuffix(line, "\r")
		}
		cp.Hunks[i] = h
	}
	return cp
}

func splitHunkStartLine(start, lines int) int {
	if lines == 0 {
		return max(0, start)
	}
	return max(0, start-1)
}

// buildSplitDiffModel 构建双栏 Diff 模型；全文可用且与补丁严格一致时启用全文+折叠模式，
// 否则自动优雅降级为紧凑补丁模式（依然保留平滑连接带、双侧勾选与单块还原能力）。
func buildSplitDiffModel(filePath string, patch editor.FilePatch, oldFull, newFull string, hasFull, ignoreWS bool) splitDiffModel {
	m := splitDiffModel{
		filePath: filePath,
		patch:    patch,
	}
	if patch.Binary || len(patch.Hunks) == 0 {
		return m
	}

	useFull := hasFull && !ignoreWS && utf8.ValidString(oldFull) && utf8.ValidString(newFull) &&
		verifyPatchMatchesFullText(patch, oldFull, newFull)

	if useFull {
		return buildFullFileSplitModel(filePath, patch, oldFull, newFull)
	}
	return buildCompactSplitModel(filePath, patch)
}

func buildFullFileSplitModel(filePath string, patch editor.FilePatch, oldFull, newFull string) splitDiffModel {
	oldLines := splitFileContentLines(oldFull)
	newLines := splitFileContentLines(newFull)
	m := splitDiffModel{
		filePath:     filePath,
		patch:        patch,
		fullFile:     true,
		hasRaw:       true,
		rawOldText:   oldFull,
		rawNewText:   newFull,
		oldText:      strings.Join(oldLines, "\n"),
		newText:      strings.Join(newLines, "\n"),
		oldLineCount: len(oldLines),
		newLineCount: len(newLines),
	}

	for hi, h := range patch.Hunks {
		oldCur := splitHunkStartLine(h.OldStart, h.OldLines)
		newCur := splitHunkStartLine(h.NewStart, h.NewLines)
		inBlock := false
		var cur splitDiffChunk

		flush := func() {
			if !inBlock {
				return
			}
			finalizeSplitChunk(&cur, oldLines, newLines)
			cur.index = len(m.chunks)
			m.chunks = append(m.chunks, cur)
			inBlock = false
		}

		for j, raw := range h.Lines {
			if raw == "" || raw[0] == '\\' {
				continue
			}
			switch raw[0] {
			case ' ':
				flush()
				oldCur++
				newCur++
			case '-':
				if !inBlock {
					inBlock = true
					cur = splitDiffChunk{
						hunkIdx:  hi,
						oldStart: oldCur,
						oldEnd:   oldCur,
						newStart: newCur,
						newEnd:   newCur,
					}
				}
				cur.oldPatchLines = append(cur.oldPatchLines, j)
				oldCur++
				cur.oldEnd = oldCur
				m.deletedLines++
			case '+':
				if !inBlock {
					inBlock = true
					cur = splitDiffChunk{
						hunkIdx:  hi,
						oldStart: oldCur,
						oldEnd:   oldCur,
						newStart: newCur,
						newEnd:   newCur,
					}
				}
				cur.newPatchLines = append(cur.newPatchLines, j)
				newCur++
				cur.newEnd = newCur
				m.addedLines++
			}
		}
		flush()
	}

	m.gaps = computeSplitDiffGaps(m.chunks, m.oldLineCount, m.newLineCount)
	return m
}

func buildCompactSplitModel(filePath string, patch editor.FilePatch) splitDiffModel {
	m := splitDiffModel{
		filePath: filePath,
		patch:    patch,
		fullFile: false,
	}
	var oldLines, newLines []string

	for hi, h := range patch.Hunks {
		oldStartBuf := len(oldLines)
		newStartBuf := len(newLines)
		if hi > 0 || h.OldStart > 1 || h.NewStart > 1 {
			hdr := fmt.Sprintf("@@ -%d,%d +%d,%d @@", h.OldStart, h.OldLines, h.NewStart, h.NewLines)
			if h.Section != "" {
				hdr += " " + h.Section
			}
			m.compactHeaders = append(m.compactHeaders, splitCompactHeader{
				oldLine: oldStartBuf,
				newLine: newStartBuf,
				text:    hdr,
			})
		}

		oldFileNo := max(1, h.OldStart)
		newFileNo := max(1, h.NewStart)
		inBlock := false
		var cur splitDiffChunk

		flush := func() {
			if !inBlock {
				return
			}
			finalizeSplitChunk(&cur, oldLines, newLines)
			cur.index = len(m.chunks)
			m.chunks = append(m.chunks, cur)
			inBlock = false
		}

		for j, raw := range h.Lines {
			if raw == "" || raw[0] == '\\' {
				continue
			}
			text := strings.TrimSuffix(raw[1:], "\r")
			switch raw[0] {
			case ' ':
				flush()
				oldLines = append(oldLines, text)
				m.oldFileNums = append(m.oldFileNums, oldFileNo)
				oldFileNo++
				newLines = append(newLines, text)
				m.newFileNums = append(m.newFileNums, newFileNo)
				newFileNo++
			case '-':
				if !inBlock {
					inBlock = true
					cur = splitDiffChunk{
						hunkIdx:  hi,
						oldStart: len(oldLines),
						oldEnd:   len(oldLines),
						newStart: len(newLines),
						newEnd:   len(newLines),
					}
				}
				oldLines = append(oldLines, text)
				m.oldFileNums = append(m.oldFileNums, oldFileNo)
				cur.oldPatchLines = append(cur.oldPatchLines, j)
				oldFileNo++
				cur.oldEnd = len(oldLines)
				m.deletedLines++
			case '+':
				if !inBlock {
					inBlock = true
					cur = splitDiffChunk{
						hunkIdx:  hi,
						oldStart: len(oldLines),
						oldEnd:   len(oldLines),
						newStart: len(newLines),
						newEnd:   len(newLines),
					}
				}
				newLines = append(newLines, text)
				m.newFileNums = append(m.newFileNums, newFileNo)
				cur.newPatchLines = append(cur.newPatchLines, j)
				newFileNo++
				cur.newEnd = len(newLines)
				m.addedLines++
			}
		}
		flush()
	}

	m.oldText = strings.Join(oldLines, "\n")
	m.newText = strings.Join(newLines, "\n")
	m.oldLineCount = len(oldLines)
	m.newLineCount = len(newLines)
	return m
}

func finalizeSplitChunk(ch *splitDiffChunk, oldLines, newLines []string) {
	oldCount := ch.oldEnd - ch.oldStart
	newCount := ch.newEnd - ch.newStart
	switch {
	case oldCount > 0 && newCount > 0:
		ch.kind = splitChunkModified
		if ch.oldStart >= 0 && ch.oldEnd <= len(oldLines) && ch.newStart >= 0 && ch.newEnd <= len(newLines) {
			ch.oldWords, ch.newWords = computeChunkWordDiffs(
				oldLines[ch.oldStart:ch.oldEnd],
				newLines[ch.newStart:ch.newEnd],
				ch.oldStart,
				ch.newStart,
			)
		}
	case newCount > 0:
		ch.kind = splitChunkAdded
	default:
		ch.kind = splitChunkDeleted
	}
}

// computeSplitDiffGaps 为全文模式生成可折叠的未修改区间。
// 注意：为满足 editor.State.SetReplacements 隐藏完整行的边界要求（r.End 需指向下一行起始），
// 尾部折叠区间会对称裁剪至两侧最后一行之前（至多保留 1 行末尾代码）。
func computeSplitDiffGaps(chunks []splitDiffChunk, oldTotal, newTotal int) []splitDiffGap {
	if len(chunks) == 0 || oldTotal <= 1 || newTotal <= 1 {
		return nil
	}
	var gaps []splitDiffGap
	addGap := func(oStart, oEnd, nStart, nEnd int) {
		// 对称裁剪，确保两侧隐藏行数一致且均严格小于 LineCount()-1（避免 EOF 替换边界越界）。
		if oEnd >= oldTotal {
			trim := oEnd - (oldTotal - 1)
			oEnd -= trim
			nEnd -= trim
		}
		if nEnd >= newTotal {
			trim := nEnd - (newTotal - 1)
			oEnd -= trim
			nEnd -= trim
		}
		oLen := oEnd - oStart
		nLen := nEnd - nStart
		if oLen != nLen || oLen < splitDiffMinFoldLines || oStart < 0 || nStart < 0 {
			return
		}
		gaps = append(gaps, splitDiffGap{
			id:       len(gaps),
			oldStart: oStart,
			oldEnd:   oEnd,
			newStart: nStart,
			newEnd:   nEnd,
		})
	}

	// 顶部未修改区间：保留首个变更块上方 contextLines 行。
	first := chunks[0]
	addGap(0, first.oldStart-splitDiffContextLines, 0, first.newStart-splitDiffContextLines)

	// 相邻变更块之间的未修改区间：首尾各保留 contextLines 行。
	for i := 0; i+1 < len(chunks); i++ {
		prev, next := chunks[i], chunks[i+1]
		addGap(
			prev.oldEnd+splitDiffContextLines,
			next.oldStart-splitDiffContextLines,
			prev.newEnd+splitDiffContextLines,
			next.newStart-splitDiffContextLines,
		)
	}

	// 底部未修改区间：保留最后一个变更块下方 contextLines 行。
	last := chunks[len(chunks)-1]
	addGap(last.oldEnd+splitDiffContextLines, oldTotal, last.newEnd+splitDiffContextLines, newTotal)

	return gaps
}

type wordToken struct {
	start int
	end   int
	text  string
}

func tokenizeDiffLine(s string) []wordToken {
	var toks []wordToken
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		start := i
		i += size
		switch {
		case unicode.IsSpace(r):
			for i < len(s) {
				nr, ns := utf8.DecodeRuneInString(s[i:])
				if !unicode.IsSpace(nr) {
					break
				}
				i += ns
			}
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
			for i < len(s) {
				nr, ns := utf8.DecodeRuneInString(s[i:])
				if !(unicode.IsLetter(nr) || unicode.IsDigit(nr) || nr == '_') {
					break
				}
				i += ns
			}
		}
		toks = append(toks, wordToken{start: start, end: i, text: s[start:i]})
	}
	return toks
}

// computeChunkWordDiffs 对修改块中的对应行执行词级 LCS 差异计算，返回行内高亮字节范围。
func computeChunkWordDiffs(oldLines, newLines []string, oldBaseLine, newBaseLine int) (oldSpans, newSpans []splitWordSpan) {
	n := min(len(oldLines), len(newLines))
	if n == 0 {
		return nil, nil
	}
	// 当两侧行数不等时，按相似度偏移对齐较短一侧，提高行内高亮准确度。
	oldOff, newOff := 0, 0
	if len(oldLines) < len(newLines) {
		newOff = alignLinesOffset(oldLines, newLines)
	} else if len(newLines) < len(oldLines) {
		oldOff = alignLinesOffset(newLines, oldLines)
	}
	for k := 0; k < n; k++ {
		ol := oldLines[oldOff+k]
		nl := newLines[newOff+k]
		if ol == nl || ol == "" || nl == "" {
			continue
		}
		oRanges, nRanges := diffLineWordRanges(ol, nl)
		for _, r := range oRanges {
			oldSpans = append(oldSpans, splitWordSpan{line: oldBaseLine + oldOff + k, start: r[0], end: r[1]})
		}
		for _, r := range nRanges {
			newSpans = append(newSpans, splitWordSpan{line: newBaseLine + newOff + k, start: r[0], end: r[1]})
		}
	}
	return oldSpans, newSpans
}

func alignLinesOffset(short, long []string) int {
	if len(short) == 0 || len(short) >= len(long) || len(short)*(len(long)-len(short)+1) > 1024 {
		return 0
	}
	score := func(off int) float64 {
		sum := 0.0
		for i, a := range short {
			sum += linePairSimilarity(a, long[off+i])
		}
		return sum
	}
	best, bestScore := 0, score(0)
	for off := 1; off <= len(long)-len(short); off++ {
		if s := score(off); s > bestScore+0.4*float64(len(short)) {
			best, bestScore = off, s
		}
	}
	return best
}

func linePairSimilarity(a, b string) float64 {
	a = strings.Join(strings.Fields(a), "")
	b = strings.Join(strings.Fields(b), "")
	if a == b {
		return 1
	}
	n := max(len(a), len(b))
	if n == 0 {
		return 1
	}
	p := 0
	for p < len(a) && p < len(b) && a[p] == b[p] {
		p++
	}
	s := 0
	for s < len(a)-p && s < len(b)-p && a[len(a)-1-s] == b[len(b)-1-s] {
		s++
	}
	return float64(p+s) / float64(n)
}

func diffLineWordRanges(a, b string) (ra, rb [][2]int) {
	at := tokenizeDiffLine(a)
	bt := tokenizeDiffLine(b)
	if len(at) == 0 || len(bt) == 0 {
		return nil, nil
	}
	// 跳过公共前后缀，缩小 DP 矩阵尺寸。
	pre := 0
	for pre < len(at) && pre < len(bt) && at[pre].text == bt[pre].text {
		pre++
	}
	suf := 0
	for suf < len(at)-pre && suf < len(bt)-pre && at[len(at)-1-suf].text == bt[len(bt)-1-suf].text {
		suf++
	}
	am := at[pre : len(at)-suf]
	bm := bt[pre : len(bt)-suf]
	if len(am) == 0 && len(bm) == 0 {
		return nil, nil
	}
	// 超长单行保护：退化为整个变化中段高亮，避免 O(N*M) 卡顿。
	if len(am) > splitDiffMaxWordToks || len(bm) > splitDiffMaxWordToks {
		if len(am) > 0 {
			ra = [][2]int{{am[0].start, am[len(am)-1].end}}
		}
		if len(bm) > 0 {
			rb = [][2]int{{bm[0].start, bm[len(bm)-1].end}}
		}
		return ra, rb
	}

	rows, cols := len(am)+1, len(bm)+1
	dp := make([]int, rows*cols)
	for i := len(am) - 1; i >= 0; i-- {
		for j := len(bm) - 1; j >= 0; j-- {
			if am[i].text == bm[j].text {
				dp[i*cols+j] = dp[(i+1)*cols+(j+1)] + 1
			} else {
				dp[i*cols+j] = max(dp[(i+1)*cols+j], dp[i*cols+(j+1)])
			}
		}
	}

	appendMerged := func(dst [][2]int, start, end int) [][2]int {
		if start >= end {
			return dst
		}
		if n := len(dst); n > 0 && dst[n-1][1] == start {
			dst[n-1][1] = end
			return dst
		}
		return append(dst, [2]int{start, end})
	}

	i, j := 0, 0
	for i < len(am) && j < len(bm) {
		switch {
		case am[i].text == bm[j].text:
			i++
			j++
		case dp[(i+1)*cols+j] >= dp[i*cols+(j+1)]:
			ra = appendMerged(ra, am[i].start, am[i].end)
			i++
		default:
			rb = appendMerged(rb, bm[j].start, bm[j].end)
			j++
		}
	}
	for ; i < len(am); i++ {
		ra = appendMerged(ra, am[i].start, am[i].end)
	}
	for ; j < len(bm); j++ {
		rb = appendMerged(rb, bm[j].start, bm[j].end)
	}
	return ra, rb
}

// mapAnchorScrollY 使用分段线性锚点在旧/新窗格间平滑映射垂直滚动位置。
func mapAnchorScrollY(anchors []scrollAnchor, srcScrollY, viewportH, maxSrcScroll, maxDstScroll float64, oldToNew bool) float64 {
	if maxDstScroll <= 0 || len(anchors) == 0 {
		return 0
	}
	if srcScrollY <= 0.5 {
		return 0
	}
	if maxSrcScroll > 0 && srcScrollY >= maxSrcScroll-0.5 {
		return maxDstScroll
	}
	pivot := max(0, viewportH*splitDiffPivotRatio)
	srcFocus := srcScrollY + pivot

	getSrc := func(a scrollAnchor) float64 {
		if oldToNew {
			return a.oldY
		}
		return a.newY
	}
	getDst := func(a scrollAnchor) float64 {
		if oldToNew {
			return a.newY
		}
		return a.oldY
	}

	dstFocus := interpolateAnchors(anchors, srcFocus, getSrc, getDst)
	target := dstFocus - pivot
	if math.IsNaN(target) || math.IsInf(target, 0) {
		return 0
	}
	return max(0, min(target, maxDstScroll))
}

func interpolateAnchors(anchors []scrollAnchor, x float64, getX, getY func(scrollAnchor) float64) float64 {
	if len(anchors) == 0 {
		return x
	}
	if x <= getX(anchors[0]) {
		return getY(anchors[0])
	}
	last := anchors[len(anchors)-1]
	if x >= getX(last) {
		return getY(last)
	}
	for i := 0; i+1 < len(anchors); i++ {
		x0, x1 := getX(anchors[i]), getX(anchors[i+1])
		y0, y1 := getY(anchors[i]), getY(anchors[i+1])
		if x < x0 || x > x1 {
			continue
		}
		if x1 <= x0 {
			// 纯插入或纯删除零高度区间：平滑落在对侧块中点。
			return (y0 + y1) * 0.5
		}
		t := (x - x0) / (x1 - x0)
		return y0 + (y1-y0)*t
	}
	return getY(last)
}

func splitDiffDisplayLineNum(nums []int, idx int, fullFile bool) int {
	if idx < 0 {
		return 0
	}
	if len(nums) == 0 && fullFile {
		return idx + 1
	}
	if idx >= len(nums) {
		return 0
	}
	return nums[idx]
}

// splitDiffChunkRevertChange 为单个 splitDiffChunk 构造精确到行的 PartialRestore 请求。
func splitDiffChunkRevertChange(opID, commitID, path string, patch editor.FilePatch, ch splitDiffChunk) jj.PartialChange {
	selLines := make([][]bool, len(patch.Hunks))
	if ch.hunkIdx >= 0 && ch.hunkIdx < len(patch.Hunks) {
		h := patch.Hunks[ch.hunkIdx]
		row := make([]bool, len(h.Lines))
		for _, idx := range ch.oldPatchLines {
			if idx >= 0 && idx < len(row) {
				row[idx] = true
			}
		}
		for _, idx := range ch.newPatchLines {
			if idx >= 0 && idx < len(row) {
				row[idx] = true
			}
		}
		selLines[ch.hunkIdx] = row
	}
	return jj.PartialChange{
		OpID:          opID,
		CommitID:      commitID,
		Path:          path,
		Patch:         patch,
		Selected:      make([]bool, len(patch.Hunks)),
		SelectedLines: selLines,
		Action:        jj.PartialRestore,
	}
}
