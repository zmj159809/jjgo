package uiapp

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/i18n"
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
		components.Button(c.Key("conflict-"+key), a.tr.T("conflict."+key), components.ButtonSecondary).
			Padding(3, 8).FontSize(11.5).Disabled(off).OnClick(fn)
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
				if !f.Manual {
					a.renderConflictUnsupportedCard(c, p, f, loading)
				} else if !loading && s.err != "" {
					a.renderConflictFallbackCard(c, p, s.err, loading)
				}
				return
			}

			// Modify/Delete 默认展示决策卡片，用户可一键保留、删除或切入三栏合并。
			if d.isModifyDelete() && !d.modifyDeleteShowMerge {
				a.renderConflictModifyDeleteCard(c, p, f, d, loading)
				return
			}

			ms := &d.mergeState
			ms.syncExternalBlockEdits(d, s.block)
			ms.syncFromResultEditor(d, s.block)

			if d.isMultiSided() && len(d.blocks) > 0 {
				a.renderConflictMultiSideSelectors(c, p, d, ms, loading)
			}
			a.renderConflictBlockToolbar(c, p, d, ms, loading, button)
			a.renderConflictMergeEditors(c, p, d, ms, f)
		})
}

func conflictShortSideLabel(tr *i18n.Translator, labels []string, idx int) string {
	base := tr.Tf("conflict.sideShort", idx+1)
	if idx < 0 || idx >= len(labels) {
		return base
	}
	name := strings.TrimSpace(labels[idx])
	// 去除 JJ 快照头中冗余的 "side #N " 前缀与外层括号，避免侧标签重复或截断。
	prefix := fmt.Sprintf("side #%d", idx+1)
	if strings.HasPrefix(strings.ToLower(name), prefix) {
		name = strings.TrimSpace(name[len(prefix):])
		if strings.HasPrefix(name, "(") && strings.HasSuffix(name, ")") && len(name) >= 2 {
			name = strings.TrimSpace(name[1 : len(name)-1])
		}
	}
	if name == "" {
		return base
	}
	runes := []rune(name)
	if len(runes) > 20 {
		name = string(runes[:19]) + "…"
	}
	return base + ": " + name
}

func (a *App) renderConflictDocBadges(c *ui.Context, f jj.ConflictEntry, d *conflictDocument) {
	t := c.Theme()
	switch {
	case !f.Manual || f.Kind == jj.ConflictUnsupported:
		renderConflictTagPill(c, "conflict-doc-unsup", a.tr.T("conflict.badgeUnsupported"), t.Danger, t.Danger.Alpha(0.14), t.Danger.Alpha(0.4))
	case d != nil && d.isMultiSided():
		n := len(d.sideLabels)
		if n < 3 {
			n = len(f.Added)
		}
		if n < 3 {
			n = 3
		}
		col := a.conflictMultiSidedColor(t)
		renderConflictTagPill(c, "conflict-doc-multi", a.tr.Tf("conflict.badgeMultiSided", n), col, col.Alpha(0.15), col.Alpha(0.45))
	case d != nil && d.isModifyDelete():
		renderConflictTagPill(c, "conflict-doc-moddel", a.tr.T("conflict.badgeModDel"), t.Warning, t.Warning.Alpha(0.16), t.Warning.Alpha(0.45))
	case d != nil && d.isAddAdd():
		renderConflictTagPill(c, "conflict-doc-addadd", a.tr.T("conflict.badgeAddAdd"), t.Accent, t.Accent.Alpha(0.14), t.Accent.Alpha(0.4))
	}
	if d != nil && d.hasExecMismatch {
		renderConflictTagPill(c, "conflict-doc-exec", a.tr.T("conflict.badgeExec"), t.Warning, t.Warning.Alpha(0.14), t.Warning.Alpha(0.4))
	}
	if d != nil && d.hasNoTrailingNewline {
		renderConflictTagPill(c, "conflict-doc-noeol", a.tr.T("conflict.badgeNoEOL"), t.TextMuted, t.TextMuted.Alpha(0.14), t.TextMuted.Alpha(0.35))
	}
}

func (a *App) renderConflictUnsupportedCard(c *ui.Context, p *ProjectUIState, f jj.ConflictEntry, loading bool) {
	msg := a.tr.T("conflict.unsupported")
	if detail := f.DescribeConflict(); detail != "" {
		msg = a.tr.Tf("conflict.unsupportedDetail", detail)
	}
	a.renderConflictFallbackCard(c, p, msg, loading)
}

func (a *App) renderConflictFallbackCard(c *ui.Context, p *ProjectUIState, msg string, loading bool) {
	t := c.Theme()
	ui.Column(c.Key("conflict-unsupported-card")).FillWidth().Padding(t.Space(2.5)).Gap(t.Space(1.5)).
		Background(t.Warning.Alpha(0.10)).Border(1, t.Warning.Alpha(0.40)).Radius(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.TriangleAlert()).Size(16, 16).TextColor(t.Warning).Shrink(0)
			components.Text(c, msg).FontSize(12.5).TextColor(t.Text)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			components.Button(c.Key("conflict-unsupported-external"), a.tr.T("conflict.external"), components.ButtonSecondary).
				Disabled(loading).OnClick(func() { a.finishConflictFile(p, "") })
		})
	})
}

func (a *App) renderConflictModifyDeleteCard(c *ui.Context, p *ProjectUIState, f jj.ConflictEntry, d *conflictDocument, loading bool) {
	t := c.Theme()
	presentIdx := d.presentSideIdx()
	deletedIdx := 0
	if presentIdx == 0 && len(d.sideLabels) > 1 {
		deletedIdx = 1
	}
	presentLabel := conflictShortSideLabel(a.tr, d.sideLabels, presentIdx)
	deletedLabel := conflictShortSideLabel(a.tr, d.sideLabels, deletedIdx)

	presentText := conflictSideResultText(d, presentIdx)

	ui.Column(c.Key("conflict-moddel-card")).FillWidth().Grow(1).MinHeight(0).Gap(t.Space(1.5)).Children(func() {
		// 1. 琥珀色冲突说明横幅。
		ui.Row(c.Key("conflict-moddel-banner")).FillWidth().Padding(10, 12).Gap(8).AlignItems(ui.Center).
			Background(t.Warning.Alpha(0.14)).Border(1, t.Warning.Alpha(0.45)).Radius(8).Children(func() {
			components.Icon(c, lucide.TriangleAlert()).Size(15, 15).TextColor(t.Warning).Shrink(0)
			components.Text(c, a.tr.Tf("conflict.modDelBanner", presentLabel, deletedLabel, f.DescribeConflict())).
				FontSize(12).TextColor(t.Text)
		})

		// 2. 四项决策按钮：保留现存侧 / 删除文件 / 在三栏中编辑合并 / 外部工具（存在 +x 差异时附可执行位开关）。
		ui.Row(c.Key("conflict-moddel-actions")).FillWidth().Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
			components.Button(c.Key("conflict-moddel-keep"), a.tr.T("conflict.keepPresent"), components.ButtonPrimary).
				Disabled(loading).OnClick(func() {
				// 不提前修改 d，确保保存失败时卡片仍保持未脏且可切换文件。
				a.finishConflictText(p, presentText)
			})
			components.Button(c.Key("conflict-moddel-delete"), a.tr.T("conflict.acceptDelete"), components.ButtonSecondary).
				Disabled(loading).TextColor(t.Danger).Border(1, t.Danger.Alpha(0.55)).
				OnClick(func() {
					a.finishConflictDelete(p)
				})
			components.Button(c.Key("conflict-moddel-3way"), a.tr.T("conflict.openIn3Way"), components.ButtonSecondary).
				Disabled(loading).OnClick(func() {
				d.modifyDeleteShowMerge = true
			})
			components.Button(c.Key("conflict-moddel-external"), a.tr.T("conflict.external"), components.ButtonGhost).
				Disabled(loading).OnClick(func() {
				a.finishConflictFile(p, "")
			})
			if d.hasExecMismatch {
				components.Checkbox(c.Key("conflict-moddel-exec-toggle"), &d.targetExecutable, a.tr.T("conflict.execToggle")).
					Disabled(loading)
			}
		})

		// 3. 左右对照预览卡：现存侧全文 vs 已删除占位提示。
		ui.Row(c.Key("conflict-moddel-previews")).FillWidth().Grow(1).MinHeight(0).Gap(10).Children(func() {
			ui.Column(c.Key("conflict-moddel-present")).Width(0).Grow(1).FillHeight().MinWidth(0).
				Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(6).Clip().Children(func() {
				ui.Row(c).FillWidth().Padding(6, 10).Background(t.Background).Border(0, t.Border).Children(func() {
					components.Text(c, a.tr.Tf("conflict.modDelPresentPane", presentLabel)).Bold().FontSize(11.5).TextColor(a.theme.Added).SingleLine()
				})
				ui.Box(c).FillWidth().Height(1).Background(a.theme.SubtleBorder)
				ui.Scroll(c.Key("conflict-moddel-present-scroll")).FillWidth().Grow(1).MinHeight(0).Padding(8, 10).Children(func() {
					components.Text(c, presentText).Font(a.theme.MonoFont.Family).FontSize(12)
				})
			})
			ui.Column(c.Key("conflict-moddel-deleted")).Width(0).Grow(1).FillHeight().MinWidth(0).
				Background(t.Background).Border(1, t.Warning.Alpha(0.35)).Radius(6).Clip().Children(func() {
				ui.Row(c).FillWidth().Padding(6, 10).Background(t.Warning.Alpha(0.08)).Children(func() {
					components.Text(c, a.tr.Tf("conflict.modDelDeletedPane", deletedLabel)).Bold().FontSize(11.5).TextColor(t.Warning).SingleLine()
				})
				ui.Box(c).FillWidth().Height(1).Background(t.Warning.Alpha(0.25))
				ui.Column(c).FillWidth().Grow(1).MinHeight(0).Center().Padding(16).Children(func() {
					components.Text(c, a.tr.T("conflict.absentSide")).FontSize(12.5).TextColor(t.TextMuted)
				})
			})
		})
	})
}

func (a *App) renderConflictMultiSideSelectors(
	c *ui.Context,
	p *ProjectUIState,
	d *conflictDocument,
	ms *conflictMergeState,
	loading bool,
) {
	t := c.Theme()
	s := &p.ConflictUI
	b := &d.blocks[s.block]
	sideCount := len(b.addedSides)
	if sideCount < 2 {
		return
	}
	multiCol := a.conflictMultiSidedColor(t)
	leftCol := a.theme.SelectedAccent
	if leftCol.A == 0 {
		leftCol = t.Accent
	}
	rightCol := a.theme.Added
	if rightCol.A == 0 {
		rightCol = t.Success
	}

	renderTabs := func(prefix string, activeIdx int, activeCol ui.Color, isRight bool) {
		for idx := 0; idx < sideCount; idx++ {
			sideIdx := idx
			label := conflictShortSideLabel(a.tr, d.sideLabels, sideIdx)
			fullTip := label
			if sideIdx < len(d.sideLabels) && d.sideLabels[sideIdx] != "" {
				fullTip = d.sideLabels[sideIdx]
			}
			variant := components.ButtonGhost
			if sideIdx == activeIdx {
				variant = components.ButtonSecondary
			}
			btn := components.Button(c.Key(fmt.Sprintf("%s-%d", prefix, sideIdx)), label, variant).
				Padding(2, 8).FontSize(11).Disabled(loading).Tooltip(fullTip)
			if sideIdx == activeIdx {
				btn.Background(activeCol.Alpha(0.16)).Border(1, activeCol.Alpha(0.55)).TextColor(activeCol)
			}
			btn.OnClick(func() {
				if sideIdx == activeIdx {
					return
				}
				nextLeft, nextRight := b.leftSideIdx, b.rightSideIdx
				if isRight {
					if sideIdx == b.leftSideIdx {
						nextLeft, nextRight = b.rightSideIdx, b.leftSideIdx
					} else {
						nextRight = sideIdx
					}
				} else {
					if sideIdx == b.rightSideIdx {
						nextLeft, nextRight = b.rightSideIdx, b.leftSideIdx
					} else {
						nextLeft = sideIdx
					}
				}
				ms.recordUndo(d, s.block)
				d.switchViewSides(nextLeft, nextRight)
			})
		}
	}

	ui.Row(c.Key("conflict-multiside-bar")).FillWidth().Gap(8).Wrap().AlignItems(ui.Center).
		Padding(4, 8).Background(multiCol.Alpha(0.08)).Border(1, multiCol.Alpha(0.28)).Radius(6).Children(func() {
		ui.Row(c).Gap(4).AlignItems(ui.Center).Wrap().Children(func() {
			components.Text(c, a.tr.T("conflict.leftSideLabel")).FontSize(11).Bold().TextColor(leftCol).SingleLine()
			renderTabs("conflict-left-side-tab", b.leftSideIdx, leftCol, false)
		})
		ui.Box(c).Width(1).Height(16).Background(a.theme.SubtleBorder)
		ui.Row(c).Gap(4).AlignItems(ui.Center).Wrap().Children(func() {
			components.Text(c, a.tr.T("conflict.rightSideLabel")).FontSize(11).Bold().TextColor(rightCol).SingleLine()
			renderTabs("conflict-right-side-tab", b.rightSideIdx, rightCol, true)
		})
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
	t := c.Theme()
	s := &p.ConflictUI
	showModDelCard := d != nil && d.isModifyDelete() && !d.modifyDeleteShowMerge
	ui.Row(c).Gap(5).Wrap().AlignItems(ui.Center).Children(func() {
		button("prevFile", loading || dirty || idx == 0, func() { a.loadConflictFile(p, idx-1) })
		components.Text(c, fmt.Sprintf("%d/%d  %s", idx+1, len(s.files), f.Path)).FontSize(12.5).SingleLine()
		a.renderConflictDocBadges(c, f, d)
		button("nextFile", loading || dirty || idx+1 >= len(s.files), func() { a.loadConflictFile(p, idx+1) })
		if showModDelCard || !f.Manual {
			// Modify/Delete 与不支持应用内合并的卡片内已提供明确操作按钮，顶部仅保留文件导航与徽标。
			return
		}
		if d != nil && d.isModifyDelete() && d.modifyDeleteShowMerge {
			a.renderConflictBackToModDelButton(c, p, idx, f, d, dirty, loading)
		}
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
		if d != nil && d.hasExecMismatch {
			components.Checkbox(c.Key("conflict-exec-toggle"), &d.targetExecutable, a.tr.T("conflict.execToggle")).
				Disabled(loading)
		}
		if d != nil && d.isMultiSided() {
			multiCol := a.conflictMultiSidedColor(t)
			components.Button(c.Key("conflict-useBaseAll"), a.tr.T("conflict.useBaseAll"), components.ButtonSecondary).
				Padding(3, 8).FontSize(11.5).Border(1, multiCol.Alpha(0.55)).TextColor(multiCol).
				Disabled(loading).OnClick(func() {
				ms := &d.mergeState
				ms.recordUndo(d, s.block)
				d.acceptAllBase()
				s.err = ""
				// 清空已编辑公共行后强制重建三栏编辑器，确保界面显示与 Save 写盘一致。
				ms.ready = false
				ms.sidePanesDirty = false
			})
			for _, pair := range [][2]string{{"editor", ":editor"}, {"external", ""}} {
				button(pair[0], loading || dirty, func() { a.finishConflictFile(p, pair[1]) })
			}
			return
		}
		for _, pair := range [][2]string{{"ours", ":ours"}, {"theirs", ":theirs"}, {"editor", ":editor"}, {"external", ""}} {
			button(pair[0], loading || dirty || (!f.Manual && (pair[1] == ":ours" || pair[1] == ":theirs")), func() { a.finishConflictFile(p, pair[1]) })
		}
	})
}

func (a *App) renderConflictBackToModDelButton(
	c *ui.Context,
	p *ProjectUIState,
	idx int,
	f jj.ConflictEntry,
	d *conflictDocument,
	dirty, loading bool,
) {
	t := c.Theme()
	s := &p.ConflictUI
	label := a.tr.T("conflict.backToModDel")
	components.Button(c.Key("conflict-backToModDel"), "", components.ButtonSecondary).
		Padding(3, 8).FontSize(11.5).
		Border(1, t.Warning.Alpha(0.55)).Background(t.Warning.Alpha(0.10)).TextColor(t.Warning).
		Label(label).
		Tooltip(a.tr.T("conflict.backToModDelTip")).
		Disabled(loading).
		Children(func() {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				components.Icon(c, lucide.ArrowLeft()).Size(12, 12).TextColor(t.Warning).Shrink(0)
				components.Text(c, label).FontSize(11.5).TextColor(t.Warning).SingleLine()
			})
		}).OnClick(func() {
		if !dirty {
			d.modifyDeleteShowMerge = false
			s.err = ""
			return
		}
		a.confirmDlg = ConfirmDialogState{
			Open:          true,
			ProjectID:     p.ID,
			Title:         a.tr.T("conflict.backToModDelConfirmTitle"),
			Message:       a.tr.Tf("conflict.backToModDelConfirmMsg", f.Path),
			DangerWarning: a.tr.T("conflict.backToModDelConfirmWarn"),
			OnConfirm: func() {
				if a.projects[p.ID] != p || s.busy || s.fileLoading || s.selected != idx || s.doc != d {
					return
				}
				a.loadConflictFileMode(p, idx, true)
			},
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

	ui.Row(c).Gap(4).Wrap().AlignItems(ui.Center).Children(func() {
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
		components.Badge(c.Key(fmt.Sprintf("conflict-block-badge-%d-%d-%v", n, remaining, b.done)), posLabel, components.BadgeOptions{
			Tone: badgeTone,
		})
		button("next", loading || n+1 == len(d.blocks), func() {
			s.block++
			ms.pendingScrollBlock = s.block
		})
		if d.isMultiSided() {
			multiCol := a.conflictMultiSidedColor(c.Theme())
			button("acceptCurrentLeft", loading, func() {
				ms.recordUndo(d, n)
				b.acceptSide(b.leftSideIdx)
				s.err = ""
				ms.replaceResultBlock(d, n, bufferText(b.result.Buffer))
				ms.syncBaseline(d, n)
			})
			button("acceptCurrentRight", loading, func() {
				ms.recordUndo(d, n)
				b.acceptSide(b.rightSideIdx)
				s.err = ""
				ms.replaceResultBlock(d, n, bufferText(b.result.Buffer))
				ms.syncBaseline(d, n)
			})
			components.Button(c.Key("conflict-useBase"), a.tr.T("conflict.useBase"), components.ButtonSecondary).
				Padding(3, 8).FontSize(11.5).Border(1, multiCol.Alpha(0.55)).TextColor(multiCol).
				Disabled(loading).OnClick(func() {
				ms.recordUndo(d, n)
				b.acceptBase()
				s.err = ""
				ms.replaceResultBlock(d, n, b.baseChoiceText())
				ms.syncBaseline(d, n)
			})
		} else {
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
		}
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
	leftHeader := a.tr.T("conflict.left")
	rightHeader := a.tr.T("conflict.right")
	if d.isMultiSided() && len(d.blocks) > 0 {
		cur := &d.blocks[s.block]
		leftHeader = conflictShortSideLabel(a.tr, d.sideLabels, cur.leftSideIdx)
		rightHeader = conflictShortSideLabel(a.tr, d.sideLabels, cur.rightSideIdx)
	}
	ui.Row(c.Key("conflict-pane-headers")).FillWidth().Gap(0).Padding(2, 0, 2, 0).Children(func() {
		ui.Row(c).Width(0).Grow(1).Padding(0, 6).Children(func() {
			components.Text(c, leftHeader).Bold().FontSize(11.5).TextColor(pal.leftMark).SingleLine().Ellipsis("…")
		})
		ui.Box(c).Width(leftGM.gutterW).Shrink(0)
		ui.Row(c).Width(0).Grow(1).Padding(0, 6).Children(func() {
			components.Text(c, a.tr.T("conflict.result")).Bold().FontSize(11.5).SingleLine()
		})
		ui.Box(c).Width(rightGM.gutterW).Shrink(0)
		ui.Row(c).Width(0).Grow(1).Padding(0, 6).Children(func() {
			components.Text(c, rightHeader).Bold().FontSize(11.5).TextColor(pal.rightMark).SingleLine().Ellipsis("…")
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
