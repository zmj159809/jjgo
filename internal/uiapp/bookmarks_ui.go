package uiapp

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/jj"
)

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
	a.setActiveView(p, ViewLog)
	a.RefreshProject(p, false)
}

func (a *App) renderBookmarkRow(c *ui.Context, p *ProjectUIState, bm jj.Bookmark) {
	t := c.Theme()
	_, selected := p.TrackedGraphBookmarks[bm.FullName()]
	variant := components.ButtonGhost
	if selected {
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
