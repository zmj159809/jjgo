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

func (a *App) renderRefsSidebar(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	ui.Column(c).Key("refs-sidebar").Fill().Background(a.theme.SidebarBg).Border(1, a.theme.SubtleBorder).Radius(t.Radius).Clip().Children(func() {
		ui.Row(c).FillWidth().Padding(t.Space(1.5), t.Space(2)).Gap(t.Space(1.5)).AlignItems(ui.Center).Background(t.Surface).Children(func() {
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

		ui.Box(c).FillWidth().Height(1).Background(t.Border)

		query := strings.ToLower(strings.TrimSpace(p.RefsSearch))
		workspaces := filterWorkspaces(p.Workspaces, query)
		local := filterBookmarks(p.localBookmarks(), query)
		remote := filterBookmarks(p.visibleRemoteBookmarks(a.cfg.HideGitTrackingRefs), query)
		tags := filterTags(p.visibleTags(a.cfg.HideGitTrackingRefs), query)

		ui.Scroll(c).Fill().Padding(t.Space(1.5)).Gap(t.Space(1.5)).Children(func() {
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
			if p.WorkspacesExpanded {
				if len(workspaces) == 0 {
					components.Text(c, a.tr.T("refs.workspaces_empty")).TextColor(t.TextMuted).FontSize(12)
				} else {
					for _, ws := range workspaces {
						a.renderWorkspaceRow(c, p, ws)
					}
				}
			}

			a.renderRefGroupHeader(c, "refs-hdr-local", a.tr.T("refs.bookmarks"), len(local), &p.LocalExpanded)
			if p.LocalExpanded {
				if len(local) == 0 {
					components.Text(c, a.tr.T("refs.empty")).TextColor(t.TextMuted).FontSize(12)
				} else {
					a.renderBookmarkTree(c, p, "local:", buildBookmarkTree(local), 0, query != "")
				}
			}

			a.renderRefGroupHeaderWithAction(c, "refs-hdr-remote", a.tr.T("refs.remotes"), len(remote), &p.RemotesExpanded,
				"refs-manage-remotes", a.tr.T("remotes.manage"), lucide.Link(), func() {
					a.openRemotesDialog(p)
				})
			if p.RemotesExpanded {
				if len(remote) == 0 {
					components.Text(c, a.tr.T("refs.empty")).TextColor(t.TextMuted).FontSize(12)
				} else {
					a.renderBookmarkTree(c, p, "remote:", buildBookmarkTree(remote), 0, query != "")
				}
			}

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
			if p.TagsExpanded {
				if len(tags) == 0 {
					components.Text(c, a.tr.T("refs.empty")).TextColor(t.TextMuted).FontSize(12)
				} else {
					for _, tg := range tags {
						a.renderTagRow(c, p, tg)
					}
				}
			}
		})
	})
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
	ui.Row(c.Key(key+"-row")).FillWidth().Gap(t.Space(0.5)).AlignItems(ui.Center).Children(func() {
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

	ui.Row(c.Key("ref-ws-row-"+ws.Name)).FillWidth().Gap(t.Space(0.5)).AlignItems(ui.Center).Children(func() {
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
		row.ContextMenu(func(m *ui.Menu) {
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
	})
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
					components.Badge(c, a.tr.T("refs.deleted_local"), components.BadgeOptions{Tone: components.BadgeWarning})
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

func (a *App) renderTagRow(c *ui.Context, p *ProjectUIState, tg jj.Tag) {
	t := c.Theme()
	isSelectedTarget := tg.TargetCommitID != "" && tg.TargetCommitID == p.SelectedCommitID
	variant := components.ButtonGhost
	if isSelectedTarget {
		variant = components.ButtonSecondary
	}
	isLocal := !tg.IsRemote()
	ui.Row(c.Key("ref-tag-row-"+tg.FullName())).FillWidth().Gap(t.Space(0.5)).AlignItems(ui.Center).Children(func() {
		row := components.Button(c.Key("ref-tag-"+tg.FullName()), "", variant).
			Grow(1).MinWidth(0).Padding(t.Space(0.5), t.Space(1.5)).
			Children(func() {
				ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
					components.Icon(c, lucide.Tag()).Size(12, 12).TextColor(a.theme.Tag)
					components.Text(c, tg.FullName()).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
					if !tg.Present {
						components.Badge(c, a.tr.T("refs.deleted_local"), components.BadgeOptions{Tone: components.BadgeWarning})
					} else if tg.Conflict {
						components.Badge(c, a.tr.T("badge.conflict"), components.BadgeOptions{Tone: components.BadgeDanger})
					} else if tg.IsRemote() {
						if tg.Tracked {
							components.Icon(c, lucide.Check()).Size(11, 11).TextColor(a.theme.Tag)
						}
					} else if len(tg.TargetChangeID) >= 8 {
						components.Text(c, tg.TargetChangeID[:8]).Font(a.theme.MonoFont.Family).FontSize(11).TextColor(t.TextMuted).SingleLine()
					}
				})
			})
		if row.Clicked() {
			a.jumpToCommit(p, tg.TargetCommitID, "tags()")
		}
		a.attachTagContextMenu(row, p, tg)

		if isLocal {
			tagName := tg.Name
			pushBtn := components.Button(c.Key("ref-tag-push-"+tg.FullName()), "", components.ButtonGhost).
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

		if isLocal && tg.Present {
			tagName := tg.Name
			delBtn := components.Button(c.Key("ref-tag-del-"+tg.FullName()), "", components.ButtonGhost).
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
	})
}

func (a *App) attachTagContextMenu(target ui.Element, p *ProjectUIState, tg jj.Tag) {
	target.ContextMenu(func(m *ui.Menu) {
		if m.Item(a.tr.T("refs.new_here")).Disabled(p.Loading || tg.TargetCommitID == "").Chosen() {
			a.execNew(p, tg.TargetCommitID)
		}
		if !tg.IsRemote() {
			if m.Item(a.tr.T("refs.tag_push")).Disabled(p.Loading || len(p.Remotes) == 0).Chosen() {
				a.openPushTagDialog(p, tg.Name)
			}
			if tg.Present {
				m.Separator()
				if m.Item(a.tr.T("refs.tag_delete")).Disabled(p.Loading).Chosen() {
					a.promptTagDelete(p, tg.Name)
				}
			}
		} else {
			m.Separator()
			if tg.Tracked {
				if m.Item(a.tr.T("refs.tag_untrack")).Disabled(p.Loading).Chosen() {
					a.execTagUntrack(p, tg.Name, tg.Remote)
				}
			} else {
				if m.Item(a.tr.T("refs.tag_track")).Disabled(p.Loading).Chosen() {
					a.execTagTrack(p, tg.Name, tg.Remote)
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

func filterTags(items []jj.Tag, query string) []jj.Tag {
	if query == "" {
		return items
	}
	var out []jj.Tag
	for _, tg := range items {
		if strings.Contains(strings.ToLower(tg.FullName()), query) {
			out = append(out, tg)
		}
	}
	return out
}
