package uikit

import "github.com/egoist/mygo/ui"

// Text 创建沿用当前主题排版与前景色的文本元素。
func Text(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s)
}

// Icon 渲染矢量图标；当 svg 为空时返回空占位元素以避免异常。
func Icon(c *ui.Context, svg *ui.SVG) ui.Element {
	if svg == nil {
		return ui.Box(c)
	}
	return ui.Icon(c, svg)
}
