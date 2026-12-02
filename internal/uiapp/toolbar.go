package uiapp

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/branding"
)

// renderAppHeader keeps app-level commands apart from the selected repository.
func (a *App) renderAppHeader(c *ui.Context) {
	t := c.Theme()
	ui.Row(c.Key("app-header")).FillWidth().Padding(t.Space(1.25), t.Space(3)).Gap(t.Space(2)).
		AlignItems(ui.Center).Background(t.Surface).Children(func() {
		ui.Row(c.Key("app-brand")).Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
			ui.Image(c, branding.Mark()).Size(26, 26)
			components.Text(c, "jjgo").FontSize(16).Bold().SingleLine()
		})
		ui.Box(c).Size(1, 18).Background(t.Border)
		label := a.tr.T("toolbar.settings")
		components.Button(c.Key("btn-settings"), "", components.ButtonGhost).
			Label(label).KeyShortcuts(ui.Ctrl, ui.KeyComma).Padding(t.Space(0.75), t.Space(1.5)).Children(func() {
			ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
				components.Icon(c, lucide.Settings()).Size(15, 15).TextColor(t.TextMuted)
				components.Text(c, label).SingleLine()
			})
		}).OnClick(a.openSettingsDialog)
		ui.Spacer(c)
		// The welcome screen has its own primary Open action.
		if a.activeProject() != nil {
			openLabel := a.tr.T("toolbar.open_repo")
			components.Button(c.Key("btn-open-repo"), "", components.ButtonSecondary).
				Label(openLabel).KeyShortcuts(ui.Ctrl, ui.KeyO).Padding(t.Space(0.75), t.Space(1.5)).Children(func() {
				ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
					components.Icon(c, lucide.FolderOpen()).Size(15, 15)
					components.Text(c, openLabel).SingleLine()
				})
			}).OnClick(a.promptOpenDirectory)
		}
	})
	ui.Box(c.Key("app-header-rule")).FillWidth().Height(1).Background(t.Border)
}

func (a *App) renderProjectTabs(c *ui.Context) {
	t := c.Theme()
	ui.Row(c.Key("project-tab-bar")).FillWidth().Padding(t.Space(0.75), t.Space(3)).Gap(t.Space(1)).
		AlignItems(ui.Center).Background(a.theme.ConsoleBg).Children(func() {
		ui.ScrollHorizontal(c.Key("project-tab-scroll")).Grow(1).MinWidth(0).MinHeight(36).Children(func() {
			ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
				for _, id := range a.projectOrder {
					if p := a.projects[id]; p != nil {
						a.renderProjectTab(c, p)
					}
				}
			})
		})
		components.Button(c.Key("proj-tab-add"), "", components.ButtonGhost).
			Padding(t.Space(0.5), t.Space(1.25)).Label(a.tr.T("toolbar.tab_add")).
			Children(func() { components.Icon(c, lucide.Plus()).Size(15, 15).TextColor(t.TextMuted) }).
			OnClick(a.promptOpenDirectory)
	})
	ui.Box(c.Key("project-tab-rule")).FillWidth().Height(1).Background(t.Border)
}

func (a *App) renderProjectTab(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	active := p.ID == a.activeProjectID
	bg, border, text, icon := a.theme.ConsoleBg, t.Border, t.TextMuted, t.TextMuted
	if active {
		bg, border, text, icon = t.Surface, t.Accent, t.Text, t.Accent
	}
	ui.Row(c.Key("proj-tab-"+p.ID)).Padding(t.Space(0.25), t.Space(0.75)).Gap(t.Space(0.5)).
		AlignItems(ui.Center).Background(bg).Border(1, border).Radius(t.Radius).Children(func() {
		components.Button(c.Key("proj-tab-btn-"+p.ID), "", components.ButtonGhost).
			Label(p.Name).Padding(t.Space(0.5), t.Space(1.25)).Children(func() {
			ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
				components.Icon(c, lucide.FolderGit2()).Size(14, 14).TextColor(icon)
				el := components.Text(c, p.Name).TextColor(text).SingleLine().Ellipsis("…").MaxWidth(176)
				if active {
					el.Bold()
				}
				if conflicts := p.conflictCount(); conflicts > 0 {
					components.Badge(c.Key("tab-conflict-"+p.ID), fmt.Sprintf("%d", conflicts), components.BadgeOptions{Tone: components.BadgeDanger})
				}
			})
		}).OnClick(func() { a.switchProject(p.ID) })
		components.Button(c.Key("proj-tab-close-"+p.ID), "", components.ButtonGhost).
			Padding(t.Space(0.25), t.Space(0.75)).Label(a.tr.T("toolbar.tab_close") + " " + p.Name).
			Children(func() { components.Icon(c, lucide.X()).Size(12, 12).TextColor(t.TextMuted) }).
			OnClick(func() { a.closeProject(p.ID) })
	})
}

func (a *App) renderToolbar(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	ui.Row(c.Key("main-toolbar")).FillWidth().Padding(t.Space(1), t.Space(3)).Gap(t.Space(2)).
		AlignItems(ui.Center).Wrap().Background(t.Surface).Children(func() {
		ui.Row(c.Key("view-switcher")).Padding(t.Space(0.5)).Gap(t.Space(0.5)).AlignItems(ui.Center).
			Background(t.Background).Border(1, t.Border).Radius(t.Radius).Children(func() {
			for _, view := range []struct {
				id    string
				label string
				view  ViewKind
				key   ui.Key
			}{
				{"log", "toolbar.view.log", ViewLog, ui.Key1},
				{"wc", "toolbar.view.working", ViewWorkingCopy, ui.Key2},
				{"cmp", "toolbar.view.compare", ViewCompare, ui.Key3},
				{"ops", "toolbar.view.ops", ViewOperations, ui.Key4},
			} {
				variant := components.ButtonGhost
				if p.ActiveView == view.view {
					variant = components.ButtonToolbar
				}
				components.Button(c.Key("view-btn-"+view.id), a.tr.T(view.label), variant).
					KeyShortcuts(ui.Alt, view.key).Padding(t.Space(0.75), t.Space(1.5)).
					OnClick(func() { a.setActiveView(p, view.view) })
			}
		})
		ui.Row(c.Key("repo-write-actions")).Gap(t.Space(0.5)).AlignItems(ui.Center).Children(func() {
			a.repoToolbarButton(c, "new", lucide.Plus(), components.ButtonSecondary, p.Loading, func() { a.execNew(p, p.SelectedCommitID) })
			a.repoToolbarButton(c, "merge", lucide.GitMerge(), components.ButtonGhost, p.Loading, func() { a.openMergeDialog(p, "", "") })
		})
		ui.Row(c.Key("repo-sync-actions")).Gap(t.Space(0.5)).AlignItems(ui.Center).Children(func() {
			a.repoToolbarButton(c, "fetch", lucide.CloudDownload(), components.ButtonGhost, p.Loading, func() { a.execFetch(p, "", true) })
			a.repoToolbarButton(c, "push", lucide.CloudUpload(), components.ButtonGhost, p.Loading, func() { a.openPushDialog(p, "") })
		})
		ui.Row(c.Key("repo-history-actions")).Gap(t.Space(0.5)).AlignItems(ui.Center).Children(func() {
			a.repoToolbarButton(c, "undo", lucide.Undo2(), components.ButtonGhost, p.Loading, func() { a.execUndo(p) })
			a.repoToolbarButton(c, "redo", lucide.Redo2(), components.ButtonGhost, p.Loading, func() { a.execRedo(p) })
			a.repoToolbarButton(c, "refresh", lucide.RefreshCw(), components.ButtonGhost, p.Loading, func() { a.RefreshProject(p, true) })
		})
		ui.Spacer(c)
		a.renderBookmarkSwitcherButton(c, p, "toolbar")
	})
	ui.Box(c.Key("main-toolbar-rule")).FillWidth().Height(1).Background(t.Border)
}

func (a *App) repoToolbarButton(c *ui.Context, id string, icon *ui.SVG, variant components.ButtonVariant, disabled bool, run func()) {
	t := c.Theme()
	label := a.tr.T("toolbar." + id)
	components.Button(c.Key("btn-"+id), "", variant).
		Label(label).Padding(t.Space(0.75), t.Space(1)).Disabled(disabled).Children(func() {
		ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, icon).Size(14, 14).TextColor(t.TextMuted)
			components.Text(c, label).SingleLine()
		})
	}).OnClick(run)
}
