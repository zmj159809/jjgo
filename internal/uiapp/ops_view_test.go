package uiapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/workspace"
)

func TestOperationsViewHidesAndShowsSnapshots(t *testing.T) {
	t.Parallel()
	app, tt, _ := newTestApp(t, i18n.LocaleEn)
	p := attachTestProject(app, "p-ops-snap", "ops-snap", "/tmp/ops-snap", nil)
	p.ActiveView = ViewOperations
	p.Operations = []jj.Operation{
		{ID: "op-444444444444", Description: "new empty commit", User: "tester", Time: "2026-12-08 00:04", Current: true},
		{ID: "op-333333333333", Description: "snapshot working copy", User: "tester", Time: "2026-12-08 00:03", Snapshot: true},
		{ID: "op-222222222222", Description: "snapshot working copy", User: "tester", Time: "2026-12-08 00:02", Snapshot: true},
		{ID: "op-111111111111", Description: "initialize repo", User: "tester", Time: "2026-12-08 00:01", Root: true},
	}
	p.OpSelectedRow = p.resolveOpSelectionRow(p.Operations)
	p.SelectedOpID = p.Operations[p.OpSelectedRow].ID
	p.OpShowText = "operation op-444444444444 detail"
	tt.Frame()
	tt.Frame()

	visible, snapCount := filterVisibleOperations(p.Operations, false)
	if snapCount < 2 || len(visible) == 0 || len(visible) != len(p.Operations)-snapCount {
		t.Fatalf("unexpected filter counts: total=%d visible=%d snapCount=%d", len(p.Operations), len(visible), snapCount)
	}
	if p.OpsShowSnapshots {
		t.Fatal("expected OpsShowSnapshots false by default")
	}
	if tt.HasText("snapshot working copy") {
		t.Fatalf("expected snapshot operations hidden by default, texts=%q", tt.Texts())
	}
	showLabel := app.tr.Tf("ops.snapshots.show", snapCount)
	hideLabel := app.tr.Tf("ops.snapshots.hide", snapCount)
	if !tt.HasText(showLabel) {
		t.Fatalf("expected toggle %q, texts=%q", showLabel, tt.Texts())
	}
	if sel := p.selectedOperation(); sel == nil || sel.Snapshot {
		t.Fatalf("expected default selected op to be non-snapshot, got %+v", sel)
	}

	// 点击 Show Snapshots -> 快照变为可见，按钮切换为 Hide Snapshots。
	if err := tt.Click(showLabel); err != nil {
		t.Fatalf("click Show Snapshots: %v", err)
	}
	tt.Frame()
	if !p.OpsShowSnapshots || !tt.HasText("snapshot working copy") || !tt.HasText(hideLabel) {
		t.Fatalf("expected snapshots visible, show=%v texts=%q", p.OpsShowSnapshots, tt.Texts())
	}

	// 点击 Hide Snapshots -> 快照再次隐藏。
	if err := tt.Click(hideLabel); err != nil {
		t.Fatalf("click Hide Snapshots: %v", err)
	}
	tt.Frame()
	if p.OpsShowSnapshots || tt.HasText("snapshot working copy") || !tt.HasText(showLabel) {
		t.Fatalf("expected snapshots hidden again, show=%v texts=%q", p.OpsShowSnapshots, tt.Texts())
	}
}

func TestBuildOpsPageViewTimeBucketing(t *testing.T) {
	t.Parallel()
	labels := opsBucketLabels{All: "All", Root: "Root", Unknown: "Unknown date"}
	ops := []jj.Operation{
		{ID: "op-1", Description: "new year tz", Time: "2026-01-01 00:30:00 -0700"},
		{ID: "op-2", Description: "prev year same iso week", Time: "2025-12-29 22:15:00 +0800"},
		{ID: "op-3", Description: "clock skew back to new year", Time: "2026-01-01 00:10:00 -0700"},
		{ID: "op-4", Description: "snapshot skipped", Time: "2025-11-15 12:00:00 +0000", Snapshot: true},
		{ID: "op-5", Description: "bad date", Time: "not-a-timestamp"},
		{ID: "op-6", Description: "dated root", Time: "2025-11-01 09:00:00 +0800", Root: true},
		{ID: "op-7", Description: "epoch root utc", Time: "1970-01-01 00:00:00 +0000", Root: true},
		{ID: "op-8", Description: "epoch root neg tz", Time: "1969-12-31 16:00:00 -0800", Root: true},
	}

	allView := buildOpsPageView(ops, false, opsPaginationState{TimeUnit: opsTimeAll}, labels)
	if allView.SnapshotCount != 1 || allView.VisibleTotal != 7 {
		t.Fatalf("all counts: snap=%d visible=%d", allView.SnapshotCount, allView.VisibleTotal)
	}
	if len(allView.Buckets) != 1 || allView.Buckets[0].Key != opsBucketAll || allView.Buckets[0].Label != "All" {
		t.Fatalf("unexpected all buckets: %+v", allView.Buckets)
	}
	if allView.PageSize != defaultOpsPageSize || allView.Page != 1 || allView.TotalPages != 1 {
		t.Fatalf("unexpected default paging: size=%d page=%d total=%d", allView.PageSize, allView.Page, allView.TotalPages)
	}

	dayView := buildOpsPageView(ops, false, opsPaginationState{TimeUnit: opsTimeDay}, labels)
	wantDayKeys := []string{"2026-01-01", "2025-12-29", opsBucketUnknown, "2025-11-01", opsBucketRoot}
	if len(dayView.Buckets) != len(wantDayKeys) {
		t.Fatalf("day buckets = %d, want %d (%+v)", len(dayView.Buckets), len(wantDayKeys), dayView.Buckets)
	}
	for i, wantKey := range wantDayKeys {
		if dayView.Buckets[i].Key != wantKey {
			t.Fatalf("day bucket[%d] = %q, want %q", i, dayView.Buckets[i].Key, wantKey)
		}
	}
	if len(dayView.Buckets[0].Operations) != 2 || dayView.Buckets[0].Operations[0].ID != "op-1" || dayView.Buckets[0].Operations[1].ID != "op-3" {
		t.Fatalf("clock skew day merge failed: %+v", dayView.Buckets[0].Operations)
	}
	if len(dayView.Buckets[4].Operations) != 2 || dayView.Buckets[4].Label != "Root" {
		t.Fatalf("epoch root bucket failed: %+v", dayView.Buckets[4])
	}
	if dayView.Buckets[2].Label != "Unknown date" {
		t.Fatalf("unknown bucket label = %q", dayView.Buckets[2].Label)
	}
	if dayView.Buckets[3].Operations[0].ID != "op-6" {
		t.Fatalf("real-dated root op should stay in its date bucket, got %+v", dayView.Buckets[3])
	}

	weekView := buildOpsPageView(ops, false, opsPaginationState{TimeUnit: opsTimeWeek}, labels)
	if len(weekView.Buckets) < 1 || weekView.Buckets[0].Key != "2026-W01" || weekView.Buckets[0].Label != "2025-12-29 ~ 2026-01-04" {
		t.Fatalf("cross-year week bucket = %+v", weekView.Buckets)
	}
	if len(weekView.Buckets[0].Operations) != 3 {
		t.Fatalf("cross-year week op count = %d, want 3", len(weekView.Buckets[0].Operations))
	}

	sameYearWeek := buildOpsPageView([]jj.Operation{
		{ID: "w1", Time: "2026-12-08 10:00:00 +0800"},
	}, false, opsPaginationState{TimeUnit: opsTimeWeek}, labels)
	if sameYearWeek.Buckets[0].Key != "2026-W50" || sameYearWeek.Buckets[0].Label != "2026-12-07 ~ 12-13" {
		t.Fatalf("same-year week bucket = %+v", sameYearWeek.Buckets[0])
	}

	monthView := buildOpsPageView(ops, true, opsPaginationState{TimeUnit: opsTimeMonth}, labels)
	wantMonthKeys := []string{"2026-01", "2025-12", "2025-11", opsBucketUnknown, opsBucketRoot}
	if len(monthView.Buckets) != len(wantMonthKeys) {
		t.Fatalf("month buckets = %d, want %d", len(monthView.Buckets), len(wantMonthKeys))
	}
	for i, wantKey := range wantMonthKeys {
		if monthView.Buckets[i].Key != wantKey {
			t.Fatalf("month bucket[%d] = %q, want %q", i, monthView.Buckets[i].Key, wantKey)
		}
	}
	if len(monthView.Buckets[2].Operations) != 2 {
		t.Fatalf("expected 2025-11 to include snapshot + dated root when showSnapshots=true, got %d", len(monthView.Buckets[2].Operations))
	}
}

func TestBuildOpsPageViewClampingAndSummaries(t *testing.T) {
	t.Parallel()
	labels := opsBucketLabels{All: "All", Root: "Root", Unknown: "Unknown date"}
	ops := []jj.Operation{
		{ID: "op-6", Time: "2026-12-08 14:30:00 +0800"},
		{ID: "op-5", Time: "2026-12-08 11:15:00 +0800", Snapshot: true},
		{ID: "op-4", Time: "2026-12-08 09:05:00 +0800"},
		{ID: "op-3", Time: "2026-12-05 18:00:00 +0800", Snapshot: true},
		{ID: "op-2", Time: "2025-12-30 16:40:00 +0800"},
		{ID: "op-1", Time: "1970-01-01 00:00:00 +0000", Root: true},
	}

	vShow := buildOpsPageView(ops, true, opsPaginationState{TimeUnit: opsTimeAll, Page: 3, PageSize: 2}, labels)
	if vShow.Page != 3 || vShow.TotalPages != 3 || vShow.RangeStart != 5 || vShow.RangeEnd != 6 {
		t.Fatalf("unexpected page 3 metrics: %+v", vShow)
	}
	if len(vShow.PageOps) != 2 || vShow.PageOps[0].ID != "op-2" || vShow.PageOps[1].ID != "op-1" {
		t.Fatalf("unexpected page 3 ops: %+v", vShow.PageOps)
	}
	if vShow.PageNewestTime != "2025-12-30 16:40" || vShow.PageOldestTime != "Root" {
		t.Fatalf("unexpected page 3 endpoints: newest=%q oldest=%q", vShow.PageNewestTime, vShow.PageOldestTime)
	}
	if len(vShow.Pages) != 3 || vShow.Pages[0].TimeRange != "12-08 11:15 ~ 14:30" || vShow.Pages[1].TimeRange != "12-05 ~ 12-08" || vShow.Pages[2].TimeRange != "Root ~ 2025-12-30" {
		t.Fatalf("unexpected page summaries: %+v", vShow.Pages)
	}

	vHide := buildOpsPageView(ops, false, opsPaginationState{TimeUnit: opsTimeAll, Page: 3, PageSize: 2}, labels)
	if vHide.Page != 2 || vHide.TotalPages != 2 || vHide.RangeStart != 3 || vHide.RangeEnd != 4 {
		t.Fatalf("expected page clamped to 2/2: %+v", vHide)
	}

	vDay := buildOpsPageView(ops, true, opsPaginationState{
		TimeUnit:       opsTimeDay,
		SelectedBucket: "1999-01-01",
		Page:           99,
		PageSize:       2,
	}, labels)
	if vDay.ActiveBucketIndex != 0 || vDay.ActiveBucket.Key != "2026-12-08" || vDay.Page != 2 || vDay.TotalPages != 2 {
		t.Fatalf("unexpected day fallback/clamp: idx=%d key=%q page=%d/%d", vDay.ActiveBucketIndex, vDay.ActiveBucket.Key, vDay.Page, vDay.TotalPages)
	}
	if len(vDay.Pages) != 2 || vDay.Pages[0].TimeRange != "11:15 ~ 14:30" || vDay.Pages[1].TimeRange != "09:05" {
		t.Fatalf("unexpected day page summaries: %+v", vDay.Pages)
	}

	vCrossYear := buildOpsPageView([]jj.Operation{
		{ID: "c2", Time: "2026-01-05 10:00:00 +0800"},
		{ID: "c1", Time: "2025-12-28 08:00:00 +0800"},
	}, false, opsPaginationState{TimeUnit: opsTimeAll, Page: 1, PageSize: 10}, labels)
	if len(vCrossYear.Pages) != 1 || vCrossYear.Pages[0].TimeRange != "2025-12-28 ~ 2026-01-05" {
		t.Fatalf("cross-year summary = %+v", vCrossYear.Pages)
	}
}

func TestOperationsViewTimeAndPagePagination(t *testing.T) {
	t.Parallel()
	q := &uiQueue{notify: make(chan struct{}, 1)}
	cfg := config.DefaultConfig()
	cfg.Locale = i18n.LocaleEn
	app := NewApp(Options{
		ConfigPath: filepath.Join(t.TempDir(), "config.json"),
		Config:     cfg,
		Translator: i18n.NewTranslator(i18n.LocaleEn),
		PostUI:     q.post,
	})
	const winW, winH = 1280, 600
	tt := ui.NewTester(app.View, winW, winH)
	t.Cleanup(func() {
		app.Close()
		app.WaitIdle()
		q.drain(tt)
	})

	ops := make([]jj.Operation, 0, 65)
	for i := 0; i < 30; i++ {
		ops = append(ops, jj.Operation{
			ID:          fmt.Sprintf("op-dec08-%04d", i),
			IDShort:     fmt.Sprintf("dec08-%04d", i),
			Description: fmt.Sprintf("dec08 change %02d", i),
			User:        "tester",
			Time:        fmt.Sprintf("2026-12-08 %02d:%02d:00 +0800", 23-i/2, 59-(i%2)*20),
			Current:     i == 0,
			Snapshot:    i%10 == 5,
		})
	}
	for i := 0; i < 20; i++ {
		ops = append(ops, jj.Operation{
			ID:          fmt.Sprintf("op-dec01-%04d", i),
			IDShort:     fmt.Sprintf("dec01-%04d", i),
			Description: fmt.Sprintf("dec01 change %02d", i),
			User:        "tester",
			Time:        fmt.Sprintf("2026-12-01 %02d:10:00 +0800", 20-i),
		})
	}
	for i := 0; i < 14; i++ {
		ops = append(ops, jj.Operation{
			ID:          fmt.Sprintf("op-nov15-%04d", i),
			IDShort:     fmt.Sprintf("nov15-%04d", i),
			Description: fmt.Sprintf("nov15 change %02d", i),
			User:        "tester",
			Time:        fmt.Sprintf("2026-11-15 %02d:20:00 +0800", 18-i),
		})
	}
	ops = append(ops, jj.Operation{
		ID:          "op-root-000000",
		IDShort:     "root-000000",
		Description: "root operation init",
		User:        "tester",
		Time:        "1970-01-01 00:00:00 +0000",
		Root:        true,
	})

	p := attachTestProject(app, "p-ops-page", "ops-page", "/tmp/ops-page-status-marker", nil)
	p.OpID = "op-dec08-0000"
	p.ActiveView = ViewOperations
	p.Operations = ops
	p.SelectedOpID = ops[0].ID
	p.OpShowText = "initial op show"

	tt.Frame()
	tt.Frame()

	assertNoOverflow := func(stage string) {
		t.Helper()
		statusRect, ok := tt.Find(p.Path)
		if !ok {
			t.Fatalf("%s: status bar missing from frame: %q", stage, tt.Texts())
		}
		if statusRect.H <= 0 || statusRect.Y+statusRect.H > winH {
			t.Fatalf("%s: status bar overflowed %d: rect=%+v", stage, winH, statusRect)
		}
		pageBtnRect, ok := tt.Find("Next page")
		if !ok {
			t.Fatalf("%s: pagination bar missing Next page button: %q", stage, tt.Texts())
		}
		if pageBtnRect.H <= 0 || pageBtnRect.Y+pageBtnRect.H > statusRect.Y {
			t.Fatalf("%s: pagination bar overflowed status bar (statusY=%.1f): rect=%+v", stage, statusRect.Y, pageBtnRect)
		}
	}

	assertNoOverflow("initial day mode")
	if p.OpsPagination.TimeUnit != opsTimeDay || !tt.HasText("2026-12-08 (27)") {
		t.Fatalf("expected initial Day mode 2026-12-08 (27), state=%+v texts=%q", p.OpsPagination, tt.Texts())
	}
	dayRect, okDay := tt.Find("Day")
	weekRect, okWeek := tt.Find("Week")
	monthRect, okMonth := tt.Find("Month")
	allRect, okAll := tt.Find("All")
	if !okDay || !okWeek || !okMonth || !okAll || !(dayRect.X < weekRect.X && weekRect.X < monthRect.X && monthRect.X < allRect.X) {
		t.Fatalf("expected toolbar order Day < Week < Month < All, rects=(%v,%+v) (%v,%+v) (%v,%+v) (%v,%+v)",
			okDay, dayRect, okWeek, weekRect, okMonth, monthRect, okAll, allRect)
	}
	if err := tt.Click("All"); err != nil {
		t.Fatalf("click All: %v", err)
	}
	tt.Frame()
	assertNoOverflow("all mode")
	if !tt.HasText("1-50 / 62") || !tt.HasText("1 / 2") {
		t.Fatalf("expected 1-50 / 62 and 1 / 2 on All mode, texts=%q", tt.Texts())
	}

	if err := tt.Click("Next page"); err != nil {
		t.Fatalf("click Next page: %v", err)
	}
	tt.Frame()
	if p.OpsPagination.Page != 2 || !tt.HasText("51-62 / 62") || !tt.HasText("2 / 2") {
		t.Fatalf("expected page 2 (51-62 / 62), page=%d texts=%q", p.OpsPagination.Page, tt.Texts())
	}
	if !tt.HasText("root operation init") {
		t.Fatalf("expected root op visible on page 2, texts=%q", tt.Texts())
	}

	if err := tt.Click("nov15 change 05"); err != nil {
		t.Fatalf("click page 2 op row: %v", err)
	}
	tt.Frame()
	if p.SelectedOpID != "op-nov15-0005" {
		t.Fatalf("SelectedOpID = %q, want op-nov15-0005", p.SelectedOpID)
	}
	if sel := p.selectedOperation(); sel == nil || sel.ID != "op-nov15-0005" {
		t.Fatalf("selectedOperation() = %+v, want op-nov15-0005", sel)
	}
	if !tt.HasText("nov15-0005") {
		t.Fatalf("expected detail pane to show selected page-2 op, texts=%q", tt.Texts())
	}

	if err := tt.Click("First page"); err != nil {
		t.Fatalf("click First page: %v", err)
	}
	tt.Frame()
	if p.OpsPagination.Page != 1 {
		t.Fatalf("expected page 1 after First page, got %d", p.OpsPagination.Page)
	}
	if err := tt.Click("Items per page"); err != nil {
		t.Fatalf("open page size select: %v", err)
	}
	tt.Frame()
	if err := tt.Click("25 / page"); err != nil {
		t.Fatalf("choose 25 / page: %v", err)
	}
	tt.Frame()
	if p.OpsPagination.PageSize != 25 || !tt.HasText("1 / 3") {
		t.Fatalf("expected 25 / page (1 / 3), size=%d texts=%q", p.OpsPagination.PageSize, tt.Texts())
	}
	if err := tt.Click("Last page"); err != nil {
		t.Fatalf("click Last page: %v", err)
	}
	tt.Frame()
	if p.OpsPagination.Page != 3 || !tt.HasText("51-62 / 62") {
		t.Fatalf("expected page 3 after Last page, page=%d texts=%q", p.OpsPagination.Page, tt.Texts())
	}
	if err := tt.Click("Previous page"); err != nil {
		t.Fatalf("click Previous page: %v", err)
	}
	tt.Frame()
	if p.OpsPagination.Page != 2 || !tt.HasText("26-50 / 62") {
		t.Fatalf("expected page 2 after Previous page, page=%d texts=%q", p.OpsPagination.Page, tt.Texts())
	}

	if err := tt.Click("Select page"); err != nil {
		t.Fatalf("open page select: %v", err)
	}
	tt.Frame()
	if err := tt.Click("3 · Root ~ 2026-11-15"); err != nil {
		t.Fatalf("choose page 3 from popup (texts=%q): %v", tt.Texts(), err)
	}
	tt.Frame()
	if p.OpsPagination.Page != 3 || !tt.HasText("51-62 / 62") {
		t.Fatalf("expected page 3 after page select, page=%d texts=%q", p.OpsPagination.Page, tt.Texts())
	}

	if err := tt.Click("Day"); err != nil {
		t.Fatalf("click Day: %v", err)
	}
	tt.Frame()
	assertNoOverflow("day mode")
	if p.OpsPagination.TimeUnit != opsTimeDay || p.OpsPagination.Page != 1 || !tt.HasText("2026-12-08 (27)") {
		t.Fatalf("expected Day bucket 2026-12-08 (27), state=%+v texts=%q", p.OpsPagination, tt.Texts())
	}
	if err := tt.Click("Older period"); err != nil {
		t.Fatalf("click Older period: %v", err)
	}
	tt.Frame()
	if p.OpsPagination.SelectedBucket != "2026-12-01" || !tt.HasText("2026-12-01 (20)") {
		t.Fatalf("expected older day bucket 2026-12-01, state=%+v texts=%q", p.OpsPagination, tt.Texts())
	}
	if err := tt.Click("Newer period"); err != nil {
		t.Fatalf("click Newer period: %v", err)
	}
	tt.Frame()
	if p.OpsPagination.SelectedBucket != "2026-12-08" {
		t.Fatalf("expected newer day bucket 2026-12-08, state=%+v", p.OpsPagination)
	}

	if err := tt.Click("Week"); err != nil {
		t.Fatalf("click Week: %v", err)
	}
	tt.Frame()
	assertNoOverflow("week mode")
	if p.OpsPagination.TimeUnit != opsTimeWeek || !tt.HasText("2026-12-07 ~ 12-13 (27)") {
		t.Fatalf("expected Week bucket 2026-12-07 ~ 12-13 (27), state=%+v texts=%q", p.OpsPagination, tt.Texts())
	}
	if err := tt.Click("Month"); err != nil {
		t.Fatalf("click Month: %v", err)
	}
	tt.Frame()
	assertNoOverflow("month mode")
	if p.OpsPagination.TimeUnit != opsTimeMonth || !tt.HasText("2026-12 (47)") {
		t.Fatalf("expected Month bucket 2026-12 (47), state=%+v texts=%q", p.OpsPagination, tt.Texts())
	}
	if err := tt.Click("Older period"); err != nil {
		t.Fatalf("click Older period to Nov: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Older period"); err != nil {
		t.Fatalf("click Older period to Root: %v", err)
	}
	tt.Frame()
	if p.OpsPagination.SelectedBucket != opsBucketRoot || !tt.HasText("Root (1)") || !tt.HasText("root operation init") {
		t.Fatalf("expected Root bucket, state=%+v texts=%q", p.OpsPagination, tt.Texts())
	}

	if err := tt.Click("Select time period"); err != nil {
		t.Fatalf("open period select: %v", err)
	}
	tt.Frame()
	if err := tt.Click("2026-11 (14)"); err != nil {
		t.Fatalf("choose 2026-11 from period popup (texts=%q): %v", tt.Texts(), err)
	}
	tt.Frame()
	if p.OpsPagination.SelectedBucket != "2026-11" || p.OpsPagination.Page != 1 || !tt.HasText("nov15 change 00") {
		t.Fatalf("expected 2026-11 bucket after select, state=%+v texts=%q", p.OpsPagination, tt.Texts())
	}

	p.OpsPagination.PageSize = 10
	p.OpsPagination.TimeUnit = opsTimeMonth
	p.OpsPagination.SelectedBucket = "2026-12"
	p.OpsPagination.Page = 2
	tt.Frame()
	if err := tt.Click("Select time period"); err != nil {
		t.Fatalf("open period select from page 2: %v", err)
	}
	tt.Frame()
	if err := tt.Click("2026-11 (14)"); err != nil {
		t.Fatalf("choose multi-page 2026-11 from page 2: %v", err)
	}
	tt.Frame()
	if p.OpsPagination.SelectedBucket != "2026-11" || p.OpsPagination.Page != 1 || !tt.HasText("1-10 / 14") || !tt.HasText("1 / 2") {
		t.Fatalf("expected immediate reset to page 1/2 on period select, state=%+v texts=%q", p.OpsPagination, tt.Texts())
	}

	p.OpSelectedRow = 0
	p.SelectedOpID = "non-existent-op-id"
	if sel := p.selectedOperation(); sel != nil {
		t.Fatalf("expected nil for missing SelectedOpID, got %+v", sel)
	}
}

type opsMockRunner func(context.Context, jj.RunRequest) jj.RunResult

func (fn opsMockRunner) Run(ctx context.Context, req jj.RunRequest) jj.RunResult {
	return fn(ctx, req)
}

func TestOperationsViewLoadRetryAndSnapshotPreservation(t *testing.T) {
	t.Parallel()
	app, tt, q := newTestApp(t, i18n.LocaleEn)

	fullOps := []jj.Operation{
		{ID: "op-4", Description: "latest op", User: "tester", Time: "2026-12-08 04:00:00 +0800", Current: true},
		{ID: "op-3", Description: "third op", User: "tester", Time: "2026-12-08 03:00:00 +0800"},
		{ID: "op-2", Description: "second op", User: "tester", Time: "2026-12-08 02:00:00 +0800"},
		{ID: "op-1", Description: "root op", User: "tester", Time: "1970-01-01 00:00:00 +0000", Root: true},
	}
	var opLogCalls atomic.Int32
	var failFirst atomic.Bool
	failFirst.Store(true)
	runner := opsMockRunner(func(_ context.Context, req jj.RunRequest) jj.RunResult {
		if len(req.Args) >= 2 && req.Args[0] == "op" && req.Args[1] == "log" {
			opLogCalls.Add(1)
			if failFirst.Swap(false) {
				return jj.RunResult{Err: errors.New("transient op log error")}
			}
			var sb strings.Builder
			for _, op := range fullOps {
				b, _ := json.Marshal(op)
				sb.Write(b)
				sb.WriteByte('\n')
			}
			return jj.RunResult{Stdout: sb.String()}
		}
		if len(req.Args) >= 2 && req.Args[0] == "op" && req.Args[1] == "show" {
			return jj.RunResult{Stdout: "op show detail"}
		}
		return jj.RunResult{}
	})

	p := attachTestProject(app, "p-ops-retry", "ops-retry", "/tmp/ops-retry", nil)
	p.Project.Client = jj.NewClient(p.Path, runner)
	p.ActiveView = ViewOperations

	p.applySnapshot(workspace.Snapshot{
		OpID:       "op-4",
		Operations: fullOps[:2],
		OpsHasMore: true,
	}, app)
	tt.Frame()
	tt.Frame()
	if opLogCalls.Load() != 0 {
		t.Fatalf("truncated snapshot must not eagerly fetch full history, calls=%d", opLogCalls.Load())
	}
	if !tt.HasText("1-2 / 2+") || !tt.HasText("Showing latest 2") || !tt.HasText("Load All") {
		t.Fatalf("expected 2+ hint and Load All button, texts=%q", tt.Texts())
	}

	if err := tt.Click("Load All"); err != nil {
		t.Fatalf("click Load All: %v", err)
	}
	waitUntil(t, tt, q, "full-load error after clicking Load All", func() bool {
		return !p.OpsPagination.LoadingAll && p.OpsPagination.LoadErr != ""
	})
	if len(p.Operations) != 2 || !p.OpsPagination.HasMore || !tt.HasText("Retry") {
		t.Fatalf("expected initial 2 ops preserved and Retry button shown, len=%d hasMore=%v err=%q texts=%q",
			len(p.Operations), p.OpsPagination.HasMore, p.OpsPagination.LoadErr, tt.Texts())
	}

	if err := tt.Click("Retry"); err != nil {
		t.Fatalf("click Retry: %v", err)
	}
	waitUntil(t, tt, q, "retry succeeds", func() bool {
		return !p.OpsPagination.LoadingAll && !p.OpsPagination.HasMore && len(p.Operations) == 4
	})
	if p.OpsPagination.LoadedOpID != "op-4" || p.OpsPagination.LoadErr != "" {
		t.Fatalf("unexpected pagination state after retry: %+v", p.OpsPagination)
	}
	callsAfterFull := opLogCalls.Load()

	p.SelectedOpID = "op-1"
	p.applySnapshot(workspace.Snapshot{
		OpID:       "op-4",
		Operations: fullOps[:2],
		OpsHasMore: true,
	}, app)
	if len(p.Operations) != 4 || p.OpsPagination.HasMore || p.SelectedOpID != "op-1" {
		t.Fatalf("same-op snapshot must preserve full ops and selection: len=%d hasMore=%v sel=%q",
			len(p.Operations), p.OpsPagination.HasMore, p.SelectedOpID)
	}

	op5 := jj.Operation{ID: "op-5", Description: "newest op", User: "tester", Time: "2026-12-08 05:00:00 +0800", Current: true}
	p.applySnapshot(workspace.Snapshot{
		OpID:       "op-5",
		Operations: []jj.Operation{op5, fullOps[0]},
		OpsHasMore: true,
	}, app)
	if len(p.Operations) != 5 || p.Operations[0].ID != "op-5" || !p.Operations[0].Current || p.Operations[1].Current ||
		p.OpsPagination.HasMore || p.OpsPagination.LoadedOpID != "op-5" || opLogCalls.Load() != callsAfterFull {
		t.Fatalf("overlapping op change must prepend without refetching: len=%d head=%q headCur=%v prevCur=%v hasMore=%v loaded=%q calls=%d->%d",
			len(p.Operations), p.Operations[0].ID, p.Operations[0].Current, p.Operations[1].Current,
			p.OpsPagination.HasMore, p.OpsPagination.LoadedOpID, callsAfterFull, opLogCalls.Load())
	}

	op100 := jj.Operation{ID: "op-100", Description: "far ahead", User: "tester", Time: "2026-12-09 01:00:00 +0800", Current: true}
	op99 := jj.Operation{ID: "op-99", Description: "far ahead prev", User: "tester", Time: "2026-12-09 00:00:00 +0800"}
	p.applySnapshot(workspace.Snapshot{
		OpID:       "op-100",
		Operations: []jj.Operation{op100, op99},
		OpsHasMore: true,
	}, app)
	tt.Frame()
	if len(p.Operations) != 2 || !p.OpsPagination.HasMore || p.OpsPagination.LoadedOpID != "" || opLogCalls.Load() != callsAfterFull {
		t.Fatalf("non-overlapping op change must fall back to truncated snapshot without refetching: len=%d hasMore=%v loaded=%q calls=%d->%d",
			len(p.Operations), p.OpsPagination.HasMore, p.OpsPagination.LoadedOpID, callsAfterFull, opLogCalls.Load())
	}

	// Merge op (e.g. jj op integrate) where prevHead sorts before a newly attached sibling branch must replace instead of dropping the branch.
	p.Operations = []jj.Operation{
		{ID: "op-reparented", Description: "reparented head", Current: true},
		{ID: "op-root", Description: "root", Root: true},
	}
	p.OpsPagination.HasMore = false
	p.OpsPagination.LoadedOpID = "op-reparented"
	mergedIncoming := []jj.Operation{
		{ID: "op-merge", Description: "reconcile divergent operations", Current: true},
		{ID: "op-reparented", Description: "reparented head"},
		{ID: "op-old-head", Description: "restored old head"},
		{ID: "op-old-parent", Description: "restored older op"},
		{ID: "op-root", Description: "root", Root: true},
	}
	p.applySnapshot(workspace.Snapshot{
		OpID:       "op-merge",
		Operations: mergedIncoming,
		OpsHasMore: false,
	}, app)
	if len(p.Operations) != len(mergedIncoming) || p.Operations[2].ID != "op-old-head" || p.OpsPagination.LoadedOpID != "op-merge" {
		t.Fatalf("merge op snapshot must replace instead of dropping sibling branch: got=%+v", p.Operations)
	}
}

func TestOperationsViewEmptyLoadErrorAndRetry(t *testing.T) {
	t.Parallel()
	app, tt, q := newTestApp(t, i18n.LocaleEn)

	recentOps := []jj.Operation{
		{ID: "op-3", Description: "op three", User: "tester", Time: "2026-12-08 03:00:00 +0800", Current: true},
		{ID: "op-2", Description: "op two", User: "tester", Time: "2026-12-08 02:00:00 +0800"},
	}
	var failFirst atomic.Bool
	failFirst.Store(true)
	var sawLimit string
	runner := opsMockRunner(func(_ context.Context, req jj.RunRequest) jj.RunResult {
		if len(req.Args) >= 2 && req.Args[0] == "op" && req.Args[1] == "log" {
			for i := 0; i < len(req.Args)-1; i++ {
				if req.Args[i] == "-n" {
					sawLimit = req.Args[i+1]
				}
			}
			if failFirst.Swap(false) {
				return jj.RunResult{Err: errors.New("initial op log error")}
			}
			var sb strings.Builder
			for _, op := range recentOps {
				b, _ := json.Marshal(op)
				sb.Write(b)
				sb.WriteByte('\n')
			}
			return jj.RunResult{Stdout: sb.String()}
		}
		if len(req.Args) >= 2 && req.Args[0] == "op" && req.Args[1] == "show" {
			return jj.RunResult{Stdout: "op show detail"}
		}
		return jj.RunResult{}
	})

	app.opLogLimit = 1
	p := attachTestProject(app, "p-ops-empty-retry", "ops-empty-retry", "/tmp/ops-empty-retry", nil)
	p.Project.Client = jj.NewClient(p.Path, runner)
	p.OpID = "op-3"
	p.OpsPagination.HasMore = true

	app.setActiveView(p, ViewOperations)
	waitUntil(t, tt, q, "empty load error", func() bool {
		return !p.OpsPagination.LoadingAll && p.OpsPagination.LoadErr != ""
	})
	if sawLimit != "2" || !tt.HasText("Retry") || !tt.HasText("Failed to load operations:") {
		t.Fatalf("expected bounded initial fetch -n 2 and retry UI, sawLimit=%q texts=%q", sawLimit, tt.Texts())
	}

	if err := tt.Click("Retry"); err != nil {
		t.Fatalf("click Retry: %v", err)
	}
	waitUntil(t, tt, q, "empty retry succeeds", func() bool {
		return !p.OpsPagination.LoadingAll && len(p.Operations) == 1 && p.OpsPagination.HasMore
	})
	if !tt.HasText("1-1 / 1+") || !tt.HasText("Showing latest 1") {
		t.Fatalf("expected capped recent ops after retry, texts=%q", tt.Texts())
	}
}

func TestOperationsViewLoadMoreOnNextPageAndPeriod(t *testing.T) {
	t.Parallel()
	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.opLogLimit = 2

	allOps := []jj.Operation{
		{ID: "op-5", Description: "day8 op5", User: "tester", Time: "2026-12-08 05:00:00 +0800", Current: true},
		{ID: "op-4", Description: "day8 op4", User: "tester", Time: "2026-12-08 04:00:00 +0800"},
		{ID: "op-3", Description: "day8 op3", User: "tester", Time: "2026-12-08 03:00:00 +0800"},
		{ID: "op-2", Description: "day7 op2", User: "tester", Time: "2026-12-07 02:00:00 +0800"},
		{ID: "op-1", Description: "day7 op1", User: "tester", Time: "2026-12-07 01:00:00 +0800", Root: true},
	}
	var failNext atomic.Bool
	var limits []int
	runner := opsMockRunner(func(_ context.Context, req jj.RunRequest) jj.RunResult {
		if len(req.Args) >= 2 && req.Args[0] == "op" && req.Args[1] == "log" {
			lim := 0
			for i := 0; i < len(req.Args)-1; i++ {
				if req.Args[i] == "-n" {
					fmt.Sscanf(req.Args[i+1], "%d", &lim)
				}
			}
			limits = append(limits, lim)
			if failNext.Swap(false) {
				return jj.RunResult{Err: errors.New("load more boom")}
			}
			end := len(allOps)
			if lim > 0 && lim < end {
				end = lim
			}
			var sb strings.Builder
			for _, op := range allOps[:end] {
				b, _ := json.Marshal(op)
				sb.Write(b)
				sb.WriteByte('\n')
			}
			return jj.RunResult{Stdout: sb.String()}
		}
		if len(req.Args) >= 2 && req.Args[0] == "op" && req.Args[1] == "show" {
			return jj.RunResult{Stdout: "op show detail"}
		}
		return jj.RunResult{}
	})

	p := attachTestProject(app, "p-ops-more", "ops-more", "/tmp/ops-more", nil)
	p.Project.Client = jj.NewClient(p.Path, runner)
	p.ActiveView = ViewOperations
	p.OpsPagination.PageSize = 1
	p.applySnapshot(workspace.Snapshot{
		OpID:       "op-5",
		Operations: allOps[:2],
		OpsHasMore: true,
	}, app)
	tt.Frame()
	tt.Frame()

	// Move from page 1 to page 2 within loaded items (no extra CLI call).
	if err := tt.Click("Next page"); err != nil {
		t.Fatalf("click Next page 1->2: %v", err)
	}
	tt.Frame()
	if p.OpsPagination.Page != 2 || len(limits) != 0 {
		t.Fatalf("expected in-memory page 2 with 0 op log calls, page=%d calls=%v", p.OpsPagination.Page, limits)
	}

	// Simulate one transient failure on load-more, verify Retry preserves next-page intent.
	failNext.Store(true)
	if err := tt.Click("Next page"); err != nil {
		t.Fatalf("click Next page at end (fail): %v", err)
	}
	waitUntil(t, tt, q, "load more error", func() bool {
		return !p.OpsPagination.LoadingAll && p.OpsPagination.LoadErr != ""
	})
	if !tt.HasText("Failed to load more:") || !tt.HasText("Retry") {
		t.Fatalf("expected load more error and Retry, texts=%q", tt.Texts())
	}
	if err := tt.Click("Retry"); err != nil {
		t.Fatalf("click Retry after load more error: %v", err)
	}
	waitUntil(t, tt, q, "retry load more succeeds and advances to page 3", func() bool {
		return !p.OpsPagination.LoadingAll && len(p.Operations) == 4 && p.OpsPagination.Page == 3 && p.OpsPagination.HasMore
	})
	if limits[len(limits)-1] != 5 {
		t.Fatalf("expected -n 5 (2+2+1), got limits=%v", limits)
	}

	// Older period switches locally to 2026-12-07 without refetching.
	callsBeforePeriod := len(limits)
	if err := tt.Click("Older period"); err != nil {
		t.Fatalf("click Older period to 2026-12-07: %v", err)
	}
	tt.Frame()
	if p.OpsPagination.SelectedBucket != "2026-12-07" || len(limits) != callsBeforePeriod {
		t.Fatalf("expected local switch to 2026-12-07, bucket=%q calls=%d->%d", p.OpsPagination.SelectedBucket, callsBeforePeriod, len(limits))
	}

	// New op overlapping the expanded partial list (len 4 > incoming len 2) must prepend and keep HasMore=true.
	op6 := jj.Operation{ID: "op-6", Description: "day9 op6", User: "tester", Time: "2026-12-09 01:00:00 +0800", Current: true}
	p.applySnapshot(workspace.Snapshot{
		OpID:       "op-6",
		Operations: []jj.Operation{op6, allOps[0]},
		OpsHasMore: true,
	}, app)
	if len(p.Operations) != 5 || p.Operations[0].ID != "op-6" || !p.OpsPagination.HasMore || p.OpsPagination.LoadedOpID != "" {
		t.Fatalf("overlapping op change on expanded partial list must prepend and keep HasMore=true: len=%d head=%q hasMore=%v loaded=%q",
			len(p.Operations), p.Operations[0].ID, p.OpsPagination.HasMore, p.OpsPagination.LoadedOpID)
	}
	p.Operations = allOps[:4]
	p.OpID = "op-5"
	p.OpsPagination.SelectedBucket = "2026-12-07"
	p.OpsPagination.Page = 1
	tt.Frame()

	// Next page on oldest bucket (2026-12-07, currently 1 page) loads remaining ops and advances to page 2.
	if err := tt.Click("Next page"); err != nil {
		t.Fatalf("click Next page on oldest bucket: %v", err)
	}
	waitUntil(t, tt, q, "second load more reaches end", func() bool {
		return !p.OpsPagination.LoadingAll && len(p.Operations) == 5 && !p.OpsPagination.HasMore && p.OpsPagination.Page == 2
	})
	if limits[len(limits)-1] != 7 || !tt.HasText("day7 op1") {
		t.Fatalf("expected -n 7 (4+2+1) and root op visible on page 2, limits=%v texts=%q", limits, tt.Texts())
	}
}

func TestOperationsViewLoadsRecentThenAllOnDemand_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createRealTestRepo(t)
	runner := jj.NewExecRunner("jj")
	for i := 1; i <= 4; i++ {
		if r := runner.Run(t.Context(), jj.RunRequest{
			Dir:  dir,
			Args: []string{"describe", "-m", fmt.Sprintf("ops history step %d", i)},
		}); r.Err != nil {
			t.Fatalf("jj describe step %d: %v (%s)", i, r.Err, r.Stderr)
		}
	}

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.opLogLimit = 3
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "initial truncated log snapshot", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && len(p.Operations) == 3 && p.OpsPagination.HasMore
	})
	p := app.activeProject()
	if p.OpsPagination.LoadingAll || p.OpsPagination.LoadedOpID != "" {
		t.Fatalf("non-Operations view must not eagerly load full op history: %+v", p.OpsPagination)
	}

	if err := tt.Click("Operations"); err != nil {
		t.Fatalf("click Operations: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if p.OpsPagination.LoadingAll || !p.OpsPagination.HasMore || len(p.Operations) != 3 {
		t.Fatalf("entering Operations must keep capped recent ops until Load All: len=%d hasMore=%v loading=%v",
			len(p.Operations), p.OpsPagination.HasMore, p.OpsPagination.LoadingAll)
	}
	if !tt.HasText("Load All") || !tt.HasText("Showing latest 3") || p.OpsPagination.TimeUnit != opsTimeDay {
		t.Fatalf("expected default Day view with Load All and Showing latest 3, state=%+v texts=%q", p.OpsPagination, tt.Texts())
	}
	if err := tt.Click("All"); err != nil {
		t.Fatalf("click All: %v", err)
	}
	tt.Frame()
	if !tt.HasText("1-3 / 3+") {
		t.Fatalf("expected 3+ hint in All mode, texts=%q", tt.Texts())
	}

	if err := tt.Click("Load All"); err != nil {
		t.Fatalf("click Load All: %v", err)
	}
	waitUntil(t, tt, q, "full operations history loaded down to root", func() bool {
		return !p.OpsPagination.LoadingAll && !p.OpsPagination.HasMore &&
			p.OpsPagination.LoadedOpID == p.OpID &&
			len(p.Operations) > 3 && p.Operations[len(p.Operations)-1].Root
	})
	totalLoaded := len(p.Operations)

	p.OpsPagination.PageSize = 2
	p.OpsPagination.Page = 1
	tt.Frame()
	tt.Frame()
	if err := tt.Click("Last page"); err != nil {
		t.Fatalf("click Last page: %v", err)
	}
	tt.Frame()
	if !tt.HasText("root") {
		t.Fatalf("expected root operation visible on last page, texts=%q", tt.Texts())
	}

	app.refreshProjectAtOp(p, p.OpID)
	waitUntil(t, tt, q, "same-op refresh preserves full operations", func() bool {
		return !p.Loading && len(p.Operations) == totalLoaded && !p.OpsPagination.HasMore
	})

	if r := runner.Run(t.Context(), jj.RunRequest{
		Dir:  dir,
		Args: []string{"describe", "-m", "ops history step 5"},
	}); r.Err != nil {
		t.Fatalf("jj describe step 5: %v (%s)", r.Err, r.Stderr)
	}
	app.RefreshProject(p, false)
	waitUntil(t, tt, q, "new op incrementally prepends onto full history", func() bool {
		return !p.Loading && len(p.Operations) == totalLoaded+1 && !p.OpsPagination.HasMore &&
			p.Operations[len(p.Operations)-1].Root
	})
}

func TestOperationsViewAbandonConfirmAndOptionalGC(t *testing.T) {
	t.Parallel()
	app, tt, q := newTestApp(t, i18n.LocaleEn)

	ops := []jj.Operation{
		{ID: "op-333333333333", Description: "head op", User: "tester", Time: "2026-12-08 03:00:00 +0800", Current: true},
		{ID: "op-222222222222", Description: "middle op", User: "tester", Time: "2026-12-08 02:00:00 +0800"},
		{ID: "op-111111111111", Description: "root op", User: "tester", Time: "1970-01-01 00:00:00 +0000", Root: true},
	}
	var ranArgs [][]string
	runner := opsMockRunner(func(_ context.Context, req jj.RunRequest) jj.RunResult {
		ranArgs = append(ranArgs, append([]string(nil), req.Args...))
		if len(req.Args) >= 2 && req.Args[0] == "op" && req.Args[1] == "log" && len(req.Args) >= 4 && strings.Contains(req.Args[len(req.Args)-1], "parents.map") {
			return jj.RunResult{Stdout: "222222222222\n"}
		}
		if len(req.Args) >= 2 && req.Args[0] == "op" && req.Args[1] == "log" && len(req.Args) >= 4 && strings.Contains(req.Args[len(req.Args)-1], "id") && !strings.Contains(req.Args[len(req.Args)-1], "json") {
			return jj.RunResult{Stdout: "op-333333333333\n"}
		}
		if len(req.Args) >= 2 && req.Args[0] == "op" && req.Args[1] == "log" {
			var sb strings.Builder
			for _, op := range ops {
				b, _ := json.Marshal(op)
				sb.Write(b)
				sb.WriteByte('\n')
			}
			return jj.RunResult{Stdout: sb.String()}
		}
		if len(req.Args) >= 2 && req.Args[0] == "log" {
			return jj.RunResult{Stdout: ""}
		}
		return jj.RunResult{}
	})

	p := attachTestProject(app, "p-ops-abandon", "ops-abandon", "/tmp/ops-abandon", nil)
	p.Project.Client = jj.NewClient(p.Path, runner)
	p.ActiveView = ViewOperations
	p.OpID = "op-333333333333"
	p.Operations = ops

	// Current and root operations must never open delete dialog.
	app.promptOpAbandon(p, ops[0])
	app.promptOpAbandon(p, ops[2])
	app.promptOpAbandonBefore(p, ops[0])
	app.promptOpAbandonBefore(p, ops[2])
	if app.confirmDlg.Open {
		t.Fatal("must not allow abandoning current or root operation")
	}

	// Right-click context menu lists both single and abandon-before items in order.
	tt.Frame()
	if err := tt.RightClick(ops[1].Description); err != nil {
		t.Fatalf("right click middle op: %v", err)
	}
	menu := tt.Menu()
	wantMenu := []string{
		app.tr.T("ops.restore_btn"),
		app.tr.T("ops.revert_btn"),
		app.tr.T("ops.abandon_btn"),
		app.tr.T("ops.abandon_before_btn"),
	}
	if len(menu) < len(wantMenu) {
		t.Fatalf("unexpected ops menu: got %q, want %q", menu, wantMenu)
	}
	var gotItems []string
	for _, item := range menu {
		if item != "" && item != "-" {
			gotItems = append(gotItems, item)
		}
	}
	if strings.Join(gotItems, "|") != strings.Join(wantMenu, "|") {
		t.Fatalf("unexpected ops menu order/labels: got %q, want %q", gotItems, wantMenu)
	}
	if err := tt.ChooseMenuItem(app.tr.T("ops.abandon_before_btn")); err != nil {
		t.Fatalf("choose abandon-before menu item: %v", err)
	}
	tt.Frame()
	if !app.confirmDlg.Open || app.confirmDlg.CommandPreview != "jj op abandon -- ..op-222222222222" {
		t.Fatalf("choosing abandon-before menu opened unexpected dialog: %+v", app.confirmDlg)
	}
	if err := tt.Click(app.tr.T("dialog.cancel")); err != nil {
		t.Fatalf("click Cancel after menu choose: %v", err)
	}
	tt.Frame()

	// Single delete dialog: mandatory warning, no DontAskLabel, GC unchecked by default.
	app.promptOpAbandon(p, ops[1])
	tt.Frame()
	if !app.confirmDlg.Open || app.confirmDlg.DontAskLabel != "" || app.confirmDlg.OptionChecked ||
		!strings.Contains(app.confirmDlg.DangerWarning, "only the latest deletion can be rolled back") ||
		!strings.Contains(app.confirmDlg.DangerWarning, "cannot be recovered") ||
		app.confirmDlg.CommandPreview != "jj op abandon -- op-222222222222" {
		t.Fatalf("unexpected single abandon dialog state: %+v", app.confirmDlg)
	}
	if !tt.HasText("Delete operation log entry?") || !tt.HasText(app.confirmDlg.DangerWarning) {
		t.Fatalf("missing warning text in dialog, texts=%q", tt.Texts())
	}
	if err := tt.Click(app.tr.T("dialog.cancel")); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	tt.Frame()
	if app.confirmDlg.Open {
		t.Fatal("expected dialog closed after Cancel")
	}

	// Abandon-before dialog: deletes op and older history (..<opID>) with mandatory warning.
	app.promptOpAbandonBefore(p, ops[1])
	tt.Frame()
	if !app.confirmDlg.Open || app.confirmDlg.DontAskLabel != "" || app.confirmDlg.OptionChecked ||
		app.confirmDlg.CommandPreview != "jj op abandon -- ..op-222222222222" ||
		len(app.confirmDlg.Affected) != 1 ||
		!strings.Contains(app.confirmDlg.Affected[0], "and all older history") {
		t.Fatalf("unexpected abandon-before dialog state: %+v", app.confirmDlg)
	}
	if !tt.HasText("Delete operation and older history?") || !tt.HasText("jj op abandon -- ..op-222222222222") {
		t.Fatalf("missing abandon-before text in dialog, texts=%q", tt.Texts())
	}
	if err := tt.Click(app.tr.T("dialog.cancel")); err != nil {
		t.Fatalf("click Cancel on abandon-before: %v", err)
	}
	tt.Frame()
	if app.confirmDlg.Open {
		t.Fatal("expected abandon-before dialog closed after Cancel")
	}

	// Clear All Logs button opens dialog with ..@- and optional GC checkbox.
	if err := tt.Click("Clear All Logs"); err != nil {
		t.Fatalf("click Clear All Logs: %v", err)
	}
	tt.Frame()
	if !app.confirmDlg.Open || app.confirmDlg.DontAskLabel != "" || app.confirmDlg.CommandPreview != "jj op abandon -- ..@-" {
		t.Fatalf("unexpected clear-all dialog state: %+v", app.confirmDlg)
	}
	if err := tt.Click(app.tr.T("ops.abandon.gc_option")); err != nil {
		t.Fatalf("toggle GC checkbox: %v", err)
	}
	tt.Frame()
	if !app.confirmDlg.OptionChecked || !tt.HasText("jj util gc --expire=now") {
		t.Fatalf("expected GC checkbox enabled and command preview updated, checked=%v texts=%q", app.confirmDlg.OptionChecked, tt.Texts())
	}

	// Seed an existing rollback backup and ensure GC clears it.
	p.OpsAbandonBackup = &opsAbandonBackup{
		OldOpID:   "op-000000000000",
		AfterOpID: p.OpID,
		Label:     "op-prev",
	}

	ranArgs = nil
	if err := tt.Click(app.tr.T("dialog.confirm")); err != nil {
		t.Fatalf("click Confirm: %v", err)
	}
	waitUntil(t, tt, q, "abandon + gc finishes", func() bool {
		return !p.Loading && len(ranArgs) >= 3
	})
	if p.OpsAbandonBackup != nil {
		t.Fatal("expected GC delete to clear in-page rollback backup")
	}
	sawAbandon, sawGC := false, false
	for _, args := range ranArgs {
		joined := strings.Join(args, " ")
		if joined == "op abandon -- ..@-" {
			sawAbandon = true
		}
		if joined == "util gc --expire=now" {
			sawGC = true
		}
	}
	if !sawAbandon || !sawGC {
		t.Fatalf("expected op abandon and util gc calls, got %v", ranArgs)
	}

	// Backup clears when OpID changes or when leaving ViewOperations.
	p.OpsAbandonBackup = &opsAbandonBackup{OldOpID: "op-old", AfterOpID: p.OpID, Label: "op-222"}
	tt.Frame()
	if !tt.HasText(app.tr.T("ops.abandon.rollback_btn")) {
		t.Fatalf("expected rollback banner button, texts=%q", tt.Texts())
	}
	if err := tt.Click(app.tr.T("ops.abandon.dismiss_btn")); err != nil {
		t.Fatalf("click Dismiss: %v", err)
	}
	tt.Frame()
	if p.OpsAbandonBackup != nil {
		t.Fatal("expected Dismiss to clear rollback backup")
	}

	p.OpsAbandonBackup = &opsAbandonBackup{OldOpID: "op-old", AfterOpID: "op-other", Label: "op-222"}
	p.clearOpsAbandonBackupIfStale()
	if p.OpsAbandonBackup != nil {
		t.Fatal("expected stale AfterOpID to clear rollback backup")
	}

	p.OpsAbandonBackup = &opsAbandonBackup{OldOpID: "op-old", AfterOpID: p.OpID, Label: "op-222"}
	app.setActiveView(p, ViewLog)
	if p.OpsAbandonBackup != nil {
		t.Fatal("expected leaving ViewOperations to clear rollback backup")
	}
	app.setActiveView(p, ViewOperations)

	// hasAbandonableOperations returns false when only current + root remain.
	p.Operations = []jj.Operation{ops[0], ops[2]}
	p.OpsPagination.HasMore = false
	if hasAbandonableOperations(p) {
		t.Fatal("expected hasAbandonableOperations false when only current and root remain")
	}
}

func TestOperationsViewAbandonAndClearAll_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createRealTestRepo(t)
	runner := jj.NewExecRunner("jj")
	for i := 1; i <= 3; i++ {
		if r := runner.Run(t.Context(), jj.RunRequest{
			Dir:  dir,
			Args: []string{"describe", "-m", fmt.Sprintf("abandon test step %d", i)},
		}); r.Err != nil {
			t.Fatalf("jj describe step %d: %v (%s)", i, r.Err, r.Stderr)
		}
	}

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "initial repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && p.OpID != ""
	})
	p := app.activeProject()
	if err := tt.Click("Operations"); err != nil {
		t.Fatalf("click Operations: %v", err)
	}
	waitUntil(t, tt, q, "ops loaded", func() bool {
		return !p.OpsPagination.LoadingAll && len(p.Operations) >= 4
	})

	// 1. Abandon an operation and all older history (..opID, without GC) on a linear chain.
	beforeAllCount := len(p.Operations)
	if beforeAllCount < 5 {
		t.Fatalf("expected at least 5 operations for ..opID test, got %d", beforeAllCount)
	}
	oldHeadBeforeRange := p.OpID
	targetBefore := p.Operations[2]
	app.promptOpAbandonBefore(p, targetBefore)
	tt.Frame()
	if err := tt.Click(app.tr.T("dialog.confirm")); err != nil {
		t.Fatalf("confirm abandon before: %v", err)
	}
	waitUntil(t, tt, q, "abandon before leaves current, op[1], and root", func() bool {
		return !p.Loading && len(p.Operations) == 3 && p.Operations[0].Current && p.Operations[2].Root && p.OpsAbandonBackup != nil
	})
	if p.OpsAbandonBackup.OldOpID != oldHeadBeforeRange || p.OpsAbandonBackup.AfterOpID != p.OpID ||
		p.OpsAbandonBackup.Label != ".."+targetBefore.ShortID() {
		t.Fatalf("unexpected abandon-before backup metadata: backup=%+v headBefore=%s opID=%s", p.OpsAbandonBackup, oldHeadBeforeRange, p.OpID)
	}
	if err := tt.Click(app.tr.T("ops.abandon.rollback_btn")); err != nil {
		t.Fatalf("click Roll Back after abandon before: %v", err)
	}
	waitUntil(t, tt, q, "rollback restores history after abandon before", func() bool {
		return !p.Loading && p.OpsAbandonBackup == nil && len(p.Operations) > beforeAllCount
	})

	// 2. Abandon a single middle operation (without GC) and verify in-page rollback restores it.
	beforeCount := len(p.Operations)
	oldHeadBeforeSingle := p.OpID
	target := p.Operations[1]
	app.promptOpAbandon(p, target)
	tt.Frame()
	if err := tt.Click(app.tr.T("dialog.confirm")); err != nil {
		t.Fatalf("confirm single abandon: %v", err)
	}
	waitUntil(t, tt, q, "single abandon refreshes op log", func() bool {
		return !p.Loading && len(p.Operations) == beforeCount-1 && p.OpsAbandonBackup != nil
	})
	if p.OpsAbandonBackup.OldOpID != oldHeadBeforeSingle || p.OpsAbandonBackup.AfterOpID != p.OpID {
		t.Fatalf("unexpected single backup metadata: backup=%+v headBefore=%s opID=%s", p.OpsAbandonBackup, oldHeadBeforeSingle, p.OpID)
	}
	if err := tt.Click(app.tr.T("ops.abandon.rollback_btn")); err != nil {
		t.Fatalf("click Roll Back after single abandon: %v", err)
	}
	waitUntil(t, tt, q, "rollback restores abandoned operation chain", func() bool {
		return !p.Loading && p.OpsAbandonBackup == nil && len(p.Operations) > beforeCount
	})

	// 3. Clear all historical operations on the 2-parent reconcile merge op (without GC).
	if err := tt.Click("Clear All Logs"); err != nil {
		t.Fatalf("click Clear All Logs: %v", err)
	}
	tt.Frame()
	if err := tt.Click(app.tr.T("dialog.confirm")); err != nil {
		t.Fatalf("confirm clear all: %v", err)
	}
	waitUntil(t, tt, q, "clear all on merge op leaves only current and root", func() bool {
		return !p.Loading && len(p.Operations) == 2 && p.Operations[0].Current && p.Operations[1].Root && p.OpsAbandonBackup != nil
	})

	// 3. Roll back Clear All Logs, then clear all again and verify leaving view clears backup.
	if err := tt.Click(app.tr.T("ops.abandon.rollback_btn")); err != nil {
		t.Fatalf("click Roll Back after clear all: %v", err)
	}
	waitUntil(t, tt, q, "rollback restores history after clear all", func() bool {
		return !p.Loading && p.OpsAbandonBackup == nil && len(p.Operations) > 2
	})
	if err := tt.Click("Clear All Logs"); err != nil {
		t.Fatalf("click Clear All Logs second time: %v", err)
	}
	tt.Frame()
	if err := tt.Click(app.tr.T("dialog.confirm")); err != nil {
		t.Fatalf("confirm clear all second time: %v", err)
	}
	waitUntil(t, tt, q, "second clear all finishes", func() bool {
		return !p.Loading && len(p.Operations) == 2 && p.OpsAbandonBackup != nil
	})
	app.setActiveView(p, ViewLog)
	if p.OpsAbandonBackup != nil {
		t.Fatal("expected leaving ViewOperations to clear rollback backup")
	}
	app.setActiveView(p, ViewOperations)
	if hasAbandonableOperations(p) {
		t.Fatal("expected Clear All Logs disabled after leaving only current and root")
	}
}

