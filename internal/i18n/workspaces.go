package i18n

func init() {
	for _, m := range [][3]string{
		{"refs.workspaces", "Workspaces", "工作区"},
		{"refs.workspaces_empty", "No matching workspaces.", "暂无匹配工作区。"},
		{"refs.workspace_current", "Current", "当前"},
		{"refs.workspace_jump", "Jump to Workspace Commit", "定位到工作区提交"},
		{"refs.workspace_open_tab", "Open Workspace in New Tab", "在新标签页中打开工作区"},
		{"refs.workspace_copy_path", "Copy Workspace Path", "复制工作区路径"},
		{"badge.workspace_tooltip", "Workspace: %s", "工作区：%s"},
		{"badge.workspace_tooltip_path", "Workspace: %s (%s)", "工作区：%s (%s)"},
	} {
		enMessages[m[0]] = m[1]
		zhHansMessages[m[0]] = m[2]
	}
}
