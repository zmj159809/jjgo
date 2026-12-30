package uikit

import "github.com/egoist/mygo/ui"

// Popover 在 anchor 附近渲染可由点击外部或 Escape 关闭的浮层面板。
func Popover(c *ui.Context, anchor ui.Element, open *bool, fn func(panel ui.Element)) ui.Element {
	t := c.Theme()
	return ui.PopoverBase(c, anchor, open, func(panel ui.Element) {
		panel.Background(t.Surface).Border(1, t.Border).
			Radius(min(t.Radius+2, 12)).Padding(t.Space(2)).Gap(t.Space(1.5)).
			Shadow(0, 14, 36, 0, ui.RGBA(0, 0, 0, 0.32))
		if fn != nil {
			fn(panel)
		}
	})
}
