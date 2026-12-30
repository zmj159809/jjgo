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
}

func (a *App) openTagCreateDialog(p *ProjectUIState, commitID string) {
	commitID = strings.TrimSpace(commitID)
	if p == nil || commitID == "" {
		return
	}
	a.tagDlg = TagDialogState{
		Open:           true,
		ProjectID:      p.ID,
		TargetCommitID: commitID,
		TargetLabel:    p.revisionLabel(commitID),
	}
}

func (a *App) promptTagDelete(p *ProjectUIState, tagName string) {
	tagName = strings.TrimSpace(tagName)
	if p == nil || tagName == "" {
		return
	}
	a.confirmDlg = ConfirmDialogState{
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
	}
}

func (a *App) renderTagDialog() {
	c := ui.Current()
	t := c.Theme()
	title := a.tr.T("dialog.tag.create_title")

	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	uikit.Dialog(c.Key("tag-dialog"), &a.tagDlg.Open, uikit.DialogOptions{
		Label: title,
	}, func(_ ui.Element) {
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			uikit.Icon(icons.Tag()).Size(16, 16).TextColor(a.theme.Tag)
			uikit.Text(title).Bold().FontSize(15)
		})

		uikit.Text(a.tr.T("dialog.tag.target_label")).FontSize(12).TextColor(s.Palette.TextMuted)
		uikit.Text(a.tagDlg.TargetLabel).Font(a.theme.MonoFont.Family).SingleLine().Ellipsis("…")

		p := a.dialogProject(a.tagDlg.ProjectID, &a.tagDlg.Open)
		if p == nil {
			return
		}

		name := strings.TrimSpace(a.tagDlg.Name)
		duplicateBlocked := p != nil && name != "" && p.hasLocalTag(name) && !a.tagDlg.AllowMove
		submit := func() {
			if p == nil || p.Loading || name == "" || duplicateBlocked {
				return
			}
			dlg := a.tagDlg
			a.tagDlg.Open = false
			a.runWriteOp(p, "toast.tag_created", func(ctx context.Context, client *jj.Client) error {
				return client.TagSet(ctx, dlg.Name, dlg.TargetCommitID, dlg.AllowMove)
			})
		}

		uikit.Text(a.tr.T("dialog.tag.name_label")).FontSize(12).TextColor(s.Palette.TextMuted)
		ui.Column().Key("tag-dlg-name-wrap").Style(s.Width(s.Fill)).Children(func() {
			inp := uikit.TextBox(c.Key("tag-dlg-name"), &a.tagDlg.Name, uikit.TextBoxOptions{}).
				Placeholder(a.tr.T("dialog.tag.name_placeholder")).
				FillWidth().
				AutoFocus()
			if inp.Submitted() {
				submit()
			}
		})

		if duplicateBlocked {
			uikit.Text(a.tr.T("dialog.tag.exists_hint")).FontSize(12).TextColor(s.Palette.Warning)
		}

		uikit.Checkbox(c.Key("tag-dlg-allow-move"), &a.tagDlg.AllowMove, a.tr.T("dialog.tag.allow_move"))

		previewName := name
		if previewName == "" {
			previewName = "<name>"
		}
		cmdPreview := jj.FormatCommandPreview(jj.TagSetArgs(previewName, a.tagDlg.TargetCommitID, a.tagDlg.AllowMove)...)
		// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(a.theme.ConsoleBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(1.5)), s.Background(a.theme.ConsoleBg), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(t.Radius)).Children(func() {
			uikit.Text(cmdPreview).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(a.theme.SelectedAccent)
		})

		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(t.Space(2))).Children(func() {
			if uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).Clicked() {
				a.tagDlg.Open = false
			}
			valid := p != nil && !p.Loading && name != "" && !duplicateBlocked
			if uikit.Button(a.tr.T("dialog.save"), uikit.ButtonPrimary).Disabled(!valid).Clicked() {
				submit()
			}
		})
	})
}
