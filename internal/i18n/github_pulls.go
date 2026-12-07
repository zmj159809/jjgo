package i18n

func init() {
	for key, text := range map[string][2]string{
		"title":              {"GitHub Pull Requests", "GitHub 拉取请求"},
		"target":             {"Base repository", "目标仓库"},
		"no_remote":          {"Add a GitHub.com remote to browse pull requests.", "添加 GitHub.com 远端后可浏览拉取请求。"},
		"compose":            {"New Pull Request…", "新建拉取请求…"},
		"create":             {"Create on GitHub", "在 GitHub 上创建"},
		"refresh":            {"Refresh Pull Requests", "刷新拉取请求"},
		"previous":           {"Previous page", "上一页"},
		"next":               {"Next page", "下一页"},
		"empty":              {"No matching pull requests.", "没有符合条件的拉取请求。"},
		"filter":             {"Pull request state", "拉取请求状态"},
		"open":               {"Open", "打开"},
		"closed":             {"Closed", "已关闭"},
		"merged":             {"Merged", "已合并"},
		"all":                {"All", "全部"},
		"draft":              {"Draft", "草稿"},
		"details":            {"%s · %s · %s → %s", "%s · %s · %s → %s"},
		"browser":            {"Open on GitHub", "在 GitHub 上打开"},
		"checkout":           {"Check Out PR", "检出拉取请求"},
		"checked_out":        {"Created a working-copy change on the pull request head.", "已在拉取请求的最新提交上创建工作副本变更。"},
		"dirty_description":  {"Save the working-copy description before checking out a pull request.", "请先保存工作副本描述，再检出拉取请求。"},
		"checking":           {"Loading CI checks…", "正在加载 CI 检查…"},
		"checks":             {"CI · %d passed, %d pending, %d failed", "CI · %d 项通过，%d 项待完成，%d 项失败"},
		"checks_empty":       {"No CI checks reported.", "没有 CI 检查记录。"},
		"checks_unavailable": {"CI checks unavailable.", "无法读取 CI 检查。"},
		"checks_partial":     {"Partial results", "部分结果"},
		"head":               {"Select a pushed head branch", "选择已推送的源分支"},
		"no_branches":        {"Fetch a GitHub remote to load its pushed branches.", "请先拉取 GitHub 远端以加载已推送的分支。"},
		"base":               {"Base branch", "目标分支"},
		"subject":            {"Pull request title", "拉取请求标题"},
		"body":               {"Description", "描述"},
		"back":               {"Back to Pull Requests", "返回拉取请求列表"},
		"created":            {"Pull request #%d created. Open on GitHub", "已创建拉取请求 #%d。在 GitHub 上打开"},
	} {
		enMessages["pull."+key] = text[0]
		zhHansMessages["pull."+key] = text[1]
	}
	enMessages["toolbar.pulls"] = enMessages["pull.title"]
	zhHansMessages["toolbar.pulls"] = zhHansMessages["pull.title"]
}
