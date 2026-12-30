package uiapp

import (
	"fmt"
	"math"
	"sort"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/icons"
	"jjgo/internal/uiapp/diffmodel"
	"jjgo/internal/uikit"
)

const (
	splitDiffFoldBannerHeight float32 = 24
	splitDiffHunkBannerHeight float32 = 22
	splitDiffOverviewWidth    float32 = 10
)

type splitScrollAnchor struct {
	valid        bool
	hasLine      bool
	oldLine      int
	lineOffset   float64
	fallbackOldY float64
}

// splitDiffState 持有 GoLand 风格双栏平滑 Diff 视图的跨帧持久状态。
// 不存储任何 ui.Element 或 *ui.Context，遵守 MyGo 生命周期约束。
type splitDiffState struct {
	model           diffmodel.Model
	modelLoaded     bool
	oldEd           editor.State
	newEd           editor.State
	lastOldScrollY  float64
	lastNewScrollY  float64
	pendingAnchor   splitScrollAnchor
	overviewHeight  float32
	curChunk        int
	wantFocus       bool
	themeDark       bool
	themeBg         style.Color
	themeAdded      style.Color
	themeDeleted    style.Color
	themeModified   style.Color
	highlightsDirty bool
	foldsDirty      bool
}

func (s *splitDiffState) reset() {
	*s = splitDiffState{}
}

func (s *splitDiffState) ready() bool {
	return s != nil && s.modelLoaded && len(s.model.Patch.Hunks) > 0
}

func (s *splitDiffState) hasCollapsibleGaps() bool {
	return s.ready() && s.model.FullFile && len(s.model.Gaps) > 0
}

func (s *splitDiffState) allGapsExpanded() bool {
	if !s.hasCollapsibleGaps() {
		return true
	}
	for _, g := range s.model.Gaps {
		if !g.Expanded {
			return false
		}
	}
	return true
}

func (s *splitDiffState) setAllGapsExpanded(expanded bool) {
	if !s.hasCollapsibleGaps() {
		return
	}
	changed := false
	for i := range s.model.Gaps {
		if s.model.Gaps[i].Expanded != expanded {
			s.model.Gaps[i].Expanded = expanded
			changed = true
		}
	}
	if changed {
		s.foldsDirty = true
	}
}

func (s *splitDiffState) setModel(m diffmodel.Model) {
	oldBuf := editor.NewBuffer(m.OldText)
	newBuf := editor.NewBuffer(m.NewText)
	if lang := editor.LanguageFor(m.FilePath); lang != nil {
		oldBuf.SetLanguage(lang)
		newBuf.SetLanguage(lang)
	}
	s.model = m
	s.modelLoaded = true
	s.oldEd = editor.State{
		Buffer:          oldBuf,
		ReadOnly:        true,
		LineNumbers:     editor.LineNumbersOff,
		NoFolding:       true,
		NoActiveLine:    true,
		NoScrollbars:    true,
		NoScrollPastEnd: true,
		CursorShape:     editor.CursorNone,
		Label:           "Original file",
	}
	s.newEd = editor.State{
		Buffer:          newBuf,
		ReadOnly:        true,
		LineNumbers:     editor.LineNumbersOff,
		NoFolding:       true,
		NoActiveLine:    true,
		KeepScrollbars:  true,
		NoScrollPastEnd: true,
		CursorShape:     editor.CursorNone,
		Label:           "Modified file",
	}
	s.lastOldScrollY = 0
	s.lastNewScrollY = 0
	s.pendingAnchor = splitScrollAnchor{}
	s.curChunk = 0
	s.highlightsDirty = true
	s.foldsDirty = true
}

// updateModelPreservingView 原地增量更新同一文件的双栏 Diff 模型，
// 复用编辑器实例（经 Buffer.Reset 增量变更）、锚定左侧旧文件视口位置、继承展开状态，
// 并将 keepExpandedOldRanges 覆盖到的折叠区保持展开，避免还原后页面闪烁、跳顶或突然缩拢。
func (s *splitDiffState) updateModelPreservingView(m diffmodel.Model, keepExpandedOldRanges [][2]int) {
	if !s.ready() || s.model.FilePath != m.FilePath || s.oldEd.Buffer == nil || s.newEd.Buffer == nil {
		s.setModel(m)
		return
	}

	oldScroll := s.oldEd.ScrollY()
	vh := max(1.0, max(s.oldEd.ViewportHeight(), s.newEd.ViewportHeight()))
	firstVis, lastVis := splitVisibleLineRange(&s.oldEd, s.model.OldLineCount, oldScroll, vh)
	anchor := splitScrollAnchor{
		valid:        true,
		fallbackOldY: oldScroll,
	}
	for i := firstVis; i <= lastVis; i++ {
		top := s.oldEd.LineTop(i)
		rowH := s.oldEd.LineTop(i+1) - top
		if rowH > 0.5 {
			anchor.hasLine = true
			anchor.oldLine = i
			anchor.lineOffset = top - oldScroll
			break
		}
	}

	if m.FullFile && len(m.Gaps) > 0 {
		for gi := range m.Gaps {
			g := &m.Gaps[gi]
			if s.model.FullFile {
				for _, og := range s.model.Gaps {
					if og.Expanded && og.OldStart < g.OldEnd && g.OldStart < og.OldEnd {
						g.Expanded = true
						break
					}
				}
			}
			if !g.Expanded {
				for _, r := range keepExpandedOldRanges {
					if r[0] <= g.OldEnd && r[1] >= g.OldStart {
						g.Expanded = true
						break
					}
				}
			}
		}
	}

	if s.model.OldText != m.OldText {
		s.oldEd.Buffer.Reset(m.OldText)
	}
	if s.model.NewText != m.NewText {
		s.newEd.Buffer.Reset(m.NewText)
	}
	s.model = m
	s.modelLoaded = true
	if s.curChunk >= len(m.Chunks) {
		s.curChunk = max(0, len(m.Chunks)-1)
	}
	s.pendingAnchor = anchor
	s.highlightsDirty = true
	s.foldsDirty = true
}

func (s *splitDiffState) applyPendingAnchor() {
	if !s.pendingAnchor.valid || !s.ready() {
		return
	}
	pa := s.pendingAnchor
	s.pendingAnchor = splitScrollAnchor{}
	var targetOld float64
	if pa.hasLine && pa.oldLine >= 0 && pa.oldLine < s.model.OldLineCount {
		targetOld = max(0, s.oldEd.LineTop(pa.oldLine)-pa.lineOffset)
	} else {
		targetOld = pa.fallbackOldY
	}
	s.scrollFromOld(targetOld)
}

func (s *splitDiffState) docHeights() (oldH, newH, viewH float64) {
	if !s.ready() {
		return 0, 0, 0
	}
	oldCount := 0
	if s.oldEd.Buffer != nil {
		oldCount = s.oldEd.Buffer.LineCount()
	}
	newCount := 0
	if s.newEd.Buffer != nil {
		newCount = s.newEd.Buffer.LineCount()
	}
	oldH = s.oldEd.LineTop(oldCount)
	newH = s.newEd.LineTop(newCount)
	viewH = max(s.newEd.ViewportHeight(), s.oldEd.ViewportHeight())
	return oldH, newH, viewH
}

func (s *splitDiffState) buildAnchors() []diffmodel.ScrollAnchor {
	oldH, newH, _ := s.docHeights()
	anchors := make([]diffmodel.ScrollAnchor, 0, len(s.model.Chunks)*2+2)
	anchors = append(anchors, diffmodel.ScrollAnchor{OldY: 0, NewY: 0})
	for _, ch := range s.model.Chunks {
		anchors = append(anchors,
			diffmodel.ScrollAnchor{OldY: s.oldEd.LineTop(ch.OldStart), NewY: s.newEd.LineTop(ch.NewStart)},
			diffmodel.ScrollAnchor{OldY: s.oldEd.LineTop(ch.OldEnd), NewY: s.newEd.LineTop(ch.NewEnd)},
		)
	}
	anchors = append(anchors, diffmodel.ScrollAnchor{OldY: oldH, NewY: newH})
	return anchors
}

func (s *splitDiffState) scrollFromOld(targetOld float64) {
	if !s.ready() {
		return
	}
	oldH, newH, vh := s.docHeights()
	maxOld := max(0, oldH-vh)
	maxNew := max(0, newH-vh)
	clampedOld := max(0, min(targetOld, maxOld))
	targetNew := diffmodel.MapAnchorScrollY(s.buildAnchors(), clampedOld, vh, maxOld, maxNew, true)
	s.oldEd.SetScrollY(clampedOld)
	s.newEd.SetScrollY(targetNew)
	s.lastOldScrollY = s.oldEd.ScrollY()
	s.lastNewScrollY = s.newEd.ScrollY()
}

func (s *splitDiffState) scrollFromNew(targetNew float64) {
	if !s.ready() {
		return
	}
	oldH, newH, vh := s.docHeights()
	maxOld := max(0, oldH-vh)
	maxNew := max(0, newH-vh)
	clampedNew := max(0, min(targetNew, maxNew))
	targetOld := diffmodel.MapAnchorScrollY(s.buildAnchors(), clampedNew, vh, maxNew, maxOld, false)
	s.newEd.SetScrollY(clampedNew)
	s.oldEd.SetScrollY(targetOld)
	s.lastOldScrollY = s.oldEd.ScrollY()
	s.lastNewScrollY = s.newEd.ScrollY()
}

func (s *splitDiffState) syncScrolls() {
	if !s.ready() {
		return
	}
	curOld := s.oldEd.ScrollY()
	curNew := s.newEd.ScrollY()
	oldMoved := math.Abs(curOld-s.lastOldScrollY) > 0.25
	newMoved := math.Abs(curNew-s.lastNewScrollY) > 0.25
	switch {
	case newMoved && !oldMoved:
		s.scrollFromNew(curNew)
	case oldMoved && !newMoved:
		s.scrollFromOld(curOld)
	default:
		s.lastOldScrollY = curOld
		s.lastNewScrollY = curNew
	}
}

func (s *splitDiffState) stepChunk(delta int) {
	if !s.ready() || len(s.model.Chunks) == 0 {
		return
	}
	next := s.curChunk + delta
	if next < 0 {
		next = len(s.model.Chunks) - 1
	} else if next >= len(s.model.Chunks) {
		next = 0
	}
	s.goToChunk(next)
}

func (s *splitDiffState) goToChunk(idx int) {
	if !s.ready() || len(s.model.Chunks) == 0 {
		return
	}
	idx = max(0, min(idx, len(s.model.Chunks)-1))
	s.curChunk = idx
	ch := s.model.Chunks[idx]
	_, _, vh := s.docHeights()
	margin := max(24, vh*0.25)
	if ch.NewEnd > ch.NewStart {
		s.scrollFromNew(max(0, s.newEd.LineTop(ch.NewStart)-margin))
	} else {
		s.scrollFromOld(max(0, s.oldEd.LineTop(ch.OldStart)-margin))
	}
	s.wantFocus = true
}

type splitDiffPalette struct {
	bg          style.Color
	gutterBg    style.Color
	border      style.Color
	addedLine   style.Color
	deletedLine style.Color
	modLine     style.Color
	addedGutter style.Color
	deletedGut  style.Color
	modGutter   style.Color
	addedRibbon style.Color
	deletedRib  style.Color
	modRibbon   style.Color
	addedStroke style.Color
	deletedStrk style.Color
	modStroke   style.Color
	addedWord   style.Color
	deletedWord style.Color
	modOldWord  style.Color
	modNewWord  style.Color
	addedMark   style.Color
	deletedMark style.Color
	modMark     style.Color
}

func blendOverBG(bg, fg style.Color, t float32) style.Color {
	mix := func(a, b uint8) uint8 {
		v := float32(a)*(1-t) + float32(b)*t
		if v < 0 {
			v = 0
		} else if v > 255 {
			v = 255
		}
		return uint8(v + 0.5)
	}
	// TODO(mygo 1.0): style.Color{…} literals are ignored by style attributes in 1.0 (unexported set flag): use s.RGB, s.RGBA or s.Hex
	return style.Color{R: mix(bg.R, fg.R), G: mix(bg.G, fg.G), B: mix(bg.B, fg.B), A: 255}
}

func (a *App) buildSplitDiffPalette() splitDiffPalette {
	c := ui.Current()
	t := c.Theme()
	bg := style.Palette.Surface
	if a.theme.Editor != nil && a.theme.Editor.Background.A > 0 {
		bg = a.theme.Editor.Background
	}
	addC := a.theme.Added
	delC := a.theme.Deleted
	modC := a.theme.Modified
	if modC.A == 0 {
		modC = style.Palette.Accent
	}
	lineA, gutA, ribA, strkA, wordA := float32(0.13), float32(0.10), float32(0.18), float32(0.42), float32(0.22)
	if t.Dark {
		lineA, gutA, ribA, strkA, wordA = 0.20, 0.16, 0.24, 0.50, 0.30
	}
	return splitDiffPalette{
		bg:          bg,
		gutterBg:    blendOverBG(bg, style.Palette.Background, 0.45),
		border:      a.theme.SubtleBorder,
		addedLine:   blendOverBG(bg, addC, lineA),
		deletedLine: blendOverBG(bg, delC, lineA),
		modLine:     blendOverBG(bg, modC, lineA),
		addedGutter: blendOverBG(bg, addC, gutA),
		deletedGut:  blendOverBG(bg, delC, gutA),
		modGutter:   blendOverBG(bg, modC, gutA),
		addedRibbon: addC.Alpha(ribA),
		deletedRib:  delC.Alpha(ribA),
		modRibbon:   modC.Alpha(ribA),
		addedStroke: addC.Alpha(strkA),
		deletedStrk: delC.Alpha(strkA),
		modStroke:   modC.Alpha(strkA),
		addedWord:   addC.Alpha(wordA),
		deletedWord: delC.Alpha(wordA),
		modOldWord:  modC.Alpha(wordA),
		modNewWord:  modC.Alpha(wordA),
		addedMark:   addC,
		deletedMark: delC,
		modMark:     modC,
	}
}

func (p splitDiffPalette) chunkColors(kind diffmodel.ChunkKind) (line, gutter, ribbon, stroke, mark style.Color) {
	switch kind {
	case diffmodel.ChunkAdded:
		return p.addedLine, p.addedGutter, p.addedRibbon, p.addedStroke, p.addedMark
	case diffmodel.ChunkDeleted:
		return p.deletedLine, p.deletedGut, p.deletedRib, p.deletedStrk, p.deletedMark
	default:
		return p.modLine, p.modGutter, p.modRibbon, p.modStroke, p.modMark
	}
}

func (s *splitDiffState) syncHighlights(pal splitDiffPalette, dark bool) {
	if !s.highlightsDirty && s.themeDark == dark && s.themeBg == pal.bg &&
		s.themeAdded == pal.addedMark && s.themeDeleted == pal.deletedMark && s.themeModified == pal.modMark {
		return
	}
	s.themeDark = dark
	s.themeBg = pal.bg
	s.themeAdded = pal.addedMark
	s.themeDeleted = pal.deletedMark
	s.themeModified = pal.modMark
	s.highlightsDirty = false

	var oldLines, newLines []editor.LineBackground
	var oldWords, newWords []editor.TextBackground
	oldBuf := s.oldEd.Buffer
	newBuf := s.newEd.Buffer

	for _, ch := range s.model.Chunks {
		lineCol, _, _, _, _ := pal.chunkColors(ch.Kind)
		if ch.OldEnd > ch.OldStart {
			oldLines = append(oldLines, editor.LineBackground{
				First: ch.OldStart,
				Last:  ch.OldEnd - 1,
				Color: lineCol,
			})
		}
		if ch.NewEnd > ch.NewStart {
			newLines = append(newLines, editor.LineBackground{
				First: ch.NewStart,
				Last:  ch.NewEnd - 1,
				Color: lineCol,
			})
		}
		if oldBuf != nil {
			n := oldBuf.LineCount()
			for _, ws := range ch.OldWords {
				if ws.Line < 0 || ws.Line >= n {
					continue
				}
				ls := oldBuf.Offset(editor.Pos{Line: ws.Line, Col: 0})
				le := ls + len(oldBuf.Line(ws.Line))
				start := ls + ws.Start
				end := min(ls+ws.End, le)
				if end > start {
					oldWords = append(oldWords, editor.TextBackground{Start: start, End: end, Color: pal.modOldWord})
				}
			}
		}
		if newBuf != nil {
			n := newBuf.LineCount()
			for _, ws := range ch.NewWords {
				if ws.Line < 0 || ws.Line >= n {
					continue
				}
				ls := newBuf.Offset(editor.Pos{Line: ws.Line, Col: 0})
				le := ls + len(newBuf.Line(ws.Line))
				start := ls + ws.Start
				end := min(ls+ws.End, le)
				if end > start {
					newWords = append(newWords, editor.TextBackground{Start: start, End: end, Color: pal.modNewWord})
				}
			}
		}
	}

	s.oldEd.LineBackgrounds = oldLines
	s.newEd.LineBackgrounds = newLines
	s.oldEd.TextBackgrounds = oldWords
	s.newEd.TextBackgrounds = newWords
}

func (a *App) syncSplitDiffFolds(s *splitDiffState) {
	if !s.foldsDirty || !s.ready() {
		return
	}
	s.foldsDirty = false
	oldBuf := s.oldEd.Buffer
	newBuf := s.newEd.Buffer
	if oldBuf == nil || newBuf == nil {
		return
	}
	oldCount := oldBuf.LineCount()
	newCount := newBuf.LineCount()

	// 1. 紧凑补丁模式：清除折叠替换并仅挂载 hunk 标题横幅块。
	if !s.model.FullFile {
		a.syncCompactSplitDiffHeaders(s, oldCount, newCount)
		return
	}
	// 2. 全文模式：为未展开公共间隙生成替换区间与可点击展开横幅。
	a.syncFullFileSplitDiffGaps(s, oldBuf, newBuf, oldCount, newCount)
}

func (a *App) syncCompactSplitDiffHeaders(s *splitDiffState, oldCount, newCount int) {
	s.oldEd.SetReplacements(nil)
	s.newEd.SetReplacements(nil)
	var oldBlocks, newBlocks []editor.Block
	for _, hdr := range s.model.CompactHeaders {
		text := hdr.Text
		buildBanner := func(e ui.Element, _ editor.Block) {
			c := ui.Current()
			t := c.Theme()
			// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
			e.Height(splitDiffHunkBannerHeight).Padding(0, t.Space(2)).
				Background(style.Palette.Background).Border(1, a.theme.SubtleBorder).
				AlignItems(style.Center).Children(func() {
				uikit.Text(text).Font(a.theme.MonoFont.Family).FontSize(11).TextColor(style.Palette.TextMuted).SingleLine().Ellipsis("…")
			})
		}
		if hdr.OldLine >= 0 && hdr.OldLine < oldCount {
			oldBlocks = append(oldBlocks, editor.Block{
				Line:    hdr.OldLine,
				Above:   true,
				Height:  splitDiffHunkBannerHeight,
				Content: buildBanner,
				Label:   text,
			})
		}
		if hdr.NewLine >= 0 && hdr.NewLine < newCount {
			newBlocks = append(newBlocks, editor.Block{
				Line:    hdr.NewLine,
				Above:   true,
				Height:  splitDiffHunkBannerHeight,
				Content: buildBanner,
				Label:   text,
			})
		}
	}
	s.oldEd.SetBlocks(oldBlocks)
	s.newEd.SetBlocks(newBlocks)
}

func (a *App) syncFullFileSplitDiffGaps(s *splitDiffState, oldBuf, newBuf *editor.Buffer, oldCount, newCount int) {
	var oldRepls, newRepls []editor.Replacement
	var oldBlocks, newBlocks []editor.Block
	for gi := range s.model.Gaps {
		gap := s.model.Gaps[gi]
		if gap.Expanded {
			continue
		}
		if gap.OldStart < 0 || gap.OldEnd >= oldCount || gap.NewStart < 0 || gap.NewEnd >= newCount {
			continue
		}
		oldRepls = append(oldRepls, editor.Replacement{
			Start: oldBuf.Offset(editor.Pos{Line: gap.OldStart, Col: 0}),
			End:   oldBuf.Offset(editor.Pos{Line: gap.OldEnd, Col: 0}),
		})
		newRepls = append(newRepls, editor.Replacement{
			Start: newBuf.Offset(editor.Pos{Line: gap.NewStart, Col: 0}),
			End:   newBuf.Offset(editor.Pos{Line: gap.NewEnd, Col: 0}),
		})

		gapIdx := gi
		label := a.tr.Tf("diff.expand_lines", gap.LineCount())
		makeFoldBlock := func(side string) func(e ui.Element, _ editor.Block) {
			return func(e ui.Element, _ editor.Block) {
				c := ui.Current()
				t := c.Theme()
				// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
				btn := e.Height(splitDiffFoldBannerHeight).Padding(0, t.Space(2)).
					Background(style.Palette.Background).Border(1, a.theme.SubtleBorder).
					AlignItems(style.Center).Cursor(style.CursorPointer).
					Role(ui.RoleButton).Label(label)
				if btn.Hovered() {
					btn.Background(style.Palette.SurfaceHover)
				}
				btn.Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Key(fmt.Sprintf("split-fold-%s-%d", side, gapIdx)).Style(style.Gap(t.Space(1.5)), style.Align(style.Center)).Children(func() {
						uikit.Icon(icons.UnfoldVertical()).Size(12, 12).TextColor(a.theme.SelectedAccent)
						uikit.Text(label).FontSize(11).TextColor(style.Palette.TextMuted).SingleLine()
					})
				})
				if btn.Clicked() {
					s.model.Gaps[gapIdx].Expanded = true
					s.foldsDirty = true
				}
			}
		}
		oldBlocks = append(oldBlocks, editor.Block{
			Line:        gap.OldStart,
			Height:      splitDiffFoldBannerHeight,
			Interactive: true,
			Label:       label,
			Content:     makeFoldBlock("old"),
		})
		newBlocks = append(newBlocks, editor.Block{
			Line:        gap.NewStart,
			Height:      splitDiffFoldBannerHeight,
			Interactive: true,
			Label:       label,
			Content:     makeFoldBlock("new"),
		})
	}
	s.oldEd.SetReplacements(oldRepls)
	s.newEd.SetReplacements(newRepls)
	s.oldEd.SetBlocks(oldBlocks)
	s.newEd.SetBlocks(newBlocks)
}

func splitDiffDigitCount(n int) int {
	if n < 100 {
		return 3
	}
	d := 0
	for n > 0 {
		d++
		n /= 10
	}
	return max(3, d)
}

type splitGutterMetrics struct {
	canPartial bool
	gutterW    float32
	chkW       float32
	numW       float32
	ribbonW    float32
	oldChkX    float32
	oldNumX    float32
	ribbonX0   float32
	ribbonX1   float32
	newNumX    float32
	newChkX    float32
}

func computeSplitGutterMetrics(m diffmodel.Model, canPartial bool) splitGutterMetrics {
	maxNo := max(m.OldLineCount, m.NewLineCount)
	if n := len(m.OldFileNums); n > 0 {
		maxNo = max(maxNo, m.OldFileNums[n-1])
	}
	if n := len(m.NewFileNums); n > 0 {
		maxNo = max(maxNo, m.NewFileNums[n-1])
	}
	digits := splitDiffDigitCount(maxNo)
	numW := float32(digits)*7.5 + 10
	if canPartial {
		const chkW float32 = 20
		const ribbonW float32 = 28
		oldChkX := float32(2)
		oldNumX := chkW
		ribbonX0 := oldNumX + numW + 2
		ribbonX1 := ribbonX0 + ribbonW
		newNumX := ribbonX1 + 2
		newChkX := newNumX + numW + 2
		return splitGutterMetrics{
			canPartial: true,
			gutterW:    newChkX + chkW,
			chkW:       chkW,
			numW:       numW,
			ribbonW:    ribbonW,
			oldChkX:    oldChkX,
			oldNumX:    oldNumX,
			ribbonX0:   ribbonX0,
			ribbonX1:   ribbonX1,
			newNumX:    newNumX,
			newChkX:    newChkX,
		}
	}
	const ribbonW float32 = 24
	oldNumX := float32(2)
	ribbonX0 := oldNumX + numW + 2
	ribbonX1 := ribbonX0 + ribbonW
	newNumX := ribbonX1 + 2
	return splitGutterMetrics{
		canPartial: false,
		gutterW:    newNumX + numW + 2,
		numW:       numW,
		ribbonW:    ribbonW,
		oldNumX:    oldNumX,
		ribbonX0:   ribbonX0,
		ribbonX1:   ribbonX1,
		newNumX:    newNumX,
	}
}

func (a *App) renderSplitDiffView(p *ProjectUIState, afterRev, selectedFile string, partialEnabled bool) {
	c := ui.Current()
	s := &p.SplitDiff
	// 兜底：若调用方直接设置了 DiffAnnotations.source.patch（如单测），惰性构建紧凑模型。
	if !s.ready() && len(p.DiffAnnotations.source.patch.Hunks) > 0 {
		path := selectedFile
		if path == "" {
			path = p.DiffAnnotations.source.patch.NewName
			if path == "" {
				path = p.DiffAnnotations.source.patch.OldName
			}
		}
		s.setModel(diffmodel.Build(path, p.DiffAnnotations.source.patch, "", "", false, p.DiffIgnoreWhitespace))
	}
	if !s.ready() {
		// 若仅设置了底层 DiffState（无 FilePatch 元数据），安全回退到原生 DiffView 并保留归属列。
		fields := a.annotateFields()
		widths := p.DiffAnnotations.columnWidths(fields)
		// TODO(mygo 1.0): renderDiffAnnotationColumn no longer takes a context: give the key to the element it makes with .Key
		a.renderDiffAnnotationColumn(p, widths.before, p.DiffAnnotations.lines.before, fields)
		// TODO(mygo 1.0): renderDiffAnnotationColumn no longer takes a context: give the key to the element it makes with .Key
		a.renderDiffAnnotationColumn(p, widths.after, p.DiffAnnotations.lines.after, fields)
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		editor.DiffView(c.Key("diff-editor"), &p.DiffState).FillHeight().Grow(1).MinWidth(0)
		return
	}

	t := c.Theme()
	pal := a.buildSplitDiffPalette()
	s.oldEd.Theme = a.theme.Editor
	s.newEd.Theme = a.theme.Editor
	s.oldEd.Font = a.theme.MonoFont
	s.newEd.Font = a.theme.MonoFont
	s.syncHighlights(pal, t.Dark)
	a.syncSplitDiffFolds(s)
	s.applyPendingAnchor()
	s.syncScrolls()

	s.oldEd.OnInput = func(ev ui.InputEvent) bool {
		// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
		if ev.Kind == ui.InputScroll && ev.DY != 0 && math.Abs(float64(ev.DY)) >= math.Abs(float64(ev.DX)) {
			s.scrollFromOld(s.oldEd.ScrollY() + float64(ev.DY))
			return true
		}
		return false
	}
	s.newEd.OnInput = func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputScroll && ev.DY != 0 && math.Abs(float64(ev.DY)) >= math.Abs(float64(ev.DX)) {
			s.scrollFromNew(s.newEd.ScrollY() + float64(ev.DY))
			return true
		}
		return false
	}

	canPartial := partialEnabled && afterRev != "" && afterRev == a.wcPartialCommitID(p) && selectedFile != ""
	fields := a.annotateFields()
	beforeW, afterW := p.DiffAnnotations.splitColumnWidths(fields, s.model.FullFile)

	// TODO(mygo 1.0): .Background(pal.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("split-diff-root").Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(0), style.Background(pal.bg)).Direction(ui.LeftToRight).Children(func() {
		if beforeW > 0 {
			// TODO(mygo 1.0): renderSplitDiffAnnotationColumn no longer takes a context: give the key to the element it makes with .Key
			a.renderSplitDiffAnnotationColumn(p, editor.DiffOld, beforeW, &s.oldEd, s.model.OldFileNums, s.model.OldLineCount, s.model.FullFile, fields)
		}

		editor.View(c.Key("split-old-editor"), &s.oldEd).FillHeight().Grow(1).MinWidth(0)

		a.renderSplitCenterGutter(p, s, pal, afterRev, selectedFile, canPartial)

		newEl := editor.View(c.Key("split-new-editor"), &s.newEd).FillHeight().Grow(1).MinWidth(0)
		if s.wantFocus {
			s.wantFocus = false
			newEl.Focus()
		}

		if afterW > 0 {
			// TODO(mygo 1.0): renderSplitDiffAnnotationColumn no longer takes a context: give the key to the element it makes with .Key
			a.renderSplitDiffAnnotationColumn(p, editor.DiffNew, afterW, &s.newEd, s.model.NewFileNums, s.model.NewLineCount, s.model.FullFile, fields)
		}

		a.renderSplitOverviewBar(s, pal)
	})
}

func (a *App) renderSplitCenterGutter(p *ProjectUIState, s *splitDiffState, pal splitDiffPalette, afterRev, selectedFile string, canPartial bool) {
	// 1. 计算装订线列宽并绑定滚动转发。
	m := s.model
	gm := computeSplitGutterMetrics(m, canPartial)
	// TODO(mygo 1.0): .Width(gm.gutterW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(pal.gutterBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	gutter := ui.Box().Key("split-center-gutter").Style(style.Width(gm.gutterW), style.Height(style.Fill), style.NoShrink(true), style.Overflow(style.Clip), style.Background(pal.gutterBg))
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	gutter.HandleInput(func(ev ui.InputEvent) bool {
		// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
		if ev.Kind == ui.InputScroll && ev.DY != 0 {
			s.scrollFromNew(s.newEd.ScrollY() + float64(ev.DY))
			return true
		}
		return false
	})

	// 2. 绘制左右分割线、行号区域底色与中央三次贝塞尔连接带。
	gutter.Draw(func(pt *ui.Painter, r ui.Rect) {
		drawSplitCenterGutter(pt, r, s, &pal, gm)
	})

	// 3. 在可见视口内绘制双侧行号；若允许部分暂存则补充逐行复选框与单块还原按钮。
	gutter.Children(func() {
		vh := float32(max(s.newEd.ViewportHeight(), s.oldEd.ViewportHeight()))
		if vh <= 0 {
			vh = 480
		}
		a.renderSplitGutterLineNumbers(s, "old", &s.oldEd, m.OldLineCount, m.OldFileNums, gm.oldNumX, gm.numW, vh)
		a.renderSplitGutterLineNumbers(s, "new", &s.newEd, m.NewLineCount, m.NewFileNums, gm.newNumX, gm.numW, vh)
		if !canPartial {
			return
		}
		a.renderSplitGutterPartialControls(p, s, gm, afterRev, selectedFile, vh)
	})
}

func drawSplitCenterGutter(pt *ui.Painter, r ui.Rect, s *splitDiffState, pal *splitDiffPalette, gm splitGutterMetrics) {
	// 左右 1px 细分割线，视觉分离代码区与装订线。
	pt.Line(r.X+0.5, r.Y, r.X+0.5, r.Y+r.H, 1, pal.border)
	pt.Line(r.X+r.W-0.5, r.Y, r.X+r.W-0.5, r.Y+r.H, 1, pal.border)

	oldScroll := s.oldEd.ScrollY()
	newScroll := s.newEd.ScrollY()
	x0 := r.X + gm.ribbonX0
	x1 := r.X + gm.ribbonX1
	dx := (x1 - x0) * 0.55

	for _, ch := range s.model.Chunks {
		oldTop := float32(s.oldEd.LineTop(ch.OldStart) - oldScroll)
		oldBot := float32(s.oldEd.LineTop(ch.OldEnd) - oldScroll)
		newTop := float32(s.newEd.LineTop(ch.NewStart) - newScroll)
		newBot := float32(s.newEd.LineTop(ch.NewEnd) - newScroll)
		if ch.OldEnd == ch.OldStart {
			oldBot = oldTop + 2
		}
		if ch.NewEnd == ch.NewStart {
			newBot = newTop + 2
		}
		if oldBot < -4 && newBot < -4 {
			continue
		}
		if oldTop > r.H+4 && newTop > r.H+4 {
			continue
		}

		_, gutCol, ribFill, ribStroke, _ := pal.chunkColors(ch.Kind)
		if ch.OldEnd > ch.OldStart {
			pt.Fill(ui.Rect{X: r.X + 1, Y: r.Y + oldTop, W: gm.ribbonX0 - 1, H: max(1, oldBot-oldTop)}, gutCol, 0)
		} else {
			pt.Fill(ui.Rect{X: r.X + 1, Y: r.Y + oldTop, W: gm.ribbonX0 - 1, H: 2}, ribStroke, 0)
		}
		if ch.NewEnd > ch.NewStart {
			pt.Fill(ui.Rect{X: x1, Y: r.Y + newTop, W: r.W - gm.ribbonX1 - 1, H: max(1, newBot-newTop)}, gutCol, 0)
		} else {
			pt.Fill(ui.Rect{X: x1, Y: r.Y + newTop, W: r.W - gm.ribbonX1 - 1, H: 2}, ribStroke, 0)
		}

		var band ui.Path
		band.MoveTo(x0, r.Y+oldTop).
			CubeTo(x0+dx, r.Y+oldTop, x1-dx, r.Y+newTop, x1, r.Y+newTop).
			LineTo(x1, r.Y+newBot).
			CubeTo(x1-dx, r.Y+newBot, x0+dx, r.Y+oldBot, x0, r.Y+oldBot).
			Close()
		pt.FillPath(&band, ribFill)

		var topCurve, botCurve ui.Path
		topCurve.MoveTo(x0, r.Y+oldTop).CubeTo(x0+dx, r.Y+oldTop, x1-dx, r.Y+newTop, x1, r.Y+newTop)
		botCurve.MoveTo(x0, r.Y+oldBot).CubeTo(x0+dx, r.Y+oldBot, x1-dx, r.Y+newBot, x1, r.Y+newBot)
		pt.StrokePath(&topCurve, 1, ribStroke)
		pt.StrokePath(&botCurve, 1, ribStroke)
	}
}

func (a *App) renderSplitGutterLineNumbers(s *splitDiffState, side string, ed *editor.State, lineCount int, fileNums []int, leftX, numW, vh float32) {
	if lineCount <= 0 {
		return
	}

	numFontSize := max(float32(10.5), a.theme.MonoFont.Size-1)
	scrollY := ed.ScrollY()
	first, last := splitVisibleLineRange(ed, lineCount, scrollY, float64(vh))
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for i := first; i <= last; i++ {
		top := ed.LineTop(i)
		nextTop := ed.LineTop(i + 1)
		rowH := float32(nextTop - top)
		if rowH <= 0.5 {
			continue // 被折叠区间隐藏的行不绘制行号
		}
		y := float32(top - scrollY)
		if y+rowH < -2 || y > vh+2 {
			continue
		}
		fileNo := diffmodel.DisplayLineNum(fileNums, i, s.model.FullFile)
		if fileNo <= 0 {
			continue
		}
		// TODO(mygo 1.0): .Top(y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(rowH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key(fmt.Sprintf("split-%s-ln-%d", side, i)).
			Style(style.Position(style.Absolute), style.Left(leftX), style.Top(y), style.Width(numW), style.Height(rowH), style.Justify(style.End), style.Align(style.Center), style.Padding(0, 4, 0, 2)).
			Children(func() {
				uikit.Text(strconv.Itoa(fileNo)).
					Font(a.theme.MonoFont.Family).FontSize(numFontSize).
					TextColor(style.Palette.TextMuted).SingleLine()
			})
	}
}

func (a *App) renderSplitGutterPartialControls(

	p *ProjectUIState,
	s *splitDiffState,
	gm splitGutterMetrics,
	afterRev, selectedFile string,
	vh float32,
) {
	m := s.model
	oldScroll := s.oldEd.ScrollY()
	newScroll := s.newEd.ScrollY()
	splitLocked := p.writing || p.guardOps > 0

	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, ch := range m.Chunks {
		chunk := ch
		oldTop := float32(s.oldEd.LineTop(chunk.OldStart) - oldScroll)
		oldBot := float32(s.oldEd.LineTop(chunk.OldEnd) - oldScroll)
		newTop := float32(s.newEd.LineTop(chunk.NewStart) - newScroll)
		newBot := float32(s.newEd.LineTop(chunk.NewEnd) - newScroll)
		if oldBot < -24 && newBot < -24 {
			continue
		}
		if oldTop > vh+24 && newTop > vh+24 {
			continue
		}

		// 旧侧逐行复选框（位于旧行号左侧）
		a.renderSplitChunkCheckboxes(p, m.FullFile, &s.oldEd, oldScroll, vh, chunk.HunkIdx, chunk.OldStart, chunk.OldPatchLines, m.OldFileNums, false, gm.oldChkX, gm.chkW-2, afterRev, selectedFile, splitLocked)
		// 新侧逐行复选框（位于新行号右侧）
		a.renderSplitChunkCheckboxes(p, m.FullFile, &s.newEd, newScroll, vh, chunk.HunkIdx, chunk.NewStart, chunk.NewPatchLines, m.NewFileNums, true, gm.newChkX, gm.chkW-2, afterRev, selectedFile, splitLocked)

		// 中央 >> 一键单块还原按钮
		anchorY := (oldTop + newTop) * 0.5
		if chunk.OldEnd > chunk.OldStart && chunk.NewEnd > chunk.NewStart {
			anchorY = max(oldTop, newTop)
			if anchorY > vh-20 {
				anchorY = min(oldTop, newTop)
			}
		} else if chunk.OldEnd > chunk.OldStart {
			anchorY = oldTop
		} else {
			anchorY = newTop
		}
		if anchorY < -18 || anchorY > vh {
			continue
		}
		btnY := max(float32(1), min(anchorY, vh-19))
		btnX := gm.ribbonX0 + (gm.ribbonW-20)/2
		tip := a.tr.T("diff.revert_chunk_tip")
		// TODO(mygo 1.0): .Left(btnX) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(btnY) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		btn := ui.Box().Key(fmt.Sprintf("split-revert-%d-%d-%d-%d", chunk.OldStart, chunk.OldEnd, chunk.NewStart, chunk.NewEnd)).
			Style(style.Position(style.Absolute), style.Left(btnX), style.Top(btnY), style.Width(20), style.Height(18), style.Align(style.Center), style.Justify(style.Center), style.Radius(4)).Focusable().Role(ui.RoleButton).
			Label(fmt.Sprintf("%s #%d", tip, chunk.Index+1)).
			Tooltip(tip)
		if !splitLocked {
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
			}
		}
		iconCol := a.theme.Added
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if btn.Hovered() {
			iconCol = a.theme.SelectedAccent
		}
		if splitLocked {
			iconCol = style.Palette.TextMuted
		}
		btn.Children(func() {
			uikit.Icon(icons.ChevronsRight()).Size(12, 12).TextColor(iconCol)
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if !splitLocked && btn.Clicked() {
			a.requestRevertSplitChunk(p, afterRev, selectedFile, chunk)
		}
	}
}

func (a *App) renderSplitChunkCheckboxes(

	p *ProjectUIState,
	fullFile bool,
	ed *editor.State,
	scrollY float64,
	vh float32,
	hunkIdx, bufStart int,
	patchLines, fileNums []int,
	isNew bool,
	leftX, width float32,
	afterRev, selectedFile string,
	splitLocked bool,
) {
	c := ui.Current()
	t := c.Theme()
	for k, patchLineIdx := range patchLines {
		bufLine := bufStart + k
		top := ed.LineTop(bufLine)
		rowH := float32(ed.LineTop(bufLine+1) - top)
		if rowH <= 0.5 {
			continue
		}
		y := float32(top - scrollY)
		if y+rowH < -2 || y > vh+2 {
			continue
		}
		fileNo := diffmodel.DisplayLineNum(fileNums, bufLine, fullFile)
		hi, li := hunkIdx, patchLineIdx
		val := a.isSplitLineSelected(p, selectedFile, hi, li)
		var cbKey, cbLabel string
		if isNew {
			cbKey = fmt.Sprintf("split-new-chk-%d-%d", hi, li)
			cbLabel = fmt.Sprintf("Select new line %d", fileNo)
		} else {
			cbKey = fmt.Sprintf("split-old-chk-%d-%d", hi, li)
			cbLabel = fmt.Sprintf("Select old line %d", fileNo)
		}
		// TODO(mygo 1.0): ui.CheckboxBase takes a signal in 1.0, not a pointer: keep val in a *ui.Signal and pass it
		// TODO(mygo 1.0): .Top(y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(rowH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		cb := ui.CheckboxBase(&val).Key(cbKey).
			Style(style.Position(style.Absolute), style.Left(leftX), style.Top(y), style.Width(width), style.Height(rowH), style.Align(style.Center), style.Justify(style.Center)).FocusRing(false).Disabled(splitLocked).Label(cbLabel)
		if !splitLocked {
			// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
			cb.Cursor(style.CursorPointer)
		}
		renderGutterCheckboxVisual(cb, val, cb.FocusVisible(), style.Palette.Accent, t)
		cb.OnClick(func() { a.toggleSplitDiffLine(p, afterRev, selectedFile, hi, li) })
	}
}

func renderGutterCheckboxVisual(cb ui.Element, on, focus bool, accentCol style.Color, t *ui.Theme) {
	cb.Children(func() {
		box := ui.Box().Style(style.Width(13), style.Height(13), style.Radius(3), style.NoShrink(true)).PassThrough(true)
		border := t.Border.Mix(t.Text, 0.30)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if !on && cb.Hovered() {
			border = accentCol
		}
		if on {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			box.Background(accentCol)
		} else {
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			box.Background(t.Surface).Border(1, border)
		}
		box.DrawOver(func(pt *ui.Painter, r ui.Rect) {
			if on {
				var mark ui.Path
				mark.MoveTo(r.X+r.W*0.20, r.Y+r.H*0.52).
					LineTo(r.X+r.W*0.42, r.Y+r.H*0.72).
					LineTo(r.X+r.W*0.80, r.Y+r.H*0.28)
				pt.StrokePath(&mark, 1.6, t.AccentText)
			}
			if focus {
				// TODO(mygo 1.0): p.FocusRing takes one radius in 1.0, not four: p.FocusRing(r, radius) (was [4]float32{3, 3, 3, 3})
				pt.FocusRing(r, [4]float32{3, 3, 3, 3})
			}
		})
	})
}

func splitVisibleLineRange(ed *editor.State, lineCount int, scrollY, vh float64) (int, int) {
	if lineCount <= 0 {
		return 0, -1
	}
	first := sort.Search(lineCount, func(i int) bool {
		return ed.LineTop(i+1) >= scrollY-2
	})
	if first >= lineCount {
		return 0, -1
	}
	last := sort.Search(lineCount, func(i int) bool {
		return ed.LineTop(i) > scrollY+vh+2
	}) - 1
	if last < first {
		last = first
	}
	return first, min(lineCount-1, last)
}

func (a *App) renderSplitOverviewBar(s *splitDiffState, pal splitDiffPalette) {
	// TODO(mygo 1.0): .Background(pal.gutterBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	bar := ui.Box().Key("split-overview-bar").Style(style.Width(splitDiffOverviewWidth), style.Height(style.Fill), style.NoShrink(true), style.Background(pal.gutterBg), style.Cursor(style.CursorPointer))
	bar.Draw(func(pt *ui.Painter, r ui.Rect) {
		s.overviewHeight = r.H
		pt.Line(r.X+0.5, r.Y, r.X+0.5, r.Y+r.H, 1, pal.border)
		totalLines := max(1, max(s.model.NewLineCount, s.model.OldLineCount))
		for _, ch := range s.model.Chunks {
			_, _, _, _, mark := pal.chunkColors(ch.Kind)
			start := ch.NewStart
			end := max(ch.NewEnd, start+1)
			if s.model.NewLineCount == 0 {
				start = ch.OldStart
				end = max(ch.OldEnd, start+1)
			}
			y0 := r.Y + r.H*float32(start)/float32(totalLines)
			h := max(float32(3), r.H*float32(end-start)/float32(totalLines))
			pt.Fill(ui.Rect{X: r.X + 2, Y: y0, W: max(2, r.W-3), H: h}, mark.Alpha(0.85), 1)
		}
		_, newH, vh := s.docHeights()
		if newH > vh && vh > 0 {
			thumbY := r.Y + r.H*float32(s.newEd.ScrollY()/newH)
			thumbH := max(float32(16), r.H*float32(vh/newH))
			pt.Fill(ui.Rect{X: r.X + 1, Y: thumbY, W: r.W - 2, H: thumbH}, style.Palette.Text.Alpha(0.14), 2)
		}
	})
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	bar.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputPointerDown && ev.Button == 0 && s.overviewHeight > 0 {
			ratio := max(0, min(1, float64(ev.Y)/float64(s.overviewHeight)))
			_, newH, vh := s.docHeights()
			maxNew := max(0, newH-vh)
			s.scrollFromNew(ratio * maxNew)
			return true
		}
		return false
	})
}
