package uiapp

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/jj"
	"jjgo/internal/theme"
	"jjgo/internal/uiapp/query"
)

func (a *App) opsBucketLabels() query.OpsBucketLabels {
	return query.OpsBucketLabels{
		All:     a.tr.T("ops.time.all"),
		Root:    a.tr.T("ops.bucket.root"),
		Unknown: a.tr.T("ops.bucket.unknown"),
	}
}

type opsPageViewCacheKey struct {
	opID           string
	lenOps         int
	firstID        string
	lastID         string
	showSnapshots  bool
	page           int
	pageSize       int
	timeUnit       query.OpsTimeUnit
	selectedBucket string
	labels         query.OpsBucketLabels
}

type opsPageViewCache struct {
	valid bool
	key   opsPageViewCacheKey
	view  query.OpsPageView
}

func (a *App) cachedOpsPageView(p *ProjectUIState) query.OpsPageView {
	return *a.cachedOpsPageViewPtr(p)
}

func (a *App) cachedOpsPageViewPtr(p *ProjectUIState) *query.OpsPageView {
	labels := a.opsBucketLabels()
	var firstID, lastID string
	if n := len(p.Operations); n > 0 {
		firstID = p.Operations[0].ID
		lastID = p.Operations[n-1].ID
	}
	key := opsPageViewCacheKey{
		opID:           p.OpID,
		lenOps:         len(p.Operations),
		firstID:        firstID,
		lastID:         lastID,
		showSnapshots:  p.OpsShowSnapshots,
		page:           p.OpsPagination.Page,
		pageSize:       p.OpsPagination.PageSize,
		timeUnit:       p.OpsPagination.TimeUnit,
		selectedBucket: p.OpsPagination.SelectedBucket,
		labels:         labels,
	}
	if p.opsPageCache.valid && p.opsPageCache.key == key {
		return &p.opsPageCache.view
	}
	view := query.BuildOpsPageView(p.Operations, p.OpsShowSnapshots, p.OpsPagination, labels)
	p.opsPageCache = opsPageViewCache{valid: true, key: key, view: view}
	return &p.opsPageCache.view
}

func hasAbandonableOperations(p *ProjectUIState) bool {
	if p == nil || p.OpID == "" {
		return false
	}
	if p.OpsPagination.HasMore {
		return true
	}
	for _, op := range p.Operations {
		if !op.Current && !op.Root {
			return true
		}
	}
	return false
}

func (a *App) renderOperationsView(c *ui.Context, p *ProjectUIState) {
	p.clearOpsAbandonBackupIfStale()
	t := c.Theme()
	// 1. 若尚无操作记录则渲染加载、错误重试或空状态。
	if len(p.Operations) == 0 {
		a.renderOpsEmptyState(c, p)
		return
	}

	// 2. 构建并规范化分页视图模型，同步当前页码与选中时间桶。
	view := a.cachedOpsPageViewPtr(p)
	p.OpsPagination.PageSize = view.PageSize
	if view.Page > 0 {
		p.OpsPagination.Page = view.Page
	}
	if p.OpsPagination.TimeUnit != query.OpsTimeAll && view.ActiveBucketIndex >= 0 {
		p.OpsPagination.SelectedBucket = view.ActiveBucket.Key
	}

	// 3. 渲染左侧操作列表面板（标题、时间栏、回退栏、表格、分页栏）与右侧详情面板。
	ui.SplitPercent(c.Key("ops-main-split"), &p.OpsSplitRatio, func() {
		ui.Column(c).Key("ops-left-pane").Fill().Background(t.Surface).Border(1, t.Border).Radius(panelRadius).Clip().Children(func() {
			a.renderOpsLeftHeader(c, p, view)
			ui.Box(c).FillWidth().Height(1).Background(t.Border)

			view = a.renderOpsTimeToolbar(c, p, view)
			a.renderOpsAbandonBackupBar(c, p)

			if len(view.PageOps) == 0 {
				ui.Column(c).FillWidth().Grow(1).MinHeight(0).Center().Padding(t.Space(4)).Children(func() {
					components.Text(c, a.tr.T("ops.snapshots.all_hidden")).TextColor(t.TextMuted)
				})
				return
			}

			a.renderOpsTable(c, p, view.PageOps)

			if len(view.ActiveBucket.Operations) > 0 {
				a.renderOpsPaginationBar(c, p, view)
			}
		})
	}, func() {
		a.renderOpDetailPane(c, p)
	}).SplitReset(48).Fill()
}

func (a *App) renderOpsEmptyState(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	ui.Column(c).Key("ops-view-empty").Fill().Center().Gap(t.Space(2)).Background(t.Surface).Border(1, t.Border).Radius(panelRadius).Children(func() {
		switch {
		case p.OpsPagination.LoadingAll:
			components.Text(c, a.tr.T("status.loading")).TextColor(t.TextMuted)
		case p.OpsPagination.LoadErr != "":
			errText := a.tr.Tf("ops.load_recent_err", p.OpsPagination.LoadErr)
			components.Text(c, errText).FontSize(12).TextColor(t.Danger).MaxWidth(420).Tooltip(errText)
			components.Button(c.Key("ops-load-retry"), a.tr.T("ops.load_retry"), components.ButtonOutline).
				Padding(t.Space(0.5), t.Space(2)).OnClick(func() {
				a.loadRecentOperations(p)
			})
		default:
			components.Text(c, a.tr.T("ops.empty")).TextColor(t.TextMuted)
		}
	})
}

func (a *App) renderOpsLeftHeader(c *ui.Context, p *ProjectUIState, view *query.OpsPageView) {
	t := c.Theme()
	ui.Row(c).FillWidth().Padding(t.Space(1.5), t.Space(2.5)).Gap(t.Space(1.5)).AlignItems(ui.Center).Background(t.Background).Children(func() {
		components.Icon(c, lucide.RotateCcwClock()).Size(14, 14).TextColor(a.theme.SelectedAccent)
		components.Text(c, a.tr.T("ops.title")).Bold().FontSize(13)
		if p.chunkRevert.syncing || len(p.chunkRevert.pending) > 0 {
			msg := a.tr.T("status.syncing_ops")
			if n := len(p.chunkRevert.pending); n > 0 {
				msg = a.tr.Tf("status.syncing_ops_queued", n)
			}
			components.Text(c.Key("ops-syncing-hint"), msg).FontSize(12).TextColor(a.theme.SelectedAccent).SingleLine()
		}
		ui.Spacer(c)
		if view.SnapshotCount > 0 {
			toggleLabel := a.tr.Tf("ops.snapshots.show", view.SnapshotCount)
			toggleVariant := components.ButtonOutline
			if p.OpsShowSnapshots {
				toggleLabel = a.tr.Tf("ops.snapshots.hide", view.SnapshotCount)
				toggleVariant = components.ButtonSecondary
			}
			components.Button(c.Key("ops-toggle-snapshots"), toggleLabel, toggleVariant).
				Padding(t.Space(0.5), t.Space(1.75)).OnClick(func() {
				p.OpsShowSnapshots = !p.OpsShowSnapshots
			})
		}
		if components.Button(c.Key("ops-undo"), a.tr.T("toolbar.undo"), components.ButtonOutline).
			Padding(t.Space(0.5), t.Space(2)).Disabled(p.Loading).Clicked() {
			a.execUndo(p)
		}
		if components.Button(c.Key("ops-redo"), a.tr.T("toolbar.redo"), components.ButtonOutline).
			Padding(t.Space(0.5), t.Space(2)).Disabled(p.Loading).Clicked() {
			a.execRedo(p)
		}
		if components.Button(c.Key("ops-abandon-all"), a.tr.T("ops.abandon_all_btn"), components.ButtonOutline).
			Padding(t.Space(0.5), t.Space(2)).
			TextColor(t.Danger).
			Disabled(p.Loading || !hasAbandonableOperations(p)).Clicked() {
			a.promptOpAbandonAll(p)
		}
	})
}

func (a *App) renderOpsTable(c *ui.Context, p *ProjectUIState, pageOps []jj.Operation) {
	t := c.Theme()
	p.OpSelectedRow = -1
	if p.SelectedOpID != "" {
		for i, op := range pageOps {
			if op.ID == p.SelectedOpID {
				p.OpSelectedRow = i
				break
			}
		}
	}

	p.OpList.RowHeight = theme.RowHeight(a.cfg.RowDensity)
	p.OpList.Selected = &p.OpSelectedRow
	p.OpList.SelectionColor = t.Selection
	p.OpList.Key = func(row int) any {
		if row < 0 || row >= len(pageOps) {
			return row
		}
		return pageOps[row].ID
	}
	p.OpList.CellMenu = func(m *ui.Menu, row, _ int) {
		if row < 0 || row >= len(pageOps) {
			return
		}
		op := pageOps[row]
		disabled := p.Loading || p.OpID == ""
		if m.Item(a.tr.T("ops.restore_btn")).Disabled(disabled || op.Current).Chosen() {
			a.promptOpAction(p, op, false)
		}
		if m.Item(a.tr.T("ops.revert_btn")).Disabled(disabled || op.Root).Chosen() {
			a.promptOpAction(p, op, true)
		}
		m.Separator()
		if m.Item(a.tr.T("ops.abandon_btn")).Disabled(disabled || op.Current || op.Root).Chosen() {
			a.promptOpAbandon(p, op)
		}
		if m.Item(a.tr.T("ops.abandon_before_btn")).Disabled(disabled || op.Current || op.Root).Chosen() {
			a.promptOpAbandonBefore(p, op)
		}
	}
	cols := []ui.TableColumn{
		{ID: "id", Title: a.tr.T("ops.col.id"), Width: 108, MinWidth: 92},
		{ID: "desc", Title: a.tr.T("ops.col.desc")},
		{ID: "user", Title: a.tr.T("ops.col.user"), Width: 120, MinWidth: 80},
		{ID: "time", Title: a.tr.T("ops.col.time"), Width: 130, MinWidth: 90},
	}
	tbl := ui.Table(c, &p.OpList, cols, len(pageOps), func(row, col int) {
		op := pageOps[row]
		selected := row == p.OpSelectedRow
		mutedOrText := t.TextMuted
		if selected {
			mutedOrText = t.Text
		}
		switch col {
		case 0:
			clr := mutedOrText
			if op.Current {
				clr = a.theme.WorkingCopy
				if selected {
					clr = a.theme.SelectedAccent
				}
			}
			el := components.Text(c, op.ShortID()).Font(a.theme.MonoFont.Family).TextColor(clr).SingleLine()
			if op.Current {
				el.Bold()
			}
		case 1:
			a.renderOpDescCell(c, op)
		case 2:
			components.Text(c, op.User).TextColor(mutedOrText).SingleLine().Ellipsis("…")
		case 3:
			components.Text(c, query.ShortTime(op.Time)).Font(a.theme.MonoFont.Family).TextColor(mutedOrText).SingleLine()
		}
	}).FillWidth().Grow(1).MinHeight(0)

	if tbl.Changed() && p.OpSelectedRow >= 0 && p.OpSelectedRow < len(pageOps) {
		op := pageOps[p.OpSelectedRow]
		p.SelectedOpID = op.ID
		a.loadOpShow(p, p.OpID, op.ID)
	}
}

func (a *App) renderOpsTimeToolbar(c *ui.Context, p *ProjectUIState, view *query.OpsPageView) *query.OpsPageView {
	t := c.Theme()
	ui.Row(c.Key("ops-time-toolbar")).FillWidth().Padding(t.Space(1), t.Space(2)).Gap(t.Space(1)).Wrap().AlignItems(ui.Center).Background(t.Background).Children(func() {
		// 1. 渲染时间粒度切换按钮组。
		a.renderOpsUnitButtons(c, p)

		// 2. 非“全部”粒度时渲染时段前后翻页与下拉选择器。
		if p.OpsPagination.TimeUnit != query.OpsTimeAll && len(view.Buckets) > 0 {
			view = a.renderOpsPeriodSelector(c, p, view)
		}

		// 3. 渲染右侧加载状态、错误重试或“加载全部”入口。
		if p.OpsPagination.LoadingAll || p.OpsPagination.LoadErr != "" || p.OpsPagination.HasMore {
			a.renderOpsLoadStatus(c, p)
		}
	})
	ui.Box(c).FillWidth().Height(1).Background(t.Border)
	return view
}

func (a *App) renderOpsUnitButtons(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	units := []struct {
		unit  query.OpsTimeUnit
		key   string
		label string
	}{
		{query.OpsTimeDay, "day", a.tr.T("ops.time.day")},
		{query.OpsTimeWeek, "week", a.tr.T("ops.time.week")},
		{query.OpsTimeMonth, "month", a.tr.T("ops.time.month")},
		{query.OpsTimeAll, "all", a.tr.T("ops.time.all")},
	}
	for _, u := range units {
		unit := u.unit
		variant := components.ButtonOutline
		if p.OpsPagination.TimeUnit == unit {
			variant = components.ButtonSecondary
		}
		components.Button(c.Key("ops-unit-"+u.key), u.label, variant).
			Padding(t.Space(0.5), t.Space(1.5)).OnClick(func() {
			if p.OpsPagination.TimeUnit != unit {
				p.OpsPagination.TimeUnit = unit
				p.OpsPagination.SelectedBucket = ""
				p.OpsPagination.Page = 1
				p.OpList.ScrollTo(0, ui.Start)
			}
		})
	}
}

func (a *App) renderOpsPeriodSelector(c *ui.Context, p *ProjectUIState, view *query.OpsPageView) *query.OpsPageView {
	t := c.Theme()
	bucketLabel := func(b query.OpsTimeBucket) string {
		return fmt.Sprintf("%s (%d)", b.Label, len(b.Operations))
	}

	prevKey := ""
	if view.ActiveBucketIndex > 0 {
		prevKey = view.Buckets[view.ActiveBucketIndex-1].Key
	}
	components.Button(c.Key("ops-period-prev"), "‹", components.ButtonOutline).
		Padding(t.Space(0.5), t.Space(1.25)).
		Label(a.tr.T("ops.period.prev")).Tooltip(a.tr.T("ops.period.prev")).
		Disabled(prevKey == "").OnClick(func() {
		if prevKey != "" {
			p.OpsPagination.SelectedBucket = prevKey
			p.OpsPagination.Page = 1
			p.OpList.ScrollTo(0, ui.Start)
		}
	})

	periodSel := components.Select(c.Key("ops-period-select"), &p.OpsPagination.SelectedBucket)
	periodSel.Trigger.Padding(t.Space(0.5), t.Space(6), t.Space(0.5), t.Space(2)).
		Label(a.tr.T("ops.period.select")).
		Children(func() {
			components.Text(c, bucketLabel(view.ActiveBucket)).FontSize(12).SingleLine().Ellipsis("…")
		})
	periodSel.Popup(func(panel ui.Element) {
		panel.MaxHeight(240)
		ui.Scroll(c.Key("ops-period-choices")).MaxHeight(224).Children(func() {
			for _, b := range view.Buckets {
				bucket := b
				periodSel.Item(bucket.Key).Children(func() {
					components.Text(c, bucketLabel(bucket)).FontSize(12).SingleLine()
				})
			}
		})
	})
	if periodSel.Trigger.Changed() {
		p.OpsPagination.Page = 1
		p.OpList.ScrollTo(0, ui.Start)
		view = a.cachedOpsPageViewPtr(p)
	}

	nextKey := ""
	if view.ActiveBucketIndex >= 0 && view.ActiveBucketIndex < len(view.Buckets)-1 {
		nextKey = view.Buckets[view.ActiveBucketIndex+1].Key
	}
	canLoadMorePeriod := nextKey == "" && p.OpsPagination.HasMore && !p.OpsPagination.LoadingAll
	components.Button(c.Key("ops-period-next"), "›", components.ButtonOutline).
		Padding(t.Space(0.5), t.Space(1.25)).
		Label(a.tr.T("ops.period.next")).Tooltip(a.tr.T("ops.period.next")).
		Disabled(nextKey == "" && !canLoadMorePeriod).OnClick(func() {
		if nextKey != "" {
			p.OpsPagination.SelectedBucket = nextKey
			p.OpsPagination.Page = 1
			p.OpList.ScrollTo(0, ui.Start)
		} else if canLoadMorePeriod {
			a.loadMoreOperations(p, query.OpsLoadIntentNextPeriod)
		}
	})
	return view
}

func (a *App) renderOpsLoadStatus(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	ui.Spacer(c)
	switch {
	case p.OpsPagination.LoadingAll:
		loadingKey := "ops.loading_all"
		if p.OpsPagination.LoadingKind == query.OpsLoadMore {
			loadingKey = "ops.loading_more"
		}
		components.Text(c, a.tr.T(loadingKey)).FontSize(12).TextColor(t.TextMuted).SingleLine()
	case p.OpsPagination.LoadErr != "":
		errKey := "ops.load_err"
		if p.OpsPagination.FailedKind == query.OpsLoadMore {
			errKey = "ops.load_more_err"
		}
		errText := a.tr.Tf(errKey, p.OpsPagination.LoadErr)
		components.Text(c, errText).FontSize(12).TextColor(t.Danger).SingleLine().Ellipsis("…").MaxWidth(220).Tooltip(errText)
		components.Button(c.Key("ops-load-retry"), a.tr.T("ops.load_retry"), components.ButtonOutline).
			Padding(t.Space(0.5), t.Space(1.5)).OnClick(func() {
			if p.OpsPagination.FailedKind == query.OpsLoadMore {
				a.loadMoreOperations(p, p.OpsPagination.FailedIntent)
			} else {
				a.loadAllOperations(p)
			}
		})
	case p.OpsPagination.HasMore:
		hint := a.tr.Tf("ops.loaded_recent", len(p.Operations))
		ui.Row(c).Shrink(0).Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
			components.Text(c, hint).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Tooltip(hint)
			components.Button(c.Key("ops-load-all"), a.tr.T("ops.load_all"), components.ButtonOutline).
				Padding(t.Space(0.5), t.Space(1.5)).OnClick(func() {
				a.loadAllOperations(p)
			})
		})
	}
}

func (a *App) renderOpsAbandonBackupBar(c *ui.Context, p *ProjectUIState) {
	backup := p.OpsAbandonBackup
	if backup == nil {
		return
	}
	t := c.Theme()
	label := backup.Label
	if backup.IsAll || label == "" {
		label = a.tr.T("ops.abandon.backup_all_label")
	}
	shortOld := (jj.Operation{ID: backup.OldOpID}).ShortID()
	msg := a.tr.Tf("ops.abandon.backup_banner", label, shortOld)
	ui.Row(c.Key("ops-abandon-backup-bar")).FillWidth().
		Padding(t.Space(1.25), t.Space(2)).Gap(t.Space(1.5)).
		AlignItems(ui.Center).
		Background(a.theme.SelectedAccent.Alpha(0.10)).
		Children(func() {
			components.Icon(c, lucide.RotateCcwClock()).Size(13, 13).TextColor(a.theme.SelectedAccent).Shrink(0)
			components.Text(c, msg).FontSize(12).TextColor(t.Text).Grow(1).MinWidth(0)
			if components.Button(c.Key("ops-abandon-rollback"), a.tr.T("ops.abandon.rollback_btn"), components.ButtonSecondary).
				Padding(t.Space(0.5), t.Space(1.75)).
				Tooltip(a.tr.T("ops.abandon.rollback_tip")).
				Disabled(p.Loading).Clicked() {
				a.execOpRollback(p)
			}
			if components.Button(c.Key("ops-abandon-dismiss"), a.tr.T("ops.abandon.dismiss_btn"), components.ButtonOutline).
				Padding(t.Space(0.5), t.Space(1.75)).
				Disabled(p.Loading).Clicked() {
				p.OpsAbandonBackup = nil
			}
		})
	ui.Box(c).FillWidth().Height(1).Background(t.Border)
}

func (a *App) renderOpsPaginationBar(c *ui.Context, p *ProjectUIState, view *query.OpsPageView) {
	t := c.Theme()
	ui.Box(c).FillWidth().Height(1).Background(t.Border)
	ui.Row(c.Key("ops-pagination-bar")).FillWidth().Padding(t.Space(1), t.Space(2)).Gap(t.Space(1.5)).AlignItems(ui.Center).Background(t.Background).Children(func() {
		// 1. 渲染当页范围与时间跨度摘要。
		summary := a.formatOpsPaginationSummary(p, view)
		components.Text(c, summary).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Grow(1).MinWidth(0).Tooltip(summary)
		// 2. 渲染翻页按钮、页码跳转与每页条数选择器。
		a.renderOpsPaginationControls(c, p, view)
	})
}

func (a *App) formatOpsPaginationSummary(p *ProjectUIState, view *query.OpsPageView) string {
	rangeKey := "ops.page.range"
	if p.OpsPagination.HasMore && (p.OpsPagination.TimeUnit == query.OpsTimeAll || view.ActiveBucketIndex == len(view.Buckets)-1) {
		rangeKey = "ops.page.range_more"
	}
	summary := a.tr.Tf(rangeKey, view.RangeStart, view.RangeEnd, len(view.ActiveBucket.Operations))
	if view.PageOldestTime != "" && view.PageNewestTime != "" && view.PageOldestTime != view.PageNewestTime {
		return summary + " · " + view.PageOldestTime + " ~ " + view.PageNewestTime
	}
	if view.PageOldestTime != "" {
		return summary + " · " + view.PageOldestTime
	}
	if view.PageNewestTime != "" {
		return summary + " · " + view.PageNewestTime
	}
	return summary
}

func (a *App) renderOpsPaginationControls(c *ui.Context, p *ProjectUIState, view *query.OpsPageView) {
	t := c.Theme()
	ui.Row(c).Shrink(0).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
		prevPage := max(1, view.Page-1)
		nextPage := min(view.TotalPages, view.Page+1)
		lastPage := view.TotalPages

		components.Button(c.Key("ops-page-first"), "«", components.ButtonOutline).
			Padding(t.Space(0.5), t.Space(1.25)).
			Label(a.tr.T("ops.page.first")).Tooltip(a.tr.T("ops.page.first")).
			Disabled(view.Page <= 1).OnClick(func() {
			p.OpsPagination.Page = 1
			p.OpList.ScrollTo(0, ui.Start)
		})
		components.Button(c.Key("ops-page-prev"), "‹", components.ButtonOutline).
			Padding(t.Space(0.5), t.Space(1.25)).
			Label(a.tr.T("ops.page.prev")).Tooltip(a.tr.T("ops.page.prev")).
			Disabled(view.Page <= 1).OnClick(func() {
			p.OpsPagination.Page = prevPage
			p.OpList.ScrollTo(0, ui.Start)
		})

		pageSel := components.Select(c.Key("ops-page-select"), &p.OpsPagination.Page)
		pageSel.Trigger.Padding(t.Space(0.5), t.Space(6), t.Space(0.5), t.Space(1.75)).
			Label(a.tr.T("ops.page.select")).
			Disabled(view.TotalPages <= 1).
			Children(func() {
				components.Text(c, a.tr.Tf("ops.page.indicator", view.Page, view.TotalPages)).FontSize(12).SingleLine()
			})
		pageSel.Popup(func(panel ui.Element) {
			panel.MaxHeight(240)
			ui.Scroll(c.Key("ops-page-choices")).MaxHeight(224).Children(func() {
				for _, ps := range view.Pages {
					itemLabel := fmt.Sprintf("%d", ps.Page)
					if ps.TimeRange != "" {
						itemLabel = fmt.Sprintf("%d · %s", ps.Page, ps.TimeRange)
					}
					pageSel.Item(ps.Page).Children(func() {
						components.Text(c, itemLabel).FontSize(12).SingleLine()
					})
				}
			})
		})
		pageSel.Trigger.OnChange(func() {
			p.OpList.ScrollTo(0, ui.Start)
		})

		canLoadMorePage := view.Page >= view.TotalPages &&
			p.OpsPagination.HasMore &&
			!p.OpsPagination.LoadingAll &&
			(p.OpsPagination.TimeUnit == query.OpsTimeAll || view.ActiveBucketIndex == len(view.Buckets)-1)
		components.Button(c.Key("ops-page-next"), "›", components.ButtonOutline).
			Padding(t.Space(0.5), t.Space(1.25)).
			Label(a.tr.T("ops.page.next")).Tooltip(a.tr.T("ops.page.next")).
			Disabled(view.Page >= view.TotalPages && !canLoadMorePage).OnClick(func() {
			if view.Page < view.TotalPages {
				p.OpsPagination.Page = nextPage
				p.OpList.ScrollTo(0, ui.Start)
			} else if canLoadMorePage {
				a.loadMoreOperations(p, query.OpsLoadIntentNextPage)
			}
		})
		components.Button(c.Key("ops-page-last"), "»", components.ButtonOutline).
			Padding(t.Space(0.5), t.Space(1.25)).
			Label(a.tr.T("ops.page.last")).Tooltip(a.tr.T("ops.page.last")).
			Disabled(view.Page >= view.TotalPages).OnClick(func() {
			p.OpsPagination.Page = lastPage
			p.OpList.ScrollTo(0, ui.Start)
		})

		sizeSel := components.Select(c.Key("ops-page-size"), &p.OpsPagination.PageSize)
		sizeSel.Trigger.Padding(t.Space(0.5), t.Space(6), t.Space(0.5), t.Space(1.75)).
			Label(a.tr.T("ops.page.size_label")).
			Children(func() {
				components.Text(c, a.tr.Tf("ops.page.size", view.PageSize)).FontSize(12).SingleLine()
			})
		sizeSel.Popup(func(_ ui.Element) {
			for _, sz := range query.OpsPageSizeOptions {
				sizeSel.Item(sz).Children(func() {
					components.Text(c, a.tr.Tf("ops.page.size", sz)).FontSize(12).SingleLine()
				})
			}
		})
		sizeSel.Trigger.OnChange(func() {
			p.OpsPagination.Page = 1
			p.OpList.ScrollTo(0, ui.Start)
		})
	})
}

func (a *App) renderOpDescCell(c *ui.Context, op jj.Operation) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Clip().Children(func() {
		if op.Current {
			components.Badge(c, a.tr.T("ops.badge.current"), components.BadgeOptions{Tone: components.BadgeAccent})
		}
		if op.Snapshot {
			components.Badge(c, a.tr.T("ops.badge.snapshot"), components.BadgeOptions{Tone: components.BadgeNeutral})
		}
		if op.Root {
			components.Badge(c, a.tr.T("ops.badge.root"), components.BadgeOptions{Tone: components.BadgeNeutral})
		}
		desc := strings.TrimSpace(op.Description)
		if desc == "" {
			desc = "-"
		}
		el := components.Text(c, desc).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		if op.Current {
			el.Bold()
		}
	})
}

func (a *App) renderOpDetailPane(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	op := p.selectedOperation()
	if op == nil {
		ui.Column(c).Fill().Center().Background(t.Surface).Border(1, t.Border).Radius(panelRadius).Children(func() {
			components.Text(c, a.tr.T("ops.select_op")).TextColor(t.TextMuted)
		})
		return
	}

	ui.Column(c).Key("ops-right-pane").Fill().Background(t.Surface).Border(1, t.Border).Radius(panelRadius).Clip().Children(func() {
		ui.Column(c).FillWidth().Padding(t.Space(2.5)).Gap(t.Space(1.5)).Background(t.Background).Children(func() {
			ui.Row(c).FillWidth().Gap(t.Space(2)).AlignItems(ui.Center).Wrap().Children(func() {
				components.Text(c, op.ShortID()).Font(a.theme.MonoFont.Family).Bold()
				if op.Current {
					components.Badge(c, a.tr.T("ops.badge.current"), components.BadgeOptions{Tone: components.BadgeAccent})
				}
				if op.WorkspaceName != "" {
					components.Badge(c, op.WorkspaceName)
				}
				ui.Spacer(c)
				if components.Button(c.Key("ops-revert-btn"), a.tr.T("ops.revert_btn"), components.ButtonOutline).
					Disabled(p.Loading || op.Root || p.OpID == "").Clicked() {
					a.promptOpAction(p, *op, true)
				}
				if components.Button(c.Key("ops-restore-btn"), a.tr.T("ops.restore_btn"), components.ButtonOutline).
					TextColor(t.Danger).
					Disabled(p.Loading || op.Current || p.OpID == "").Clicked() {
					a.promptOpAction(p, *op, false)
				}
			})
			components.Text(c, op.Description).Bold()
			meta := fmt.Sprintf("%s  •  %s (%s)", op.User, op.Time, op.Duration)
			components.Text(c, meta).FontSize(12).TextColor(t.TextMuted)
		})
		ui.Box(c).FillWidth().Height(1).Background(t.Border)

		if p.OpShowLoading {
			ui.Column(c).FillWidth().Grow(1).MinHeight(0).Center().Padding(t.Space(4)).Children(func() {
				components.Text(c, a.tr.T("ops.loading_detail")).TextColor(t.TextMuted)
			})
			return
		}
		if p.OpShowErr != "" {
			ui.Column(c).FillWidth().Grow(1).MinHeight(0).Center().Padding(t.Space(4)).Children(func() {
				components.Text(c, p.OpShowErr).TextColor(t.Danger)
			})
			return
		}
		ui.Scroll(c).FillWidth().Grow(1).MinHeight(0).Padding(t.Space(2.5)).Background(a.theme.ConsoleBg).Children(func() {
			txt := strings.TrimSpace(p.OpShowText)
			if txt == "" {
				txt = op.ID
			}
			components.Text(c, txt).Font(a.theme.MonoFont.Family)
		})
	})
}
