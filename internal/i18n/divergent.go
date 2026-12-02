package i18n

func init() {
	for _, msg := range [][3]string{
		{"merge.open", "Resolve conflicts…", "解决冲突…"},
		{"div.keep", "Keep: %s (%s)", "保留：%s（%s）"},
		{"div.peer", "Other: %s (%s)", "另一版本：%s（%s）"},
		{"div.compare", "Compare forks", "对比分叉"},
		{"div.drop", "Discard other fork…", "丢弃另一分叉…"},
		{"div.stale", "Repository changed. Refresh and compare the forks again before discarding.", "仓库已变化。请刷新并重新对比分叉后再丢弃。"},
	} {
		enMessages[msg[0]] = msg[1]
		zhHansMessages[msg[0]] = msg[2]
	}
}
