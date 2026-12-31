package uikit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SelectMenu 封装保留式 ui.SelectParts 的弹层与条目构造。
type SelectMenu[T comparable] struct {
	parts *ui.SelectParts[T]
	c     *ui.Context
}

// Popup 渲染下拉选项面板并套用当前主题弹层样式。
func (m SelectMenu[T]) Popup(fn func(panel ui.Element), place ...ui.Placement) {
	if m.parts == nil {
		return
	}
	c := m.c
	m.parts.Popup(func(panel ui.Element) {
		panel.Style(
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.MaxHeight(260),
			s.Overflow(s.Clip),
			s.Shadow(s.BoxShadow{Y: 10, Blur: 28, Color: s.RGBA(0, 0, 0, 0.30)}),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Of(
					s.Radius(t.Radius),
					s.Padding(t.Space(1)),
					s.Gap(t.Space(0.5)),
				)
			}),
		)
		if fn != nil {
			ui.ScrollView().Style(
				s.Width(s.Fill),
				s.MaxHeight(244),
			).Children(func() {
				fn(panel)
			})
		}
	}, place...)
}

// Item 在 Popup 内创建一个可选条目，自动响应键盘/指针焦点高亮。
func (m SelectMenu[T]) Item(value T) ui.Element {
	if m.parts == nil {
		return ui.Element{}
	}
	c := m.c
	return m.parts.Item(value).Style(
		s.Align(s.Center),
		s.TextColor(s.Palette.Text),
		s.Focused(s.Background(s.Palette.Selection)),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(
				s.Padding(t.Space(1.25), t.Space(2)),
				s.Radius(max(t.Radius-2, 4)),
				s.Gap(t.Space(1.5)),
			)
		}),
	)
}

// Close 关闭当前打开的下拉选项弹层。
func (m SelectMenu[T]) Close() {
	if m.parts != nil {
		m.parts.Close()
	}
}

// Select 创建基于 ui.SelectBase 的泛型下拉选择器，返回 (触发器元素, 弹层构造器)。
func Select[T comparable](selected *ui.Signal[T]) (ui.Element, SelectMenu[T]) {
	return styleSelect(ui.SelectBase[T](selected))
}

// SelectOpen 创建由调用方控制开关信号的泛型下拉选择器。
func SelectOpen[T comparable](selected *ui.Signal[T], open *ui.Signal[bool]) (ui.Element, SelectMenu[T]) {
	return styleSelect(ui.SelectBaseOpen[T](selected, open))
}

func styleSelect[T comparable](parts *ui.SelectParts[T]) (ui.Element, SelectMenu[T]) {
	c := ui.Current()
	tr := parts.Trigger.Style(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.TextColor(s.Palette.Text),
		s.Background(s.Palette.Surface),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(
				s.Gap(t.Space(1.5)),
				s.Padding(t.Space(1.25), t.Space(6), t.Space(1.25), t.Space(2.5)),
				s.Radius(t.Radius),
			)
		}),
	)
	tr.DrawOver(func(p *ui.Painter, r ui.Rect) {
		cx := r.X + r.W - 12
		cy := r.Y + r.H*0.5
		var path ui.Path
		path.MoveTo(cx-4, cy-2).LineTo(cx, cy+2).LineTo(cx+4, cy-2)
		p.StrokePath(&path, 1.4, p.Theme().TextMuted)
	})
	return tr, SelectMenu[T]{parts: parts, c: c}
}
