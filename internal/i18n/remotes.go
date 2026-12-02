package i18n

func init() {
	for _, m := range [][3]string{
		{"toolbar.remotes", "Remotes", "远端仓库"},
		{"remotes.title", "Remote Repositories", "远端仓库管理"},
		{"remotes.manage", "Manage Remotes…", "管理远端…"},
		{"remotes.configured", "Configured Remotes", "已配置的远端"},
		{"remotes.empty", "No remotes configured yet. Add a remote URL below to fetch or push changes.", "当前仓库暂未配置远端链接。可在下方添加远端地址以拉取或推送提交。"},
		{"remotes.new_btn", "New Remote", "新建远端"},
		{"remotes.section_add", "Add New Remote", "添加新远端"},
		{"remotes.section_edit", "Edit Remote: %s", "编辑远端：%s"},
		{"remotes.name_label", "Remote Name", "远端名称"},
		{"remotes.name_placeholder", "e.g. origin, upstream", "例如 origin、upstream"},
		{"remotes.url_label", "Remote URL (HTTPS / SSH / local path)", "远端链接（HTTPS / SSH / 本地路径）"},
		{"remotes.url_placeholder", "e.g. https://github.com/user/repo.git or git@github.com:user/repo.git", "例如 https://github.com/user/repo.git 或 git@github.com:user/repo.git"},
		{"remotes.url_redacted", "(hidden: URL contains credentials or query parameters)", "（已隐藏：链接包含凭据或查询参数）"},
		{"remotes.url_redacted_hint", "The existing URL is hidden for safety. Enter a clean URL without embedded credentials or query parameters to replace it.", "为保护凭据安全，当前远端链接已隐藏。输入不含内嵌凭据或查询参数的链接并保存即可替换。"},
		{"remotes.copy_url", "Copy remote URL", "复制远端链接"},
		{"remotes.fetch_one", "Fetch from this remote", "从此远端拉取"},
		{"remotes.remove_btn", "Remove remote", "移除远端"},
		{"remotes.save", "Save Changes", "保存更改"},
		{"remotes.add_submit", "Add Remote", "添加远端"},
		{"remotes.err_duplicate", "A remote with this name already exists.", "已存在同名的远端仓库。"},
		{"remotes.err_unsafe_url", "Use a remote URL without embedded credentials, query, or fragment; configure a credential helper instead.", "请使用不包含内嵌凭据、查询参数或片段的远端链接（建议使用凭据助手）。"},
		{"remotes.saved", "Remote configuration updated.", "远端仓库配置已更新。"},
		{"remotes.added", "Remote added.", "已添加远端仓库。"},
		{"remotes.removed", "Remote removed.", "已移除远端仓库。"},
		{"remotes.command_preview", "Command Preview", "命令预览"},
	} {
		enMessages[m[0]] = m[1]
		zhHansMessages[m[0]] = m[2]
	}
}
