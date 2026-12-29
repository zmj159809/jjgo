package uiapp

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/jj"
)

func (a *App) renderConflictView(c *ui.Context, p *ProjectUIState) {
	if p == nil {
		return
	}
	s := &p.ConflictUI
	// 1. 非筛选输入框聚焦时注册冲突视图专属撤销/重做快捷键。
	if !s.filterHandle.Focused(c) {
		a.installConflictUndoShortcuts(c, p)
	}

	t := c.Theme()
	showSidebarAvailable := (!s.busy || s.fileLoading) && s.loaded && s.rev.CommitID == s.head.Commit && (len(s.files) > 0 || len(s.resolvedFiles) > 0)

	ui.Column(c.Key("conflict-view")).Fill().Gap(t.Space(1)).Children(func() {
		// 2. 渲染顶部标题栏（侧栏切换、变更 ID、加载/提示/错误状态）。
		a.renderConflictHeaderBar(c, s, showSidebarAvailable)

		// 3. 按侧栏状态渲染冲突文件侧栏与整文件三栏合并主卡片。
		if showSidebarAvailable && !s.sidebarCollapsed {
			if p.ConflictSplitRatio < 5 || p.ConflictSplitRatio > 95 {
				p.ConflictSplitRatio = 20
			}
			ui.SplitPercent(c.Key("conflict-main-split"), &p.ConflictSplitRatio, func() {
				a.renderConflictSidebar(c, p)
			}, func() {
				a.renderConflictMainCard(c, p)
			}).SplitReset(20).FillWidth().Grow(1).MinHeight(0)
			return
		}
		ui.Column(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			a.renderConflictMainCard(c, p)
		})
	})
}

func (a *App) installConflictUndoShortcuts(c *ui.Context, p *ProjectUIState) {
	c.OnWindowShortcut(ui.Ctrl, ui.KeyZ, func() {
		a.undoConflictStep(p)
	})
	c.OnWindowShortcut(ui.Ctrl, ui.KeyY, func() {
		a.redoConflictStep(p)
	})
	c.OnWindowShortcut(ui.Ctrl|ui.Shift, ui.KeyZ, func() {
		a.redoConflictStep(p)
	})
	if ui.Cmd != ui.Ctrl {
		c.OnWindowShortcut(ui.Cmd, ui.KeyY, func() {
			a.redoConflictStep(p)
		})
		c.OnWindowShortcut(ui.Cmd, ui.KeyZ, func() {
			a.undoConflictStep(p)
		})
		c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() {
			a.redoConflictStep(p)
		})
	}
}

func (a *App) renderConflictHeaderBar(c *ui.Context, s *conflictUIState, showSidebarAvailable bool) {
	t := c.Theme()
	ui.Column(c.Key("conflict-header-bar")).FillWidth().Padding(t.Space(1.25), t.Space(2)).Gap(t.Space(0.5)).
		Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(panelRadius).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			if showSidebarAvailable {
				icon := lucide.PanelLeftClose()
				tipKey := "conflict.collapseSidebar"
				if s.sidebarCollapsed {
					icon = lucide.PanelLeftOpen()
					tipKey = "conflict.expandSidebar"
				}
				btn := components.Button(c.Key("conflict-sidebar-toggle"), "", components.ButtonGhost).
					Size(24, 22).Padding(0).Center().Radius(4).
					Label(a.tr.T(tipKey)).
					Tooltip(a.tr.T(tipKey)).
					Children(func() {
						components.Icon(c, icon).Size(14, 14)
					})
				if btn.Clicked() {
					s.sidebarCollapsed = !s.sidebarCollapsed
					s.sidebarSyncPending = true
				}
			}
			components.Text(c, a.tr.T("conflict.title")+"  "+s.rev.DisplayChangeID()).Bold()
			if s.fileLoading && s.doc != nil {
				ui.Spacer(c)
				components.Text(c, a.tr.T("conflict.loadingFile")).FontSize(12).TextColor(t.TextMuted).SingleLine()
			}
		})
		if s.notice != "" {
			components.Text(c, s.notice).FontSize(12).TextColor(t.TextMuted)
		}
		if s.err != "" {
			components.Text(c, s.err).FontSize(12).TextColor(t.Danger)
		}
	})
}

func (a *App) renderConflictMainCard(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	s := &p.ConflictUI
	button := func(key string, off bool, fn func()) {
		components.Button(c.Key("conflict-"+key), a.tr.T("conflict."+key), components.ButtonSecondary).Disabled(off).OnClick(fn)
	}
	ui.Column(c.Key("conflict-main-pane")).Fill().Padding(t.Space(2)).Gap(t.Space(1)).
		Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(panelRadius).Clip().
		Children(func() {
			if s.busy && (!s.fileLoading || s.doc == nil) {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					components.Text(c, a.tr.T("conflict.busy"))
					if s.cancel != nil {
						button("cancel", false, func() { s.cancel() })
					}
				})
				return
			}
			if !s.loaded {
				components.Text(c, a.tr.T("conflict.select"))
				return
			}
			if len(s.files) == 0 {
				components.Text(c, a.tr.T("conflict.none"))
				return
			}
			if s.rev.CommitID != s.head.Commit {
				components.Text(c, a.tr.T("conflict.confirmText"))
				ui.Row(c).Gap(6).Children(func() {
					button("confirmEdit", s.rev.Immutable, func() { a.editConflictRevision(p) })
					button("cancel", false, func() { a.setActiveView(p, ViewLog) })
				})
				return
			}
			if s.selected < 0 {
				return
			}

			i := s.selected
			f := s.files[i]
			d := s.doc
			dirty := d.dirty()
			loading := s.fileLoading
			if d != nil {
				if s.block < 0 || s.block >= len(d.blocks) {
					s.block = 0
				}
				d.mergeState.ensureInit(d, s.block)
			}

			a.renderConflictFileToolbar(c, p, i, f, d, dirty, loading, button)
			if d == nil {
				return
			}

			ms := &d.mergeState
			ms.syncExternalBlockEdits(d, s.block)
			ms.syncFromResultEditor(d, s.block)

			a.renderConflictBlockToolbar(c, p, d, ms, loading, button)
			a.renderConflictMergeEditors(c, p, d, ms, f)
		})
}

func (a *App) renderConflictFileToolbar(
	c *ui.Context,
	p *ProjectUIState,
	idx int,
	f jj.ConflictEntry,
	d *conflictDocument,
	dirty, loading bool,
	button func(key string, off bool, fn func()),
) {
	s := &p.ConflictUI
	ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
		button("prevFile", loading || dirty || idx == 0, func() { a.loadConflictFile(p, idx-1) })
		components.Text(c, fmt.Sprintf("%d/%d  %s", idx+1, len(s.files), f.Path))
		button("nextFile", loading || dirty || idx+1 >= len(s.files), func() { a.loadConflictFile(p, idx+1) })
		button("discard", loading || !dirty, func() { a.loadConflictFileMode(p, idx, true) })
		if d != nil && d.mergeState.hasCollapsibleGaps() {
			allExp := d.mergeState.allGapsExpanded()
			foldKey := "foldAll"
			if !allExp {
				foldKey = "unfoldAll"
			}
			button(foldKey, loading, func() {
				d.mergeState.setAllGapsExpanded(!allExp)
			})
		}
		for _, pair := range [][2]string{{"ours", ":ours"}, {"theirs", ":theirs"}, {"editor", ":editor"}, {"external", ""}} {
			button(pair[0], loading || dirty || (!f.Manual && (pair[1] == ":ours" || pair[1] == ":theirs")), func() { a.finishConflictFile(p, pair[1]) })
		}
	})
}

func (a *App) renderConflictBlockToolbar(
	c *ui.Context,
	p *ProjectUIState,
	d *conflictDocument,
	ms *conflictMergeState,
	loading bool,
	button func(key string, off bool, fn func()),
) {
	s := &p.ConflictUI
	n := s.block
	b := &d.blocks[n]
	remaining := 0
	for j := range d.blocks {
		if !d.blocks[j].done {
			remaining++
		}
	}

	applySelected := func(right bool) {
		if !b.hasSelected(right) {
			s.err = a.tr.T("conflict.noSelection")
			return
		}
		ms.recordUndo(d, n)
		text, _ := b.applySelectedLines(right)
		s.err = ""
		ms.replaceResultBlock(d, n, text)
		ms.syncBaseline(d, n)
	}

	ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
		button("prev", loading || n == 0, func() {
			s.block--
			ms.pendingScrollBlock = s.block
		})
		posLabel := a.tr.Tf("conflict.position", n+1, len(d.blocks), remaining)
		badgeTone := components.BadgeWarning
		if b.done {
			posLabel += " ✓"
			badgeTone = components.BadgeSuccess
		}
		components.Badge(c.Key("conflict-block-badge"), posLabel, components.BadgeOptions{
			Tone: badgeTone,
		})
		button("next", loading || n+1 == len(d.blocks), func() {
			s.block++
			ms.pendingScrollBlock = s.block
		})
		button("acceptleft", loading, func() {
			ms.recordUndo(d, n)
			b.accept(&b.left)
			s.err = ""
			ms.replaceResultBlock(d, n, bufferText(b.left.Buffer))
			ms.syncBaseline(d, n)
		})
		button("acceptright", loading, func() {
			ms.recordUndo(d, n)
			b.accept(&b.right)
			s.err = ""
			ms.replaceResultBlock(d, n, bufferText(b.right.Buffer))
			ms.syncBaseline(d, n)
		})
		button("applyLeft", loading || !b.hasSelected(false), func() { applySelected(false) })
		button("applyRight", loading || !b.hasSelected(true), func() { applySelected(true) })
		button("complete", loading || b.done, func() {
			if b.done {
				return
			}
			ms.recordUndo(d, n)
			b.done = true
			s.err = ""
			ms.highlightsDirty = true
			ms.syncBaseline(d, n)
		})
		button("save", loading || remaining != 0, func() { a.finishConflictFile(p, "manual") })
	})
}

func (a *App) renderConflictMergeEditors(
	c *ui.Context,
	p *ProjectUIState,
	d *conflictDocument,
	ms *conflictMergeState,
	f jj.ConflictEntry,
) {
	t := c.Theme()
	s := &p.ConflictUI
	pal := a.buildConflictMergePalette(c)
	ms.leftEd.Theme = a.theme.Editor
	ms.resultEd.Theme = a.theme.Editor
	ms.rightEd.Theme = a.theme.Editor
	ms.leftEd.Font = a.theme.MonoFont
	ms.resultEd.Font = a.theme.MonoFont
	ms.rightEd.Font = a.theme.MonoFont
	ms.syncHighlights(d, pal, t.Dark, s.block)
	a.syncConflictFolds(ms)
	ms.applyPendingScroll()
	ms.syncScrolls()

	a.attachConflictEditorInput(p, ms)

	leftGM := computeConflictGutterMetrics(ms, false)
	rightGM := computeConflictGutterMetrics(ms, true)

	// 三栏标题行（与下方装订线宽度严格对齐）
	ui.Row(c.Key("conflict-pane-headers")).FillWidth().Gap(0).Padding(2, 0, 2, 0).Children(func() {
		ui.Row(c).Width(0).Grow(1).Padding(0, 6).Children(func() {
			components.Text(c, a.tr.T("conflict.left")).Bold().FontSize(11.5).TextColor(pal.leftMark).SingleLine()
		})
		ui.Box(c).Width(leftGM.gutterW).Shrink(0)
		ui.Row(c).Width(0).Grow(1).Padding(0, 6).Children(func() {
			components.Text(c, a.tr.T("conflict.result")).Bold().FontSize(11.5).SingleLine()
		})
		ui.Box(c).Width(rightGM.gutterW).Shrink(0)
		ui.Row(c).Width(0).Grow(1).Padding(0, 6).Children(func() {
			components.Text(c, a.tr.T("conflict.right")).Bold().FontSize(11.5).TextColor(pal.rightMark).SingleLine()
		})
	})

	// 整文件三栏 + 双飘带装订线
	activeIdx := s.block
	activeDone := d.blocks[activeIdx].done
	leftBarCol, leftFrameCol := pal.leftMark, pal.leftMark.Alpha(0.78)
	resBarCol, resFrameCol := pal.resultMark, pal.resultMark.Alpha(0.78)
	rightBarCol, rightFrameCol := pal.rightMark, pal.rightMark.Alpha(0.78)
	if activeDone {
		leftBarCol, leftFrameCol = pal.resolvedActiveBar, pal.resolvedActiveFrame
		resBarCol, resFrameCol = pal.resolvedActiveBar, pal.resolvedActiveFrame
		rightBarCol, rightFrameCol = pal.resolvedActiveBar, pal.resolvedActiveFrame
	}
	editorKey := f.Path
	if d.filePath != "" {
		editorKey = d.filePath
	}
	ui.Row(c.Key("conflict-merge-root")).FillWidth().Grow(1).MinHeight(0).Gap(0).
		Border(1, pal.border).Radius(6).Clip().Background(pal.bg).Children(func() {
		editor.View(c.Key(fmt.Sprintf("conflict-full-left-%s", s.rev.CommitID+"/"+editorKey)), &ms.leftEd).
			Width(0).Grow(1).FillHeight().MinWidth(0).
			DrawOver(func(pt *ui.Painter, r ui.Rect) {
				paintActiveConflictBlockFrame(pt, r, &ms.leftEd, ms.leftRanges[activeIdx], leftBarCol, leftFrameCol, -1)
			})
		a.renderConflictRibbonGutter(c, p, d, ms, pal, false)
		editor.View(c.Key(fmt.Sprintf("conflict-full-result-%s", s.rev.CommitID+"/"+editorKey)), &ms.resultEd).
			Width(0).Grow(1).FillHeight().MinWidth(0).
			DrawOver(func(pt *ui.Painter, r ui.Rect) {
				paintActiveConflictBlockFrame(pt, r, &ms.resultEd, ms.resultRanges[activeIdx], resBarCol, resFrameCol, 0)
			})
		a.renderConflictRibbonGutter(c, p, d, ms, pal, true)
		editor.View(c.Key(fmt.Sprintf("conflict-full-right-%s", s.rev.CommitID+"/"+editorKey)), &ms.rightEd).
			Width(0).Grow(1).FillHeight().MinWidth(0).
			DrawOver(func(pt *ui.Painter, r ui.Rect) {
				paintActiveConflictBlockFrame(pt, r, &ms.rightEd, ms.rightRanges[activeIdx], rightBarCol, rightFrameCol, 1)
			})
	})
}

func (a *App) attachConflictEditorInput(p *ProjectUIState, ms *conflictMergeState) {
	s := &p.ConflictUI
	handleUndoRedo := func(ev ui.InputEvent) bool {
		if isConflictUndoInput(ev) {
			a.undoConflictStep(p)
			return true
		}
		if isConflictRedoInput(ev) {
			a.redoConflictStep(p)
			return true
		}
		return false
	}
	selectBlockAt := func(ed *editor.State, ranges []conflictLineRange, y float32) {
		if idx := conflictBlockAtY(ed, ranges, y); idx >= 0 && idx != s.block {
			s.block = idx
			s.err = ""
			ms.highlightsDirty = true
		}
	}
	ms.leftEd.OnInput = func(ev ui.InputEvent) bool {
		if handleUndoRedo(ev) {
			return true
		}
		if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
			selectBlockAt(&ms.leftEd, ms.leftRanges, ev.Y)
		}
		if ev.Kind == ui.InputScroll && ev.DY != 0 && math.Abs(float64(ev.DY)) >= math.Abs(float64(ev.DX)) {
			ms.scrollFromLeft(ms.leftEd.ScrollY() + float64(ev.DY))
			return true
		}
		return false
	}
	ms.resultEd.OnInput = func(ev ui.InputEvent) bool {
		if handleUndoRedo(ev) {
			return true
		}
		if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
			selectBlockAt(&ms.resultEd, ms.resultRanges, ev.Y)
		}
		if ev.Kind == ui.InputScroll && ev.DY != 0 && math.Abs(float64(ev.DY)) >= math.Abs(float64(ev.DX)) {
			ms.scrollFromResult(ms.resultEd.ScrollY() + float64(ev.DY))
			return true
		}
		return false
	}
	ms.rightEd.OnInput = func(ev ui.InputEvent) bool {
		if handleUndoRedo(ev) {
			return true
		}
		if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
			selectBlockAt(&ms.rightEd, ms.rightRanges, ev.Y)
		}
		if ev.Kind == ui.InputScroll && ev.DY != 0 && math.Abs(float64(ev.DY)) >= math.Abs(float64(ev.DX)) {
			ms.scrollFromRight(ms.rightEd.ScrollY() + float64(ev.DY))
			return true
		}
		return false
	}
}
