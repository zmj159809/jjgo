package uiapp

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/icons"
	"jjgo/internal/uikit"
)

// ensureSignal 懒初始化可比较类型的信号指针，兼容测试中零值结构体。
func ensureSignal[T comparable](sig **ui.Signal[T], initial T) *ui.Signal[T] {
	if *sig == nil {
		*sig = ui.NewSignal(initial)
	}
	return *sig
}

func bumpSignal(sig **ui.Signal[uint64]) {
	s := ensureSignal(sig, 0)
	s.Set(s.Peek() + 1)
}

func (a *App) dialogProjectForOpen(projectID string, open *ui.Signal[bool]) *ProjectUIState {
	if projectID != "" {
		p := a.projects[projectID]
		if p == nil && open != nil {
			ui.AfterFrame(func() { open.Set(false) })
		}
		return p
	}
	return a.activeProject()
}

// ConfirmDialogState 描述需要用户显式确认的危险操作。
type ConfirmDialogState struct {
	Open             bool
	ProjectID        string
	Title            string
	Message          string
	DangerWarning    string
	Affected         []string
	CommandPreview   string
	OptionLabel      string
	OptionNote       string
	OptionChecked    bool
	OptionCommand    string
	DontAskLabel     string
	DontAskChecked   bool
	OnConfirm        func()
	OnConfirmOpt     func(optionChecked bool)
	openSig          *ui.Signal[bool]
	optionCheckedSig *ui.Signal[bool]
	dontAskSig       *ui.Signal[bool]
	revSig           *ui.Signal[uint64]
}

func (a *App) openConfirmDialog(st ConfirmDialogState) {
	openSig := ensureSignal(&a.confirmDlg.openSig, false)
	optSig := ensureSignal(&a.confirmDlg.optionCheckedSig, false)
	dontAskSig := ensureSignal(&a.confirmDlg.dontAskSig, false)
	revSig := ensureSignal(&a.confirmDlg.revSig, 0)
	st.openSig = openSig
	st.optionCheckedSig = optSig
	st.dontAskSig = dontAskSig
	st.revSig = revSig
	a.confirmDlg = st
	optSig.Set(st.OptionChecked)
	dontAskSig.Set(st.DontAskChecked)
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(st.Open)
}

func (a *App) closeConfirmDialog() {
	openSig := ensureSignal(&a.confirmDlg.openSig, false)
	a.confirmDlg.Open = false
	a.confirmDlg.ProjectID = ""
	a.confirmDlg.OnConfirm = nil
	a.confirmDlg.OnConfirmOpt = nil
	openSig.Set(false)
}

// DescribeDialogState 保存编辑修订描述的状态。
type DescribeDialogState struct {
	Open      bool
	ProjectID string
	CommitID  string
	ChangeID  string
	Message   string
	openSig   *ui.Signal[bool]
	msgSig    *ui.Signal[string]
	revSig    *ui.Signal[uint64]
}

func (a *App) setDescribeDialog(st DescribeDialogState) {
	openSig := ensureSignal(&a.describeDlg.openSig, false)
	msgSig := ensureSignal(&a.describeDlg.msgSig, "")
	revSig := ensureSignal(&a.describeDlg.revSig, 0)
	st.openSig = openSig
	st.msgSig = msgSig
	st.revSig = revSig
	a.describeDlg = st
	msgSig.Set(st.Message)
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(st.Open)
}

func (a *App) closeDescribeDialog() {
	openSig := ensureSignal(&a.describeDlg.openSig, false)
	a.describeDlg.Open = false
	openSig.Set(false)
}

// ColocateDialogState 保存提示执行 jj git init --colocate 的状态。
type ColocateDialogState struct {
	Open    bool
	Dir     string
	openSig *ui.Signal[bool]
	revSig  *ui.Signal[uint64]
}

func (a *App) setColocateDialog(st ColocateDialogState) {
	openSig := ensureSignal(&a.colocateDlg.openSig, false)
	revSig := ensureSignal(&a.colocateDlg.revSig, 0)
	st.openSig = openSig
	st.revSig = revSig
	a.colocateDlg = st
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(st.Open)
}

func (a *App) closeColocateDialog() {
	openSig := ensureSignal(&a.colocateDlg.openSig, false)
	a.colocateDlg.Open = false
	openSig.Set(false)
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
	openSig := ensureSignal(&a.confirmDlg.openSig, a.confirmDlg.Open)
	optSig := ensureSignal(&a.confirmDlg.optionCheckedSig, a.confirmDlg.OptionChecked)
	dontAskSig := ensureSignal(&a.confirmDlg.dontAskSig, a.confirmDlg.DontAskChecked)
	revSig := ensureSignal(&a.confirmDlg.revSig, 0)
	ui.Watch(openSig.Get, func(open, _ bool) { a.confirmDlg.Open = open })
	ui.Watch(optSig.Get, func(v, _ bool) { a.confirmDlg.OptionChecked = v })
	ui.Watch(dontAskSig.Get, func(v, _ bool) { a.confirmDlg.DontAskChecked = v })

	uikit.Dialog(openSig, uikit.DialogOptions{
		LabelFunc: func() string {
			_ = revSig.Get()
			return a.confirmDlg.Title
		},
	}, func(panel ui.Element) {
		panel.Key("danger-confirm-dialog")
		ui.DynamicOn(revSig.Get, func(_ uint64) {
			dlg := a.confirmDlg
			mono := func() string { return a.currentTheme().MonoFont.Family }
			p := a.projects[dlg.ProjectID]
			blocked := func() bool {
				if dlg.ProjectID == "" {
					return false
				}
				return p == nil || p.isLoadingValue()
			}
			ui.Row().Style(
				s.Align(s.Center),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
			).Children(func() {
				uikit.Icon(icons.TriangleAlert()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Danger))
				uikit.Text(dlg.Title).Style(s.FontWeight(s.Bold), s.FontSize(15))
			})
			if dlg.Message != "" {
				uikit.Text(dlg.Message).Style(s.TextColor(s.Palette.TextMuted))
			}
			if dlg.DangerWarning != "" {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Start),
					s.BorderWidth(1),
					s.Dynamic(func() s.Attr {
						t := c.Theme()
						return s.Of(
							s.Padding(t.Space(2)),
							s.Gap(t.Space(1.5)),
							s.Background(t.Danger.Alpha(0.10)),
							s.BorderColor(t.Danger.Alpha(0.45)),
							s.Radius(t.Radius),
						)
					}),
				).Children(func() {
					uikit.Icon(icons.TriangleAlert()).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Danger))
					uikit.Text(dlg.DangerWarning).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger), s.Grow(1), s.MinWidth(0))
				})
			}
			if len(dlg.Affected) > 0 {
				ui.Column().Style(
					s.Width(s.Fill),
					s.Background(s.Palette.Surface),
					s.BorderWidth(1),
					s.BorderColor(s.Palette.Border),
					s.Dynamic(func() s.Attr {
						t := c.Theme()
						return s.Of(s.Padding(t.Space(2)), s.Gap(t.Space(1)), s.Radius(t.Radius))
					}),
				).Children(func() {
					uikit.Text(a.tr.T("dialog.danger.affected")).Style(s.FontWeight(s.Bold), s.FontSize(12))
					for _, item := range dlg.Affected {
						uikit.Text("• "+item).Style(s.Font(mono), s.SingleLine(true), s.Ellipsis("…"))
					}
				})
			}
			previewText := func() string {
				preview := dlg.CommandPreview
				if optSig.Get() && dlg.OptionCommand != "" {
					if preview != "" {
						preview += "\n" + dlg.OptionCommand
					} else {
						preview = dlg.OptionCommand
					}
				}
				return preview
			}
			ui.Show(func() bool { return previewText() != "" }, func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.BorderWidth(1),
					s.BorderColor(s.Palette.Border),
					s.Dynamic(func() s.Attr {
						t := c.Theme()
						return s.Of(
							s.Padding(t.Space(2)),
							s.Gap(t.Space(1)),
							s.Background(a.currentTheme().ConsoleBg),
							s.Radius(t.Radius),
						)
					}),
				).Children(func() {
					uikit.Text(a.tr.T("dialog.danger.command_preview")).Style(s.FontWeight(s.Bold), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					uikit.Text(previewText).Style(s.Font(mono), s.TextColor(s.Palette.Warning))
				})
			})
			if dlg.OptionLabel != "" {
				ui.Column().Style(
					s.Width(s.Fill),
					s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) }),
				).Children(func() {
					uikit.Checkbox(optSig, dlg.OptionLabel).Key("danger-confirm-option")
					if dlg.OptionNote != "" {
						ui.Show(optSig.Get, func() {
							uikit.Text(dlg.OptionNote).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
						})
					}
				})
			}
			if dlg.DontAskLabel != "" {
				uikit.Checkbox(dontAskSig, dlg.DontAskLabel).Key("danger-confirm-dont-ask")
			}
			ui.Row().Style(
				s.Width(s.Fill),
				s.Justify(s.End),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
			).Children(func() {
				// 取消按钮放在第一位并自动聚焦，避免误按 Enter 触发破坏性操作。
				uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).AutoFocus().OnClick(func() {
					a.closeConfirmDialog()
				})
				uikit.Button(a.tr.T("dialog.confirm"), uikit.ButtonPrimary).
					Style(s.Background(s.Palette.Danger), s.TextColor(s.Palette.AccentText)).
					Disabled(blocked).
					OnClick(func() {
						if blocked() {
							return
						}
						fn := a.confirmDlg.OnConfirm
						fnOpt := a.confirmDlg.OnConfirmOpt
						optChecked := optSig.Peek()
						a.closeConfirmDialog()
						if fnOpt != nil {
							fnOpt(optChecked)
						} else if fn != nil {
							fn()
						}
					})
			})
		})
	})
}

func (a *App) renderDescribeDialog() {
	c := ui.Current()
	openSig := ensureSignal(&a.describeDlg.openSig, a.describeDlg.Open)
	msgSig := ensureSignal(&a.describeDlg.msgSig, a.describeDlg.Message)
	revSig := ensureSignal(&a.describeDlg.revSig, 0)
	ui.Watch(openSig.Get, func(open, _ bool) { a.describeDlg.Open = open })
	ui.Watch(msgSig.Get, func(msg, _ string) { a.describeDlg.Message = msg })

	uikit.Dialog(openSig, uikit.DialogOptions{
		Label: a.tr.T("dialog.describe.title"),
	}, func(panel ui.Element) {
		panel.Key("describe-dialog")
		ui.DynamicOn(revSig.Get, func(_ uint64) {
			dlg := a.describeDlg
			p := a.dialogProjectForOpen(dlg.ProjectID, openSig)
			blocked := func() bool { return p == nil || p.isLoadingValue() }
			ui.Row().Style(
				s.Align(s.Center),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
			).Children(func() {
				uikit.Icon(icons.Pencil()).Style(s.Width(16), s.Height(16), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }))
				uikit.Text(a.tr.T("dialog.describe.title")).Style(s.FontWeight(s.Bold), s.FontSize(15))
				if dlg.ChangeID != "" {
					uikit.Badge(dlg.ChangeID, uikit.BadgeOptions{Tone: uikit.BadgeAccent}).Key("desc-change-badge")
				}
			})
			ui.Column().Key("describe-dialog-input").Style(s.Width(s.Fill)).Children(func() {
				uikit.TextArea(msgSig).
					Placeholder(a.tr.T("dialog.describe.placeholder")).
					Lines(5, 8).
					Style(s.Width(s.Fill)).
					AutoFocus()
			})
			ui.Row().Style(
				s.Width(s.Fill),
				s.Justify(s.End),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
			).Children(func() {
				uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).OnClick(func() {
					a.closeDescribeDialog()
				})
				uikit.Button(a.tr.T("dialog.save"), uikit.ButtonPrimary).Disabled(blocked).OnClick(func() {
					if blocked() {
						return
					}
					commitID := dlg.CommitID
					msg := msgSig.Peek()
					a.closeDescribeDialog()
					if p != nil {
						a.execDescribe(p, commitID, msg)
					}
				})
			})
		})
	})
}

func (a *App) renderColocateDialog() {
	c := ui.Current()
	openSig := ensureSignal(&a.colocateDlg.openSig, a.colocateDlg.Open)
	revSig := ensureSignal(&a.colocateDlg.revSig, 0)
	ui.Watch(openSig.Get, func(open, _ bool) { a.colocateDlg.Open = open })

	uikit.Dialog(openSig, uikit.DialogOptions{
		Label: a.tr.T("dialog.colocate.title"),
	}, func(panel ui.Element) {
		panel.Key("colocate-dialog")
		ui.DynamicOn(revSig.Get, func(_ uint64) {
			dir := a.colocateDlg.Dir
			mono := func() string { return a.currentTheme().MonoFont.Family }
			ui.Row().Style(
				s.Align(s.Center),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
			).Children(func() {
				uikit.Icon(icons.FolderGit2()).Style(s.Width(18), s.Height(18), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }))
				uikit.Text(a.tr.T("dialog.colocate.title")).Style(s.FontWeight(s.Bold), s.FontSize(15))
			})
			uikit.Text(a.tr.T("dialog.colocate.msg")).Style(s.TextColor(s.Palette.TextMuted))
			ui.Column().Style(
				s.Width(s.Fill),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
				s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Of(
						s.Padding(t.Space(2)),
						s.Gap(t.Space(1)),
						s.Background(a.currentTheme().ConsoleBg),
						s.Radius(t.Radius),
					)
				}),
			).Children(func() {
				uikit.Text(dir).Style(s.Font(mono), s.SingleLine(true), s.Ellipsis("…"))
				uikit.Text("jj git init --colocate").Style(s.Font(mono), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }))
			})
			ui.Row().Style(
				s.Width(s.Fill),
				s.Justify(s.End),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
			).Children(func() {
				uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).OnClick(func() {
					a.closeColocateDialog()
				})
				uikit.Button(a.tr.T("dialog.colocate.confirm"), uikit.ButtonPrimary).OnClick(func() {
					a.closeColocateDialog()
					a.execGitInitColocate(dir)
				})
			})
		})
	})
}
