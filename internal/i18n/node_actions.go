package i18n

func init() {
	for _, m := range [][3]string{
		{"node.rebase", "Rebase working copy onto this revision…", "将工作副本变基到此版本…"},
		{"node.rebase.warn", "Move only the working-copy revision onto the selected parent, replaying its changes. Its descendants will not move along with it. This may produce conflicts.", "只将当前工作副本的改动变基到所选父提交上，不随同移动其子树。此操作可能产生冲突。"},
		{"node.wc", "Working copy (@): %s", "当前工作副本（@）：%s"}, {"node.selected", "Selected revision: %s", "所选版本：%s"},
		{"node.changed", "The working copy, project or selected revision may have changed. Refresh before retrying.", "工作副本、项目或所选版本可能已变化，请刷新后重试。"},
		{"node.dirty", "Save or discard your editor or conflict drafts before changing the working copy.", "请先保存或丢弃文件编辑器或冲突合并页中的草稿，再修改工作副本。"},
		{"ops.revert_btn", "Revert Operation (jj op revert)", "撤销此操作 (jj op revert)"},
		{"ops.revert_title", "Revert selected operation?", "撤销所选操作？"},
		{"ops.revert_msg", "Apply the inverse of this operation to the current local repository without rolling back all later operations. This may cause conflicts and does not undo effects on a remote server.", "在当前本地仓库中反向应用这一次操作，不会整体回滚后续操作。可能产生冲突，也不会撤销远端服务器上的变更。"},
		{"ops.reverted", "Operation reverted", "已撤销所选操作"},
		{"ops.stale", "The repository changed. Refresh and confirm the operation again.", "仓库状态已改变，请刷新后重新确认。"},
		{"ops.dirty", "Save or discard unsaved descriptions, file edits or merge drafts before continuing.", "请先保存或丢弃未保存的提交说明、文件改动或合并草稿。"},
	} {
		enMessages[m[0]] = m[1]
		zhHansMessages[m[0]] = m[2]
	}
}
