package uiapp

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/components/command"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/i18n"
	"jjgo/internal/theme"
)

func (a *App) openCommandPalette() {
	a.cmdPaletteOpen = true
	a.cmdPaletteState.Query = ""
	a.cmdPaletteState.Focus()
}

func (a *App) renderCommandPalette(c *ui.Context) {
	var items []command.Item
	if a.cmdPaletteOpen {
		items = a.buildCommandItems(a.activeProject())
	}
	title := a.tr.T("palette.title")

	command.CommandDialog(
		c.Key("global-command-palette"),
		&a.cmdPaletteOpen,
		&a.cmdPaletteState,
		items,
		command.Options{
			SearchLabel: title,
			Placeholder: a.tr.T("palette.placeholder"),
			OnActivate: func(id string) {
				a.cmdPaletteOpen = false
				a.executeCommandID(id)
			},
		},
		components.DialogOptions{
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
			command.Item{ID: "view:log", Title: a.tr.T("sc.view_log"), Group: navGroup, Shortcut: shortcuts.alternate + "+1", Icon: lucide.GitBranch(), Keywords: []string{"log", "graph", "dag"}},
			command.Item{ID: "view:wc", Title: a.tr.T("sc.view_wc"), Group: navGroup, Shortcut: shortcuts.alternate + "+2", Icon: lucide.SquarePen(), Keywords: []string{"working", "copy", "commit", "@"}},
			command.Item{ID: "view:cmp", Title: a.tr.T("sc.view_cmp"), Group: navGroup, Shortcut: shortcuts.alternate + "+3", Icon: lucide.ArrowLeftRight(), Keywords: []string{"compare", "diff"}},
			command.Item{ID: "view:ops", Title: a.tr.T("sc.view_ops"), Group: navGroup, Shortcut: shortcuts.alternate + "+4", Icon: lucide.RotateCcwClock(), Keywords: []string{"operations", "op", "restore"}},
			command.Item{ID: "view:files", Title: a.tr.T("sc.view_files"), Group: navGroup, Shortcut: shortcuts.alternate + "+5", Icon: lucide.FolderTree(), Keywords: []string{"files", "editor", "tree"}},
		)
	}
	return append(items, command.Item{
		ID: "toggle:console", Title: a.tr.T("palette.cmd.console"), Group: navGroup, Icon: lucide.Terminal(), Keywords: []string{"console", "log", "terminal"},
	})
}

func (a *App) appendPaletteRepoItems(items []command.Item) []command.Item {
	repoGroup := a.tr.T("palette.group.repo")
	items = append(items,
		command.Item{ID: "repo:open", Title: a.tr.T("toolbar.open_local"), Group: repoGroup, Icon: lucide.FolderOpen(), Keywords: []string{"open", "folder", "repo"}},
		command.Item{ID: "repo:github", Title: a.tr.T("gh.launch"), Group: repoGroup, Icon: lucide.CloudDownload(), Keywords: []string{"github", "clone", "import"}},
		command.Item{ID: "repo:init", Title: a.tr.T("toolbar.init_repo"), Group: repoGroup, Icon: lucide.FolderPlus(), Keywords: []string{"init", "new", "colocate"}},
	)
	for _, id := range a.projectOrder {
		if pr := a.projects[id]; pr != nil && id != a.activeProjectID {
			items = append(items, command.Item{
				ID:       "switch-proj:" + id,
				Title:    a.tr.Tf("palette.cmd.switch_proj", pr.Name),
				Group:    repoGroup,
				Icon:     lucide.FolderGit2(),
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
			Icon:     lucide.FolderGit2(),
			Keywords: []string{proj.Name, proj.Path},
		})
	}
	return items
}

func (a *App) appendPaletteJJItems(items []command.Item, p *ProjectUIState) []command.Item {
	jjGroup := a.tr.T("palette.group.jj")
	bmGroup := a.tr.T("palette.group.bookmarks")
	items = append(items,
		command.Item{ID: "jj:new", Title: a.tr.T("sc.new_change"), Group: jjGroup, Shortcut: shortcuts.primary + "+N", Icon: lucide.Plus(), Disabled: p.Loading, Keywords: []string{"new", "change"}},
		command.Item{ID: "jj:fetch", Title: a.tr.T("sc.fetch"), Group: jjGroup, Shortcut: shortcuts.primary + "+T", Icon: lucide.CloudDownload(), Disabled: p.Loading, Keywords: []string{"fetch", "remote", "git"}},
		command.Item{ID: "jj:push", Title: a.tr.T("sc.push"), Group: jjGroup, Shortcut: shortcuts.primary + "+Shift+K", Icon: lucide.CloudUpload(), Disabled: p.Loading, Keywords: []string{"push", "remote", "git"}},
		command.Item{ID: "jj:push-tags", Title: a.tr.T("refs.tag_push_all"), Group: jjGroup, Icon: lucide.Tag(), Disabled: p.Loading || len(p.Remotes) == 0 || len(p.localTags()) == 0, Keywords: []string{"tag", "tags", "push", "sync", "remote"}},
		command.Item{ID: "jj:ws-add", Title: a.tr.T("refs.workspace_create"), Group: jjGroup, Icon: lucide.Layers(), Disabled: p.Loading, Keywords: []string{"workspace", "worktree", "add", "create", "new"}},
		command.Item{ID: "jj:undo", Title: a.tr.T("sc.undo"), Group: jjGroup, Shortcut: shortcuts.primary + "+Z", Icon: lucide.Undo2(), Disabled: p.Loading, Keywords: []string{"undo"}},
		command.Item{ID: "jj:redo", Title: a.tr.T("sc.redo"), Group: jjGroup, Shortcut: shortcuts.primary + "+Y", Icon: lucide.Redo2(), Disabled: p.Loading, Keywords: []string{"redo"}},
		command.Item{ID: "jj:refresh", Title: a.tr.T("sc.refresh"), Group: jjGroup, Shortcut: "F5", Icon: lucide.RefreshCw(), Disabled: p.Loading, Keywords: []string{"refresh", "reload"}},
		command.Item{ID: "jj:doctor", Title: a.tr.T("doctor.title"), Group: jjGroup, Icon: lucide.ShieldCheck(), Keywords: []string{"doctor", "identity", "remote"}},
		command.Item{ID: "jj:remotes", Title: a.tr.T("remotes.title"), Group: jjGroup, Icon: lucide.Link(), Keywords: []string{"remote", "remotes", "url", "origin", "upstream", "git", "link"}},
	)
	for _, bm := range p.localBookmarks() {
		if !bm.Present {
			continue
		}
		items = append(items, command.Item{
			ID:       "bm:" + bm.Name,
			Title:    a.tr.Tf("palette.cmd.switch_bm", bm.Name),
			Group:    bmGroup,
			Icon:     lucide.Bookmark(),
			Disabled: p.Loading,
			Keywords: []string{"bookmark", bm.Name},
		})
	}
	return items
}

func (a *App) appendPalettePrefItems(items []command.Item) []command.Item {
	prefGroup := a.tr.T("palette.group.prefs")
	items = append(items,
		command.Item{ID: "settings:appearance", Title: a.tr.T("toolbar.settings"), Group: prefGroup, Shortcut: shortcuts.primary + "+,", Icon: lucide.Settings(), Keywords: []string{"settings", "preferences"}},
		command.Item{ID: "settings:fonts", Title: a.tr.Tf("palette.cmd.settings_tab", a.tr.T("settings.tab.fonts")), Group: prefGroup, Icon: lucide.Type(), Keywords: []string{"font", "size", "typography"}},
		command.Item{ID: "settings:jujutsu", Title: a.tr.Tf("palette.cmd.settings_tab", a.tr.T("settings.tab.jujutsu")), Group: prefGroup, Icon: lucide.GitBranch(), Keywords: []string{"jj", "config", "user.name", "email"}},
		command.Item{ID: "settings:shortcuts", Title: a.tr.Tf("palette.cmd.settings_tab", a.tr.T("settings.tab.shortcuts")), Group: prefGroup, Icon: lucide.Keyboard(), Keywords: []string{"shortcuts", "keys"}},
		command.Item{ID: "app:check-update", Title: a.tr.T("settings.update.menu"), Group: prefGroup, Icon: lucide.Download(), Keywords: []string{"update", "upgrade", "version", "release", "check"}},
		command.Item{ID: "settings:about", Title: a.tr.Tf("palette.cmd.settings_tab", a.tr.T("settings.tab.about")), Group: prefGroup, Icon: lucide.Info(), Keywords: []string{"about", "version", "diagnostics"}},
	)
	for _, pr := range theme.Presets() {
		items = append(items, command.Item{
			ID:       "theme:" + pr.ID,
			Title:    a.tr.Tf("palette.cmd.theme", a.tr.T(pr.LabelKey)),
			Group:    prefGroup,
			Icon:     lucide.Palette(),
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
		a.importUI.open = true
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
		p.DoctorUI.Open = true
		a.checkDoctor(p)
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
		a.pushToast(components.ToastInfo, fmt.Sprintf("%s: %s", a.tr.T("toolbar.theme"), a.tr.T("theme."+tid)))
	case id == "lang:zh-Hans":
		a.setLocale(i18n.LocaleZhHans)
	case id == "lang:en":
		a.setLocale(i18n.LocaleEn)
	}
}
