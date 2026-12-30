package uiapp

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/theme"
	"jjgo/internal/uiapp/query"
	"jjgo/internal/uikit"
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

func (a *App) renderOperationsView(p *ProjectUIState) {
	c := ui.Current()
	p.clearOpsAbandonBackupIfStale()
	t := c.Theme()
	// 1. 若尚无操作记录则渲染加载、错误重试或空状态。
	if len(p.Operations) == 0 {
		a.renderOpsEmptyState(p)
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
	// TODO(mygo 1.0): ui.SplitPercent takes a signal in 1.0, not a pointer: keep p.OpsSplitRatio in a *ui.Signal and pass it
	// TODO(mygo 1.0): SplitReset is a split's .Reset in 1.0, called before Style
	ui.SplitPercent(&p.OpsSplitRatio, func() {
		ui.Column().Key("ops-left-pane").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(panelRadius), s.Overflow(s.Clip)).Children(func() {
			a.renderOpsLeftHeader(p, view)
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))

			view = a.renderOpsTimeToolbar(p, view)
			a.renderOpsAbandonBackupBar(p)

			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(view.PageOps) == 0 {
				// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Padding(t.Space(4))).Children(func() {
					uikit.Text(a.tr.T("ops.snapshots.all_hidden")).TextColor(s.Palette.TextMuted)
				})
				return
			}

			a.renderOpsTable(p, view.PageOps)

			if len(view.ActiveBucket.Operations) > 0 {
				a.renderOpsPaginationBar(p, view)
			}
		})
	}, func() {
		a.renderOpDetailPane(p)
	}).Key("ops-main-split").
		SplitReset(48).Style(s.Width(s.Fill), s.Height(s.Fill))
}

func (a *App) renderOpsEmptyState(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("ops-view-empty").Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(t.Space(2)), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(panelRadius)).Children(func() {
		switch {
		case p.OpsPagination.LoadingAll:
			uikit.Text(a.tr.T("status.loading")).TextColor(s.Palette.TextMuted)
		case p.OpsPagination.LoadErr != "":
			errText := a.tr.Tf("ops.load_recent_err", p.OpsPagination.LoadErr)
			uikit.Text(errText).FontSize(12).TextColor(s.Palette.Danger).MaxWidth(420).Tooltip(errText)
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			uikit.Button(c.Key("ops-load-retry"), a.tr.T("ops.load_retry"), uikit.ButtonOutline).
				Padding(t.Space(0.5), t.Space(2)).OnClick(func() {
				a.loadRecentOperations(p)
			})
		default:
			uikit.Text(a.tr.T("ops.empty")).TextColor(s.Palette.TextMuted)
		}
	})
}

func (a *App) renderOpsLeftHeader(p *ProjectUIState, view *query.OpsPageView) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(1.5), t.Space(2.5)), s.Gap(t.Space(1.5)), s.Align(s.Center), s.Background(s.Palette.Background)).Children(func() {
		uikit.Icon(icons.RotateCcwClock()).Size(14, 14).TextColor(a.theme.SelectedAccent)
		uikit.Text(a.tr.T("ops.title")).Bold().FontSize(13)
		if p.chunkRevert.syncing || len(p.chunkRevert.pending) > 0 {
			msg := a.tr.T("status.syncing_ops")
			if n := len(p.chunkRevert.pending); n > 0 {
				msg = a.tr.Tf("status.syncing_ops_queued", n)
			}
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			uikit.Text(c.Key("ops-syncing-hint"), msg).FontSize(12).TextColor(a.theme.SelectedAccent).SingleLine()
		}
		ui.Spacer()
		if view.SnapshotCount > 0 {
			toggleLabel := a.tr.Tf("ops.snapshots.show", view.SnapshotCount)
			toggleVariant := uikit.ButtonOutline
			if p.OpsShowSnapshots {
				toggleLabel = a.tr.Tf("ops.snapshots.hide", view.SnapshotCount)
				toggleVariant = uikit.ButtonSecondary
			}
			uikit.Button(c.Key("ops-toggle-snapshots"), toggleLabel, toggleVariant).
				Padding(t.Space(0.5), t.Space(1.75)).OnClick(func() {
				p.OpsShowSnapshots = !p.OpsShowSnapshots
			})
		}
		if uikit.Button(c.Key("ops-undo"), a.tr.T("toolbar.undo"), uikit.ButtonOutline).
			Padding(t.Space(0.5), t.Space(2)).Disabled(p.Loading).Clicked() {
			a.execUndo(p)
		}
		if uikit.Button(c.Key("ops-redo"), a.tr.T("toolbar.redo"), uikit.ButtonOutline).
			Padding(t.Space(0.5), t.Space(2)).Disabled(p.Loading).Clicked() {
			a.execRedo(p)
		}
		if uikit.Button(c.Key("ops-abandon-all"), a.tr.T("ops.abandon_all_btn"), uikit.ButtonOutline).
			Padding(t.Space(0.5), t.Space(2)).
			TextColor(s.Palette.Danger).
			Disabled(p.Loading || !hasAbandonableOperations(p)).Clicked() {
			a.promptOpAbandonAll(p)
		}
	})
}

func (a *App) renderOpsTable(p *ProjectUIState, pageOps []jj.Operation) {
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
	p.OpList.SelectionColor = s.Palette.Selection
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
		m.Item(a.tr.T("ops.restore_btn")).Disabled(disabled || op.Current).OnClick(func() {
			a.promptOpAction(p, op, false)
		})
		m.Item(a.tr.T("ops.revert_btn")).Disabled(disabled || op.Root).OnClick(func() {
			a.promptOpAction(p, op, true)
		})
		m.Separator()
		m.Item(a.tr.T("ops.abandon_btn")).Disabled(disabled || op.Current || op.Root).OnClick(func() {
			a.promptOpAbandon(p, op)
		})
		m.Item(a.tr.T("ops.abandon_before_btn")).Disabled(disabled || op.Current || op.Root).OnClick(func() {
			a.promptOpAbandonBefore(p, op)
		})
	}
	cols := []ui.TableColumn{
		{ID: "id", Title: a.tr.T("ops.col.id"), Width: 108, MinWidth: 92},
		{ID: "desc", Title: a.tr.T("ops.col.desc")},
		{ID: "user", Title: a.tr.T("ops.col.user"), Width: 120, MinWidth: 80},
		{ID: "time", Title: a.tr.T("ops.col.time"), Width: 130, MinWidth: 90},
	}
	// TODO(mygo 1.0): ui.Table takes the items and a key in 1.0, not a *ListState: ui.Table(items, key, columns, func(it T, col int) { … }); selection is .Select or .SelectMany
	tbl := ui.Table(&p.OpList, cols, len(pageOps), func(row, col int) {
		op := pageOps[row]
		selected := row == p.OpSelectedRow
		mutedOrText := s.Palette.TextMuted
		if selected {
			mutedOrText = s.Palette.Text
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
			el := uikit.Text(op.ShortID()).Font(a.theme.MonoFont.Family).TextColor(clr).SingleLine()
			if op.Current {
				el.Bold()
			}
		case 1:
			a.renderOpDescCell(op)
		case 2:
			uikit.Text(op.User).TextColor(mutedOrText).SingleLine().Ellipsis("…")
		case 3:
			uikit.Text(query.ShortTime(op.Time)).Font(a.theme.MonoFont.Family).TextColor(mutedOrText).SingleLine()
		}
	}).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))

	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if tbl.Changed() && p.OpSelectedRow >= 0 && p.OpSelectedRow < len(pageOps) {
		op := pageOps[p.OpSelectedRow]
		p.SelectedOpID = op.ID
		a.loadOpShow(p, p.OpID, op.ID)
	}
}

func (a *App) renderOpsTimeToolbar(p *ProjectUIState, view *query.OpsPageView) *query.OpsPageView {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("ops-time-toolbar").Style(s.Width(s.Fill), s.Padding(t.Space(1), t.Space(2)), s.Gap(t.Space(1)), s.Wrap(true), s.Align(s.Center), s.Background(s.Palette.Background)).Children(func() {
		// 1. 渲染时间粒度切换按钮组。
		a.renderOpsUnitButtons(p)

		// 2. 非“全部”粒度时渲染时段前后翻页与下拉选择器。
		if p.OpsPagination.TimeUnit != query.OpsTimeAll && len(view.Buckets) > 0 {
			view = a.renderOpsPeriodSelector(p, view)
		}

		// 3. 渲染右侧加载状态、错误重试或“加载全部”入口。
		if p.OpsPagination.LoadingAll || p.OpsPagination.LoadErr != "" || p.OpsPagination.HasMore {
			a.renderOpsLoadStatus(p)
		}
	})
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
	return view
}

func (a *App) renderOpsUnitButtons(p *ProjectUIState) {
	c := ui.Current()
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
		variant := uikit.ButtonOutline
		if p.OpsPagination.TimeUnit == unit {
			variant = uikit.ButtonSecondary
		}
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		uikit.Button(c.Key("ops-unit-"+u.key), u.label, variant).
			Padding(t.Space(0.5), t.Space(1.5)).OnClick(func() {
			if p.OpsPagination.TimeUnit != unit {
				p.OpsPagination.TimeUnit = unit
				p.OpsPagination.SelectedBucket = ""
				p.OpsPagination.Page = 1
				p.OpList.ScrollTo(0, s.Start)
			}
		})
	}
}

func (a *App) renderOpsPeriodSelector(p *ProjectUIState, view *query.OpsPageView) *query.OpsPageView {
	c := ui.Current()
	t := c.Theme()
	bucketLabel := func(b query.OpsTimeBucket) string {
		return fmt.Sprintf("%s (%d)", b.Label, len(b.Operations))
	}

	prevKey := ""
	if view.ActiveBucketIndex > 0 {
		prevKey = view.Buckets[view.ActiveBucketIndex-1].Key
	}
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	uikit.Button(c.Key("ops-period-prev"), "‹", uikit.ButtonOutline).
		Padding(t.Space(0.5), t.Space(1.25)).
		Label(a.tr.T("ops.period.prev")).Tooltip(a.tr.T("ops.period.prev")).
		Disabled(prevKey == "").OnClick(func() {
		if prevKey != "" {
			p.OpsPagination.SelectedBucket = prevKey
			p.OpsPagination.Page = 1
			p.OpList.ScrollTo(0, s.Start)
		}
	})

	periodSelTrigger, periodSel := uikit.Select(c.Key("ops-period-select"), &p.OpsPagination.SelectedBucket)
	periodSelTrigger.Padding(t.Space(0.5), t.Space(6), t.Space(0.5), t.Space(2)).
		Label(a.tr.T("ops.period.select")).
		Children(func() {
			uikit.Text(bucketLabel(view.ActiveBucket)).FontSize(12).SingleLine().Ellipsis("…")
		})
	periodSel.Popup(func(panel ui.Element) {
		// TODO(mygo 1.0): .MaxHeight is an attribute now: put s.MaxHeight(…) in the element's Style, given a signal or a function of the state
		panel.MaxHeight(240)
		ui.ScrollView().Key("ops-period-choices").Style(s.MaxHeight(224)).Children(func() {
			for _, b := range view.Buckets {
				bucket := b
				periodSel.Item(bucket.Key).Children(func() {
					uikit.Text(bucketLabel(bucket)).FontSize(12).SingleLine()
				})
			}
		})
	})
	if periodSelTrigger.Changed() {
		p.OpsPagination.Page = 1
		p.OpList.ScrollTo(0, s.Start)
		view = a.cachedOpsPageViewPtr(p)
	}

	nextKey := ""
	if view.ActiveBucketIndex >= 0 && view.ActiveBucketIndex < len(view.Buckets)-1 {
		nextKey = view.Buckets[view.ActiveBucketIndex+1].Key
	}
	canLoadMorePeriod := nextKey == "" && p.OpsPagination.HasMore && !p.OpsPagination.LoadingAll
	uikit.Button(c.Key("ops-period-next"), "›", uikit.ButtonOutline).
		Padding(t.Space(0.5), t.Space(1.25)).
		Label(a.tr.T("ops.period.next")).Tooltip(a.tr.T("ops.period.next")).
		Disabled(nextKey == "" && !canLoadMorePeriod).OnClick(func() {
		if nextKey != "" {
			p.OpsPagination.SelectedBucket = nextKey
			p.OpsPagination.Page = 1
			p.OpList.ScrollTo(0, s.Start)
		} else if canLoadMorePeriod {
			a.loadMoreOperations(p, query.OpsLoadIntentNextPeriod)
		}
	})
	return view
}

func (a *App) renderOpsLoadStatus(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	ui.Spacer()
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case p.OpsPagination.LoadingAll:
		loadingKey := "ops.loading_all"
		if p.OpsPagination.LoadingKind == query.OpsLoadMore {
			loadingKey = "ops.loading_more"
		}
		uikit.Text(a.tr.T(loadingKey)).FontSize(12).TextColor(s.Palette.TextMuted).SingleLine()
	case p.OpsPagination.LoadErr != "":
		errKey := "ops.load_err"
		if p.OpsPagination.FailedKind == query.OpsLoadMore {
			errKey = "ops.load_more_err"
		}
		errText := a.tr.Tf(errKey, p.OpsPagination.LoadErr)
		uikit.Text(errText).FontSize(12).TextColor(s.Palette.Danger).SingleLine().Ellipsis("…").MaxWidth(220).Tooltip(errText)
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		uikit.Button(c.Key("ops-load-retry"), a.tr.T("ops.load_retry"), uikit.ButtonOutline).
			Padding(t.Space(0.5), t.Space(1.5)).OnClick(func() {
			if p.OpsPagination.FailedKind == query.OpsLoadMore {
				a.loadMoreOperations(p, p.OpsPagination.FailedIntent)
			} else {
				a.loadAllOperations(p)
			}
		})
	case p.OpsPagination.HasMore:
		hint := a.tr.Tf("ops.loaded_recent", len(p.Operations))
		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.NoShrink(true), s.Gap(t.Space(1.5)), s.Align(s.Center)).Children(func() {
			uikit.Text(hint).FontSize(12).TextColor(s.Palette.TextMuted).SingleLine().Ellipsis("…").Tooltip(hint)
			uikit.Button(c.Key("ops-load-all"), a.tr.T("ops.load_all"), uikit.ButtonOutline).
				Padding(t.Space(0.5), t.Space(1.5)).OnClick(func() {
				a.loadAllOperations(p)
			})
		})
	}
}

func (a *App) renderOpsAbandonBackupBar(p *ProjectUIState) {
	c := ui.Current()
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
	// TODO(mygo 1.0): .Padding(t.Space(1.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(a.theme.SelectedAccent.Alpha(0.10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("ops-abandon-backup-bar").Style(s.Width(s.Fill), s.Padding(t.Space(1.25), t.Space(2)), s.Gap(t.Space(1.5)), s.Align(s.Center), s.Background(a.theme.SelectedAccent.Alpha(0.10))).
		Children(func() {
			uikit.Icon(icons.RotateCcwClock()).Size(13, 13).TextColor(a.theme.SelectedAccent).Shrink(0)
			uikit.Text(msg).FontSize(12).TextColor(s.Palette.Text).Grow(1).MinWidth(0)
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			if uikit.Button(c.Key("ops-abandon-rollback"), a.tr.T("ops.abandon.rollback_btn"), uikit.ButtonSecondary).
				Padding(t.Space(0.5), t.Space(1.75)).
				Tooltip(a.tr.T("ops.abandon.rollback_tip")).
				Disabled(p.Loading).Clicked() {
				a.execOpRollback(p)
			}
			if uikit.Button(c.Key("ops-abandon-dismiss"), a.tr.T("ops.abandon.dismiss_btn"), uikit.ButtonOutline).
				Padding(t.Space(0.5), t.Space(1.75)).
				Disabled(p.Loading).Clicked() {
				p.OpsAbandonBackup = nil
			}
		})
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
}

func (a *App) renderOpsPaginationBar(p *ProjectUIState, view *query.OpsPageView) {
	c := ui.Current()
	t := c.Theme()
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
	// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("ops-pagination-bar").Style(s.Width(s.Fill), s.Padding(t.Space(1), t.Space(2)), s.Gap(t.Space(1.5)), s.Align(s.Center), s.Background(s.Palette.Background)).Children(func() {
		// 1. 渲染当页范围与时间跨度摘要。
		summary := a.formatOpsPaginationSummary(p, view)
		uikit.Text(summary).FontSize(12).TextColor(s.Palette.TextMuted).SingleLine().Ellipsis("…").Grow(1).MinWidth(0).Tooltip(summary)
		// 2. 渲染翻页按钮、页码跳转与每页条数选择器。
		a.renderOpsPaginationControls(p, view)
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

func (a *App) renderOpsPaginationControls(p *ProjectUIState, view *query.OpsPageView) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.NoShrink(true), s.Gap(t.Space(1)), s.Align(s.Center)).Children(func() {
		prevPage := max(1, view.Page-1)
		nextPage := min(view.TotalPages, view.Page+1)
		lastPage := view.TotalPages

		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		uikit.Button(c.Key("ops-page-first"), "«", uikit.ButtonOutline).
			Padding(t.Space(0.5), t.Space(1.25)).
			Label(a.tr.T("ops.page.first")).Tooltip(a.tr.T("ops.page.first")).
			Disabled(view.Page <= 1).OnClick(func() {
			p.OpsPagination.Page = 1
			p.OpList.ScrollTo(0, s.Start)
		})
		uikit.Button(c.Key("ops-page-prev"), "‹", uikit.ButtonOutline).
			Padding(t.Space(0.5), t.Space(1.25)).
			Label(a.tr.T("ops.page.prev")).Tooltip(a.tr.T("ops.page.prev")).
			Disabled(view.Page <= 1).OnClick(func() {
			p.OpsPagination.Page = prevPage
			p.OpList.ScrollTo(0, s.Start)
		})

		pageSelTrigger, pageSel := uikit.Select(c.Key("ops-page-select"), &p.OpsPagination.Page)
		pageSelTrigger.Padding(t.Space(0.5), t.Space(6), t.Space(0.5), t.Space(1.75)).
			Label(a.tr.T("ops.page.select")).
			Disabled(view.TotalPages <= 1).
			Children(func() {
				uikit.Text(a.tr.Tf("ops.page.indicator", view.Page, view.TotalPages)).FontSize(12).SingleLine()
			})
		pageSel.Popup(func(panel ui.Element) {
			// TODO(mygo 1.0): .MaxHeight is an attribute now: put s.MaxHeight(…) in the element's Style, given a signal or a function of the state
			panel.MaxHeight(240)
			ui.ScrollView().Key("ops-page-choices").Style(s.MaxHeight(224)).Children(func() {
				for _, ps := range view.Pages {
					itemLabel := fmt.Sprintf("%d", ps.Page)
					if ps.TimeRange != "" {
						itemLabel = fmt.Sprintf("%d · %s", ps.Page, ps.TimeRange)
					}
					pageSel.Item(ps.Page).Children(func() {
						uikit.Text(itemLabel).FontSize(12).SingleLine()
					})
				}
			})
		})
		pageSelTrigger.OnChange(func() {
			p.OpList.ScrollTo(0, s.Start)
		})

		canLoadMorePage := view.Page >= view.TotalPages &&
			p.OpsPagination.HasMore &&
			!p.OpsPagination.LoadingAll &&
			(p.OpsPagination.TimeUnit == query.OpsTimeAll || view.ActiveBucketIndex == len(view.Buckets)-1)
		uikit.Button(c.Key("ops-page-next"), "›", uikit.ButtonOutline).
			Padding(t.Space(0.5), t.Space(1.25)).
			Label(a.tr.T("ops.page.next")).Tooltip(a.tr.T("ops.page.next")).
			Disabled(view.Page >= view.TotalPages && !canLoadMorePage).OnClick(func() {
			if view.Page < view.TotalPages {
				p.OpsPagination.Page = nextPage
				p.OpList.ScrollTo(0, s.Start)
			} else if canLoadMorePage {
				a.loadMoreOperations(p, query.OpsLoadIntentNextPage)
			}
		})
		uikit.Button(c.Key("ops-page-last"), "»", uikit.ButtonOutline).
			Padding(t.Space(0.5), t.Space(1.25)).
			Label(a.tr.T("ops.page.last")).Tooltip(a.tr.T("ops.page.last")).
			Disabled(view.Page >= view.TotalPages).OnClick(func() {
			p.OpsPagination.Page = lastPage
			p.OpList.ScrollTo(0, s.Start)
		})

		sizeSelTrigger, sizeSel := uikit.Select(c.Key("ops-page-size"), &p.OpsPagination.PageSize)
		sizeSelTrigger.Padding(t.Space(0.5), t.Space(6), t.Space(0.5), t.Space(1.75)).
			Label(a.tr.T("ops.page.size_label")).
			Children(func() {
				uikit.Text(a.tr.Tf("ops.page.size", view.PageSize)).FontSize(12).SingleLine()
			})
		sizeSel.Popup(func(_ ui.Element) {
			for _, sz := range query.OpsPageSizeOptions {
				sizeSel.Item(sz).Children(func() {
					uikit.Text(a.tr.Tf("ops.page.size", sz)).FontSize(12).SingleLine()
				})
			}
		})
		sizeSelTrigger.OnChange(func() {
			p.OpsPagination.Page = 1
			p.OpList.ScrollTo(0, s.Start)
		})
	})
}

func (a *App) renderOpDescCell(op jj.Operation) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
		if op.Current {
			uikit.Badge(a.tr.T("ops.badge.current"), uikit.BadgeOptions{Tone: uikit.BadgeAccent})
		}
		if op.Snapshot {
			uikit.Badge(a.tr.T("ops.badge.snapshot"), uikit.BadgeOptions{Tone: uikit.BadgeNeutral})
		}
		if op.Root {
			uikit.Badge(a.tr.T("ops.badge.root"), uikit.BadgeOptions{Tone: uikit.BadgeNeutral})
		}
		desc := strings.TrimSpace(op.Description)
		if desc == "" {
			desc = "-"
		}
		el := uikit.Text(desc).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		if op.Current {
			el.Bold()
		}
	})
}

func (a *App) renderOpDetailPane(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	op := p.selectedOperation()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if op == nil {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(panelRadius)).Children(func() {
			uikit.Text(a.tr.T("ops.select_op")).TextColor(s.Palette.TextMuted)
		})
		return
	}

	ui.Column().Key("ops-right-pane").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(panelRadius), s.Overflow(s.Clip)).Children(func() {
		// TODO(mygo 1.0): .Padding(t.Space(2.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(2.5)), s.Gap(t.Space(1.5)), s.Background(s.Palette.Background)).Children(func() {
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
				uikit.Text(op.ShortID()).Font(a.theme.MonoFont.Family).Bold()
				if op.Current {
					uikit.Badge(a.tr.T("ops.badge.current"), uikit.BadgeOptions{Tone: uikit.BadgeAccent})
				}
				if op.WorkspaceName != "" {
					uikit.Badge(op.WorkspaceName)
				}
				ui.Spacer()
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				if uikit.Button(c.Key("ops-revert-btn"), a.tr.T("ops.revert_btn"), uikit.ButtonOutline).
					Disabled(p.Loading || op.Root || p.OpID == "").Clicked() {
					a.promptOpAction(p, *op, true)
				}
				if uikit.Button(c.Key("ops-restore-btn"), a.tr.T("ops.restore_btn"), uikit.ButtonOutline).
					TextColor(s.Palette.Danger).
					Disabled(p.Loading || op.Current || p.OpID == "").Clicked() {
					a.promptOpAction(p, *op, false)
				}
			})
			uikit.Text(op.Description).Bold()
			meta := fmt.Sprintf("%s  •  %s (%s)", op.User, op.Time, op.Duration)
			uikit.Text(meta).FontSize(12).TextColor(s.Palette.TextMuted)
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if p.OpShowLoading {
			// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Padding(t.Space(4))).Children(func() {
				uikit.Text(a.tr.T("ops.loading_detail")).TextColor(s.Palette.TextMuted)
			})
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if p.OpShowErr != "" {
			// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Padding(t.Space(4))).Children(func() {
				uikit.Text(p.OpShowErr).TextColor(s.Palette.Danger)
			})
			return
		}
		// TODO(mygo 1.0): .Padding(t.Space(2.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(a.theme.ConsoleBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(t.Space(2.5)), s.Background(a.theme.ConsoleBg)).Children(func() {
			txt := strings.TrimSpace(p.OpShowText)
			if txt == "" {
				txt = op.ID
			}
			uikit.Text(txt).Font(a.theme.MonoFont.Family)
		})
	})
}
