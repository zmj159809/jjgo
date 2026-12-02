package uiapp

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/branding"
	"jjgo/internal/jj"
	"jjgo/internal/review"
)

func (a *App) renderWelcomeView(c *ui.Context) {
	t := c.Theme()
	ui.Scroll(c.Key("welcome-view")).Fill().Children(func() {
		ui.Column(c.Key("welcome-layout")).FillWidth().AlignItems(ui.Center).Padding(t.Space(14), t.Space(4)).Children(func() {
			ui.Column(c.Key("welcome-card")).FillWidth().MaxWidth(584).Padding(t.Space(6)).Gap(t.Space(4)).
				Background(t.Surface).Border(1, t.Border).Radius(t.Radius * 2).Children(func() {
				ui.Image(c, branding.Mark()).Size(50, 50)
				ui.Column(c).Gap(t.Space(1.25)).Children(func() {
					components.Text(c, a.tr.T("welcome.heading")).Bold().FontSize(24)
					components.Text(c, a.tr.T("welcome.desc")).TextColor(t.TextMuted)
				})
				ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
					components.Button(c.Key("welcome-open"), a.tr.T("welcome.open_btn"), components.ButtonPrimary).
						KeyShortcuts(ui.Ctrl, ui.KeyO).OnClick(a.promptOpenDirectory)
					components.Text(c, "Ctrl+O").Font(a.theme.MonoFont.Family).FontSize(12).TextColor(t.TextMuted)
				})

				ui.Box(c).FillWidth().Height(1).Background(t.Border)

				components.Text(c, a.tr.T("welcome.recent")).Bold().FontSize(13)
				if len(a.cfg.Projects) == 0 {
					components.Text(c, a.tr.T("welcome.no_recent")).TextColor(t.TextMuted)
				} else {
					ui.Column(c).FillWidth().Gap(t.Space(1.5)).Children(func() {
						for i, proj := range a.cfg.Projects {
							if i >= 6 {
								break
							}
							pr := proj
							components.Button(c.Key("recent-"+pr.ID), "", components.ButtonGhost).
								Label(pr.Name+": "+pr.Path).FillWidth().Padding(t.Space(1.25), t.Space(1.5)).
								Children(func() {
									ui.Row(c).FillWidth().Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
										components.Icon(c, lucide.FolderGit2()).Size(17, 17).TextColor(t.Accent)
										ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(0.25)).Children(func() {
											components.Text(c, pr.Name).Bold().SingleLine().Ellipsis("…")
											components.Text(c, pr.Path).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
										})
										components.Icon(c, lucide.ChevronRight()).Size(14, 14).TextColor(t.TextMuted)
									})
								}).OnClick(func() { a.OpenDirectory(pr.Path) })
						}
					})
				}
			})
		})
	})
}

func (a *App) renderLogView(c *ui.Context, p *ProjectUIState) {
	ui.SplitPercent(c.Key("log-refs-split"), &p.RefsSplitRatio, func() {
		a.renderRefsSidebar(c, p)
	}, func() {
		ui.SplitPercent(c.Key("log-main-split"), &p.LogSplitRatio, func() {
			a.renderLogCenterPane(c, p)
		}, func() {
			a.renderLogRightPane(c, p)
		}).SplitReset(56).Fill()
	}).SplitReset(20).Fill()
}

func (a *App) renderLogCenterPane(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	ui.Column(c).Key("log-left-pane").Fill().Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Clip().Children(func() {
		// Search / Revset bar + presets + review filter chips
		ui.Column(c).FillWidth().Padding(t.Space(2)).Gap(t.Space(1.5)).Background(t.Background).Children(func() {
			ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Key("revset-search-wrap").Grow(1).MinWidth(0).Children(func() {
					inp := components.TextBox(c, &p.RevsetQuery, components.TextBoxOptions{
						LeadingIcon: lucide.Search(),
					}).Placeholder(a.tr.T("log.search_placeholder")).FillWidth()
					if inp.Submitted() {
						p.RevsetPreset = ""
						a.RefreshProject(p, false)
					}
				})
				if p.RevsetQuery != "" {
					if components.Button(c, a.tr.T("log.search_clear"), components.ButtonGhost).Padding(t.Space(1), t.Space(2)).Clicked() {
						p.RevsetQuery = ""
						p.RevsetPreset = "default"
						a.RefreshProject(p, false)
					}
				}
			})

			ui.Row(c).FillWidth().Gap(t.Space(1)).Wrap().AlignItems(ui.Center).Children(func() {
				presets := []struct {
					id     string
					revset string
					label  string
				}{
					{"default", "", a.tr.T("log.preset.default")},
					{"all", "all()", a.tr.T("log.preset.all")},
					{"mine", "mine()", a.tr.T("log.preset.mine")},
					{"conflicts", "conflicts()", a.tr.T("log.preset.conflicts")},
				}
				for _, pr := range presets {
					variant := components.ButtonOutline
					if p.RevsetPreset == pr.id {
						variant = components.ButtonSecondary
					}
					if components.Button(c.Key("preset-"+pr.id), pr.label, variant).Padding(t.Space(0.5), t.Space(1.75)).Clicked() {
						p.RevsetPreset = pr.id
						p.RevsetQuery = pr.revset
						a.RefreshProject(p, false)
					}
				}

				ui.Box(c).Width(1).Height(16).Background(t.Border)

				reviewFilters := []struct {
					id    string
					label string
				}{
					{"all", a.tr.T("review.filter.all")},
					{"others", a.tr.T("review.filter.others")},
					{"unreviewed", a.tr.T("review.filter.unreviewed")},
					{"pending", a.tr.T("review.filter.pending")},
					{"confirmed", a.tr.T("review.filter.confirmed")},
					{"stale", a.tr.T("review.filter.stale")},
				}
				for _, rf := range reviewFilters {
					variant := components.ButtonGhost
					if p.ReviewFilter == rf.id || (p.ReviewFilter == "" && rf.id == "all") {
						variant = components.ButtonSecondary
					}
					if components.Button(c.Key("rev-filter-"+rf.id), rf.label, variant).Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
						p.ReviewFilter = rf.id
					}
				}
				if p.GitRefBackend != nil {
					pushReviews := components.Button(c.Key("rev-sync-btn"), a.tr.T("review.sync_button"), components.ButtonOutline).
						Padding(t.Space(0.5), t.Space(1.5)).Disabled(p.Loading || p.ReviewBusy || p.ReviewStore == nil || len(p.Remotes) == 0)
					if len(p.Remotes) == 0 {
						pushReviews.Tooltip(a.tr.T("review.push_no_remote"))
					}
					pushReviews.OnClick(func() { a.pushReviewRecords(p) })
				}
			})

			// Compare Base pinned or 2-row multi-selection action banner
			if cmpFrom, cmpTo, ok := p.selectedCompareRevisions(); ok {
				ui.Row(c).Key("multi-sel-banner").FillWidth().Padding(t.Space(1), t.Space(2)).Gap(t.Space(2)).
					AlignItems(ui.Center).Background(t.Surface).Border(1, t.Accent).Radius(t.Radius).Children(func() {
					components.Text(c, fmt.Sprintf("%s %s ↔ %s", a.tr.T("compare.selected_banner"), cmpFrom.DisplayChangeID(), cmpTo.DisplayChangeID())).
						FontSize(12).Bold().Grow(1).MinWidth(0)
					if components.Button(c.Key("banner-compare-2"), a.tr.T("compare.selected_compare"), components.ButtonPrimary).
						Padding(t.Space(0.5), t.Space(1.75)).Clicked() {
						a.openCompare(p, cmpFrom.CommitID, cmpTo.CommitID)
					}
					if components.Button(c.Key("banner-merge-2"), a.tr.T("compare.selected_merge"), components.ButtonOutline).
						Padding(t.Space(0.5), t.Space(1.75)).Clicked() {
						a.openMergeDialog(p, cmpFrom.CommitID, cmpTo.CommitID)
					}
				})
			} else if p.CompareBaseCommitID != "" {
				ui.Row(c).Key("pinned-base-banner").FillWidth().Padding(t.Space(0.75), t.Space(2)).Gap(t.Space(2)).
					AlignItems(ui.Center).Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Children(func() {
					components.Text(c, a.tr.Tf("compare.base_pinned", p.CompareBaseLabel)).FontSize(12).TextColor(t.TextMuted).Grow(1).MinWidth(0)
					if p.SelectedCommitID != "" && p.SelectedCommitID != p.CompareBaseCommitID {
						if components.Button(c.Key("banner-cmp-base"), a.tr.T("compare.with_base"), components.ButtonOutline).
							Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
							a.openCompare(p, p.CompareBaseCommitID, p.SelectedCommitID)
						}
					}
					if components.Button(c.Key("banner-clear-base"), a.tr.T("log.search_clear"), components.ButtonGhost).
						Padding(t.Space(0.5), t.Space(1.25)).Clicked() {
						p.CompareBaseCommitID = ""
						p.CompareBaseLabel = ""
					}
				})
			}
		})

		ui.Box(c).FillWidth().Height(1).Background(t.Border)

		visRevs, visGraph := p.visibleLogRevisions(a.cfg.SelfEmailAliases)
		if len(visRevs) == 0 {
			ui.Column(c).Fill().Center().Padding(t.Space(4)).Children(func() {
				components.Text(c, a.tr.T("log.empty_revs")).TextColor(t.TextMuted)
			})
			return
		}

		p.LogList.RowHeight = 28
		p.LogList.Selected = &p.SelectedRow
		p.LogList.Selection = &p.LogSelection
		p.LogList.Key = func(row int) any {
			return visRevs[row].CommitID
		}
		graphW := graphColumnWidth(visGraph)
		cols := []ui.TableColumn{
			{ID: "graph", Title: a.tr.T("log.col.graph"), Width: graphW, MinWidth: 52, MaxWidth: 180},
			{ID: "change", Title: a.tr.T("log.col.change"), Width: 90, MinWidth: 74},
			{ID: "summary", Title: a.tr.T("log.col.summary")},
			{ID: "author", Title: a.tr.T("log.col.author"), Width: 110, MinWidth: 70},
			{ID: "time", Title: a.tr.T("log.col.time"), Width: 130, MinWidth: 90},
		}

		tbl := ui.Table(c, &p.LogList, cols, len(visRevs), func(row, col int) {
			rev := visRevs[row]
			switch col {
			case 0:
				var gr jj.GraphRow
				if row < len(visGraph) {
					gr = visGraph[row]
				}
				th := a.theme
				ui.Box(c).Fill().Draw(func(painter *ui.Painter, bounds ui.Rect) {
					drawGraphCell(painter, bounds, gr, th)
				})
			case 1:
				cid := rev.DisplayChangeID()
				clr := t.Text
				if rev.CurrentWorkingCopy {
					clr = a.theme.WorkingCopy
				} else if rev.Immutable {
					clr = a.theme.Immutable
				}
				el := components.Text(c, cid).Font(a.theme.MonoFont.Family).TextColor(clr).SingleLine()
				if rev.CurrentWorkingCopy {
					el.Bold()
				}
			case 2:
				a.renderLogSummaryCell(c, p, rev)
			case 3:
				author := rev.AuthorName
				if author == "" {
					author = rev.AuthorEmail
				}
				components.Text(c, author).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
			case 4:
				components.Text(c, shortTime(rev.AuthorTime)).Font(a.theme.MonoFont.Family).TextColor(t.TextMuted).SingleLine()
			}
		}).Fill()

		if tbl.Changed() && p.SelectedRow >= 0 && p.SelectedRow < len(visRevs) {
			a.onSelectLogRevision(p, p.SelectedRow, visRevs[p.SelectedRow])
		}

		if selRev := p.selectedRevision(); selRev != nil {
			r := *selRev
			components.ContextMenu(c, tbl, func(m *components.Menu) {
				if m.Item(a.tr.T("detail.action.new")).Disabled(p.Loading).Chosen() {
					a.execNew(p, r.CommitID)
				}
				if m.Item(a.tr.T("detail.action.edit")).Disabled(p.Loading || r.Immutable || r.CurrentWorkingCopy).Chosen() {
					a.execEdit(p, r.CommitID)
				}
				if m.Item(a.tr.T("detail.action.describe")).Disabled(p.Loading || r.Immutable).Chosen() {
					a.openDescribeDialog(p, r)
				}
				m.Separator()
				if m.Item(a.tr.T("compare.with_parent")).Disabled(len(r.Parents) == 0).Chosen() {
					a.openCompare(p, r.Parents[0], r.CommitID)
				}
				if m.Item(a.tr.T("compare.set_base")).Chosen() {
					p.CompareBaseCommitID = r.CommitID
					p.CompareBaseLabel = r.DisplayChangeID()
				}
				if p.CompareBaseCommitID != "" && p.CompareBaseCommitID != r.CommitID {
					if m.Item(a.tr.T("compare.with_base")).Chosen() {
						a.openCompare(p, p.CompareBaseCommitID, r.CommitID)
					}
				}
				m.Separator()
				if m.Item(a.tr.T("action.squash")).Disabled(p.Loading || r.Immutable || r.Root).Chosen() {
					a.openSquashDialog(p, r, nil)
				}
				if m.Item(a.tr.T("action.split")).Disabled(p.Loading || r.Immutable || r.Root).Chosen() {
					a.openSplitDialog(p, r, nil)
				}
				if m.Item(a.tr.T("action.rebase")).Disabled(p.Loading || r.Immutable || r.Root).Chosen() {
					a.openRebaseDialog(p, r)
				}
				if m.Item(a.tr.T("action.duplicate")).Disabled(p.Loading || r.Root).Chosen() {
					a.execDuplicate(p, r.CommitID)
				}
				if m.Item(a.tr.T("action.absorb")).Disabled(p.Loading || r.Immutable || r.Root).Chosen() {
					a.execAbsorb(p, r.CommitID)
				}
				m.Separator()
				if m.Item(a.tr.T("refs.create")).Disabled(p.Loading).Chosen() {
					a.openBookmarkCreateDialog(p, r.CommitID)
				}
				if m.Item(a.tr.T("refs.advance")).Disabled(p.Loading).Chosen() {
					a.execBookmarkAdvance(p, nil, r.CommitID)
				}
				m.Separator()
				if m.Item(a.tr.T("detail.action.abandon")).Disabled(p.Loading || r.Immutable || r.Root).Chosen() {
					a.promptAbandon(p, r)
				}
			})
		}
	})
}

func (a *App) renderLogSummaryCell(c *ui.Context, p *ProjectUIState, rev jj.Revision) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Clip().Children(func() {
		if rev.CurrentWorkingCopy {
			components.Badge(c, "@", components.BadgeOptions{Tone: components.BadgeAccent})
		}
		for _, bm := range rev.LocalBookmarks {
			components.Badge(c, bm, components.BadgeOptions{Tone: components.BadgeSuccess})
		}
		for _, rbm := range rev.RemoteBookmarks {
			components.Badge(c, rbm, components.BadgeOptions{Tone: components.BadgeNeutral})
		}
		for _, tag := range rev.Tags {
			components.Badge(c, tag, components.BadgeOptions{Tone: components.BadgeNeutral})
		}
		if rev.Conflict {
			components.Badge(c, a.tr.T("badge.conflict"), components.BadgeOptions{Tone: components.BadgeDanger})
		}
		if rev.Divergent {
			components.Badge(c, a.tr.T("badge.divergent"), components.BadgeOptions{Tone: components.BadgeWarning})
		}
		if rev.Empty && !rev.Root {
			components.Badge(c, a.tr.T("badge.empty"))
		}
		if isOther, eff := p.evaluateReview(rev, a.cfg.SelfEmailAliases); isOther {
			a.renderReviewBadge(c, "", eff)
		}

		summary := rev.Summary()
		if summary == "" {
			if rev.Root {
				summary = "(root)"
			} else {
				summary = a.tr.T("log.no_description")
			}
			components.Text(c, summary).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		} else {
			el := components.Text(c, summary).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			if rev.CurrentWorkingCopy {
				el.Bold()
			}
		}
	})
}

func (a *App) renderLogRightPane(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	rev := p.selectedRevision()
	if rev == nil {
		ui.Column(c).Fill().Center().Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Text(c, a.tr.T("log.select_revision")).TextColor(t.TextMuted)
		})
		return
	}

	ui.SplitVerticalPercent(c.Key("log-detail-split"), &p.DetailSplitRatio, func() {
		a.renderRevisionDetailTop(c, p, *rev)
	}, func() {
		a.renderPreviewPane(c, p, p.parentCommitOf(rev.CommitID), rev.CommitID, p.SelectedFile, false)
	}).SplitReset(40).Fill()
}

func (a *App) renderRevisionDetailTop(c *ui.Context, p *ProjectUIState, rev jj.Revision) {
	t := c.Theme()
	isOther := !review.IsSelf(rev, a.cfg.SelfEmailAliases)

	ui.Column(c).Key("revision-detail-top").Fill().Gap(t.Space(1.5)).Children(func() {
		// Metadata + actions card
		ui.Column(c).FillWidth().Padding(t.Space(2)).Gap(t.Space(1.25)).Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Children(func() {
			ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Wrap().Children(func() {
				components.Text(c, a.tr.T("detail.change_id")+": "+rev.DisplayChangeID()).Font(a.theme.MonoFont.Family).Bold()
				components.Text(c, a.tr.T("detail.commit_id")+": "+rev.ShortCommitID()).Font(a.theme.MonoFont.Family).TextColor(t.TextMuted)
				if rev.Immutable {
					components.Badge(c, a.tr.T("badge.immutable"))
				}
				if rev.Conflict {
					components.Badge(c, a.tr.T("badge.conflict"), components.BadgeOptions{Tone: components.BadgeDanger})
				}
				ui.Spacer(c)

				if components.Button(c.Key("det-new"), a.tr.T("detail.action.new"), components.ButtonOutline).
					Padding(t.Space(0.5), t.Space(1.5)).Disabled(p.Loading).Clicked() {
					a.execNew(p, rev.CommitID)
				}
				if components.Button(c.Key("det-edit"), a.tr.T("detail.action.edit"), components.ButtonOutline).
					Padding(t.Space(0.5), t.Space(1.5)).Disabled(p.Loading || rev.Immutable || rev.CurrentWorkingCopy).Clicked() {
					a.execEdit(p, rev.CommitID)
				}
				if components.Button(c.Key("det-desc"), a.tr.T("detail.action.describe"), components.ButtonOutline).
					Padding(t.Space(0.5), t.Space(1.5)).Disabled(p.Loading || rev.Immutable).Clicked() {
					a.openDescribeDialog(p, rev)
				}
				if components.Button(c.Key("det-squash"), a.tr.T("action.squash"), components.ButtonOutline).
					Padding(t.Space(0.5), t.Space(1.5)).Disabled(p.Loading || rev.Immutable || rev.Root).Clicked() {
					a.openSquashDialog(p, rev, nil)
				}
				if components.Button(c.Key("det-split"), a.tr.T("action.split"), components.ButtonOutline).
					Padding(t.Space(0.5), t.Space(1.5)).Disabled(p.Loading || rev.Immutable || rev.Root).Clicked() {
					a.openSplitDialog(p, rev, nil)
				}
				if components.Button(c.Key("det-rebase"), a.tr.T("action.rebase"), components.ButtonOutline).
					Padding(t.Space(0.5), t.Space(1.5)).Disabled(p.Loading || rev.Immutable || rev.Root).Clicked() {
					a.openRebaseDialog(p, rev)
				}
				if components.Button(c.Key("det-dup"), a.tr.T("action.duplicate"), components.ButtonOutline).
					Padding(t.Space(0.5), t.Space(1.5)).Disabled(p.Loading || rev.Root).Clicked() {
					a.execDuplicate(p, rev.CommitID)
				}
				if components.Button(c.Key("det-bm"), a.tr.T("refs.create"), components.ButtonOutline).
					Padding(t.Space(0.5), t.Space(1.5)).Disabled(p.Loading).Clicked() {
					a.openBookmarkCreateDialog(p, rev.CommitID)
				}
				if len(rev.Parents) > 0 {
					if components.Button(c.Key("det-cmp-parent"), a.tr.T("compare.with_parent"), components.ButtonOutline).
						Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
						a.openCompare(p, rev.Parents[0], rev.CommitID)
					}
				}
				if components.Button(c.Key("det-abandon"), a.tr.T("detail.action.abandon"), components.ButtonOutline).
					Padding(t.Space(0.5), t.Space(1.5)).TextColor(t.Danger).Disabled(p.Loading || rev.Immutable || rev.Root).Clicked() {
					a.promptAbandon(p, rev)
				}
			})

			ui.Row(c).FillWidth().Gap(t.Space(3)).Children(func() {
				author := rev.AuthorName
				if rev.AuthorEmail != "" {
					author = fmt.Sprintf("%s <%s>", rev.AuthorName, rev.AuthorEmail)
				}
				components.Text(c, a.tr.T("detail.author")+": "+author).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
				components.Text(c, shortTime(rev.AuthorTime)).Font(a.theme.MonoFont.Family).TextColor(t.TextMuted).SingleLine()
			})

			desc := strings.TrimSpace(rev.Description)
			if desc == "" {
				desc = a.tr.T("log.no_description")
			}
			components.Text(c, desc).MaxHeight(44)
		})

		if isOther {
			a.renderReviewPanel(c, p, rev)
		}

		// Changed files Outline tree
		ui.Column(c).Fill().Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Clip().Children(func() {
			ui.Row(c).FillWidth().Padding(t.Space(1.5), t.Space(2.5)).Background(t.Background).AlignItems(ui.Center).Children(func() {
				components.Text(c, a.tr.Tf("detail.files_header", len(p.Files))).Bold().FontSize(12)
			})
			ui.Box(c).FillWidth().Height(1).Background(t.Border)
			if len(p.Files) == 0 {
				ui.Column(c).Fill().Center().Children(func() {
					components.Text(c, a.tr.T("detail.no_files")).TextColor(t.TextMuted)
				})
			} else {
				var checkPtr func(string) *bool
				var onCheckChanged func(string, bool)
				if isOther && p.ReviewStore != nil {
					checkPtr = func(path string) *bool {
						return p.reviewFileCheckPtr(rev.ChangeID, path)
					}
					onCheckChanged = func(path string, checked bool) {
						if p.ReviewBusy || p.ReviewStore == nil {
							p.invalidateReviewCheckboxes()
							return
						}
						reviewer := a.currentReviewerIdentity(p)
						a.saveReview(p, func(store *review.Store) error {
							return store.SetFileReviewed(rev, path, reviewer, checked)
						}, nil)
					}
				}
				a.renderChangedFileTreeWithHook(c, &p.FileTree, &p.FileSelectedRow, p.FileTreeData, checkPtr, p.ReviewBusy, onCheckChanged, func(path string) {
					p.SelectedFile = path
					a.loadRevisionPreview(p, rev.CommitID, path, false)
				})
			}
		})
	})
}

func (a *App) renderChangedFileTree(
	c *ui.Context,
	state *ui.OutlineState[string],
	selRow *int,
	tree fileTreeData,
	checkPtr func(path string) *bool,
	onSelectFile func(string),
) {
	a.renderChangedFileTreeWithHook(c, state, selRow, tree, checkPtr, false, nil, onSelectFile)
}

func (a *App) renderChangedFileTreeWithHook(
	c *ui.Context,
	state *ui.OutlineState[string],
	selRow *int,
	tree fileTreeData,
	checkPtr func(path string) *bool,
	checksDisabled bool,
	onCheckChanged func(path string, checked bool),
	onSelectFile func(string),
) {
	t := c.Theme()
	state.List.RowHeight = 24
	state.List.Selected = selRow
	out := ui.Outline(c, state, tree.roots, tree.childrenOf, func(item string) {
		if tree.isDir(item) {
			ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
				components.Icon(c, lucide.FolderOpen()).Size(13, 13).TextColor(t.TextMuted)
				components.Text(c, tree.baseName(item)).SingleLine().Ellipsis("…")
			})
			return
		}
		cf := tree.byPath[item]
		statusClr := a.statusColor(cf.Status)
		ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
			if checkPtr != nil {
				ptr := checkPtr(item)
				chk := components.Checkbox(c.Key("chk-"+item), ptr, "").Disabled(checksDisabled)
				if onCheckChanged != nil {
					chk.OnChange(func() { onCheckChanged(item, *ptr) })
				}
			}
			components.Text(c, string(cf.Status)).Font(a.theme.MonoFont.Family).Bold().TextColor(statusClr).SingleLine().Width(14)
			components.Text(c, tree.baseName(item)).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			if cf.Added > 0 {
				components.Text(c, fmt.Sprintf("+%d", cf.Added)).Font(a.theme.MonoFont.Family).TextColor(a.theme.Added).SingleLine()
			}
			if cf.Deleted > 0 {
				components.Text(c, fmt.Sprintf("-%d", cf.Deleted)).Font(a.theme.MonoFont.Family).TextColor(a.theme.Deleted).SingleLine()
			}
		})
	}).Fill()

	if out.Changed() && *selRow >= 0 && *selRow < state.Rows() {
		item := state.Item(*selRow)
		if !tree.isDir(item) && onSelectFile != nil {
			onSelectFile(item)
		}
	}
}

func shortTime(s string) string {
	if len(s) >= 16 {
		return s[:16]
	}
	return s
}
