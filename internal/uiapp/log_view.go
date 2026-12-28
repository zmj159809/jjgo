package uiapp

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/jj"
	"jjgo/internal/review"
	"jjgo/internal/theme"
	"jjgo/internal/uiapp/query"
)

func graphChangeIDParts(rev jj.Revision) (prefix, rest string) {
	id := rev.DisplayChangeID()
	prefix = rev.ChangeIDShort
	if prefix == "" {
		return "", id
	}
	if rest, ok := strings.CutPrefix(id, prefix); ok {
		return prefix, rest
	}
	// 常规显示 8 个字符；保留更长的唯一前缀。
	if len(prefix) > 8 && strings.HasPrefix(rev.ChangeID, prefix) {
		return prefix, id[8:]
	}
	return "", id
}

func (a *App) renderWelcomeView(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Key("welcome-view").Fill().Center().Padding(t.Space(6)).Children(func() {
		ui.Column(c).Width(600).MaxWidth(600).Padding(t.Space(6)).Gap(t.Space(4)).
			Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(panelRadius + 4).Children(func() {
			// 1. 渲染应用标题与主操作按钮组（打开/GitHub 导入/初始化）。
			a.renderWelcomeHeroActions(c)
			ui.Box(c).FillWidth().Height(1).Background(a.theme.PanelDivider)
			// 2. 渲染最近打开项目列表（移除操作延迟到循环外执行）。
			a.renderWelcomeRecentProjects(c)
			ui.Box(c).FillWidth().Height(1).Background(a.theme.PanelDivider)
			// 3. 渲染底部设置与快捷键快捷链接。
			a.renderWelcomeFooterLinks(c)
		})
	})
}

func (a *App) renderWelcomeHeroActions(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Gap(t.Space(3)).AlignItems(ui.Center).Children(func() {
		a.renderAppLogo(c, 52)
		ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(0.5)).Children(func() {
			components.Text(c, a.tr.T("welcome.heading")).Bold().FontSize(19)
			components.Text(c, a.tr.T("welcome.desc")).TextColor(t.TextMuted).FontSize(12.5)
		})
	})

	ui.Row(c).FillWidth().Gap(t.Space(1.5)).Wrap().Children(func() {
		if components.Button(c.Key("welcome-open-btn"), "", components.ButtonPrimary).
			Padding(t.Space(1.25), t.Space(2.5)).
			Children(func() {
				ui.Row(c).Gap(t.Space(1.25)).AlignItems(ui.Center).Children(func() {
					components.Icon(c, lucide.FolderOpen()).Size(14, 14)
					components.Text(c, a.tr.T("toolbar.open_local")).Bold().SingleLine()
				})
			}).Clicked() {
			a.promptOpenDirectory()
		}
		if components.Button(c.Key("welcome-gh-btn"), "", components.ButtonSecondary).
			Padding(t.Space(1.25), t.Space(2.5)).
			Children(func() {
				ui.Row(c).Gap(t.Space(1.25)).AlignItems(ui.Center).Children(func() {
					components.Icon(c, lucide.CloudDownload()).Size(14, 14)
					components.Text(c, a.tr.T("gh.launch")).SingleLine()
				})
			}).Clicked() {
			a.importUI.open = true
		}
		if components.Button(c.Key("welcome-init-btn"), "", components.ButtonOutline).
			Padding(t.Space(1.25), t.Space(2.25)).
			Children(func() {
				ui.Row(c).Gap(t.Space(1.25)).AlignItems(ui.Center).Children(func() {
					components.Icon(c, lucide.FolderPlus()).Size(14, 14)
					components.Text(c, a.tr.T("welcome.init_btn")).SingleLine()
				})
			}).Clicked() {
			a.initRepoInDirectory()
		}
	})
}

func (a *App) renderWelcomeRecentProjects(c *ui.Context) {
	t := c.Theme()
	components.Text(c, a.tr.T("welcome.recent")).Bold().FontSize(13)
	if len(a.cfg.Projects) == 0 {
		components.Text(c, a.tr.T("welcome.no_recent")).TextColor(t.TextMuted)
		return
	}
	removeRecentID := ""
	ui.Column(c).FillWidth().Gap(t.Space(1.25)).Children(func() {
		for i, proj := range a.cfg.Projects {
			if i >= 6 {
				break
			}
			pr := proj
			ui.Row(c.Key("recent-row-" + pr.ID)).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
				rowBtn := components.Button(c.Key("recent-"+pr.ID), "", components.ButtonGhost).
					Grow(1).MinWidth(0).Padding(t.Space(1.25), t.Space(2)).Background(t.Background).Border(1, a.theme.SubtleBorder).Radius(t.Radius).
					Children(func() {
						ui.Row(c).FillWidth().Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
							components.Icon(c, lucide.FolderGit2()).Size(14, 14).TextColor(a.theme.SelectedAccent)
							components.Text(c, pr.Name).Bold().SingleLine()
							components.Text(c, pr.Path).TextColor(t.TextMuted).FontSize(12).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
						})
					})
				if rowBtn.Clicked() {
					a.OpenDirectory(pr.Path)
				}
				if a.projects[pr.ID] == nil {
					removeLabel := a.tr.Tf("welcome.remove_recent_named", pr.Name)
					removeBtn := components.Button(c.Key("recent-remove-"+pr.ID), "", components.ButtonGhost).
						Size(34, 34).Padding(0).Center().Radius(t.Radius).
						Label(removeLabel).
						Tooltip(a.tr.T("welcome.remove_recent") + "\n" + a.tr.T("welcome.remove_recent_hint"))
					removeBtn.Children(func() {
						components.Icon(c, lucide.Trash()).Size(13, 13).TextColor(t.Danger)
					})
					if removeBtn.Clicked() {
						removeRecentID = pr.ID
					}
				}
			})
		}
	})
	if removeRecentID != "" {
		a.removeRecentProject(removeRecentID)
	}
}

func (a *App) renderWelcomeFooterLinks(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
		components.Text(c, a.tr.T("welcome.quick_links")).FontSize(12).TextColor(t.TextMuted)
		ui.Spacer(c)
		if components.Button(c.Key("welcome-settings"), a.tr.T("toolbar.settings"), components.ButtonGhost).
			Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
			a.openSettingsDialog(SettingsTabAppearance)
		}
		if components.Button(c.Key("welcome-shortcuts"), a.tr.T("welcome.shortcuts"), components.ButtonGhost).
			Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
			a.openSettingsDialog(SettingsTabShortcuts)
		}
	})
}

func (a *App) renderLogView(c *ui.Context, p *ProjectUIState) {
	ui.SplitPercent(c.Key("repository-sidebar-split"), &p.RefsSplitRatio, func() {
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
	p.logDropHover = ""
	ui.Column(c).Key("log-left-pane").Fill().Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(panelRadius).Clip().Children(func() {
		// 1. 渲染搜索框、正则/大小写/Diff 开关、预设、收藏、审核筛选与多选操作横幅。
		a.renderLogToolbarAndBanners(c, p)

		ui.Box(c).FillWidth().Height(1).Background(t.Border)

		// 2. 获取可见修订与泳道图；若为空则显示提示并按需保留分页栏。
		visRevs, visGraph := p.visibleLogRevisions(a.cfg.SelfEmailAliases)
		if len(visRevs) == 0 {
			ui.Column(c).FillWidth().Grow(1).MinHeight(0).Center().Padding(t.Space(4)).Children(func() {
				components.Text(c, a.tr.T("log.empty_revs")).TextColor(t.TextMuted)
			})
			if p.LogHasMore {
				a.renderLogPaginationBar(c, p)
			}
			return
		}

		// 3. 配置拖拽、右键菜单并渲染日志泳道表。
		a.renderLogTable(c, p, visRevs, visGraph)

		// 4. 若仍有更多历史修订则渲染底部分页栏。
		if p.LogHasMore {
			a.renderLogPaginationBar(c, p)
		}
	})
}

func (a *App) renderLogToolbarAndBanners(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	// 单独绑定草稿：watcher 刷新不得提交输入到一半的表达式。
	apply := func() {
		queryStr := query.LogSearchRevsetWithScope(p.LogSearchText, p.LogSearchRegex, p.LogSearchCase, p.LogSearchDiff)
		if queryStr == p.RevsetQuery && len(p.TrackedGraphBookmarks) == 0 {
			return
		}
		p.TrackedGraphBookmarks = nil
		p.LogLimitOverride = 0
		p.RevsetQuery, p.RevsetPreset = queryStr, ""
		if queryStr == "" {
			p.RevsetPreset = "default"
		}
		a.RefreshLogOnly(p)
	}
	ui.Column(c).FillWidth().Padding(t.Space(2)).Gap(t.Space(1.5)).Background(t.Background).Children(func() {
		a.renderLogSearchRow(c, p, apply)
		a.renderLogFilterRow(c, p)
		a.renderLogSelectionBanner(c, p)
	})
}

func (a *App) renderLogSearchRow(c *ui.Context, p *ProjectUIState, apply func()) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Key("revset-search-wrap").Grow(1).MinWidth(0).Children(func() {
			inp := components.TextBox(c, &p.LogSearchText, components.TextBoxOptions{
				LeadingIcon: lucide.Search(),
			}).Bind(&a.logSearchHandle).Placeholder(a.tr.T("log.search_placeholder")).FillWidth()
			if inp.Submitted() {
				apply()
			}
		})
		toggle := func(key, label string, on *bool) {
			v := components.ButtonGhost
			if *on {
				v = components.ButtonPrimary
			}
			components.Button(c.Key(key), label, v).Tooltip(a.tr.T(key)).Padding(t.Space(1), t.Space(1.5)).OnClick(func() { *on = !*on; apply() })
		}
		toggle("log.regex", ".*", &p.LogSearchRegex)
		toggle("log.case", "Aa", &p.LogSearchCase)
		toggle("log.diff_search", "Diff", &p.LogSearchDiff)
		if !p.LogSearchRegex && !p.LogSearchDiff && query.IsLogRevset(p.LogSearchText) {
			run := components.Button(c.Key("apply-revset"), "Revset", components.ButtonOutline).Tooltip(a.tr.T("log.run_revset"))
			if run.Clicked() {
				apply()
			}
		}
		if p.LogSearchText != "" || p.RevsetQuery != "" {
			if components.Button(c, a.tr.T("log.search_clear"), components.ButtonGhost).Padding(t.Space(1), t.Space(2)).Clicked() {
				p.TrackedGraphBookmarks = nil
				p.LogLimitOverride = 0
				p.RevsetQuery, p.LogSearchText = "", ""
				p.RevsetPreset = "default"
				a.RefreshLogOnly(p)
			}
		}
	})
}

func (a *App) renderLogFilterRow(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
		ui.Row(c.Key("log-left-filters")).Grow(1).MinWidth(0).Gap(t.Space(1)).Wrap().AlignItems(ui.Center).Children(func() {
			presets := []struct {
				id     string
				revset string
				label  string
			}{
				{"default", "", a.tr.T("log.preset.default")},
				{"all", "all()", a.tr.T("log.preset.all")},
				{"ancestors", "::@", a.tr.T("log.preset.ancestors")},
				{"mine", "mine()", a.tr.T("log.preset.mine")},
				{"conflicts", "conflicts()", a.tr.T("log.preset.conflicts")},
			}
			for _, pr := range presets {
				active := p.RevsetPreset == pr.id && len(p.TrackedGraphBookmarks) == 0
				variant := components.ButtonOutline
				if active {
					variant = components.ButtonSecondary
				}
				btn := components.Button(c.Key("preset-"+pr.id), pr.label, variant).Padding(t.Space(0.5), t.Space(1.75))
				if pr.revset != "" {
					btn.Tooltip(pr.revset)
				}
				if btn.Clicked() {
					p.TrackedGraphBookmarks = nil
					p.LogLimitOverride = 0
					if active && pr.id != "default" {
						p.RevsetPreset = "default"
						p.RevsetQuery = ""
						p.LogSearchText, p.LogSearchRegex = "", false
					} else {
						p.RevsetPreset = pr.id
						p.RevsetQuery = pr.revset
						p.LogSearchText, p.LogSearchRegex = pr.revset, false
					}
					a.RefreshLogOnly(p)
				}
			}
			a.renderSavedRevsetMenu(c, p)
			if n := len(p.TrackedGraphBookmarks); n != 0 {
				components.Button(c.Key("clear-bookmark-filter"), a.tr.Tf("refs.clear_filter", n), components.ButtonSecondary).
					OnClick(func() {
						p.TrackedGraphBookmarks = nil
						p.LogLimitOverride = 0
						a.RefreshLogOnly(p)
					})
			}
		})

		a.renderLogReviewControls(c, p)
	})
}

func (a *App) renderLogReviewControls(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	activeFilter := p.ReviewFilter
	if activeFilter == "all" || activeFilter == "stale" {
		activeFilter = ""
	}
	reviewFilters := []struct {
		id    string
		label string
	}{
		{"others", a.tr.T("review.filter.others")},
		{"unreviewed", a.tr.T("review.filter.unreviewed")},
		{"pending", a.tr.T("review.filter.pending")},
		{"confirmed", a.tr.T("review.filter.confirmed")},
	}
	activeFilterLabel := ""
	for _, rf := range reviewFilters {
		if rf.id == activeFilter {
			activeFilterLabel = rf.label
			break
		}
	}
	filterActive := activeFilterLabel != ""
	syncDisabled := p.Loading || p.ReviewBusy || p.ReviewStore == nil || len(p.Remotes) == 0

	ui.Row(c.Key("log-review-controls")).Shrink(0).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
		filterVariant := components.ButtonGhost
		filterText := a.tr.T("review.filter_placeholder")
		if filterActive {
			filterVariant = components.ButtonSecondary
			filterText = a.tr.T("review.filter_prefix") + ": " + activeFilterLabel
		}
		filterBtn := components.Button(c.Key("rev-filter-menu"), "", filterVariant).
			Height(26).Padding(0, t.Space(1.5)).Radius(t.Radius).
			Label(filterText).
			Tooltip(filterText)
		if !filterActive {
			bg := t.Surface
			if !filterBtn.IsDisabled() {
				switch {
				case filterBtn.Pressed():
					bg = t.SurfacePressed
				case filterBtn.Hovered():
					bg = t.SurfaceHover
				}
			}
			filterBtn.Background(bg).Border(1, a.theme.SubtleBorder)
		}
		filterBtn.Children(func() {
			ui.Row(c).Gap(t.Space(0.75)).AlignItems(ui.Center).Children(func() {
				iconClr := t.TextMuted
				if filterActive {
					iconClr = a.theme.SelectedAccent
				}
				components.Icon(c, lucide.ShieldCheck()).Size(12, 12).TextColor(iconClr)
				components.Text(c, filterText).FontSize(12).SingleLine()
				components.Icon(c, lucide.ChevronDown()).Size(11, 11).TextColor(t.TextMuted)
			})
		})
		components.MenuButton(c, filterBtn, func(m *components.Menu) {
			for _, rf := range reviewFilters {
				label := rf.label
				if rf.id == activeFilter {
					label = "✓ " + label
				}
				if m.Item(label).Chosen() {
					if p.ReviewFilter == rf.id {
						p.ReviewFilter = ""
					} else {
						p.ReviewFilter = rf.id
					}
				}
			}
		})

		if p.GitRefBackend != nil {
			syncTooltip := a.tr.T("review.sync_button")
			if len(p.Remotes) == 0 {
				syncTooltip = a.tr.T("review.push_no_remote")
			}
			components.Button(c.Key("rev-sync-btn"), "", components.ButtonGhost).
				Height(26).Padding(0, t.Space(1.5)).Radius(t.Radius).
				Border(1, a.theme.SubtleBorder).Background(t.Surface).
				Disabled(syncDisabled).
				Label(a.tr.T("review.sync_button")).
				Tooltip(syncTooltip).
				Children(func() {
					ui.Row(c).Gap(t.Space(0.75)).AlignItems(ui.Center).Children(func() {
						components.Icon(c, lucide.CloudUpload()).Size(12, 12).TextColor(t.TextMuted)
						components.Text(c, a.tr.T("review.sync_button")).FontSize(12).SingleLine()
					})
				}).
				OnClick(func() { a.pushReviewRecords(p) })
		}
	})
}

func (a *App) renderLogSelectionBanner(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	// 固定对比基线或双行/多行多选操作横幅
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
				a.openMergeDialogParents(p, []string{cmpFrom.CommitID, cmpTo.CommitID})
			}
			if components.Button(c.Key("banner-parallelize-2"), a.tr.T("action.parallelize"), components.ButtonOutline).
				Padding(t.Space(0.5), t.Space(1.75)).Clicked() {
				a.promptParallelize(p)
			}
		})
		return
	}
	if chosen := p.selectedRevisionsOldestFirst(); p.LogSelection.Len() > 2 && len(chosen) > 2 {
		ui.Row(c).Key("multi-sel-n-banner").FillWidth().Padding(t.Space(1), t.Space(2)).Gap(t.Space(2)).
			AlignItems(ui.Center).Background(t.Surface).Border(1, t.Accent).Radius(t.Radius).Children(func() {
			components.Text(c, a.tr.Tf("merge.selected_n", len(chosen))).
				FontSize(12).Bold().Grow(1).MinWidth(0)
			if components.Button(c.Key("banner-merge-n"), a.tr.T("merge.selected_n_btn"), components.ButtonPrimary).
				Padding(t.Space(0.5), t.Space(1.75)).Clicked() {
				ids := make([]string, len(chosen))
				for i, r := range chosen {
					ids[i] = r.CommitID
				}
				a.openMergeDialogParents(p, ids)
			}
			if components.Button(c.Key("banner-parallelize-n"), a.tr.T("action.parallelize"), components.ButtonOutline).
				Padding(t.Space(0.5), t.Space(1.75)).Clicked() {
				a.promptParallelize(p)
			}
		})
		return
	}
	if p.CompareBaseCommitID != "" {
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
}

func (a *App) renderLogTable(c *ui.Context, p *ProjectUIState, visRevs []jj.Revision, visGraph []jj.GraphRow) {
	t := c.Theme()
	p.LogList.RowHeight = theme.RowHeight(a.cfg.RowDensity)
	p.LogList.Selected = &p.SelectedRow
	p.LogList.Selection = &p.LogSelection
	p.LogList.SelectionColor = t.Selection
	p.LogList.Key = func(row int) any {
		return visRevs[row].CommitID
	}
	a.configureLogDrag(p, visRevs)
	services := c.Services()
	p.LogList.CellMenu = func(m *ui.Menu, row, _ int) {
		a.buildLogRowContextMenu(m, p, visRevs, row, services)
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
		selected := row == p.SelectedRow || p.LogSelection.Has(rev.CommitID)
		prefixClr, restClr, summaryClr, metaClr := a.logRowColors(rev, selected)
		cell := ui.Row(c.Key(fmt.Sprintf("log-drop-%s-%d", rev.CommitID, col))).Fill().AlignItems(ui.Center)
		cell.Children(func() {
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
				prefix, rest := graphChangeIDParts(rev)
				ui.RichText(c, ui.Span{Text: prefix, Color: prefixClr, Weight: 700}, ui.Span{Text: rest, Color: restClr}).
					Font(a.theme.MonoFont.Family).SingleLine().Ellipsis("…")
			case 2:
				a.renderLogSummaryCell(c, p, rev, selected, summaryClr)
			case 3:
				author := rev.AuthorName
				if author == "" {
					author = rev.AuthorEmail
				}
				components.Text(c, author).TextColor(metaClr).SingleLine().Ellipsis("…")
			case 4:
				components.Text(c, query.ShortTime(rev.AuthorTime)).Font(a.theme.MonoFont.Family).TextColor(metaClr).SingleLine()
			}
		})
		if d, ok := ui.DragOver[*logRowDrag](cell); ok && a.dropTargetValid(p, d, rev) {
			p.logDropHover = rev.CommitID
		}
		hoverID := rev.CommitID
		hoverClr := t.Accent.Alpha(0.18)
		cell.Draw(func(painter *ui.Painter, bounds ui.Rect) {
			if p.logDropHover == hoverID {
				painter.Fill(bounds, hoverClr, 0)
			}
		})
		if d, ok := ui.Drop[*logRowDrag](cell); ok {
			a.openDropActionDialog(p, d, rev)
		}
	}).FillWidth().Grow(1).MinHeight(0)

	if tbl.Changed() && p.SelectedRow >= 0 && p.SelectedRow < len(visRevs) {
		a.onSelectLogRevision(p, p.SelectedRow, visRevs[p.SelectedRow])
	}
}

func (a *App) buildLogRowContextMenu(m *ui.Menu, p *ProjectUIState, visRevs []jj.Revision, row int, services ui.Services) {
	if row < 0 || row >= len(visRevs) {
		return
	}
	r := visRevs[row]
	if p.SelectedCommitID != r.CommitID {
		a.onSelectLogRevision(p, row, r)
	}
	if m.Item(a.tr.T("detail.action.new")).Disabled(p.Loading).Chosen() {
		a.execNew(p, r.CommitID)
	}
	if m.Item(a.tr.T("detail.action.edit")).Disabled(p.Loading || r.Immutable || r.CurrentWorkingCopy).Chosen() {
		a.execEdit(p, r.CommitID)
	}
	if m.Item(a.tr.T("detail.action.describe")).Disabled(p.Loading || r.Immutable).Chosen() {
		a.openDescribeDialog(p, r)
	}
	if r.Conflict && m.Item(a.tr.T("merge.open")).Disabled(p.Loading).Chosen() {
		a.openConflictView(p, r)
	}
	if m.Item(a.tr.T("detail.copy_change")).Disabled(r.ChangeID == "").Chosen() {
		services.WriteClipboard(r.DisplayChangeID())
		a.pushToast(components.ToastSuccess, a.tr.T("toast.copied"))
	}
	wc := p.WorkingCopy
	disableWCAction := p.Loading || wc == nil || wc.Immutable || wc.Root || wc.CommitID == r.CommitID
	if m.Item(a.tr.T("node.rebase")).Disabled(disableWCAction).Chosen() {
		a.promptRebaseHere(p, r)
	}
	m.Separator()
	m.Submenu(a.tr.T("log.menu.compare"), func(m *ui.Menu) {
		disableCompareWC := p.OpID == "" || wc == nil || wc.CommitID == "" || wc.CommitID == r.CommitID || r.CurrentWorkingCopy
		if m.Item(a.tr.T("compare.with_working_copy")).Disabled(disableCompareWC).Chosen() {
			if !disableCompareWC {
				a.openCompare(p, r.CommitID, wc.CommitID)
			}
		}
		if m.Item(a.tr.T("history.evolution")).Disabled(r.Root || p.OpID == "").Chosen() {
			a.openHistoryDialog(p, r.CommitID, "", false)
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
	})
	m.Submenu(a.tr.T("log.menu.rewrite"), func(m *ui.Menu) {
		if m.Item(a.tr.T("action.squash")).Disabled(p.Loading || r.Immutable || r.Root).Chosen() {
			a.openSquashDialog(p, r, nil)
		}
		if m.Item(a.tr.T("action.split")).Disabled(p.Loading || r.Immutable || r.Root).Chosen() {
			a.openSplitDialog(p, r, nil)
		}
		if m.Item(a.tr.T("action.simplify_parents")).Disabled(p.Loading || r.Immutable || r.Root || len(r.Parents) < 2).Chosen() {
			a.execSimplifyParents(p, r.CommitID)
		}
		if m.Item(a.tr.T("action.duplicate")).Disabled(p.Loading || r.Root).Chosen() {
			a.execDuplicate(p, r.CommitID)
		}
		if m.Item(a.tr.T("action.absorb")).Disabled(p.Loading || r.Immutable || r.Root).Chosen() {
			a.execAbsorb(p, r.CommitID)
		}
		if m.Item(a.tr.T("action.fix")).Disabled(p.Loading || r.Immutable || r.Root).Chosen() {
			a.promptFix(p, r)
		}
		if m.Item(a.tr.T("action.revert")).Disabled(p.Loading || r.Root).Chosen() {
			a.promptRevert(p, r)
		}
	})
	m.Submenu(a.tr.T("log.menu.bookmarks"), func(m *ui.Menu) {
		if m.Item(a.tr.T("refs.create")).Disabled(p.Loading).Chosen() {
			a.openBookmarkCreateDialog(p, r.CommitID)
		}
		if m.Item(a.tr.T("refs.advance")).Disabled(p.Loading).Chosen() {
			a.execBookmarkAdvance(p, nil, r.CommitID)
		}
		m.Separator()
		if m.Item(a.tr.T("refs.workspace_from_change")).Disabled(p.Loading || r.Root).Chosen() {
			a.openWorkspaceCreateDialog(p, r.CommitID, p.revisionLabel(r.CommitID), "ws-"+r.DisplayChangeID())
		}
	})
	m.Submenu(a.tr.T("refs.tags"), func(m *ui.Menu) {
		if m.Item(a.tr.T("refs.tag_create")).Disabled(p.Loading || r.Root).Chosen() {
			a.openTagCreateDialog(p, r.CommitID)
		}
		for _, tg := range p.localTagsForCommit(r.CommitID) {
			if m.Item(a.tr.Tf("refs.tag_push_named", tg.Name)).Disabled(p.Loading || len(p.Remotes) == 0).Chosen() {
				a.openPushTagDialog(p, tg.Name)
			}
			if m.Item(a.tr.Tf("refs.tag_delete_named", tg.Name)).Disabled(p.Loading).Chosen() {
				a.promptTagDelete(p, tg.Name)
			}
		}
	})
	m.Separator()
	if m.Item(a.tr.T("detail.action.abandon")).Disabled(p.Loading || r.Immutable || r.Root).Chosen() {
		a.promptAbandon(p, r)
	}
}

func (a *App) renderLogPaginationBar(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	step := a.logLoadMoreStep()
	ui.Box(c).FillWidth().Height(1).Background(t.Border)
	ui.Row(c.Key("log-pagination-bar")).FillWidth().Padding(t.Space(1), t.Space(2)).Gap(t.Space(1.5)).
		AlignItems(ui.Center).Background(t.Background).Children(func() {
		components.Text(c, a.tr.Tf("log.truncated_hint", len(p.Revisions))).
			FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		if components.Button(c.Key("log-load-more"), a.tr.Tf("log.load_more", step), components.ButtonOutline).
			Padding(t.Space(0.5), t.Space(1.75)).Disabled(p.Loading).Clicked() {
			a.loadMoreLogRevisions(p)
		}
		if components.Button(c.Key("log-load-all"), a.tr.T("log.load_all"), components.ButtonGhost).
			Padding(t.Space(0.5), t.Space(1.75)).Disabled(p.Loading).Clicked() {
			a.loadAllLogRevisions(p)
		}
	})
}

func (a *App) logRowColors(rev jj.Revision, selected bool) (changePrefix, changeRest, summary, meta ui.Color) {
	t := a.theme.UI
	if rev.Immutable || rev.Root {
		if selected {
			return t.Text.Alpha(0.84), t.TextMuted, t.Text.Alpha(0.84), t.TextMuted
		}
		return a.theme.Immutable, a.theme.Immutable.Alpha(0.72), a.theme.Immutable, a.theme.Immutable.Alpha(0.86)
	}
	if selected {
		return a.theme.SelectedAccent, t.Text, t.Text, t.Text
	}
	prefix := t.Accent
	if rev.CurrentWorkingCopy {
		prefix = a.theme.WorkingCopy
	}
	return prefix, t.TextMuted, t.Text, t.TextMuted
}

func (a *App) renderLogSummaryCell(c *ui.Context, p *ProjectUIState, rev jj.Revision, selected bool, summaryClr ui.Color) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Clip().Children(func() {
		if rev.Immutable || rev.Root {
			lockClr := a.theme.Immutable
			if selected {
				lockClr = t.TextMuted
			}
			components.Icon(c, lucide.Lock()).Size(11, 11).TextColor(lockClr).Tooltip(a.tr.T("badge.immutable_hint"))
		}
		if rev.CurrentWorkingCopy {
			a.renderCurrentWorkspaceBadge(c, p)
		}
		a.renderRevisionWorkspaceBadges(c, p, rev)
		for _, bm := range rev.LocalBookmarks {
			components.Badge(c, bm, components.BadgeOptions{Tone: components.BadgeSuccess})
		}
		for _, rbm := range rev.RemoteBookmarks {
			if a.cfg.HideGitTrackingRefs && isGitTrackingRef(rbm) {
				continue
			}
			components.Badge(c, rbm, components.BadgeOptions{Tone: components.BadgeNeutral})
		}
		for _, tag := range rev.Tags {
			if a.cfg.HideGitTrackingRefs && isGitTrackingRef(tag) {
				continue
			}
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
			emptyClr := t.TextMuted
			if rev.Immutable || rev.Root {
				emptyClr = summaryClr
			} else if selected {
				emptyClr = t.Text
			}
			components.Text(c, summary).TextColor(emptyClr).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		} else {
			el := components.Text(c, summary).TextColor(summaryClr).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			if rev.CurrentWorkingCopy {
				el.Bold()
			}
		}
	})
}

func (a *App) renderCurrentWorkspaceBadge(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	tooltip := a.tr.T("badge.working_copy")
	if ws := p.currentWorkspace(); ws != nil {
		if ws.Root != "" {
			tooltip = a.tr.Tf("badge.workspace_tooltip_path", ws.Name, ws.Root)
		} else {
			tooltip = a.tr.Tf("badge.workspace_tooltip", ws.Name)
		}
	}
	ui.Row(c).AlignItems(ui.Center).Gap(t.Space(0.75)).Shrink(0).
		Padding(2, 7).Radius(t.Space(3)).
		Background(a.theme.WorkingCopy).Border(1, a.theme.WorkingCopy).
		Tooltip(tooltip).
		Children(func() {
			components.Icon(c, lucide.MapPin()).Size(11, 11).TextColor(t.AccentText).Shrink(0)
			components.Text(c, a.tr.T("badge.working_copy")).
				FontSize(t.Rem(0.82)).FontWeight(700).TextColor(t.AccentText).
				SingleLine().Unselectable().Shrink(0)
		})
}

func (a *App) renderWorkspaceBadge(c *ui.Context, name, root string) {
	t := c.Theme()
	clr := a.theme.Workspace
	bg := t.Background.Mix(clr, 0.16)
	fg := clr.Mix(t.Text, 0.25)
	border := t.Background.Mix(clr, 0.45)
	tooltip := a.tr.Tf("badge.workspace_tooltip", name)
	if root != "" {
		tooltip = a.tr.Tf("badge.workspace_tooltip_path", name, root)
	}
	ui.Row(c).AlignItems(ui.Center).Gap(t.Space(0.75)).Shrink(0).
		Padding(2, 6).Radius(t.Space(3)).
		Background(bg).Border(1, border).
		Tooltip(tooltip).
		Children(func() {
			components.Icon(c, lucide.Layers()).Size(11, 11).TextColor(fg).Shrink(0)
			components.Text(c, name).
				FontSize(t.Rem(0.82)).FontWeight(600).TextColor(fg).
				SingleLine().Unselectable().Shrink(0)
		})
}

func (a *App) renderRevisionWorkspaceBadges(c *ui.Context, p *ProjectUIState, rev jj.Revision) {
	if matches := p.workspacesForCommit(rev.CommitID); len(matches) > 0 {
		for _, ws := range matches {
			if ws.Current && len(p.Workspaces) <= 1 && ws.Name == "default" {
				continue
			}
			a.renderWorkspaceBadge(c, ws.Name, ws.Root)
		}
		return
	}
	if len(p.Workspaces) == 0 && len(rev.WorkingCopies) > 0 {
		curName := ""
		if p.WorkingCopy != nil && p.WorkingCopy.CommitID == rev.CommitID && len(rev.WorkingCopies) == 1 {
			curName = rev.WorkingCopies[0]
		}
		for _, name := range rev.WorkingCopies {
			if name == curName && name == "default" {
				continue
			}
			a.renderWorkspaceBadge(c, name, "")
		}
	}
}

func (a *App) renderLogRightPane(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	rev := p.selectedRevision()
	if rev == nil {
		ui.Column(c).Fill().Center().Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(panelRadius).Children(func() {
			components.Text(c, a.tr.T("log.select_revision")).TextColor(t.TextMuted)
		})
		return
	}

	ui.SplitVerticalPercent(c.Key("log-detail-split"), &p.DetailSplitRatio, func() {
		a.renderRevisionDetailTop(c, p, *rev)
	}, func() {
		a.renderPreviewPaneEx(c, p, p.parentCommitOf(rev.CommitID), rev.CommitID, p.SelectedFile, false, false, true)
	}).SplitReset(40).Fill()
}

const detailDescExpandRuneLimit = 120

func isLongRevisionDesc(desc string) bool {
	return strings.ContainsRune(desc, '\n') || utf8.RuneCountInString(desc) > detailDescExpandRuneLimit
}

func (a *App) renderRevisionDescription(c *ui.Context, p *ProjectUIState, rev jj.Revision) {
	t := c.Theme()
	services := c.Services()
	desc := strings.TrimSpace(rev.Description)
	if desc == "" {
		components.Text(c, a.tr.T("log.no_description"))
		return
	}
	if !isLongRevisionDesc(desc) {
		components.Text(c, desc)
		return
	}

	expanded := p.DescExpandedCommitID != "" && p.DescExpandedCommitID == rev.CommitID
	if !expanded {
		summary := desc
		hasBody := false
		if nl := strings.IndexByte(desc, '\n'); nl >= 0 {
			summary = strings.TrimSpace(desc[:nl])
			hasBody = strings.TrimSpace(desc[nl+1:]) != ""
		}
		if summary == "" {
			summary = desc
		}
		ui.Column(c).Key("revision-desc-collapsed").FillWidth().Gap(t.Space(0.75)).Children(func() {
			components.Text(c, summary).MaxLines(2).Ellipsis("…").FillWidth()
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(t.Space(2)).Children(func() {
				if hasBody {
					components.Text(c, a.tr.T("detail.desc_folded_hint")).FontSize(11.5).TextColor(t.TextMuted).SingleLine()
				} else {
					ui.Box(c).Grow(1)
				}
				components.Button(c.Key("revision-desc-toggle"), "", components.ButtonGhost).
					Padding(t.Space(0.25), t.Space(1)).Radius(4).
					Children(func() {
						ui.Row(c).Gap(t.Space(0.75)).AlignItems(ui.Center).Children(func() {
							components.Text(c, a.tr.T("detail.desc_expand")).FontSize(11.5).TextColor(a.theme.SelectedAccent).SingleLine()
							components.Icon(c, lucide.ChevronDown()).Size(12, 12).TextColor(a.theme.SelectedAccent)
						})
					}).OnClick(func() {
					p.DescExpandedCommitID = rev.CommitID
				})
			})
		})
		return
	}

	ui.Column(c).Key("revision-desc-expanded").FillWidth().Gap(t.Space(1)).Children(func() {
		ui.Scroll(c.Key("revision-desc-scroll")).
			FillWidth().MaxHeight(160).
			Padding(t.Space(1.5), t.Space(2)).
			Background(t.Background).Border(1, a.theme.SubtleBorder).Radius(t.Radius).
			Children(func() {
				components.Text(c, desc)
			})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.End).Gap(t.Space(1)).Children(func() {
			components.Button(c.Key("revision-desc-copy"), "", components.ButtonGhost).
				Padding(t.Space(0.25), t.Space(1)).Radius(4).
				Children(func() {
					ui.Row(c).Gap(t.Space(0.75)).AlignItems(ui.Center).Children(func() {
						components.Icon(c, lucide.Copy()).Size(11, 11).TextColor(t.TextMuted)
						components.Text(c, a.tr.T("detail.desc_copy")).FontSize(11.5).TextColor(t.TextMuted).SingleLine()
					})
				}).OnClick(func() {
				services.WriteClipboard(desc)
				a.pushToast(components.ToastSuccess, a.tr.T("toast.copied"))
			})
			components.Button(c.Key("revision-desc-toggle"), "", components.ButtonGhost).
				Padding(t.Space(0.25), t.Space(1)).Radius(4).
				Children(func() {
					ui.Row(c).Gap(t.Space(0.75)).AlignItems(ui.Center).Children(func() {
						components.Text(c, a.tr.T("detail.desc_collapse")).FontSize(11.5).TextColor(a.theme.SelectedAccent).SingleLine()
						components.Icon(c, lucide.ChevronUp()).Size(12, 12).TextColor(a.theme.SelectedAccent)
					})
				}).OnClick(func() {
				p.DescExpandedCommitID = ""
			})
		})
	})
}

func (a *App) renderRevisionDetailTop(c *ui.Context, p *ProjectUIState, rev jj.Revision) {
	t := c.Theme()
	services := c.Services()
	isOther := !review.IsSelf(rev, a.cfg.SelfEmailAliases)

	ui.Column(c).Key("revision-detail-top").Fill().Gap(t.Space(1.5)).Children(func() {
		// 元数据与操作卡片
		ui.Column(c).FillWidth().Padding(t.Space(2)).Gap(t.Space(1.25)).Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(panelRadius).Children(func() {
			ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Wrap().Children(func() {
				components.Text(c, a.tr.T("detail.change_id")+": "+rev.DisplayChangeID()).Font(a.theme.MonoFont.Family).Bold()
				if components.Button(c.Key("copy-change-id"), "", components.ButtonGhost).
					Size(22, 22).Padding(0).Center().Radius(4).Tooltip(a.tr.T("detail.copy_change")).
					Children(func() { components.Icon(c, lucide.Copy()).Size(12, 12).TextColor(t.TextMuted) }).Clicked() {
					services.WriteClipboard(rev.DisplayChangeID())
					a.pushToast(components.ToastSuccess, a.tr.T("toast.copied"))
				}
				if rev.CurrentWorkingCopy {
					a.renderCurrentWorkspaceBadge(c, p)
				}
				a.renderRevisionWorkspaceBadges(c, p, rev)
				if rev.Immutable {
					ui.Row(c).Padding(2, 7).Gap(t.Space(0.75)).AlignItems(ui.Center).
						Background(t.Background).Border(1, a.theme.SubtleBorder).Radius(t.Radius).
						Tooltip(a.tr.T("badge.immutable_hint")).Children(func() {
						components.Icon(c, lucide.Lock()).Size(11, 11).TextColor(a.theme.Immutable)
						components.Text(c, a.tr.T("badge.immutable")).FontSize(11.5).TextColor(a.theme.Immutable).SingleLine()
					})
				}
				if rev.Conflict {
					components.Button(c.Key("resolve-selected"), a.tr.T("merge.open"), components.ButtonOutline).Disabled(p.Loading).OnClick(func() { a.openConflictView(p, rev) })
				}
			})

			ui.Row(c).FillWidth().Gap(t.Space(3)).Children(func() {
				author := rev.AuthorName
				if rev.AuthorEmail != "" {
					author = fmt.Sprintf("%s <%s>", rev.AuthorName, rev.AuthorEmail)
				}
				components.Text(c, a.tr.T("detail.author")+": "+author).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
				components.Text(c, query.ShortTime(rev.AuthorTime)).Font(a.theme.MonoFont.Family).TextColor(t.TextMuted).SingleLine()
			})

			a.renderRevisionDescription(c, p, rev)
		})

		if isOther {
			a.renderReviewPanel(c, p, rev)
		}

		// 变更文件 Outline 树
		ui.Column(c).FillWidth().Grow(1).MinHeight(0).Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(panelRadius).Clip().Children(func() {
			ui.Row(c).FillWidth().Padding(t.Space(1.5), t.Space(2.5)).Background(t.Background).AlignItems(ui.Center).Children(func() {
				components.Text(c, a.tr.Tf("detail.files_header", len(p.Files))).Bold().FontSize(12)
			})
			ui.Box(c).FillWidth().Height(1).Background(a.theme.PanelDivider)
			if len(p.Files) == 0 {
				ui.Column(c).FillWidth().Grow(1).MinHeight(0).Center().Children(func() {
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
						a.saveRevisionReview(p, rev, func(store *review.Store, resolved jj.Revision) error {
							return store.SetFileReviewed(resolved, path, reviewer, checked)
						}, nil)
					}
				}
				a.renderChangedFileTreeWithHook(c, &p.FileTree, &p.FileSelectedRow, p.FileTreeData, checkPtr, p.ReviewBusy, onCheckChanged, nil, func(path string) {
					p.SelectedFile = path
					a.loadRevisionPreview(p, rev.CommitID, path, false)
				}, func(m *ui.Menu, path string) {
					a.fileHistoryMenu(m, p, rev.CommitID, path)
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
	a.renderChangedFileTreeWithHook(c, state, selRow, tree, checkPtr, false, nil, nil, onSelectFile, nil)
}

type fileTreeCheckState struct {
	state   ui.CheckState
	partial bool
	sel     int
	total   int
}

func (a *App) renderChangedFileTreeWithHook(
	c *ui.Context,
	state *ui.OutlineState[string],
	selRow *int,
	tree fileTreeData,
	checkPtr func(path string) *bool,
	checksDisabled bool,
	onCheckChanged func(path string, checked bool),
	onDirCheck func(path string, checked bool),
	onSelectFile func(string),
	onFileMenu func(*ui.Menu, string),
) {
	a.renderChangedFileTreeWithState(c, state, selRow, tree, checkPtr, nil, checksDisabled, onCheckChanged, onDirCheck, onSelectFile, onFileMenu)
}

func (a *App) renderChangedFileTreeWithState(
	c *ui.Context,
	state *ui.OutlineState[string],
	selRow *int,
	tree fileTreeData,
	checkPtr func(path string) *bool,
	stateOf func(path string) fileTreeCheckState,
	checksDisabled bool,
	onCheckChanged func(path string, checked bool),
	onDirCheck func(path string, checked bool),
	onSelectFile func(string),
	onFileMenu func(*ui.Menu, string),
) {
	t := c.Theme()
	state.List.RowHeight = 24
	state.List.Selected = selRow
	state.List.SelectionColor = t.Selection
	hasChecks := stateOf != nil || checkPtr != nil
	resolveState := func(f string) ui.CheckState {
		if stateOf != nil {
			return stateOf(f).state
		}
		if checkPtr != nil && *checkPtr(f) {
			return ui.CheckOn
		}
		return ui.CheckOff
	}
	out := ui.Outline(c, state, tree.roots, tree.childrenOf, func(item string) {
		if tree.isDir(item) {
			ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
				if hasChecks && onDirCheck != nil {
					dirState := tree.checkStateUnder(item, resolveState)
					ui.CheckboxState(c.Key("chk-dir-"+item), &dirState, "").Disabled(checksDisabled).
						OnChange(func() { onDirCheck(item, dirState == ui.CheckOn) })
				}
				components.Icon(c, lucide.FolderOpen()).Size(13, 13).TextColor(t.TextMuted)
				components.Text(c, tree.baseName(item)).SingleLine().Ellipsis("…")
			})
			return
		}
		cf := tree.byPath[item]
		statusClr := a.statusColor(cf.Status)
		var st fileTreeCheckState
		if stateOf != nil {
			st = stateOf(item)
		}
		row := ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center)
		if onFileMenu != nil {
			row.ContextMenu(func(m *ui.Menu) { onFileMenu(m, item) })
		}
		row.Children(func() {
			if stateOf != nil {
				chkState := st.state
				chk := ui.CheckboxState(c.Key("chk-"+item), &chkState, "").Disabled(checksDisabled)
				if onCheckChanged != nil {
					chk.OnChange(func() { onCheckChanged(item, chkState == ui.CheckOn) })
				}
			} else if checkPtr != nil {
				ptr := checkPtr(item)
				chk := components.Checkbox(c.Key("chk-"+item), ptr, "").Disabled(checksDisabled)
				if onCheckChanged != nil {
					chk.OnChange(func() { onCheckChanged(item, *ptr) })
				}
			}
			components.Text(c, string(cf.Status)).Font(a.theme.MonoFont.Family).Bold().TextColor(statusClr).SingleLine().Width(14)
			if st.partial && st.total > 0 {
				components.Text(c, tree.baseName(item)).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
				components.Text(c.Key("partial-count-"+item), a.tr.Tf("wc.partial_changes_count", st.sel, st.total)).
					Italic().FontSize(11).TextColor(t.TextMuted).SingleLine().Shrink(0)
				ui.Spacer(c)
			} else {
				components.Text(c, tree.baseName(item)).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			}
			if cf.Added > 0 {
				components.Text(c, fmt.Sprintf("+%d", cf.Added)).Font(a.theme.MonoFont.Family).TextColor(a.theme.Added).SingleLine()
			}
			if cf.Deleted > 0 {
				components.Text(c, fmt.Sprintf("-%d", cf.Deleted)).Font(a.theme.MonoFont.Family).TextColor(a.theme.Deleted).SingleLine()
			}
		})
	}).FillWidth().Grow(1).MinHeight(0)

	if out.Changed() && *selRow >= 0 && *selRow < state.Rows() {
		item := state.Item(*selRow)
		if !tree.isDir(item) && onSelectFile != nil {
			onSelectFile(item)
		}
	}
}
