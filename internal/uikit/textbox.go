package uikit

import "github.com/egoist/mygo/ui"

// TextBoxOptions 配置文本框的多行模式与可选前置图标。
type TextBoxOptions struct {
	Multiline   bool
	LeadingIcon *ui.SVG
}

// TextBox 创建单行或多行文本输入框并返回可继续链式配置的输入元素。
// 当设置 LeadingIcon 且为单行模式时，外层容器承载边框与图标，返回值仍为实际输入元素。
func TextBox(c *ui.Context, value *string, opts TextBoxOptions) ui.Element {
	if opts.Multiline {
		return ui.TextArea(c, value)
	}
	if opts.LeadingIcon == nil {
		t := c.Theme()
		return ui.TextInput(c, value).Padding(t.Space(2), t.Space(2.5))
	}

	t := c.Theme()
	var inp ui.Element
	wrap := ui.Row(c).FillWidth().AlignItems(ui.Center).
		Padding(0, t.Space(2)).Gap(t.Space(1.5)).
		Radius(t.Radius).Background(t.Surface).Border(1, t.Border)
	wrap.Children(func() {
		ui.Icon(c, opts.LeadingIcon).Size(14, 14).TextColor(t.TextMuted).Shrink(0)
		inp = ui.TextInputBase(c.Key("input"), value).
			Grow(1).MinWidth(0).Padding(t.Space(1.25), 0).FocusRing(false)
	})
	if inp.Focused() {
		wrap.Border(1.5, t.Focus)
	}
	return inp
}
