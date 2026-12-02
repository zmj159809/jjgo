package i18n

func init() {
	for key, text := range map[string][2]string{
		"launch": {"Import GitHub", "导入 GitHub"}, "source": {"owner/repo or GitHub HTTPS/SSH URL", "owner/repo 或 GitHub HTTPS/SSH 地址"}, "parent": {"Existing parent directory for the new clone", "新克隆仓库的上级目录"}, "choose": {"Choose folder", "选择目录"}, "pat": {"Optional PAT · otherwise use gh or saved PAT", "可选 PAT · 留空使用 gh 或已保存 PAT"}, "save": {"Remember PAT (Windows)", "记住 PAT（Windows）"}, "forget": {"Forget saved PAT", "忘记已保存 PAT"}, "search": {"Your repositories · optional name filter", "我的仓库 · 可按名称搜索"}, "browse": {"Browse / Search", "浏览 / 搜索"}, "private": {"private", "私有"}, "clone": {"Clone and open", "克隆并打开"}, "empty": {"No matching repositories", "未找到匹配仓库"}, "working": {"Working…", "处理中…"}, "updated": {"Saved credential updated", "已更新保存的凭据"},
	} {
		enMessages["gh."+key] = text[0]
		zhHansMessages["gh."+key] = text[1]
	}
}
