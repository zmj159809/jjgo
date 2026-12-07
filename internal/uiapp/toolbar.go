package uiapp

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

func (a *App) renderAppLogo(c *ui.Context, size float32) {
	if a.appIcon != nil {
		ui.Image(c, a.appIcon).Size(size, size).Radius(size * 0.22).Clip()
		return
	}
	components.Icon(c, lucide.GitBranch()).Size(size, size).TextColor(c.Theme().Accent)
}

func (a *App) renderStandaloneHeader(c *ui.Context) {
	t := c.Theme()
	ui.Column(c.Key("standalone-header-wrap")).FillWidth().Background(a.theme.HeaderBg).Children(func() {
		ui.Row(c.Key("standalone-header")).FillWidth().Height(42).Padding(4, 10, 4, 8).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
			ui.Row(c.Key("header-leading")).Grow(1).MinWidth(0).FillHeight().AlignItems(ui.Center).Clip().Children(func() {
				a.ViewHeaderLeading(c)
			})
			ui.Row(c.Key("header-actions")).Shrink(0).Gap(4).AlignItems(ui.Center).Children(func() {
				a.ViewHeaderActions(c)
			})
		})
		ui.Box(c).FillWidth().Height(1).Background(a.theme.PanelDivider)
	})
}

// ViewHeaderLeading renders the Windows top-left app icon, menu, settings button, and integrated project tabs.
func (a *App) ViewHeaderLeading(c *ui.Context) {
	t := c.Theme()
	ui.Row(c.Key("header-brand-and-tabs")).FillWidth().FillHeight().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
		// Top-left Windows application icon + menu
		appBtn := components.Button(c.Key("app-menu-btn"), "", components.ButtonGhost).
			Height(30).Padding(0, t.Space(1.5)).Radius(t.Radius).
			Label(a.tr.T("app.menu")).
			Tooltip(a.tr.T("app.menu")).
			Children(func() {
				ui.Row(c).Gap(t.Space(1.25)).AlignItems(ui.Center).Children(func() {
					a.renderAppLogo(c, 18)
					components.Text(c, "jjgo").Bold().FontSize(13).SingleLine()
					components.Icon(c, lucide.ChevronDown()).Size(12, 12).TextColor(t.TextMuted)
				})
			})
		components.MenuButton(c, appBtn, func(m *components.Menu) {
			if m.Item(a.tr.T("toolbar.open_local")).Chosen() {
				a.promptOpenDirectory()
			}
			if m.Item(a.tr.T("gh.launch")).Chosen() {
				a.importUI.open = true
			}
			if m.Item(a.tr.T("toolbar.init_repo")).Chosen() {
				a.initRepoInDirectory()
			}
			a.renderRecentReposMenuSection(m)
			m.Separator()
			if m.Item(a.tr.T("toolbar.settings") + "  (Ctrl+,)").Chosen() {
				a.openSettingsDialog(SettingsTabAppearance)
			}
			if m.Item(a.tr.T("toolbar.commands") + "  (Ctrl+Shift+A)").Chosen() {
				a.openCommandPalette()
			}
			if m.Item(a.tr.T("settings.tab.shortcuts")).Chosen() {
				a.openSettingsDialog(SettingsTabShortcuts)
			}
			m.Separator()
			if m.Item(a.tr.T("settings.tab.about")).Chosen() {
				a.openSettingsDialog(SettingsTabAbout)
			}
			if a.onExit != nil {
				m.Separator()
				if m.Item(a.tr.T("toolbar.exit")).Chosen() {
					a.onExit()
				}
			}
		})

		// Top-left direct Preferences button (keeps key "btn-settings" and label "Settings")
		a.toolbarIcon(c, "settings", lucide.Settings(), false, func() {
			a.openSettingsDialog(SettingsTabAppearance)
		})

		ui.Box(c).Width(1).Height(18).Background(a.theme.PanelDivider)

		// Integrated Windows-Terminal-style project tabs
		a.renderProjectTabsInline(c)
	})
}

// ViewHeaderActions renders top-right header controls (before Windows caption buttons).
func (a *App) ViewHeaderActions(c *ui.Context) {
	t := c.Theme()
	width, _ := c.Size()
	cmdBtn := components.Button(c.Key("header-cmd-palette"), "", components.ButtonGhost).
		Height(28).Padding(0, t.Space(1.75)).Radius(t.Radius).
		Border(1, a.theme.SubtleBorder).
		Background(t.Surface).
		Label(a.tr.T("toolbar.commands")).
		Tooltip(a.tr.T("toolbar.commands") + " (Ctrl+Shift+A)").
		Children(func() {
			ui.Row(c).Gap(t.Space(1.25)).AlignItems(ui.Center).Children(func() {
				components.Icon(c, lucide.Search()).Size(13, 13).TextColor(t.TextMuted)
				if width >= 960 {
					components.Text(c, a.tr.T("toolbar.commands")).FontSize(12).TextColor(t.TextMuted).SingleLine()
					components.Text(c, "Ctrl+Shift+A").Font(a.theme.MonoFont.Family).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
				}
			})
		})
	if cmdBtn.Clicked() {
		a.openCommandPalette()
	}
}

func (a *App) renderProjectTabsInline(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Key("project-tab-bar").Grow(1).MinWidth(0).FillHeight().Gap(t.Space(0.75)).
		AlignItems(ui.Center).Clip().Children(func() {
		for _, id := range append([]string(nil), a.projectOrder...) {
			p := a.projects[id]
			if p == nil {
				continue
			}
			active := id == a.activeProjectID
			bg := ui.Transparent
			border := ui.Transparent
			textClr := t.TextMuted
			if active {
				bg = t.Surface
				border = a.theme.SubtleBorder
				textClr = t.Text
			}

			ui.Row(c.Key("proj-tab-"+p.ID)).Height(30).Padding(0, t.Space(1.25), 0, t.Space(1.5)).Gap(t.Space(1)).
				AlignItems(ui.Center).Background(bg).Border(1, border).Radius(t.Radius).Children(func() {
				tabBtn := components.Button(c.Key("proj-tab-btn-"+p.ID), "", components.ButtonGhost).
					Padding(t.Space(0.25), t.Space(0.75)).
					Children(func() {
						ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
							iconClr := t.TextMuted
							if active {
								iconClr = t.Accent
							}
							components.Icon(c, lucide.FolderGit2()).Size(13, 13).TextColor(iconClr)
							el := components.Text(c, p.Name).FontSize(12.5).TextColor(textClr).SingleLine()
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
					Size(20, 20).Padding(0).Center().Radius(4).
					Label(a.tr.T("toolbar.tab_close") + " " + p.Name).
					Children(func() {
						components.Icon(c, lucide.X()).Size(11, 11).TextColor(t.TextMuted)
					})
				if closeBtn.Clicked() {
					a.closeProject(p.ID)
				}
			})
		}

		addBtn := components.Button(c.Key("proj-tab-add"), "", components.ButtonGhost).
			Size(28, 28).Padding(0).Center().Radius(t.Radius).
			Label(a.tr.T("toolbar.tab_add")).
			Tooltip(a.tr.T("toolbar.tab_add")).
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
			if m.Item(a.tr.T("toolbar.init_repo")).Chosen() {
				a.initRepoInDirectory()
			}
			a.renderRecentReposMenuSection(m)
		})
	})
}

func (a *App) renderRecentReposMenuSection(m *components.Menu) {
	type recentItem struct {
		label string
		path  string
	}
	var recents []recentItem
	for _, proj := range a.cfg.Projects {
		if len(recents) >= 8 {
			break
		}
		if a.projects[proj.ID] != nil || strings.TrimSpace(proj.Path) == "" {
			continue
		}
		label := proj.Path
		if proj.Name != "" {
			label = fmt.Sprintf("%s  (%s)", proj.Name, proj.Path)
		}
		recents = append(recents, recentItem{label: label, path: proj.Path})
	}
	if len(recents) == 0 {
		return
	}
	m.Separator()
	m.Group(a.tr.T("welcome.recent"), func(m *components.Menu) {
		for _, item := range recents {
			if m.Item(item.label).Chosen() {
				a.OpenDirectory(item.path)
			}
		}
	})
}

func (a *App) renderToolbar(c *ui.Context) {
	t := c.Theme()
	p := a.activeProject()
	if p == nil {
		return
	}
	width, _ := c.Size()
	compact := width < 860

	ui.Column(c.Key("main-toolbar")).FillWidth().Background(t.Surface).Children(func() {
		ui.Row(c.Key("toolbar-main-row")).FillWidth().Height(40).Padding(0, t.Space(2)).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			ui.Row(c.Key("toolbar-left")).Basis(0).Grow(1).AlignItems(ui.Center).Children(func() {
				a.renderToolbarActions(c, p)
			})
			if !compact {
				a.renderToolbarViews(c, p)
			}
			ui.Row(c.Key("toolbar-right")).Basis(0).Grow(1).Justify(ui.End).Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
				a.renderToolbarBookmarkSwitcher(c, p)
				a.renderDoctor(c, p)
			})
		})
		if compact {
			ui.Row(c.Key("toolbar-compact-nav")).FillWidth().Padding(0, t.Space(2), t.Space(1), t.Space(2)).Center().Children(func() {
				a.renderToolbarViews(c, p)
			})
		}
		ui.Box(c).FillWidth().Height(1).Background(a.theme.PanelDivider)
	})
}

func (a *App) toolbarIcon(c *ui.Context, name string, icon *ui.SVG, disabled bool, action func()) {
	label := a.tr.T("toolbar." + name)
	tooltip := label
	if name == "settings" {
		tooltip += " (Ctrl+,)"
	}
	components.Button(c.Key("btn-"+name), "", components.ButtonGhost).
		Size(28, 28).Padding(0).Center().Radius(c.Theme().Radius).Disabled(disabled).Label(label).Tooltip(tooltip).
		Children(func() { components.Icon(c, icon).Size(15, 15) }).OnClick(action)
}

func (a *App) renderToolbarActions(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	ui.Row(c.Key("toolbar-actions")).Padding(2, 4).Gap(2).AlignItems(ui.Center).
		Background(t.Background).Border(1, a.theme.SubtleBorder).Radius(t.Radius + 2).Shrink(0).Children(func() {
		a.toolbarIcon(c, "new", lucide.Plus(), p.Loading, func() { a.execNew(p, p.SelectedCommitID) })
		a.toolbarIcon(c, "fetch", lucide.CloudDownload(), p.Loading, func() { a.execFetch(p, "", true) })
		a.toolbarIcon(c, "push", lucide.CloudUpload(), p.Loading, func() { a.openPushDialog(p, "") })
		a.toolbarIcon(c, "remotes", lucide.Link(), false, func() { a.openRemotesDialog(p) })
		a.toolbarIcon(c, "pulls", lucide.GitPullRequest(), false, func() { a.openGitHubPullDialog(p) })
		ui.Box(c).Width(1).Height(16).Background(a.theme.PanelDivider)
		a.toolbarIcon(c, "undo", lucide.Undo2(), p.Loading, func() { a.execUndo(p) })
		a.toolbarIcon(c, "redo", lucide.Redo2(), p.Loading, func() { a.execRedo(p) })
		a.toolbarIcon(c, "refresh", lucide.RefreshCw(), p.Loading, func() { a.RefreshProject(p, true) })
	})
}

func (a *App) renderToolbarViews(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	ui.Row(c.Key("view-switcher")).Padding(2, 3).Gap(2).AlignItems(ui.Center).
		Background(t.Background).Border(1, a.theme.SubtleBorder).Radius(t.Radius + 2).Shrink(0).Children(func() {
		viewButton := func(key, label string, icon *ui.SVG, view ViewKind) {
			active := p.ActiveView == view
			variant := components.ButtonGhost
			if active {
				variant = components.ButtonToolbar
			}
			btn := components.Button(c.Key("view-btn-"+key), "", variant).
				Height(26).Padding(0, t.Space(1.75)).Radius(t.Radius).
				Label(a.tr.T("toolbar.view." + label)).
				Children(func() {
					ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
						clr := t.TextMuted
						if active {
							clr = t.Accent
						}
						components.Icon(c, icon).Size(13, 13).TextColor(clr)
						el := components.Text(c, a.tr.T("toolbar.view."+label)).FontSize(12.5).SingleLine()
						if active {
							el.Bold()
						} else {
							el.TextColor(t.TextMuted)
						}
					})
				})
			btn.OnClick(func() { a.setActiveView(p, view) })
		}
		viewButton("log", "log", lucide.GitBranch(), ViewLog)
		viewButton("wc", "working", lucide.SquarePen(), ViewWorkingCopy)
		viewButton("cmp", "compare", lucide.ArrowLeftRight(), ViewCompare)
		viewButton("ops", "ops", lucide.RotateCcwClock(), ViewOperations)
		viewButton("files", "files", lucide.FolderTree(), ViewFiles)
	})
}

func (a *App) renderToolbarBookmarkSwitcher(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	local := p.localBookmarks()
	current := a.tr.T("toolbar.bm_none")
	if p.WorkingCopy != nil && len(p.WorkingCopy.LocalBookmarks) > 0 {
		current = strings.Join(p.WorkingCopy.LocalBookmarks, ", ")
	} else if len(local) > 0 {
		current = local[0].Name
	}

	btn := components.Button(c.Key("toolbar-bm-switcher"), "", components.ButtonGhost).
		Height(28).Padding(0, t.Space(1.5)).Radius(t.Radius).
		Border(1, a.theme.SubtleBorder).Background(t.Background).
		Disabled(p.Loading).
		Tooltip(a.tr.T("toolbar.bm_switch")).
		Children(func() {
			ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
				components.Icon(c, lucide.Bookmark()).Size(13, 13).TextColor(a.theme.Bookmark)
				components.Text(c, a.tr.T("toolbar.bm_prefix")+": "+current).FontSize(12).SingleLine().Ellipsis("…").MaxWidth(160)
				components.Icon(c, lucide.ChevronDown()).Size(11, 11).TextColor(t.TextMuted)
			})
		})
	components.MenuButton(c, btn, func(m *components.Menu) {
		for _, bm := range local {
			if !bm.Present {
				continue
			}
			item := bm
			if m.Item(item.Name).Chosen() {
				a.execBookmarkSwitch(p, item)
			}
		}
		if len(local) > 0 {
			m.Separator()
		}
		if m.Item(a.tr.T("toolbar.bm_manage")).Chosen() {
			target := p.SelectedCommitID
			if target == "" && p.WorkingCopy != nil {
				target = p.WorkingCopy.CommitID
			}
			a.openBookmarkCreateDialog(p, target)
		}
	})
}
