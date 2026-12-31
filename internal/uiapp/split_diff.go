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
	modelGen        uint64
	modelGenSig     *ui.Signal[uint64]
	scrollTick      *ui.Signal[uint64]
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

func (s *splitDiffState) ensureSignals() {
	ensureSignal(&s.modelGenSig, s.modelGen)
	ensureSignal(&s.scrollTick, 0)
}

func (s *splitDiffState) bumpScrollTick() {
	if s.scrollTick != nil {
		s.scrollTick.Set(s.scrollTick.Peek() + 1)
	}
}

func (s *splitDiffState) reset() {
	gen := s.modelGen + 1
	genSig := s.modelGenSig
	tickSig := s.scrollTick
	*s = splitDiffState{
		modelGen:    gen,
		modelGenSig: genSig,
		scrollTick:  tickSig,
	}
	if genSig != nil {
		genSig.Set(gen)
	}
	if tickSig != nil {
		tickSig.Set(tickSig.Peek() + 1)
	}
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
		s.bumpScrollTick()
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
	s.modelGen++
	if s.modelGenSig != nil {
		s.modelGenSig.Set(s.modelGen)
	}
	s.bumpScrollTick()
}

// updateModelPreservingView 原地增量更新同一文件的双栏 Diff 模型，
// 复用编辑器实例（经 Buffer.Reset 增量变更）、锚定左侧旧文件视口位置、继承展开状态，
// 并将 keepExpandedOldRanges 覆盖到的折叠区保持展开，避免还原后页面闪烁、跳顶或突然缩拢。
func (s *splitDiffState) updateModelPreservingView(m diffmodel.Model, keepExpandedOldRanges [][2]int) {
	if !s.ready() || s.model.FilePath != m.FilePath || s.oldEd.Buffer == nil || s.newEd.Buffer == nil {
		s.setModel(m)
		return
	}

	oldScroll := ui.Untrack(s.oldEd.ScrollY)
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
	s.oldEd.Refresh()
	s.newEd.Refresh()
	s.bumpScrollTick()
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
	s.lastOldScrollY = ui.Untrack(s.oldEd.ScrollY)
	s.lastNewScrollY = ui.Untrack(s.newEd.ScrollY)
	s.bumpScrollTick()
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
	s.lastOldScrollY = ui.Untrack(s.oldEd.ScrollY)
	s.lastNewScrollY = ui.Untrack(s.newEd.ScrollY)
	s.bumpScrollTick()
}

func (s *splitDiffState) syncScrolls() {
	if !s.ready() {
		return
	}
	curOld := ui.Untrack(s.oldEd.ScrollY)
	curNew := ui.Untrack(s.newEd.ScrollY)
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
	return style.RGB(mix(bg.R, fg.R), mix(bg.G, fg.G), mix(bg.B, fg.B))
}

func (a *App) buildSplitDiffPalette() splitDiffPalette {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	th := ui.Untrack(a.currentTheme)
	bg := t.Surface
	if th.Editor != nil && th.Editor.Background.A > 0 {
		bg = th.Editor.Background
	}
	addC := th.Added
	delC := th.Deleted
	modC := th.Modified
	if modC.A == 0 {
		modC = t.Accent
	}
	lineA, gutA, ribA, strkA, wordA := float32(0.13), float32(0.10), float32(0.14), float32(0.25), float32(0.22)
	addLineA, addGutA, addWordA := lineA, gutA, wordA
	if t.Dark {
		lineA, gutA, ribA, strkA, wordA = 0.22, 0.17, 0.18, 0.28, 0.32
		addLineA, addGutA, addWordA = 0.28, 0.22, 0.36
	}
	return splitDiffPalette{
		bg:          bg,
		gutterBg:    blendOverBG(bg, t.Background, 0.45),
		border:      th.SubtleBorder,
		addedLine:   blendOverBG(bg, addC, addLineA),
		deletedLine: blendOverBG(bg, delC, lineA),
		modLine:     blendOverBG(bg, modC, lineA),
		addedGutter: blendOverBG(bg, addC, addGutA),
		deletedGut:  blendOverBG(bg, delC, gutA),
		modGutter:   blendOverBG(bg, modC, gutA),
		addedRibbon: addC.Alpha(ribA),
		deletedRib:  delC.Alpha(ribA),
		modRibbon:   modC.Alpha(ribA),
		addedStroke: addC.Alpha(strkA),
		deletedStrk: delC.Alpha(strkA),
		modStroke:   modC.Alpha(strkA),
		addedWord:   addC.Alpha(addWordA),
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
	s.oldEd.Refresh()
	s.newEd.Refresh()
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
			e.Style(
				style.Height(splitDiffHunkBannerHeight),
				style.Background(style.Palette.Background),
				style.BorderWidth(1),
				style.Align(style.Center),
				style.Dynamic(func() style.Attr {
					t := c.Theme()
					return style.Of(
						style.Padding(0, t.Space(2)),
						style.BorderColor(a.currentTheme().SubtleBorder),
					)
				}),
			).Children(func() {
				uikit.Text(text).Style(
					style.Font(func() string { return a.currentTheme().MonoFont.Family }),
					style.FontSize(11),
					style.TextColor(style.Palette.TextMuted),
					style.SingleLine(true),
					style.Ellipsis("…"),
				)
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
				e.Style(
					style.Height(splitDiffFoldBannerHeight),
					style.Background(style.Palette.Background),
					style.BorderWidth(1),
					style.Align(style.Center),
					style.Cursor(style.CursorPointer),
					style.Hover(style.Background(style.Palette.SurfaceHover)),
					style.Dynamic(func() style.Attr {
						t := c.Theme()
						return style.Of(
							style.Padding(0, t.Space(2)),
							style.BorderColor(a.currentTheme().SubtleBorder),
						)
					}),
				).Role(ui.RoleButton).Label(label).Children(func() {
					ui.Row().Key(fmt.Sprintf("split-fold-%s-%d", side, gapIdx)).Style(
						style.Align(style.Center),
						style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1.5)) }),
					).Children(func() {
						uikit.Icon(icons.UnfoldVertical()).Style(style.Width(12), style.Height(12), style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }))
						uikit.Text(label).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
					})
				}).OnClick(func() {
					s.model.Gaps[gapIdx].Expanded = true
					s.foldsDirty = true
					a.syncSplitDiffFolds(s)
					s.bumpScrollTick()
				})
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
		viewTick := ui.NewSignal[uint64](0)
		p.DiffState.OnView = func() { viewTick.Set(viewTick.Peek() + 1) }
		a.renderDiffAnnotationColumn(p, widths.before, p.DiffAnnotations.lines.before, fields, viewTick)
		a.renderDiffAnnotationColumn(p, widths.after, p.DiffAnnotations.lines.after, fields, viewTick)
		editor.DiffView(&p.DiffState).Key("diff-editor").Style(style.Height(style.Fill), style.Grow(1), style.MinWidth(0))
		return
	}

	s.ensureSignals()
	type editorKey struct {
		generation uint64
		theme      *ui.Theme
		fields     diffAnnotationFields
	}
	ui.DynamicOn(func() editorKey {
		return editorKey{s.modelGenSig.Get(), c.Theme(), a.annotateFieldsValue()}
	}, func(key editorKey) {
		t := key.theme
		th := ui.Untrack(a.currentTheme)
		pal := a.buildSplitDiffPalette()
		s.oldEd.Theme = th.Editor
		s.newEd.Theme = th.Editor
		s.oldEd.Font = th.MonoFont
		s.newEd.Font = th.MonoFont
		s.syncHighlights(pal, t.Dark)
		a.syncSplitDiffFolds(s)
		ui.Watch(s.modelGenSig.Get, func(_, _ uint64) {
			s.applyPendingAnchor()
			s.syncScrolls()
		})

		s.oldEd.OnInput = func(ev editor.InputEvent) bool {
			if ev.Kind == editor.InputScroll && ev.DY != 0 && math.Abs(float64(ev.DY)) >= math.Abs(float64(ev.DX)) {
				s.scrollFromOld(s.oldEd.ScrollY() + float64(ev.DY))
				return true
			}
			return false
		}
		s.newEd.OnInput = func(ev editor.InputEvent) bool {
			if ev.Kind == editor.InputScroll && ev.DY != 0 && math.Abs(float64(ev.DY)) >= math.Abs(float64(ev.DX)) {
				s.scrollFromNew(s.newEd.ScrollY() + float64(ev.DY))
				return true
			}
			return false
		}

		canPartial := partialEnabled && afterRev != "" && afterRev == a.wcPartialCommitID(p) && selectedFile != ""
		fields := key.fields
		beforeW, afterW := p.DiffAnnotations.splitColumnWidths(fields, s.model.FullFile)

		ui.Row().Key("split-diff-root").Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Gap(0),
			style.Background(pal.bg),
		).Direction(ui.LeftToRight).Children(func() {
			if beforeW > 0 {
				a.renderSplitDiffAnnotationColumn(p, editor.DiffOld, beforeW, &s.oldEd, s.model.OldFileNums, s.model.OldLineCount, s.model.FullFile, fields, s.scrollTick)
			}

			editor.View(&s.oldEd).Key("split-old-editor").Style(style.Height(style.Fill), style.Grow(1), style.MinWidth(0))

			a.renderSplitCenterGutter(p, s, pal, afterRev, selectedFile, canPartial)

			newEl := editor.View(&s.newEd).Key("split-new-editor").Style(style.Height(style.Fill), style.Grow(1), style.MinWidth(0))
			if s.wantFocus {
				s.wantFocus = false
				newEl.Focus()
			}

			if afterW > 0 {
				a.renderSplitDiffAnnotationColumn(p, editor.DiffNew, afterW, &s.newEd, s.model.NewFileNums, s.model.NewLineCount, s.model.FullFile, fields, s.scrollTick)
			}

			a.renderSplitOverviewBar(s, pal)
		})
	})
}

func (a *App) renderSplitCenterGutter(p *ProjectUIState, s *splitDiffState, pal splitDiffPalette, afterRev, selectedFile string, canPartial bool) {
	// 1. 计算装订线列宽并绑定滚动转发。
	m := s.model
	gm := computeSplitGutterMetrics(m, canPartial)
	gutter := ui.Box().Key("split-center-gutter").Style(
		style.Width(gm.gutterW),
		style.Height(style.Fill),
		style.NoShrink(true),
		style.Overflow(style.Clip),
		style.Background(pal.gutterBg),
	)
	gutter.OnScroll(func(ev ui.ScrollEvent) bool {
		if ev.DY != 0 {
			s.scrollFromNew(s.newEd.ScrollY() + float64(ev.DY))
			return true
		}
		return false
	})

	// 2. 绘制左右分割线、行号区域底色与中央三次贝塞尔连接带。
	ui.Watch(s.scrollTick.Get, func(_, _ uint64) { gutter.Repaint() })
	gutter.Draw(func(pt *ui.Painter, r ui.Rect) {
		drawSplitCenterGutter(pt, r, s, &pal, gm)
	})

	// 3. 在可见视口内绘制双侧行号；若允许部分暂存则补充逐行复选框与单块还原按钮。
	gutter.Children(func() {
		ui.DynamicOn(s.scrollTick.Get, func(_ uint64) {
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
	})
}

func drawSplitCenterGutter(pt *ui.Painter, r ui.Rect, s *splitDiffState, pal *splitDiffPalette, gm splitGutterMetrics) {
	// 左右 1px 细分割线，视觉分离代码区与装订线。
	pt.Line(r.X+0.5, r.Y, r.X+0.5, r.Y+r.H, 1, pal.border)
	pt.Line(r.X+r.W-0.5, r.Y, r.X+r.W-0.5, r.Y+r.H, 1, pal.border)

	oldScroll := ui.Untrack(s.oldEd.ScrollY)
	newScroll := ui.Untrack(s.newEd.ScrollY)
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

		// Skip outline strokes on flat same-height bands so aligned chunks read as
		// a smooth translucent connector instead of an empty bordered box.
		flatAligned := math.Abs(float64(oldTop-newTop)) <= 0.5 && math.Abs(float64(oldBot-newBot)) <= 0.5
		if !flatAligned {
			var topCurve, botCurve ui.Path
			topCurve.MoveTo(x0, r.Y+oldTop).CubeTo(x0+dx, r.Y+oldTop, x1-dx, r.Y+newTop, x1, r.Y+newTop)
			botCurve.MoveTo(x0, r.Y+oldBot).CubeTo(x0+dx, r.Y+oldBot, x1-dx, r.Y+newBot, x1, r.Y+newBot)
			pt.StrokePath(&topCurve, 1, ribStroke)
			pt.StrokePath(&botCurve, 1, ribStroke)
		}
	}
}

func (a *App) renderSplitGutterLineNumbers(s *splitDiffState, side string, ed *editor.State, lineCount int, fileNums []int, leftX, numW, vh float32) {
	if lineCount <= 0 {
		return
	}

	numFontSize := max(float32(10.5), a.currentTheme().MonoFont.Size-1)
	scrollY := ui.Untrack(ed.ScrollY)
	first, last := splitVisibleLineRange(ed, lineCount, scrollY, float64(vh))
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
		ui.Row().Key(fmt.Sprintf("split-%s-ln-%d", side, i)).
			Style(style.Position(style.Absolute), style.Left(leftX), style.Top(y), style.Width(numW), style.Height(rowH), style.Justify(style.End), style.Align(style.Center), style.Padding(0, 4, 0, 2)).
			Children(func() {
				uikit.Text(strconv.Itoa(fileNo)).Style(
					style.Font(func() string { return a.currentTheme().MonoFont.Family }),
					style.FontSize(numFontSize),
					style.TextColor(style.Palette.TextMuted),
					style.SingleLine(true),
				)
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
	oldScroll := ui.Untrack(s.oldEd.ScrollY)
	newScroll := ui.Untrack(s.newEd.ScrollY)
	splitLocked := p.writing || p.guardOps > 0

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
		btnAttrs := []style.Attr{
			style.Position(style.Absolute),
			style.Left(btnX),
			style.Top(btnY),
			style.Width(20),
			style.Height(18),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Radius(4),
		}
		if !splitLocked {
			btnAttrs = append(btnAttrs,
				style.Cursor(style.CursorPointer),
				style.Hover(style.Background(style.Palette.SurfaceHover)),
				style.Pressed(style.Background(style.Palette.SurfacePressed)),
			)
		}
		btn := ui.Box().Key(fmt.Sprintf("split-revert-%d-%d-%d-%d", chunk.OldStart, chunk.OldEnd, chunk.NewStart, chunk.NewEnd)).
			Style(btnAttrs...).Focusable().Role(ui.RoleButton).
			Label(fmt.Sprintf("%s #%d", tip, chunk.Index+1)).
			Tooltip(tip)
		btn.Children(func() {
			uikit.Icon(icons.ChevronsRight()).Style(
				style.Width(12),
				style.Height(12),
				style.TextColor(func() style.Color {
					if splitLocked {
						return ui.Current().Theme().TextMuted
					}
					return a.currentTheme().Added
				}),
			)
		})
		if !splitLocked {
			btn.OnClick(func() {
				a.requestRevertSplitChunk(p, afterRev, selectedFile, chunk)
			})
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
	t := ui.Untrack(c.Theme)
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
		valSig := ui.NewSignal(val)
		cbAttrs := []style.Attr{
			style.Position(style.Absolute),
			style.Left(leftX),
			style.Top(y),
			style.Width(width),
			style.Height(rowH),
			style.Align(style.Center),
			style.Justify(style.Center),
		}
		if !splitLocked {
			cbAttrs = append(cbAttrs, style.Cursor(style.CursorPointer))
		}
		cb := ui.CheckboxBase(valSig).Key(cbKey).
			Style(cbAttrs...).FocusRing(false).Disabled(splitLocked).Label(cbLabel)
		renderGutterCheckboxVisual(cb, val, cb.FocusVisible(), t.Accent, t)
		cb.OnClick(func() { a.toggleSplitDiffLine(p, afterRev, selectedFile, hi, li) })
	}
}

func renderGutterCheckboxVisual(cb ui.Element, on, focus bool, accentCol style.Color, t *ui.Theme) {
	cb.Children(func() {
		border := t.Border.Mix(t.Text, 0.30)
		attrs := []style.Attr{
			style.Width(13),
			style.Height(13),
			style.Radius(3),
			style.NoShrink(true),
		}
		if on {
			attrs = append(attrs, style.Background(accentCol))
		} else {
			attrs = append(attrs,
				style.Background(t.Surface),
				style.BorderWidth(1),
				style.BorderColor(border),
				style.Hover(style.BorderColor(accentCol)),
			)
		}
		box := ui.Box().Style(attrs...).PassThrough(true)
		box.DrawOver(func(pt *ui.Painter, r ui.Rect) {
			if on {
				var mark ui.Path
				mark.MoveTo(r.X+r.W*0.20, r.Y+r.H*0.52).
					LineTo(r.X+r.W*0.42, r.Y+r.H*0.72).
					LineTo(r.X+r.W*0.80, r.Y+r.H*0.28)
				pt.StrokePath(&mark, 1.6, t.AccentText)
			}
			if focus {
				pt.FocusRing(r, 3)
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

func splitOverviewMarkerRect(r ui.Rect, top, bot, scaleH float64) ui.Rect {
	if r.H <= 0 || scaleH <= 0 {
		return ui.Rect{}
	}
	if top < 0 {
		top = 0
	}
	if bot < top {
		bot = top
	}
	y0 := r.Y + r.H*float32(top/scaleH)
	h := max(float32(3), r.H*float32((bot-top)/scaleH))
	if h > r.H {
		h = r.H
	}
	if maxY := r.Y + r.H - h; y0 > maxY {
		y0 = maxY
	}
	return ui.Rect{
		X: r.X + 2,
		Y: y0,
		W: max(float32(2), r.W-4),
		H: h,
	}
}

func (a *App) renderSplitOverviewBar(s *splitDiffState, pal splitDiffPalette) {
	bar := ui.Box().Key("split-overview-bar").Style(
		style.Width(splitDiffOverviewWidth),
		style.Height(style.Fill),
		style.NoShrink(true),
		style.Background(pal.gutterBg),
		style.Cursor(style.CursorPointer),
	)
	ui.Watch(s.scrollTick.Get, func(_, _ uint64) { bar.Repaint() })
	bar.Draw(func(pt *ui.Painter, r ui.Rect) {
		s.overviewHeight = r.H
		pt.Line(r.X+0.5, r.Y, r.X+0.5, r.Y+r.H, 1, pal.border)
		oldH, newH, vh := s.docHeights()
		scaleH := max(max(oldH, newH), max(vh, float64(r.H)))
		for _, ch := range s.model.Chunks {
			_, _, _, _, mark := pal.chunkColors(ch.Kind)
			var top, bot float64
			if s.model.NewLineCount == 0 || ch.NewEnd == ch.NewStart {
				top = s.oldEd.LineTop(ch.OldStart)
				bot = s.oldEd.LineTop(ch.OldEnd)
			} else {
				top = s.newEd.LineTop(ch.NewStart)
				bot = s.newEd.LineTop(ch.NewEnd)
			}
			rect := splitOverviewMarkerRect(r, top, bot, scaleH)
			if rect.H > 0 {
				pt.Fill(rect, mark.Alpha(0.75), 1)
			}
		}
		if newH > vh && vh > 0 {
			thumbY := r.Y + r.H*float32(ui.Untrack(s.newEd.ScrollY)/newH)
			thumbH := max(float32(16), r.H*float32(vh/newH))
			pt.Fill(ui.Rect{X: r.X + 1, Y: thumbY, W: r.W - 2, H: thumbH}, pt.Theme().Text.Alpha(0.14), 2)
		}
	})
	bar.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && s.overviewHeight > 0 {
			ratio := max(0, min(1, float64(ev.Y)/float64(s.overviewHeight)))
			_, newH, vh := s.docHeights()
			if newH > vh {
				s.scrollFromNew(ratio * (newH - vh))
			}
		}
	})
}
