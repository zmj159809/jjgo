package uiapp

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/jj"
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

func (a *App) renderRefsSidebar(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	useBackdrop := a.UsesWindowBackdrop(c)
	sidebar := ui.Column(c).Key("refs-sidebar").FillWidth().Grow(1).MinHeight(0).Border(1, a.theme.SubtleBorder).Radius(panelRadius).Clip()
	if !useBackdrop {
		sidebar.Background(a.theme.SidebarBg)
	}
	sidebar.Children(func() {
		// 1. 渲染顶部搜索框与新建书签按钮。
		a.renderRefsSearchBar(c, p, useBackdrop)
		ui.Box(c).FillWidth().Height(1).Background(t.Border)

		// 2. 获取缓存后的引用集合，依次渲染工作区、本地/远端书签与标签分组。
		query := strings.ToLower(strings.TrimSpace(p.RefsSearch))
		refs := a.cachedRefsSidebar(p, query)
		ui.Scroll(c).FillWidth().Grow(1).MinHeight(0).Padding(t.Space(1.5)).Gap(t.Space(1.5)).Children(func() {
			a.renderRefsWorkspacesSection(c, p, refs.workspaces)
			a.renderRefsBookmarksSection(c, p, refs, query != "")
			a.renderRefsTagsSection(c, p, refs.tags)
		})
	})
}

func (a *App) renderRefsSearchBar(c *ui.Context, p *ProjectUIState, useBackdrop bool) {
	t := c.Theme()
	searchStrip := ui.Row(c).FillWidth().Padding(t.Space(1.5), t.Space(2)).Gap(t.Space(1.5)).AlignItems(ui.Center)
	if !useBackdrop {
		searchStrip.Background(t.Surface)
	}
	searchStrip.Children(func() {
		ui.Column(c).Key("refs-search-wrap").Grow(1).MinWidth(0).Children(func() {
			components.TextBox(c, &p.RefsSearch, components.TextBoxOptions{
				LeadingIcon: lucide.Search(),
			}).Placeholder(a.tr.T("refs.search_placeholder")).FillWidth()
		})
		createBtn := components.Button(c.Key("refs-create-btn"), "", components.ButtonOutline).
			Padding(t.Space(0.75), t.Space(1.25)).
			Label(a.tr.T("refs.create")).
			Disabled(p.Loading).
			Children(func() {
				components.Icon(c, lucide.Plus()).Size(13, 13)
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

func (a *App) renderRefsWorkspacesSection(c *ui.Context, p *ProjectUIState, workspaces []jj.Workspace) {
	t := c.Theme()
	a.renderRefGroupHeaderWithAction(c, "refs-hdr-workspaces", a.tr.T("refs.workspaces"), len(workspaces), &p.WorkspacesExpanded,
		"refs-create-ws-btn", a.tr.T("refs.workspace_create"), lucide.Plus(), func() {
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
		components.Text(c, a.tr.T("refs.workspaces_empty")).TextColor(t.TextMuted).FontSize(12)
		return
	}
	for _, ws := range workspaces {
		a.renderWorkspaceRow(c, p, ws)
	}
}

func (a *App) renderRefsBookmarksSection(c *ui.Context, p *ProjectUIState, refs *refsSidebarCache, filtering bool) {
	t := c.Theme()
	a.renderRefGroupHeader(c, "refs-hdr-local", a.tr.T("refs.bookmarks"), len(refs.local), &p.LocalExpanded)
	if p.LocalExpanded {
		if len(refs.local) == 0 {
			components.Text(c, a.tr.T("refs.empty")).TextColor(t.TextMuted).FontSize(12)
		} else {
			a.renderBookmarkTree(c, p, "local:", refs.localTree, 0, filtering)
		}
	}

	a.renderRefGroupHeaderWithAction(c, "refs-hdr-remote", a.tr.T("refs.remotes"), len(refs.remote), &p.RemotesExpanded,
		"refs-manage-remotes", a.tr.T("remotes.manage"), lucide.Link(), func() {
			a.openRemotesDialog(p)
		})
	if p.RemotesExpanded {
		if len(refs.remote) == 0 {
			components.Text(c, a.tr.T("refs.empty")).TextColor(t.TextMuted).FontSize(12)
		} else {
			a.renderBookmarkTree(c, p, "remote:", refs.remoteTree, 0, filtering)
		}
	}
}

func (a *App) renderRefsTagsSection(c *ui.Context, p *ProjectUIState, tags []mergedTag) {
	t := c.Theme()
	a.renderRefGroupHeaderWithActions(c, "refs-hdr-tags", a.tr.T("refs.tags"), len(tags), &p.TagsExpanded,
		refHeaderAction{
			key:      "refs-push-tags-btn",
			label:    a.tr.T("refs.tag_push_all"),
			icon:     lucide.CloudUpload(),
			disabled: p.Loading || len(p.localTags()) == 0 || len(p.Remotes) == 0,
			onAction: func() {
				a.openPushTagDialog(p, "")
			},
		},
		refHeaderAction{
			key:   "refs-create-tag-btn",
			label: a.tr.T("refs.tag_create"),
			icon:  lucide.Plus(),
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
		components.Text(c, a.tr.T("refs.empty")).TextColor(t.TextMuted).FontSize(12)
		return
	}
	for _, tg := range tags {
		a.renderMergedTagRow(c, p, tg)
	}
}

type refHeaderAction struct {
	key      string
	label    string
	icon     *ui.SVG
	disabled bool
	onAction func()
}

func (a *App) renderRefGroupHeader(c *ui.Context, key, title string, count int, expanded *bool) {
	a.renderRefGroupHeaderWithActions(c, key, title, count, expanded)
}

func (a *App) renderRefGroupHeaderWithAction(c *ui.Context, key, title string, count int, expanded *bool, actionKey, actionLabel string, actionIcon *ui.SVG, onAction func()) {
	if onAction == nil {
		a.renderRefGroupHeaderWithActions(c, key, title, count, expanded)
		return
	}
	a.renderRefGroupHeaderWithActions(c, key, title, count, expanded, refHeaderAction{
		key:      actionKey,
		label:    actionLabel,
		icon:     actionIcon,
		onAction: onAction,
	})
}

func (a *App) renderRefGroupHeaderWithActions(c *ui.Context, key, title string, count int, expanded *bool, actions ...refHeaderAction) {
	t := c.Theme()
	renderToggle := func(fillWidth bool) {
		btn := components.Button(c.Key(key), "", components.ButtonGhost).
			Padding(t.Space(0.5), t.Space(1)).
			Children(func() {
				ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
					icon := lucide.ChevronRight()
					if *expanded {
						icon = lucide.ChevronDown()
					}
					components.Icon(c, icon).Size(12, 12).TextColor(t.TextMuted)
					components.Text(c, fmt.Sprintf("%s (%d)", title, count)).Bold().FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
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
	ui.Row(c.Key(key + "-row")).FillWidth().Gap(t.Space(0.5)).AlignItems(ui.Center).Children(func() {
		renderToggle(false)
		for _, act := range actions {
			action := act
			actionBtn := components.Button(c.Key(action.key), "", components.ButtonGhost).
				Size(22, 22).Padding(0).Center().Radius(4).
				Label(action.label).
				Tooltip(action.label).
				Disabled(action.disabled).
				Children(func() {
					components.Icon(c, action.icon).Size(12, 12).TextColor(t.TextMuted)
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

func (a *App) renderWorkspaceRow(c *ui.Context, p *ProjectUIState, ws jj.Workspace) {
	t := c.Theme()
	services := c.Services()
	isSelectedTarget := ws.TargetCommitID != "" && ws.TargetCommitID == p.SelectedCommitID
	variant := components.ButtonGhost
	if isSelectedTarget {
		variant = components.ButtonSecondary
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

	ui.Row(c.Key("ref-ws-row-" + ws.Name)).FillWidth().Gap(t.Space(0.5)).AlignItems(ui.Center).Children(func() {
		// 1. 渲染工作区主行按钮与点击跳转。
		row := components.Button(c.Key("ref-ws-"+ws.Name), "", variant).
			Grow(1).MinWidth(0).Padding(t.Space(0.75), t.Space(1.5)).Tooltip(tooltip).
			Children(func() {
				ui.Column(c).FillWidth().Gap(t.Space(0.25)).Children(func() {
					ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
						components.Icon(c, lucide.Layers()).Size(12, 12).TextColor(iconClr)
						nameEl := components.Text(c, ws.Name).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
						if ws.Current {
							nameEl.Bold()
							components.Badge(c.Key("ref-ws-cur-"+ws.Name), a.tr.T("refs.workspace_current"), components.BadgeOptions{
								Tone: components.BadgeAccent,
							})
						}
						if shortID := ws.ShortChangeID(); shortID != "" {
							components.Text(c, shortID).Font(a.theme.MonoFont.Family).FontSize(11).TextColor(t.TextMuted).SingleLine()
						}
					})
					if ws.Root != "" {
						components.Text(c, ws.Root).FontSize(11).TextColor(t.TextMuted).SingleLine().Ellipsis("…").FillWidth()
					}
				})
			})
		if row.Clicked() && ws.TargetCommitID != "" {
			a.jumpToCommit(p, ws.TargetCommitID, "working_copies()")
		}
		// 2. 绑定工作区右键菜单。
		a.attachWorkspaceContextMenu(services, row, p, ws)
		// 3. 渲染打开标签页与删除工作区快捷按钮。
		a.renderWorkspaceRowActions(c, p, ws)
	})
}

func (a *App) attachWorkspaceContextMenu(services ui.Services, target ui.Element, p *ProjectUIState, ws jj.Workspace) {
	target.ContextMenu(func(m *ui.Menu) {
		if m.Item(a.tr.T("refs.workspace_jump")).Disabled(ws.TargetCommitID == "").Chosen() {
			a.jumpToCommit(p, ws.TargetCommitID, "working_copies()")
		}
		if !ws.Current && ws.Root != "" {
			if m.Item(a.tr.T("refs.workspace_open_tab")).Chosen() {
				a.OpenDirectory(ws.Root)
			}
		}
		if ws.Root != "" {
			m.Separator()
			if m.Item(a.tr.T("refs.workspace_copy_path")).Chosen() {
				services.WriteClipboard(ws.Root)
				a.pushToast(components.ToastSuccess, a.tr.T("toast.copied"))
			}
		}
		m.Separator()
		switch {
		case ws.Name == "default":
			m.Item(a.tr.T("refs.workspace_delete_default_hint")).Disabled(true)
		case ws.Current:
			m.Item(a.tr.T("refs.workspace_delete_current_hint")).Disabled(true)
		default:
			if m.Item(a.tr.T("refs.workspace_delete")).Disabled(p.Loading).Chosen() {
				a.promptWorkspaceDelete(p, ws)
			}
		}
	})
}

func (a *App) renderWorkspaceRowActions(c *ui.Context, p *ProjectUIState, ws jj.Workspace) {
	t := c.Theme()
	if !ws.Current && ws.Root != "" {
		openBtn := components.Button(c.Key("ref-ws-open-"+ws.Name), "", components.ButtonGhost).
			Size(22, 22).Padding(0).Center().Radius(4).
			Label(a.tr.T("refs.workspace_open_tab") + " " + ws.Name).
			Tooltip(a.tr.T("refs.workspace_open_tab")).
			Children(func() {
				components.Icon(c, lucide.ExternalLink()).Size(12, 12).TextColor(t.TextMuted)
			})
		if openBtn.Clicked() {
			a.OpenDirectory(ws.Root)
		}
	}
	if canDeleteWorkspace(ws) {
		delBtn := components.Button(c.Key("ref-ws-del-"+ws.Name), "", components.ButtonGhost).
			Size(22, 22).Padding(0).Center().Radius(4).
			Label(a.tr.T("refs.workspace_delete") + " " + ws.Name).
			Tooltip(a.tr.T("refs.workspace_delete")).
			Disabled(p.Loading).
			Children(func() {
				components.Icon(c, lucide.Trash()).Size(12, 12).TextColor(t.Danger)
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

func (a *App) renderBookmarkTree(c *ui.Context, p *ProjectUIState, prefix string, node *bookmarkTree, depth int, filtering bool) {
	t := c.Theme()
	if depth == 0 {
		for _, name := range [...]string{"main", "master"} {
			for _, bm := range node.leaves {
				if bm.Name == name {
					a.renderBookmarkRow(c, p, bm, bm.FullName(), depth)
				}
			}
		}
	}
	names := make([]string, 0, len(node.folders))
	for name := range node.folders {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		key := prefix + name + "/"
		collapsed := !filtering && p.CollapsedBookmarkFolders[key]
		button := components.Button(c.Key("bookmark-folder-"+key), "", components.ButtonGhost).
			FillWidth().Padding(t.Space(0.5), t.Space(1.5)).Label(name).Children(func() {
			ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
				if depth > 0 {
					ui.Box(c).Width(float32(depth) * t.Space(3)).Shrink(0)
				}
				chevron := lucide.ChevronDown()
				if collapsed {
					chevron = lucide.ChevronRight()
				}
				components.Icon(c, chevron).Size(12, 12)
				components.Icon(c, lucide.Folder()).Size(13, 13).TextColor(t.TextMuted)
				components.Text(c, name).SingleLine().Ellipsis("…").MinWidth(0)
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
			a.renderBookmarkTree(c, p, key, node.folders[name], depth+1, filtering)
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
		a.renderBookmarkRow(c, p, bm, label, depth)
	}
}

func (a *App) renderBookmarkRow(c *ui.Context, p *ProjectUIState, bm jj.Bookmark, label string, depth int) {
	t := c.Theme()
	_, selected := p.TrackedGraphBookmarks[bm.FullName()]
	variant := components.ButtonGhost
	if selected {
		variant = components.ButtonSecondary
	}
	row := components.Button(c.Key("ref-bm-"+bm.FullName()), "", variant).
		FillWidth().Padding(t.Space(0.5), t.Space(1.5)).Tooltip(bm.FullName()).
		Children(func() {
			ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
				if depth > 0 {
					ui.Box(c).Width(float32(depth) * t.Space(3)).Shrink(0)
				}
				clr := a.theme.Bookmark
				if bm.IsRemote() {
					clr = a.theme.RemoteBookmark
				}
				components.Icon(c, lucide.Bookmark()).Size(12, 12).TextColor(clr)
				components.Text(c, label).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
				if !bm.Present {
					if bm.IsRemote() {
						components.Badge(c, a.tr.T("refs.remote_not_created"), components.BadgeOptions{Tone: components.BadgeNeutral})
					} else {
						components.Badge(c, a.tr.T("refs.deleted_local"), components.BadgeOptions{Tone: components.BadgeWarning})
					}
				} else if bm.Conflict {
					components.Badge(c, a.tr.T("badge.conflict"), components.BadgeOptions{Tone: components.BadgeDanger})
				} else if bm.IsRemote() {
					if bm.Tracked {
						components.Icon(c, lucide.Check()).Size(11, 11).TextColor(a.theme.Bookmark)
					}
				} else if bm.ShortChangeID() != "" {
					components.Text(c, bm.ShortChangeID()).Font(a.theme.MonoFont.Family).FontSize(11).TextColor(t.TextMuted).SingleLine()
				}
			})
		})
	if row.Clicked() {
		a.toggleGraphBookmark(p, bm)
	}
	a.attachBookmarkContextMenu(c, row, p, bm)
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

func (a *App) renderMergedTagRow(c *ui.Context, p *ProjectUIState, m mergedTag) {
	t := c.Theme()
	isSelectedTarget := m.matchesTargetCommit(p.SelectedCommitID)
	variant := components.ButtonGhost
	if isSelectedTarget {
		variant = components.ButtonSecondary
	}
	iconClr := a.theme.Tag
	if m.locationKind() == tagLocationRemoteOnly && !m.isLocalDeleted() {
		iconClr = a.theme.RemoteBookmark
	}
	ui.Row(c.Key("ref-tag-row-" + m.Name)).FillWidth().Gap(t.Space(0.5)).AlignItems(ui.Center).Children(func() {
		// 1. 渲染标签主行与状态徽章（冲突、已删、同步范围与远端名）。
		row := components.Button(c.Key("ref-tag-"+m.Name), "", variant).
			Grow(1).MinWidth(0).Padding(t.Space(0.75), t.Space(1.5)).
			Tooltip(a.tagRowTooltip(m)).
			Children(func() {
				ui.Column(c).FillWidth().Gap(t.Space(0.5)).Children(func() {
					ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
						components.Icon(c, lucide.Tag()).Size(12, 12).TextColor(iconClr)
						components.Text(c, m.Name).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
						if shortID := m.primaryShortChangeID(); shortID != "" {
							components.Text(c, shortID).Font(a.theme.MonoFont.Family).FontSize(11).TextColor(t.TextMuted).SingleLine()
						}
					})
					a.renderMergedTagBadges(c, m)
				})
			})
		if row.Clicked() {
			if target := m.primaryTargetCommitID(); target != "" {
				a.jumpToCommit(p, target, "tags()")
			}
		}
		// 2. 绑定右键菜单并渲染推送/删除快捷按钮。
		a.attachMergedTagContextMenu(row, p, m)
		a.renderMergedTagActions(c, p, m)
	})
}

func (a *App) renderMergedTagBadges(c *ui.Context, m mergedTag) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
		if m.hasConflict() {
			components.Badge(c.Key("ref-tag-conflict-"+m.Name), a.tr.T("badge.conflict"), components.BadgeOptions{
				Tone: components.BadgeDanger,
			})
		}
		if m.isLocalDeleted() {
			components.Badge(c.Key("ref-tag-deleted-"+m.Name), a.tr.T("refs.deleted_local"), components.BadgeOptions{
				Tone: components.BadgeWarning,
			})
			if len(m.Remotes) > 0 {
				components.Badge(c.Key("ref-tag-scope-"+m.Name), a.tr.T("refs.tag_scope_remote"), components.BadgeOptions{
					Tone: components.BadgeAccent,
					Icon: lucide.Cloud(),
				})
			}
		} else {
			switch m.locationKind() {
			case tagLocationBoth:
				if m.isSyncedWithRemotes() {
					components.Badge(c.Key("ref-tag-scope-"+m.Name), a.tr.T("refs.tag_scope_both"), components.BadgeOptions{
						Tone: components.BadgeSuccess,
						Icon: lucide.CloudCheck(),
					})
				} else {
					components.Badge(c.Key("ref-tag-scope-"+m.Name), a.tr.T("refs.tag_scope_both"), components.BadgeOptions{
						Tone: components.BadgeWarning,
						Icon: lucide.CloudAlert(),
					})
				}
			case tagLocationRemoteOnly:
				components.Badge(c.Key("ref-tag-scope-"+m.Name), a.tr.T("refs.tag_scope_remote"), components.BadgeOptions{
					Tone: components.BadgeAccent,
					Icon: lucide.Cloud(),
				})
			default:
				components.Badge(c.Key("ref-tag-scope-"+m.Name), a.tr.T("refs.tag_scope_local"), components.BadgeOptions{
					Tone: components.BadgeNeutral,
					Icon: lucide.Laptop(),
				})
			}
		}
		if len(m.Remotes) > 0 {
			remotesText := strings.Join(m.remoteNames(), ", ")
			remotesClr := t.TextMuted
			if m.locationKind() == tagLocationBoth && !m.isSyncedWithRemotes() {
				remotesText += " · " + a.tr.T("refs.tag_unsynced")
				remotesClr = t.Warning
			}
			components.Text(c, remotesText).FontSize(11).TextColor(remotesClr).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		}
	})
}

func (a *App) renderMergedTagActions(c *ui.Context, p *ProjectUIState, m mergedTag) {
	t := c.Theme()
	if m.Local != nil {
		tagName := m.Name
		pushBtn := components.Button(c.Key("ref-tag-push-"+tagName), "", components.ButtonGhost).
			Size(22, 22).Padding(0).Center().Radius(4).
			Label(a.tr.T("refs.tag_push") + " " + tagName).
			Tooltip(a.tr.T("refs.tag_push")).
			Disabled(p.Loading || len(p.Remotes) == 0).
			Children(func() {
				components.Icon(c, lucide.CloudUpload()).Size(12, 12).TextColor(t.TextMuted)
			})
		if pushBtn.Clicked() {
			a.openPushTagDialog(p, tagName)
		}
	}

	if m.hasLocalPresent() {
		tagName := m.Name
		delBtn := components.Button(c.Key("ref-tag-del-"+tagName), "", components.ButtonGhost).
			Size(22, 22).Padding(0).Center().Radius(4).
			Label(a.tr.T("refs.tag_delete") + " " + tagName).
			Tooltip(a.tr.T("refs.tag_delete")).
			Disabled(p.Loading).
			Children(func() {
				components.Icon(c, lucide.Trash()).Size(12, 12).TextColor(t.Danger)
			})
		if delBtn.Clicked() {
			a.promptTagDelete(p, tagName)
		}
	}
}

func (a *App) attachMergedTagContextMenu(target ui.Element, p *ProjectUIState, m mergedTag) {
	target.ContextMenu(func(mMenu *ui.Menu) {
		targetCommitID := m.primaryTargetCommitID()
		if mMenu.Item(a.tr.T("refs.new_here")).Disabled(p.Loading || targetCommitID == "").Chosen() {
			a.execNew(p, targetCommitID)
		}
		if m.Local != nil {
			if mMenu.Item(a.tr.T("refs.tag_push")).Disabled(p.Loading || len(p.Remotes) == 0).Chosen() {
				a.openPushTagDialog(p, m.Name)
			}
			if m.Local.Present {
				mMenu.Separator()
				if mMenu.Item(a.tr.T("refs.tag_delete")).Disabled(p.Loading).Chosen() {
					a.promptTagDelete(p, m.Name)
				}
			}
		}
		if len(m.Remotes) > 0 {
			mMenu.Separator()
			for _, rm := range m.Remotes {
				if rm.Tracked {
					if mMenu.Item(a.tr.Tf("refs.tag_untrack_remote", rm.Remote)).Disabled(p.Loading).Chosen() {
						a.execTagUntrack(p, rm.Name, rm.Remote)
					}
				} else {
					if mMenu.Item(a.tr.Tf("refs.tag_track_remote", rm.Remote)).Disabled(p.Loading).Chosen() {
						a.execTagTrack(p, rm.Name, rm.Remote)
					}
				}
			}
		}
	})
}

func (a *App) attachBookmarkContextMenu(_ *ui.Context, target ui.Element, p *ProjectUIState, bm jj.Bookmark) {
	target.ContextMenu(func(m *ui.Menu) {
		if m.Item(a.tr.T("refs.switch_title")).Disabled(p.Loading || !bm.Present).Chosen() {
			a.execBookmarkSwitch(p, bm)
		}
		if m.Item(a.tr.T("refs.new_here")).Disabled(p.Loading || !bm.Present).Chosen() {
			a.execNew(p, bm.FullName())
		}
		if !bm.IsRemote() {
			if m.Item(a.tr.T("refs.edit_here")).Disabled(p.Loading || !bm.Present || bm.TargetCommitID == "").Chosen() {
				a.execEdit(p, bm.TargetCommitID)
			}
		}
		if m.Item(a.tr.T("refs.workspace_from_bookmark")).Disabled(p.Loading || !bm.Present).Chosen() {
			target := bm.TargetCommitID
			if target == "" {
				target = bm.FullName()
			}
			label := bm.FullName()
			if short := bm.ShortChangeID(); short != "" {
				label += " (" + short + ")"
			}
			a.openWorkspaceCreateDialog(p, target, label, bm.Name)
		}
		_, selected := p.TrackedGraphBookmarks[bm.FullName()]
		if m.Item(a.tr.T("refs.filter_by")).Checked(selected).Disabled(!bm.Present && !selected).Chosen() {
			a.toggleGraphBookmark(p, bm)
		}

		m.Separator()
		if !bm.IsRemote() {
			if m.Item(a.tr.T("refs.set_selected")).Disabled(p.Loading || p.SelectedCommitID == "").Chosen() {
				a.openBookmarkSetDialog(p, bm.Name, p.SelectedCommitID)
			}
			if m.Item(a.tr.T("refs.advance")).Disabled(p.Loading || p.SelectedCommitID == "").Chosen() {
				a.execBookmarkAdvance(p, []string{bm.Name}, p.SelectedCommitID)
			}
			if m.Item(a.tr.T("refs.rename")).Disabled(p.Loading).Chosen() {
				a.openBookmarkRenameDialog(p, bm.Name)
			}
			if m.Item(a.tr.T("refs.push_bookmark")).Disabled(p.Loading).Chosen() {
				a.openPushDialog(p, bm.Name)
			}
			m.Separator()
			if m.Item(a.tr.T("refs.forget")).Disabled(p.Loading).Chosen() {
				a.promptBookmarkForget(p, bm)
			}
			if m.Item(a.tr.T("refs.delete")).Disabled(p.Loading).Chosen() {
				a.promptBookmarkDelete(p, bm)
			}
		} else {
			if bm.Tracked {
				if m.Item(a.tr.T("refs.untrack")).Disabled(p.Loading).Chosen() {
					a.execBookmarkUntrack(p, bm.Name, bm.Remote)
				}
			} else {
				if m.Item(a.tr.T("refs.track")).Disabled(p.Loading).Chosen() {
					a.execBookmarkTrack(p, bm.Name, bm.Remote)
				}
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
