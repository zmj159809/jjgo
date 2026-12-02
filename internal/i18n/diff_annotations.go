package i18n

func init() {
	for _, m := range [][3]string{
		{"diff.annotate.show", "Show Line Attribution", "显示逐行归属信息"},
		{"diff.annotate.hide", "Hide Line Attribution", "隐藏逐行归属信息"},
		{"diff.annotate.hint", "Right-click here to show line attribution", "右键单击此处可显示逐行归属（Change ID / 修改人 / 时间）"},
		{"diff.annotate.active", "Line Attribution · right-click here to configure or hide", "逐行归属 · 右键可勾选展示字段或隐藏"},
		{"diff.annotate.loading", "Loading line attribution…", "正在加载逐行归属信息…"},
		{"diff.annotate.error", "Could not load line attribution: %v", "无法加载逐行归属信息：%v"},
		{"diff.annotate.merged_parent", "The before side combines multiple parents, so its line attribution is unavailable.", "变更前一侧由多个父版本合成，无法显示该侧的逐行归属。"},
		{"diff.annotate.old_column", "Before", "变更前"},
		{"diff.annotate.new_column", "After", "变更后"},
		{"diff.annotate.before", "Before · %s", "变更前 · %s"},
		{"diff.annotate.after", "After · %s", "变更后 · %s"},
		{"diff.annotate.field_change_id", "Change ID", "Change ID"},
		{"diff.annotate.field_author", "Author", "修改人"},
		{"diff.annotate.field_time", "Modified Time", "修改时间"},
		{"diff.annotate.menu_show_change_id", "Show Change ID", "显示 Change ID"},
		{"diff.annotate.menu_show_author", "Show Author", "显示修改人"},
		{"diff.annotate.menu_show_time", "Show Modified Time", "显示修改时间"},
	} {
		enMessages[m[0]] = m[1]
		zhHansMessages[m[0]] = m[2]
	}
}
