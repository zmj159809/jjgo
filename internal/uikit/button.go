package uikit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ButtonVariant 表示兼容层按钮的视觉变体。
type ButtonVariant uint8

const (
	ButtonPrimary ButtonVariant = iota
	ButtonSecondary
	ButtonOutline
	ButtonGhost
	ButtonToolbar
)

// Button 创建带主题样式的按钮。
// 当 label 为静态非空字符串或响应式文本值时自动渲染单行标签；传 "" 时由调用方通过 Children 自定义内容。
func Button[V ui.StringValue](label V, variant ButtonVariant) ui.Element {
	c := ui.Current()
	b := ui.ButtonBase().Style(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			var base, hover, pressed, fg, border s.Color
			switch variant {
			case ButtonPrimary:
				base, hover, pressed, fg = t.Accent, t.AccentHover, t.AccentPressed, t.AccentText
			case ButtonSecondary:
				if t.Dark {
					base, hover, pressed, fg = t.Surface, t.SurfaceHover, t.SurfacePressed, t.Text
				} else {
					base, hover, pressed, fg = t.Surface.Mix(t.Border, 0.25), t.SurfaceHover, t.SurfacePressed, t.Text
				}
			case ButtonOutline:
				base, hover, pressed, fg, border = s.Transparent, t.SurfaceHover, t.SurfacePressed, t.Text, t.Border
			case ButtonToolbar:
				if t.Dark {
					base = t.SurfaceHover
					hover = t.SurfacePressed
					pressed = t.SurfacePressed
					border = t.Border.Alpha(0.55)
					fg = t.Accent.Mix(t.Text, 0.48)
				} else {
					base = t.Surface
					hover = t.SurfaceHover
					pressed = t.SurfacePressed
					border = t.Accent.Mix(t.Border, 0.50)
					fg = t.Accent
				}
			default: // ButtonGhost
				base, hover, pressed, fg = s.Transparent, t.SurfaceHover, t.SurfacePressed, t.Text
			}
			attrs := []s.Attr{
				s.Gap(t.Space(1.5)),
				s.Padding(t.Space(1.5), t.Space(3.5)),
				s.Radius(t.Radius),
				s.Background(base),
				s.TextColor(fg),
				s.Hover(s.Background(hover)),
				s.Pressed(s.Background(pressed)),
			}
			if border.A > 0 {
				attrs = append(attrs, s.BorderWidth(1), s.BorderColor(border))
			}
			return s.Of(attrs...)
		}),
	)
	if str, ok := any(label).(string); !ok || str != "" {
		b.Label(label).Children(func() {
			ui.Text(label).Style(s.SingleLine(true))
		})
	}
	return b
}
