package uiapp

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/jj"
	"jjgo/internal/uikit"
)

func (a *App) renderWorkingCopyView(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.WorkingCopy == nil {
		// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("working-view-empty").Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(a.theme.SubtleBorder), s.Radius(panelRadius)).Children(func() {
			uikit.Text(a.tr.T("wc.no_wc")).TextColor(s.Palette.TextMuted)
		})
		return
	}

	wc := p.WorkingCopy
	summary := a.wcSelectionSummary(p)
	checked := summary.fullPaths
	selectedPaths := summary.allPaths()

	// TODO(mygo 1.0): ui.SplitPercent takes a signal in 1.0, not a pointer: keep p.WCSplitRatio in a *ui.Signal and pass it
	// TODO(mygo 1.0): SplitReset is a split's .Reset in 1.0, called before Style
	ui.SplitPercent(&p.WCSplitRatio, func() {
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("wc-left-pane").Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(t.Space(2))).Children(func() {
			// 1. 渲染工作副本标题、描述编辑框与主操作按钮卡片。
			a.renderWorkingCopyHeaderCard(p, wc, checked)
			// 2. 渲染含三态勾选框与恢复按钮的变更文件树卡片。
			a.renderWorkingCopyFilesCard(p, wc, selectedPaths)
		})
	}, func() {
		a.renderPreviewPane(p, p.parentCommitOf(wc.CommitID), wc.CommitID, p.WCSelectedFile, false)
	}).Key("wc-main-split").
		SplitReset(38).Style(s.Width(s.Fill), s.Height(s.Fill))
}

func (a *App) renderWorkingCopyHeaderCard(p *ProjectUIState, wc *jj.Revision, checked []string) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Padding(t.Space(2.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(2.5)), s.Gap(t.Space(2)), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(a.theme.SubtleBorder), s.Radius(panelRadius)).Children(func() {
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			uikit.Text(a.tr.T("wc.heading")).Bold().FontSize(15)
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			uikit.Badge(c.Key("wc-change-badge"), wc.DisplayChangeID(), uikit.BadgeOptions{
				Tone: uikit.BadgeAccent,
			})
			if wc.Conflict {
				uikit.Badge(c.Key("wc-conflict-badge"), a.tr.T("badge.conflict"), uikit.BadgeOptions{
					Tone: uikit.BadgeDanger,
				})
			}
		})

		uikit.Text(a.tr.T("wc.desc_label")).FontSize(12).TextColor(s.Palette.TextMuted)
		ui.Column().Key("wc-desc-wrap").Style(s.Width(s.Fill)).Children(func() {
			inp := uikit.TextBox(&p.WCDescText, uikit.TextBoxOptions{Multiline: true}).
				Placeholder(a.tr.T("wc.desc_placeholder")).
				Lines(4, 6).
				FillWidth()
			if inp.Changed() {
				p.WCDescDirty = true
			}
		})

		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1.5)), s.Align(s.Center), s.Wrap(true)).Children(func() {
			if uikit.Button(c.Key("wc-commit"), a.tr.T("wc.action.commit"), uikit.ButtonPrimary).
				Disabled(p.Loading).Clicked() {
				a.execCommit(p, p.WCDescText)
			}
			if uikit.Button(c.Key("wc-save-desc"), a.tr.T("wc.action.describe"), uikit.ButtonSecondary).
				Disabled(p.Loading).Clicked() {
				a.execDescribe(p, wc.CommitID, p.WCDescText)
			}
			// TODO(mygo 1.0): .Background(a.theme.PanelDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(1), s.Height(20), s.Background(a.theme.PanelDivider))
			if uikit.Button(c.Key("wc-new"), a.tr.T("wc.action.new"), uikit.ButtonOutline).
				Disabled(p.Loading).Clicked() {
				a.execNew(p, wc.CommitID)
			}
			if uikit.Button(c.Key("wc-squash"), a.tr.T("action.squash"), uikit.ButtonOutline).
				Disabled(p.Loading || len(p.WCFiles) == 0).Clicked() {
				a.openSquashDialog(p, *wc, checked)
			}
			if uikit.Button(c.Key("wc-split"), a.tr.T("action.split"), uikit.ButtonOutline).
				Disabled(p.Loading || len(p.WCFiles) == 0).Clicked() {
				a.openSplitDialog(p, *wc, checked)
			}
			if uikit.Button(c.Key("wc-absorb"), a.tr.T("action.absorb"), uikit.ButtonOutline).
				Disabled(p.Loading || len(p.WCFiles) == 0).Clicked() {
				a.execAbsorb(p, wc.CommitID, checked...)
			}
			ui.Spacer()
			if uikit.Button(c.Key("wc-abandon"), a.tr.T("wc.action.abandon"), uikit.ButtonOutline).
				TextColor(s.Palette.Danger).Disabled(p.Loading || wc.Root).Clicked() {
				a.promptAbandon(p, *wc)
			}
		})
	})
}

func (a *App) renderWorkingCopyFilesCard(p *ProjectUIState, wc *jj.Revision, selectedPaths []string) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(a.theme.SubtleBorder), s.Radius(panelRadius), s.Overflow(s.Clip)).Children(func() {
		// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(1.5), t.Space(2)), s.Gap(t.Space(1)), s.Align(s.Center), s.Wrap(true), s.Background(s.Palette.Background)).Children(func() {
			uikit.Text(a.tr.Tf("wc.files_header", len(p.WCFiles))).Bold().FontSize(12)
			if len(selectedPaths) > 0 {
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				uikit.Badge(c.Key("wc-checked-badge"), a.tr.Tf("wc.checked_count", len(selectedPaths)), uikit.BadgeOptions{
					Tone: uikit.BadgeAccent,
				})
			}
			ui.Spacer()
			if len(p.WCFiles) > 0 {
				if uikit.Button(c.Key("wc-sel-all"), a.tr.T("wc.select_all"), uikit.ButtonGhost).
					Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
					a.setAllWCChecked(p, true)
				}
				if len(selectedPaths) > 0 {
					if uikit.Button(c.Key("wc-sel-none"), a.tr.T("wc.select_none"), uikit.ButtonGhost).
						Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
						a.setAllWCChecked(p, false)
					}
				}
			}
			if uikit.Button(c.Key("wc-restore-file"), a.tr.T("wc.action.restore_file"), uikit.ButtonOutline).
				Padding(t.Space(0.5), t.Space(1.5)).
				TextColor(s.Palette.Danger).
				Disabled(p.Loading || p.WCSelectedFile == "").Clicked() {
				a.promptRestore(p, *wc, p.WCSelectedFile)
			}
			if uikit.Button(c.Key("wc-restore-all"), a.tr.T("wc.action.restore_all"), uikit.ButtonOutline).
				Padding(t.Space(0.5), t.Space(1.5)).
				TextColor(s.Palette.Danger).
				Disabled(p.Loading || len(p.WCFiles) == 0).Clicked() {
				a.promptRestore(p, *wc, "")
			}
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(p.WCFiles) == 0 {
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				uikit.Text(a.tr.T("detail.no_files")).TextColor(s.Palette.TextMuted)
			})
			return
		}
		a.renderChangedFileTreeWithState(&p.WCFileTree, &p.WCFileSelectedRow, p.WCFileTreeData, nil, func(path string) fileTreeCheckState {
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
