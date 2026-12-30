package uiapp

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/i18n"
	"jjgo/internal/icons"
	"jjgo/internal/theme"
	"jjgo/internal/uikit"
	"jjgo/internal/uikit/command"
)

func (a *App) setCmdPaletteOpen(open bool) {
	sig := ensureSignal(&a.cmdPaletteOpenSig, false)
	a.cmdPaletteOpen = open
	sig.Set(open)
}

func (a *App) openCommandPalette() {
	if a.cmdPaletteState == nil {
		a.cmdPaletteState = command.NewState()
	}
	a.cmdPaletteState.Query.Set("")
	a.cmdPaletteState.Focus()
	a.setCmdPaletteOpen(true)
}

func (a *App) renderCommandPalette() {
	openSig := ensureSignal(&a.cmdPaletteOpenSig, a.cmdPaletteOpen)
	if a.cmdPaletteState == nil {
		a.cmdPaletteState = command.NewState()
	}
	ui.Watch(openSig.Get, func(open, _ bool) { a.cmdPaletteOpen = open })

	items := ui.NewMemoFunc(func() []command.Item {
		if !openSig.Get() {
			return nil
		}
		return a.buildCommandItems(a.activeProjectReactive())
	}, nil)
	title := a.tr.T("palette.title")

	command.CommandDialog(
		openSig,
		a.cmdPaletteState,
		items,
		command.Options{
			SearchLabel: title,
			Placeholder: a.tr.T("palette.placeholder"),
			OnActivate: func(id string) {
				a.setCmdPaletteOpen(false)
				a.executeCommandID(id)
			},
		},
		uikit.DialogOptions{
			Label: title,
		},
	)
}

func (a *App) buildCommandItems(p *ProjectUIState) []command.Item {
	var items []command.Item
	// 1. 视图导航与控制台切换命令。
	items = a.appendPaletteNavItems(items, p)
	// 2. 仓库操作、项目切换与最近打开项目命令。
	items = a.appendPaletteRepoItems(items)
	// 3. Jujutsu 操作与本地书签切换命令（仅在已打开项目时添加）。
	if p != nil {
		items = a.appendPaletteJJItems(items, p)
	}
	// 4. 设置、主题预设与语言切换命令。
	items = a.appendPalettePrefItems(items)
	return items
}

func (a *App) appendPaletteNavItems(items []command.Item, p *ProjectUIState) []command.Item {
	navGroup := a.tr.T("palette.group.nav")
	if p != nil {
		items = append(items,
			command.Item{ID: "view:log", Title: a.tr.T("sc.view_log"), Group: navGroup, Shortcut: shortcuts.alternate + "+1", Icon: icons.GitBranch(), Keywords: []string{"log", "graph", "dag"}},
			command.Item{ID: "view:wc", Title: a.tr.T("sc.view_wc"), Group: navGroup, Shortcut: shortcuts.alternate + "+2", Icon: icons.SquarePen(), Keywords: []string{"working", "copy", "commit", "@"}},
			command.Item{ID: "view:cmp", Title: a.tr.T("sc.view_cmp"), Group: navGroup, Shortcut: shortcuts.alternate + "+3", Icon: icons.ArrowLeftRight(), Keywords: []string{"compare", "diff"}},
			command.Item{ID: "view:ops", Title: a.tr.T("sc.view_ops"), Group: navGroup, Shortcut: shortcuts.alternate + "+4", Icon: icons.RotateCcwClock(), Keywords: []string{"operations", "op", "restore"}},
			command.Item{ID: "view:files", Title: a.tr.T("sc.view_files"), Group: navGroup, Shortcut: shortcuts.alternate + "+5", Icon: icons.FolderTree(), Keywords: []string{"files", "editor", "tree"}},
		)
	}
	return append(items, command.Item{
		ID: "toggle:console", Title: a.tr.T("palette.cmd.console"), Group: navGroup, Icon: icons.Terminal(), Keywords: []string{"console", "log", "terminal"},
	})
}

func (a *App) appendPaletteRepoItems(items []command.Item) []command.Item {
	repoGroup := a.tr.T("palette.group.repo")
	items = append(items,
		command.Item{ID: "repo:open", Title: a.tr.T("toolbar.open_local"), Group: repoGroup, Icon: icons.FolderOpen(), Keywords: []string{"open", "folder", "repo"}},
		command.Item{ID: "repo:github", Title: a.tr.T("gh.launch"), Group: repoGroup, Icon: icons.CloudDownload(), Keywords: []string{"github", "clone", "import"}},
		command.Item{ID: "repo:init", Title: a.tr.T("toolbar.init_repo"), Group: repoGroup, Icon: icons.FolderPlus(), Keywords: []string{"init", "new", "colocate"}},
	)
	for _, id := range a.projectOrder {
		if pr := a.projects[id]; pr != nil && id != a.activeProjectID {
			items = append(items, command.Item{
				ID:       "switch-proj:" + id,
				Title:    a.tr.Tf("palette.cmd.switch_proj", pr.Name),
				Group:    repoGroup,
				Icon:     icons.FolderGit2(),
				Keywords: []string{pr.Name, pr.Path},
			})
		}
	}
	for i, proj := range a.cfg.Projects {
		if i >= 6 {
			break
		}
		if a.projects[proj.ID] != nil {
			continue
		}
		items = append(items, command.Item{
			ID:       "open-recent:" + proj.Path,
			Title:    a.tr.Tf("palette.cmd.open_recent", proj.Name),
			Group:    repoGroup,
			Icon:     icons.FolderGit2(),
			Keywords: []string{proj.Name, proj.Path},
		})
	}
	return items
}

func (a *App) appendPaletteJJItems(items []command.Item, p *ProjectUIState) []command.Item {
	jjGroup := a.tr.T("palette.group.jj")
	bmGroup := a.tr.T("palette.group.bookmarks")
	items = append(items,
		command.Item{ID: "jj:new", Title: a.tr.T("sc.new_change"), Group: jjGroup, Shortcut: shortcuts.primary + "+N", Icon: icons.Plus(), Disabled: p.Loading, Keywords: []string{"new", "change"}},
		command.Item{ID: "jj:fetch", Title: a.tr.T("sc.fetch"), Group: jjGroup, Shortcut: shortcuts.primary + "+T", Icon: icons.CloudDownload(), Disabled: p.Loading, Keywords: []string{"fetch", "remote", "git"}},
		command.Item{ID: "jj:push", Title: a.tr.T("sc.push"), Group: jjGroup, Shortcut: shortcuts.primary + "+Shift+K", Icon: icons.CloudUpload(), Disabled: p.Loading, Keywords: []string{"push", "remote", "git"}},
		command.Item{ID: "jj:push-tags", Title: a.tr.T("refs.tag_push_all"), Group: jjGroup, Icon: icons.Tag(), Disabled: p.Loading || len(p.Remotes) == 0 || len(p.localTags()) == 0, Keywords: []string{"tag", "tags", "push", "sync", "remote"}},
		command.Item{ID: "jj:ws-add", Title: a.tr.T("refs.workspace_create"), Group: jjGroup, Icon: icons.Layers(), Disabled: p.Loading, Keywords: []string{"workspace", "worktree", "add", "create", "new"}},
		command.Item{ID: "jj:undo", Title: a.tr.T("sc.undo"), Group: jjGroup, Shortcut: shortcuts.primary + "+Z", Icon: icons.Undo2(), Disabled: p.Loading, Keywords: []string{"undo"}},
		command.Item{ID: "jj:redo", Title: a.tr.T("sc.redo"), Group: jjGroup, Shortcut: shortcuts.primary + "+Y", Icon: icons.Redo2(), Disabled: p.Loading, Keywords: []string{"redo"}},
		command.Item{ID: "jj:refresh", Title: a.tr.T("sc.refresh"), Group: jjGroup, Shortcut: "F5", Icon: icons.RefreshCw(), Disabled: p.Loading, Keywords: []string{"refresh", "reload"}},
		command.Item{ID: "jj:doctor", Title: a.tr.T("doctor.title"), Group: jjGroup, Icon: icons.ShieldCheck(), Keywords: []string{"doctor", "identity", "remote"}},
		command.Item{ID: "jj:remotes", Title: a.tr.T("remotes.title"), Group: jjGroup, Icon: icons.Link(), Keywords: []string{"remote", "remotes", "url", "origin", "upstream", "git", "link"}},
	)
	for _, bm := range p.localBookmarks() {
		if !bm.Present {
			continue
		}
		items = append(items, command.Item{
			ID:       "bm:" + bm.Name,
			Title:    a.tr.Tf("palette.cmd.switch_bm", bm.Name),
			Group:    bmGroup,
			Icon:     icons.Bookmark(),
			Disabled: p.Loading,
			Keywords: []string{"bookmark", bm.Name},
		})
	}
	return items
}

func (a *App) appendPalettePrefItems(items []command.Item) []command.Item {
	prefGroup := a.tr.T("palette.group.prefs")
	items = append(items,
		command.Item{ID: "settings:appearance", Title: a.tr.T("toolbar.settings"), Group: prefGroup, Shortcut: shortcuts.primary + "+,", Icon: icons.Settings(), Keywords: []string{"settings", "preferences"}},
		command.Item{ID: "settings:fonts", Title: a.tr.Tf("palette.cmd.settings_tab", a.tr.T("settings.tab.fonts")), Group: prefGroup, Icon: icons.Type(), Keywords: []string{"font", "size", "typography"}},
		command.Item{ID: "settings:jujutsu", Title: a.tr.Tf("palette.cmd.settings_tab", a.tr.T("settings.tab.jujutsu")), Group: prefGroup, Icon: icons.GitBranch(), Keywords: []string{"jj", "config", "user.name", "email"}},
		command.Item{ID: "settings:shortcuts", Title: a.tr.Tf("palette.cmd.settings_tab", a.tr.T("settings.tab.shortcuts")), Group: prefGroup, Icon: icons.Keyboard(), Keywords: []string{"shortcuts", "keys"}},
		command.Item{ID: "app:check-update", Title: a.tr.T("settings.update.menu"), Group: prefGroup, Icon: icons.Download(), Keywords: []string{"update", "upgrade", "version", "release", "check"}},
		command.Item{ID: "settings:about", Title: a.tr.Tf("palette.cmd.settings_tab", a.tr.T("settings.tab.about")), Group: prefGroup, Icon: icons.Info(), Keywords: []string{"about", "version", "diagnostics"}},
	)
	for _, pr := range theme.Presets() {
		items = append(items, command.Item{
			ID:       "theme:" + pr.ID,
			Title:    a.tr.Tf("palette.cmd.theme", a.tr.T(pr.LabelKey)),
			Group:    prefGroup,
			Icon:     icons.Palette(),
			Keywords: []string{"theme", pr.ID, a.tr.T(pr.LabelKey)},
		})
	}
	return append(items,
		command.Item{ID: "lang:zh-Hans", Title: a.tr.T("palette.cmd.lang_zh"), Group: prefGroup, Keywords: []string{"chinese", "zh", "language"}},
		command.Item{ID: "lang:en", Title: a.tr.T("palette.cmd.lang_en"), Group: prefGroup, Keywords: []string{"english", "en", "language"}},
	)
}

func (a *App) executeCommandID(id string) {
	p := a.activeProject()
	switch {
	case id == "view:log" && p != nil:
		a.setActiveView(p, ViewLog)
	case id == "view:wc" && p != nil:
		a.setActiveView(p, ViewWorkingCopy)
	case id == "view:cmp" && p != nil:
		a.setActiveView(p, ViewCompare)
	case id == "view:ops" && p != nil:
		a.setActiveView(p, ViewOperations)
	case id == "view:files" && p != nil:
		a.setActiveView(p, ViewFiles)
	case id == "toggle:console":
		a.consoleOpen = !a.consoleOpen
	case id == "repo:open":
		a.promptOpenDirectory()
	case id == "repo:github":
		a.openGitHubImportDialog()
	case id == "repo:init":
		a.initRepoInDirectory()
	case strings.HasPrefix(id, "switch-proj:"):
		a.switchProject(strings.TrimPrefix(id, "switch-proj:"))
	case strings.HasPrefix(id, "open-recent:"):
		a.OpenDirectory(strings.TrimPrefix(id, "open-recent:"))
	case id == "jj:new" && p != nil && !p.Loading:
		a.execNew(p, p.SelectedCommitID)
	case id == "jj:fetch" && p != nil && !p.Loading:
		a.execFetch(p, "", true)
	case id == "jj:push" && p != nil && !p.Loading:
		a.openPushDialog(p, "")
	case id == "jj:push-tags" && p != nil && !p.Loading && len(p.Remotes) > 0 && len(p.localTags()) > 0:
		a.openPushTagDialog(p, "")
	case id == "jj:ws-add" && p != nil && !p.Loading:
		target := p.SelectedCommitID
		if target == "" && p.WorkingCopy != nil {
			target = p.WorkingCopy.CommitID
		}
		label := ""
		if target != "" {
			label = p.revisionLabel(target)
		}
		a.openWorkspaceCreateDialog(p, target, label, "")
	case id == "jj:undo" && p != nil && !p.Loading:
		a.execUndo(p)
	case id == "jj:redo" && p != nil && !p.Loading:
		a.execRedo(p)
	case id == "jj:refresh" && p != nil && !p.Loading:
		a.RefreshProject(p, true)
	case id == "jj:doctor" && p != nil:
		a.openDoctorDialog(p)
	case id == "jj:remotes" && p != nil:
		a.openRemotesDialog(p)
	case strings.HasPrefix(id, "bm:") && p != nil && !p.Loading:
		name := strings.TrimPrefix(id, "bm:")
		for _, bm := range p.localBookmarks() {
			if bm.Name == name && bm.Present {
				a.execBookmarkSwitch(p, bm)
				break
			}
		}
	case id == "settings:appearance":
		a.openSettingsDialog(SettingsTabAppearance)
	case id == "settings:fonts":
		a.openSettingsDialog(SettingsTabFonts)
	case id == "settings:jujutsu":
		a.openSettingsDialog(SettingsTabJujutsu)
	case id == "settings:shortcuts":
		a.openSettingsDialog(SettingsTabShortcuts)
	case id == "app:check-update":
		a.checkForUpdates()
	case id == "settings:about":
		a.openSettingsDialog(SettingsTabAbout)
	case strings.HasPrefix(id, "theme:"):
		tid := strings.TrimPrefix(id, "theme:")
		a.setTheme(tid)
		a.pushToast(uikit.ToastInfo, fmt.Sprintf("%s: %s", a.tr.T("toolbar.theme"), a.tr.T("theme."+tid)))
	case id == "lang:zh-Hans":
		a.setLocale(i18n.LocaleZhHans)
	case id == "lang:en":
		a.setLocale(i18n.LocaleEn)
	}
}
