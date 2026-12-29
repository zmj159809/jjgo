package uiapp

import (
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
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

func (a *App) renderDialogs(c *ui.Context) {
	a.renderDescribeDialog(c)
	a.renderColocateDialog(c)
	a.renderBookmarkDialog(c)
	a.renderTagDialog(c)
	a.renderSquashDialog(c)
	a.renderSplitDialog(c)
	a.renderRebaseDialog(c)
	a.renderDuplicateDialog(c)
	a.renderPushDialog(c)
	a.renderRemotesDialog(c)
	a.renderRevsetFavoriteDialog(c)
	a.renderMergeDialog(c)
	a.renderDropActionDialog(c)
	a.renderSettingsDialog(c)
	a.renderWorkspaceCreateDialog(c)
	a.renderPartialDialog(c)
	a.renderHistoryDialog(c)
	a.renderGitHubPullDialog(c)
	// Guard、Forget Notice 和 Danger 对话框最后渲染，以确保叠加在父操作对话框之上。
	a.renderMergeGuardDialog(c)
	a.renderWorkspaceForgetNoticeDialog(c)
	a.renderDangerConfirmDialog(c)
	a.renderWorkspaceOpenIssueDialog(c)
}

func (a *App) renderDangerConfirmDialog(c *ui.Context) {
	t := c.Theme()
	panel := components.Dialog(c.Key("danger-confirm-dialog"), &a.confirmDlg.Open, components.DialogOptions{
		Label: a.confirmDlg.Title,
	}, func(_ ui.Element) {
		p := a.projects[a.confirmDlg.ProjectID]
		blocked := a.confirmDlg.ProjectID != "" && (p == nil || p.Loading)
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.TriangleAlert()).Size(18, 18).TextColor(t.Danger)
			components.Text(c, a.confirmDlg.Title).Bold().FontSize(15)
		})
		if a.confirmDlg.Message != "" {
			components.Text(c, a.confirmDlg.Message).TextColor(t.TextMuted)
		}
		if a.confirmDlg.DangerWarning != "" {
			ui.Row(c).FillWidth().Padding(t.Space(2)).Gap(t.Space(1.5)).AlignItems(ui.Start).
				Background(t.Danger.Alpha(0.10)).Border(1, t.Danger.Alpha(0.45)).Radius(t.Radius).Children(func() {
				components.Icon(c, lucide.TriangleAlert()).Size(14, 14).TextColor(t.Danger)
				components.Text(c, a.confirmDlg.DangerWarning).FontSize(12).Bold().TextColor(t.Danger).Grow(1).MinWidth(0)
			})
		}
		if len(a.confirmDlg.Affected) > 0 {
			ui.Column(c).FillWidth().Padding(t.Space(2)).Gap(t.Space(1)).Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Children(func() {
				components.Text(c, a.tr.T("dialog.danger.affected")).Bold().FontSize(12)
				for _, item := range a.confirmDlg.Affected {
					components.Text(c, "• "+item).Font(a.theme.MonoFont.Family).SingleLine().Ellipsis("…")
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
		if preview != "" {
			ui.Column(c).FillWidth().Padding(t.Space(2)).Gap(t.Space(1)).Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
				components.Text(c, a.tr.T("dialog.danger.command_preview")).Bold().FontSize(12).TextColor(t.TextMuted)
				components.Text(c, preview).Font(a.theme.MonoFont.Family).TextColor(t.Warning)
			})
		}
		if a.confirmDlg.OptionLabel != "" {
			ui.Column(c).FillWidth().Gap(t.Space(1)).Children(func() {
				components.Checkbox(c.Key("danger-confirm-option"), &a.confirmDlg.OptionChecked, a.confirmDlg.OptionLabel)
				if a.confirmDlg.OptionChecked && a.confirmDlg.OptionNote != "" {
					components.Text(c, a.confirmDlg.OptionNote).FontSize(12).TextColor(t.Danger)
				}
			})
		}
		if a.confirmDlg.DontAskLabel != "" {
			components.Checkbox(c.Key("danger-confirm-dont-ask"), &a.confirmDlg.DontAskChecked, a.confirmDlg.DontAskLabel)
		}
		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(2)).Children(func() {
			// 取消按钮放在第一位并自动聚焦，避免误按 Enter 触发破坏性操作。
			cancelBtn := components.Button(c, a.tr.T("dialog.cancel"), components.ButtonSecondary).AutoFocus()
			if cancelBtn.Clicked() {
				a.confirmDlg.Open = false
			}
			confirmBtn := components.Button(c, a.tr.T("dialog.confirm"), components.ButtonPrimary).
				Background(t.Danger).TextColor(t.AccentText).Disabled(blocked)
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

func (a *App) renderDescribeDialog(c *ui.Context) {
	t := c.Theme()
	components.Dialog(c.Key("describe-dialog"), &a.describeDlg.Open, components.DialogOptions{
		Label: a.tr.T("dialog.describe.title"),
	}, func(_ ui.Element) {
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.Pencil()).Size(16, 16).TextColor(a.theme.SelectedAccent)
			components.Text(c, a.tr.T("dialog.describe.title")).Bold().FontSize(15)
			if a.describeDlg.ChangeID != "" {
				components.Badge(c.Key("desc-change-badge"), a.describeDlg.ChangeID, components.BadgeOptions{
					Tone: components.BadgeAccent,
				})
			}
		})
		ui.Column(c).Key("describe-dialog-input").FillWidth().Children(func() {
			components.TextBox(c, &a.describeDlg.Message, components.TextBoxOptions{Multiline: true}).
				Placeholder(a.tr.T("dialog.describe.placeholder")).
				Lines(5, 8).
				FillWidth().
				AutoFocus()
		})
		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(2)).Children(func() {
			if components.Button(c, a.tr.T("dialog.cancel"), components.ButtonSecondary).Clicked() {
				a.describeDlg.Open = false
			}
			p := a.dialogProject(a.describeDlg.ProjectID, &a.describeDlg.Open)
			blocked := p == nil || p.Loading
			if components.Button(c, a.tr.T("dialog.save"), components.ButtonPrimary).Disabled(blocked).Clicked() && !blocked {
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

func (a *App) renderColocateDialog(c *ui.Context) {
	t := c.Theme()
	components.Dialog(c.Key("colocate-dialog"), &a.colocateDlg.Open, components.DialogOptions{
		Label: a.tr.T("dialog.colocate.title"),
	}, func(_ ui.Element) {
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.FolderGit2()).Size(18, 18).TextColor(a.theme.SelectedAccent)
			components.Text(c, a.tr.T("dialog.colocate.title")).Bold().FontSize(15)
		})
		components.Text(c, a.tr.T("dialog.colocate.msg")).TextColor(t.TextMuted)
		ui.Column(c).FillWidth().Padding(t.Space(2)).Gap(t.Space(1)).Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Text(c, a.colocateDlg.Dir).Font(a.theme.MonoFont.Family).SingleLine().Ellipsis("…")
			components.Text(c, "jj git init --colocate").Font(a.theme.MonoFont.Family).TextColor(a.theme.SelectedAccent)
		})
		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(2)).Children(func() {
			if components.Button(c, a.tr.T("dialog.cancel"), components.ButtonSecondary).Clicked() {
				a.colocateDlg.Open = false
			}
			if components.Button(c, a.tr.T("dialog.colocate.confirm"), components.ButtonPrimary).Clicked() {
				dir := a.colocateDlg.Dir
				a.colocateDlg.Open = false
				a.execGitInitColocate(dir)
			}
		})
	})
}
