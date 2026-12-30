package uikit

import "github.com/egoist/mygo/ui"

// Checkbox 创建绑定信号 checked 的复选框并附带文本标签。
func Checkbox(checked *ui.Signal[bool], label string) ui.Element {
	return ui.Checkbox(checked, label)
}
