package uiapp

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/jj"
)

// MergeDialogState holds state for creating a multi-parent merge revision (jj new <target> <source>).
type MergeDialogState struct {
	Open        bool
	ProjectID   string
	TargetRev   string
	SourceRev   string
	Description string
}

func (a *App) openMergeDialog(p *ProjectUIState, targetRev, sourceRev string) {
	if p == nil {
		return
	}
	a.bmSwitchOpen = false
	if strings.TrimSpace(targetRev) == "" {
		targetRev = "@"
		for _, bm := range p.localBookmarks() {
			if bm.Name == "main" {
				targetRev = "main"
				break
			}
		}
	}
	if strings.TrimSpace(sourceRev) == "" && p.SelectedCommitID != "" {
		sourceRev = p.SelectedCommitID
	}
	a.mergeDlg = MergeDialogState{
		Open:      true,
		ProjectID: p.ID,
		TargetRev: targetRev,
		SourceRev: sourceRev,
	}
}

func (a *App) renderMergeDialog(c *ui.Context) {
	t := c.Theme()
	title := a.tr.T("dialog.merge.title")
	components.Dialog(c.Key("merge-dialog"), &a.mergeDlg.Open, components.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Width(540)
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.GitMerge()).Size(16, 16).TextColor(t.Accent)
			components.Text(c, title).Bold().FontSize(15)
		})

		p := a.projects[a.mergeDlg.ProjectID]
		if p == nil {
			p = a.activeProject()
		}

		components.Text(c, a.tr.T("dialog.merge.target")).FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Key("merge-target-wrap").FillWidth().Children(func() {
			components.TextBox(c, &a.mergeDlg.TargetRev, components.TextBoxOptions{}).FillWidth()
		})
		if p != nil && len(p.localBookmarks()) > 0 {
			ui.Row(c).FillWidth().Gap(t.Space(1)).Wrap().Children(func() {
				for i, bm := range p.localBookmarks() {
					if i >= 5 {
						break
					}
					name := bm.Name
					if components.Button(c.Key("merge-tgt-"+name), name, components.ButtonOutline).
						Padding(t.Space(0.25), t.Space(1.5)).Clicked() {
						a.mergeDlg.TargetRev = name
					}
				}
			})
		}

		components.Text(c, a.tr.T("dialog.merge.source")).FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Key("merge-source-wrap").FillWidth().Children(func() {
			components.TextBox(c, &a.mergeDlg.SourceRev, components.TextBoxOptions{}).FillWidth().AutoFocus()
		})
		if p != nil && len(p.localBookmarks()) > 0 {
			ui.Row(c).FillWidth().Gap(t.Space(1)).Wrap().Children(func() {
				for i, bm := range p.localBookmarks() {
					if i >= 5 {
						break
					}
					name := bm.Name
					if components.Button(c.Key("merge-src-"+name), name, components.ButtonOutline).
						Padding(t.Space(0.25), t.Space(1.5)).Clicked() {
						a.mergeDlg.SourceRev = name
					}
				}
			})
		}

		components.Text(c, a.tr.T("dialog.merge.desc")).FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Key("merge-desc-wrap").FillWidth().Children(func() {
			components.TextBox(c, &a.mergeDlg.Description, components.TextBoxOptions{}).
				Placeholder(a.tr.T("dialog.merge.desc_placeholder")).FillWidth()
		})

		cmdPreview := jj.FormatCommandPreview(jj.MergeArgs(a.mergeDlg.TargetRev, a.mergeDlg.SourceRev)...)
		ui.Column(c).FillWidth().Padding(t.Space(1.5)).Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Text(c, cmdPreview).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(t.Accent)
		})

		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(2)).Children(func() {
			if components.Button(c, a.tr.T("dialog.cancel"), components.ButtonSecondary).Clicked() {
				a.mergeDlg.Open = false
			}
			valid := strings.TrimSpace(a.mergeDlg.TargetRev) != "" && strings.TrimSpace(a.mergeDlg.SourceRev) != ""
			if components.Button(c.Key("merge-confirm-btn"), a.tr.T("dialog.merge.confirm"), components.ButtonPrimary).
				Disabled(!valid).Clicked() {
				target := strings.TrimSpace(a.mergeDlg.TargetRev)
				source := strings.TrimSpace(a.mergeDlg.SourceRev)
				desc := a.mergeDlg.Description
				a.mergeDlg.Open = false
				if p != nil {
					a.execMerge(p, target, source, desc)
				}
			}
		})
	})
}
