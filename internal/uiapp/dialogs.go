package uiapp

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/icons"
	"jjgo/internal/uikit"
)

// ConfirmDialogState 描述需要用户显式确认的危险操作。
type ConfirmDialogState struct {
	Open           bool
	ProjectID      string
	Title          string
	Message        string
	DangerWarning  string
	Affected       []string
	CommandPreview string
	OptionLabel    string
	OptionNote     string
	OptionChecked  bool
	OptionCommand  string
	DontAskLabel   string
	DontAskChecked bool
	OnConfirm      func()
	OnConfirmOpt   func(optionChecked bool)
}

// DescribeDialogState 保存编辑修订描述的状态。
type DescribeDialogState struct {
	Open      bool
	ProjectID string
	CommitID  string
	ChangeID  string
	Message   string
}

// ColocateDialogState 保存提示执行 jj git init --colocate 的状态。
type ColocateDialogState struct {
	Open bool
	Dir  string
}

func (a *App) renderDialogs() {
	a.renderDescribeDialog()
	a.renderColocateDialog()
	a.renderBookmarkDialog()
	a.renderTagDialog()
	a.renderSquashDialog()
	a.renderSplitDialog()
	a.renderRebaseDialog()
	a.renderDuplicateDialog()
	a.renderPushDialog()
	a.renderRemotesDialog()
	a.renderRevsetFavoriteDialog()
	a.renderMergeDialog()
	a.renderDropActionDialog()
	a.renderSettingsDialog()
	a.renderWorkspaceCreateDialog()
	a.renderPartialDialog()
	a.renderHistoryDialog()
	a.renderGitHubPullDialog()
	// Guard、Forget Notice 和 Danger 对话框最后渲染，以确保叠加在父操作对话框之上。
	a.renderMergeGuardDialog()
	a.renderWorkspaceForgetNoticeDialog()
	a.renderDangerConfirmDialog()
	a.renderWorkspaceOpenIssueDialog()
}

func (a *App) renderDangerConfirmDialog() {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	panel := uikit.Dialog(c.Key("danger-confirm-dialog"), &a.confirmDlg.Open, uikit.DialogOptions{
		Label: a.confirmDlg.Title,
	}, func(_ ui.Element) {
		p := a.projects[a.confirmDlg.ProjectID]
		blocked := a.confirmDlg.ProjectID != "" && (p == nil || p.Loading)
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			uikit.Icon(icons.TriangleAlert()).Size(18, 18).TextColor(s.Palette.Danger)
			uikit.Text(a.confirmDlg.Title).Bold().FontSize(15)
		})
		if a.confirmDlg.Message != "" {
			uikit.Text(a.confirmDlg.Message).TextColor(s.Palette.TextMuted)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.confirmDlg.DangerWarning != "" {
			// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(s.Palette.Danger.Alpha(0.10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(s.Palette.Danger.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(2)), s.Gap(t.Space(1.5)), s.Align(s.Start), s.Background(s.Palette.
				Danger.Alpha(0.10)), s.BorderWidth(1), s.BorderColor(s.Palette.
				Danger.Alpha(0.45)), s.Radius(t.Radius)).Children(func() {
				uikit.Icon(icons.TriangleAlert()).Size(14, 14).TextColor(s.Palette.Danger)
				uikit.Text(a.confirmDlg.DangerWarning).FontSize(12).Bold().TextColor(s.Palette.Danger).Grow(1).MinWidth(0)
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(a.confirmDlg.Affected) > 0 {
			// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(2)), s.Gap(t.Space(1)), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(t.Radius)).Children(func() {
				uikit.Text(a.tr.T("dialog.danger.affected")).Bold().FontSize(12)
				for _, item := range a.confirmDlg.Affected {
					uikit.Text("• " + item).Font(a.theme.MonoFont.Family).SingleLine().Ellipsis("…")
				}
			})
		}
		preview := a.confirmDlg.CommandPreview
		if a.confirmDlg.OptionChecked && a.confirmDlg.OptionCommand != "" {
			if preview != "" {
				preview += "\n" + a.confirmDlg.OptionCommand
			} else {
				preview = a.confirmDlg.OptionCommand
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if preview != "" {
			// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(a.theme.ConsoleBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(2)), s.Gap(t.Space(1)), s.Background(a.theme.ConsoleBg), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(t.Radius)).Children(func() {
				uikit.Text(a.tr.T("dialog.danger.command_preview")).Bold().FontSize(12).TextColor(s.Palette.TextMuted)
				uikit.Text(preview).Font(a.theme.MonoFont.Family).TextColor(s.Palette.Warning)
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.confirmDlg.OptionLabel != "" {
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
				uikit.Checkbox(c.Key("danger-confirm-option"), &a.confirmDlg.OptionChecked, a.confirmDlg.OptionLabel)
				if a.confirmDlg.OptionChecked && a.confirmDlg.OptionNote != "" {
					uikit.Text(a.confirmDlg.OptionNote).FontSize(12).TextColor(s.Palette.Danger)
				}
			})
		}
		if a.confirmDlg.DontAskLabel != "" {
			uikit.Checkbox(c.Key("danger-confirm-dont-ask"), &a.confirmDlg.DontAskChecked, a.confirmDlg.DontAskLabel)
		}
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(t.Space(2))).Children(func() {
			// 取消按钮放在第一位并自动聚焦，避免误按 Enter 触发破坏性操作。
			cancelBtn := uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).AutoFocus()
			if cancelBtn.Clicked() {
				a.confirmDlg.Open = false
			}
			confirmBtn := uikit.Button(a.tr.T("dialog.confirm"), uikit.ButtonPrimary).
				Background(s.Palette.Danger).TextColor(s.Palette.AccentText).Disabled(blocked)
			if confirmBtn.Clicked() && !blocked {
				fn := a.confirmDlg.OnConfirm
				fnOpt := a.confirmDlg.OnConfirmOpt
				optChecked := a.confirmDlg.OptionChecked
				a.confirmDlg.Open = false
				if fnOpt != nil {
					fnOpt(optChecked)
				} else if fn != nil {
					fn()
				}
			}
		})
	})
	_ = panel
}

func (a *App) renderDescribeDialog() {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	uikit.Dialog(c.Key("describe-dialog"), &a.describeDlg.Open, uikit.DialogOptions{
		Label: a.tr.T("dialog.describe.title"),
	}, func(_ ui.Element) {
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			uikit.Icon(icons.Pencil()).Size(16, 16).TextColor(a.theme.SelectedAccent)
			uikit.Text(a.tr.T("dialog.describe.title")).Bold().FontSize(15)
			if a.describeDlg.ChangeID != "" {
				uikit.Badge(c.Key("desc-change-badge"), a.describeDlg.ChangeID, uikit.BadgeOptions{
					Tone: uikit.BadgeAccent,
				})
			}
		})
		ui.Column().Key("describe-dialog-input").Style(s.Width(s.Fill)).Children(func() {
			uikit.TextBox(&a.describeDlg.Message, uikit.TextBoxOptions{Multiline: true}).
				Placeholder(a.tr.T("dialog.describe.placeholder")).
				Lines(5, 8).
				FillWidth().
				AutoFocus()
		})
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(t.Space(2))).Children(func() {
			if uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).Clicked() {
				a.describeDlg.Open = false
			}
			p := a.dialogProject(a.describeDlg.ProjectID, &a.describeDlg.Open)
			blocked := p == nil || p.Loading
			if uikit.Button(a.tr.T("dialog.save"), uikit.ButtonPrimary).Disabled(blocked).Clicked() && !blocked {
				commitID := a.describeDlg.CommitID
				msg := a.describeDlg.Message
				a.describeDlg.Open = false
				if p != nil {
					a.execDescribe(p, commitID, msg)
				}
			}
		})
	})
}

func (a *App) renderColocateDialog() {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	uikit.Dialog(c.Key("colocate-dialog"), &a.colocateDlg.Open, uikit.DialogOptions{
		Label: a.tr.T("dialog.colocate.title"),
	}, func(_ ui.Element) {
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			uikit.Icon(icons.FolderGit2()).Size(18, 18).TextColor(a.theme.SelectedAccent)
			uikit.Text(a.tr.T("dialog.colocate.title")).Bold().FontSize(15)
		})
		uikit.Text(a.tr.T("dialog.colocate.msg")).TextColor(s.Palette.TextMuted)
		// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(a.theme.ConsoleBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(2)), s.Gap(t.Space(1)), s.Background(a.theme.ConsoleBg), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(t.Radius)).Children(func() {
			uikit.Text(a.colocateDlg.Dir).Font(a.theme.MonoFont.Family).SingleLine().Ellipsis("…")
			uikit.Text("jj git init --colocate").Font(a.theme.MonoFont.Family).TextColor(a.theme.SelectedAccent)
		})
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(t.Space(2))).Children(func() {
			if uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).Clicked() {
				a.colocateDlg.Open = false
			}
			if uikit.Button(a.tr.T("dialog.colocate.confirm"), uikit.ButtonPrimary).Clicked() {
				dir := a.colocateDlg.Dir
				a.colocateDlg.Open = false
				a.execGitInitColocate(dir)
			}
		})
	})
}
