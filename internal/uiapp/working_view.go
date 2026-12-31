package uiapp

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/jj"
	"jjgo/internal/uikit"
)

func (a *App) renderWorkingCopyView(p *ProjectUIState) {
	c := ui.Current()
	ensureSignal(&p.WCDescTextSig, p.WCDescText)
	ensureSignal(&p.WCSelectedFileSig, p.WCSelectedFile)
	ensureSet(&p.WCFileTreeOpen)

	ui.Show(func() bool {
		_ = p.DataRevSig.Get()
		return p.WorkingCopy == nil
	}, func() {
		ui.Column().Key("working-view-empty").Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.Radius(panelRadius),
			s.BorderColor(func() s.Color { return a.currentTheme().SubtleBorder }),
		).Children(func() {
			uikit.Text(a.tr.T("wc.no_wc")).Style(s.TextColor(s.Palette.TextMuted))
		})
	}, func() {
		ui.SplitPercent(p.SplitSignals.WC, func() {
			ui.Column().Key("wc-left-pane").Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
			).Children(func() {
				// 1. 渲染工作副本标题、描述编辑框与主操作按钮卡片。
				a.renderWorkingCopyHeaderCard(p)
				// 2. 渲染含三态勾选框与恢复按钮的变更文件树卡片。
				a.renderWorkingCopyFilesCard(p)
			})
		}, func() {
			type wcPreviewKey struct {
				rev    uint64
				commit string
				file   string
			}
			ui.DynamicOn(func() wcPreviewKey {
				rev := p.DataRevSig.Get()
				if p.WorkingCopy == nil {
					return wcPreviewKey{rev: rev}
				}
				return wcPreviewKey{rev: rev, commit: p.WorkingCopy.CommitID, file: p.WCSelectedFileSig.Get()}
			}, func(k wcPreviewKey) {
				if p.WorkingCopy == nil {
					return
				}
				a.renderPreviewPane(p, p.parentCommitOf(p.WorkingCopy.CommitID), p.WorkingCopy.CommitID, k.file, false)
			})
		}).Reset(38).Key("wc-main-split").Style(s.Width(s.Fill), s.Height(s.Fill))
	})
}

func (a *App) renderWorkingCopyHeaderCard(p *ProjectUIState) {
	c := ui.Current()
	loadingSig := ensureSignal(&p.LoadingSig, p.Loading)
	statusSig := ensureSignal(&a.statusRevSig, 0)
	ui.Watch(p.WCDescTextSig.Get, func(v, _ string) { p.WCDescText = v })

	type wcAIKey struct {
		rev       uint64
		loading   bool
		statusRev uint64
		phase     aiJobPhase
		gen       uint64
		hasDraft  bool
		stale     bool
		scopeChg  bool
		sumOnly   bool
		errText   string
		paused    bool
		aiEnabled bool
		selMode   WCSelectionMode
		selVer    uint64
		filesLen  int
	}
	readWCAIKey := func() wcAIKey {
		rev := p.DataRevSig.Get()
		loading := loadingSig.Get()
		statusRev := statusSig.Get()
		k := wcAIKey{
			rev:       rev,
			loading:   loading,
			statusRev: statusRev,
			phase:     p.WCAIDraft.Phase,
			gen:       p.WCAIDraft.ActiveGen,
			hasDraft:  p.WCAIDraft.Draft != nil,
			errText:   p.WCAIDraft.ErrorText,
			paused:    p.WCAIDraft.PausedBusy,
			aiEnabled: a.cfg.EffectiveAI().Enabled,
			selMode:   p.WCSelectionMode,
			selVer:    p.WCSelectionVersion,
			filesLen:  len(p.WCFiles),
		}
		if d := p.WCAIDraft.Draft; d != nil {
			k.stale = d.Stale
			k.scopeChg = d.ScopeChanged
			k.sumOnly = d.SummaryOnly
		}
		return k
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.Radius(panelRadius),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(
				s.Padding(t.Space(2.5)),
				s.Gap(t.Space(2)),
				s.BorderColor(a.currentTheme().SubtleBorder),
			)
		}),
	).Children(func() {
		ui.DynamicOn(p.DataRevSig.Get, func(_ uint64) {
			wc := p.WorkingCopy
			if wc == nil {
				return
			}
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
			).Children(func() {
				uikit.Text(a.tr.T("wc.heading")).Style(s.FontWeight(s.Bold), s.FontSize(15))
				uikit.Badge(wc.DisplayChangeID(), uikit.BadgeOptions{
					Tone: uikit.BadgeAccent,
				}).Key("wc-change-badge")
				if wc.Conflict {
					uikit.Badge(a.tr.T("badge.conflict"), uikit.BadgeOptions{
						Tone: uikit.BadgeDanger,
					}).Key("wc-conflict-badge")
				}
			})
		})

		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Wrap(true),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) }),
		).Children(func() {
			uikit.Text(a.tr.T("wc.desc_label")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Spacer()
			ui.DynamicOn(readWCAIKey, func(k wcAIKey) {
				_, _, isInvalid, isEmpty := a.formatWCAIScopeLabel(p)
				a.renderAIInlineActionButtons(aiInlineActionsOpts{
					keyPrefix: "wc-ai",
					state:     &p.WCAIDraft,
					disabled:  k.loading || isInvalid || isEmpty,
					onGenerate: func() {
						a.startWCAIGenerate(p)
					},
					onPreview: func() {
						a.openWCAIPreview(p)
					},
					onCancel: func() {
						a.cancelWCAIGenerate(p)
					},
					onRevert: func() {
						a.revertWCAIDraft(p)
					},
				})
			})
		})

		ui.DynamicOn(readWCAIKey, func(_ wcAIKey) {
			scopeLabel, isSubset, isInvalid, isEmpty := a.formatWCAIScopeLabel(p)
			a.renderAIDraftMetaStrip("wc-ai", &p.WCAIDraft, scopeLabel, isSubset, isInvalid, isEmpty, func() {
				a.resetWCSelectionToAll(p)
			})
		})

		ui.Column().Key("wc-desc-wrap").Style(s.Width(s.Fill)).Children(func() {
			uikit.TextArea(p.WCDescTextSig).
				Placeholder(a.tr.T("wc.desc_placeholder")).
				Lines(4, 6).
				Style(s.Width(s.Fill)).
				OnChange(func() {
					p.markWCDescEdited()
					wasBusy := p.WCAIDraft.isBusy() || p.WCAIDraft.Phase == aiPhasePreview
					hadDraft := p.WCAIDraft.Draft != nil
					if wasBusy {
						a.cancelWCAIGenerate(p)
					}
					if hadDraft {
						p.WCAIDraft.clearDraft()
						if p.WorkingCopy != nil {
							delete(p.WCAIDraftsByCommit, p.WorkingCopy.CommitID)
						}
						p.bumpData()
					}
				})
		})

		noFiles := func() bool { _ = p.DataRevSig.Get(); return len(p.WCFiles) == 0 }
		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Wrap(true),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) }),
		).Children(func() {
			uikit.Button(a.tr.T("wc.action.commit"), uikit.ButtonPrimary).Key("wc-commit").
				Disabled(p.isLoadingValue).
				OnClick(func() { a.execCommit(p, p.WCDescTextSig.Peek()) })
			uikit.Button(a.tr.T("wc.action.describe"), uikit.ButtonSecondary).Key("wc-save-desc").
				Disabled(p.isLoadingValue).
				OnClick(func() {
					if p.WorkingCopy != nil {
						a.execDescribeFromWorkingCopy(p, p.WorkingCopy.CommitID, p.WCDescTextSig.Peek())
					}
				})
			ui.Box().Style(s.Width(1), s.Height(20), s.Background(func() s.Color { return a.currentTheme().PanelDivider }))
			uikit.Button(a.tr.T("wc.action.new"), uikit.ButtonOutline).Key("wc-new").
				Disabled(p.isLoadingValue).
				OnClick(func() {
					if p.WorkingCopy != nil {
						a.execNew(p, p.WorkingCopy.CommitID)
					}
				})
			uikit.Button(a.tr.T("action.squash"), uikit.ButtonOutline).Key("wc-squash").
				Disabled(func() bool { return p.isLoadingValue() || noFiles() }).
				OnClick(func() {
					if p.WorkingCopy != nil {
						a.openSquashDialog(p, *p.WorkingCopy, a.wcSelectionSummary(p).fullPaths)
					}
				})
			uikit.Button(a.tr.T("action.split"), uikit.ButtonOutline).Key("wc-split").
				Disabled(func() bool { return p.isLoadingValue() || noFiles() }).
				OnClick(func() {
					if p.WorkingCopy != nil {
						a.openSplitDialog(p, *p.WorkingCopy, a.wcSelectionSummary(p).fullPaths)
					}
				})
			uikit.Button(a.tr.T("action.absorb"), uikit.ButtonOutline).Key("wc-absorb").
				Disabled(func() bool { return p.isLoadingValue() || noFiles() }).
				OnClick(func() {
					if p.WorkingCopy != nil {
						a.execAbsorb(p, p.WorkingCopy.CommitID, a.wcSelectionSummary(p).fullPaths...)
					}
				})
			ui.Spacer()
			uikit.Button(a.tr.T("wc.action.abandon"), uikit.ButtonOutline).Key("wc-abandon").
				Style(s.TextColor(s.Palette.Danger)).
				Disabled(func() bool {
					_ = p.DataRevSig.Get()
					return p.isLoadingValue() || p.WorkingCopy == nil || p.WorkingCopy.Root
				}).
				OnClick(func() {
					if p.WorkingCopy != nil {
						a.promptAbandon(p, *p.WorkingCopy)
					}
				})
		})
	})
}

func (a *App) renderWorkingCopyFilesCard(p *ProjectUIState) {
	c := ui.Current()
	ui.Column().Style(
		s.Width(s.Fill),
		s.Grow(1),
		s.MinHeight(0),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.Radius(panelRadius),
		s.Overflow(s.Clip),
		s.BorderColor(func() s.Color { return a.currentTheme().SubtleBorder }),
	).Children(func() {
		ui.DynamicOn(p.DataRevSig.Get, func(_ uint64) {
			wc := p.WorkingCopy
			if wc == nil {
				return
			}
			selectedPaths := a.wcSelectionSummary(p).allPaths()
			btnPad := s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Padding(t.Space(0.5), t.Space(1.5))
			})
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Wrap(true),
				s.Background(s.Palette.Background),
				s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Of(s.Padding(t.Space(1.5), t.Space(2)), s.Gap(t.Space(1)))
				}),
			).Children(func() {
				uikit.Text(a.tr.Tf("wc.files_header", len(p.WCFiles))).Style(s.FontWeight(s.Bold), s.FontSize(12))
				if len(selectedPaths) > 0 {
					uikit.Badge(a.tr.Tf("wc.checked_count", len(selectedPaths)), uikit.BadgeOptions{
						Tone: uikit.BadgeAccent,
					}).Key("wc-checked-badge")
				}
				ui.Spacer()
				if len(p.WCFiles) > 0 {
					uikit.Button(a.tr.T("wc.select_all"), uikit.ButtonGhost).Key("wc-sel-all").Style(btnPad).OnClick(func() {
						a.setAllWCChecked(p, true)
						p.bumpData()
					})
					if len(selectedPaths) > 0 {
						uikit.Button(a.tr.T("wc.select_none"), uikit.ButtonGhost).Key("wc-sel-none").Style(btnPad).OnClick(func() {
							a.setAllWCChecked(p, false)
							p.bumpData()
						})
					}
				}
				uikit.Button(a.tr.T("wc.action.restore_file"), uikit.ButtonOutline).Key("wc-restore-file").
					Style(btnPad, s.TextColor(s.Palette.Danger)).
					Disabled(func() bool { return p.isLoadingValue() || p.WCSelectedFileSig.Get() == "" }).
					OnClick(func() {
						a.promptRestore(p, *wc, p.WCSelectedFileSig.Peek())
					})
				uikit.Button(a.tr.T("wc.action.restore_all"), uikit.ButtonOutline).Key("wc-restore-all").
					Style(btnPad, s.TextColor(s.Palette.Danger)).
					Disabled(func() bool { return p.isLoadingValue() || len(p.WCFiles) == 0 }).
					OnClick(func() {
						a.promptRestore(p, *wc, "")
					})
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
			if len(p.WCFiles) == 0 {
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					uikit.Text(a.tr.T("detail.no_files")).Style(s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			a.renderChangedFileTreeWithState(
				ensureSet(&p.WCFileTreeOpen),
				p.WCSelectedFileSig,
				p.WCFileTreeData,
				nil,
				func(path string) fileTreeCheckState {
					return a.wcFileCheckState(p, path)
				},
				false,
				func(path string, checked bool) {
					a.setWCFileChecked(p, path, checked)
					p.bumpData()
				},
				func(dir string, checked bool) {
					a.setWCDirChecked(p, dir, checked)
					p.bumpData()
				},
				func(path string) {
					p.WCSelectedFile = path
					p.WCSelectedFileSig.Set(path)
					a.loadRevisionPreview(p, wc.CommitID, path, false)
				},
				func(m *ui.Menu, path string) {
					a.fileHistoryMenu(m, p, wc.CommitID, path)
				},
			)
		})
	})
}

var _ = jj.Revision{}
