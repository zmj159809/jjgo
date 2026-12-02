package uiapp

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/jj"
)

func (a *App) renderBookmarkSwitcherButton(c *ui.Context, p *ProjectUIState, scope string) {
	t := c.Theme()
	local := p.localBookmarks()
	label := fmt.Sprintf("%s (%d)", a.tr.T("toolbar.bookmarks"), len(local))
	btn := components.Button(c.Key("bm-switcher-"+scope), "", components.ButtonOutline).
		Padding(t.Space(1), t.Space(2)).
		Children(func() {
			ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
				components.Icon(c, lucide.Bookmark()).Size(14, 14).TextColor(a.theme.Bookmark)
				components.Text(c, label).SingleLine()
				components.Icon(c, lucide.ChevronDown()).Size(12, 12).TextColor(t.TextMuted)
			})
		})
	if btn.Clicked() {
		a.bmSwitchOpen = !a.bmSwitchOpen
	}

	components.Popover(c.Key("bm-switcher-popover-"+scope), btn, &a.bmSwitchOpen, func(panel ui.Element) {
		panel.Width(340).MaxHeight(420).Padding(t.Space(3)).Gap(t.Space(2))
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			components.Icon(c, lucide.Bookmark()).Size(15, 15).TextColor(a.theme.Bookmark)
			components.Text(c, a.tr.T("refs.switch_title")).Bold().SingleLine()
			ui.Spacer(c)
			if components.Button(c.Key("bm-pop-create"), a.tr.T("refs.create"), components.ButtonSecondary).
				Padding(t.Space(0.5), t.Space(1.5)).Disabled(p.Loading).Clicked() {
				a.bmSwitchOpen = false
				target := p.SelectedCommitID
				if target == "" && p.WorkingCopy != nil {
					target = p.WorkingCopy.CommitID
				}
				a.openBookmarkCreateDialog(p, target)
			}
		})

		ui.Column(c).Key("bm-pop-search-wrap").FillWidth().Children(func() {
			components.TextBox(c, &a.bmSwitchSearch, components.TextBoxOptions{
				LeadingIcon: lucide.Search(),
			}).Placeholder(a.tr.T("refs.search_placeholder")).FillWidth().AutoFocus()
		})

		query := strings.ToLower(strings.TrimSpace(a.bmSwitchSearch))
		ui.Scroll(c).FillWidth().Height(260).Gap(t.Space(1)).Children(func() {
			shown := 0
			for _, bm := range p.Bookmarks {
				if query != "" && !strings.Contains(strings.ToLower(bm.FullName()), query) {
					continue
				}
				shown++
				b := bm
				row := components.Button(c.Key("bm-pop-item-"+b.FullName()), "", components.ButtonGhost).
					FillWidth().Padding(t.Space(1), t.Space(1.5)).
					Disabled(p.Loading || !b.Present).
					Children(func() {
						ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
							clr := a.theme.Bookmark
							if b.IsRemote() {
								clr = a.theme.RemoteBookmark
							}
							components.Icon(c, lucide.Bookmark()).Size(13, 13).TextColor(clr)
							components.Text(c, b.FullName()).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
							if b.ShortChangeID() != "" {
								components.Text(c, b.ShortChangeID()).Font(a.theme.MonoFont.Family).TextColor(t.TextMuted).SingleLine()
							}
							if b.IsRemote() {
								tag := a.tr.T("refs.untracked")
								tone := components.BadgeNeutral
								if b.Tracked {
									tag = a.tr.T("refs.tracked")
									tone = components.BadgeAccent
								}
								components.Badge(c, tag, components.BadgeOptions{Tone: tone})
							}
						})
					})
				if row.Clicked() {
					a.bmSwitchOpen = false
					a.execBookmarkSwitch(p, b)
				}
				a.attachBookmarkContextMenu(c, row, p, b)
			}
			if shown == 0 {
				components.Text(c, a.tr.T("refs.empty")).TextColor(t.TextMuted)
			}
		})
	})
}

func (a *App) renderRefsSidebar(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	ui.Column(c).Key("refs-sidebar").Fill().Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Clip().Children(func() {
		ui.Row(c).FillWidth().Padding(t.Space(1.5), t.Space(2)).Gap(t.Space(1.5)).AlignItems(ui.Center).Background(t.Background).Children(func() {
			a.renderDoctor(c, p)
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
		local := filterBookmarks(p.localBookmarks(), query)
		remote := filterBookmarks(p.remoteBookmarks(), query)
		tags := filterTags(p.Tags, query)

		ui.Scroll(c).Fill().Padding(t.Space(1.5)).Gap(t.Space(1.5)).Children(func() {
			a.renderRefGroupHeader(c, "refs-hdr-local", a.tr.T("refs.bookmarks"), len(local), &p.LocalExpanded)
			if p.LocalExpanded {
				if len(local) == 0 {
					components.Text(c, a.tr.T("refs.empty")).TextColor(t.TextMuted).FontSize(12)
				} else {
					for _, bm := range local {
						a.renderBookmarkRow(c, p, bm)
					}
				}
			}

			a.renderRefGroupHeader(c, "refs-hdr-remote", a.tr.T("refs.remotes"), len(remote), &p.RemotesExpanded)
			if p.RemotesExpanded {
				if len(remote) == 0 {
					components.Text(c, a.tr.T("refs.empty")).TextColor(t.TextMuted).FontSize(12)
				} else {
					for _, bm := range remote {
						a.renderBookmarkRow(c, p, bm)
					}
				}
			}

			a.renderRefGroupHeader(c, "refs-hdr-tags", a.tr.T("refs.tags"), len(tags), &p.TagsExpanded)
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

func (a *App) renderRefGroupHeader(c *ui.Context, key, title string, count int, expanded *bool) {
	t := c.Theme()
	btn := components.Button(c.Key(key), "", components.ButtonGhost).
		FillWidth().Padding(t.Space(0.5), t.Space(1)).
		Children(func() {
			ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
				icon := lucide.ChevronRight()
				if *expanded {
					icon = lucide.ChevronDown()
				}
				components.Icon(c, icon).Size(12, 12).TextColor(t.TextMuted)
				components.Text(c, fmt.Sprintf("%s (%d)", title, count)).Bold().FontSize(12).TextColor(t.TextMuted).SingleLine()
			})
		})
	if btn.Clicked() {
		*expanded = !*expanded
	}
}

func (a *App) renderBookmarkRow(c *ui.Context, p *ProjectUIState, bm jj.Bookmark) {
	t := c.Theme()
	isSelectedTarget := bm.TargetCommitID != "" && bm.TargetCommitID == p.SelectedCommitID
	variant := components.ButtonGhost
	if isSelectedTarget {
		variant = components.ButtonSecondary
	}
	row := components.Button(c.Key("ref-bm-"+bm.FullName()), "", variant).
		FillWidth().Padding(t.Space(0.5), t.Space(1.5)).
		Children(func() {
			ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
				clr := a.theme.Bookmark
				if bm.IsRemote() {
					clr = a.theme.RemoteBookmark
				}
				components.Icon(c, lucide.Bookmark()).Size(12, 12).TextColor(clr)
				components.Text(c, bm.FullName()).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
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
		a.jumpToCommit(p, bm.TargetCommitID, bm.FullName())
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
	row := components.Button(c.Key("ref-tag-"+tg.FullName()), "", variant).
		FillWidth().Padding(t.Space(0.5), t.Space(1.5)).
		Children(func() {
			ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
				components.Icon(c, lucide.Tag()).Size(12, 12).TextColor(a.theme.Tag)
				components.Text(c, tg.FullName()).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
				if len(tg.TargetChangeID) >= 8 {
					components.Text(c, tg.TargetChangeID[:8]).Font(a.theme.MonoFont.Family).FontSize(11).TextColor(t.TextMuted).SingleLine()
				}
			})
		})
	if row.Clicked() {
		a.jumpToCommit(p, tg.TargetCommitID, "tags()")
	}
}

func (a *App) attachBookmarkContextMenu(_ *ui.Context, target ui.Element, p *ProjectUIState, bm jj.Bookmark) {
	target.ContextMenu(func(m *ui.Menu) {
		if m.Item(a.tr.T("refs.new_here")).Disabled(p.Loading || !bm.Present).Chosen() {
			a.execNew(p, bm.FullName())
		}
		if !bm.IsRemote() {
			if m.Item(a.tr.T("refs.edit_here")).Disabled(p.Loading || !bm.Present || bm.TargetCommitID == "").Chosen() {
				a.execEdit(p, bm.TargetCommitID)
			}
		}
		if m.Item(a.tr.T("refs.filter_by")).Chosen() {
			p.ActiveView = ViewLog
			p.RevsetPreset = ""
			p.RevsetQuery = "::" + bm.FullName()
			a.RefreshProject(p, false)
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
