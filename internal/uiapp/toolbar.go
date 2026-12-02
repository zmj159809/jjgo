package uiapp

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

func (a *App) renderProjectTabs(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Key("project-tab-bar").FillWidth().Padding(t.Space(1), t.Space(2)).Gap(t.Space(1)).
		AlignItems(ui.Center).Background(a.theme.ConsoleBg).Border(1, t.Border).Children(func() {
		for _, id := range a.projectOrder {
			p := a.projects[id]
			if p == nil {
				continue
			}
			active := id == a.activeProjectID
			bg := t.Surface
			border := t.Border
			textClr := t.TextMuted
			if active {
				bg = t.Background
				border = t.Accent
				textClr = t.Text
			}

			ui.Row(c.Key("proj-tab-"+p.ID)).Padding(t.Space(0.5), t.Space(2)).Gap(t.Space(1.5)).
				AlignItems(ui.Center).Background(bg).Border(1, border).Radius(t.Radius).Children(func() {
				tabBtn := components.Button(c.Key("proj-tab-btn-"+p.ID), "", components.ButtonGhost).
					Padding(t.Space(0.5), t.Space(1)).
					Children(func() {
						ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
							iconClr := t.TextMuted
							if active {
								iconClr = t.Accent
							}
							components.Icon(c, lucide.FolderGit2()).Size(13, 13).TextColor(iconClr)
							el := components.Text(c, p.Name).TextColor(textClr).SingleLine()
							if active {
								el.Bold()
							}
							if conflicts := p.conflictCount(); conflicts > 0 {
								components.Badge(c.Key("tab-conflict-"+p.ID), fmt.Sprintf("%d", conflicts), components.BadgeOptions{
									Tone: components.BadgeDanger,
								})
							}
						})
					})
				if tabBtn.Clicked() {
					a.switchProject(p.ID)
				}

				closeBtn := components.Button(c.Key("proj-tab-close-"+p.ID), "", components.ButtonGhost).
					Padding(t.Space(0.25), t.Space(0.75)).
					Label(a.tr.T("toolbar.tab_close") + " " + p.Name).
					Children(func() {
						components.Icon(c, lucide.X()).Size(12, 12).TextColor(t.TextMuted)
					})
				if closeBtn.Clicked() {
					a.closeProject(p.ID)
				}
			})
		}

		addBtn := components.Button(c.Key("proj-tab-add"), "", components.ButtonGhost).
			Padding(t.Space(0.5), t.Space(1.5)).
			Label(a.tr.T("toolbar.tab_add")).
			Children(func() {
				components.Icon(c, lucide.Plus()).Size(14, 14).TextColor(t.TextMuted)
			})
		components.MenuButton(c, addBtn, func(m *components.Menu) {
			if m.Item(a.tr.T("toolbar.open_local")).Chosen() {
				a.promptOpenDirectory()
			}
			if m.Item(a.tr.T("gh.launch")).Chosen() {
				a.importUI.open = true
			}
		})
	})
}

func (a *App) renderToolbar(c *ui.Context) {
	t := c.Theme()
	p := a.activeProject()
	width, _ := c.Size()
	// Leave matching slots on wide windows so navigation is centered on the
	// whole toolbar, not just in the space to the right of the action group.
	compact := width < 800
	settings := func() {
		a.toolbarIcon(c, "settings", lucide.Settings(), false, a.openSettingsDialog)
	}
	ui.Column(c.Key("main-toolbar")).FillWidth().Padding(t.Space(1), t.Space(2)).Gap(t.Space(1)).
		Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Row(c.Key("toolbar-main-row")).FillWidth().AlignItems(ui.Center).Children(func() {
			if p == nil {
				ui.Spacer(c)
				settings()
				return
			}
			ui.Row(c.Key("toolbar-left")).Basis(0).Grow(1).Children(func() { a.renderToolbarActions(c, p) })
			if !compact {
				a.renderToolbarViews(c, p)
			}
			ui.Row(c.Key("toolbar-right")).Basis(0).Grow(1).Justify(ui.End).Children(settings)
		})
		if p != nil && compact {
			ui.Row(c.Key("toolbar-compact-nav")).FillWidth().Center().Children(func() { a.renderToolbarViews(c, p) })
		}
	})
}

func (a *App) toolbarIcon(c *ui.Context, name string, icon *ui.SVG, disabled bool, action func()) {
	label := a.tr.T("toolbar." + name)
	components.Button(c.Key("btn-"+name), "", components.ButtonGhost).
		Size(30, 30).Padding(0).Center().Radius(15).Disabled(disabled).Label(label).Tooltip(label).
		Children(func() { components.Icon(c, icon).Size(16, 16) }).OnClick(action)
}

func (a *App) renderToolbarActions(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	ui.Row(c.Key("toolbar-actions")).Padding(t.Space(0.5), t.Space(1)).Gap(t.Space(0.5)).AlignItems(ui.Center).
		Background(t.Background).Border(1, t.Border).Radius(22).Shrink(0).Children(func() {
		a.toolbarIcon(c, "new", lucide.Plus(), p.Loading, func() { a.execNew(p, p.SelectedCommitID) })
		a.toolbarIcon(c, "fetch", lucide.CircleArrowDown(), p.Loading, func() { a.execFetch(p, "", true) })
		a.toolbarIcon(c, "push", lucide.CircleArrowUp(), p.Loading, func() { a.openPushDialog(p, "") })
		a.toolbarIcon(c, "undo", lucide.Undo2(), p.Loading, func() { a.execUndo(p) })
		a.toolbarIcon(c, "redo", lucide.Redo2(), p.Loading, func() { a.execRedo(p) })
		a.toolbarIcon(c, "refresh", lucide.RefreshCw(), p.Loading, func() { a.RefreshProject(p, true) })
	})
}

func (a *App) renderToolbarViews(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	ui.Row(c.Key("view-switcher")).Gap(t.Space(1)).AlignItems(ui.Center).Shrink(0).Children(func() {
		viewButton := func(key, label string, view ViewKind) {
			variant := components.ButtonGhost
			if p.ActiveView == view {
				variant = components.ButtonToolbar
			}
			components.Button(c.Key("view-btn-"+key), a.tr.T("toolbar.view."+label), variant).
				Padding(t.Space(1), t.Space(2)).OnClick(func() { a.setActiveView(p, view) })
		}
		viewButton("log", "log", ViewLog)
		viewButton("wc", "working", ViewWorkingCopy)
		viewButton("cmp", "compare", ViewCompare)
		viewButton("ops", "ops", ViewOperations)
	})
}
