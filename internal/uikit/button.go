package uikit

import "github.com/egoist/mygo/ui"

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
// 当 label 非空时自动渲染单行标签文本；label 为空时由调用方通过 Children 自定义内容。
func Button(c *ui.Context, label string, variant ButtonVariant) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c)
	b.Row().Center().Gap(t.Space(1.5)).Padding(t.Space(1.5), t.Space(3.5)).Radius(t.Radius)

	var base, hover, pressed, fg, border ui.Color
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
		base, hover, pressed, fg, border = ui.Transparent, t.SurfaceHover, t.SurfacePressed, t.Text, t.Border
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
			border = t.Border.Alpha(0.85)
			fg = t.Accent
		}
	default: // ButtonGhost
		base, hover, pressed, fg = ui.Transparent, t.SurfaceHover, t.SurfacePressed, t.Text
	}

	bg := base
	if b.Pressed() {
		bg = pressed
	} else if b.Hovered() {
		bg = hover
	}
	b.Background(bg).TextColor(fg)
	if border.A > 0 {
		b.Border(1, border)
	}
	if label != "" {
		b.Label(label).Children(func() {
			ui.Text(c, label).SingleLine()
		})
	}
	return b
}
