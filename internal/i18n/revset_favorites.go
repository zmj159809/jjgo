package i18n

func init() {
	for _, m := range [][3]string{
		{"log.saved.menu", "Saved revsets", "Revset 收藏"},
		{"log.saved.tooltip", "Reuse saved expressions or manage this repository's favorites", "复用已保存表达式，或管理当前仓库的收藏"},
		{"log.saved.group", "Saved revsets", "已保存的 Revset"},
		{"log.saved.empty_menu", "No saved revsets yet", "还没有 Revset 收藏"},
		{"log.saved.empty", "Save the current expression to reuse it later.", "保存当前表达式，之后即可一键复用。"},
		{"log.saved.save_current", "Save current revset…", "收藏当前 Revset…"},
		{"log.saved.manage", "Manage saved revsets…", "管理 Revset 收藏…"},
		{"log.saved.active", "Applied", "已应用"},
		{"log.saved.dialog.title", "Saved Revsets", "Revset 收藏"},
		{"log.saved.dialog.desc", "Name and reuse Revset expressions for this repository.", "为当前仓库命名并复用 Revset 表达式。"},
		{"log.saved.dialog.list", "Saved", "已保存"},
		{"log.saved.dialog.new", "New favorite", "新建收藏"},
		{"log.saved.dialog.edit", "Edit %s", "编辑 %s"},
		{"log.saved.dialog.name", "Name", "名称"},
		{"log.saved.dialog.name_placeholder", "e.g. My review queue", "例如：待评审变更"},
		{"log.saved.dialog.expression", "Revset expression", "Revset 表达式"},
		{"log.saved.dialog.expression_placeholder", "e.g. mine() | conflicts()", "例如：mine() | conflicts()"},
		{"log.saved.dialog.save", "Save favorite", "保存收藏"},
		{"log.saved.dialog.close", "Close", "关闭"},
		{"log.saved.dialog.reset", "Start new", "新建"},
		{"log.saved.dialog.readonly", "Configuration is read-only this session.", "本次会话中配置为只读。"},
		{"log.saved.dialog.duplicate", "A favorite with this name already exists.", "已存在同名收藏。"},
		{"log.saved.dialog.required", "Name and expression are required.", "名称和表达式均不能为空。"},
		{"log.saved.dialog.save_failed", "Could not save Revset favorites: %v", "无法保存 Revset 收藏：%v"},
		{"log.saved.action.apply_named", "Apply saved revset %s", "应用 Revset 收藏 %s"},
		{"log.saved.action.edit_named", "Edit saved revset %s", "编辑 Revset 收藏 %s"},
		{"log.saved.action.delete_named", "Delete saved revset %s", "删除 Revset 收藏 %s"},
		{"log.saved.toast.added", "Saved revset “%s”.", "已收藏 Revset “%s”。"},
		{"log.saved.toast.updated", "Updated saved revset “%s”.", "已更新 Revset 收藏 “%s”。"},
		{"log.saved.toast.deleted", "Deleted saved revset “%s”.", "已删除 Revset 收藏 “%s”。"},
	} {
		enMessages[m[0]] = m[1]
		zhHansMessages[m[0]] = m[2]
	}
}
