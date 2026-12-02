package i18n

func init() {
	for _, m := range [][3]string{
		{"files.action.add", "Add…", "新建…"},
		{"files.action.new_file", "New File…", "新建文件…"},
		{"files.action.new_folder", "New Folder…", "新建文件夹…"},
		{"files.action.name", "Name", "名称"},
		{"files.action.create_in", "Create in: %s", "新建位置：%s"},
		{"files.action.create", "Create", "新建"},
		{"files.action.copy", "Copy", "复制"},
		{"files.action.paste", "Paste into This Folder", "粘贴到此处"},
		{"files.action.copy_path", "Copy Absolute Path", "复制完整路径"},
		{"files.action.reveal", "Open in File Manager", "在资源管理器中打开"},
		{"files.action.edit", "Open with System Editor", "使用系统编辑器打开"},
		{"files.action.copied", "Copied %s; right-click the destination folder to paste.", "已复制 %s；右键目标文件夹即可粘贴。"},
	} {
		enMessages[m[0]] = m[1]
		zhHansMessages[m[0]] = m[2]
	}
}
