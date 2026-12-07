package i18n

func init() {
	for _, m := range [][3]string{
		{"log.truncated_hint", "Showing %d revisions — more available", "已显示前 %d 条提交，还有更早记录"},
		{"log.load_more", "Load +%d", "加载更多 (+%d)"},
		{"log.load_all", "Load All", "加载全部"},
	} {
		enMessages[m[0]] = m[1]
		zhHansMessages[m[0]] = m[2]
	}
}
