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
	if opt.LeadingIcon == nil {
		inp := ui.TextInput(value)
		inp.Style(s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Padding(t.Space(2), t.Space(2.5))
		}))
		return inp
	}

	var inp *ui.TextInputElement
	wrap := ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.FocusWithin(s.BorderWidth(1.5), s.BorderColor(s.Palette.Focus)),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(
				s.Padding(0, t.Space(2)),
				s.Gap(t.Space(1.5)),
				s.Radius(t.Radius),
			)
		}),
	)
	wrap.Children(func() {
		ui.Icon(opt.LeadingIcon).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		inp = ui.TextInputBase(value)
		inp.Key("input").FocusRing(false).Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Padding(t.Space(1.25), 0)
			}),
		)
	})
	return inp
}

// TextArea 创建多行文本输入区，返回具体类型 *ui.TextAreaElement。
func TextArea(value *ui.Signal[string]) *ui.TextAreaElement {
	return ui.TextArea(value)
}
