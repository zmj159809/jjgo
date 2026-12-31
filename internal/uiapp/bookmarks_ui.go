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

func (p *ProjectUIState) ensureRefsSignals() {
	ensureSignal(&p.RefsSearchSig, p.RefsSearch)
	ensureSignal(&p.RefsRevSig, 0)
	ensureSignal(&p.WorkspacesExpandedSig, p.WorkspacesExpanded)
	ensureSignal(&p.LocalExpandedSig, p.LocalExpanded)
	ensureSignal(&p.RemotesExpandedSig, p.RemotesExpanded)
	ensureSignal(&p.TagsExpandedSig, p.TagsExpanded)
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
	p.ensureRefsSignals()
	ui.Watch(p.RefsSearchSig.Get, func(v, _ string) { p.RefsSearch = v })
	ui.Watch(p.WorkspacesExpandedSig.Get, func(v, _ bool) { p.WorkspacesExpanded = v })
	ui.Watch(p.LocalExpandedSig.Get, func(v, _ bool) { p.LocalExpanded = v })
	ui.Watch(p.RemotesExpandedSig.Get, func(v, _ bool) { p.RemotesExpanded = v })
	ui.Watch(p.TagsExpandedSig.Get, func(v, _ bool) { p.TagsExpanded = v })

	sidebar := ui.Column().Key("refs-sidebar").Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		style.BorderWidth(1),
		style.Radius(panelRadius),
		style.Overflow(style.Clip),
		style.BorderColor(func() style.Color { return a.currentTheme().SubtleBorder }),
	)
	a.applyGlassPanel(sidebar, func() style.Color { return a.currentTheme().SidebarBg })
	sidebar.Children(func() {
		// 1. 渲染顶部搜索框与新建书签按钮（留在 DynamicOn 之外以保持焦点）。
		a.renderRefsSearchBar(p)
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.Palette.Border))

		// 2. 动态渲染工作区、本地/远端书签与标签分组。
		ui.ScrollView().Style(
			style.Width(style.Fill),
			style.Grow(1),
			style.MinHeight(0),
			style.Dynamic(func() style.Attr {
				t := c.Theme()
				return style.Of(style.Padding(t.Space(1.5)), style.Gap(t.Space(1.5)))
			}),
		).Children(func() {
			type refsRenderKey struct {
				rev     uint64
				query   string
				wsExp   bool
				locExp  bool
				remExp  bool
				tagExp  bool
				loading bool
			}
			ui.DynamicOn(func() refsRenderKey {
				return refsRenderKey{
					rev:     p.RefsRevSig.Get(),
					query:   strings.ToLower(strings.TrimSpace(p.RefsSearchSig.Get())),
					wsExp:   p.WorkspacesExpandedSig.Get(),
					locExp:  p.LocalExpandedSig.Get(),
					remExp:  p.RemotesExpandedSig.Get(),
					tagExp:  p.TagsExpandedSig.Get(),
					loading: p.isLoadingValue(),
				}
			}, func(k refsRenderKey) {
				refs := a.cachedRefsSidebar(p, k.query)
				a.renderRefsWorkspacesSection(p, refs.workspaces)
				a.renderRefsBookmarksSection(p, refs, k.query != "")
				a.renderRefsTagsSection(p, refs.tags)
			})
		})
	})
}

func (a *App) renderRefsSearchBar(p *ProjectUIState) {
	c := ui.Current()
	searchStrip := ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Dynamic(func() style.Attr {
			t := c.Theme()
			attrs := []style.Attr{
				style.Padding(t.Space(1.5), t.Space(2)),
				style.Gap(t.Space(1.5)),
			}
			if !a.glassChrome() {
				attrs = append(attrs, style.Background(t.Surface))
			}
			return style.Of(attrs...)
		}),
	)
	searchStrip.Children(func() {
		ui.Column().Key("refs-search-wrap").Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			uikit.TextInput(p.RefsSearchSig, uikit.TextInputOptions{
				LeadingIcon: icons.Search(),
			}).Placeholder(a.tr.T("refs.search_placeholder")).Style(style.Width(style.Fill))
		})
		uikit.Button("", uikit.ButtonOutline).
			Key("refs-create-btn").
			Style(style.Dynamic(func() style.Attr {
				t := c.Theme()
				return style.Padding(t.Space(0.75), t.Space(1.25))
			})).
			Label(a.tr.T("refs.create")).
			Disabled(p.isLoadingValue).
			Children(func() {
				uikit.Icon(icons.Plus()).Style(style.Width(13), style.Height(13))
			}).
			OnClick(func() {
				target := p.SelectedCommitID
				if target == "" && p.WorkingCopy != nil {
					target = p.WorkingCopy.CommitID
				}
				a.openBookmarkCreateDialog(p, target)
			})
	})
}

func (a *App) renderRefsWorkspacesSection(p *ProjectUIState, workspaces []jj.Workspace) {
	a.renderRefGroupHeaderWithAction("refs-hdr-workspaces", a.tr.T("refs.workspaces"), len(workspaces), p.WorkspacesExpandedSig,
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
	if !p.WorkspacesExpandedSig.Peek() {
		return
	}
	if len(workspaces) == 0 {
		uikit.Text(a.tr.T("refs.workspaces_empty")).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(12))
		return
	}
	for _, ws := range workspaces {
		a.renderWorkspaceRow(p, ws)
	}
}

func (a *App) renderRefsBookmarksSection(p *ProjectUIState, refs *refsSidebarCache, filtering bool) {
	a.renderRefGroupHeader("refs-hdr-local", a.tr.T("refs.bookmarks"), len(refs.local), p.LocalExpandedSig)
	if p.LocalExpandedSig.Peek() {
		if len(refs.local) == 0 {
			uikit.Text(a.tr.T("refs.empty")).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(12))
		} else {
			a.renderBookmarkTree(p, "local:", refs.localTree, 0, filtering)
		}
	}

	a.renderRefGroupHeaderWithAction("refs-hdr-remote", a.tr.T("refs.remotes"), len(refs.remote), p.RemotesExpandedSig,
		"refs-manage-remotes", a.tr.T("remotes.manage"), icons.Link(), func() {
			a.openRemotesDialog(p)
		})
	if p.RemotesExpandedSig.Peek() {
		if len(refs.remote) == 0 {
			uikit.Text(a.tr.T("refs.empty")).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(12))
		} else {
			a.renderBookmarkTree(p, "remote:", refs.remoteTree, 0, filtering)
		}
	}
}

func (a *App) renderRefsTagsSection(p *ProjectUIState, tags []mergedTag) {
	a.renderRefGroupHeaderWithActions("refs-hdr-tags", a.tr.T("refs.tags"), len(tags), p.TagsExpandedSig,
		refHeaderAction{
			key:      "refs-push-tags-btn",
			label:    a.tr.T("refs.tag_push_all"),
			icon:     icons.CloudUpload(),
			disabled: func() bool { return p.isLoadingValue() || len(p.localTags()) == 0 || len(p.Remotes) == 0 },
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
	if !p.TagsExpandedSig.Peek() {
		return
	}
	if len(tags) == 0 {
		uikit.Text(a.tr.T("refs.empty")).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(12))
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
	disabled func() bool
	onAction func()
}

func (a *App) renderRefGroupHeader(key, title string, count int, expanded *ui.Signal[bool]) {
	a.renderRefGroupHeaderWithActions(key, title, count, expanded)
}

func (a *App) renderRefGroupHeaderWithAction(key, title string, count int, expanded *ui.Signal[bool], actionKey, actionLabel string, actionIcon *ui.SVG, onAction func()) {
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

func (a *App) renderRefGroupHeaderWithActions(key, title string, count int, expanded *ui.Signal[bool], actions ...refHeaderAction) {
	c := ui.Current()
	renderToggle := func(fillWidth bool) {
		isExpanded := expanded.Peek()
		btn := uikit.Button("", uikit.ButtonGhost).
			Key(key).
			Style(style.Dynamic(func() style.Attr {
				t := c.Theme()
				return style.Padding(t.Space(0.5), t.Space(1))
			})).
			Children(func() {
				ui.Row().Style(
					style.Width(style.Fill),
					style.Align(style.Center),
					style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
				).Children(func() {
					icon := icons.ChevronRight()
					if isExpanded {
						icon = icons.ChevronDown()
					}
					uikit.Icon(icon).Style(style.Width(12), style.Height(12), style.TextColor(style.Palette.TextMuted))
					uikit.Text(fmt.Sprintf("%s (%d)", title, count)).Style(
						style.FontWeight(style.Bold),
						style.FontSize(12),
						style.TextColor(style.Palette.TextMuted),
						style.SingleLine(true),
						style.Ellipsis("…"),
					)
				})
			})
		if fillWidth {
			btn.Style(style.Width(style.Fill))
		} else {
			btn.Style(style.Grow(1), style.MinWidth(0))
		}
		btn.OnClick(func() {
			expanded.Set(!expanded.Peek())
		})
	}
	if len(actions) == 0 {
		renderToggle(true)
		return
	}
	ui.Row().Key(key+"-row").Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(0.5)) }),
	).Children(func() {
		renderToggle(false)
		for _, act := range actions {
			action := act
			uikit.Button("", uikit.ButtonGhost).
				Key(action.key).
				Style(style.Width(22), style.Height(22), style.Padding(0), style.Align(style.Center), style.Justify(style.Center), style.Radius(4)).
				Label(action.label).
				Tooltip(action.label).
				Disabled(func() bool { return action.disabled != nil && action.disabled() }).
				Children(func() {
					uikit.Icon(action.icon).Style(style.Width(12), style.Height(12), style.TextColor(style.Palette.TextMuted))
				}).
				OnClick(func() {
					if action.onAction != nil {
						action.onAction()
					}
				})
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
	bumpSignal(&p.RefsRevSig)
	if p.activeViewValue() != ViewLog {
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
	mono := func() string { return a.currentTheme().MonoFont.Family }
	isSelectedTarget := ws.TargetCommitID != "" && ws.TargetCommitID == p.SelectedCommitID
	variant := uikit.ButtonGhost
	if isSelectedTarget {
		variant = uikit.ButtonSecondary
	}
	iconClr := func() style.Color {
		if ws.Current {
			return a.currentTheme().WorkingCopy
		}
		return a.currentTheme().Workspace
	}
	tooltip := ws.Name
	if ws.Root != "" {
		tooltip += "\n" + ws.Root
	}
	if summary := ws.TargetSummary(); summary != "" {
		tooltip += "\n" + summary
	}

	ui.Row().Key("ref-ws-row-"+ws.Name).Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(0.5)) }),
	).Children(func() {
		row := uikit.Button("", variant).
			Key("ref-ws-"+ws.Name).
			Style(
				style.Grow(1),
				style.MinWidth(0),
				style.Dynamic(func() style.Attr {
					t := c.Theme()
					return style.Padding(t.Space(0.75), t.Space(1.5))
				}),
			).
			Tooltip(tooltip).
			Children(func() {
				ui.Column().Style(
					style.Width(style.Fill),
					style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(0.25)) }),
				).Children(func() {
					ui.Row().Style(
						style.Width(style.Fill),
						style.Align(style.Center),
						style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
					).Children(func() {
						uikit.Icon(icons.Layers()).Style(style.Width(12), style.Height(12), style.TextColor(iconClr))
						nameAttrs := []style.Attr{style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0)}
						if ws.Current {
							nameAttrs = append(nameAttrs, style.FontWeight(style.Bold))
						}
						uikit.Text(ws.Name).Style(nameAttrs...)
						if ws.Current {
							uikit.Badge(a.tr.T("refs.workspace_current"), uikit.BadgeOptions{
								Tone: uikit.BadgeAccent,
							}).Key("ref-ws-cur-" + ws.Name)
						}
						if shortID := ws.ShortChangeID(); shortID != "" {
							uikit.Text(shortID).Style(style.Font(mono), style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
						}
					})
					if ws.Root != "" {
						uikit.Text(ws.Root).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Width(style.Fill))
					}
				})
			}).
			OnClick(func() {
				if ws.TargetCommitID != "" {
					a.jumpToCommit(p, ws.TargetCommitID, "working_copies()")
				}
			})
		a.attachWorkspaceContextMenu(row, p, ws)
		a.renderWorkspaceRowActions(p, ws)
	})
}

func (a *App) attachWorkspaceContextMenu(target ui.Element, p *ProjectUIState, ws jj.Workspace) {
	c := ui.Current()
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
				c.WriteClipboard(ws.Root)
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
			m.Item(a.tr.T("refs.workspace_delete")).Disabled(p.isLoadingValue()).OnClick(func() {
				a.promptWorkspaceDelete(p, ws)
			})
		}
	})
}

func (a *App) renderWorkspaceRowActions(p *ProjectUIState, ws jj.Workspace) {
	iconBtnStyle := style.Of(style.Width(22), style.Height(22), style.Padding(0), style.Align(style.Center), style.Justify(style.Center), style.Radius(4))
	if !ws.Current && ws.Root != "" {
		uikit.Button("", uikit.ButtonGhost).
			Key("ref-ws-open-"+ws.Name).
			Style(iconBtnStyle).
			Label(a.tr.T("refs.workspace_open_tab") + " " + ws.Name).
			Tooltip(a.tr.T("refs.workspace_open_tab")).
			Children(func() {
				uikit.Icon(icons.ExternalLink()).Style(style.Width(12), style.Height(12), style.TextColor(style.Palette.TextMuted))
			}).
			OnClick(func() {
				a.OpenDirectory(ws.Root)
			})
	}
	if canDeleteWorkspace(ws) {
		uikit.Button("", uikit.ButtonGhost).
			Key("ref-ws-del-"+ws.Name).
			Style(iconBtnStyle).
			Label(a.tr.T("refs.workspace_delete") + " " + ws.Name).
			Tooltip(a.tr.T("refs.workspace_delete")).
			Disabled(p.isLoadingValue).
			Children(func() {
				uikit.Icon(icons.Trash()).Style(style.Width(12), style.Height(12), style.TextColor(style.Palette.Danger))
			}).
			OnClick(func() {
				a.promptWorkspaceDelete(p, ws)
			})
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
	for _, name := range names {
		key := prefix + name + "/"
		collapsed := !filtering && p.CollapsedBookmarkFolders[key]
		uikit.Button("", uikit.ButtonGhost).
			Key("bookmark-folder-"+key).
			Style(
				style.Width(style.Fill),
				style.Dynamic(func() style.Attr {
					t := c.Theme()
					return style.Padding(t.Space(0.5), t.Space(1.5))
				}),
			).
			Label(name).
			Children(func() {
				ui.Row().Style(
					style.Width(style.Fill),
					style.Align(style.Center),
					style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
				).Children(func() {
					if depth > 0 {
						ui.Box().Style(
							style.NoShrink(true),
							style.Width(func() float32 { return float32(depth) * c.Theme().Space(3) }),
						)
					}
					chevron := icons.ChevronDown()
					if collapsed {
						chevron = icons.ChevronRight()
					}
					uikit.Icon(chevron).Style(style.Width(12), style.Height(12))
					uikit.Icon(icons.Folder()).Style(style.Width(13), style.Height(13), style.TextColor(style.Palette.TextMuted))
					uikit.Text(name).Style(style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
				})
			}).
			OnClick(func() {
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
				bumpSignal(&p.RefsRevSig)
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
	mono := func() string { return a.currentTheme().MonoFont.Family }
	_, selected := p.TrackedGraphBookmarks[bm.FullName()]
	variant := uikit.ButtonGhost
	if selected {
		variant = uikit.ButtonSecondary
	}
	row := uikit.Button("", variant).
		Key("ref-bm-"+bm.FullName()).
		Style(
			style.Width(style.Fill),
			style.Dynamic(func() style.Attr {
				t := c.Theme()
				return style.Padding(t.Space(0.5), t.Space(1.5))
			}),
		).
		Tooltip(bm.FullName()).
		Children(func() {
			ui.Row().Style(
				style.Width(style.Fill),
				style.Align(style.Center),
				style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
			).Children(func() {
				if depth > 0 {
					ui.Box().Style(
						style.NoShrink(true),
						style.Width(func() float32 { return float32(depth) * c.Theme().Space(3) }),
					)
				}
				clr := func() style.Color {
					if bm.IsRemote() {
						return a.currentTheme().RemoteBookmark
					}
					return a.currentTheme().Bookmark
				}
				uikit.Icon(icons.Bookmark()).Style(style.Width(12), style.Height(12), style.TextColor(clr))
				uikit.Text(label).Style(style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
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
						uikit.Icon(icons.Check()).Style(style.Width(11), style.Height(11), style.TextColor(func() style.Color { return a.currentTheme().Bookmark }))
					}
				} else if bm.ShortChangeID() != "" {
					uikit.Text(bm.ShortChangeID()).Style(style.Font(mono), style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
				}
			})
		}).
		OnClick(func() {
			a.toggleGraphBookmark(p, bm)
		})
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
	mono := func() string { return a.currentTheme().MonoFont.Family }
	isSelectedTarget := m.matchesTargetCommit(p.SelectedCommitID)
	variant := uikit.ButtonGhost
	if isSelectedTarget {
		variant = uikit.ButtonSecondary
	}
	iconClr := func() style.Color {
		if m.locationKind() == tagLocationRemoteOnly && !m.isLocalDeleted() {
			return a.currentTheme().RemoteBookmark
		}
		return a.currentTheme().Tag
	}
	ui.Row().Key("ref-tag-row-"+m.Name).Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(0.5)) }),
	).Children(func() {
		row := uikit.Button("", variant).
			Key("ref-tag-"+m.Name).
			Style(
				style.Grow(1),
				style.MinWidth(0),
				style.Dynamic(func() style.Attr {
					t := c.Theme()
					return style.Padding(t.Space(0.75), t.Space(1.5))
				}),
			).
			Tooltip(a.tagRowTooltip(m)).
			Children(func() {
				ui.Column().Style(
					style.Width(style.Fill),
					style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(0.5)) }),
				).Children(func() {
					ui.Row().Style(
						style.Width(style.Fill),
						style.Align(style.Center),
						style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
					).Children(func() {
						uikit.Icon(icons.Tag()).Style(style.Width(12), style.Height(12), style.TextColor(iconClr))
						uikit.Text(m.Name).Style(style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
						if shortID := m.primaryShortChangeID(); shortID != "" {
							uikit.Text(shortID).Style(style.Font(mono), style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
						}
					})
					a.renderMergedTagBadges(m)
				})
			}).
			OnClick(func() {
				if target := m.primaryTargetCommitID(); target != "" {
					a.jumpToCommit(p, target, "tags()")
				}
			})
		a.attachMergedTagContextMenu(row, p, m)
		a.renderMergedTagActions(p, m)
	})
}

func (a *App) renderMergedTagBadges(m mergedTag) {
	c := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
	).Children(func() {
		if m.hasConflict() {
			uikit.Badge(a.tr.T("badge.conflict"), uikit.BadgeOptions{
				Tone: uikit.BadgeDanger,
			}).Key("ref-tag-conflict-" + m.Name)
		}
		if m.isLocalDeleted() {
			uikit.Badge(a.tr.T("refs.deleted_local"), uikit.BadgeOptions{
				Tone: uikit.BadgeWarning,
			}).Key("ref-tag-deleted-" + m.Name)
			if len(m.Remotes) > 0 {
				uikit.Badge(a.tr.T("refs.tag_scope_remote"), uikit.BadgeOptions{
					Tone: uikit.BadgeAccent,
					Icon: icons.Cloud(),
				}).Key("ref-tag-scope-" + m.Name)
			}
		} else {
			switch m.locationKind() {
			case tagLocationBoth:
				if m.isSyncedWithRemotes() {
					uikit.Badge(a.tr.T("refs.tag_scope_both"), uikit.BadgeOptions{
						Tone: uikit.BadgeSuccess,
						Icon: icons.CloudCheck(),
					}).Key("ref-tag-scope-" + m.Name)
				} else {
					uikit.Badge(a.tr.T("refs.tag_scope_both"), uikit.BadgeOptions{
						Tone: uikit.BadgeWarning,
						Icon: icons.CloudAlert(),
					}).Key("ref-tag-scope-" + m.Name)
				}
			case tagLocationRemoteOnly:
				uikit.Badge(a.tr.T("refs.tag_scope_remote"), uikit.BadgeOptions{
					Tone: uikit.BadgeAccent,
					Icon: icons.Cloud(),
				}).Key("ref-tag-scope-" + m.Name)
			default:
				uikit.Badge(a.tr.T("refs.tag_scope_local"), uikit.BadgeOptions{
					Tone: uikit.BadgeNeutral,
					Icon: icons.Laptop(),
				}).Key("ref-tag-scope-" + m.Name)
			}
		}
		if len(m.Remotes) > 0 {
			remotesText := strings.Join(m.remoteNames(), ", ")
			remotesClr := style.Palette.TextMuted
			if m.locationKind() == tagLocationBoth && !m.isSyncedWithRemotes() {
				remotesText += " · " + a.tr.T("refs.tag_unsynced")
				remotesClr = style.Palette.Warning
			}
			uikit.Text(remotesText).Style(style.FontSize(11), style.TextColor(remotesClr), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
		}
	})
}

func (a *App) renderMergedTagActions(p *ProjectUIState, m mergedTag) {
	iconBtnStyle := style.Of(style.Width(22), style.Height(22), style.Padding(0), style.Align(style.Center), style.Justify(style.Center), style.Radius(4))
	if m.Local != nil {
		tagName := m.Name
		uikit.Button("", uikit.ButtonGhost).
			Key("ref-tag-push-"+tagName).
			Style(iconBtnStyle).
			Label(a.tr.T("refs.tag_push") + " " + tagName).
			Tooltip(a.tr.T("refs.tag_push")).
			Disabled(func() bool { return p.isLoadingValue() || len(p.Remotes) == 0 }).
			Children(func() {
				uikit.Icon(icons.CloudUpload()).Style(style.Width(12), style.Height(12), style.TextColor(style.Palette.TextMuted))
			}).
			OnClick(func() {
				a.openPushTagDialog(p, tagName)
			})
	}

	if m.hasLocalPresent() {
		tagName := m.Name
		uikit.Button("", uikit.ButtonGhost).
			Key("ref-tag-del-"+tagName).
			Style(iconBtnStyle).
			Label(a.tr.T("refs.tag_delete") + " " + tagName).
			Tooltip(a.tr.T("refs.tag_delete")).
			Disabled(p.isLoadingValue).
			Children(func() {
				uikit.Icon(icons.Trash()).Style(style.Width(12), style.Height(12), style.TextColor(style.Palette.Danger))
			}).
			OnClick(func() {
				a.promptTagDelete(p, tagName)
			})
	}
}

func (a *App) attachMergedTagContextMenu(target ui.Element, p *ProjectUIState, m mergedTag) {
	target.ContextMenu(func(mMenu *ui.Menu) {
		targetCommitID := m.primaryTargetCommitID()
		mMenu.Item(a.tr.T("refs.new_here")).Disabled(p.isLoadingValue() || targetCommitID == "").OnClick(func() {
			a.execNew(p, targetCommitID)
		})
		if m.Local != nil {
			mMenu.Item(a.tr.T("refs.tag_push")).Disabled(p.isLoadingValue() || len(p.Remotes) == 0).OnClick(func() {
				a.openPushTagDialog(p, m.Name)
			})
			if m.Local.Present {
				mMenu.Separator()
				mMenu.Item(a.tr.T("refs.tag_delete")).Disabled(p.isLoadingValue()).OnClick(func() {
					a.promptTagDelete(p, m.Name)
				})
			}
		}
		if len(m.Remotes) > 0 {
			mMenu.Separator()
			for _, rm := range m.Remotes {
				rm := rm
				if rm.Tracked {
					mMenu.Item(a.tr.Tf("refs.tag_untrack_remote", rm.Remote)).Disabled(p.isLoadingValue()).OnClick(func() {
						a.execTagUntrack(p, rm.Name, rm.Remote)
					})
				} else {
					mMenu.Item(a.tr.Tf("refs.tag_track_remote", rm.Remote)).Disabled(p.isLoadingValue()).OnClick(func() {
						a.execTagTrack(p, rm.Name, rm.Remote)
					})
				}
			}
		}
	})
}

func (a *App) attachBookmarkContextMenu(target ui.Element, p *ProjectUIState, bm jj.Bookmark) {
	target.ContextMenu(func(m *ui.Menu) {
		m.Item(a.tr.T("refs.switch_title")).Disabled(p.isLoadingValue() || !bm.Present).OnClick(func() {
			a.execBookmarkSwitch(p, bm)
		})
		m.Item(a.tr.T("refs.new_here")).Disabled(p.isLoadingValue() || !bm.Present).OnClick(func() {
			a.execNew(p, bm.FullName())
		})
		if !bm.IsRemote() {
			m.Item(a.tr.T("refs.edit_here")).Disabled(p.isLoadingValue() || !bm.Present || bm.TargetCommitID == "").OnClick(func() {
				a.execEdit(p, bm.TargetCommitID)
			})
		}
		m.Item(a.tr.T("refs.workspace_from_bookmark")).Disabled(p.isLoadingValue() || !bm.Present).OnClick(func() {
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
			m.Item(a.tr.T("refs.set_selected")).Disabled(p.isLoadingValue() || p.SelectedCommitID == "").OnClick(func() {
				a.openBookmarkSetDialog(p, bm.Name, p.SelectedCommitID)
			})
			m.Item(a.tr.T("refs.advance")).Disabled(p.isLoadingValue() || p.SelectedCommitID == "").OnClick(func() {
				a.execBookmarkAdvance(p, []string{bm.Name}, p.SelectedCommitID)
			})
			m.Item(a.tr.T("refs.rename")).Disabled(p.isLoadingValue()).OnClick(func() {
				a.openBookmarkRenameDialog(p, bm.Name)
			})
			m.Item(a.tr.T("refs.push_bookmark")).Disabled(p.isLoadingValue()).OnClick(func() {
				a.openPushDialog(p, bm.Name)
			})
			m.Separator()
			m.Item(a.tr.T("refs.forget")).Disabled(p.isLoadingValue()).OnClick(func() {
				a.promptBookmarkForget(p, bm)
			})
			m.Item(a.tr.T("refs.delete")).Disabled(p.isLoadingValue()).OnClick(func() {
				a.promptBookmarkDelete(p, bm)
			})
		} else {
			if bm.Tracked {
				m.Item(a.tr.T("refs.untrack")).Disabled(p.isLoadingValue()).OnClick(func() {
					a.execBookmarkUntrack(p, bm.Name, bm.Remote)
				})
			} else {
				m.Item(a.tr.T("refs.track")).Disabled(p.isLoadingValue()).OnClick(func() {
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
