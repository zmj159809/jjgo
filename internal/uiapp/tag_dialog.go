package uiapp

import (
	"context"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/jj"
)

// TagDialogState holds state for creating or moving a local tag.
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

func (a *App) renderTagDialog(c *ui.Context) {
	t := c.Theme()
	title := a.tr.T("dialog.tag.create_title")

	components.Dialog(c.Key("tag-dialog"), &a.tagDlg.Open, components.DialogOptions{
		Label: title,
	}, func(_ ui.Element) {
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.Tag()).Size(16, 16).TextColor(a.theme.Tag)
			components.Text(c, title).Bold().FontSize(15)
		})

		components.Text(c, a.tr.T("dialog.tag.target_label")).FontSize(12).TextColor(t.TextMuted)
		components.Text(c, a.tagDlg.TargetLabel).Font(a.theme.MonoFont.Family).SingleLine().Ellipsis("…")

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

		components.Text(c, a.tr.T("dialog.tag.name_label")).FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Key("tag-dlg-name-wrap").FillWidth().Children(func() {
			inp := components.TextBox(c.Key("tag-dlg-name"), &a.tagDlg.Name, components.TextBoxOptions{}).
				Placeholder(a.tr.T("dialog.tag.name_placeholder")).
				FillWidth().
				AutoFocus()
			if inp.Submitted() {
				submit()
			}
		})

		if duplicateBlocked {
			components.Text(c, a.tr.T("dialog.tag.exists_hint")).FontSize(12).TextColor(t.Warning)
		}

		components.Checkbox(c.Key("tag-dlg-allow-move"), &a.tagDlg.AllowMove, a.tr.T("dialog.tag.allow_move"))

		previewName := name
		if previewName == "" {
			previewName = "<name>"
		}
		cmdPreview := jj.FormatCommandPreview(jj.TagSetArgs(previewName, a.tagDlg.TargetCommitID, a.tagDlg.AllowMove)...)
		ui.Column(c).FillWidth().Padding(t.Space(1.5)).Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Text(c, cmdPreview).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(t.Accent)
		})

		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(2)).Children(func() {
			if components.Button(c, a.tr.T("dialog.cancel"), components.ButtonSecondary).Clicked() {
				a.tagDlg.Open = false
			}
			valid := p != nil && !p.Loading && name != "" && !duplicateBlocked
			if components.Button(c, a.tr.T("dialog.save"), components.ButtonPrimary).Disabled(!valid).Clicked() {
				submit()
			}
		})
	})
}
