package uiapp

import (
	"fmt"
	"strings"
	"time"

	"jjgo/internal/jj"
)

const defaultOpsPageSize = 50

var opsPageSizeOptions = []int{25, 50, 100}

type opsTimeUnit uint8

const (
	opsTimeAll opsTimeUnit = iota
	opsTimeDay
	opsTimeWeek
	opsTimeMonth
)

const (
	opsBucketAll     = "__all__"
	opsBucketRoot    = "__root__"
	opsBucketUnknown = "__unknown__"
)

type opsBucketLabels struct {
	All     string
	Root    string
	Unknown string
}

type opsTimeBucket struct {
	Key        string
	Label      string
	NewestTime string
	OldestTime string
	Operations []jj.Operation
}

type opsPageSummary struct {
	Page      int
	TimeRange string
}

type opsLoadKind uint8

const (
	opsLoadNone opsLoadKind = iota
	opsLoadRecent
	opsLoadMore
	opsLoadAll
)

type opsLoadIntent uint8

const (
	opsLoadIntentNone opsLoadIntent = iota
	opsLoadIntentNextPage
	opsLoadIntentNextPeriod
)

type opsPaginationState struct {
	TimeUnit       opsTimeUnit
	SelectedBucket string
	Page           int
	PageSize       int
	HasMore        bool
	LoadingAll     bool
	LoadingKind    opsLoadKind
	FailedKind     opsLoadKind
	FailedIntent   opsLoadIntent
	LoadedOpID     string
	LoadErr        string
	LoadGen        uint64
}

type opsPageView struct {
	SnapshotCount     int
	VisibleTotal      int
	Buckets           []opsTimeBucket
	ActiveBucketIndex int
	ActiveBucket      opsTimeBucket
	Page              int
	TotalPages        int
	PageSize          int
	PageOps           []jj.Operation
	RangeStart        int
	RangeEnd          int
	PageNewestTime    string
	PageOldestTime    string
	Pages             []opsPageSummary
}

var opTimeLayouts = []string{
	"2006-01-02 15:04:05 -0700",
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	"2006-01-02",
}

func parseOperationTime(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range opTimeLayouts {
		if parsed, err := time.Parse(layout, s); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func isEpochRootOp(op jj.Operation, parsed time.Time, ok bool) bool {
	return op.Root && (!ok || parsed.Year() <= 1970)
}

func normalizeOpsBucketLabels(labels opsBucketLabels) opsBucketLabels {
	if labels.All == "" {
		labels.All = "All"
	}
	if labels.Root == "" {
		labels.Root = "Root"
	}
	if labels.Unknown == "" {
		labels.Unknown = "Unknown date"
	}
	return labels
}

func opsBucketForOp(op jj.Operation, unit opsTimeUnit, labels opsBucketLabels) (key, label string) {
	if unit == opsTimeAll {
		return opsBucketAll, labels.All
	}
	parsed, ok := parseOperationTime(op.Time)
	if isEpochRootOp(op, parsed, ok) {
		return opsBucketRoot, labels.Root
	}
	if !ok {
		return opsBucketUnknown, labels.Unknown
	}
	switch unit {
	case opsTimeDay:
		day := parsed.Format("2006-01-02")
		return day, day
	case opsTimeWeek:
		isoYear, isoWeek := parsed.ISOWeek()
		key = fmt.Sprintf("%04d-W%02d", isoYear, isoWeek)
		weekdayOffset := (int(parsed.Weekday()) + 6) % 7
		y, m, d := parsed.Date()
		monday := time.Date(y, m, d-weekdayOffset, 0, 0, 0, 0, time.UTC)
		sunday := monday.AddDate(0, 0, 6)
		if monday.Year() != sunday.Year() {
			label = monday.Format("2006-01-02") + " ~ " + sunday.Format("2006-01-02")
		} else {
			label = monday.Format("2006-01-02") + " ~ " + sunday.Format("01-02")
		}
		return key, label
	case opsTimeMonth:
		month := parsed.Format("2006-01")
		return month, month
	default:
		return opsBucketAll, labels.All
	}
}

func formatOpEndpointTime(op jj.Operation, labels opsBucketLabels) string {
	parsed, ok := parseOperationTime(op.Time)
	if isEpochRootOp(op, parsed, ok) {
		return labels.Root
	}
	return shortTime(strings.TrimSpace(op.Time))
}

func formatOpsPageSpan(oldest, newest string) string {
	switch {
	case oldest == "" && newest == "":
		return ""
	case oldest == "":
		return newest
	case newest == "" || oldest == newest:
		return oldest
	default:
		return oldest + " ~ " + newest
	}
}

func formatOpsPageTimeRange(pageOps []jj.Operation, unit opsTimeUnit, labels opsBucketLabels) string {
	if len(pageOps) == 0 {
		return ""
	}
	newestOp := pageOps[0]
	oldestOp := pageOps[len(pageOps)-1]

	newT, newOK := parseOperationTime(newestOp.Time)
	oldT, oldOK := parseOperationTime(oldestOp.Time)
	newRoot := isEpochRootOp(newestOp, newT, newOK)
	oldRoot := isEpochRootOp(oldestOp, oldT, oldOK)

	if newRoot && oldRoot {
		return labels.Root
	}

	if newOK && oldOK && !newRoot && !oldRoot &&
		oldT.Year() == newT.Year() && oldT.Month() == newT.Month() && oldT.Day() == newT.Day() {
		timeSpan := formatOpsPageSpan(oldT.Format("15:04"), newT.Format("15:04"))
		if unit == opsTimeDay {
			return timeSpan
		}
		return oldT.Format("01-02") + " " + timeSpan
	}

	includeYear := false
	if newOK && oldOK && !newRoot && !oldRoot && oldT.Year() != newT.Year() {
		includeYear = true
	} else if (newRoot && oldOK && !oldRoot) || (oldRoot && newOK && !newRoot) {
		includeYear = true
	}

	fmtCompact := func(op jj.Operation, parsed time.Time, ok, root bool) string {
		if root {
			return labels.Root
		}
		if !ok {
			return shortTime(strings.TrimSpace(op.Time))
		}
		if includeYear {
			return parsed.Format("2006-01-02")
		}
		return parsed.Format("01-02")
	}

	return formatOpsPageSpan(
		fmtCompact(oldestOp, oldT, oldOK, oldRoot),
		fmtCompact(newestOp, newT, newOK, newRoot),
	)
}

func buildOpsPageView(ops []jj.Operation, showSnapshots bool, state opsPaginationState, labels opsBucketLabels) opsPageView {
	labels = normalizeOpsBucketLabels(labels)
	visible, snapshotCount := filterVisibleOperations(ops, showSnapshots)
	pageSize := state.PageSize
	if pageSize <= 0 {
		pageSize = defaultOpsPageSize
	}

	view := opsPageView{
		SnapshotCount:     snapshotCount,
		VisibleTotal:      len(visible),
		ActiveBucketIndex: -1,
		PageSize:          pageSize,
	}
	if len(visible) == 0 {
		return view
	}

	var buckets []opsTimeBucket
	if state.TimeUnit == opsTimeAll {
		buckets = []opsTimeBucket{{
			Key:        opsBucketAll,
			Label:      labels.All,
			Operations: visible,
		}}
	} else {
		bucketIndex := make(map[string]int)
		buckets = make([]opsTimeBucket, 0, 8)
		for _, op := range visible {
			key, label := opsBucketForOp(op, state.TimeUnit, labels)
			if idx, ok := bucketIndex[key]; ok {
				buckets[idx].Operations = append(buckets[idx].Operations, op)
			} else {
				bucketIndex[key] = len(buckets)
				buckets = append(buckets, opsTimeBucket{
					Key:        key,
					Label:      label,
					Operations: []jj.Operation{op},
				})
			}
		}
	}

	for i := range buckets {
		bOps := buckets[i].Operations
		if len(bOps) > 0 {
			buckets[i].NewestTime = formatOpEndpointTime(bOps[0], labels)
			buckets[i].OldestTime = formatOpEndpointTime(bOps[len(bOps)-1], labels)
		}
	}
	view.Buckets = buckets

	activeIdx := 0
	if state.SelectedBucket != "" {
		for i := range buckets {
			if buckets[i].Key == state.SelectedBucket {
				activeIdx = i
				break
			}
		}
	}
	view.ActiveBucketIndex = activeIdx
	view.ActiveBucket = buckets[activeIdx]

	activeOps := view.ActiveBucket.Operations
	total := len(activeOps)
	totalPages := (total + pageSize - 1) / pageSize
	page := state.Page
	if page < 1 {
		page = 1
	}
	if page > totalPages {
		page = totalPages
	}
	start := (page - 1) * pageSize
	end := min(start+pageSize, total)
	pageOps := activeOps[start:end]

	view.Page = page
	view.TotalPages = totalPages
	view.PageOps = pageOps
	view.RangeStart = start + 1
	view.RangeEnd = end
	if len(pageOps) > 0 {
		view.PageNewestTime = formatOpEndpointTime(pageOps[0], labels)
		view.PageOldestTime = formatOpEndpointTime(pageOps[len(pageOps)-1], labels)
	}

	pages := make([]opsPageSummary, 0, totalPages)
	for p := 1; p <= totalPages; p++ {
		pStart := (p - 1) * pageSize
		pEnd := min(pStart+pageSize, total)
		pages = append(pages, opsPageSummary{
			Page:      p,
			TimeRange: formatOpsPageTimeRange(activeOps[pStart:pEnd], state.TimeUnit, labels),
		})
	}
	view.Pages = pages

	return view
}
