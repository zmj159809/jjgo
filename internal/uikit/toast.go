package uikit

import "github.com/egoist/mygo/ui"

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
type ToastOptions struct {
	Placement ToastPlacement
	Inset     float32
}

// Toasts 渲染窗口级 Toast 通知视口。
func Toasts(c *ui.Context, opts ToastOptions) ui.Element {
	t := c.Theme()
	return ui.ToastViewportBase(c, func(viewport ui.Element, toasts []ui.Toast) {
		if opts.Placement == ToastTopEnd {
			viewport.Top(opts.Inset).Right(t.Space(3)).Left(t.Space(3)).
				Justify(ui.Start).AlignItems(ui.End).Gap(t.Space(2))
		} else {
			viewport.Bottom(max(opts.Inset, t.Space(4))).Right(t.Space(3)).Left(t.Space(3)).
				Justify(ui.End).AlignItems(ui.End).Gap(t.Space(2))
		}
		for _, ts := range toasts {
			parts := ui.ToastBase(c, ts)
			accent := toastAccent(t, ts.Type)
			bg := t.Surface
			border := t.Border
			if ts.Type != "" {
				border = accent.Alpha(0.45)
			}
			parts.Root.Row().AlignItems(ui.Center).Gap(t.Space(2)).
				Padding(t.Space(2), t.Space(3)).Radius(t.Radius).
				MaxWidth(420).Background(bg).Border(1, border).
				Shadow(0, 10, 28, 0, ui.RGBA(0, 0, 0, 0.28)).
				Children(func() {
					ui.Box(c).Width(3).Height(16).Radius(2).Background(accent).Shrink(0)
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						if ts.Title != "" {
							ui.Text(c, ts.Title).FontSize(12.5).TextColor(t.Text)
						}
						if ts.Description != "" {
							ui.Text(c, ts.Description).FontSize(11.5).TextColor(t.TextMuted)
						}
					})
					if ts.Action != "" {
						parts.ActionButton().Padding(t.Space(0.75), t.Space(2)).Radius(max(t.Radius-3, 4)).
							Background(t.SurfaceHover).TextColor(accent).
							Children(func() {
								ui.Text(c, ts.Action).FontSize(12).SingleLine()
							})
					}
					parts.CloseButton().Label("Close").Size(20, 20).Center().Radius(4).TextColor(t.TextMuted).
						DrawOver(func(p *ui.Painter, r ui.Rect) {
							cx, cy := r.X+r.W*0.5, r.Y+r.H*0.5
							var path ui.Path
							path.MoveTo(cx-3.5, cy-3.5).LineTo(cx+3.5, cy+3.5)
							path.MoveTo(cx+3.5, cy-3.5).LineTo(cx-3.5, cy+3.5)
							p.StrokePath(&path, 1.3, t.TextMuted)
						})
				})
		}
	})
}

func toastAccent(t *ui.Theme, toastType string) ui.Color {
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
