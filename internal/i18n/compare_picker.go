package i18n

func init() {
	for _, m := range [][3]string{
		{"compare.pick_from", "Select base revision", "选择基准版本"},
		{"compare.pick_to", "Select target revision", "选择目标版本"},
		{"compare.picker_search", "Search revisions", "搜索版本"},
		{"compare.picker_placeholder", "Search Change ID, Commit ID, description, author, or bookmark…", "搜索 Change ID、Commit ID、提交说明、作者或书签…"},
		{"compare.picker_empty", "No matching revisions found.", "未找到匹配的版本记录。"},
		{"compare.picker_group.quick", "Quick Refs", "快捷引用"},
		{"compare.picker_group.bookmarks", "Bookmarks", "书签"},
		{"compare.picker_group.tags", "Tags", "标签"},
		{"compare.picker_group.revisions", "All Revisions (%d)", "全部提交记录 (%d)"},
	} {
		enMessages[m[0]] = m[1]
		zhHansMessages[m[0]] = m[2]
	}
}
