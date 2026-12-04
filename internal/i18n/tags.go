package i18n

func init() {
	for _, m := range [][3]string{
		{"refs.tag_create", "Create Tag…", "添加标签…"},
		{"refs.tag_delete", "Delete Tag", "删除标签"},
		{"refs.tag_delete_named", "Delete Tag %s…", "删除标签 %s…"},
		{"refs.tag_push", "Push Tag to Remote…", "推送标签到远端…"},
		{"refs.tag_push_all", "Push Tags to Remote…", "同步标签到远端…"},
		{"refs.tag_push_named", "Push Tag %s to Remote…", "推送标签 %s 到远端…"},
		{"refs.tag_track", "Track Remote Tag", "跟踪远端标签"},
		{"refs.tag_untrack", "Untrack Remote Tag", "取消跟踪远端标签"},
		{"refs.tag_track_remote", "Track Remote Tag (%s)", "跟踪远端标签 (%s)"},
		{"refs.tag_untrack_remote", "Untrack Remote Tag (%s)", "取消跟踪远端标签 (%s)"},
		{"refs.tag_scope_local", "Local", "本地"},
		{"refs.tag_scope_remote", "Remote", "远程"},
		{"refs.tag_scope_both", "Local + Remote", "本地+远程"},
		{"refs.tag_unsynced", "unsynced", "未同步"},
		{"refs.tag_tracked", "tracked", "已跟踪"},
		{"refs.tag_untracked", "untracked", "未跟踪"},
		{"dialog.push.mode_tags", "Selected tags (-t)", "指定标签 (-t)"},
		{"dialog.push.tags_label", "Tags to Push", "选择要推送的标签"},
		{"dialog.push.tags_empty", "No local tags available to push.", "当前没有可推送的本地标签。"},
		{"dialog.tag.create_title", "Create Tag", "添加标签"},
		{"dialog.tag.target_label", "Target Revision", "目标版本"},
		{"dialog.tag.name_label", "Tag Name", "标签名称"},
		{"dialog.tag.name_placeholder", "e.g. v1.0.0, release-2026", "例如 v1.0.0、release-2026"},
		{"dialog.tag.allow_move", "Allow moving existing tag (--allow-move)", "允许移动已存在的同名标签 (--allow-move)"},
		{"dialog.tag.exists_hint", "A local tag with this name already exists. Enable --allow-move to move it.", "已存在同名本地标签，勾选下方选项可移动该标签。"},
		{"dialog.tag.delete_title", "Delete Tag", "删除标签"},
		{"dialog.tag.delete_msg", "This deletes the local tag from the repository. If the tag is tracked on a remote, pushing will also delete it on the remote.", "将从仓库中删除此本地标签；若该标签已跟踪远端，下次推送时会同步删除远端标签。"},
		{"toast.tag_created", "Tag saved.", "标签已创建。"},
		{"toast.tag_deleted", "Tag deleted.", "标签已删除。"},
		{"toast.tag_tracked", "Remote tag tracked.", "已跟踪远端标签。"},
		{"toast.tag_untracked", "Remote tag untracked.", "已取消跟踪远端标签。"},
	} {
		enMessages[m[0]] = m[1]
		zhHansMessages[m[0]] = m[2]
	}
}
