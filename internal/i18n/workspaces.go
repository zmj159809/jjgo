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
		{"refs.workspace_create", "Create Workspace…", "新建工作区…"},
		{"refs.workspace_from_bookmark", "New Workspace from Bookmark…", "基于此书签新建工作区…"},
		{"refs.workspace_from_change", "New Workspace from Change…", "基于此变更新建工作区…"},
		{"refs.workspace_delete", "Delete Workspace", "删除工作区"},
		{"refs.workspace_delete_default_hint", "Default workspace cannot be deleted", "默认工作区 (default) 不可删除"},
		{"refs.workspace_delete_current_hint", "Switch to another workspace before deleting", "请切换到其他工作区后再删除当前工作区"},
		{"dialog.workspace.create_title", "Create Workspace (jj workspace add)", "新建工作区 (jj workspace add)"},
		{"dialog.workspace.source_label", "Base Revision / Bookmark", "基于提交 / 书签"},
		{"dialog.workspace.source_custom", "Custom revset / change ID", "自定义 Revset / Change ID"},
		{"dialog.workspace.source_placeholder", "e.g. main, @-, or change/commit ID", "例如 main、@- 或 Change/Commit ID"},
		{"dialog.workspace.name_label", "Workspace Name", "工作区名称"},
		{"dialog.workspace.name_placeholder", "e.g. feat-auth, review-ws", "例如 feat-auth、review-ws"},
		{"dialog.workspace.name_exists", "A workspace with this name already exists.", "已存在同名工作区。"},
		{"dialog.workspace.name_default_blocked", "Workspace name cannot be 'default'.", "工作区名称不能为 default。"},
		{"dialog.workspace.dest_label", "Destination Directory", "目标目录路径"},
		{"dialog.workspace.dest_placeholder", "Folder path for the new workspace", "新工作区的本地文件夹路径"},
		{"dialog.workspace.dest_exists", "Destination matches an existing workspace directory.", "目标目录与已有工作区路径重复。"},
		{"dialog.workspace.browse", "Browse…", "浏览…"},
		{"dialog.workspace.open_after", "Open in a new tab after creation", "创建后在新标签页中打开"},
		{"dialog.workspace.confirm_create", "Create Workspace", "创建工作区"},
		{"dialog.workspace.delete_title", "Delete Workspace", "删除工作区"},
		{"dialog.workspace.delete_msg", "Remove this workspace from the repository and delete its directory on disk? If your jj version does not support 'workspace remove', jjgo will run 'workspace forget' and prompt you to remove the folder manually.", "确定要删除此工作区吗？将移除仓库跟踪并从磁盘删除其目录（若当前 jj 版本不支持 workspace remove，将自动回退为 workspace forget 并提示您手动删除目录）。"},
		{"dialog.workspace.forget_notice_title", "Workspace Forgotten — Manual Deletion Required", "已取消跟踪工作区（需手动删除目录）"},
		{"dialog.workspace.forget_notice_msg", "Your installed jj version does not support 'jj workspace remove', so 'jj workspace forget' was executed instead. The workspace is no longer tracked by the repository, but its directory remains on disk. Please delete it manually:", "当前环境的 jj 版本不支持 workspace remove 命令，已自动执行 jj workspace forget 取消仓库跟踪。原工作区目录仍保留在磁盘上，请手动删除："},
		{"dialog.workspace.forget_notice_open_dir", "Open Folder", "打开文件夹"},
		{"dialog.workspace.forget_notice_ok", "Got It", "知道了"},
		{"toast.workspace_created", "Workspace created.", "工作区已创建。"},
		{"toast.workspace_removed", "Workspace deleted.", "工作区已删除。"},
		{"toast.workspace_forgotten", "Workspace forgotten; please delete its folder manually.", "已执行 forget 取消跟踪，请手动删除原工作区目录。"},
	} {
		enMessages[m[0]] = m[1]
		zhHansMessages[m[0]] = m[2]
	}
}
