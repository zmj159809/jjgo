package uikit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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

func badgeColors(t *ui.Theme, tone BadgeTone) (bg, border, fg s.Color) {
	switch tone {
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
	if !t.Dark && tone != BadgeNeutral {
		fg = fg.Mix(t.Text, 0.22)
	}
	return bg, border, fg
}

// Badge 创建圆角胶囊状语义徽章。
func Badge[V ui.StringValue](label V, opts ...BadgeOptions) ui.Element {
	var opt BadgeOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	c := ui.Current()
	fgColor := func() s.Color {
		_, _, fg := badgeColors(c.Theme(), opt.Tone)
		return fg
	}
	return ui.Row().Style(
		s.NoShrink(true),
		s.Align(s.Center),
		s.Radius(999),
		s.BorderWidth(1),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			bg, border, fg := badgeColors(t, opt.Tone)
			return s.Of(
				s.Gap(t.Space(1)),
				s.Padding(t.Space(0.5), t.Space(2)),
				s.Background(bg),
				s.BorderColor(border),
				s.TextColor(fg),
			)
		}),
	).Children(func() {
		if opt.Icon != nil {
			ui.Icon(opt.Icon).Style(s.Width(11), s.Height(11), s.TextColor(fgColor), s.NoShrink(true))
		}
		ui.Text(label).Style(s.FontSize(11), s.SingleLine(true), s.TextColor(fgColor))
	})
}
