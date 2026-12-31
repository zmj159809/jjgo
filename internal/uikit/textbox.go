package uikit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TextInputOptions 配置单行文本输入框的可选前置图标。
type TextInputOptions struct {
	LeadingIcon *ui.SVG
}

// TextInput 创建单行文本输入框，返回具体类型 *ui.TextInputElement，
// 以便调用方在 .Style(...) 之前继续链式调用 Placeholder / OnSubmit / ReadOnly / Password 等专属方法。
func TextInput(value *ui.Signal[string], opts ...TextInputOptions) *ui.TextInputElement {
	var opt TextInputOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	c := ui.Current()
	inp := ui.TextInput(value)
	if opt.LeadingIcon == nil {
		inp.Style(s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Padding(t.Space(2), t.Space(2.5))
		}))
		return inp
	}

	const iconSize float32 = 14
	inp.Style(s.Dynamic(func() s.Attr {
		t := c.Theme()
		leftPad := t.Space(2) + iconSize + t.Space(1.5)
		return s.Padding(t.Space(2), t.Space(2.5), t.Space(2), leftPad)
	}))
	inp.DrawOver(func(p *ui.Painter, r ui.Rect) {
		t := p.Theme()
		ix := r.X + t.Space(2)
		iy := r.Y + (r.H-iconSize)*0.5
		p.Icon(opt.LeadingIcon, ui.Rect{X: ix, Y: iy, W: iconSize, H: iconSize}, t.TextMuted)
	})
	return inp
}

// TextArea 创建多行文本输入区，返回具体类型 *ui.TextAreaElement。
func TextArea(value *ui.Signal[string]) *ui.TextAreaElement {
	return ui.TextArea(value)
}
