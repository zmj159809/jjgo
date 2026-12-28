package query

import (
	"testing"

	"jjgo/internal/jj"
)

func TestFilterVisibleOperations(t *testing.T) {
	t.Parallel()
	ops := []jj.Operation{
		{ID: "op-4", Description: "new empty commit", Current: true},
		{ID: "op-3", Description: "snapshot working copy", Snapshot: true},
		{ID: "op-2", Description: "snapshot working copy", Snapshot: true},
		{ID: "op-1", Description: "initialize repo", Root: true},
	}

	hidden, snapCount := filterVisibleOperations(ops, false)
	if snapCount != 2 || len(hidden) != 2 || hidden[0].ID != "op-4" || hidden[1].ID != "op-1" {
		t.Fatalf("showSnapshots=false: snapCount=%d visible=%+v", snapCount, hidden)
	}

	shown, snapCount := filterVisibleOperations(ops, true)
	if snapCount != 2 || len(shown) != len(ops) {
		t.Fatalf("showSnapshots=true: snapCount=%d len=%d want %d", snapCount, len(shown), len(ops))
	}
}

func TestBuildOpsPageViewTimeBucketing(t *testing.T) {
	t.Parallel()
	labels := OpsBucketLabels{All: "All", Root: "Root", Unknown: "Unknown date"}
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

	allView := BuildOpsPageView(ops, false, OpsPaginationState{TimeUnit: OpsTimeAll}, labels)
	if allView.SnapshotCount != 1 || allView.VisibleTotal != 7 {
		t.Fatalf("all counts: snap=%d visible=%d", allView.SnapshotCount, allView.VisibleTotal)
	}
	if len(allView.Buckets) != 1 || allView.Buckets[0].Key != opsBucketAll || allView.Buckets[0].Label != "All" {
		t.Fatalf("unexpected all buckets: %+v", allView.Buckets)
	}
	if allView.PageSize != DefaultOpsPageSize || allView.Page != 1 || allView.TotalPages != 1 {
		t.Fatalf("unexpected default paging: size=%d page=%d total=%d", allView.PageSize, allView.Page, allView.TotalPages)
	}

	dayView := BuildOpsPageView(ops, false, OpsPaginationState{TimeUnit: OpsTimeDay}, labels)
	wantDayKeys := []string{"2026-01-01", "2025-12-29", opsBucketUnknown, "2025-11-01", OpsBucketRoot}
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

	weekView := BuildOpsPageView(ops, false, OpsPaginationState{TimeUnit: OpsTimeWeek}, labels)
	if len(weekView.Buckets) < 1 || weekView.Buckets[0].Key != "2026-W01" || weekView.Buckets[0].Label != "2025-12-29 ~ 2026-01-04" {
		t.Fatalf("cross-year week bucket = %+v", weekView.Buckets)
	}
	if len(weekView.Buckets[0].Operations) != 3 {
		t.Fatalf("cross-year week op count = %d, want 3", len(weekView.Buckets[0].Operations))
	}

	sameYearWeek := BuildOpsPageView([]jj.Operation{
		{ID: "w1", Time: "2026-12-08 10:00:00 +0800"},
	}, false, OpsPaginationState{TimeUnit: OpsTimeWeek}, labels)
	if sameYearWeek.Buckets[0].Key != "2026-W50" || sameYearWeek.Buckets[0].Label != "2026-12-07 ~ 12-13" {
		t.Fatalf("same-year week bucket = %+v", sameYearWeek.Buckets[0])
	}

	monthView := BuildOpsPageView(ops, true, OpsPaginationState{TimeUnit: OpsTimeMonth}, labels)
	wantMonthKeys := []string{"2026-01", "2025-12", "2025-11", opsBucketUnknown, OpsBucketRoot}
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
