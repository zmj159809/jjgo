package i18n

func init() {
	for _, msg := range [][3]string{
		{"drag.label", "%s %s", "%s %s"},
		{"drop.title", "Drop action", "拖放操作"},
		{"drop.sources", "Sources (%d)", "源（%d）"},
		{"drop.target", "Target", "目标"},
		{"drop.act.rebase_onto", "Move onto target (as child)", "移到目标之上（作为子节点）"},
		{"drop.act.rebase_onto.hint", "jj rebase -r; moves only selected revisions, descendants stay", "jj rebase -r，仅移动所选，后代留在原位"},
		{"drop.act.rebase_source", "Move with descendants onto target", "连同后代一起移到目标之上"},
		{"drop.act.rebase_source.hint", "jj rebase -s; moves selected revisions and all descendants", "jj rebase -s，移动所选及其全部后代"},
		{"drop.act.insert_after", "Insert after target", "插入到目标之后"},
		{"drop.act.insert_after.hint", "jj rebase -A; target's children become children of source", "jj rebase -A，目标原有子节点改挂到所选之下"},
		{"drop.act.insert_before", "Insert before target", "插入到目标之前"},
		{"drop.act.insert_before.hint", "jj rebase -B; places selected revisions right before target", "jj rebase -B，插入到目标修订之前"},
		{"drop.act.squash", "Squash into target", "压缩进目标"},
		{"drop.act.squash.hint", "jj squash --from … --into …", "jj squash --from … --into …"},
		{"drop.act.merge", "Create multi-parent merge with target", "与目标创建多父合并"},
		{"drop.act.merge.hint", "jj new <target> <sources…> (target is first parent)", "jj new 目标 源…（目标为第一父）"},
		{"drop.use_dest_msg", "Use destination description (-u)", "使用目标描述 (-u)"},
		{"drop.skip_emptied", "Skip revisions that become empty (--skip-emptied)", "跳过变为空的修订 (--skip-emptied)"},
		{"drop.merge_desc", "Merge description (optional)", "合并说明（可选）"},
		{"drop.confirm", "Run", "执行"},
		{"merge.selected_n", "%d revisions selected:", "已多选 %d 条记录："},
		{"merge.selected_n_btn", "Merge as N-parent change", "多父合并 (jj new …)"},
	} {
		enMessages[msg[0]] = msg[1]
		zhHansMessages[msg[0]] = msg[2]
	}
}
