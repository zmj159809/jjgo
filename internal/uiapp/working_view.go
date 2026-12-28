package uiapp

import (
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"jjgo/internal/jj"
)

func (a *App) renderWorkingCopyView(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	if p.WorkingCopy == nil {
		ui.Column(c).Key("working-view-empty").Fill().Center().Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(panelRadius).Children(func() {
			components.Text(c, a.tr.T("wc.no_wc")).TextColor(t.TextMuted)
		})
		return
	}

	wc := p.WorkingCopy
	summary := a.wcSelectionSummary(p)
	checked := summary.fullPaths
	selectedPaths := summary.allPaths()

	ui.SplitPercent(c.Key("wc-main-split"), &p.WCSplitRatio, func() {
		ui.Column(c).Key("wc-left-pane").Fill().Gap(t.Space(2)).Children(func() {
			// 1. 渲染工作副本标题、描述编辑框与主操作按钮卡片。
			a.renderWorkingCopyHeaderCard(c, p, wc, checked)
			// 2. 渲染含三态勾选框与恢复按钮的变更文件树卡片。
			a.renderWorkingCopyFilesCard(c, p, wc, selectedPaths)
		})
	}, func() {
		a.renderPreviewPane(c, p, p.parentCommitOf(wc.CommitID), wc.CommitID, p.WCSelectedFile, false)
	}).SplitReset(38).Fill()
}

func (a *App) renderWorkingCopyHeaderCard(c *ui.Context, p *ProjectUIState, wc *jj.Revision, checked []string) {
	t := c.Theme()
	ui.Column(c).FillWidth().Padding(t.Space(2.5)).Gap(t.Space(2)).Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(panelRadius).Children(func() {
		ui.Row(c).FillWidth().Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Text(c, a.tr.T("wc.heading")).Bold().FontSize(15)
			components.Badge(c.Key("wc-change-badge"), wc.DisplayChangeID(), components.BadgeOptions{
				Tone: components.BadgeAccent,
			})
			if wc.Conflict {
				components.Badge(c.Key("wc-conflict-badge"), a.tr.T("badge.conflict"), components.BadgeOptions{
					Tone: components.BadgeDanger,
				})
			}
		})

		components.Text(c, a.tr.T("wc.desc_label")).FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Key("wc-desc-wrap").FillWidth().Children(func() {
			inp := components.TextBox(c, &p.WCDescText, components.TextBoxOptions{Multiline: true}).
				Placeholder(a.tr.T("wc.desc_placeholder")).
				Lines(4, 6).
				FillWidth()
			if inp.Changed() {
				p.WCDescDirty = true
			}
		})

		ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Wrap().Children(func() {
			if components.Button(c.Key("wc-commit"), a.tr.T("wc.action.commit"), components.ButtonPrimary).
				Disabled(p.Loading).Clicked() {
				a.execCommit(p, p.WCDescText)
			}
			if components.Button(c.Key("wc-save-desc"), a.tr.T("wc.action.describe"), components.ButtonSecondary).
				Disabled(p.Loading).Clicked() {
				a.execDescribe(p, wc.CommitID, p.WCDescText)
			}
			ui.Box(c).Width(1).Height(20).Background(a.theme.PanelDivider)
			if components.Button(c.Key("wc-new"), a.tr.T("wc.action.new"), components.ButtonOutline).
				Disabled(p.Loading).Clicked() {
				a.execNew(p, wc.CommitID)
			}
			if components.Button(c.Key("wc-squash"), a.tr.T("action.squash"), components.ButtonOutline).
				Disabled(p.Loading || len(p.WCFiles) == 0).Clicked() {
				a.openSquashDialog(p, *wc, checked)
			}
			if components.Button(c.Key("wc-split"), a.tr.T("action.split"), components.ButtonOutline).
				Disabled(p.Loading || len(p.WCFiles) == 0).Clicked() {
				a.openSplitDialog(p, *wc, checked)
			}
			if components.Button(c.Key("wc-absorb"), a.tr.T("action.absorb"), components.ButtonOutline).
				Disabled(p.Loading || len(p.WCFiles) == 0).Clicked() {
				a.execAbsorb(p, wc.CommitID, checked...)
			}
			ui.Spacer(c)
			if components.Button(c.Key("wc-abandon"), a.tr.T("wc.action.abandon"), components.ButtonOutline).
				TextColor(t.Danger).Disabled(p.Loading || wc.Root).Clicked() {
				a.promptAbandon(p, *wc)
			}
		})
	})
}

func (a *App) renderWorkingCopyFilesCard(c *ui.Context, p *ProjectUIState, wc *jj.Revision, selectedPaths []string) {
	t := c.Theme()
	ui.Column(c).FillWidth().Grow(1).MinHeight(0).Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(panelRadius).Clip().Children(func() {
		ui.Row(c).FillWidth().Padding(t.Space(1.5), t.Space(2)).Gap(t.Space(1)).AlignItems(ui.Center).Wrap().Background(t.Background).Children(func() {
			components.Text(c, a.tr.Tf("wc.files_header", len(p.WCFiles))).Bold().FontSize(12)
			if len(selectedPaths) > 0 {
				components.Badge(c.Key("wc-checked-badge"), a.tr.Tf("wc.checked_count", len(selectedPaths)), components.BadgeOptions{
					Tone: components.BadgeAccent,
				})
			}
			ui.Spacer(c)
			if len(p.WCFiles) > 0 {
				if components.Button(c.Key("wc-sel-all"), a.tr.T("wc.select_all"), components.ButtonGhost).
					Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
					a.setAllWCChecked(p, true)
				}
				if len(selectedPaths) > 0 {
					if components.Button(c.Key("wc-sel-none"), a.tr.T("wc.select_none"), components.ButtonGhost).
						Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
						a.setAllWCChecked(p, false)
					}
				}
			}
			if components.Button(c.Key("wc-restore-file"), a.tr.T("wc.action.restore_file"), components.ButtonOutline).
				Padding(t.Space(0.5), t.Space(1.5)).
				TextColor(t.Danger).
				Disabled(p.Loading || p.WCSelectedFile == "").Clicked() {
				a.promptRestore(p, *wc, p.WCSelectedFile)
			}
			if components.Button(c.Key("wc-restore-all"), a.tr.T("wc.action.restore_all"), components.ButtonOutline).
				Padding(t.Space(0.5), t.Space(1.5)).
				TextColor(t.Danger).
				Disabled(p.Loading || len(p.WCFiles) == 0).Clicked() {
				a.promptRestore(p, *wc, "")
			}
		})
		ui.Box(c).FillWidth().Height(1).Background(t.Border)
		if len(p.WCFiles) == 0 {
			ui.Column(c).FillWidth().Grow(1).MinHeight(0).Center().Children(func() {
				components.Text(c, a.tr.T("detail.no_files")).TextColor(t.TextMuted)
			})
			return
		}
		a.renderChangedFileTreeWithState(c, &p.WCFileTree, &p.WCFileSelectedRow, p.WCFileTreeData, nil, func(path string) fileTreeCheckState {
			return a.wcFileCheckState(p, path)
		}, false, func(path string, checked bool) {
			a.setWCFileChecked(p, path, checked)
		}, func(dir string, checked bool) {
			a.setWCDirChecked(p, dir, checked)
		}, func(path string) {
			p.WCSelectedFile = path
			a.loadRevisionPreview(p, wc.CommitID, path, false)
		}, func(m *ui.Menu, path string) {
			a.fileHistoryMenu(m, p, wc.CommitID, path)
		})
	})
}
