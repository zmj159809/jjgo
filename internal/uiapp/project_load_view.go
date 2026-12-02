package uiapp

import (
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
)

func (a *App) renderInitialProjectLoad(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	ui.Scroll(c.Key("project-initial-load")).Fill().Padding(24).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(760).Gap(12).Padding(22).
			Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Text(c, p.Path).TextColor(t.TextMuted)
			if p.Loading {
				components.Text(c, a.tr.T("repo.loading")).FontSize(18).Bold()
				return
			}
			components.Text(c, a.tr.T("repo.load_failed")).FontSize(18).Bold().TextColor(t.Danger)
			components.Text(c, p.StatusErr).Font(a.theme.MonoFont.Family).FillWidth()
			svc, message := c.Services(), p.StatusErr
			ui.Row(c).Gap(8).Wrap().Children(func() {
				components.Button(c.Key("retry"), a.tr.T("toolbar.refresh"), components.ButtonPrimary).
					OnClick(func() { a.RefreshProject(p, true) })
				components.Button(c.Key("copy-error"), a.tr.T("repo.copy_error"), components.ButtonSecondary).
					OnClick(func() { svc.WriteClipboard(message) })
				components.Button(c.Key("show-console"), a.tr.T("toolbar.console"), components.ButtonGhost).
					OnClick(func() { a.consoleOpen = true })
			})
		})
	})
}
