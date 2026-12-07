package uiapp

import (
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
)

func (a *App) renderWorkspaceOpenIssueDialog(c *ui.Context) {
	p := a.activeProject()
	if p == nil || !p.OpenIssue.Open {
		return
	}
	t := c.Theme()
	components.Dialog(c.Key("workspace-open-issue-dialog"), &p.OpenIssue.Open, components.DialogOptions{
		Label: a.tr.T("workspace.open_issue.title"),
	}, func(_ ui.Element) {
		components.Text(c, a.tr.T("workspace.open_issue.message")).TextColor(t.TextMuted)
		components.Text(c, p.OpenIssue.Message).Font(a.theme.MonoFont.Family).TextColor(t.Danger)
		if p.OpenIssue.Kind == openRepoIssueStaleWorkspace {
			components.Text(c, a.tr.T("workspace.open_issue.stale_hint")).TextColor(t.TextMuted)
			components.Text(c, "jj workspace update-stale").Font(a.theme.MonoFont.Family).TextColor(t.Warning)
		}
		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(1.5)).Children(func() {
			components.Button(c, a.tr.T("workspace.open_issue.close"), components.ButtonSecondary).
				OnClick(func() { p.OpenIssue.Open = false })
			if p.OpenIssue.Kind == openRepoIssueStaleWorkspace {
				components.Button(c, a.tr.T("workspace.open_issue.repair"), components.ButtonPrimary).
					Disabled(p.Loading).OnClick(func() { a.updateStaleWorkspace(p) })
			}
		})
	})
}

func (a *App) updateStaleWorkspace(p *ProjectUIState) {
	if p == nil || p.Project == nil || p.Loading || p.OpenIssue.Kind != openRepoIssueStaleWorkspace {
		return
	}
	if !p.beginWrite(a.tr.T("workspace.open_issue.repairing")) {
		return
	}
	client := p.Project.Client
	ctx := p.bgContext()
	a.goBG(func() {
		err := client.UpdateStaleWorkspace(ctx)
		a.postUI(func() {
			p.endWrite()
			if a.isProjectClosed(p) {
				return
			}
			if err != nil {
				p.StatusErr = err.Error()
				p.OpenIssue.Message = err.Error()
				p.OpenIssue.Open = true
				return
			}
			p.OpenIssue = openRepoIssue{}
			a.RefreshProject(p, true)
		})
	})
}
