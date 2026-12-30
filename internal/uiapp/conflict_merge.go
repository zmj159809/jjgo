package uiapp

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/icons"
	"jjgo/internal/uiapp/diffmodel"
	"jjgo/internal/uikit"
)

const (
	conflictFoldMinLines     = 8
	conflictFoldContextLines = 3
	conflictFoldBannerHeight = float32(24)
)

type conflictLineRange struct {
	start, end int
}

type conflictCommonGap struct {
	left, result, right conflictLineRange
	commonIdx           int
	expanded            bool
}

type conflictMergePalette struct {
	bg                  style.Color
	gutterBg            style.Color
	border              style.Color
	leftLine            style.Color
	leftLineActive      style.Color
	leftSelected        style.Color
	leftGutter          style.Color
	leftGutterActive    style.Color
	leftRibbon          style.Color
	leftRibbonActive    style.Color
	leftStroke          style.Color
	leftStrokeActive    style.Color
	leftMark            style.Color
	rightLine           style.Color
	rightLineActive     style.Color
	rightSelected       style.Color
	rightGutter         style.Color
	rightGutterActive   style.Color
	rightRibbon         style.Color
	rightRibbonActive   style.Color
	rightStroke         style.Color
	rightStrokeActive   style.Color
	rightMark           style.Color
	resultLine          style.Color
	resultLineActive    style.Color
	resultMark          style.Color
	resolvedLine        style.Color
	resolvedGutter      style.Color
	resolvedRibbon      style.Color
	resolvedStroke      style.Color
	resolvedActiveBar   style.Color
	resolvedActiveFrame style.Color
}

// conflictMergeState 持有整文件三栏冲突合并视图的持久编辑、折叠与滚动状态。
// 不存储任何 ui.Element 或 *ui.Context，遵守 MyGo 生命周期约束。
type conflictMergeState struct {
	ready              bool
	sidePanesDirty     bool
	leftEd             editor.State
	resultEd           editor.State
	rightEd            editor.State
	leftRanges         []conflictLineRange
	resultRanges       []conflictLineRange
	rightRanges        []conflictLineRange
	gaps               []conflictCommonGap
	lastLeftScrollY    float64
	lastResultScrollY  float64
	lastRightScrollY   float64
	lastResultVersion  uint64
	lastBlockVersions  []uint64
	activeBlock        int
	hoveredBlock       int
	hoveredGutter      int
	pendingScrollBlock int
	highlightsDirty    bool
	foldsDirty         bool
	themeDark          bool
	themeBg            style.Color
	themeLeft          style.Color
	themeRight         style.Color
	themeResult        style.Color
	themeResolved      style.Color
	undoStack          []conflictUndoSnapshot
	redoStack          []conflictUndoSnapshot
	lastSyncedSnapshot conflictUndoSnapshot
	hasSyncedSnapshot  bool
	lastUndoKind       conflictUndoKind
	lastTextEditAt     time.Time
}

type conflictGutterMetrics struct {
	leftChkX  float32
	leftNumX  float32
	ribbonX0  float32
	ribbonX1  float32
	resNumX   float32
	rightNumX float32
	rightChkX float32
	chkW      float32
	numW      float32
	ribbonW   float32
	gutterW   float32
}

func computeConflictGutterMetrics(ms *conflictMergeState, isRight bool) conflictGutterMetrics {
	maxLine := 1
	for _, ed := range []*editor.State{&ms.leftEd, &ms.resultEd, &ms.rightEd} {
		if ed.Buffer != nil && ed.Buffer.LineCount() > maxLine {
			maxLine = ed.Buffer.LineCount()
		}
	}
	digits := splitDiffDigitCount(maxLine)
	numW := float32(digits)*7 + 6
	chkW := float32(18)
	ribbonW := float32(28)
	if !isRight {
		// 左侧装订线：[勾选框] [左行号] [贝塞尔飘带+»] [结果行号]
		leftChkX := float32(2)
		leftNumX := leftChkX + chkW
		ribbonX0 := leftNumX + numW
		ribbonX1 := ribbonX0 + ribbonW
		resNumX := ribbonX1
		return conflictGutterMetrics{
			leftChkX: leftChkX,
			leftNumX: leftNumX,
			ribbonX0: ribbonX0,
			ribbonX1: ribbonX1,
			resNumX:  resNumX,
			chkW:     chkW,
			numW:     numW,
			ribbonW:  ribbonW,
			gutterW:  resNumX + numW + 2,
		}
	}
	// 右侧装订线：[贝塞尔飘带+«] [右行号] [勾选框]
	ribbonX0 := float32(1)
	ribbonX1 := ribbonX0 + ribbonW
	rightNumX := ribbonX1
	rightChkX := rightNumX + numW
	return conflictGutterMetrics{
		ribbonX0:  ribbonX0,
		ribbonX1:  ribbonX1,
		rightNumX: rightNumX,
		rightChkX: rightChkX,
		chkW:      chkW,
		numW:      numW,
		ribbonW:   ribbonW,
		gutterW:   rightChkX + chkW + 2,
	}
}

func (a *App) buildConflictMergePalette() conflictMergePalette {
	c := ui.Current()
	t := c.Theme()
	bg := style.Palette.Surface
	if a.theme.Editor != nil && a.theme.Editor.Background.A > 0 {
		bg = a.theme.Editor.Background
	}
	leftC := a.theme.SelectedAccent
	if leftC.A == 0 {
		leftC = style.Palette.Accent
	}
	rightC := a.theme.Added
	if rightC.A == 0 {
		rightC = style.Palette.Success
	}
	resC := style.Palette.Warning
	if resC.A == 0 {
		resC = a.theme.Deleted
	}
	if resC.A == 0 {
		resC = a.theme.Modified
	}
	lineA, activeLineA, selA := float32(0.07), float32(0.22), float32(0.32)
	gutA, activeGutA := float32(0.06), float32(0.22)
	ribA, activeRibA := float32(0.11), float32(0.32)
	strkA, activeStrkA := float32(0.32), float32(0.88)
	if t.Dark {
		lineA, activeLineA, selA = 0.11, 0.30, 0.42
		gutA, activeGutA = 0.10, 0.28
		ribA, activeRibA = 0.14, 0.38
		strkA, activeStrkA = 0.38, 0.92
	}
	resolvedC := style.Palette.TextMuted
	return conflictMergePalette{
		bg:                  bg,
		gutterBg:            blendOverBG(bg, style.Palette.Background, 0.45),
		border:              a.theme.SubtleBorder,
		leftLine:            blendOverBG(bg, leftC, lineA),
		leftLineActive:      blendOverBG(bg, leftC, activeLineA),
		leftSelected:        blendOverBG(bg, leftC, selA),
		leftGutter:          blendOverBG(bg, leftC, gutA),
		leftGutterActive:    blendOverBG(bg, leftC, activeGutA),
		leftRibbon:          leftC.Alpha(ribA),
		leftRibbonActive:    leftC.Alpha(activeRibA),
		leftStroke:          leftC.Alpha(strkA),
		leftStrokeActive:    leftC.Alpha(activeStrkA),
		leftMark:            leftC,
		rightLine:           blendOverBG(bg, rightC, lineA),
		rightLineActive:     blendOverBG(bg, rightC, activeLineA),
		rightSelected:       blendOverBG(bg, rightC, selA),
		rightGutter:         blendOverBG(bg, rightC, gutA),
		rightGutterActive:   blendOverBG(bg, rightC, activeGutA),
		rightRibbon:         rightC.Alpha(ribA),
		rightRibbonActive:   rightC.Alpha(activeRibA),
		rightStroke:         rightC.Alpha(strkA),
		rightStrokeActive:   rightC.Alpha(activeStrkA),
		rightMark:           rightC,
		resultLine:          blendOverBG(bg, resC, lineA),
		resultLineActive:    blendOverBG(bg, resC, activeLineA),
		resultMark:          resC,
		resolvedLine:        blendOverBG(bg, resolvedC, lineA*0.55),
		resolvedGutter:      blendOverBG(bg, resolvedC, gutA*0.55),
		resolvedRibbon:      resolvedC.Alpha(ribA * 0.55),
		resolvedStroke:      resolvedC.Alpha(strkA * 0.60),
		resolvedActiveBar:   resolvedC.Alpha(0.75),
		resolvedActiveFrame: resolvedC.Alpha(0.55),
	}
}

func chunkLineSpan(start int, text string) (conflictLineRange, int) {
	if text == "" {
		return conflictLineRange{start: start, end: start}, start
	}
	n := strings.Count(text, "\n")
	if strings.HasSuffix(text, "\n") {
		return conflictLineRange{start: start, end: start + n}, start + n
	}
	return conflictLineRange{start: start, end: start + n + 1}, start + n + 1
}

func (ms *conflictMergeState) ensureInit(d *conflictDocument, initialBlock int) {
	if d == nil {
		return
	}
	if ms.ready {
		if ms.sidePanesDirty {
			ms.rebuildSidePanes(d, initialBlock)
		}
		return
	}
	ms.sidePanesDirty = false
	// 1. 拼接三栏全文，记录冲突块行范围、块版本与可折叠公共区间。
	leftText, resText, rightText := ms.buildMergeBuffers(d)

	// 2. 创建三栏缓冲区并按文件路径绑定语法高亮语言。
	leftBuf := editor.NewBuffer(leftText)
	resBuf := editor.NewBuffer(resText)
	rightBuf := editor.NewBuffer(rightText)
	bindConflictMergeLanguage(d.filePath, leftBuf, resBuf, rightBuf)

	// 3. 初始化三栏只读/可编辑编辑器状态并同步撤销基线。
	ms.initMergeEditors(leftBuf, resBuf, rightBuf, initialBlock)
	ms.syncMultiSideLabels(d, initialBlock)
	ms.syncBaseline(d, initialBlock)
}

func (ms *conflictMergeState) syncMultiSideLabels(d *conflictDocument, activeBlock int) {
	if !d.isMultiSided() || len(d.blocks) == 0 {
		return
	}
	bi := clampConflictBlock(activeBlock, len(d.blocks))
	if li := d.blocks[bi].leftSideIdx; li >= 0 && li < len(d.sideLabels) && d.sideLabels[li] != "" {
		ms.leftEd.Label = d.sideLabels[li]
	}
	if ri := d.blocks[bi].rightSideIdx; ri >= 0 && ri < len(d.sideLabels) && d.sideLabels[ri] != "" {
		ms.rightEd.Label = d.sideLabels[ri]
	}
}

// rebuildSidePanes 在切换多侧视图来源时仅重建左右只读栏及其行范围，
// 完整保留中间 resultEd、resultRanges、gaps 与 d.fullResultEdited。
func (ms *conflictMergeState) rebuildSidePanes(d *conflictDocument, activeBlock int) {
	nBlocks := len(d.blocks)
	nCommon := len(d.common)
	var leftB, rightB strings.Builder
	ms.leftRanges = make([]conflictLineRange, nBlocks)
	ms.rightRanges = make([]conflictLineRange, nBlocks)
	leftCommons := make([]conflictLineRange, nCommon)
	rightCommons := make([]conflictLineRange, nCommon)

	leftLine, rightLine := 0, 0
	for i := 0; i < nBlocks; i++ {
		common := diffmodel.NormalizeEOL(d.common[i])
		leftCommons[i], leftLine = chunkLineSpan(leftLine, common)
		rightCommons[i], rightLine = chunkLineSpan(rightLine, common)
		leftB.WriteString(common)
		rightB.WriteString(common)

		lt := diffmodel.NormalizeEOL(d.blocks[i].leftText)
		rt := diffmodel.NormalizeEOL(d.blocks[i].rightText)
		ms.leftRanges[i], leftLine = chunkLineSpan(leftLine, lt)
		ms.rightRanges[i], rightLine = chunkLineSpan(rightLine, rt)
		leftB.WriteString(lt)
		rightB.WriteString(rt)
	}
	if nCommon > nBlocks {
		tail := diffmodel.NormalizeEOL(d.common[nBlocks])
		leftCommons[nBlocks], _ = chunkLineSpan(leftLine, tail)
		rightCommons[nBlocks], _ = chunkLineSpan(rightLine, tail)
		leftB.WriteString(tail)
		rightB.WriteString(tail)
	}

	// 更新公共折叠区间在左右新栏中的行号，不改动 result 区间与 expanded 状态。
	for gi := range ms.gaps {
		ci := ms.gaps[gi].commonIdx
		if ci < 0 || ci >= nCommon {
			continue
		}
		keepTop := conflictFoldContextLines
		keepBot := conflictFoldContextLines
		if ci == 0 {
			keepTop = 0
		}
		if ci == nCommon-1 {
			keepBot = 1
		}
		ms.gaps[gi].left = conflictLineRange{
			start: leftCommons[ci].start + keepTop,
			end:   leftCommons[ci].end - keepBot,
		}
		ms.gaps[gi].right = conflictLineRange{
			start: rightCommons[ci].start + keepTop,
			end:   rightCommons[ci].end - keepBot,
		}
	}

	leftBuf := editor.NewBuffer(leftB.String())
	rightBuf := editor.NewBuffer(rightB.String())
	if d.filePath != "" {
		if lang := editor.LanguageFor(d.filePath); lang != nil {
			leftBuf.SetLanguage(lang)
			rightBuf.SetLanguage(lang)
		}
	}
	ms.leftEd = editor.State{
		Buffer:          leftBuf,
		ReadOnly:        true,
		LineNumbers:     editor.LineNumbersOff,
		NoFolding:       true,
		NoActiveLine:    true,
		NoScrollbars:    true,
		NoScrollPastEnd: true,
		CursorShape:     editor.CursorNone,
		Label:           "Ours (left)",
	}
	ms.rightEd = editor.State{
		Buffer:          rightBuf,
		ReadOnly:        true,
		LineNumbers:     editor.LineNumbersOff,
		NoFolding:       true,
		NoActiveLine:    true,
		KeepScrollbars:  true,
		NoScrollPastEnd: true,
		CursorShape:     editor.CursorNone,
		Label:           "Theirs (right)",
	}
	ms.syncMultiSideLabels(d, activeBlock)
	ms.lastLeftScrollY = 0
	ms.lastRightScrollY = 0
	ms.sidePanesDirty = false
	ms.highlightsDirty = true
	ms.foldsDirty = true
	ms.syncBaseline(d, activeBlock)
}

func (ms *conflictMergeState) buildMergeBuffers(d *conflictDocument) (leftText, resText, rightText string) {
	nBlocks := len(d.blocks)
	var leftB, resB, rightB strings.Builder
	ms.leftRanges = make([]conflictLineRange, nBlocks)
	ms.resultRanges = make([]conflictLineRange, nBlocks)
	ms.rightRanges = make([]conflictLineRange, nBlocks)
	ms.lastBlockVersions = make([]uint64, nBlocks)
	ms.gaps = nil

	leftLine, resLine, rightLine := 0, 0, 0
	for i := 0; i < nBlocks; i++ {
		common := diffmodel.NormalizeEOL(d.common[i])
		var lCommon, resCommon, rCommon conflictLineRange
		lCommon, leftLine = chunkLineSpan(leftLine, common)
		resCommon, resLine = chunkLineSpan(resLine, common)
		rCommon, rightLine = chunkLineSpan(rightLine, common)
		leftB.WriteString(common)
		resB.WriteString(common)
		rightB.WriteString(common)

		if strings.HasSuffix(common, "\n") {
			keepTop := conflictFoldContextLines
			if i == 0 {
				keepTop = 0
			}
			ms.appendCommonGapIfLong(lCommon, resCommon, rCommon, keepTop, conflictFoldContextLines, i)
		}

		lt := diffmodel.NormalizeEOL(d.blocks[i].leftText)
		bt := diffmodel.NormalizeEOL(bufferText(d.blocks[i].result.Buffer))
		rt := diffmodel.NormalizeEOL(d.blocks[i].rightText)
		ms.leftRanges[i], leftLine = chunkLineSpan(leftLine, lt)
		ms.resultRanges[i], resLine = chunkLineSpan(resLine, bt)
		ms.rightRanges[i], rightLine = chunkLineSpan(rightLine, rt)
		ms.lastBlockVersions[i] = d.blocks[i].result.Buffer.Version()
		leftB.WriteString(lt)
		resB.WriteString(bt)
		rightB.WriteString(rt)
	}

	tail := diffmodel.NormalizeEOL(d.common[nBlocks])
	var lTail, resTail, rTail conflictLineRange
	lTail, _ = chunkLineSpan(leftLine, tail)
	resTail, _ = chunkLineSpan(resLine, tail)
	rTail, _ = chunkLineSpan(rightLine, tail)
	leftB.WriteString(tail)
	resB.WriteString(tail)
	rightB.WriteString(tail)

	// 保留末行以确保 SetReplacements 结束行严格小于 LineCount。
	ms.appendCommonGapIfLong(lTail, resTail, rTail, conflictFoldContextLines, 1, nBlocks)
	return leftB.String(), resB.String(), rightB.String()
}

func (ms *conflictMergeState) appendCommonGapIfLong(lSpan, resSpan, rSpan conflictLineRange, keepTop, keepBot, commonIdx int) {
	spanLines := lSpan.end - lSpan.start
	if spanLines < conflictFoldMinLines {
		return
	}
	foldEndOff := spanLines - keepBot
	if foldEndOff-keepTop < 3 {
		return
	}
	ms.gaps = append(ms.gaps, conflictCommonGap{
		left:      conflictLineRange{start: lSpan.start + keepTop, end: lSpan.start + foldEndOff},
		result:    conflictLineRange{start: resSpan.start + keepTop, end: resSpan.start + foldEndOff},
		right:     conflictLineRange{start: rSpan.start + keepTop, end: rSpan.start + foldEndOff},
		commonIdx: commonIdx,
	})
}

func bindConflictMergeLanguage(filePath string, leftBuf, resBuf, rightBuf *editor.Buffer) {
	if filePath == "" {
		return
	}
	if lang := editor.LanguageFor(filePath); lang != nil {
		leftBuf.SetLanguage(lang)
		resBuf.SetLanguage(lang)
		rightBuf.SetLanguage(lang)
	}
}

func (ms *conflictMergeState) initMergeEditors(leftBuf, resBuf, rightBuf *editor.Buffer, initialBlock int) {
	ms.leftEd = editor.State{
		Buffer:          leftBuf,
		ReadOnly:        true,
		LineNumbers:     editor.LineNumbersOff,
		NoFolding:       true,
		NoActiveLine:    true,
		NoScrollbars:    true,
		NoScrollPastEnd: true,
		CursorShape:     editor.CursorNone,
		Label:           "Ours (left)",
	}
	ms.resultEd = editor.State{
		Buffer:          resBuf,
		ReadOnly:        false,
		LineNumbers:     editor.LineNumbersOff,
		NoFolding:       true,
		NoScrollbars:    true,
		NoScrollPastEnd: true,
		Label:           "Merge result (editable)",
	}
	ms.rightEd = editor.State{
		Buffer:          rightBuf,
		ReadOnly:        true,
		LineNumbers:     editor.LineNumbersOff,
		NoFolding:       true,
		NoActiveLine:    true,
		KeepScrollbars:  true,
		NoScrollPastEnd: true,
		CursorShape:     editor.CursorNone,
		Label:           "Theirs (right)",
	}
	ms.lastResultVersion = resBuf.Version()
	ms.activeBlock = initialBlock
	ms.hoveredBlock = -1
	ms.pendingScrollBlock = initialBlock
	ms.highlightsDirty = true
	ms.foldsDirty = true
	ms.ready = true
}

func (ms *conflictMergeState) hasCollapsibleGaps() bool {
	return ms.ready && len(ms.gaps) > 0
}

func (ms *conflictMergeState) allGapsExpanded() bool {
	for _, g := range ms.gaps {
		if !g.expanded {
			return false
		}
	}
	return true
}

func (ms *conflictMergeState) setAllGapsExpanded(expanded bool) {
	changed := false
	for i := range ms.gaps {
		if ms.gaps[i].expanded != expanded {
			ms.gaps[i].expanded = expanded
			changed = true
		}
	}
	if changed {
		ms.foldsDirty = true
		ms.syncFoldBaseline()
	}
}

func (ms *conflictMergeState) replaceResultBlock(d *conflictDocument, idx int, newText string) {
	if !ms.ready || idx < 0 || idx >= len(ms.resultRanges) || ms.resultEd.Buffer == nil {
		return
	}
	buf := ms.resultEd.Buffer
	r := ms.resultRanges[idx]
	lineCount := buf.LineCount()
	startLine := max(0, min(r.start, lineCount))
	endLine := max(startLine, min(r.end, lineCount))
	startOff := buf.Offset(editor.Pos{Line: startLine, Col: 0})
	endOff := buf.Len()
	if endLine < lineCount {
		endOff = buf.Offset(editor.Pos{Line: endLine, Col: 0})
	}
	norm := diffmodel.NormalizeEOL(newText)
	if endLine < lineCount && norm != "" && !strings.HasSuffix(norm, "\n") {
		norm += "\n"
	}
	oldSpan := endLine - startLine
	newRange, _ := chunkLineSpan(startLine, norm)
	newSpan := newRange.end - newRange.start
	delta := newSpan - oldSpan

	buf.Edit(editor.Edit{Start: startOff, End: endOff, Text: norm})
	ms.resultRanges[idx] = conflictLineRange{start: startLine, end: startLine + newSpan}
	if delta != 0 {
		for j := idx + 1; j < len(ms.resultRanges); j++ {
			ms.resultRanges[j].start += delta
			ms.resultRanges[j].end += delta
		}
		for gi := range ms.gaps {
			if ms.gaps[gi].commonIdx > idx {
				ms.gaps[gi].result.start += delta
				ms.gaps[gi].result.end += delta
			}
		}
		ms.foldsDirty = true
	}
	ms.lastResultVersion = buf.Version()
	if idx < len(ms.lastBlockVersions) {
		ms.lastBlockVersions[idx] = d.blocks[idx].result.Buffer.Version()
	}
	ms.highlightsDirty = true
}

// syncExternalBlockEdits 将外部直接写入 d.blocks[i].result.Buffer 的变更同步回整文件编辑器。
func (ms *conflictMergeState) syncExternalBlockEdits(d *conflictDocument, activeBlock int) {
	if !ms.ready || d == nil {
		return
	}
	changed := false
	for i := range d.blocks {
		if i >= len(ms.lastBlockVersions) {
			break
		}
		ver := d.blocks[i].result.Buffer.Version()
		if ver != ms.lastBlockVersions[i] {
			if !changed && ms.hasSyncedSnapshot {
				snap := ms.lastSyncedSnapshot
				snap.activeBlock = clampConflictBlock(activeBlock, len(d.blocks))
				ms.pushUndoSnapshot(snap, conflictUndoAction)
				ms.lastTextEditAt = time.Time{}
			}
			changed = true
			ms.replaceResultBlock(d, i, bufferText(d.blocks[i].result.Buffer))
		}
	}
	if changed {
		ms.syncBaseline(d, activeBlock)
	}
}

// syncFromResultEditor 检测用户在整文件结果编辑器内的直接输入，更新行范围与折叠偏移。
func (ms *conflictMergeState) syncFromResultEditor(d *conflictDocument, activeBlock int) {
	if !ms.ready || d == nil || ms.resultEd.Buffer == nil {
		return
	}
	// 1. 检测缓冲区版本变化并按时间窗口合并写入撤销快照。
	buf := ms.resultEd.Buffer
	ver := buf.Version()
	if ver == ms.lastResultVersion {
		return
	}
	if ms.hasSyncedSnapshot {
		now := time.Now()
		if len(ms.undoStack) == 0 || ms.lastUndoKind != conflictUndoText || now.Sub(ms.lastTextEditAt) > conflictUndoTextMergeWindow {
			snap := ms.lastSyncedSnapshot
			snap.activeBlock = clampConflictBlock(activeBlock, len(d.blocks))
			ms.pushUndoSnapshot(snap, conflictUndoText)
		}
		ms.lastTextEditAt = now
	}
	ms.lastResultVersion = ver
	d.fullResultEdited = true
	ms.highlightsDirty = true

	// 2. 顺序重定位所有原始公共片段在编辑后全文中的字节区间。
	full := buf.String()
	nCommon := len(d.common)
	commonStarts := make([]int, nCommon)
	commonEnds := make([]int, nCommon)
	matched := make([]bool, nCommon)
	cursor := 0
	for i := 0; i < nCommon; i++ {
		cm := diffmodel.NormalizeEOL(d.common[i])
		if i == 0 && cm == "" {
			commonStarts[i], commonEnds[i], matched[i] = 0, 0, true
			continue
		}
		if i == nCommon-1 && cm == "" {
			commonStarts[i], commonEnds[i], matched[i] = len(full), len(full), true
			continue
		}
		if cm == "" {
			continue
		}
		rel := strings.Index(full[cursor:], cm)
		if rel < 0 {
			continue
		}
		start := cursor + rel
		end := start + len(cm)
		commonStarts[i], commonEnds[i], matched[i] = start, end, true
		cursor = end
	}

	// 3. 依据前后公共片段边界更新各冲突块的行范围。
	ms.recomputeConflictResultRanges(buf, full, len(d.blocks), commonStarts, commonEnds, matched)

	// 4. 重算可折叠公共区间并在失效时自动展开。
	if ms.recomputeConflictGapRanges(buf, nCommon, commonStarts, commonEnds, matched) {
		ms.foldsDirty = true
	}
	// 5. 更新撤销快照基线。
	ms.syncBaseline(d, activeBlock)
}

func (ms *conflictMergeState) recomputeConflictResultRanges(buf *editor.Buffer, full string, nBlocks int, commonStarts, commonEnds []int, matched []bool) {
	lineCount := buf.LineCount()
	for i := 0; i < nBlocks; i++ {
		if matched[i] && matched[i+1] && commonEnds[i] <= commonStarts[i+1] {
			sOff, eOff := commonEnds[i], commonStarts[i+1]
			startLine := buf.Pos(sOff).Line
			endLine := buf.Pos(eOff).Line
			if eOff > sOff && full[eOff-1] != '\n' {
				endLine++
			}
			ms.resultRanges[i] = conflictLineRange{
				start: max(0, min(startLine, lineCount)),
				end:   max(startLine, min(endLine, lineCount)),
			}
		} else {
			ms.resultRanges[i].start = max(0, min(ms.resultRanges[i].start, lineCount))
			ms.resultRanges[i].end = max(ms.resultRanges[i].start, min(ms.resultRanges[i].end, lineCount))
		}
	}
}

func (ms *conflictMergeState) recomputeConflictGapRanges(buf *editor.Buffer, nCommon int, commonStarts, commonEnds []int, matched []bool) bool {
	lineCount := buf.LineCount()
	foldChanged := false
	for gi := range ms.gaps {
		ci := ms.gaps[gi].commonIdx
		if !matched[ci] {
			if !ms.gaps[gi].expanded {
				ms.gaps[gi].expanded = true
				foldChanged = true
			}
			continue
		}
		cmStartLine := buf.Pos(commonStarts[ci]).Line
		cmEndLine := buf.Pos(commonEnds[ci]).Line
		keepTop := conflictFoldContextLines
		keepBot := conflictFoldContextLines
		if ci == 0 {
			keepTop = 0
		}
		if ci == nCommon-1 {
			keepBot = 1
		}
		newStart := cmStartLine + keepTop
		newEnd := cmEndLine - keepBot
		if newEnd > newStart && newEnd < lineCount {
			if ms.gaps[gi].result.start != newStart || ms.gaps[gi].result.end != newEnd {
				ms.gaps[gi].result = conflictLineRange{start: newStart, end: newEnd}
				foldChanged = true
			}
		} else if !ms.gaps[gi].expanded {
			ms.gaps[gi].expanded = true
			foldChanged = true
		}
	}
	return foldChanged
}

func (ms *conflictMergeState) syncHighlights(d *conflictDocument, pal conflictMergePalette, dark bool, activeBlock int) {
	themeChanged := ms.themeDark != dark || ms.themeBg != pal.bg ||
		ms.themeLeft != pal.leftMark || ms.themeRight != pal.rightMark ||
		ms.themeResult != pal.resultLine || ms.themeResolved != pal.resolvedLine
	if !ms.highlightsDirty && !themeChanged && ms.activeBlock == activeBlock {
		return
	}
	ms.themeDark = dark
	ms.themeBg = pal.bg
	ms.themeLeft = pal.leftMark
	ms.themeRight = pal.rightMark
	ms.themeResult = pal.resultLine
	ms.themeResolved = pal.resolvedLine
	ms.activeBlock = activeBlock
	ms.highlightsDirty = false

	var leftLines, resLines, rightLines []editor.LineBackground
	for i := range d.blocks {
		b := &d.blocks[i]
		isActive := i == activeBlock
		lr, rr, rr2 := ms.leftRanges[i], ms.resultRanges[i], ms.rightRanges[i]
		if lr.end > lr.start {
			baseCol := pal.leftLine
			if isActive {
				baseCol = pal.leftLineActive
			}
			if b.done {
				baseCol = pal.resolvedLine
			}
			for k := lr.start; k < lr.end; k++ {
				col := baseCol
				idx := k - lr.start
				if idx < len(b.leftSelected) && b.leftSelected[idx] {
					col = pal.leftSelected
				}
				leftLines = append(leftLines, editor.LineBackground{First: k, Last: k, Color: col})
			}
		}
		if rr2.end > rr2.start {
			baseCol := pal.rightLine
			if isActive {
				baseCol = pal.rightLineActive
			}
			if b.done {
				baseCol = pal.resolvedLine
			}
			for k := rr2.start; k < rr2.end; k++ {
				col := baseCol
				idx := k - rr2.start
				if idx < len(b.rightSelected) && b.rightSelected[idx] {
					col = pal.rightSelected
				}
				rightLines = append(rightLines, editor.LineBackground{First: k, Last: k, Color: col})
			}
		}
		if rr.end > rr.start {
			col := pal.resultLine
			if isActive {
				col = pal.resultLineActive
			}
			if b.done {
				col = pal.resolvedLine
			}
			resLines = append(resLines, editor.LineBackground{First: rr.start, Last: rr.end - 1, Color: col})
		}
	}
	ms.leftEd.LineBackgrounds = leftLines
	ms.resultEd.LineBackgrounds = resLines
	ms.rightEd.LineBackgrounds = rightLines
}

func (a *App) syncConflictFolds(ms *conflictMergeState) {
	if !ms.foldsDirty || !ms.ready {
		return
	}
	ms.foldsDirty = false
	leftBuf, resBuf, rightBuf := ms.leftEd.Buffer, ms.resultEd.Buffer, ms.rightEd.Buffer
	if leftBuf == nil || resBuf == nil || rightBuf == nil {
		return
	}
	leftCount, resCount, rightCount := leftBuf.LineCount(), resBuf.LineCount(), rightBuf.LineCount()
	var leftRepls, resRepls, rightRepls []editor.Replacement
	var leftBlocks, resBlocks, rightBlocks []editor.Block

	for gi := range ms.gaps {
		gap := ms.gaps[gi]
		if gap.expanded {
			continue
		}
		if gap.left.start < 0 || gap.left.end >= leftCount || gap.left.end <= gap.left.start ||
			gap.result.start < 0 || gap.result.end >= resCount || gap.result.end <= gap.result.start ||
			gap.right.start < 0 || gap.right.end >= rightCount || gap.right.end <= gap.right.start {
			continue
		}
		leftRepls = append(leftRepls, editor.Replacement{
			Start: leftBuf.Offset(editor.Pos{Line: gap.left.start, Col: 0}),
			End:   leftBuf.Offset(editor.Pos{Line: gap.left.end, Col: 0}),
		})
		resRepls = append(resRepls, editor.Replacement{
			Start: resBuf.Offset(editor.Pos{Line: gap.result.start, Col: 0}),
			End:   resBuf.Offset(editor.Pos{Line: gap.result.end, Col: 0}),
		})
		rightRepls = append(rightRepls, editor.Replacement{
			Start: rightBuf.Offset(editor.Pos{Line: gap.right.start, Col: 0}),
			End:   rightBuf.Offset(editor.Pos{Line: gap.right.end, Col: 0}),
		})

		gapIdx := gi
		hidden := gap.left.end - gap.left.start
		label := a.tr.Tf("conflict.expandLines", hidden)
		makeBanner := func(side string) func(e ui.Element, _ editor.Block) {
			return func(e ui.Element, _ editor.Block) {
				c := ui.Current()
				t := c.Theme()
				// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
				btn := e.Height(conflictFoldBannerHeight).Padding(0, t.Space(2)).
					Background(style.Palette.Background).Border(1, a.theme.SubtleBorder).
					AlignItems(style.Center).Cursor(style.CursorPointer).
					Role(ui.RoleButton).Label(label)
				if btn.Hovered() {
					btn.Background(style.Palette.SurfaceHover)
				}
				btn.Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Key(fmt.Sprintf("conflict-fold-%s-%d", side, gapIdx)).Style(style.Gap(t.Space(1.5)), style.Align(style.Center)).Children(func() {
						uikit.Icon(icons.UnfoldVertical()).Size(12, 12).TextColor(a.theme.SelectedAccent)
						uikit.Text(label).FontSize(11).TextColor(style.Palette.TextMuted).SingleLine()
					})
				})
				if btn.Clicked() {
					ms.gaps[gapIdx].expanded = true
					ms.foldsDirty = true
					ms.syncFoldBaseline()
				}
			}
		}
		leftBlocks = append(leftBlocks, editor.Block{Line: gap.left.start, Height: conflictFoldBannerHeight, Interactive: true, Label: label, Content: makeBanner("left")})
		resBlocks = append(resBlocks, editor.Block{Line: gap.result.start, Height: conflictFoldBannerHeight, Interactive: true, Label: label, Content: makeBanner("result")})
		rightBlocks = append(rightBlocks, editor.Block{Line: gap.right.start, Height: conflictFoldBannerHeight, Interactive: true, Label: label, Content: makeBanner("right")})
	}
	ms.leftEd.SetReplacements(leftRepls)
	ms.resultEd.SetReplacements(resRepls)
	ms.rightEd.SetReplacements(rightRepls)
	ms.leftEd.SetBlocks(leftBlocks)
	ms.resultEd.SetBlocks(resBlocks)
	ms.rightEd.SetBlocks(rightBlocks)
}

func (ms *conflictMergeState) docHeights() (leftH, resH, rightH, viewH float64) {
	if ms.leftEd.Buffer != nil {
		leftH = ms.leftEd.LineTop(ms.leftEd.Buffer.LineCount())
	}
	if ms.resultEd.Buffer != nil {
		resH = ms.resultEd.LineTop(ms.resultEd.Buffer.LineCount())
	}
	if ms.rightEd.Buffer != nil {
		rightH = ms.rightEd.LineTop(ms.rightEd.Buffer.LineCount())
	}
	viewH = max(ms.resultEd.ViewportHeight(), max(ms.leftEd.ViewportHeight(), ms.rightEd.ViewportHeight()))
	return leftH, resH, rightH, viewH
}

func (ms *conflictMergeState) buildLeftResultAnchors() []diffmodel.ScrollAnchor {
	leftH, resH, _, _ := ms.docHeights()
	anchors := make([]diffmodel.ScrollAnchor, 0, len(ms.resultRanges)*2+2)
	anchors = append(anchors, diffmodel.ScrollAnchor{OldY: 0, NewY: 0})
	for i := range ms.resultRanges {
		anchors = append(anchors,
			diffmodel.ScrollAnchor{OldY: ms.leftEd.LineTop(ms.leftRanges[i].start), NewY: ms.resultEd.LineTop(ms.resultRanges[i].start)},
			diffmodel.ScrollAnchor{OldY: ms.leftEd.LineTop(ms.leftRanges[i].end), NewY: ms.resultEd.LineTop(ms.resultRanges[i].end)},
		)
	}
	anchors = append(anchors, diffmodel.ScrollAnchor{OldY: leftH, NewY: resH})
	return anchors
}

func (ms *conflictMergeState) buildResultRightAnchors() []diffmodel.ScrollAnchor {
	_, resH, rightH, _ := ms.docHeights()
	anchors := make([]diffmodel.ScrollAnchor, 0, len(ms.resultRanges)*2+2)
	anchors = append(anchors, diffmodel.ScrollAnchor{OldY: 0, NewY: 0})
	for i := range ms.resultRanges {
		anchors = append(anchors,
			diffmodel.ScrollAnchor{OldY: ms.resultEd.LineTop(ms.resultRanges[i].start), NewY: ms.rightEd.LineTop(ms.rightRanges[i].start)},
			diffmodel.ScrollAnchor{OldY: ms.resultEd.LineTop(ms.resultRanges[i].end), NewY: ms.rightEd.LineTop(ms.rightRanges[i].end)},
		)
	}
	anchors = append(anchors, diffmodel.ScrollAnchor{OldY: resH, NewY: rightH})
	return anchors
}

func (ms *conflictMergeState) scrollFromResult(targetRes float64) {
	leftH, resH, rightH, vh := ms.docHeights()
	maxLeft := max(0, leftH-vh)
	maxRes := max(0, resH-vh)
	maxRight := max(0, rightH-vh)
	clampedRes := max(0, min(targetRes, maxRes))
	targetLeft := diffmodel.MapAnchorScrollY(ms.buildLeftResultAnchors(), clampedRes, vh, maxRes, maxLeft, false)
	targetRight := diffmodel.MapAnchorScrollY(ms.buildResultRightAnchors(), clampedRes, vh, maxRes, maxRight, true)
	ms.resultEd.SetScrollY(clampedRes)
	ms.leftEd.SetScrollY(targetLeft)
	ms.rightEd.SetScrollY(targetRight)
	ms.lastLeftScrollY = ms.leftEd.ScrollY()
	ms.lastResultScrollY = ms.resultEd.ScrollY()
	ms.lastRightScrollY = ms.rightEd.ScrollY()
}

func (ms *conflictMergeState) scrollFromLeft(targetLeft float64) {
	leftH, resH, _, vh := ms.docHeights()
	maxLeft := max(0, leftH-vh)
	maxRes := max(0, resH-vh)
	clampedLeft := max(0, min(targetLeft, maxLeft))
	targetRes := diffmodel.MapAnchorScrollY(ms.buildLeftResultAnchors(), clampedLeft, vh, maxLeft, maxRes, true)
	ms.scrollFromResult(targetRes)
}

func (ms *conflictMergeState) scrollFromRight(targetRight float64) {
	_, resH, rightH, vh := ms.docHeights()
	maxRes := max(0, resH-vh)
	maxRight := max(0, rightH-vh)
	clampedRight := max(0, min(targetRight, maxRight))
	targetRes := diffmodel.MapAnchorScrollY(ms.buildResultRightAnchors(), clampedRight, vh, maxRight, maxRes, false)
	ms.scrollFromResult(targetRes)
}

func (ms *conflictMergeState) syncScrolls() {
	curLeft := ms.leftEd.ScrollY()
	curRes := ms.resultEd.ScrollY()
	curRight := ms.rightEd.ScrollY()
	leftMoved := math.Abs(curLeft-ms.lastLeftScrollY) > 0.25
	resMoved := math.Abs(curRes-ms.lastResultScrollY) > 0.25
	rightMoved := math.Abs(curRight-ms.lastRightScrollY) > 0.25
	switch {
	case resMoved && !leftMoved && !rightMoved:
		ms.scrollFromResult(curRes)
	case leftMoved && !resMoved && !rightMoved:
		ms.scrollFromLeft(curLeft)
	case rightMoved && !resMoved && !leftMoved:
		ms.scrollFromRight(curRight)
	default:
		ms.lastLeftScrollY = curLeft
		ms.lastResultScrollY = curRes
		ms.lastRightScrollY = curRight
	}
}

func (ms *conflictMergeState) applyPendingScroll() {
	if ms.pendingScrollBlock < 0 || ms.pendingScrollBlock >= len(ms.resultRanges) {
		return
	}
	if ms.resultEd.ViewportHeight() <= 0 {
		return
	}
	idx := ms.pendingScrollBlock
	ms.pendingScrollBlock = -1
	targetY := max(0, ms.resultEd.LineTop(ms.resultRanges[idx].start)-48)
	ms.scrollFromResult(targetY)
}

func conflictBlockAtY(ed *editor.State, ranges []conflictLineRange, y float32) int {
	if ed == nil || ed.Buffer == nil {
		return -1
	}
	scrollY := ed.ScrollY()
	// 优先命中非空冲突块，再命中空侧（删除/纯新增）2px 锚点。
	for _, allowEmpty := range []bool{false, true} {
		for i, rng := range ranges {
			isEmpty := rng.end == rng.start
			if isEmpty != allowEmpty {
				continue
			}
			top := float32(ed.LineTop(rng.start) - scrollY)
			bot := float32(ed.LineTop(rng.end) - scrollY)
			if isEmpty {
				top -= 4
				bot += 6
			}
			if y >= top && y <= bot {
				return i
			}
		}
	}
	return -1
}

func conflictBlockAtGutter(ms *conflictMergeState, gm conflictGutterMetrics, isRight bool, x, y float32) int {
	sideEd := &ms.leftEd
	sideRanges := ms.leftRanges
	if isRight {
		sideEd = &ms.rightEd
		sideRanges = ms.rightRanges
	}
	sideScroll := sideEd.ScrollY()
	resScroll := ms.resultEd.ScrollY()
	for i := range ms.resultRanges {
		sr := sideRanges[i]
		rr := ms.resultRanges[i]
		sTop := float32(sideEd.LineTop(sr.start) - sideScroll)
		sBot := float32(sideEd.LineTop(sr.end) - sideScroll)
		rTop := float32(ms.resultEd.LineTop(rr.start) - resScroll)
		rBot := float32(ms.resultEd.LineTop(rr.end) - resScroll)
		if sr.end == sr.start {
			sTop -= 3
			sBot = sTop + 8
		}
		if rr.end == rr.start {
			rTop -= 3
			rBot = rTop + 8
		}
		var yTop, yBot float32
		switch {
		case x < gm.ribbonX0:
			if isRight {
				yTop, yBot = rTop, rBot
			} else {
				yTop, yBot = sTop, sBot
			}
		case x > gm.ribbonX1:
			if isRight {
				yTop, yBot = sTop, sBot
			} else {
				yTop, yBot = rTop, rBot
			}
		default:
			t := (x - gm.ribbonX0) / max(1, gm.ribbonX1-gm.ribbonX0)
			if isRight {
				yTop = rTop + (sTop-rTop)*t
				yBot = rBot + (sBot-rBot)*t
			} else {
				yTop = sTop + (rTop-sTop)*t
				yBot = sBot + (rBot-sBot)*t
			}
		}
		if y >= yTop-2 && y <= yBot+2 {
			return i
		}
	}
	return -1
}

// paintActiveConflictBlockFrame 在编辑器窗格上绘制当前激活冲突块的 4px 强调竖条与外框。
func paintActiveConflictBlockFrame(pt *ui.Painter, r ui.Rect, ed *editor.State, rng conflictLineRange, barCol, frameCol style.Color, barSide int) {
	if ed == nil || ed.Buffer == nil {
		return
	}
	scrollY := ed.ScrollY()
	y0 := float32(ed.LineTop(rng.start) - scrollY)
	y1 := float32(ed.LineTop(rng.end) - scrollY)
	if rng.end == rng.start {
		if y0 < -4 || y0 > r.H+4 {
			return
		}
		pt.Fill(ui.Rect{X: r.X, Y: r.Y + y0 - 1.5, W: r.W, H: 3}, barCol, 0)
		return
	}
	if y1 < -2 || y0 > r.H+2 {
		return
	}
	cy0 := max(float32(0), y0)
	cy1 := min(r.H, y1)
	if cy1 <= cy0 {
		return
	}
	const barW = float32(4)
	const frameW = float32(1.5)
	if y0 >= -frameW && y0 <= r.H+frameW {
		pt.Fill(ui.Rect{X: r.X, Y: r.Y + y0, W: r.W, H: frameW}, frameCol, 0)
	}
	if y1 >= -frameW && y1 <= r.H+frameW {
		pt.Fill(ui.Rect{X: r.X, Y: r.Y + y1 - frameW, W: r.W, H: frameW}, frameCol, 0)
	}
	switch barSide {
	case -1: // 左栏：左侧 4px 实色竖条
		pt.Fill(ui.Rect{X: r.X, Y: r.Y + cy0, W: barW, H: cy1 - cy0}, barCol, 0)
	case 0: // 结果栏：左侧 4px 实色竖条 + 右侧 1.5px 边框
		pt.Fill(ui.Rect{X: r.X, Y: r.Y + cy0, W: barW, H: cy1 - cy0}, barCol, 0)
		pt.Fill(ui.Rect{X: r.X + r.W - frameW, Y: r.Y + cy0, W: frameW, H: cy1 - cy0}, frameCol, 0)
	case 1: // 右栏：右侧 4px 实色竖条
		pt.Fill(ui.Rect{X: r.X + r.W - barW, Y: r.Y + cy0, W: barW, H: cy1 - cy0}, barCol, 0)
	}
}

func (a *App) renderConflictRibbonGutter(

	p *ProjectUIState,
	d *conflictDocument,
	ms *conflictMergeState,
	pal conflictMergePalette,
	isRight bool,
) {
	s := &p.ConflictUI
	// 1. 计算装订线列宽与悬停光标，绑定滚动/悬停/点击选块输入。
	gm := computeConflictGutterMetrics(ms, isRight)
	key := "conflict-left-gutter"
	gutterTag := -1
	if isRight {
		key = "conflict-right-gutter"
		gutterTag = 1
	}
	// TODO(mygo 1.0): .Width(gm.gutterW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(pal.gutterBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	gutter := ui.Box().Key(key).Style(style.Width(gm.gutterW), style.Height(style.Fill), style.NoShrink(true), style.Overflow(style.Clip), style.Background(pal.gutterBg))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if !gutter.Hovered() && ms.hoveredGutter == gutterTag {
		ms.hoveredBlock = -1
		ms.hoveredGutter = 0
	}
	if ms.hoveredGutter == gutterTag && ms.hoveredBlock >= 0 {
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		gutter.Cursor(style.CursorPointer)
	}
	attachConflictGutterInput(gutter, s, ms, gm, gutterTag, isRight)

	// 2. 绘制左右分割线、行号底色带、激活块外框与三次贝塞尔飘带。
	gutter.Draw(func(pt *ui.Painter, r ui.Rect) {
		drawConflictRibbonGutter(pt, r, d, ms, &pal, gm, s.block, gutterTag, isRight)
	})

	// 3. 在可见视口内绘制行号、冲突行复选框与中央接受箭头按钮。
	gutter.Children(func() {
		vh := float32(max(ms.resultEd.ViewportHeight(), max(ms.leftEd.ViewportHeight(), ms.rightEd.ViewportHeight())))
		if vh <= 0 {
			vh = 480
		}
		if !isRight {
			a.renderConflictGutterLineNums(ms, "left", &ms.leftEd, gm.leftNumX, gm.numW, vh)
			a.renderConflictGutterLineNums(ms, "res", &ms.resultEd, gm.resNumX, gm.numW, vh)
		} else {
			a.renderConflictGutterLineNums(ms, "right", &ms.rightEd, gm.rightNumX, gm.numW, vh)
		}
		a.renderConflictGutterControls(p, d, ms, &pal, gm, vh, isRight)
	})
}

func attachConflictGutterInput(gutter ui.Element, s *conflictUIState, ms *conflictMergeState, gm conflictGutterMetrics, gutterTag int, isRight bool) {
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	gutter.HandleInput(func(ev ui.InputEvent) bool {
		// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
		switch ev.Kind {
		case ui.InputScroll:
			if ev.DY != 0 {
				ms.scrollFromResult(ms.resultEd.ScrollY() + float64(ev.DY))
				return true
			}
		case ui.InputPointerMove:
			ms.hoveredGutter = gutterTag
			ms.hoveredBlock = conflictBlockAtGutter(ms, gm, isRight, ev.X, ev.Y)
		case ui.InputPointerDown:
			if ev.Button == 0 {
				if idx := conflictBlockAtGutter(ms, gm, isRight, ev.X, ev.Y); idx >= 0 && s.block != idx {
					s.block = idx
					s.err = ""
					ms.highlightsDirty = true
				}
			}
		}
		return false
	})
}

func drawConflictRibbonGutter(
	pt *ui.Painter,
	r ui.Rect,
	d *conflictDocument,
	ms *conflictMergeState,
	pal *conflictMergePalette,
	gm conflictGutterMetrics,
	activeBlock, gutterTag int,
	isRight bool,
) {
	pt.Line(r.X+0.5, r.Y, r.X+0.5, r.Y+r.H, 1, pal.border)
	pt.Line(r.X+r.W-0.5, r.Y, r.X+r.W-0.5, r.Y+r.H, 1, pal.border)

	resScroll := ms.resultEd.ScrollY()
	sideEd := &ms.leftEd
	sideRanges := ms.leftRanges
	if isRight {
		sideEd = &ms.rightEd
		sideRanges = ms.rightRanges
	}
	sideScroll := sideEd.ScrollY()
	x0 := r.X + gm.ribbonX0
	x1 := r.X + gm.ribbonX1
	dx := (x1 - x0) * 0.55

	for i := range d.blocks {
		b := &d.blocks[i]
		sr := sideRanges[i]
		rr := ms.resultRanges[i]
		sTop := float32(sideEd.LineTop(sr.start) - sideScroll)
		sBot := float32(sideEd.LineTop(sr.end) - sideScroll)
		rTop := float32(ms.resultEd.LineTop(rr.start) - resScroll)
		rBot := float32(ms.resultEd.LineTop(rr.end) - resScroll)
		if sr.end == sr.start {
			sBot = sTop + 2
		}
		if rr.end == rr.start {
			rBot = rTop + 2
		}
		if sBot < -4 && rBot < -4 {
			continue
		}
		if sTop > r.H+4 && rTop > r.H+4 {
			continue
		}

		isActive := i == activeBlock
		isHovered := ms.hoveredGutter == gutterTag && ms.hoveredBlock == i && !isActive
		gutCol, ribFill, ribStroke, frameCol := conflictRibbonColors(pal, isRight, b.done, isActive, isHovered)

		// 左侧装订线左端为 Left、右端为 Result；右侧装订线左端为 Result、右端为 Right。
		y0Top, y0Bot := sTop, sBot
		y1Top, y1Bot := rTop, rBot
		if isRight {
			y0Top, y0Bot = rTop, rBot
			y1Top, y1Bot = sTop, sBot
		}
		const frameW = float32(1.5)
		if isRight {
			if sr.end > sr.start {
				pt.Fill(ui.Rect{X: x1, Y: r.Y + sTop, W: r.W - gm.ribbonX1 - 1, H: max(1, sBot-sTop)}, gutCol, 0)
				if isActive {
					pt.Fill(ui.Rect{X: x1, Y: r.Y + sTop, W: r.W - gm.ribbonX1, H: frameW}, frameCol, 0)
					pt.Fill(ui.Rect{X: x1, Y: r.Y + sBot - frameW, W: r.W - gm.ribbonX1, H: frameW}, frameCol, 0)
				}
			} else {
				pt.Fill(ui.Rect{X: x1, Y: r.Y + sTop, W: r.W - gm.ribbonX1 - 1, H: 2}, ribStroke, 0)
			}
		} else {
			if sr.end > sr.start {
				pt.Fill(ui.Rect{X: r.X + 1, Y: r.Y + sTop, W: gm.ribbonX0 - 1, H: max(1, sBot-sTop)}, gutCol, 0)
				if isActive {
					pt.Fill(ui.Rect{X: r.X, Y: r.Y + sTop, W: gm.ribbonX0, H: frameW}, frameCol, 0)
					pt.Fill(ui.Rect{X: r.X, Y: r.Y + sBot - frameW, W: gm.ribbonX0, H: frameW}, frameCol, 0)
				}
			} else {
				pt.Fill(ui.Rect{X: r.X + 1, Y: r.Y + sTop, W: gm.ribbonX0 - 1, H: 2}, ribStroke, 0)
			}
			if rr.end > rr.start {
				pt.Fill(ui.Rect{X: x1, Y: r.Y + rTop, W: r.W - gm.ribbonX1 - 1, H: max(1, rBot-rTop)}, gutCol, 0)
				if isActive {
					resFrame := pal.resultMark
					if b.done {
						resFrame = pal.resolvedActiveFrame
					}
					pt.Fill(ui.Rect{X: x1, Y: r.Y + rTop, W: r.W - gm.ribbonX1, H: frameW}, resFrame, 0)
					pt.Fill(ui.Rect{X: x1, Y: r.Y + rBot - frameW, W: r.W - gm.ribbonX1, H: frameW}, resFrame, 0)
				}
			} else {
				pt.Fill(ui.Rect{X: x1, Y: r.Y + rTop, W: r.W - gm.ribbonX1 - 1, H: 2}, ribStroke, 0)
			}
		}

		var band ui.Path
		band.MoveTo(x0, r.Y+y0Top).
			CubeTo(x0+dx, r.Y+y0Top, x1-dx, r.Y+y1Top, x1, r.Y+y1Top).
			LineTo(x1, r.Y+y1Bot).
			CubeTo(x1-dx, r.Y+y1Bot, x0+dx, r.Y+y0Bot, x0, r.Y+y0Bot).
			Close()
		pt.FillPath(&band, ribFill)

		var topCurve, botCurve ui.Path
		topCurve.MoveTo(x0, r.Y+y0Top).CubeTo(x0+dx, r.Y+y0Top, x1-dx, r.Y+y1Top, x1, r.Y+y1Top)
		botCurve.MoveTo(x0, r.Y+y0Bot).CubeTo(x0+dx, r.Y+y0Bot, x1-dx, r.Y+y1Bot, x1, r.Y+y1Bot)
		strokeW := float32(1)
		if isActive {
			strokeW = 1.6
			if !b.done {
				strokeW = 2.2
			}
		}
		pt.StrokePath(&topCurve, strokeW, ribStroke)
		pt.StrokePath(&botCurve, strokeW, ribStroke)
	}
}

func conflictRibbonColors(pal *conflictMergePalette, isRight, done, isActive, isHovered bool) (gutCol, ribFill, ribStroke, frameCol style.Color) {
	if !isRight {
		gutCol, ribFill, ribStroke, frameCol = pal.leftGutter, pal.leftRibbon, pal.leftStroke, pal.leftMark
		if isActive {
			gutCol, ribFill, ribStroke = pal.leftGutterActive, pal.leftRibbonActive, pal.leftStrokeActive
		}
	} else {
		gutCol, ribFill, ribStroke, frameCol = pal.rightGutter, pal.rightRibbon, pal.rightStroke, pal.rightMark
		if isActive {
			gutCol, ribFill, ribStroke = pal.rightGutterActive, pal.rightRibbonActive, pal.rightStrokeActive
		}
	}
	if done {
		gutCol, ribFill, ribStroke = pal.resolvedGutter, pal.resolvedRibbon, pal.resolvedStroke
		if isActive {
			frameCol, ribStroke = pal.resolvedActiveFrame, pal.resolvedActiveBar
		}
	} else if isHovered {
		ribFill = ribFill.Alpha(min(float32(1), float32(ribFill.A)/255+0.12))
		ribStroke = ribStroke.Alpha(min(float32(1), float32(ribStroke.A)/255+0.25))
	}
	return gutCol, ribFill, ribStroke, frameCol
}

func (a *App) renderConflictGutterLineNums(ms *conflictMergeState, tag string, ed *editor.State, leftX, numW, vh float32) {
	if ed.Buffer == nil {
		return
	}

	numFontSize := max(float32(10.5), a.theme.MonoFont.Size-1)
	lineCount := ed.Buffer.LineCount()
	scrollY := ed.ScrollY()
	first, last := splitVisibleLineRange(ed, lineCount, scrollY, float64(vh))
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for i := first; i <= last; i++ {
		if conflictLineInCollapsedGap(ms.gaps, tag, i) {
			continue
		}
		top := ed.LineTop(i)
		rowH := float32(ed.LineTop(i+1) - top)
		if rowH <= 0.5 {
			continue
		}
		y := float32(top - scrollY)
		if y+rowH < -2 || y > vh+2 {
			continue
		}
		// TODO(mygo 1.0): .Top(y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(rowH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key(fmt.Sprintf("conflict-%s-ln-%d", tag, i)).
			Style(style.Position(style.Absolute), style.Left(leftX), style.Top(y), style.Width(numW), style.Height(rowH), style.Justify(style.End), style.Align(style.Center), style.Padding(0, 4, 0, 2)).
			Children(func() {
				uikit.Text(strconv.Itoa(i + 1)).
					Font(a.theme.MonoFont.Family).FontSize(numFontSize).
					TextColor(style.Palette.TextMuted).SingleLine()
			})
	}
}

// conflictLineInCollapsedGap 保持与原实现一致的线性扫描语义。
func conflictLineInCollapsedGap(gaps []conflictCommonGap, tag string, line int) bool {
	for _, g := range gaps {
		if g.expanded {
			continue
		}
		gr := g.left
		switch tag {
		case "res":
			gr = g.result
		case "right":
			gr = g.right
		}
		if line >= gr.start && line < gr.end {
			return true
		}
	}
	return false
}

func (a *App) renderConflictGutterControls(

	p *ProjectUIState,
	d *conflictDocument,
	ms *conflictMergeState,
	pal *conflictMergePalette,
	gm conflictGutterMetrics,
	vh float32,
	isRight bool,
) {
	c := ui.Current()
	t := c.Theme()
	s := &p.ConflictUI
	sideEd := &ms.leftEd
	sideRanges := ms.leftRanges
	chkX := gm.leftChkX
	chkKeyPrefix := "conflict-left-chk"
	chkLabelKey := "conflict.selectLeftLine"
	btnTip := a.tr.T("conflict.acceptLeftTip")
	btnKeyPrefix := "conflict-apply-left"
	btnIcon := icons.ChevronsRight()
	accentCol := pal.leftMark
	if isRight {
		sideEd = &ms.rightEd
		sideRanges = ms.rightRanges
		chkX = gm.rightChkX
		chkKeyPrefix = "conflict-right-chk"
		chkLabelKey = "conflict.selectRightLine"
		btnTip = a.tr.T("conflict.acceptRightTip")
		btnKeyPrefix = "conflict-apply-right"
		btnIcon = icons.ChevronsLeft()
		accentCol = pal.rightMark
	}
	sideScroll := sideEd.ScrollY()
	resScroll := ms.resultEd.ScrollY()
	locked := s.busy || p.writing || p.guardOps > 0

	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for i := range d.blocks {
		blockIdx := i
		b := &d.blocks[i]
		sr := sideRanges[i]
		rr := ms.resultRanges[i]
		sTop := float32(sideEd.LineTop(sr.start) - sideScroll)
		sBot := float32(sideEd.LineTop(sr.end) - sideScroll)
		rTop := float32(ms.resultEd.LineTop(rr.start) - resScroll)
		rBot := float32(ms.resultEd.LineTop(rr.end) - resScroll)
		if sBot < -24 && rBot < -24 {
			continue
		}
		if sTop > vh+24 && rTop > vh+24 {
			continue
		}

		// 冲突行逐行勾选框
		flags := b.leftSelected
		if isRight {
			flags = b.rightSelected
		}
		for lineOff := 0; lineOff < sr.end-sr.start && lineOff < len(flags); lineOff++ {
			bufLine := sr.start + lineOff
			top := sideEd.LineTop(bufLine)
			rowH := float32(sideEd.LineTop(bufLine+1) - top)
			if rowH <= 0.5 {
				continue
			}
			y := float32(top - sideScroll)
			if y+rowH < -2 || y > vh+2 {
				continue
			}
			li := lineOff
			renderConflictGutterCheckbox(
				fmt.Sprintf("%s-%d-%d", chkKeyPrefix, blockIdx, li),
				a.tr.Tf(chkLabelKey, bufLine+1),
				chkX, y, gm.chkW-2, rowH,
				flags[li], locked, accentCol, t,
				func() {
					ms.recordUndo(d, blockIdx)
					b.toggleLine(isRight, li)
					s.block = blockIdx
					s.err = ""
					ms.highlightsDirty = true
					ms.syncBaseline(d, s.block)
				},
			)
		}

		// 中央 » / « 箭头按钮：该侧有勾选行时应用选中行，无勾选行时接受整块。
		anchorY := max(sTop, rTop)
		if anchorY > vh-20 {
			anchorY = min(sTop, rTop)
		}
		if anchorY < -18 || anchorY > vh {
			continue
		}
		tip := btnTip
		if b.hasSelected(isRight) {
			if isRight {
				tip = a.tr.T("conflict.applyRight")
			} else {
				tip = a.tr.T("conflict.applyLeft")
			}
		}
		btnY := max(float32(1), min(anchorY, vh-19))
		btnX := gm.ribbonX0 + (gm.ribbonW-20)/2
		// TODO(mygo 1.0): .Left(btnX) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(btnY) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		btn := ui.Box().Key(fmt.Sprintf("%s-%d", btnKeyPrefix, blockIdx)).
			Style(style.Position(style.Absolute), style.Left(btnX), style.Top(btnY), style.Width(20), style.Height(18), style.Align(style.Center), style.Justify(style.Center), style.Radius(4)).Focusable().Role(ui.RoleButton).
			Label(fmt.Sprintf("%s #%d", tip, blockIdx+1)).
			Tooltip(tip)
		if !locked {
			// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
			btn.Cursor(style.CursorPointer)
			// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			switch {
			case btn.Pressed():
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				btn.Background(style.Palette.SurfacePressed)
			case btn.Hovered():
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				btn.Background(style.Palette.SurfaceHover)
			case blockIdx == s.block && !b.done:
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				btn.Background(accentCol.Alpha(0.18)).Border(1, accentCol.Alpha(0.65))
			}
		}
		iconCol := accentCol
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if (b.done && !btn.Hovered()) || locked {
			iconCol = style.Palette.TextMuted
		}
		btn.Children(func() {
			uikit.Icon(btnIcon).Size(12, 12).TextColor(iconCol)
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if !locked && btn.Clicked() {
			if b.hasSelected(isRight) {
				ms.recordUndo(d, blockIdx)
				if text, ok := b.applySelectedLines(isRight); ok {
					ms.replaceResultBlock(d, blockIdx, text)
				}
			} else if d.isMultiSided() {
				sideIdx := b.leftSideIdx
				if isRight {
					sideIdx = b.rightSideIdx
				}
				ms.recordUndo(d, blockIdx)
				b.acceptSide(sideIdx)
				ms.replaceResultBlock(d, blockIdx, bufferText(b.result.Buffer))
			} else {
				src := &b.left
				if isRight {
					src = &b.right
				}
				ms.recordUndo(d, blockIdx)
				b.accept(src)
				ms.replaceResultBlock(d, blockIdx, bufferText(src.Buffer))
			}
			s.block = blockIdx
			s.err = ""
			ms.syncBaseline(d, s.block)
		}
	}
}

func renderConflictGutterCheckbox(

	cbKey, label string,
	leftX, topY, width, rowH float32,
	checked, locked bool,
	accentCol style.Color,
	t *ui.Theme,
	onToggle func(),
) {
	val := checked
	// TODO(mygo 1.0): ui.CheckboxBase takes a signal in 1.0, not a pointer: keep val in a *ui.Signal and pass it
	cb := ui.CheckboxBase(&val).Key(cbKey).
		Style(style.Position(style.Absolute), style.Left(leftX), style.Top(topY), style.Width(width), style.Height(rowH), style.Align(style.Center), style.Justify(style.Center)).FocusRing(false).Disabled(locked).Label(label)
	if !locked {
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		cb.Cursor(style.CursorPointer)
	}
	renderGutterCheckboxVisual(cb, val, cb.FocusVisible(), accentCol, t)
	cb.OnClick(onToggle)
}
