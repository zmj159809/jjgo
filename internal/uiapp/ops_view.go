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
	ensureSignal(&p.SelectedOpIDSig, p.SelectedOpID)

	ui.Show(func() bool {
		_ = p.DataRevSig.Get()
		return len(p.Operations) == 0
	}, func() {
		a.renderOpsEmptyState(p)
	}, func() {
		ui.SplitPercent(p.SplitSignals.Ops, func() {
			ui.Column().Key("ops-left-pane").Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Background(s.Palette.Surface),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
				s.Radius(panelRadius),
				s.Overflow(s.Clip),
			).Children(func() {
				ui.DynamicOn(p.DataRevSig.Get, func(_ uint64) {
					p.clearOpsAbandonBackupIfStale()
					view := a.cachedOpsPageViewPtr(p)
					p.OpsPagination.PageSize = view.PageSize
					if view.Page > 0 {
						p.OpsPagination.Page = view.Page
					}
					if p.OpsPagination.TimeUnit != query.OpsTimeAll && view.ActiveBucketIndex >= 0 {
						p.OpsPagination.SelectedBucket = view.ActiveBucket.Key
					}
					a.renderOpsLeftHeader(p, view)
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
					view = a.renderOpsTimeToolbar(p, view)
					a.renderOpsAbandonBackupBar(p)
					if len(view.PageOps) == 0 {
						ui.Column().Style(
							s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
							s.Align(s.Center), s.Justify(s.Center),
							s.Dynamic(func() s.Attr { return s.Padding(ui.Current().Theme().Space(4)) }),
						).Children(func() {
							uikit.Text(a.tr.T("ops.snapshots.all_hidden")).Style(s.TextColor(s.Palette.TextMuted))
						})
						return
					}
					a.renderOpsTable(p, view.PageOps)
					if len(view.ActiveBucket.Operations) > 0 {
						a.renderOpsPaginationBar(p, view)
					}
				})
			})
		}, func() {
			a.renderOpDetailPane(p)
		}).Reset(48).Key("ops-main-split").Style(s.Width(s.Fill), s.Height(s.Fill))
	})
}

func (a *App) renderOpsEmptyState(p *ProjectUIState) {
	c := ui.Current()
	ui.Column().Key("ops-view-empty").Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Radius(panelRadius),
		s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
	).Children(func() {
		ui.DynamicOn(p.DataRevSig.Get, func(_ uint64) {
			switch {
			case p.OpsPagination.LoadingAll:
				uikit.Text(a.tr.T("status.loading")).Style(s.TextColor(s.Palette.TextMuted))
			case p.OpsPagination.LoadErr != "":
				errText := a.tr.Tf("ops.load_recent_err", p.OpsPagination.LoadErr)
				uikit.Text(errText).Style(s.FontSize(12), s.TextColor(s.Palette.Danger), s.MaxWidth(420)).Tooltip(errText)
				uikit.Button(a.tr.T("ops.load_retry"), uikit.ButtonOutline).
					Key("ops-load-retry").
					Style(s.Dynamic(func() s.Attr {
						t := c.Theme()
						return s.Padding(t.Space(0.5), t.Space(2))
					})).
					OnClick(func() { a.loadRecentOperations(p) })
			default:
				uikit.Text(a.tr.T("ops.empty")).Style(s.TextColor(s.Palette.TextMuted))
			}
		})
	})
}

func (a *App) renderOpsLeftHeader(p *ProjectUIState, view *query.OpsPageView) {
	c := ui.Current()
	btnPad := s.Dynamic(func() s.Attr {
		t := c.Theme()
		return s.Padding(t.Space(0.5), t.Space(2))
	})
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Background(s.Palette.Background),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(s.Padding(t.Space(1.5), t.Space(2.5)), s.Gap(t.Space(1.5)))
		}),
	).Children(func() {
		uikit.Icon(icons.RotateCcwClock()).Style(s.Width(14), s.Height(14), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }))
		uikit.Text(a.tr.T("ops.title")).Style(s.FontWeight(s.Bold), s.FontSize(13))
		if p.chunkRevert.syncing || len(p.chunkRevert.pending) > 0 {
			msg := a.tr.T("status.syncing_ops")
			if n := len(p.chunkRevert.pending); n > 0 {
				msg = a.tr.Tf("status.syncing_ops_queued", n)
			}
			uikit.Text(msg).Key("ops-syncing-hint").Style(s.FontSize(12), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }), s.SingleLine(true))
		}
		ui.Spacer()
		if view.SnapshotCount > 0 {
			toggleLabel := a.tr.Tf("ops.snapshots.show", view.SnapshotCount)
			toggleVariant := uikit.ButtonOutline
			if p.OpsShowSnapshots {
				toggleLabel = a.tr.Tf("ops.snapshots.hide", view.SnapshotCount)
				toggleVariant = uikit.ButtonSecondary
			}
			uikit.Button(toggleLabel, toggleVariant).
				Key("ops-toggle-snapshots").
				Style(s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Padding(t.Space(0.5), t.Space(1.75))
				})).
				OnClick(func() {
					p.OpsShowSnapshots = !p.OpsShowSnapshots
					p.bumpData()
				})
		}
		uikit.Button(a.tr.T("toolbar.undo"), uikit.ButtonOutline).Key("ops-undo").
			Style(btnPad).Disabled(p.isLoadingValue).OnClick(func() { a.execUndo(p) })
		uikit.Button(a.tr.T("toolbar.redo"), uikit.ButtonOutline).Key("ops-redo").
			Style(btnPad).Disabled(p.isLoadingValue).OnClick(func() { a.execRedo(p) })
		uikit.Button(a.tr.T("ops.abandon_all_btn"), uikit.ButtonOutline).Key("ops-abandon-all").
			Style(btnPad, s.TextColor(s.Palette.Danger)).
			Disabled(func() bool { return p.isLoadingValue() || !hasAbandonableOperations(p) }).
			OnClick(func() { a.promptOpAbandonAll(p) })
	})
}

func (a *App) renderOpsTable(p *ProjectUIState, pageOps []jj.Operation) {
	mono := func() string { return a.currentTheme().MonoFont.Family }
	p.OpSelectedRow = -1
	if p.SelectedOpID != "" {
		for i, op := range pageOps {
			if op.ID == p.SelectedOpID {
				p.OpSelectedRow = i
				break
			}
		}
	}
	selSig := ensureSignal(&p.SelectedOpIDSig, p.SelectedOpID)
	cols := []ui.TableColumn{
		{ID: "id", Title: a.tr.T("ops.col.id"), Width: 124, MinWidth: 108},
		{ID: "desc", Title: a.tr.T("ops.col.desc")},
		{ID: "user", Title: a.tr.T("ops.col.user"), Width: 156, MinWidth: 100},
		{ID: "time", Title: a.tr.T("ops.col.time"), Width: 156, MinWidth: 132},
	}
	tbl := ui.Table(pageOps, func(op jj.Operation) string { return op.ID }, cols, func(op jj.Operation, col int) {
		selected := func() bool { return selSig.Get() == op.ID }
		mutedOrText := func() s.Color {
			t := ui.Current().Theme()
			if selected() {
				return t.Text
			}
			return t.TextMuted
		}
		switch col {
		case 0:
			clr := func() s.Color {
				if op.Current {
					if selected() {
						return a.currentTheme().SelectedAccent
					}
					return a.currentTheme().WorkingCopy
				}
				return mutedOrText()
			}
			attrs := []s.Attr{s.Font(mono), s.TextColor(clr), s.SingleLine(true)}
			if op.Current {
				attrs = append(attrs, s.FontWeight(s.Bold))
			}
			uikit.Text(op.ShortID()).Style(attrs...)
		case 1:
			a.renderOpDescCell(op)
		case 2:
			uikit.Text(op.User).Style(s.TextColor(mutedOrText), s.SingleLine(true), s.Ellipsis("…"))
		case 3:
			uikit.Text(query.ShortTime(op.Time)).Style(s.Font(mono), s.TextColor(mutedOrText), s.SingleLine(true))
		}
	}).Select(selSig).CellMenu(func(m *ui.Menu, op jj.Operation, _ int) {
		disabled := p.isLoadingValue() || p.OpID == ""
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
	}).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
	ui.Watch(func() float32 { return theme.RowHeight(a.rowDensityValue()) }, func(h, _ float32) {
		tbl.RowHeight(h)
	})
	p.opTableEl = tbl

	ui.Watch(selSig.Get, func(id, _ string) {
		if id != "" && id != p.SelectedOpID {
			p.SelectedOpID = id
			a.loadOpShow(p, p.OpID, id)
		}
	})
}

func (a *App) renderOpsTimeToolbar(p *ProjectUIState, view *query.OpsPageView) *query.OpsPageView {
	c := ui.Current()
	ui.Row().Key("ops-time-toolbar").Style(
		s.Width(s.Fill),
		s.Wrap(true),
		s.Align(s.Center),
		s.Background(s.Palette.Background),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(s.Padding(t.Space(1), t.Space(2)), s.Gap(t.Space(1)))
		}),
	).Children(func() {
		a.renderOpsUnitButtons(p)
		if p.OpsPagination.TimeUnit != query.OpsTimeAll && len(view.Buckets) > 0 {
			view = a.renderOpsPeriodSelector(p, view)
		}
		if p.OpsPagination.LoadingAll || p.OpsPagination.LoadErr != "" || p.OpsPagination.HasMore {
			a.renderOpsLoadStatus(p)
		}
	})
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
	return view
}

func (a *App) renderOpsUnitButtons(p *ProjectUIState) {
	c := ui.Current()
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
		uikit.Button(u.label, variant).
			Key("ops-unit-"+u.key).
			Style(s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Padding(t.Space(0.5), t.Space(1.5))
			})).
			OnClick(func() {
				if p.OpsPagination.TimeUnit != unit {
					p.OpsPagination.TimeUnit = unit
					p.OpsPagination.SelectedBucket = ""
					p.OpsPagination.Page = 1
					if p.opTableEl != nil {
						p.opTableEl.Rows.ScrollTo(0, s.Start)
					}
					p.bumpData()
				}
			})
	}
}

func (a *App) renderOpsPeriodSelector(p *ProjectUIState, view *query.OpsPageView) *query.OpsPageView {
	c := ui.Current()
	bucketLabel := func(b query.OpsTimeBucket) string {
		return fmt.Sprintf("%s (%d)", b.Label, len(b.Operations))
	}
	navPad := s.Dynamic(func() s.Attr {
		t := c.Theme()
		return s.Padding(t.Space(0.5), t.Space(1.25))
	})

	prevKey := ""
	if view.ActiveBucketIndex > 0 {
		prevKey = view.Buckets[view.ActiveBucketIndex-1].Key
	}
	uikit.Button("‹", uikit.ButtonOutline).
		Key("ops-period-prev").
		Style(navPad).
		Label(a.tr.T("ops.period.prev")).Tooltip(a.tr.T("ops.period.prev")).
		Disabled(prevKey == "").
		OnClick(func() {
			if prevKey != "" {
				p.OpsPagination.SelectedBucket = prevKey
				p.OpsPagination.Page = 1
				if p.opTableEl != nil {
					p.opTableEl.Rows.ScrollTo(0, s.Start)
				}
				p.bumpData()
			}
		})

	bucketSig := ui.NewSignal(p.OpsPagination.SelectedBucket)
	periodSelTrigger, periodSel := uikit.Select(bucketSig)
	periodSelTrigger.Key("ops-period-select").
		Style(s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Padding(t.Space(0.5), t.Space(6), t.Space(0.5), t.Space(2))
		})).
		Label(a.tr.T("ops.period.select")).
		Children(func() {
			uikit.Text(bucketLabel(view.ActiveBucket)).Style(s.FontSize(12), s.SingleLine(true), s.Ellipsis("…"))
		})
	periodSel.Popup(func(panel ui.Element) {
		panel.Style(s.MaxHeight(240))
		ui.ScrollView().Key("ops-period-choices").Style(s.MaxHeight(224)).Children(func() {
			for _, b := range view.Buckets {
				bucket := b
				periodSel.Item(bucket.Key).Children(func() {
					uikit.Text(bucketLabel(bucket)).Style(s.FontSize(12), s.SingleLine(true))
				})
			}
		})
	})
	ui.Watch(bucketSig.Get, func(key, _ string) {
		if key != p.OpsPagination.SelectedBucket {
			p.OpsPagination.SelectedBucket = key
			p.OpsPagination.Page = 1
			if p.opTableEl != nil {
				p.opTableEl.Rows.ScrollTo(0, s.Start)
			}
			p.bumpData()
		}
	})

	nextKey := ""
	if view.ActiveBucketIndex >= 0 && view.ActiveBucketIndex < len(view.Buckets)-1 {
		nextKey = view.Buckets[view.ActiveBucketIndex+1].Key
	}
	canLoadMorePeriod := nextKey == "" && p.OpsPagination.HasMore && !p.OpsPagination.LoadingAll
	uikit.Button("›", uikit.ButtonOutline).
		Key("ops-period-next").
		Style(navPad).
		Label(a.tr.T("ops.period.next")).Tooltip(a.tr.T("ops.period.next")).
		Disabled(nextKey == "" && !canLoadMorePeriod).
		OnClick(func() {
			if nextKey != "" {
				p.OpsPagination.SelectedBucket = nextKey
				p.OpsPagination.Page = 1
				if p.opTableEl != nil {
					p.opTableEl.Rows.ScrollTo(0, s.Start)
				}
				p.bumpData()
			} else if canLoadMorePeriod {
				a.loadMoreOperations(p, query.OpsLoadIntentNextPeriod)
			}
		})
	return view
}

func (a *App) renderOpsLoadStatus(p *ProjectUIState) {
	c := ui.Current()
	ui.Spacer()
	btnPad := s.Dynamic(func() s.Attr {
		t := c.Theme()
		return s.Padding(t.Space(0.5), t.Space(1.5))
	})
	switch {
	case p.OpsPagination.LoadingAll:
		loadingKey := "ops.loading_all"
		if p.OpsPagination.LoadingKind == query.OpsLoadMore {
			loadingKey = "ops.loading_more"
		}
		uikit.Text(a.tr.T(loadingKey)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	case p.OpsPagination.LoadErr != "":
		errKey := "ops.load_err"
		if p.OpsPagination.FailedKind == query.OpsLoadMore {
			errKey = "ops.load_more_err"
		}
		errText := a.tr.Tf(errKey, p.OpsPagination.LoadErr)
		uikit.Text(errText).Style(s.FontSize(12), s.TextColor(s.Palette.Danger), s.SingleLine(true), s.Ellipsis("…"), s.MaxWidth(220)).Tooltip(errText)
		uikit.Button(a.tr.T("ops.load_retry"), uikit.ButtonOutline).Key("ops-load-retry").Style(btnPad).OnClick(func() {
			if p.OpsPagination.FailedKind == query.OpsLoadMore {
				a.loadMoreOperations(p, p.OpsPagination.FailedIntent)
			} else {
				a.loadAllOperations(p)
			}
		})
	case p.OpsPagination.HasMore:
		hint := a.tr.Tf("ops.loaded_recent", len(p.Operations))
		ui.Row().Style(
			s.NoShrink(true),
			s.Align(s.Center),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) }),
		).Children(func() {
			uikit.Text(hint).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…")).Tooltip(hint)
			uikit.Button(a.tr.T("ops.load_all"), uikit.ButtonOutline).Key("ops-load-all").Style(btnPad).OnClick(func() {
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
	label := backup.Label
	if backup.IsAll || label == "" {
		label = a.tr.T("ops.abandon.backup_all_label")
	}
	shortOld := (jj.Operation{ID: backup.OldOpID}).ShortID()
	msg := a.tr.Tf("ops.abandon.backup_banner", label, shortOld)
	btnPad := s.Dynamic(func() s.Attr {
		t := c.Theme()
		return s.Padding(t.Space(0.5), t.Space(1.75))
	})
	ui.Row().Key("ops-abandon-backup-bar").Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(
				s.Padding(t.Space(1.25), t.Space(2)),
				s.Gap(t.Space(1.5)),
				s.Background(a.currentTheme().SelectedAccent.Alpha(0.10)),
			)
		}),
	).Children(func() {
		uikit.Icon(icons.RotateCcwClock()).Style(s.Width(13), s.Height(13), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }), s.NoShrink(true))
		uikit.Text(msg).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0))
		uikit.Button(a.tr.T("ops.abandon.rollback_btn"), uikit.ButtonSecondary).
			Key("ops-abandon-rollback").
			Style(btnPad).
			Tooltip(a.tr.T("ops.abandon.rollback_tip")).
			Disabled(p.isLoadingValue).
			OnClick(func() { a.execOpRollback(p) })
		uikit.Button(a.tr.T("ops.abandon.dismiss_btn"), uikit.ButtonOutline).
			Key("ops-abandon-dismiss").
			Style(btnPad).
			Disabled(p.isLoadingValue).
			OnClick(func() {
				p.OpsAbandonBackup = nil
				p.bumpData()
			})
	})
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
}

func (a *App) renderOpsPaginationBar(p *ProjectUIState, view *query.OpsPageView) {
	c := ui.Current()
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
	ui.Row().Key("ops-pagination-bar").Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Background(s.Palette.Background),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(s.Padding(t.Space(1), t.Space(2)), s.Gap(t.Space(1.5)))
		}),
	).Children(func() {
		summary := a.formatOpsPaginationSummary(p, view)
		uikit.Text(summary).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0)).Tooltip(summary)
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
	navPad := s.Dynamic(func() s.Attr {
		t := c.Theme()
		return s.Padding(t.Space(0.5), t.Space(1.25))
	})
	selPad := s.Dynamic(func() s.Attr {
		t := c.Theme()
		return s.Padding(t.Space(0.5), t.Space(6), t.Space(0.5), t.Space(1.75))
	})
	ui.Row().Style(
		s.NoShrink(true),
		s.Align(s.Center),
		s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) }),
	).Children(func() {
		prevPage := max(1, view.Page-1)
		nextPage := min(view.TotalPages, view.Page+1)
		lastPage := view.TotalPages
		scrollTop := func() {
			if p.opTableEl != nil {
				p.opTableEl.Rows.ScrollTo(0, s.Start)
			}
			p.bumpData()
		}

		uikit.Button("«", uikit.ButtonOutline).Key("ops-page-first").Style(navPad).
			Label(a.tr.T("ops.page.first")).Tooltip(a.tr.T("ops.page.first")).
			Disabled(view.Page <= 1).OnClick(func() {
			p.OpsPagination.Page = 1
			scrollTop()
		})
		uikit.Button("‹", uikit.ButtonOutline).Key("ops-page-prev").Style(navPad).
			Label(a.tr.T("ops.page.prev")).Tooltip(a.tr.T("ops.page.prev")).
			Disabled(view.Page <= 1).OnClick(func() {
			p.OpsPagination.Page = prevPage
			scrollTop()
		})

		pageSig := ui.NewSignal(p.OpsPagination.Page)
		pageSelTrigger, pageSel := uikit.Select(pageSig)
		pageSelTrigger.Key("ops-page-select").Style(selPad).
			Label(a.tr.T("ops.page.select")).
			Disabled(view.TotalPages <= 1).
			Children(func() {
				uikit.Text(a.tr.Tf("ops.page.indicator", view.Page, view.TotalPages)).Style(s.FontSize(12), s.SingleLine(true))
			})
		pageSel.Popup(func(panel ui.Element) {
			panel.Style(s.MaxHeight(240))
			ui.ScrollView().Key("ops-page-choices").Style(s.MaxHeight(224)).Children(func() {
				for _, ps := range view.Pages {
					ps := ps
					itemLabel := fmt.Sprintf("%d", ps.Page)
					if ps.TimeRange != "" {
						itemLabel = fmt.Sprintf("%d · %s", ps.Page, ps.TimeRange)
					}
					pageSel.Item(ps.Page).Children(func() {
						uikit.Text(itemLabel).Style(s.FontSize(12), s.SingleLine(true))
					})
				}
			})
		})
		ui.Watch(pageSig.Get, func(page, _ int) {
			if page != p.OpsPagination.Page {
				p.OpsPagination.Page = page
				scrollTop()
			}
		})

		canLoadMorePage := view.Page >= view.TotalPages &&
			p.OpsPagination.HasMore &&
			!p.OpsPagination.LoadingAll &&
			(p.OpsPagination.TimeUnit == query.OpsTimeAll || view.ActiveBucketIndex == len(view.Buckets)-1)
		uikit.Button("›", uikit.ButtonOutline).Key("ops-page-next").Style(navPad).
			Label(a.tr.T("ops.page.next")).Tooltip(a.tr.T("ops.page.next")).
			Disabled(view.Page >= view.TotalPages && !canLoadMorePage).OnClick(func() {
			if view.Page < view.TotalPages {
				p.OpsPagination.Page = nextPage
				scrollTop()
			} else if canLoadMorePage {
				a.loadMoreOperations(p, query.OpsLoadIntentNextPage)
			}
		})
		uikit.Button("»", uikit.ButtonOutline).Key("ops-page-last").Style(navPad).
			Label(a.tr.T("ops.page.last")).Tooltip(a.tr.T("ops.page.last")).
			Disabled(view.Page >= view.TotalPages).OnClick(func() {
			p.OpsPagination.Page = lastPage
			scrollTop()
		})

		sizeSig := ui.NewSignal(p.OpsPagination.PageSize)
		sizeSelTrigger, sizeSel := uikit.Select(sizeSig)
		sizeSelTrigger.Key("ops-page-size").Style(selPad).
			Label(a.tr.T("ops.page.size_label")).
			Children(func() {
				uikit.Text(a.tr.Tf("ops.page.size", view.PageSize)).Style(s.FontSize(12), s.SingleLine(true))
			})
		sizeSel.Popup(func(_ ui.Element) {
			for _, sz := range query.OpsPageSizeOptions {
				sz := sz
				sizeSel.Item(sz).Children(func() {
					uikit.Text(a.tr.Tf("ops.page.size", sz)).Style(s.FontSize(12), s.SingleLine(true))
				})
			}
		})
		ui.Watch(sizeSig.Get, func(sz, _ int) {
			if sz != p.OpsPagination.PageSize {
				p.OpsPagination.PageSize = sz
				p.OpsPagination.Page = 1
				scrollTop()
			}
		})
	})
}

func (a *App) renderOpDescCell(op jj.Operation) {
	c := ui.Current()
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Overflow(s.Clip),
		s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) }),
	).Children(func() {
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
		attrs := []s.Attr{s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0)}
		if op.Current {
			attrs = append(attrs, s.FontWeight(s.Bold))
		}
		uikit.Text(desc).Style(attrs...)
	})
}

func (a *App) renderOpDetailPane(p *ProjectUIState) {
	c := ui.Current()
	mono := func() string { return a.currentTheme().MonoFont.Family }

	ui.DynamicOn(p.DataRevSig.Get, func(_ uint64) {
		op := p.selectedOperation()
		if op == nil {
			ui.Column().Style(
				s.Width(s.Fill), s.Height(s.Fill),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Palette.Surface),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Radius(panelRadius),
			).Children(func() {
				uikit.Text(a.tr.T("ops.select_op")).Style(s.TextColor(s.Palette.TextMuted))
			})
			return
		}

		ui.Column().Key("ops-right-pane").Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Radius(panelRadius),
			s.Overflow(s.Clip),
		).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Background(s.Palette.Background),
				s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Of(s.Padding(t.Space(2.5)), s.Gap(t.Space(1.5)))
				}),
			).Children(func() {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Wrap(true),
					s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
				).Children(func() {
					uikit.Text(op.ShortID()).Style(s.Font(mono), s.FontWeight(s.Bold))
					if op.Current {
						uikit.Badge(a.tr.T("ops.badge.current"), uikit.BadgeOptions{Tone: uikit.BadgeAccent})
					}
					if op.WorkspaceName != "" {
						uikit.Badge(op.WorkspaceName)
					}
					ui.Spacer()
					uikit.Button(a.tr.T("ops.revert_btn"), uikit.ButtonOutline).Key("ops-revert-btn").
						Disabled(func() bool { return p.isLoadingValue() || op.Root || p.OpID == "" }).
						OnClick(func() { a.promptOpAction(p, *op, true) })
					uikit.Button(a.tr.T("ops.restore_btn"), uikit.ButtonOutline).Key("ops-restore-btn").
						Style(s.TextColor(s.Palette.Danger)).
						Disabled(func() bool { return p.isLoadingValue() || op.Current || p.OpID == "" }).
						OnClick(func() { a.promptOpAction(p, *op, false) })
				})
				uikit.Text(op.Description).Style(s.FontWeight(s.Bold))
				meta := fmt.Sprintf("%s  •  %s (%s)", op.User, op.Time, op.Duration)
				uikit.Text(meta).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))

			pad4 := s.Dynamic(func() s.Attr { return s.Padding(c.Theme().Space(4)) })
			if p.OpShowLoading {
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), pad4).Children(func() {
					uikit.Text(a.tr.T("ops.loading_detail")).Style(s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			if p.OpShowErr != "" {
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), pad4).Children(func() {
					uikit.Text(p.OpShowErr).Style(s.TextColor(s.Palette.Danger))
				})
				return
			}
			ui.ScrollView().Style(
				s.Width(s.Fill),
				s.Grow(1),
				s.MinHeight(0),
				s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Of(s.Padding(t.Space(2.5)), s.Background(a.currentTheme().ConsoleBg))
				}),
			).Children(func() {
				txt := strings.TrimSpace(p.OpShowText)
				if txt == "" {
					txt = op.ID
				}
				uikit.Text(txt).Style(s.Font(mono))
			})
		})
	})
}
