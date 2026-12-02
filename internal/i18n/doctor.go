package i18n

func init() {
	for _, m := range [][3]string{
		{"title", "Doctor & Remotes", "仓库诊断与远端"}, {"warning", "⚠ Missing JJ identity", "⚠ JJ 身份配置缺失"}, {"identity", "Identity: %s <%s>", "当前身份：%s <%s>"},
		{"missing_name", `Missing user.name. Set it with: jj config set --repo user.name "Your Name"`, `未设置 user.name。请执行：jj config set --repo user.name "你的名字"`},
		{"missing_email", `Missing user.email. Set it with: jj config set --repo user.email "you@example.com"`, `未设置 user.email。请执行：jj config set --repo user.email "you@example.com"`},
		{"recheck", "Check identity again", "重新检查身份"}, {"remotes", "Configured remotes", "已配置的远端"}, {"new", "New remote…", "新建远端…"}, {"name", "Remote name", "远端名称"}, {"url", "URL or local path", "URL 或本地路径"}, {"add", "Add remote", "添加远端"}, {"set_url", "Update URL", "修改 URL"}, {"rename", "Rename remote", "重命名远端"}, {"remove", "Remove remote", "移除远端"}, {"remove_warning", "Removing this remote also forgets its remote bookmarks. The remote server is not changed.", "移除此远端也会忘记其远端书签，不会更改远端服务器。"}, {"saved", "Remote configuration updated", "远端配置已更新"}, {"close", "Close doctor", "关闭诊断"},
	} {
		enMessages["doctor."+m[0]] = m[1]
		zhHansMessages["doctor."+m[0]] = m[2]
	}
}
