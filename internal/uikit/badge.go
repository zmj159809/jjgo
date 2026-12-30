package uikit

import "github.com/egoist/mygo/ui"

// BadgeTone 表示徽章的语义色调。
type BadgeTone uint8

const (
	BadgeNeutral BadgeTone = iota
	BadgeAccent
	BadgeSuccess
	BadgeWarning
	BadgeDanger
)

// BadgeOptions 配置徽章的色调与可选前置图标。
type BadgeOptions struct {
	Tone BadgeTone
	Icon *ui.SVG
}

// Badge 创建圆角胶囊状语义徽章。
func Badge(c *ui.Context, label string, opts ...BadgeOptions) ui.Element {
	var opt BadgeOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	t := c.Theme()
	var bg, border, fg ui.Color
	switch opt.Tone {
	case BadgeAccent:
		bg = t.Accent.Alpha(0.14)
		border = t.Accent.Alpha(0.30)
		fg = t.Accent
	case BadgeSuccess:
		bg = t.Success.Alpha(0.14)
		border = t.Success.Alpha(0.30)
		fg = t.Success
	case BadgeWarning:
		bg = t.Warning.Alpha(0.15)
		border = t.Warning.Alpha(0.32)
		fg = t.Warning
	case BadgeDanger:
		bg = t.Danger.Alpha(0.14)
		border = t.Danger.Alpha(0.32)
		fg = t.Danger
	default: // BadgeNeutral
		bg = t.SurfaceHover.Alpha(0.85)
		border = t.Border.Alpha(0.75)
		fg = t.TextMuted
	}
	if !t.Dark && opt.Tone != BadgeNeutral {
		fg = fg.Mix(t.Text, 0.22)
	}
	return ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(t.Space(1)).
		Padding(t.Space(0.5), t.Space(2)).Radius(999).
		Background(bg).Border(1, border).TextColor(fg).
		Children(func() {
			if opt.Icon != nil {
				ui.Icon(c, opt.Icon).Size(11, 11).TextColor(fg).Shrink(0)
			}
			ui.Text(c, label).FontSize(11).SingleLine().TextColor(fg)
		})
}
