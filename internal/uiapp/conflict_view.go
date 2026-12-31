package uiapp

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/i18n"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/uikit"
)

func (a *App) renderConflictView(p *ProjectUIState) {
	// The merge editors and gutter palettes share a theme snapshot.
	ui.DynamicOn(ui.Current().Theme, func(_ *ui.Theme) {
		a.renderConflictContent(p)
	})
}

func (a *App) renderConflictContent(p *ProjectUIState) {
	c := ui.Current()
	if p == nil {
		return
	}
	s := &p.ConflictUI
	s.ensureSignals()
	// 1. 注册冲突视图专属撤销/重做快捷键（筛选输入框聚焦时跳过）。
	a.installConflictUndoShortcuts(p)

	showSidebar := func() bool {
		_ = s.revSig.Get()
		available := (!s.busy || s.fileLoading) && s.loaded && s.rev.CommitID == s.head.Commit && (len(s.files) > 0 || len(s.resolvedFiles) > 0)
		return available && !s.sidebarCollapsed
	}

	ui.Column().Key("conflict-view").Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
	).Children(func() {
		// 2. 渲染顶部标题栏（侧栏切换、变更 ID、加载/提示/错误状态）。
		a.renderConflictHeaderBar(s)

		// 3. 按侧栏状态渲染冲突文件侧栏与整文件三栏合并主卡片。
		ui.Show(showSidebar, func() {
			ui.SplitPercent(ensureSignal(&p.SplitSignals.Conflict, 20), func() {
				a.renderConflictSidebar(p)
			}, func() {
				a.renderConflictMainCard(p)
			}).Reset(20).Key("conflict-main-split").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
		}, func() {
			ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
				a.renderConflictMainCard(p)
			})
		})
	})
}

func (a *App) installConflictUndoShortcuts(p *ProjectUIState) {
	s := &p.ConflictUI
	guard := func(fn func()) func() {
		return func() {
			if s.filterEl.Focused() {
				return
			}
			fn()
		}
	}
	ui.Shortcut(ui.Ctrl, ui.KeyZ, guard(func() { a.undoConflictStep(p) }))
	ui.Shortcut(ui.Ctrl, ui.KeyY, guard(func() { a.redoConflictStep(p) }))
	ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyZ, guard(func() { a.redoConflictStep(p) }))
	if ui.Cmd != ui.Ctrl {
		ui.Shortcut(ui.Cmd, ui.KeyY, guard(func() { a.redoConflictStep(p) }))
		ui.Shortcut(ui.Cmd, ui.KeyZ, guard(func() { a.undoConflictStep(p) }))
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, guard(func() { a.redoConflictStep(p) }))
	}
}

func (a *App) renderConflictHeaderBar(s *conflictUIState) {
	c := ui.Current()
	ui.Column().Key("conflict-header-bar").Style(
		style.Width(style.Fill),
		style.Background(style.Palette.Surface),
		style.BorderWidth(1),
		style.Radius(panelRadius),
		style.Dynamic(func() style.Attr {
			t := c.Theme()
			return style.Of(
				style.Padding(t.Space(1.25), t.Space(2)),
				style.Gap(t.Space(0.5)),
				style.BorderColor(a.currentTheme().SubtleBorder),
			)
		}),
	).Children(func() {
		ui.DynamicOn(s.revSig.Get, func(_ uint64) {
			showSidebarAvailable := (!s.busy || s.fileLoading) && s.loaded && s.rev.CommitID == s.head.Commit && (len(s.files) > 0 || len(s.resolvedFiles) > 0)
			ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
				if showSidebarAvailable {
					icon := icons.PanelLeftClose()
					tipKey := "conflict.collapseSidebar"
					if s.sidebarCollapsed {
						icon = icons.PanelLeftOpen()
						tipKey = "conflict.expandSidebar"
					}
					uikit.Button("", uikit.ButtonGhost).
						Key("conflict-sidebar-toggle").
						Style(style.Width(24), style.Height(22), style.Padding(0), style.Align(style.Center), style.Justify(style.Center), style.Radius(4)).
						Label(a.tr.T(tipKey)).
						Tooltip(a.tr.T(tipKey)).
						Children(func() {
							uikit.Icon(icon).Style(style.Width(14), style.Height(14))
						}).
						OnClick(func() {
							s.sidebarCollapsed = !s.sidebarCollapsed
							s.sidebarSyncPending = true
							s.bump()
						})
				}
				uikit.Text(a.tr.T("conflict.title") + "  " + s.rev.DisplayChangeID()).Style(style.FontWeight(style.Bold))
				if s.fileLoading && s.doc != nil {
					ui.Spacer()
					uikit.Text(a.tr.T("conflict.loadingFile")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
				}
			})
			if s.notice != "" {
				uikit.Text(s.notice).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			}
			if s.err != "" {
				uikit.Text(s.err).Style(style.FontSize(12), style.TextColor(style.Palette.Danger))
			}
		})
	})
}

func (a *App) renderConflictMainCard(p *ProjectUIState) {
	c := ui.Current()
	s := &p.ConflictUI
	button := func(key string, off bool, fn func()) {
		uikit.Button(a.tr.T("conflict."+key), uikit.ButtonSecondary).
			Key("conflict-"+key).
			Style(style.Padding(3, 8), style.FontSize(11.5)).
			Disabled(off).
			OnClick(fn)
	}
	ui.Column().Key("conflict-main-pane").Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(style.Palette.Surface),
		style.BorderWidth(1),
		style.Radius(panelRadius),
		style.Overflow(style.Clip),
		style.Dynamic(func() style.Attr {
			t := c.Theme()
			return style.Of(
				style.Padding(t.Space(2)),
				style.Gap(t.Space(1)),
				style.BorderColor(a.currentTheme().SubtleBorder),
			)
		}),
	).Children(func() {
		ui.Watch(s.revSig.Get, func(_, _ uint64) {
			d := s.doc
			if d == nil || !s.loaded || s.selected < 0 || s.selected >= len(s.files) {
				return
			}
			if s.block < 0 || s.block >= len(d.blocks) {
				s.block = 0
			}
			ms := &d.mergeState
			ms.ensureInit(d, s.block)
			ms.ensureSignals()
			ms.syncExternalBlockEdits(d, s.block)
			ms.syncFromResultEditor(d, s.block)
		})
		ui.DynamicOn(s.revSig.Get, func(_ uint64) {
			if s.busy && (!s.fileLoading || s.doc == nil) {
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					uikit.Text(a.tr.T("conflict.busy"))
					if s.cancel != nil {
						button("cancel", false, func() { s.cancel() })
					}
				})
				return
			}
			if !s.loaded {
				uikit.Text(a.tr.T("conflict.select"))
				return
			}
			if len(s.files) == 0 {
				uikit.Text(a.tr.T("conflict.none"))
				return
			}
			if s.rev.CommitID != s.head.Commit {
				uikit.Text(a.tr.T("conflict.confirmText"))
				ui.Row().Style(style.Gap(6)).Children(func() {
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

			a.renderConflictFileToolbar(p, i, f, d, dirty, loading, button)
			if d == nil {
				if !f.Manual {
					a.renderConflictUnsupportedCard(p, f, loading)
				} else if !loading && s.err != "" {
					a.renderConflictFallbackCard(p, s.err, loading)
				}
				return
			}

			// Modify/Delete 默认展示决策卡片，用户可一键保留、删除或切入三栏合并。
			if d.isModifyDelete() && !d.modifyDeleteShowMerge {
				a.renderConflictModifyDeleteCard(p, f, d, loading)
				return
			}

			ms := &d.mergeState
			if d.isMultiSided() && len(d.blocks) > 0 {
				a.renderConflictMultiSideSelectors(p, d, ms, loading)
			}
			a.renderConflictBlockToolbar(p, d, ms, loading, button)
			a.renderConflictMergeEditors(p, d, ms, f)
		})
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

func (a *App) renderConflictDocBadges(f jj.ConflictEntry, d *conflictDocument) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	switch {
	case !f.Manual || f.Kind == jj.ConflictUnsupported:
		renderConflictTagPill("conflict-doc-unsup", a.tr.T("conflict.badgeUnsupported"), t.Danger, t.Danger.Alpha(0.14), t.Danger.Alpha(0.4))
	case d != nil && d.isMultiSided():
		n := len(d.sideLabels)
		if n < 3 {
			n = len(f.Added)
		}
		if n < 3 {
			n = 3
		}
		col := a.conflictMultiSidedColor(t)
		renderConflictTagPill("conflict-doc-multi", a.tr.Tf("conflict.badgeMultiSided", n), col, col.Alpha(0.15), col.Alpha(0.45))
	case d != nil && d.isModifyDelete():
		renderConflictTagPill("conflict-doc-moddel", a.tr.T("conflict.badgeModDel"), t.Warning, t.Warning.Alpha(0.16), t.Warning.Alpha(0.45))
	case d != nil && d.isAddAdd():
		renderConflictTagPill("conflict-doc-addadd", a.tr.T("conflict.badgeAddAdd"), t.Accent, t.Accent.Alpha(0.14), t.Accent.Alpha(0.4))
	}
	if d != nil && d.hasExecMismatch {
		renderConflictTagPill("conflict-doc-exec", a.tr.T("conflict.badgeExec"), t.Warning, t.Warning.Alpha(0.14), t.Warning.Alpha(0.4))
	}
	if d != nil && d.hasNoTrailingNewline {
		renderConflictTagPill("conflict-doc-noeol", a.tr.T("conflict.badgeNoEOL"), t.TextMuted, t.TextMuted.Alpha(0.14), t.TextMuted.Alpha(0.35))
	}
}

func (a *App) renderConflictUnsupportedCard(p *ProjectUIState, f jj.ConflictEntry, loading bool) {
	msg := a.tr.T("conflict.unsupported")
	if detail := f.DescribeConflict(); detail != "" {
		msg = a.tr.Tf("conflict.unsupportedDetail", detail)
	}
	a.renderConflictFallbackCard(p, msg, loading)
}

func (a *App) renderConflictFallbackCard(p *ProjectUIState, msg string, loading bool) {
	c := ui.Current()
	ui.Column().Key("conflict-unsupported-card").Style(
		style.Width(style.Fill),
		style.BorderWidth(1),
		style.Radius(8),
		style.Dynamic(func() style.Attr {
			t := c.Theme()
			return style.Of(
				style.Padding(t.Space(2.5)),
				style.Gap(t.Space(1.5)),
				style.Background(t.Warning.Alpha(0.10)),
				style.BorderColor(t.Warning.Alpha(0.40)),
			)
		}),
	).Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			uikit.Icon(icons.TriangleAlert()).Style(style.Width(16), style.Height(16), style.TextColor(style.Palette.Warning), style.NoShrink(true))
			uikit.Text(msg).Style(style.FontSize(12.5), style.TextColor(style.Palette.Text))
		})
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			uikit.Button(a.tr.T("conflict.external"), uikit.ButtonSecondary).
				Key("conflict-unsupported-external").
				Disabled(loading).
				OnClick(func() { a.finishConflictFile(p, "") })
		})
	})
}

func (a *App) renderConflictModifyDeleteCard(p *ProjectUIState, f jj.ConflictEntry, d *conflictDocument, loading bool) {
	c := ui.Current()
	presentIdx := d.presentSideIdx()
	deletedIdx := 0
	if presentIdx == 0 && len(d.sideLabels) > 1 {
		deletedIdx = 1
	}
	presentLabel := conflictShortSideLabel(a.tr, d.sideLabels, presentIdx)
	deletedLabel := conflictShortSideLabel(a.tr, d.sideLabels, deletedIdx)

	presentText := conflictSideResultText(d, presentIdx)

	ui.Column().Key("conflict-moddel-card").Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1.5)) }),
	).Children(func() {
		// 1. 琥珀色冲突说明横幅。
		ui.Row().Key("conflict-moddel-banner").Style(
			style.Width(style.Fill),
			style.Padding(10, 12),
			style.Gap(8),
			style.Align(style.Center),
			style.BorderWidth(1),
			style.Radius(8),
			style.Dynamic(func() style.Attr {
				t := c.Theme()
				return style.Of(
					style.Background(t.Warning.Alpha(0.14)),
					style.BorderColor(t.Warning.Alpha(0.45)),
				)
			}),
		).Children(func() {
			uikit.Icon(icons.TriangleAlert()).Style(style.Width(15), style.Height(15), style.TextColor(style.Palette.Warning), style.NoShrink(true))
			uikit.Text(a.tr.Tf("conflict.modDelBanner", presentLabel, deletedLabel, f.DescribeConflict())).
				Style(style.FontSize(12), style.TextColor(style.Palette.Text))
		})

		// 2. 四项决策按钮：保留现存侧 / 删除文件 / 在三栏中编辑合并 / 外部工具（存在 +x 差异时附可执行位开关）。
		ui.Row().Key("conflict-moddel-actions").Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
			uikit.Button(a.tr.T("conflict.keepPresent"), uikit.ButtonPrimary).
				Key("conflict-moddel-keep").
				Disabled(loading).
				OnClick(func() {
					a.finishConflictText(p, presentText)
				})
			uikit.Button(a.tr.T("conflict.acceptDelete"), uikit.ButtonSecondary).
				Key("conflict-moddel-delete").
				Style(
					style.BorderWidth(1),
					style.TextColor(style.Palette.Danger),
					style.Dynamic(func() style.Attr { return style.BorderColor(c.Theme().Danger.Alpha(0.55)) }),
				).
				Disabled(loading).
				OnClick(func() {
					a.finishConflictDelete(p)
				})
			uikit.Button(a.tr.T("conflict.openIn3Way"), uikit.ButtonSecondary).
				Key("conflict-moddel-3way").
				Disabled(loading).
				OnClick(func() {
					d.modifyDeleteShowMerge = true
					p.ConflictUI.bump()
				})
			uikit.Button(a.tr.T("conflict.external"), uikit.ButtonGhost).
				Key("conflict-moddel-external").
				Disabled(loading).
				OnClick(func() {
					a.finishConflictFile(p, "")
				})
			if d.hasExecMismatch {
				execSig := ui.NewSignal(d.targetExecutable)
				ui.Watch(execSig.Get, func(v, _ bool) { d.targetExecutable = v })
				uikit.Checkbox(execSig, a.tr.T("conflict.execToggle")).Key("conflict-moddel-exec-toggle").Disabled(loading)
			}
		})

		// 3. 左右对照预览卡：现存侧全文 vs 已删除占位提示。
		ui.Row().Key("conflict-moddel-previews").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(10)).Children(func() {
			ui.Column().Key("conflict-moddel-present").Style(
				style.Width(0),
				style.Grow(1),
				style.Height(style.Fill),
				style.MinWidth(0),
				style.Background(style.Palette.Surface),
				style.BorderWidth(1),
				style.Radius(6),
				style.Overflow(style.Clip),
				style.Dynamic(func() style.Attr { return style.BorderColor(a.currentTheme().SubtleBorder) }),
			).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Padding(6, 10), style.Background(style.Palette.Background)).Children(func() {
					uikit.Text(a.tr.Tf("conflict.modDelPresentPane", presentLabel)).Style(
						style.FontWeight(style.Bold),
						style.FontSize(11.5),
						style.TextColor(func() style.Color { return a.currentTheme().Added }),
						style.SingleLine(true),
					)
				})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(func() style.Color { return a.currentTheme().SubtleBorder }))
				ui.ScrollView().Key("conflict-moddel-present-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Padding(8, 10)).Children(func() {
					uikit.Text(presentText).Style(style.Font(func() string { return a.currentTheme().MonoFont.Family }), style.FontSize(12))
				})
			})
			ui.Column().Key("conflict-moddel-deleted").Style(
				style.Width(0),
				style.Grow(1),
				style.Height(style.Fill),
				style.MinWidth(0),
				style.Background(style.Palette.Background),
				style.BorderWidth(1),
				style.Radius(6),
				style.Overflow(style.Clip),
				style.Dynamic(func() style.Attr { return style.BorderColor(c.Theme().Warning.Alpha(0.35)) }),
			).Children(func() {
				ui.Row().Style(
					style.Width(style.Fill),
					style.Padding(6, 10),
					style.Dynamic(func() style.Attr { return style.Background(c.Theme().Warning.Alpha(0.08)) }),
				).Children(func() {
					uikit.Text(a.tr.Tf("conflict.modDelDeletedPane", deletedLabel)).Style(
						style.FontWeight(style.Bold),
						style.FontSize(11.5),
						style.TextColor(style.Palette.Warning),
						style.SingleLine(true),
					)
				})
				ui.Box().Style(
					style.Width(style.Fill),
					style.Height(1),
					style.Dynamic(func() style.Attr { return style.Background(c.Theme().Warning.Alpha(0.25)) }),
				)
				ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Align(style.Center), style.Justify(style.Center), style.Padding(16)).Children(func() {
					uikit.Text(a.tr.T("conflict.absentSide")).Style(style.FontSize(12.5), style.TextColor(style.Palette.TextMuted))
				})
			})
		})
	})
}

func (a *App) renderConflictMultiSideSelectors(
	p *ProjectUIState,
	d *conflictDocument,
	ms *conflictMergeState,
	loading bool,
) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	th := ui.Untrack(a.currentTheme)
	s := &p.ConflictUI
	b := &d.blocks[s.block]
	sideCount := len(b.addedSides)
	if sideCount < 2 {
		return
	}
	multiCol := a.conflictMultiSidedColor(t)
	leftCol := th.SelectedAccent
	if leftCol.A == 0 {
		leftCol = t.Accent
	}
	rightCol := th.Added
	if rightCol.A == 0 {
		rightCol = t.Success
	}

	renderTabs := func(prefix string, activeIdx int, activeCol style.Color, isRight bool) {
		for idx := 0; idx < sideCount; idx++ {
			sideIdx := idx
			label := conflictShortSideLabel(a.tr, d.sideLabels, sideIdx)
			fullTip := label
			if sideIdx < len(d.sideLabels) && d.sideLabels[sideIdx] != "" {
				fullTip = d.sideLabels[sideIdx]
			}
			variant := uikit.ButtonGhost
			if sideIdx == activeIdx {
				variant = uikit.ButtonSecondary
			}
			btnAttrs := []style.Attr{style.Padding(2, 8), style.FontSize(11)}
			if sideIdx == activeIdx {
				btnAttrs = append(btnAttrs,
					style.Background(activeCol.Alpha(0.16)),
					style.BorderWidth(1),
					style.BorderColor(activeCol.Alpha(0.55)),
					style.TextColor(activeCol),
				)
			}
			uikit.Button(label, variant).
				Key(fmt.Sprintf("%s-%d", prefix, sideIdx)).
				Style(btnAttrs...).
				Disabled(loading).
				Tooltip(fullTip).
				OnClick(func() {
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
					s.bump()
				})
		}
	}

	ui.Row().Key("conflict-multiside-bar").Style(
		style.Width(style.Fill),
		style.Gap(8),
		style.Wrap(true),
		style.Align(style.Center),
		style.Padding(4, 8),
		style.Background(multiCol.Alpha(0.08)),
		style.BorderWidth(1),
		style.BorderColor(multiCol.Alpha(0.28)),
		style.Radius(6),
	).Children(func() {
		ui.Row().Style(style.Gap(4), style.Align(style.Center), style.Wrap(true)).Children(func() {
			uikit.Text(a.tr.T("conflict.leftSideLabel")).Style(style.FontSize(11), style.FontWeight(style.Bold), style.TextColor(leftCol), style.SingleLine(true))
			renderTabs("conflict-left-side-tab", b.leftSideIdx, leftCol, false)
		})
		ui.Box().Style(style.Width(1), style.Height(16), style.Background(func() style.Color { return a.currentTheme().SubtleBorder }))
		ui.Row().Style(style.Gap(4), style.Align(style.Center), style.Wrap(true)).Children(func() {
			uikit.Text(a.tr.T("conflict.rightSideLabel")).Style(style.FontSize(11), style.FontWeight(style.Bold), style.TextColor(rightCol), style.SingleLine(true))
			renderTabs("conflict-right-side-tab", b.rightSideIdx, rightCol, true)
		})
	})
}

func (a *App) renderConflictFileToolbar(
	p *ProjectUIState,
	idx int,
	f jj.ConflictEntry,
	d *conflictDocument,
	dirty, loading bool,
	button func(key string, off bool, fn func()),
) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	s := &p.ConflictUI
	showModDelCard := d != nil && d.isModifyDelete() && !d.modifyDeleteShowMerge
	ui.Row().Style(style.Gap(5), style.Wrap(true), style.Align(style.Center)).Children(func() {
		button("prevFile", loading || dirty || idx == 0, func() { a.loadConflictFile(p, idx-1) })
		uikit.Text(fmt.Sprintf("%d/%d  %s", idx+1, len(s.files), f.Path)).Style(style.FontSize(12.5), style.SingleLine(true))
		a.renderConflictDocBadges(f, d)
		button("nextFile", loading || dirty || idx+1 >= len(s.files), func() { a.loadConflictFile(p, idx+1) })
		if showModDelCard || !f.Manual {
			return
		}
		if d != nil && d.isModifyDelete() && d.modifyDeleteShowMerge {
			a.renderConflictBackToModDelButton(p, idx, f, d, dirty, loading)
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
				s.bump()
			})
		}
		if d != nil && d.hasExecMismatch {
			execSig := ui.NewSignal(d.targetExecutable)
			ui.Watch(execSig.Get, func(v, _ bool) { d.targetExecutable = v })
			uikit.Checkbox(execSig, a.tr.T("conflict.execToggle")).Key("conflict-exec-toggle").Disabled(loading)
		}
		if d != nil && d.isMultiSided() {
			multiCol := a.conflictMultiSidedColor(t)
			uikit.Button(a.tr.T("conflict.useBaseAll"), uikit.ButtonSecondary).
				Key("conflict-useBaseAll").
				Style(
					style.Padding(3, 8),
					style.FontSize(11.5),
					style.BorderWidth(1),
					style.BorderColor(multiCol.Alpha(0.55)),
					style.TextColor(multiCol),
				).
				Disabled(loading).
				OnClick(func() {
					ms := &d.mergeState
					ms.recordUndo(d, s.block)
					d.acceptAllBase()
					s.err = ""
					ms.ready = false
					ms.sidePanesDirty = false
					ms.bumpModelGen()
					s.bump()
				})
			for _, pair := range [][2]string{{"editor", ":editor"}, {"external", ""}} {
				tool := pair[1]
				button(pair[0], loading || dirty, func() { a.finishConflictFile(p, tool) })
			}
			return
		}
		for _, pair := range [][2]string{{"ours", ":ours"}, {"theirs", ":theirs"}, {"editor", ":editor"}, {"external", ""}} {
			tool := pair[1]
			button(pair[0], loading || dirty || (!f.Manual && (tool == ":ours" || tool == ":theirs")), func() { a.finishConflictFile(p, tool) })
		}
	})
}

func (a *App) renderConflictBackToModDelButton(
	p *ProjectUIState,
	idx int,
	f jj.ConflictEntry,
	d *conflictDocument,
	dirty, loading bool,
) {
	c := ui.Current()
	s := &p.ConflictUI
	label := a.tr.T("conflict.backToModDel")
	uikit.Button("", uikit.ButtonSecondary).
		Key("conflict-backToModDel").
		Style(
			style.Padding(3, 8),
			style.FontSize(11.5),
			style.BorderWidth(1),
			style.TextColor(style.Palette.Warning),
			style.Dynamic(func() style.Attr {
				t := c.Theme()
				return style.Of(
					style.BorderColor(t.Warning.Alpha(0.55)),
					style.Background(t.Warning.Alpha(0.10)),
				)
			}),
		).
		Label(label).
		Tooltip(a.tr.T("conflict.backToModDelTip")).
		Disabled(loading).
		Children(func() {
			ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				uikit.Icon(icons.ArrowLeft()).Style(style.Width(12), style.Height(12), style.TextColor(style.Palette.Warning), style.NoShrink(true))
				uikit.Text(label).Style(style.FontSize(11.5), style.TextColor(style.Palette.Warning), style.SingleLine(true))
			})
		}).
		OnClick(func() {
			if !dirty {
				d.modifyDeleteShowMerge = false
				s.err = ""
				s.bump()
				return
			}
			a.openConfirmDialog(ConfirmDialogState{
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
			})
		})
}

func (a *App) renderConflictBlockToolbar(
	p *ProjectUIState,
	d *conflictDocument,
	ms *conflictMergeState,
	loading bool,
	button func(key string, off bool, fn func()),
) {
	c := ui.Current()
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
			s.bump()
			return
		}
		ms.recordUndo(d, n)
		text, _ := b.applySelectedLines(right)
		s.err = ""
		ms.replaceResultBlock(d, n, text)
		ms.syncBaseline(d, n)
		s.bump()
	}

	ui.Row().Style(style.Gap(4), style.Wrap(true), style.Align(style.Center)).Children(func() {
		button("prev", loading || n == 0, func() {
			s.block--
			ms.pendingScrollBlock = s.block
			s.bump()
		})
		posLabel := a.tr.Tf("conflict.position", n+1, len(d.blocks), remaining)
		badgeTone := uikit.BadgeWarning
		if b.done {
			posLabel += " ✓"
			badgeTone = uikit.BadgeSuccess
		}
		uikit.Badge(posLabel, uikit.BadgeOptions{
			Tone: badgeTone,
		}).Key(fmt.Sprintf("conflict-block-badge-%d-%d-%v", n, remaining, b.done))
		button("next", loading || n+1 == len(d.blocks), func() {
			s.block++
			ms.pendingScrollBlock = s.block
			s.bump()
		})
		if d.isMultiSided() {
			multiCol := a.conflictMultiSidedColor(ui.Untrack(c.Theme))
			button("acceptCurrentLeft", loading, func() {
				ms.recordUndo(d, n)
				b.acceptSide(b.leftSideIdx)
				s.err = ""
				ms.replaceResultBlock(d, n, bufferText(b.result.Buffer))
				ms.syncBaseline(d, n)
				s.bump()
			})
			button("acceptCurrentRight", loading, func() {
				ms.recordUndo(d, n)
				b.acceptSide(b.rightSideIdx)
				s.err = ""
				ms.replaceResultBlock(d, n, bufferText(b.result.Buffer))
				ms.syncBaseline(d, n)
				s.bump()
			})
			uikit.Button(a.tr.T("conflict.useBase"), uikit.ButtonSecondary).
				Key("conflict-useBase").
				Style(
					style.Padding(3, 8),
					style.FontSize(11.5),
					style.BorderWidth(1),
					style.BorderColor(multiCol.Alpha(0.55)),
					style.TextColor(multiCol),
				).
				Disabled(loading).
				OnClick(func() {
					ms.recordUndo(d, n)
					b.acceptBase()
					s.err = ""
					ms.replaceResultBlock(d, n, b.baseChoiceText())
					ms.syncBaseline(d, n)
					s.bump()
				})
		} else {
			button("acceptleft", loading, func() {
				ms.recordUndo(d, n)
				b.accept(&b.left)
				s.err = ""
				ms.replaceResultBlock(d, n, bufferText(b.left.Buffer))
				ms.syncBaseline(d, n)
				s.bump()
			})
			button("acceptright", loading, func() {
				ms.recordUndo(d, n)
				b.accept(&b.right)
				s.err = ""
				ms.replaceResultBlock(d, n, bufferText(b.right.Buffer))
				ms.syncBaseline(d, n)
				s.bump()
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
			s.bump()
		})
		button("save", loading || remaining != 0, func() { a.finishConflictFile(p, "manual") })
	})
}

func (a *App) renderConflictMergeEditors(
	p *ProjectUIState,
	d *conflictDocument,
	ms *conflictMergeState,
	f jj.ConflictEntry,
) {
	ms.ensureSignals()
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	th := ui.Untrack(a.currentTheme)
	s := &p.ConflictUI
	pal := a.buildConflictMergePalette()
	ms.leftEd.Theme = th.Editor
	ms.resultEd.Theme = th.Editor
	ms.rightEd.Theme = th.Editor
	ms.leftEd.Font = th.MonoFont
	ms.resultEd.Font = th.MonoFont
	ms.rightEd.Font = th.MonoFont
	ms.syncHighlights(d, pal, t.Dark, s.block)
	a.syncConflictFolds(ms)
	lastLayoutSig := conflictGutterLayoutSig(ms)
	ui.AfterFrame(func() {
		if cur := conflictGutterLayoutSig(ms); cur != lastLayoutSig {
			lastLayoutSig = cur
			ms.bumpScrollTick()
		}
	})
	ui.Watch(ms.modelGenSig.Get, func(_, _ uint64) {
		ms.applyPendingScroll()
		ms.syncScrolls()
	})
	ui.Watch(ms.resultEd.Version, func(_, _ uint64) {
		prev := ms.lastResultVersion
		ms.syncFromResultEditor(d, s.block)
		if ms.lastResultVersion != prev {
			s.bump()
		}
	})

	a.attachConflictEditorInput(p, ms)

	leftGM := computeConflictGutterMetrics(ms, false)
	rightGM := computeConflictGutterMetrics(ms, true)

	// 三栏标题行（与下方装订线宽度严格对齐）
	leftHeader := a.tr.T("conflict.left")
	rightHeader := a.tr.T("conflict.right")
	var leftTip, rightTip string
	if d.isMultiSided() && len(d.blocks) > 0 {
		cur := &d.blocks[s.block]
		leftHeader = conflictShortSideLabel(a.tr, d.sideLabels, cur.leftSideIdx)
		rightHeader = conflictShortSideLabel(a.tr, d.sideLabels, cur.rightSideIdx)
		if cur.leftSideIdx >= 0 && cur.leftSideIdx < len(d.sideLabels) {
			leftTip = strings.TrimSpace(d.sideLabels[cur.leftSideIdx])
		}
		if cur.rightSideIdx >= 0 && cur.rightSideIdx < len(d.sideLabels) {
			rightTip = strings.TrimSpace(d.sideLabels[cur.rightSideIdx])
		}
	}
	ui.Row().Key("conflict-pane-headers").Style(style.Width(style.Fill), style.Gap(0), style.Padding(2, 0, 2, 0)).Children(func() {
		ui.Row().Style(style.Width(0), style.Grow(1), style.Padding(0, 6)).Children(func() {
			txt := uikit.Text(leftHeader).Style(style.FontWeight(style.Bold), style.FontSize(11.5), style.TextColor(pal.leftMark), style.SingleLine(true), style.Ellipsis("…"))
			if leftTip != "" {
				txt.Tooltip(leftTip)
			}
		})
		ui.Box().Style(style.Width(leftGM.gutterW), style.NoShrink(true))
		ui.Row().Style(style.Width(0), style.Grow(1), style.Padding(0, 6)).Children(func() {
			uikit.Text(a.tr.T("conflict.result")).Style(style.FontWeight(style.Bold), style.FontSize(11.5), style.SingleLine(true))
		})
		ui.Box().Style(style.Width(rightGM.gutterW), style.NoShrink(true))
		ui.Row().Style(style.Width(0), style.Grow(1), style.Padding(0, 6)).Children(func() {
			txt := uikit.Text(rightHeader).Style(style.FontWeight(style.Bold), style.FontSize(11.5), style.TextColor(pal.rightMark), style.SingleLine(true), style.Ellipsis("…"))
			if rightTip != "" {
				txt.Tooltip(rightTip)
			}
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
	ui.DynamicOn(ms.modelGenSig.Get, func(_ uint64) {
		ui.Row().Key("conflict-merge-root").Style(
			style.Width(style.Fill),
			style.Grow(1),
			style.MinHeight(0),
			style.Gap(0),
			style.BorderWidth(1),
			style.BorderColor(pal.border),
			style.Radius(6),
			style.Overflow(style.Clip),
			style.Background(pal.bg),
		).Children(func() {
			editor.View(&ms.leftEd).
				Key(fmt.Sprintf("conflict-full-left-%s", s.rev.CommitID+"/"+editorKey)).
				Style(style.Width(0), style.Grow(1), style.Height(style.Fill), style.MinWidth(0)).
				DrawOver(func(pt *ui.Painter, r ui.Rect) {
					paintActiveConflictBlockFrame(pt, r, &ms.leftEd, ms.leftRanges[activeIdx], leftBarCol, leftFrameCol, -1)
				})
			a.renderConflictRibbonGutter(p, d, ms, pal, false)
			editor.View(&ms.resultEd).
				Key(fmt.Sprintf("conflict-full-result-%s", s.rev.CommitID+"/"+editorKey)).
				Style(style.Width(0), style.Grow(1), style.Height(style.Fill), style.MinWidth(0)).
				DrawOver(func(pt *ui.Painter, r ui.Rect) {
					paintActiveConflictBlockFrame(pt, r, &ms.resultEd, ms.resultRanges[activeIdx], resBarCol, resFrameCol, 0)
				})
			a.renderConflictRibbonGutter(p, d, ms, pal, true)
			editor.View(&ms.rightEd).
				Key(fmt.Sprintf("conflict-full-right-%s", s.rev.CommitID+"/"+editorKey)).
				Style(style.Width(0), style.Grow(1), style.Height(style.Fill), style.MinWidth(0)).
				DrawOver(func(pt *ui.Painter, r ui.Rect) {
					paintActiveConflictBlockFrame(pt, r, &ms.rightEd, ms.rightRanges[activeIdx], rightBarCol, rightFrameCol, 1)
				})
		})
	})
}

func (a *App) attachConflictEditorInput(p *ProjectUIState, ms *conflictMergeState) {
	s := &p.ConflictUI
	handleUndoRedo := func(ev editor.InputEvent) bool {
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
			s.bump()
		}
	}
	ms.leftEd.OnInput = func(ev editor.InputEvent) bool {
		if handleUndoRedo(ev) {
			return true
		}
		if ev.Kind == editor.InputPointerDown && ev.Button == 0 {
			selectBlockAt(&ms.leftEd, ms.leftRanges, ev.Y)
		}
		if ev.Kind == editor.InputScroll && ev.DY != 0 && math.Abs(float64(ev.DY)) >= math.Abs(float64(ev.DX)) {
			ms.scrollFromLeft(ms.leftEd.ScrollY() + float64(ev.DY))
			return true
		}
		return false
	}
	ms.resultEd.OnInput = func(ev editor.InputEvent) bool {
		if handleUndoRedo(ev) {
			return true
		}
		if ev.Kind == editor.InputPointerDown && ev.Button == 0 {
			selectBlockAt(&ms.resultEd, ms.resultRanges, ev.Y)
		}
		if ev.Kind == editor.InputScroll && ev.DY != 0 && math.Abs(float64(ev.DY)) >= math.Abs(float64(ev.DX)) {
			ms.scrollFromResult(ms.resultEd.ScrollY() + float64(ev.DY))
			return true
		}
		return false
	}
	ms.rightEd.OnInput = func(ev editor.InputEvent) bool {
		if handleUndoRedo(ev) {
			return true
		}
		if ev.Kind == editor.InputPointerDown && ev.Button == 0 {
			selectBlockAt(&ms.rightEd, ms.rightRanges, ev.Y)
		}
		if ev.Kind == editor.InputScroll && ev.DY != 0 && math.Abs(float64(ev.DY)) >= math.Abs(float64(ev.DX)) {
			ms.scrollFromRight(ms.rightEd.ScrollY() + float64(ev.DY))
			return true
		}
		return false
	}
}
