package uikit

import "github.com/egoist/mygo/ui"

// Text 创建沿用当前主题排版与前景色的文本元素。
func Text[V ui.StringValue](v V) ui.Element {
	return ui.Text(v)
}

// Icon 渲染矢量图标；当传入静态 nil *ui.SVG 时返回 0x0 占位元素。
func Icon[V ui.SVGValue](svg V) ui.Element {
	if raw, ok := any(svg).(*ui.SVG); ok && raw == nil {
		return ui.Box()
	}
	return ui.Icon(svg)
}
