package i18n

func init() {
	for k, v := range map[string][2]string{
		"title":       {"Resolve conflict", "解决冲突"},
		"select":      {"Select a conflicted revision in Log.", "请从日志中选择冲突版本。"},
		"none":        {"JJ reports no conflicted paths in this revision.", "JJ 确认该版本没有冲突文件。"},
		"busy":        {"Waiting for JJ or merge tool…", "正在等待 JJ 或合并工具…"},
		"draft":       {"Save or discard this file’s draft first.", "请先保存或丢弃当前文件的合并草稿。"},
		"unsupported": {"Not a two-sided regular text-file conflict; manual merge unavailable.", "该冲突不是常规双侧文件冲突，不能在应用内合并。"},
		"confirmText": {"This is not @. Continuing runs jj edit on the selected revision and switches your working copy. Immutable revisions cannot be edited.", "所选版本不是 @。继续将执行 jj edit 并切换工作副本；不可变版本不能编辑。"},
		"confirmEdit": {"Switch working copy and edit", "确认切换工作副本并编辑"},
		"cancel":      {"Cancel", "取消"},
		"verified":    {"JJ confirmed resolved: %s", "JJ 已确认解决：%s"},
		"prevFile":    {"Previous file", "上一文件"},
		"nextFile":    {"Next file", "下一文件"},
		"discard":     {"Discard draft", "丢弃合并草稿"},
		"ours":        {"Whole file: ours", "整个文件：我方"},
		"theirs":      {"Whole file: theirs", "整个文件：对方"},
		"editor":      {"External editor", "外部编辑器"},
		"external":    {"Merge tool", "合并工具"},
		"prev":        {"Previous block", "上一冲突块"},
		"next":        {"Next block", "下一冲突块"},
		"position":    {"Block %d/%d · %d unresolved", "冲突块 %d/%d · %d 块待处理"},
		"complete":    {"Mark block complete", "确认本块结果"},
		"save":        {"Save and verify", "保存并验证"},
		"left":        {"Left (ours)", "左侧（我方）"},
		"right":       {"Right (theirs)", "右侧（对方）"},
		"result":      {"Result (editable)", "合并结果（可编辑）"},
		"acceptleft":  {"Accept left", "接受左侧"},
		"acceptright": {"Accept right", "接受右侧"}} {
		enMessages["conflict."+k] = v[0]
		zhHansMessages["conflict."+k] = v[1]
	}
}
