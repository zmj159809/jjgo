package i18n

func init() {
	for key, text := range map[string][2]string{
		"open":    {"Select Diff Hunks…", "选择差异块…"},
		"title":   {"Select Diff Hunks", "选择差异块"},
		"range":   {"Old line %d · New line %d", "旧文件第 %d 行 · 新文件第 %d 行"},
		"split":   {"Split Selected Hunks", "拆分选中的差异块"},
		"squash":  {"Squash into Parent", "压合到父变更"},
		"restore": {"Restore Selected Hunks", "还原选中的差异块"},
		"stale":   {"The repository changed. Reopen the diff to select hunks again.", "仓库已有更新。请重新打开差异并选择差异块。"},
		"draft":   {"Save the working-copy description before applying hunks.", "请先保存工作副本说明，再操作差异块。"},
		"message": {"Description for the split change (optional)", "拆分后的变更说明（可选）"},
	} {
		enMessages["partial."+key] = text[0]
		zhHansMessages["partial."+key] = text[1]
	}
}
