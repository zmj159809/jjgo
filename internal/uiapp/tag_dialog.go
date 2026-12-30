package uiapp

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/uikit"
)

// TagDialogState 保存创建或移动本地标签的状态。
type TagDialogState struct {
	Open           bool
	ProjectID      string
	Name           string
	TargetCommitID string
	TargetLabel    string
	AllowMove      bool
	openSig        *ui.Signal[bool]
	nameSig        *ui.Signal[string]
	allowMoveSig   *ui.Signal[bool]
	revSig         *ui.Signal[uint64]
}

func (a *App) openTagCreateDialog(p *ProjectUIState, commitID string) {
	commitID = strings.TrimSpace(commitID)
	if p == nil || commitID == "" {
		return
	}
	openSig := ensureSignal(&a.tagDlg.openSig, false)
	nameSig := ensureSignal(&a.tagDlg.nameSig, "")
	allowMoveSig := ensureSignal(&a.tagDlg.allowMoveSig, false)
	revSig := ensureSignal(&a.tagDlg.revSig, 0)
	a.tagDlg = TagDialogState{
		Open:           true,
		ProjectID:      p.ID,
		TargetCommitID: commitID,
		TargetLabel:    p.revisionLabel(commitID),
		openSig:        openSig,
		nameSig:        nameSig,
		allowMoveSig:   allowMoveSig,
		revSig:         revSig,
	}
	nameSig.Set("")
	allowMoveSig.Set(false)
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(true)
}

func (a *App) closeTagDialog() {
	openSig := ensureSignal(&a.tagDlg.openSig, false)
	a.tagDlg.Open = false
	openSig.Set(false)
}

func (a *App) promptTagDelete(p *ProjectUIState, tagName string) {
	tagName = strings.TrimSpace(tagName)
	if p == nil || tagName == "" {
		return
	}
	a.openConfirmDialog(ConfirmDialogState{
		Open:           true,
		ProjectID:      p.ID,
		Title:          a.tr.T("dialog.tag.delete_title"),
		Message:        a.tr.T("dialog.tag.delete_msg"),
		Affected:       []string{tagName},
		CommandPreview: jj.FormatCommandPreview(jj.TagDeleteArgs(tagName)...),
		OnConfirm: func() {
			if a.projects[p.ID] == p {
				a.runWriteOp(p, "toast.tag_deleted", func(ctx context.Context, client *jj.Client) error {
					return client.TagDelete(ctx, tagName)
				})
			}
		},
	})
}

func (a *App) renderTagDialog() {
	c := ui.Current()
	title := a.tr.T("dialog.tag.create_title")
	openSig := ensureSignal(&a.tagDlg.openSig, a.tagDlg.Open)
	nameSig := ensureSignal(&a.tagDlg.nameSig, a.tagDlg.Name)
	allowMoveSig := ensureSignal(&a.tagDlg.allowMoveSig, a.tagDlg.AllowMove)
	revSig := ensureSignal(&a.tagDlg.revSig, 0)
	ui.Watch(openSig.Get, func(open, _ bool) { a.tagDlg.Open = open })
	ui.Watch(nameSig.Get, func(v, _ string) { a.tagDlg.Name = v })
	ui.Watch(allowMoveSig.Get, func(v, _ bool) { a.tagDlg.AllowMove = v })

	uikit.Dialog(openSig, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Key("tag-dialog")
		ui.DynamicOn(revSig.Get, func(_ uint64) {
			dlg := a.tagDlg
			mono := func() string { return a.currentTheme().MonoFont.Family }
			ui.Row().Style(
				s.Align(s.Center),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
			).Children(func() {
				uikit.Icon(icons.Tag()).Style(s.Width(16), s.Height(16), s.TextColor(func() s.Color { return a.currentTheme().Tag }))
				uikit.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(15))
			})

			uikit.Text(a.tr.T("dialog.tag.target_label")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			uikit.Text(dlg.TargetLabel).Style(s.Font(mono), s.SingleLine(true), s.Ellipsis("…"))

			p := a.dialogProjectForOpen(dlg.ProjectID, openSig)
			if p == nil {
				return
			}

			duplicateBlocked := func() bool {
				name := strings.TrimSpace(nameSig.Get())
				return name != "" && p.hasLocalTag(name) && !allowMoveSig.Get()
			}
			submit := func() {
				name := strings.TrimSpace(nameSig.Peek())
				allowMove := allowMoveSig.Peek()
				if p.isLoadingValue() || name == "" || (p.hasLocalTag(name) && !allowMove) {
					return
				}
				targetCommitID := dlg.TargetCommitID
				a.closeTagDialog()
				a.runWriteOp(p, "toast.tag_created", func(ctx context.Context, client *jj.Client) error {
					return client.TagSet(ctx, name, targetCommitID, allowMove)
				})
			}

			uikit.Text(a.tr.T("dialog.tag.name_label")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Column().Key("tag-dlg-name-wrap").Style(s.Width(s.Fill)).Children(func() {
				uikit.TextInput(nameSig).
					Placeholder(a.tr.T("dialog.tag.name_placeholder")).
					OnSubmit(submit).
					Key("tag-dlg-name").
					Style(s.Width(s.Fill)).
					AutoFocus()
			})

			ui.Show(duplicateBlocked, func() {
				uikit.Text(a.tr.T("dialog.tag.exists_hint")).Style(s.FontSize(12), s.TextColor(s.Palette.Warning))
			})

			uikit.Checkbox(allowMoveSig, a.tr.T("dialog.tag.allow_move")).Key("tag-dlg-allow-move")

			cmdPreview := func() string {
				previewName := strings.TrimSpace(nameSig.Get())
				if previewName == "" {
					previewName = "<name>"
				}
				return jj.FormatCommandPreview(jj.TagSetArgs(previewName, dlg.TargetCommitID, allowMoveSig.Get())...)
			}
			ui.Column().Style(
				s.Width(s.Fill),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
				s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Of(
						s.Padding(t.Space(1.5)),
						s.Background(a.currentTheme().ConsoleBg),
						s.Radius(t.Radius),
					)
				}),
			).Children(func() {
				uikit.Text(cmdPreview).Style(s.Font(mono), s.FontSize(12), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }))
			})

			ui.Row().Style(
				s.Width(s.Fill),
				s.Justify(s.End),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
			).Children(func() {
				uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).OnClick(func() {
					a.closeTagDialog()
				})
				disabled := func() bool {
					return p.isLoadingValue() || strings.TrimSpace(nameSig.Get()) == "" || duplicateBlocked()
				}
				uikit.Button(a.tr.T("dialog.save"), uikit.ButtonPrimary).Disabled(disabled).OnClick(submit)
			})
		})
	})
}
