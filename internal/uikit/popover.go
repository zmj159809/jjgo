package uikit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Popover 在 anchor 附近渲染可由点击外部或 Escape 关闭的浮层面板。
func Popover(anchor ui.Element, open *ui.Signal[bool], fn func(panel ui.Element), place ...ui.Placement) {
	c := ui.Current()
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		panel.Style(
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.32)}),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Of(
					s.Radius(min(t.Radius+2, 12)),
					s.Padding(t.Space(2)),
					s.Gap(t.Space(1.5)),
				)
			}),
		)
		if fn != nil {
			fn(panel)
		}
	}, place...)
}
