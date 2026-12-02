package i18n

func init() {
	for _, m := range [][3]string{
		{"ops.snapshots.show", "Show Snapshots (%d)", "展示快照 (%d)"},
		{"ops.snapshots.hide", "Hide Snapshots (%d)", "隐藏快照 (%d)"},
		{"ops.snapshots.all_hidden", "All recorded operations are snapshots. Click Show Snapshots above to view them.", "当前记录均为快照操作，可点击上方「展示快照」查看。"},
	} {
		enMessages[m[0]] = m[1]
		zhHansMessages[m[0]] = m[2]
	}
}
