package i18n

func init() {
	for _, m := range [][3]string{
		{"ops.time.all", "All", "全部"},
		{"ops.time.day", "Day", "按天"},
		{"ops.time.week", "Week", "按周"},
		{"ops.time.month", "Month", "按月"},
		{"ops.bucket.root", "Root", "根操作"},
		{"ops.bucket.unknown", "Unknown date", "未知时间"},
		{"ops.period.prev", "Newer period", "上一时段"},
		{"ops.period.next", "Older period", "下一时段"},
		{"ops.period.select", "Select time period", "选择时间段"},
		{"ops.loading_all", "Loading full history...", "正在加载完整历史..."},
		{"ops.loading_more", "Loading more...", "正在加载更多..."},
		{"ops.loaded_recent", "Showing latest %d", "仅显示最近 %d 条"},
		{"ops.load_all", "Load All", "加载全部"},
		{"ops.load_retry", "Retry", "重试"},
		{"ops.load_err", "Failed to load full history: %s", "完整历史加载失败：%s"},
		{"ops.load_more_err", "Failed to load more: %s", "加载更多失败：%s"},
		{"ops.load_recent_err", "Failed to load operations: %s", "操作历史加载失败：%s"},
		{"ops.page.first", "First page", "首页"},
		{"ops.page.prev", "Previous page", "上一页"},
		{"ops.page.next", "Next page", "下一页"},
		{"ops.page.last", "Last page", "末页"},
		{"ops.page.select", "Select page", "选择页码"},
		{"ops.page.indicator", "%d / %d", "%d / %d"},
		{"ops.page.size", "%d / page", "%d 条/页"},
		{"ops.page.size_label", "Items per page", "每页条数"},
		{"ops.page.range", "%d-%d / %d", "%d-%d / %d"},
		{"ops.page.range_more", "%d-%d / %d+", "%d-%d / %d+"},
	} {
		enMessages[m[0]] = m[1]
		zhHansMessages[m[0]] = m[2]
	}
}
