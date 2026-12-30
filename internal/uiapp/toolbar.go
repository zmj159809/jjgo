package uiapp

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/icons"
	"jjgo/internal/uikit"
)

func (a *App) renderAppLogo(size float32) {
	if a.appIcon != nil {
		ui.Image(func() ui.ImageSource { return a.appIcon }).Style(s.Width(size), s.Height(size), s.Radius(size*0.22), s.Overflow(s.Clip))
		return
	}
	uikit.Icon(icons.GitBranch()).Style(s.Width(size), s.Height(size), s.TextColor(s.Palette.Accent))
}

func (a *App) renderStandaloneHeader() {
	c := ui.Current()
	ui.Column().Key("standalone-header-wrap").Style(
		s.Width(s.Fill),
		s.Dynamic(func() s.Attr {
			if !a.glassChrome() {
				return s.Background(a.currentTheme().HeaderBg)
			}
			return s.Background(s.Transparent)
		}),
	).Children(func() {
		ui.Row().Key("standalone-header").Style(
			s.Width(s.Fill),
			s.Height(42),
			s.Padding(4, 10, 4, 8),
			s.Gap(func() float32 { return c.Theme().Space(1) }),
			s.Align(s.Center),
		).Children(func() {
			ui.Row().Key("header-leading").Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
				a.ViewHeaderLeading()
			})
			ui.Row().Key("header-actions").Style(s.NoShrink(true), s.Gap(4), s.Align(s.Center)).Children(func() {
				a.ViewHeaderActions()
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(func() s.Color { return a.currentTheme().PanelDivider }))
	})
}

// ViewHeaderLeading 渲染 Windows 左上角应用图标、菜单、设置按钮及一体化项目标签页。
func (a *App) ViewHeaderLeading() {
	c := ui.Current()
	ui.Row().Key("header-brand-and-tabs").Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Gap(func() float32 { return c.Theme().Space(1) }),
		s.Align(s.Center),
	).Children(func() {
		// 左上角 Windows 应用图标与菜单
		appBtn := uikit.Button("", uikit.ButtonGhost).Key("app-menu-btn").
			Label(a.tr.T("app.menu")).
			Tooltip(a.tr.T("app.menu")).
			Style(
				s.Height(30),
				s.Radius(pillRadius),
				s.Dynamic(func() s.Attr {
					return s.Padding(0, c.Theme().Space(1.5))
				}),
			).
			Children(func() {
				ui.Row().Style(s.Gap(func() float32 { return c.Theme().Space(1.25) }), s.Align(s.Center)).Children(func() {
					a.renderAppLogo(18)
					uikit.Text("jjgo").Style(s.FontWeight(s.Bold), s.FontSize(13), s.SingleLine(true))
					uikit.Icon(icons.ChevronDown()).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
				})
			})
		uikit.MenuButton(appBtn, func(m *uikit.Menu) {
			m.Item(a.tr.T("toolbar.open_local")).OnClick(func() {
				a.promptOpenDirectory()
			})
			m.Item(a.tr.T("gh.launch")).OnClick(func() {
				a.importUI.open = true
			})
			m.Item(a.tr.T("toolbar.init_repo")).OnClick(func() {
				a.initRepoInDirectory()
			})
			a.renderRecentReposMenuSection(m)
			m.Separator()
			m.Item(a.tr.T("toolbar.settings") + "  (" + shortcuts.primary + "+,)").OnClick(func() {
				a.openSettingsDialog(SettingsTabAppearance)
			})
			m.Item(a.tr.T("toolbar.commands") + "  (" + shortcuts.primary + "+Shift+A)").OnClick(func() {
				a.openCommandPalette()
			})
			m.Item(a.tr.T("settings.tab.shortcuts")).OnClick(func() {
				a.openSettingsDialog(SettingsTabShortcuts)
			})
			m.Separator()
			updateLabel := a.tr.T("settings.update.menu")
			if a.updateStatus.AvailableVersion != "" {
				updateLabel = a.tr.Tf("settings.update.menu_available", a.updateStatus.AvailableVersion)
			}
			m.Item(updateLabel).OnClick(func() {
				a.checkForUpdates()
			})
			m.Item(a.tr.T("settings.tab.about")).OnClick(func() {
				a.openSettingsDialog(SettingsTabAbout)
			})
			if a.onExit != nil {
				m.Separator()
				m.Item(a.tr.T("toolbar.exit")).OnClick(func() {
					a.onExit()
				})
			}
		})

		// 左上角直达偏好设置按钮（保留 key "btn-settings" 与标签 "Settings"）
		a.toolbarIcon("settings", icons.Settings(), false, func() {
			a.openSettingsDialog(SettingsTabAppearance)
		})

		ui.Box().Style(s.Width(1), s.Height(18), s.Background(func() s.Color { return a.currentTheme().PanelDivider }))

		// 一体化 Windows Terminal 风格项目标签页
		a.renderProjectTabsInline()
	})
}

// ViewHeaderActions 渲染右上角标题栏控件（位于 Windows 窗口控制按钮之前）。
func (a *App) ViewHeaderActions() {
	c := ui.Current()
	termDisabled := func() bool {
		active := a.activeProjectReactive()
		return active == nil || strings.TrimSpace(active.Path) == ""
	}
	termKey := func() glassPanelKey {
		cur := a.currentTheme()
		return glassPanelKey{mode: a.frameBackdrop(), dark: cur.Dark, clarity: cur.GlassClarity}
	}
	ui.DynamicOn(func() struct {
		glass    glassPanelKey
		disabled bool
	} {
		return struct {
			glass    glassPanelKey
			disabled bool
		}{glass: termKey(), disabled: termDisabled()}
	}, func(st struct {
		glass    glassPanelKey
		disabled bool
	}) {
		termBtn := uikit.Button("", uikit.ButtonGhost).Key("header-open-terminal").
			Label(a.tr.T("toolbar.open_terminal")).
			Tooltip(a.tr.T("toolbar.open_terminal")).
			Disabled(st.disabled).
			Style(s.Width(28), s.Height(28), s.Padding(0), s.Align(s.Center), s.Justify(s.Center))
		a.styleCapsule(termBtn, pillRadius, s.Palette.Surface, !st.disabled).Children(func() {
			uikit.Icon(icons.Terminal()).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
		}).OnClick(func() {
			a.openRepoTerminal(a.activeProject())
		})
	})

	ui.DynamicOn(termKey, func(_ glassPanelKey) {
		cmdBtn := uikit.Button("", uikit.ButtonGhost).Key("header-cmd-palette").
			Label(a.tr.T("toolbar.commands")).
			Tooltip(a.tr.T("toolbar.commands") + " (" + shortcuts.primary + "+Shift+A)").
			Style(
				s.Height(28),
				s.Dynamic(func() s.Attr {
					return s.Padding(0, c.Theme().Space(1.75))
				}),
			)
		a.styleCapsule(cmdBtn, pillRadius, s.Palette.Surface, true).Children(func() {
			ui.Row().Style(s.Gap(func() float32 { return c.Theme().Space(1.25) }), s.Align(s.Center)).Children(func() {
				uikit.Icon(icons.Search()).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
				ui.Show(func() bool {
					bar := c.TitleBar().Get()
					return c.Size().Get().Width-bar.Left-bar.Right >= 960
				}, func() {
					uikit.Text(a.tr.T("toolbar.commands")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					uikit.Text(shortcuts.primary + "+Shift+A").Style(
						s.Font(func() string { return a.currentTheme().MonoFont.Family }),
						s.FontSize(10.5),
						s.TextColor(s.Palette.TextMuted),
						s.SingleLine(true),
					)
				})
			})
		}).OnClick(func() {
			a.openCommandPalette()
		})
	})
}

func (a *App) renderProjectTabsInline() {
	c := ui.Current()
	ui.Row().Key("project-tab-bar").Style(
		s.Grow(1),
		s.MinWidth(0),
		s.Height(s.Fill),
		s.Gap(func() float32 { return c.Theme().Space(0.75) }),
		s.Align(s.Center),
		s.Overflow(s.Clip),
	).Children(func() {
		ui.For(a.projectOrderSig, func(id string) string { return id }, func(id string) {
			p := a.projects[id]
			if p == nil {
				return
			}
			isActive := func() bool { return a.activeProjectIDSig.Get() == id }
			ui.Row().Key("proj-tab-"+p.ID).Style(
				s.Height(30),
				s.MinWidth(0),
				s.Shrink(1),
				s.MaxWidth(220),
				s.Align(s.Center),
				s.Radius(pillRadius),
				s.Overflow(s.Clip),
				s.BorderWidth(1),
				s.Dynamic(func() s.Attr {
					t := c.Theme()
					cur := a.currentTheme()
					bg := s.Transparent
					border := s.Transparent
					if isActive() {
						bg = t.Surface
						if a.glassChrome() {
							bg = t.Surface.Alpha(0.88)
						}
						border = cur.SubtleBorder
					}
					return s.Of(
						s.Padding(0, t.Space(1.25), 0, t.Space(1.5)),
						s.Gap(t.Space(1)),
						s.Background(bg),
						s.BorderColor(border),
					)
				}),
			).Children(func() {
				uikit.Button("", uikit.ButtonGhost).Key("proj-tab-btn-"+p.ID).Style(
					s.MinWidth(0),
					s.Shrink(1),
					s.Overflow(s.Clip),
					s.Dynamic(func() s.Attr {
						t := c.Theme()
						return s.Padding(t.Space(0.25), t.Space(0.75))
					}),
				).Children(func() {
					ui.Row().Style(
						s.MinWidth(0),
						s.Gap(func() float32 { return c.Theme().Space(1) }),
						s.Align(s.Center),
						s.Overflow(s.Clip),
					).Children(func() {
						uikit.Icon(icons.FolderGit2()).Style(
							s.Width(13),
							s.Height(13),
							s.NoShrink(true),
							s.TextColor(func() s.Color {
								if isActive() {
									return a.currentTheme().SelectedAccent
								}
								return c.Theme().TextMuted
							}),
						)
						uikit.Text(p.Name).Style(
							s.FontSize(12.5),
							s.SingleLine(true),
							s.Ellipsis("…"),
							s.MinWidth(0),
							s.Dynamic(func() s.Attr {
								if isActive() {
									return s.Of(s.TextColor(s.Palette.Text), s.FontWeight(s.Bold))
								}
								return s.Of(s.TextColor(s.Palette.TextMuted), s.FontWeight(s.Regular))
							}),
						)
						if conflicts := p.conflictCount(); conflicts > 0 {
							uikit.Badge(fmt.Sprintf("%d", conflicts), uikit.BadgeOptions{
								Tone: uikit.BadgeDanger,
							}).Key("tab-conflict-"+p.ID).Style(s.NoShrink(true))
						}
					})
				}).OnClick(func() {
					a.switchProject(p.ID)
				})

				uikit.Button("", uikit.ButtonGhost).Key("proj-tab-close-"+p.ID).
					Label(a.tr.T("toolbar.tab_close") + " " + p.Name).
					Style(s.Width(20), s.Height(20), s.NoShrink(true), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.Radius(10)).
					Children(func() {
						uikit.Icon(icons.X()).Style(s.Width(11), s.Height(11), s.TextColor(s.Palette.TextMuted))
					}).OnClick(func() {
					a.closeProject(p.ID)
				})
			})
		})

		addBtn := uikit.Button("", uikit.ButtonGhost).Key("proj-tab-add").
			Label(a.tr.T("toolbar.tab_add")).
			Tooltip(a.tr.T("toolbar.tab_add")).
			Style(s.Width(28), s.Height(28), s.NoShrink(true), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.Radius(pillRadius)).
			Children(func() {
				uikit.Icon(icons.Plus()).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
			})
		uikit.MenuButton(addBtn, func(m *uikit.Menu) {
			m.Item(a.tr.T("toolbar.open_local")).OnClick(func() {
				a.promptOpenDirectory()
			})
			m.Item(a.tr.T("gh.launch")).OnClick(func() {
				a.importUI.open = true
			})
			m.Item(a.tr.T("toolbar.init_repo")).OnClick(func() {
				a.initRepoInDirectory()
			})
			a.renderRecentReposMenuSection(m)
		})
	})
}

func (a *App) renderRecentReposMenuSection(m *uikit.Menu) {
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
	m.Group(a.tr.T("welcome.recent"), func(m *uikit.Menu) {
		for _, item := range recents {
			path := item.path
			m.Item(item.label).OnClick(func() {
				a.OpenDirectory(path)
			})
		}
	})
}

func (a *App) renderToolbar(p *ProjectUIState, compact func() bool) {
	c := ui.Current()
	if p == nil {
		return
	}
	ui.Column().Key("main-toolbar").Style(s.Position(s.Absolute), s.Top(6), s.Left(10), s.Right(10), s.Gap(6)).PassThrough(true).Children(func() {
		ui.Row().Key("toolbar-main-row").Style(
			s.Width(s.Fill),
			s.Height(36),
			s.Align(s.Center),
			s.Gap(func() float32 { return c.Theme().Space(2) }),
		).PassThrough(true).Children(func() {
			ui.Row().Key("toolbar-left").Style(s.Basis(0), s.Grow(1), s.Align(s.Center)).PassThrough(true).Children(func() {
				a.renderToolbarActions(p)
			})
			ui.Show(func() bool { return !compact() }, func() {
				a.renderToolbarViews(p)
			})
			ui.Row().Key("toolbar-right").Style(
				s.Basis(0),
				s.Grow(1),
				s.Justify(s.End),
				s.Gap(func() float32 { return c.Theme().Space(1.5) }),
				s.Align(s.Center),
			).PassThrough(true).Children(func() {
				a.renderDoctor(p)
			})
		})
		ui.Show(compact, func() {
			ui.Row().Key("toolbar-compact-nav").Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center)).PassThrough(true).Children(func() {
				a.renderToolbarViews(p)
			})
		})
	})
}

func (a *App) renderToolbarActions(p *ProjectUIState) {
	repoBtns := func() {
		a.toolbarIcon("new", icons.Plus(), p.Loading, func() { a.execNew(p, p.SelectedCommitID) })
		a.toolbarIcon("fetch", icons.CloudDownload(), p.Loading, func() { a.execFetch(p, "", true) })
		a.toolbarIcon("push", icons.CloudUpload(), p.Loading, func() { a.openPushDialog(p, "") })
		a.toolbarIcon("remotes", icons.Link(), false, func() { a.openRemotesDialog(p) })
		a.toolbarIcon("pulls", icons.GitPullRequest(), false, func() { a.openGitHubPullDialog(p) })
	}
	historyBtns := func() {
		a.toolbarIcon("undo", icons.Undo2(), p.Loading, func() { a.execUndo(p) })
		a.toolbarIcon("redo", icons.Redo2(), p.Loading, func() { a.execRedo(p) })
		a.toolbarIcon("refresh", icons.RefreshCw(), p.Loading, func() { a.RefreshProject(p, true) })
	}
	type toolbarGlassKey struct {
		controls bool
		backdrop bool
		dark     bool
		clarity  float32
	}
	ui.DynamicOn(func() toolbarGlassKey {
		cur := a.currentTheme()
		return toolbarGlassKey{
			controls: a.glassControls(),
			backdrop: a.UsesWindowBackdrop(),
			dark:     cur.Dark,
			clarity:  cur.GlassClarity,
		}
	}, func(k toolbarGlassKey) {
		if k.controls {
			g := glass.NewGroup(glass.Group{
				Radius:  barRadius,
				Merge:   20,
				Tint:    a.glassTint(k.backdrop),
				Clarity: k.clarity,
			})
			g.Key("toolbar-actions")
			g.Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				g.Pane(ui.Row().Key("toolbar-actions-repo").Style(s.Height(34), s.Padding(0, 6), s.Gap(2), s.Align(s.Center))).Children(repoBtns)
				g.Pane(ui.Row().Key("toolbar-actions-history").Style(s.Height(34), s.Padding(0, 6), s.Gap(2), s.Align(s.Center))).Children(historyBtns)
			})
			return
		}
		ui.Row().Key("toolbar-actions").Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			a.styleCapsule(ui.Row().Key("toolbar-actions-repo").Style(s.Height(34), s.Padding(0, 6), s.Gap(2), s.Align(s.Center)), barRadius, s.Palette.Surface, false).Children(repoBtns)
			a.styleCapsule(ui.Row().Key("toolbar-actions-history").Style(s.Height(34), s.Padding(0, 6), s.Gap(2), s.Align(s.Center)), barRadius, s.Palette.Surface, false).Children(historyBtns)
		})
	})
}

func (a *App) renderToolbarViews(p *ProjectUIState) {
	ui.DynamicOn(func() glassPanelKey {
		cur := a.currentTheme()
		return glassPanelKey{mode: a.frameBackdrop(), dark: cur.Dark, clarity: cur.GlassClarity}
	}, func(_ glassPanelKey) {
		row := ui.Row().Key("view-switcher").Style(s.Height(34), s.Padding(3, 4), s.Gap(2), s.Align(s.Center), s.NoShrink(true))
		a.styleCapsule(row, barRadius, s.Palette.Surface, false).Children(func() {
			a.renderToolbarViewButtons(p)
		})
	})
}

func (a *App) toolbarIcon(name string, icon *ui.SVG, disabled bool, action func()) {
	label := a.tr.T("toolbar." + name)
	tooltip := label
	if name == "settings" {
		tooltip += " (" + shortcuts.primary + "+,)"
	}
	uikit.Button("", uikit.ButtonGhost).Key("btn-"+name).
		Disabled(disabled).
		Label(label).
		Tooltip(tooltip).
		Style(s.Width(28), s.Height(28), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.Radius(pillRadius)).
		Children(func() { uikit.Icon(icon).Style(s.Width(15), s.Height(15)) }).
		OnClick(action)
}

func (a *App) renderToolbarViewButtons(p *ProjectUIState) {
	c := ui.Current()
	viewButton := func(key, label string, icon *ui.SVG, view ViewKind) {
		isActive := func() bool {
			return p.activeViewValue() == view
		}
		ui.DynamicOn(isActive, func(active bool) {
			variant := uikit.ButtonGhost
			if active {
				variant = uikit.ButtonToolbar
			}
			btn := uikit.Button("", variant).Key("view-btn-"+key).
				Label(a.tr.T("toolbar.view." + label)).
				Style(
					s.Height(28),
					s.Radius(pillRadius),
					s.Dynamic(func() s.Attr {
						return s.Padding(0, c.Theme().Space(1.75))
					}),
				)
			btn.Children(func() {
				ui.Row().Style(s.Gap(func() float32 { return c.Theme().Space(1) }), s.Align(s.Center)).Children(func() {
					clr := s.Palette.TextMuted
					if active {
						clr = s.Palette.Accent
					}
					uikit.Icon(icon).Style(s.Width(13), s.Height(13), s.TextColor(clr))
					attrs := []s.Attr{s.FontSize(12.5), s.SingleLine(true)}
					if active {
						attrs = append(attrs, s.FontWeight(s.Bold))
					} else {
						attrs = append(attrs, s.TextColor(s.Palette.TextMuted))
					}
					uikit.Text(a.tr.T("toolbar.view." + label)).Style(attrs...)
				})
			})
			btn.OnClick(func() { a.setActiveView(p, view) })
		})
	}
	viewButton("log", "log", icons.GitBranch(), ViewLog)
	viewButton("wc", "working", icons.SquarePen(), ViewWorkingCopy)
	viewButton("cmp", "compare", icons.ArrowLeftRight(), ViewCompare)
	viewButton("ops", "ops", icons.RotateCcwClock(), ViewOperations)
	viewButton("files", "files", icons.FolderTree(), ViewFiles)
}
