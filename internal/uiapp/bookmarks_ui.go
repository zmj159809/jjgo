package uiapp

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/uikit"
)

type refsSidebarCacheKey struct {
	opID    string
	hideGit bool
	query   string
	wsLen   int
	bmLen   int
	tagLen  int
	digest  uint64
}

type refsSidebarCache struct {
	valid      bool
	key        refsSidebarCacheKey
	workspaces []jj.Workspace
	local      []jj.Bookmark
	localTree  *bookmarkTree
	remote     []jj.Bookmark
	remoteTree *bookmarkTree
	tags       []mergedTag
}

func mixFNV(h uint64, s string) uint64 {
	const prime = 1099511628211
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= prime
	}
	h ^= 0xff
	h *= prime
	return h
}

func mixFNVBool(h uint64, b bool) uint64 {
	const prime = 1099511628211
	if b {
		h ^= 1
	}
	return h * prime
}

func refsDigest(p *ProjectUIState) uint64 {
	h := uint64(14695981039346656037)
	for _, ws := range p.Workspaces {
		h = mixFNV(h, ws.Name)
		h = mixFNV(h, ws.TargetCommitID)
		h = mixFNV(h, ws.TargetChangeID)
		h = mixFNV(h, ws.TargetDescription)
		h = mixFNVBool(h, ws.Current)
	}
	for _, bm := range p.Bookmarks {
		h = mixFNV(h, bm.Name)
		h = mixFNV(h, bm.Remote)
		h = mixFNV(h, bm.TargetCommitID)
		h = mixFNVBool(h, bm.Present)
		h = mixFNVBool(h, bm.Conflict)
		h = mixFNVBool(h, bm.Tracked)
		h = mixFNVBool(h, bm.Synced)
	}
	for _, tg := range p.Tags {
		h = mixFNV(h, tg.Name)
		h = mixFNV(h, tg.Remote)
		h = mixFNV(h, tg.TargetCommitID)
		h = mixFNVBool(h, tg.Present)
		h = mixFNVBool(h, tg.Conflict)
	}
	return h
}

func (a *App) cachedRefsSidebar(p *ProjectUIState, query string) *refsSidebarCache {
	key := refsSidebarCacheKey{
		opID:    p.OpID,
		hideGit: a.cfg.HideGitTrackingRefs,
		query:   query,
		wsLen:   len(p.Workspaces),
		bmLen:   len(p.Bookmarks),
		tagLen:  len(p.Tags),
		digest:  refsDigest(p),
	}
	if p.refsCache.valid && p.refsCache.key == key {
		return &p.refsCache
	}
	local := filterBookmarks(p.localBookmarks(), query)
	remote := filterBookmarks(p.visibleRemoteBookmarks(a.cfg.HideGitTrackingRefs), query)
	p.refsCache = refsSidebarCache{
		valid:      true,
		key:        key,
		workspaces: filterWorkspaces(p.Workspaces, query),
		local:      local,
		localTree:  buildBookmarkTree(local),
		remote:     remote,
		remoteTree: buildBookmarkTree(remote),
		tags:       filterMergedTags(mergeTags(p.visibleTags(a.cfg.HideGitTrackingRefs)), query),
	}
	return &p.refsCache
}

func (a *App) renderRefsSidebar(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	sidebar := ui.Column().Key("refs-sidebar").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.BorderWidth(1), style.BorderColor(a.theme.SubtleBorder), style.Radius(panelRadius), style.Overflow(style.Clip))
	a.applyGlassPanel(sidebar, a.theme.SidebarBg)
	sidebar.Children(func() {
		// 1. 渲染顶部搜索框与新建书签按钮。
		a.renderRefsSearchBar(p)
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.Palette.Border))

		// 2. 获取缓存后的引用集合，依次渲染工作区、本地/远端书签与标签分组。
		query := strings.ToLower(strings.TrimSpace(p.RefsSearch))
		refs := a.cachedRefsSidebar(p, query)
		// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Padding(t.Space(1.5)), style.Gap(t.Space(1.5))).Children(func() {
			a.renderRefsWorkspacesSection(p, refs.workspaces)
			a.renderRefsBookmarksSection(p, refs, query != "")
			a.renderRefsTagsSection(p, refs.tags)
		})
	})
}

func (a *App) renderRefsSearchBar(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	searchStrip := ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(1.5), t.Space(2)), style.Gap(t.Space(1.5)), style.Align(style.Center))
	if !a.glassChrome() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		searchStrip.Background(style.Palette.Surface)
	}
	searchStrip.Children(func() {
		ui.Column().Key("refs-search-wrap").Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			uikit.TextBox(&p.RefsSearch, uikit.TextBoxOptions{
				LeadingIcon: icons.Search(),
			}).Placeholder(a.tr.T("refs.search_placeholder")).FillWidth()
		})
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		createBtn := uikit.Button(c.Key("refs-create-btn"), "", uikit.ButtonOutline).
			Padding(t.Space(0.75), t.Space(1.25)).
			Label(a.tr.T("refs.create")).
			Disabled(p.Loading).
			Children(func() {
				uikit.Icon(icons.Plus()).Size(13, 13)
			})
		if createBtn.Clicked() {
			target := p.SelectedCommitID
			if target == "" && p.WorkingCopy != nil {
				target = p.WorkingCopy.CommitID
			}
			a.openBookmarkCreateDialog(p, target)
		}
	})
}

func (a *App) renderRefsWorkspacesSection(p *ProjectUIState, workspaces []jj.Workspace) {
	a.renderRefGroupHeaderWithAction("refs-hdr-workspaces", a.tr.T("refs.workspaces"), len(workspaces), &p.WorkspacesExpanded,
		"refs-create-ws-btn", a.tr.T("refs.workspace_create"), icons.Plus(), func() {
			target := p.SelectedCommitID
			if target == "" && p.WorkingCopy != nil {
				target = p.WorkingCopy.CommitID
			}
			label := ""
			if target != "" {
				label = p.revisionLabel(target)
			}
			a.openWorkspaceCreateDialog(p, target, label, "")
		})
	if !p.WorkspacesExpanded {
		return
	}
	if len(workspaces) == 0 {
		uikit.Text(a.tr.T("refs.workspaces_empty")).TextColor(style.Palette.TextMuted).FontSize(12)
		return
	}
	for _, ws := range workspaces {
		a.renderWorkspaceRow(p, ws)
	}
}

func (a *App) renderRefsBookmarksSection(p *ProjectUIState, refs *refsSidebarCache, filtering bool) {
	a.renderRefGroupHeader("refs-hdr-local", a.tr.T("refs.bookmarks"), len(refs.local), &p.LocalExpanded)
	if p.LocalExpanded {
		if len(refs.local) == 0 {
			uikit.Text(a.tr.T("refs.empty")).TextColor(style.Palette.TextMuted).FontSize(12)
		} else {
			a.renderBookmarkTree(p, "local:", refs.localTree, 0, filtering)
		}
	}

	a.renderRefGroupHeaderWithAction("refs-hdr-remote", a.tr.T("refs.remotes"), len(refs.remote), &p.RemotesExpanded,
		"refs-manage-remotes", a.tr.T("remotes.manage"), icons.Link(), func() {
			a.openRemotesDialog(p)
		})
	if p.RemotesExpanded {
		if len(refs.remote) == 0 {
			uikit.Text(a.tr.T("refs.empty")).TextColor(style.Palette.TextMuted).FontSize(12)
		} else {
			a.renderBookmarkTree(p, "remote:", refs.remoteTree, 0, filtering)
		}
	}
}

func (a *App) renderRefsTagsSection(p *ProjectUIState, tags []mergedTag) {
	a.renderRefGroupHeaderWithActions("refs-hdr-tags", a.tr.T("refs.tags"), len(tags), &p.TagsExpanded,
		refHeaderAction{
			key:      "refs-push-tags-btn",
			label:    a.tr.T("refs.tag_push_all"),
			icon:     icons.CloudUpload(),
			disabled: p.Loading || len(p.localTags()) == 0 || len(p.Remotes) == 0,
			onAction: func() {
				a.openPushTagDialog(p, "")
			},
		},
		refHeaderAction{
			key:   "refs-create-tag-btn",
			label: a.tr.T("refs.tag_create"),
			icon:  icons.Plus(),
			onAction: func() {
				target := p.SelectedCommitID
				if target == "" && p.WorkingCopy != nil {
					target = p.WorkingCopy.CommitID
				}
				a.openTagCreateDialog(p, target)
			},
		},
	)
	if !p.TagsExpanded {
		return
	}
	if len(tags) == 0 {
		uikit.Text(a.tr.T("refs.empty")).TextColor(style.Palette.TextMuted).FontSize(12)
		return
	}
	for _, tg := range tags {
		a.renderMergedTagRow(p, tg)
	}
}

type refHeaderAction struct {
	key      string
	label    string
	icon     *ui.SVG
	disabled bool
	onAction func()
}

func (a *App) renderRefGroupHeader(key, title string, count int, expanded *bool) {
	a.renderRefGroupHeaderWithActions(key, title, count, expanded)
}

func (a *App) renderRefGroupHeaderWithAction(key, title string, count int, expanded *bool, actionKey, actionLabel string, actionIcon *ui.SVG, onAction func()) {
	if onAction == nil {
		a.renderRefGroupHeaderWithActions(key, title, count, expanded)
		return
	}
	a.renderRefGroupHeaderWithActions(key, title, count, expanded, refHeaderAction{
		key:      actionKey,
		label:    actionLabel,
		icon:     actionIcon,
		onAction: onAction,
	})
}

func (a *App) renderRefGroupHeaderWithActions(key, title string, count int, expanded *bool, actions ...refHeaderAction) {
	c := ui.Current()
	t := c.Theme()
	renderToggle := func(fillWidth bool) {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		btn := uikit.Button(c.Key(key), "", uikit.ButtonGhost).
			Padding(t.Space(0.5), t.Space(1)).
			Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1)), style.Align(style.Center)).Children(func() {
					icon := icons.ChevronRight()
					if *expanded {
						icon = icons.ChevronDown()
					}
					uikit.Icon(icon).Size(12, 12).TextColor(style.Palette.TextMuted)
					uikit.Text(fmt.Sprintf("%s (%d)", title, count)).Bold().FontSize(12).TextColor(style.Palette.TextMuted).SingleLine().Ellipsis("…")
				})
			})
		if fillWidth {
			btn.FillWidth()
		} else {
			btn.Grow(1).MinWidth(0)
		}
		if btn.Clicked() {
			*expanded = !*expanded
		}
	}
	if len(actions) == 0 {
		renderToggle(true)
		return
	}
	// TODO(mygo 1.0): .Gap(t.Space(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key(key+"-row").Style(style.Width(style.Fill), style.Gap(t.Space(0.5)), style.Align(style.Center)).Children(func() {
		renderToggle(false)
		for _, act := range actions {
			action := act
			actionBtn := uikit.Button(c.Key(action.key), "", uikit.ButtonGhost).
				Size(22, 22).Padding(0).Center().Radius(4).
				Label(action.label).
				Tooltip(action.label).
				Disabled(action.disabled).
				Children(func() {
					uikit.Icon(action.icon).Size(12, 12).TextColor(style.Palette.TextMuted)
				})
			if actionBtn.Clicked() && action.onAction != nil {
				action.onAction()
			}
		}
	})
}

func (a *App) toggleGraphBookmark(p *ProjectUIState, bm jj.Bookmark) {
	name := bm.FullName()
	if _, selected := p.TrackedGraphBookmarks[name]; selected {
		delete(p.TrackedGraphBookmarks, name)
	} else {
		if !bm.Present {
			return
		}
		term := fmt.Sprintf("bookmarks(exact:%q)", bm.Name)
		if bm.IsRemote() {
			term = fmt.Sprintf("remote_bookmarks(exact:%q, exact:%q)", bm.Name, bm.Remote)
		}
		if p.TrackedGraphBookmarks == nil {
			p.TrackedGraphBookmarks = make(map[string]string)
		}
		p.TrackedGraphBookmarks[name] = term
	}
	if p.ActiveView != ViewLog {
		a.setActiveView(p, ViewLog)
	}
	a.RefreshLogOnly(p)
}

type bookmarkTree struct {
	folders map[string]*bookmarkTree
	leaves  []jj.Bookmark
}

func buildBookmarkTree(bookmarks []jj.Bookmark) *bookmarkTree {
	root := &bookmarkTree{}
	for _, bm := range bookmarks {
		node := root
		parts := strings.Split(bm.Name, "/")
		if !slices.Contains(parts, "") {
			for _, name := range parts[:len(parts)-1] {
				if node.folders == nil {
					node.folders = make(map[string]*bookmarkTree)
				}
				if node.folders[name] == nil {
					node.folders[name] = &bookmarkTree{}
				}
				node = node.folders[name]
			}
		}
		node.leaves = append(node.leaves, bm)
	}
	return root
}

func isPrimaryBookmark(name string) bool {
	return name == "main" || name == "master"
}

func (a *App) renderWorkspaceRow(p *ProjectUIState, ws jj.Workspace) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	services := c.Services()
	isSelectedTarget := ws.TargetCommitID != "" && ws.TargetCommitID == p.SelectedCommitID
	variant := uikit.ButtonGhost
	if isSelectedTarget {
		variant = uikit.ButtonSecondary
	}
	iconClr := a.theme.Workspace
	if ws.Current {
		iconClr = a.theme.WorkingCopy
	}
	tooltip := ws.Name
	if ws.Root != "" {
		tooltip += "\n" + ws.Root
	}
	if summary := ws.TargetSummary(); summary != "" {
		tooltip += "\n" + summary
	}

	// TODO(mygo 1.0): .Gap(t.Space(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("ref-ws-row-"+ws.Name).Style(style.Width(style.Fill), style.Gap(t.Space(0.5)), style.Align(style.Center)).Children(func() {
		// 1. 渲染工作区主行按钮与点击跳转。
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		row := uikit.Button(c.Key("ref-ws-"+ws.Name), "", variant).
			Grow(1).MinWidth(0).Padding(t.Space(0.75), t.Space(1.5)).Tooltip(tooltip).
			Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(0.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(0.25))).Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1)), style.Align(style.Center)).Children(func() {
						uikit.Icon(icons.Layers()).Size(12, 12).TextColor(iconClr)
						nameEl := uikit.Text(ws.Name).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
						if ws.Current {
							nameEl.Bold()
							uikit.Badge(c.Key("ref-ws-cur-"+ws.Name), a.tr.T("refs.workspace_current"), uikit.BadgeOptions{
								Tone: uikit.BadgeAccent,
							})
						}
						if shortID := ws.ShortChangeID(); shortID != "" {
							uikit.Text(shortID).Font(a.theme.MonoFont.Family).FontSize(11).TextColor(style.Palette.TextMuted).SingleLine()
						}
					})
					if ws.Root != "" {
						uikit.Text(ws.Root).FontSize(11).TextColor(style.Palette.TextMuted).SingleLine().Ellipsis("…").FillWidth()
					}
				})
			})
		if row.Clicked() && ws.TargetCommitID != "" {
			a.jumpToCommit(p, ws.TargetCommitID, "working_copies()")
		}
		// 2. 绑定工作区右键菜单。
		a.attachWorkspaceContextMenu(services, row, p, ws)
		// 3. 渲染打开标签页与删除工作区快捷按钮。
		a.renderWorkspaceRowActions(p, ws)
	})
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
func (a *App) attachWorkspaceContextMenu(services ui.Services, target ui.Element, p *ProjectUIState, ws jj.Workspace) {
	target.ContextMenu(func(m *ui.Menu) {
		m.Item(a.tr.T("refs.workspace_jump")).Disabled(ws.TargetCommitID == "").OnClick(func() {
			a.jumpToCommit(p, ws.TargetCommitID, "working_copies()")
		})
		if !ws.Current && ws.Root != "" {
			m.Item(a.tr.T("refs.workspace_open_tab")).OnClick(func() {
				a.OpenDirectory(ws.Root)
			})
		}
		if ws.Root != "" {
			m.Separator()
			m.Item(a.tr.T("refs.workspace_copy_path")).OnClick(func() {
				services.WriteClipboard(ws.Root)
				a.pushToast(uikit.ToastSuccess, a.tr.T("toast.copied"))
			})
		}
		m.Separator()
		switch {
		case ws.Name == "default":
			m.Item(a.tr.T("refs.workspace_delete_default_hint")).Disabled(true)
		case ws.Current:
			m.Item(a.tr.T("refs.workspace_delete_current_hint")).Disabled(true)
		default:
			m.Item(a.tr.T("refs.workspace_delete")).Disabled(p.Loading).OnClick(func() {
				a.promptWorkspaceDelete(p, ws)
			})
		}
	})
}

func (a *App) renderWorkspaceRowActions(p *ProjectUIState, ws jj.Workspace) {
	c := ui.Current()
	if !ws.Current && ws.Root != "" {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		openBtn := uikit.Button(c.Key("ref-ws-open-"+ws.Name), "", uikit.ButtonGhost).
			Size(22, 22).Padding(0).Center().Radius(4).
			Label(a.tr.T("refs.workspace_open_tab") + " " + ws.Name).
			Tooltip(a.tr.T("refs.workspace_open_tab")).
			Children(func() {
				uikit.Icon(icons.ExternalLink()).Size(12, 12).TextColor(style.Palette.TextMuted)
			})
		if openBtn.Clicked() {
			a.OpenDirectory(ws.Root)
		}
	}
	if canDeleteWorkspace(ws) {
		delBtn := uikit.Button(c.Key("ref-ws-del-"+ws.Name), "", uikit.ButtonGhost).
			Size(22, 22).Padding(0).Center().Radius(4).
			Label(a.tr.T("refs.workspace_delete") + " " + ws.Name).
			Tooltip(a.tr.T("refs.workspace_delete")).
			Disabled(p.Loading).
			Children(func() {
				uikit.Icon(icons.Trash()).Size(12, 12).TextColor(style.Palette.Danger)
			})
		if delBtn.Clicked() {
			a.promptWorkspaceDelete(p, ws)
		}
	}
}

func filterWorkspaces(items []jj.Workspace, query string) []jj.Workspace {
	if query == "" {
		return items
	}
	var out []jj.Workspace
	for _, ws := range items {
		if strings.Contains(strings.ToLower(ws.Name), query) ||
			strings.Contains(strings.ToLower(ws.Root), query) ||
			strings.Contains(strings.ToLower(ws.TargetChangeID), query) ||
			strings.Contains(strings.ToLower(ws.TargetDescription), query) {
			out = append(out, ws)
		}
	}
	return out
}

func (a *App) renderBookmarkTree(p *ProjectUIState, prefix string, node *bookmarkTree, depth int, filtering bool) {
	c := ui.Current()
	t := c.Theme()
	if depth == 0 {
		for _, name := range [...]string{"main", "master"} {
			for _, bm := range node.leaves {
				if bm.Name == name {
					a.renderBookmarkRow(p, bm, bm.FullName(), depth)
				}
			}
		}
	}
	names := make([]string, 0, len(node.folders))
	for name := range node.folders {
		names = append(names, name)
	}
	slices.Sort(names)
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, name := range names {
		key := prefix + name + "/"
		collapsed := !filtering && p.CollapsedBookmarkFolders[key]
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		button := uikit.Button(c.Key("bookmark-folder-"+key), "", uikit.ButtonGhost).
			FillWidth().Padding(t.Space(0.5), t.Space(1.5)).Label(name).Children(func() {
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1)), style.Align(style.Center)).Children(func() {
				if depth > 0 {
					// TODO(mygo 1.0): .Width(float32(depth) * t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(float32(depth)*t.Space(3)), style.NoShrink(true))
				}
				chevron := icons.ChevronDown()
				if collapsed {
					chevron = icons.ChevronRight()
				}
				uikit.Icon(chevron).Size(12, 12)
				uikit.Icon(icons.Folder()).Size(13, 13).TextColor(style.Palette.TextMuted)
				uikit.Text(name).SingleLine().Ellipsis("…").MinWidth(0)
			})
		})
		button.OnClick(func() {
			if filtering {
				return
			}
			if p.CollapsedBookmarkFolders == nil {
				p.CollapsedBookmarkFolders = make(map[string]bool)
			}
			if collapsed {
				delete(p.CollapsedBookmarkFolders, key)
			} else {
				p.CollapsedBookmarkFolders[key] = true
			}
		})
		if !collapsed {
			a.renderBookmarkTree(p, key, node.folders[name], depth+1, filtering)
		}
	}
	for _, bm := range node.leaves {
		if depth == 0 && isPrimaryBookmark(bm.Name) {
			continue
		}
		label := bm.FullName()
		if depth > 0 {
			label = label[strings.LastIndex(bm.Name, "/")+1:]
		}
		a.renderBookmarkRow(p, bm, label, depth)
	}
}

func (a *App) renderBookmarkRow(p *ProjectUIState, bm jj.Bookmark, label string, depth int) {
	c := ui.Current()
	t := c.Theme()
	_, selected := p.TrackedGraphBookmarks[bm.FullName()]
	variant := uikit.ButtonGhost
	if selected {
		variant = uikit.ButtonSecondary
	}
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	row := uikit.Button(c.Key("ref-bm-"+bm.FullName()), "", variant).
		FillWidth().Padding(t.Space(0.5), t.Space(1.5)).Tooltip(bm.FullName()).
		Children(func() {
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1)), style.Align(style.Center)).Children(func() {
				if depth > 0 {
					// TODO(mygo 1.0): .Width(float32(depth) * t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(float32(depth)*t.Space(3)), style.NoShrink(true))
				}
				clr := a.theme.Bookmark
				if bm.IsRemote() {
					clr = a.theme.RemoteBookmark
				}
				uikit.Icon(icons.Bookmark()).Size(12, 12).TextColor(clr)
				uikit.Text(label).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
				if !bm.Present {
					if bm.IsRemote() {
						uikit.Badge(a.tr.T("refs.remote_not_created"), uikit.BadgeOptions{Tone: uikit.BadgeNeutral})
					} else {
						uikit.Badge(a.tr.T("refs.deleted_local"), uikit.BadgeOptions{Tone: uikit.BadgeWarning})
					}
				} else if bm.Conflict {
					uikit.Badge(a.tr.T("badge.conflict"), uikit.BadgeOptions{Tone: uikit.BadgeDanger})
				} else if bm.IsRemote() {
					if bm.Tracked {
						uikit.Icon(icons.Check()).Size(11, 11).TextColor(a.theme.Bookmark)
					}
				} else if bm.ShortChangeID() != "" {
					uikit.Text(bm.ShortChangeID()).Font(a.theme.MonoFont.Family).FontSize(11).TextColor(style.Palette.TextMuted).SingleLine()
				}
			})
		})
	if row.Clicked() {
		a.toggleGraphBookmark(p, bm)
	}
	a.attachBookmarkContextMenu(row, p, bm)
}

type tagLocationKind int

const (
	tagLocationLocalOnly tagLocationKind = iota
	tagLocationRemoteOnly
	tagLocationBoth
)

type mergedTag struct {
	Name    string
	Local   *jj.Tag
	Remotes []jj.Tag
}

func (m mergedTag) hasLocalPresent() bool {
	return m.Local != nil && m.Local.Present
}

func (m mergedTag) isLocalDeleted() bool {
	return m.Local != nil && !m.Local.Present
}

func (m mergedTag) locationKind() tagLocationKind {
	if m.hasLocalPresent() && len(m.Remotes) > 0 {
		return tagLocationBoth
	}
	if len(m.Remotes) > 0 {
		return tagLocationRemoteOnly
	}
	return tagLocationLocalOnly
}

func (m mergedTag) hasConflict() bool {
	if m.Local != nil && m.Local.Conflict {
		return true
	}
	for _, rm := range m.Remotes {
		if rm.Conflict {
			return true
		}
	}
	return false
}

func (m mergedTag) remoteDiffersFromLocal(rm jj.Tag) bool {
	if !m.hasLocalPresent() || !rm.Present || rm.Conflict {
		return true
	}
	if m.Local.TargetCommitID != "" && rm.TargetCommitID != "" {
		return m.Local.TargetCommitID != rm.TargetCommitID
	}
	return !rm.Synced
}

func (m mergedTag) isSyncedWithRemotes() bool {
	if !m.hasLocalPresent() || len(m.Remotes) == 0 || m.hasConflict() {
		return false
	}
	for _, rm := range m.Remotes {
		if m.remoteDiffersFromLocal(rm) {
			return false
		}
	}
	return true
}

func (m mergedTag) primaryTargetCommitID() string {
	if m.Local != nil && m.Local.TargetCommitID != "" {
		return m.Local.TargetCommitID
	}
	for _, rm := range m.Remotes {
		if rm.TargetCommitID != "" {
			return rm.TargetCommitID
		}
	}
	return ""
}

func shortTagChangeID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func (m mergedTag) primaryShortChangeID() string {
	if m.Local != nil && m.Local.TargetChangeID != "" {
		return shortTagChangeID(m.Local.TargetChangeID)
	}
	for _, rm := range m.Remotes {
		if rm.TargetChangeID != "" {
			return shortTagChangeID(rm.TargetChangeID)
		}
	}
	return ""
}

func (m mergedTag) remoteNames() []string {
	out := make([]string, 0, len(m.Remotes))
	for _, rm := range m.Remotes {
		out = append(out, rm.Remote)
	}
	return out
}

func (m mergedTag) matchesTargetCommit(commitID string) bool {
	if commitID == "" {
		return false
	}
	if m.Local != nil && m.Local.TargetCommitID == commitID {
		return true
	}
	for _, rm := range m.Remotes {
		if rm.TargetCommitID == commitID {
			return true
		}
	}
	return false
}

func mergeTags(tags []jj.Tag) []mergedTag {
	out := make([]mergedTag, 0, len(tags))
	indexByName := make(map[string]int, len(tags))
	for _, tg := range tags {
		idx, ok := indexByName[tg.Name]
		if !ok {
			idx = len(out)
			indexByName[tg.Name] = idx
			out = append(out, mergedTag{Name: tg.Name})
		}
		if !tg.IsRemote() {
			tgCopy := tg
			out[idx].Local = &tgCopy
		} else {
			out[idx].Remotes = append(out[idx].Remotes, tg)
		}
	}
	return out
}

func (a *App) tagRowTooltip(m mergedTag) string {
	lines := []string{m.Name}
	if m.Local != nil {
		if m.Local.Present {
			line := a.tr.T("refs.tag_scope_local")
			if short := shortTagChangeID(m.Local.TargetChangeID); short != "" {
				line += ": " + short
			}
			lines = append(lines, line)
		} else {
			lines = append(lines, a.tr.T("refs.tag_scope_local")+": "+a.tr.T("refs.deleted_local"))
		}
	}
	for _, rm := range m.Remotes {
		trackLabel := a.tr.T("refs.tag_untracked")
		if rm.Tracked {
			trackLabel = a.tr.T("refs.tag_tracked")
		}
		parts := make([]string, 0, 3)
		if short := shortTagChangeID(rm.TargetChangeID); short != "" {
			parts = append(parts, short)
		}
		parts = append(parts, trackLabel)
		if m.hasLocalPresent() && m.remoteDiffersFromLocal(rm) {
			parts = append(parts, a.tr.T("refs.tag_unsynced"))
		}
		lines = append(lines, rm.Remote+": "+strings.Join(parts, " · "))
	}
	return strings.Join(lines, "\n")
}

func (a *App) renderMergedTagRow(p *ProjectUIState, m mergedTag) {
	c := ui.Current()
	t := c.Theme()
	isSelectedTarget := m.matchesTargetCommit(p.SelectedCommitID)
	variant := uikit.ButtonGhost
	if isSelectedTarget {
		variant = uikit.ButtonSecondary
	}
	iconClr := a.theme.Tag
	if m.locationKind() == tagLocationRemoteOnly && !m.isLocalDeleted() {
		iconClr = a.theme.RemoteBookmark
	}
	// TODO(mygo 1.0): .Gap(t.Space(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("ref-tag-row-"+m.Name).Style(style.Width(style.Fill), style.Gap(t.Space(0.5)), style.Align(style.Center)).Children(func() {
		// 1. 渲染标签主行与状态徽章（冲突、已删、同步范围与远端名）。
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		row := uikit.Button(c.Key("ref-tag-"+m.Name), "", variant).
			Grow(1).MinWidth(0).Padding(t.Space(0.75), t.Space(1.5)).
			Tooltip(a.tagRowTooltip(m)).
			Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(0.5))).Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1)), style.Align(style.Center)).Children(func() {
						uikit.Icon(icons.Tag()).Size(12, 12).TextColor(iconClr)
						uikit.Text(m.Name).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
						if shortID := m.primaryShortChangeID(); shortID != "" {
							uikit.Text(shortID).Font(a.theme.MonoFont.Family).FontSize(11).TextColor(style.Palette.TextMuted).SingleLine()
						}
					})
					a.renderMergedTagBadges(m)
				})
			})
		if row.Clicked() {
			if target := m.primaryTargetCommitID(); target != "" {
				a.jumpToCommit(p, target, "tags()")
			}
		}
		// 2. 绑定右键菜单并渲染推送/删除快捷按钮。
		a.attachMergedTagContextMenu(row, p, m)
		a.renderMergedTagActions(p, m)
	})
}

func (a *App) renderMergedTagBadges(m mergedTag) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1)), style.Align(style.Center)).Children(func() {
		if m.hasConflict() {
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			uikit.Badge(c.Key("ref-tag-conflict-"+m.Name), a.tr.T("badge.conflict"), uikit.BadgeOptions{
				Tone: uikit.BadgeDanger,
			})
		}
		if m.isLocalDeleted() {
			uikit.Badge(c.Key("ref-tag-deleted-"+m.Name), a.tr.T("refs.deleted_local"), uikit.BadgeOptions{
				Tone: uikit.BadgeWarning,
			})
			if len(m.Remotes) > 0 {
				uikit.Badge(c.Key("ref-tag-scope-"+m.Name), a.tr.T("refs.tag_scope_remote"), uikit.BadgeOptions{
					Tone: uikit.BadgeAccent,
					Icon: icons.Cloud(),
				})
			}
		} else {
			switch m.locationKind() {
			case tagLocationBoth:
				if m.isSyncedWithRemotes() {
					uikit.Badge(c.Key("ref-tag-scope-"+m.Name), a.tr.T("refs.tag_scope_both"), uikit.BadgeOptions{
						Tone: uikit.BadgeSuccess,
						Icon: icons.CloudCheck(),
					})
				} else {
					uikit.Badge(c.Key("ref-tag-scope-"+m.Name), a.tr.T("refs.tag_scope_both"), uikit.BadgeOptions{
						Tone: uikit.BadgeWarning,
						Icon: icons.CloudAlert(),
					})
				}
			case tagLocationRemoteOnly:
				uikit.Badge(c.Key("ref-tag-scope-"+m.Name), a.tr.T("refs.tag_scope_remote"), uikit.BadgeOptions{
					Tone: uikit.BadgeAccent,
					Icon: icons.Cloud(),
				})
			default:
				uikit.Badge(c.Key("ref-tag-scope-"+m.Name), a.tr.T("refs.tag_scope_local"), uikit.BadgeOptions{
					Tone: uikit.BadgeNeutral,
					Icon: icons.Laptop(),
				})
			}
		}
		if len(m.Remotes) > 0 {
			remotesText := strings.Join(m.remoteNames(), ", ")
			remotesClr := style.Palette.TextMuted
			if m.locationKind() == tagLocationBoth && !m.isSyncedWithRemotes() {
				remotesText += " · " + a.tr.T("refs.tag_unsynced")
				remotesClr = style.Palette.Warning
			}
			uikit.Text(remotesText).FontSize(11).TextColor(remotesClr).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		}
	})
}

func (a *App) renderMergedTagActions(p *ProjectUIState, m mergedTag) {
	c := ui.Current()
	if m.Local != nil {
		tagName := m.Name
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		pushBtn := uikit.Button(c.Key("ref-tag-push-"+tagName), "", uikit.ButtonGhost).
			Size(22, 22).Padding(0).Center().Radius(4).
			Label(a.tr.T("refs.tag_push") + " " + tagName).
			Tooltip(a.tr.T("refs.tag_push")).
			Disabled(p.Loading || len(p.Remotes) == 0).
			Children(func() {
				uikit.Icon(icons.CloudUpload()).Size(12, 12).TextColor(style.Palette.TextMuted)
			})
		if pushBtn.Clicked() {
			a.openPushTagDialog(p, tagName)
		}
	}

	if m.hasLocalPresent() {
		tagName := m.Name
		delBtn := uikit.Button(c.Key("ref-tag-del-"+tagName), "", uikit.ButtonGhost).
			Size(22, 22).Padding(0).Center().Radius(4).
			Label(a.tr.T("refs.tag_delete") + " " + tagName).
			Tooltip(a.tr.T("refs.tag_delete")).
			Disabled(p.Loading).
			Children(func() {
				uikit.Icon(icons.Trash()).Size(12, 12).TextColor(style.Palette.Danger)
			})
		if delBtn.Clicked() {
			a.promptTagDelete(p, tagName)
		}
	}
}

func (a *App) attachMergedTagContextMenu(target ui.Element, p *ProjectUIState, m mergedTag) {
	target.ContextMenu(func(mMenu *ui.Menu) {
		targetCommitID := m.primaryTargetCommitID()
		mMenu.Item(a.tr.T("refs.new_here")).Disabled(p.Loading || targetCommitID == "").OnClick(func() {
			a.execNew(p, targetCommitID)
		})
		if m.Local != nil {
			mMenu.Item(a.tr.T("refs.tag_push")).Disabled(p.Loading || len(p.Remotes) == 0).OnClick(func() {
				a.openPushTagDialog(p, m.Name)
			})
			if m.Local.Present {
				mMenu.Separator()
				mMenu.Item(a.tr.T("refs.tag_delete")).Disabled(p.Loading).OnClick(func() {
					a.promptTagDelete(p, m.Name)
				})
			}
		}
		if len(m.Remotes) > 0 {
			mMenu.Separator()
			for _, rm := range m.Remotes {
				if rm.Tracked {
					mMenu.Item(a.tr.Tf("refs.tag_untrack_remote", rm.Remote)).Disabled(p.Loading).OnClick(func() {
						a.execTagUntrack(p, rm.Name, rm.Remote)
					})
				} else {
					mMenu.Item(a.tr.Tf("refs.tag_track_remote", rm.Remote)).Disabled(p.Loading).OnClick(func() {
						a.execTagTrack(p, rm.Name, rm.Remote)
					})
				}
			}
		}
	})
}

func (a *App) attachBookmarkContextMenu(target ui.Element, p *ProjectUIState, bm jj.Bookmark) {
	target.ContextMenu(func(m *ui.Menu) {
		m.Item(a.tr.T("refs.switch_title")).Disabled(p.Loading || !bm.Present).OnClick(func() {
			a.execBookmarkSwitch(p, bm)
		})
		m.Item(a.tr.T("refs.new_here")).Disabled(p.Loading || !bm.Present).OnClick(func() {
			a.execNew(p, bm.FullName())
		})
		if !bm.IsRemote() {
			m.Item(a.tr.T("refs.edit_here")).Disabled(p.Loading || !bm.Present || bm.TargetCommitID == "").OnClick(func() {
				a.execEdit(p, bm.TargetCommitID)
			})
		}
		m.Item(a.tr.T("refs.workspace_from_bookmark")).Disabled(p.Loading || !bm.Present).OnClick(func() {
			target := bm.TargetCommitID
			if target == "" {
				target = bm.FullName()
			}
			label := bm.FullName()
			if short := bm.ShortChangeID(); short != "" {
				label += " (" + short + ")"
			}
			a.openWorkspaceCreateDialog(p, target, label, bm.Name)
		})
		_, selected := p.TrackedGraphBookmarks[bm.FullName()]
		m.Item(a.tr.T("refs.filter_by")).Checked(selected).Disabled(!bm.Present && !selected).OnClick(func() {
			a.toggleGraphBookmark(p, bm)
		})

		m.Separator()
		if !bm.IsRemote() {
			m.Item(a.tr.T("refs.set_selected")).Disabled(p.Loading || p.SelectedCommitID == "").OnClick(func() {
				a.openBookmarkSetDialog(p, bm.Name, p.SelectedCommitID)
			})
			m.Item(a.tr.T("refs.advance")).Disabled(p.Loading || p.SelectedCommitID == "").OnClick(func() {
				a.execBookmarkAdvance(p, []string{bm.Name}, p.SelectedCommitID)
			})
			m.Item(a.tr.T("refs.rename")).Disabled(p.Loading).OnClick(func() {
				a.openBookmarkRenameDialog(p, bm.Name)
			})
			m.Item(a.tr.T("refs.push_bookmark")).Disabled(p.Loading).OnClick(func() {
				a.openPushDialog(p, bm.Name)
			})
			m.Separator()
			m.Item(a.tr.T("refs.forget")).Disabled(p.Loading).OnClick(func() {
				a.promptBookmarkForget(p, bm)
			})
			m.Item(a.tr.T("refs.delete")).Disabled(p.Loading).OnClick(func() {
				a.promptBookmarkDelete(p, bm)
			})
		} else {
			if bm.Tracked {
				m.Item(a.tr.T("refs.untrack")).Disabled(p.Loading).OnClick(func() {
					a.execBookmarkUntrack(p, bm.Name, bm.Remote)
				})
			} else {
				m.Item(a.tr.T("refs.track")).Disabled(p.Loading).OnClick(func() {
					a.execBookmarkTrack(p, bm.Name, bm.Remote)
				})
			}
		}
	})
}

func filterBookmarks(items []jj.Bookmark, query string) []jj.Bookmark {
	if query == "" {
		return items
	}
	var out []jj.Bookmark
	for _, b := range items {
		if strings.Contains(strings.ToLower(b.FullName()), query) {
			out = append(out, b)
		}
	}
	return out
}

func filterMergedTags(items []mergedTag, query string) []mergedTag {
	if query == "" {
		return items
	}
	var out []mergedTag
	for _, m := range items {
		matched := strings.Contains(strings.ToLower(m.Name), query)
		if !matched {
			for _, rm := range m.Remotes {
				if strings.Contains(strings.ToLower(rm.FullName()), query) || strings.Contains(strings.ToLower(rm.Remote), query) {
					matched = true
					break
				}
			}
		}
		if matched {
			out = append(out, m)
		}
	}
	return out
}
