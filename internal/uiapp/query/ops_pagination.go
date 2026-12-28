package query

import (
	"fmt"
	"strings"
	"time"

	"jjgo/internal/jj"
)

const (
	// DefaultOpsPageSize 为操作历史每页默认展示条数。
	DefaultOpsPageSize = 50

	opsBucketAll     = "__all__"
	OpsBucketRoot    = "__root__"
	opsBucketUnknown = "__unknown__"
)

// OpsPageSizeOptions 为操作历史可选分页大小列表。
var OpsPageSizeOptions = []int{25, 50, 100}

var opTimeLayouts = []string{
	"2006-01-02 15:04:05 -0700",
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	"2006-01-02",
}

// OpsTimeUnit 表示操作历史的时间分桶粒度。
type OpsTimeUnit uint8

const (
	OpsTimeAll OpsTimeUnit = iota
	OpsTimeDay
	OpsTimeWeek
	OpsTimeMonth
)

// OpsLoadKind 表示操作历史的加载操作类型。
type OpsLoadKind uint8

const (
	OpsLoadNone OpsLoadKind = iota
	OpsLoadRecent
	OpsLoadMore
	OpsLoadAll
)

// OpsLoadIntent 表示加载完成后的翻页意图。
type OpsLoadIntent uint8

const (
	OpsLoadIntentNone OpsLoadIntent = iota
	OpsLoadIntentNextPage
	OpsLoadIntentNextPeriod
)

// OpsBucketLabels 保存本地化的特殊时间桶标题。
type OpsBucketLabels struct {
	All     string
	Root    string
	Unknown string
}

// OpsTimeBucket 表示一个按时间粒度聚合的操作记录桶。
type OpsTimeBucket struct {
	Key        string
	Label      string
	NewestTime string
	OldestTime string
	Operations []jj.Operation
}

// OpsPageSummary 描述单个分页的页码与时间跨度摘要。
type OpsPageSummary struct {
	Page      int
	TimeRange string
}

// OpsPaginationState 保存操作历史视图的分页与加载状态。
type OpsPaginationState struct {
	TimeUnit       OpsTimeUnit
	SelectedBucket string
	Page           int
	PageSize       int
	HasMore        bool
	LoadingAll     bool
	LoadingKind    OpsLoadKind
	FailedKind     OpsLoadKind
	FailedIntent   OpsLoadIntent
	LoadedOpID     string
	LoadErr        string
	LoadGen        uint64
}

// OpsPageView 为经过过滤、分桶与切片后的操作历史视图模型。
type OpsPageView struct {
	SnapshotCount     int
	VisibleTotal      int
	Buckets           []OpsTimeBucket
	ActiveBucketIndex int
	ActiveBucket      OpsTimeBucket
	Page              int
	TotalPages        int
	PageSize          int
	PageOps           []jj.Operation
	RangeStart        int
	RangeEnd          int
	PageNewestTime    string
	PageOldestTime    string
	Pages             []OpsPageSummary
}

// filterVisibleOperations 过滤快照操作并返回可见操作列表及被跳过的快照总数。
func filterVisibleOperations(ops []jj.Operation, showSnapshots bool) (visible []jj.Operation, snapshotCount int) {
	visible = make([]jj.Operation, 0, len(ops))
	for _, op := range ops {
		if op.Snapshot {
			snapshotCount++
			if !showSnapshots {
				continue
			}
		}
		visible = append(visible, op)
	}
	return visible, snapshotCount
}

// ShortTime 将时间字符串截断为 "YYYY-MM-DD HH:MM" 紧凑格式。
func ShortTime(s string) string {
	if len(s) >= 16 {
		return s[:16]
	}
	return s
}

// BuildOpsPageView 对操作列表执行快照过滤、时间分桶与分页切片。
func BuildOpsPageView(ops []jj.Operation, showSnapshots bool, state OpsPaginationState, labels OpsBucketLabels) OpsPageView {
	// 1. 标准化时间桶标签、过滤快照操作并初始化分页基础信息。
	labels = normalizeOpsBucketLabels(labels)
	visible, snapshotCount := filterVisibleOperations(ops, showSnapshots)
	pageSize := state.PageSize
	if pageSize <= 0 {
		pageSize = DefaultOpsPageSize
	}

	view := OpsPageView{
		SnapshotCount:     snapshotCount,
		VisibleTotal:      len(visible),
		ActiveBucketIndex: -1,
		PageSize:          pageSize,
	}
	if len(visible) == 0 {
		return view
	}

	// 2. 按时间粒度将可见操作分桶，并填充每个时间桶的首尾时间。
	buckets := buildOpsTimeBuckets(visible, state.TimeUnit, labels)
	view.Buckets = buckets

	// 3. 定位当前选中的时间桶（未命中时回退至首桶）。
	activeIdx := findActiveOpsBucketIndex(buckets, state.SelectedBucket)
	view.ActiveBucketIndex = activeIdx
	view.ActiveBucket = buckets[activeIdx]

	// 4. 计算当前页切片、起止序号与当页首尾时间。
	activeOps := view.ActiveBucket.Operations
	applyOpsPageSlice(&view, activeOps, state.Page, pageSize, labels)

	// 5. 预计算所有分页的页码与时间跨度摘要。
	view.Pages = buildOpsPageSummaries(activeOps, view.TotalPages, pageSize, state.TimeUnit, labels)

	return view
}

func buildOpsTimeBuckets(visible []jj.Operation, unit OpsTimeUnit, labels OpsBucketLabels) []OpsTimeBucket {
	var buckets []OpsTimeBucket
	if unit == OpsTimeAll {
		buckets = []OpsTimeBucket{{
			Key:        opsBucketAll,
			Label:      labels.All,
			Operations: visible,
		}}
	} else {
		bucketIndex := make(map[string]int)
		buckets = make([]OpsTimeBucket, 0, 8)
		for _, op := range visible {
			key, label := opsBucketForOp(op, unit, labels)
			if idx, ok := bucketIndex[key]; ok {
				buckets[idx].Operations = append(buckets[idx].Operations, op)
			} else {
				bucketIndex[key] = len(buckets)
				buckets = append(buckets, OpsTimeBucket{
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
	return buckets
}

func findActiveOpsBucketIndex(buckets []OpsTimeBucket, selectedKey string) int {
	if selectedKey == "" {
		return 0
	}
	for i := range buckets {
		if buckets[i].Key == selectedKey {
			return i
		}
	}
	return 0
}

func applyOpsPageSlice(view *OpsPageView, activeOps []jj.Operation, reqPage, pageSize int, labels OpsBucketLabels) {
	total := len(activeOps)
	totalPages := (total + pageSize - 1) / pageSize
	page := reqPage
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
}

func buildOpsPageSummaries(activeOps []jj.Operation, totalPages, pageSize int, unit OpsTimeUnit, labels OpsBucketLabels) []OpsPageSummary {
	total := len(activeOps)
	pages := make([]OpsPageSummary, 0, totalPages)
	for p := 1; p <= totalPages; p++ {
		pStart := (p - 1) * pageSize
		pEnd := min(pStart+pageSize, total)
		pages = append(pages, OpsPageSummary{
			Page:      p,
			TimeRange: formatOpsPageTimeRange(activeOps[pStart:pEnd], unit, labels),
		})
	}
	return pages
}

func opsBucketForOp(op jj.Operation, unit OpsTimeUnit, labels OpsBucketLabels) (key, label string) {
	if unit == OpsTimeAll {
		return opsBucketAll, labels.All
	}
	parsed, ok := parseOperationTime(op.Time)
	if isEpochRootOp(op, parsed, ok) {
		return OpsBucketRoot, labels.Root
	}
	if !ok {
		return opsBucketUnknown, labels.Unknown
	}
	switch unit {
	case OpsTimeDay:
		day := parsed.Format("2006-01-02")
		return day, day
	case OpsTimeWeek:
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
	case OpsTimeMonth:
		month := parsed.Format("2006-01")
		return month, month
	default:
		return opsBucketAll, labels.All
	}
}

func formatOpsPageTimeRange(pageOps []jj.Operation, unit OpsTimeUnit, labels OpsBucketLabels) string {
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
		if unit == OpsTimeDay {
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
			return ShortTime(strings.TrimSpace(op.Time))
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

func formatOpEndpointTime(op jj.Operation, labels OpsBucketLabels) string {
	parsed, ok := parseOperationTime(op.Time)
	if isEpochRootOp(op, parsed, ok) {
		return labels.Root
	}
	return ShortTime(strings.TrimSpace(op.Time))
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

func normalizeOpsBucketLabels(labels OpsBucketLabels) OpsBucketLabels {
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
