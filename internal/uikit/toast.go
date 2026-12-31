package uikit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	ToastSuccess = "success"
	ToastError   = "error"
	ToastInfo    = "info"
	ToastWarning = "warning"
)

// ToastPlacement 描述 Toast 通知层的停靠位置。
type ToastPlacement uint8

const (
	ToastTopEnd ToastPlacement = iota + 1
)

// Top 报告停靠位置是否位于窗口顶部。
func (p ToastPlacement) Top() bool {
	return p == ToastTopEnd
}

// ToastOptions 配置 Toast 视口的停靠位置与边缘避让距离（DIP）。
// 当 InsetFunc 非空时优先按响应式函数计算避让距离，否则使用静态 Inset。
type ToastOptions struct {
	Placement      ToastPlacement
	Inset          float32
	InsetFunc      func() float32
	CloseLabelFunc func() string
}

func (o ToastOptions) inset() float32 {
	if o.InsetFunc != nil {
		return o.InsetFunc()
	}
	return o.Inset
}

// Toasts 注册窗口级 Toast 通知视口（在视图挂载时调用一次）。
func Toasts(opts ToastOptions) {
	c := ui.Current()
	ui.ToastViewportBase(func(viewport ui.Element) {
		viewport.PassThrough(true).Style(
			s.Position(s.Absolute),
			s.Align(s.End),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				inset := opts.inset()
				if opts.Placement == ToastTopEnd {
					return s.Of(
						s.Top(inset),
						s.Right(t.Space(3)),
						s.Left(t.Space(3)),
						s.Justify(s.Start),
						s.Gap(t.Space(2)),
					)
				}
				return s.Of(
					s.Bottom(max(inset, t.Space(4))),
					s.Right(t.Space(3)),
					s.Left(t.Space(3)),
					s.Justify(s.End),
					s.Gap(t.Space(2)),
				)
			}),
		)
	}, func(ts ui.ToastParts) {
		accentColor := func() s.Color {
			return toastAccent(c.Theme(), ts.Type)
		}
		ts.Root.Style(
			s.Direction(s.Horizontal),
			s.Align(s.Center),
			s.MaxWidth(420),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.Shadow(s.BoxShadow{Y: 10, Blur: 28, Color: s.RGBA(0, 0, 0, 0.28)}),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				border := t.Border
				if ts.Type != "" {
					border = toastAccent(t, ts.Type).Alpha(0.45)
				}
				return s.Of(
					s.Gap(t.Space(2)),
					s.Padding(t.Space(2), t.Space(3)),
					s.Radius(t.Radius),
					s.BorderColor(border),
				)
			}),
		)
		ui.Box().Style(s.Width(3), s.Height(16), s.Radius(2), s.Background(accentColor), s.NoShrink(true))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			if ts.Title != "" {
				ui.Text(ts.Title).Style(s.FontSize(12.5), s.TextColor(s.Palette.Text))
			}
			if ts.Description != "" {
				ui.Text(ts.Description).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
			}
		})
		if ts.Action != "" {
			ts.ActionButton().Style(
				s.Background(s.Palette.SurfaceHover),
				s.TextColor(accentColor),
				s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Of(
						s.Padding(t.Space(0.75), t.Space(2)),
						s.Radius(max(t.Radius-3, 4)),
					)
				}),
			).Children(func() {
				ui.Text(ts.Action).Style(s.FontSize(12), s.SingleLine(true))
			})
		}
		closeLabel := func() string {
			if opts.CloseLabelFunc != nil {
				if lbl := opts.CloseLabelFunc(); lbl != "" {
					return lbl
				}
			}
			return "Close"
		}
		ts.CloseButton().Label(closeLabel).Style(
			s.Width(20),
			s.Height(20),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Radius(4),
			s.TextColor(s.Palette.TextMuted),
		).DrawOver(func(p *ui.Painter, r ui.Rect) {
			cx, cy := r.X+r.W*0.5, r.Y+r.H*0.5
			var path ui.Path
			path.MoveTo(cx-3.5, cy-3.5).LineTo(cx+3.5, cy+3.5)
			path.MoveTo(cx+3.5, cy-3.5).LineTo(cx-3.5, cy+3.5)
			p.StrokePath(&path, 1.3, p.Theme().TextMuted)
		})
	})
}

func toastAccent(t *ui.Theme, toastType string) s.Color {
	switch toastType {
	case ToastSuccess:
		return t.Success
	case ToastError:
		return t.Danger
	case ToastWarning:
		return t.Warning
	default:
		return t.Accent
	}
}
