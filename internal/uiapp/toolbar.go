package uiapp

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/i18n"
	"jjgo/internal/theme"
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
		if addBtn.Clicked() {
			a.promptOpenDirectory()
		}
	})
}

func (a *App) renderToolbar(c *ui.Context) {
	t := c.Theme()
	p := a.activeProject()

	ui.Row(c).Key("main-toolbar").FillWidth().Padding(t.Space(1), t.Space(2)).Gap(t.Space(1)).
		AlignItems(ui.Center).Wrap().Background(t.Surface).Border(1, t.Border).Children(func() {
		openBtn := components.Button(c.Key("btn-open-repo"), "", components.ButtonSecondary).
			Padding(t.Space(1), t.Space(2)).
			Children(func() {
				ui.Row(c).Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
					components.Icon(c, lucide.FolderOpen()).Size(14, 14)
					components.Text(c, a.tr.T("toolbar.open_repo")).SingleLine()
				})
			})
		a.renderGitHubImport(c)
		if openBtn.Clicked() {
			a.promptOpenDirectory()
		}

		if p != nil {
			ui.Row(c.Key("view-switcher")).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
				logVar := components.ButtonGhost
				wcVar := components.ButtonGhost
				cmpVar := components.ButtonGhost
				opsVar := components.ButtonGhost
				filesVar := components.ButtonGhost
				switch p.ActiveView {
				case ViewLog:
					logVar = components.ButtonToolbar
				case ViewWorkingCopy:
					wcVar = components.ButtonToolbar
				case ViewCompare:
					cmpVar = components.ButtonToolbar
				case ViewOperations:
					opsVar = components.ButtonToolbar
				case ViewFiles:
					filesVar = components.ButtonToolbar
				}
				if components.Button(c.Key("view-btn-log"), a.tr.T("toolbar.view.log"), logVar).Padding(t.Space(1), t.Space(2)).Clicked() {
					a.setActiveView(p, ViewLog)
				}
				if components.Button(c.Key("view-btn-wc"), a.tr.T("toolbar.view.working"), wcVar).Padding(t.Space(1), t.Space(2)).Clicked() {
					a.setActiveView(p, ViewWorkingCopy)
				}
				if components.Button(c.Key("view-btn-cmp"), a.tr.T("toolbar.view.compare"), cmpVar).Padding(t.Space(1), t.Space(2)).Clicked() {
					a.setActiveView(p, ViewCompare)
				}
				if components.Button(c.Key("view-btn-ops"), a.tr.T("toolbar.view.ops"), opsVar).Padding(t.Space(1), t.Space(2)).Clicked() {
					a.setActiveView(p, ViewOperations)
				}
				if components.Button(c.Key("view-btn-files"), a.tr.T("toolbar.view.files"), filesVar).Padding(t.Space(1), t.Space(2)).Clicked() {
					a.setActiveView(p, ViewFiles)
				}
			})

			ui.Box(c).Width(1).Height(20).Background(t.Border)

			fetchBtn := components.Button(c.Key("btn-fetch"), "", components.ButtonOutline).
				Padding(t.Space(1), t.Space(2)).
				Disabled(p.Loading).
				Children(func() {
					ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
						components.Icon(c, lucide.CloudDownload()).Size(14, 14)
						components.Text(c, a.tr.T("toolbar.fetch")).SingleLine()
					})
				})
			if fetchBtn.Clicked() {
				a.execFetch(p, "", true)
			}

			newBtn := components.Button(c.Key("btn-new"), "", components.ButtonOutline).
				Padding(t.Space(1), t.Space(2)).
				Disabled(p.Loading).
				Children(func() {
					ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
						components.Icon(c, lucide.Plus()).Size(14, 14)
						components.Text(c, a.tr.T("toolbar.new")).SingleLine()
					})
				})
			if newBtn.Clicked() {
				a.execNew(p, p.SelectedCommitID)
			}

			mergeBtn := components.Button(c.Key("btn-merge"), "", components.ButtonOutline).
				Padding(t.Space(1), t.Space(2)).
				Disabled(p.Loading).
				Children(func() {
					ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
						components.Icon(c, lucide.GitMerge()).Size(14, 14)
						components.Text(c, a.tr.T("toolbar.merge")).SingleLine()
					})
				})
			if mergeBtn.Clicked() {
				a.openMergeDialog(p, "", "")
			}

			pushBtn := components.Button(c.Key("btn-push"), "", components.ButtonOutline).
				Padding(t.Space(1), t.Space(2)).
				Disabled(p.Loading).
				Children(func() {
					ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
						components.Icon(c, lucide.CloudUpload()).Size(14, 14)
						components.Text(c, a.tr.T("toolbar.push")).SingleLine()
					})
				})
			if pushBtn.Clicked() {
				a.openPushDialog(p, "")
			}

			undoBtn := components.Button(c.Key("btn-undo"), "", components.ButtonOutline).
				Padding(t.Space(1), t.Space(2)).
				Disabled(p.Loading).
				Children(func() {
					ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
						components.Icon(c, lucide.Undo2()).Size(14, 14)
						components.Text(c, a.tr.T("toolbar.undo")).SingleLine()
					})
				})
			if undoBtn.Clicked() {
				a.execUndo(p)
			}

			redoBtn := components.Button(c.Key("btn-redo"), "", components.ButtonOutline).
				Padding(t.Space(1), t.Space(2)).
				Disabled(p.Loading).
				Children(func() {
					ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
						components.Icon(c, lucide.Redo2()).Size(14, 14)
						components.Text(c, a.tr.T("toolbar.redo")).SingleLine()
					})
				})
			if redoBtn.Clicked() {
				a.execRedo(p)
			}

			refreshBtn := components.Button(c.Key("btn-refresh"), "", components.ButtonOutline).
				Padding(t.Space(1), t.Space(2)).
				Disabled(p.Loading).
				Children(func() {
					ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
						components.Icon(c, lucide.RefreshCw()).Size(14, 14)
						components.Text(c, a.tr.T("toolbar.refresh")).SingleLine()
					})
				})
			if refreshBtn.Clicked() {
				a.RefreshProject(p, true)
			}
		}

		ui.Spacer(c)

		if p != nil {
			a.renderBookmarkSwitcherButton(c, p, "toolbar")
		}

		// Theme menu selector supporting all 6 presets.
		themeIcon := lucide.Palette()
		switch a.cfg.ThemeID {
		case theme.ThemeSystem:
			themeIcon = lucide.Monitor()
		case theme.ThemeJetBrainsDark:
			themeIcon = lucide.Moon()
		case theme.ThemeJetBrainsLight:
			themeIcon = lucide.Sun()
		}
		themeLabel := a.tr.T("theme." + a.cfg.ThemeID)
		themeBtn := components.Button(c.Key("btn-theme"), "", components.ButtonGhost).
			Padding(t.Space(1), t.Space(2)).
			Children(func() {
				ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
					components.Icon(c, themeIcon).Size(14, 14)
					components.Text(c, themeLabel).SingleLine()
					components.Icon(c, lucide.ChevronDown()).Size(12, 12).TextColor(t.TextMuted)
				})
			})
		components.MenuButton(c, themeBtn, func(m *components.Menu) {
			for _, preset := range theme.Presets() {
				checked := preset.ID == a.cfg.ThemeID
				if m.Item(a.tr.T(preset.LabelKey)).Checked(checked).Chosen() {
					a.setTheme(preset.ID)
				}
			}
		})

		// Language toggle button (zh-Hans <-> en)
		langTarget := i18n.LocaleZhHans
		langText := a.tr.T("lang.en")
		if a.tr.Locale() == i18n.LocaleZhHans {
			langTarget = i18n.LocaleEn
			langText = a.tr.T("lang.zh-Hans")
		}
		langBtn := components.Button(c.Key("btn-lang"), "", components.ButtonGhost).
			Padding(t.Space(1), t.Space(2)).
			Children(func() {
				ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
					components.Icon(c, lucide.Languages()).Size(14, 14)
					components.Text(c, langText).SingleLine()
				})
			})
		if langBtn.Clicked() {
			a.setLocale(langTarget)
		}

		settingsBtn := components.Button(c.Key("btn-settings"), "", components.ButtonGhost).
			Padding(t.Space(1), t.Space(2)).
			Label(a.tr.T("toolbar.settings")).
			Children(func() {
				components.Icon(c, lucide.Settings()).Size(14, 14)
			})
		if settingsBtn.Clicked() {
			a.openSettingsDialog()
		}
	})
}
