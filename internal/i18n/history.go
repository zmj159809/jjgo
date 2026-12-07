package i18n

func init() {
	for key, text := range map[string][2]string{
		"evolution":     {"Change Evolution", "变更演化"},
		"file":          {"File History", "文件历史"},
		"blame":         {"File Blame", "文件逐行归属"},
		"diff":          {"File Diff", "文件差异"},
		"none":          {"No matching revisions", "没有匹配的版本"},
		"limited":       {"Showing the latest %d versions", "显示最近的 %d 个版本"},
		"predecessor":   {"Compare with predecessor", "与前一版本比较"},
		"first_version": {"This version has no recorded predecessor", "此版本没有记录的前一版本"},
		"too_large":     {"This result exceeds the preview limit", "结果超出预览大小限制"},
		"description":   {"Change description", "变更说明"},
		"file_missing":  {"The file does not exist in this revision", "该文件在此版本中不存在"},
		"no_lines":      {"The file is empty", "该文件为空"},
		"line":          {"Line", "行"},
		"content":       {"Contents", "内容"},
	} {
		enMessages["history."+key] = text[0]
		zhHansMessages["history."+key] = text[1]
	}
}
