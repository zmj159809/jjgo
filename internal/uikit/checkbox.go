package uikit

import "github.com/egoist/mygo/ui"

// Checkbox 创建绑定 *checked 的复选框并附带文本标签。
func Checkbox(c *ui.Context, checked *bool, label string) ui.Element {
	return ui.Checkbox(c, checked, label)
}
