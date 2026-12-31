package uiapp

import (
	"runtime"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/theme"
)

const (
	panelRadius = theme.PanelRadius
	pillRadius  = float32(14)
	barRadius   = float32(17)
)

// backdropPreference 将旧配置映射到当前平台的选项，预览和保存前保留原配置值。
func backdropPreference(value string) string {
	if runtime.GOOS == "darwin" {
		switch value {
		case "", string(theme.BackdropSystem), string(theme.BackdropInWindow):
			return string(theme.BackdropTabbed)
		}
	} else {
		switch value {
		case string(theme.BackdropTabbed):
			return ""
		case string(theme.BackdropSystem):
			return string(theme.BackdropAcrylic)
		}
	}
	return value
}

func (a *App) effectiveWindowBackdrop() theme.WindowBackdrop {
	if a.isReduceTransparency() {
		return theme.BackdropNone
	}
	return theme.Resolve(a.cfg.ThemeID, true).EffectiveBackdrop(backdropPreference(a.cfg.WindowBackdrop))
}

// frameBackdrop 只使用当前帧的主题和实际可用的材质。系统能力变化时保留用户的选择。
func (a *App) frameBackdrop() theme.WindowBackdrop {
	c := ui.Current()
	mode := a.currentTheme().WindowBackdrop
	if mode == theme.BackdropNone || mode == theme.BackdropInWindow || c.Vibrancy().Get() || a.isDesktopBlurActive() {
		return mode
	}
	if runtime.GOOS == "darwin" {
		return theme.BackdropNone
	}
	return theme.BackdropInWindow
}

func (a *App) glassChrome() bool {
	return a.frameBackdrop() != theme.BackdropNone
}

// macOS 的「仅窗口内玻璃」保留玻璃控件，Windows 和 Linux 的「不透明」使用纯色控件。
func (a *App) glassControls() bool {
	if runtime.GOOS == "darwin" {
		return a.currentTheme().Chrome == theme.ChromeLiquidGlass && !a.isReduceTransparency()
	}
	return a.glassChrome()
}

func (a *App) UsesWindowBackdrop() bool {
	mode := a.frameBackdrop()
	return mode != theme.BackdropNone && mode != theme.BackdropInWindow
}

// PaintWindowBackground 在原生窗口和独立视图中使用相同的底色和透光层次。
func (a *App) PaintWindowBackground() {
	c := ui.Current()
	c.Root().Style(s.Dynamic(func() s.Attr {
		mode := a.frameBackdrop()
		switch mode {
		case theme.BackdropNone:
			return s.Background(s.Palette.Background)
		case theme.BackdropInWindow:
			return s.Background(s.Transparent)
		default:
			return s.Background(windowBackdropTint(c.Theme(), mode))
		}
	}))
	ui.Show(func() bool {
		return a.frameBackdrop() == theme.BackdropInWindow
	}, func() {
		paintInWindowGlassWallpaper()
	})
}

func windowBackdropTint(t *ui.Theme, mode theme.WindowBackdrop) s.Color {
	if runtime.GOOS == "darwin" {
		return s.Transparent
	}
	// 自动档介于云母与毛玻璃之间。浅色底略厚，避免深色壁纸降低文字对比度。
	opacity := float32(0.72)
	switch mode {
	case theme.BackdropMica:
		opacity = 0.86
	case theme.BackdropAcrylic:
		opacity = 0.59
	}
	if !t.Dark {
		opacity += 0.06
	}
	return t.Background.Alpha(opacity)
}

type glassPanelKey struct {
	mode    theme.WindowBackdrop
	dark    bool
	clarity float32
}

func (a *App) applyGlassPanel(el ui.Element, opaque func() s.Color) {
	el.Style(s.Background(func() s.Color {
		if a.frameBackdrop() == theme.BackdropNone {
			return opaque()
		}
		return s.Transparent
	}))
	ui.Watch(func() glassPanelKey {
		cur := a.currentTheme()
		return glassPanelKey{mode: a.frameBackdrop(), dark: cur.Dark, clarity: cur.GlassClarity}
	}, func(k, _ glassPanelKey) {
		if k.mode == theme.BackdropInWindow {
			el.Material(glass.Glass{Style: glass.Regular, Tint: glassTint(k.dark, false), Clarity: k.clarity})
		} else {
			el.Material(nil)
		}
	})
}

// paintInWindowGlassWallpaper 在窗口根元素最底层铺一层柔和壁纸，作为窗口内液态玻璃的底。
// 颜色随主题深浅切换。
func paintInWindowGlassWallpaper() {
	c := ui.Current()
	ui.DynamicOn(func() bool { return c.Theme().Dark }, func(dark bool) {
		ui.Column().Key("glass-wallpaper").Style(
			s.Position(s.Absolute),
			s.Left(0),
			s.Top(0),
			s.Right(0),
			s.Bottom(0),
			s.ZIndex(-1),
			ui.GradientFill(inWindowWallpaperBase(dark)),
		).PassThrough(true).Children(func() {
			for _, glow := range inWindowWallpaperGlows(dark) {
				ui.Box().Style(
					s.Position(s.Absolute),
					s.Left(0),
					s.Top(0),
					s.Right(0),
					s.Bottom(0),
					ui.GradientFill(glow),
				).PassThrough(true)
			}
		})
	})
}

// inWindowWallpaperBase 是窗口内壁纸的底色渐变（135° 对角，浅色清爽 / 深色沉稳）。
func inWindowWallpaperBase(dark bool) ui.LinearGradient {
	if dark {
		return ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{
			{Color: s.RGBA(23, 28, 38, 1), At: 0},
			{Color: s.RGBA(31, 26, 38, 1), At: 0.5},
			{Color: s.RGBA(36, 28, 24, 1), At: 1},
		}}
	}
	return ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{
		{Color: s.RGBA(220, 233, 251, 1), At: 0},
		{Color: s.RGBA(238, 227, 247, 1), At: 0.45},
		{Color: s.RGBA(251, 233, 221, 1), At: 0.8},
		{Color: s.RGBA(228, 242, 236, 1), At: 1},
	}}
}

// inWindowWallpaperGlows 是壁纸上的几团柔和色晕，给玻璃材质提供可折射的明暗变化。
func inWindowWallpaperGlows(dark bool) []ui.RadialGradient {
	if dark {
		return []ui.RadialGradient{
			{Center: ui.Point{X: 0.12, Y: 0.08}, Radius: 640, Oklab: true, Stops: []ui.GradientStop{
				{Color: s.RGBA(42, 76, 116, 180.0/255.0), At: 0},
				{Color: s.RGBA(42, 76, 116, 0), At: 1},
			}},
			{Center: ui.Point{X: 0.92, Y: 0.12}, Radius: 560, Oklab: true, Stops: []ui.GradientStop{
				{Color: s.RGBA(82, 54, 106, 170.0/255.0), At: 0},
				{Color: s.RGBA(82, 54, 106, 0), At: 1},
			}},
			{Center: ui.Point{X: 0.85, Y: 0.92}, Radius: 680, Oklab: true, Stops: []ui.GradientStop{
				{Color: s.RGBA(107, 67, 38, 150.0/255.0), At: 0},
				{Color: s.RGBA(107, 67, 38, 0), At: 1},
			}},
		}
	}
	return []ui.RadialGradient{
		{Center: ui.Point{X: 0.12, Y: 0.08}, Radius: 640, Oklab: true, Stops: []ui.GradientStop{
			{Color: s.RGBA(191, 216, 250, 215.0/255.0), At: 0},
			{Color: s.RGBA(191, 216, 250, 0), At: 1},
		}},
		{Center: ui.Point{X: 0.92, Y: 0.12}, Radius: 560, Oklab: true, Stops: []ui.GradientStop{
			{Color: s.RGBA(232, 199, 240, 180.0/255.0), At: 0},
			{Color: s.RGBA(232, 199, 240, 0), At: 1},
		}},
		{Center: ui.Point{X: 0.85, Y: 0.92}, Radius: 680, Oklab: true, Stops: []ui.GradientStop{
			{Color: s.RGBA(248, 210, 180, 200.0/255.0), At: 0},
			{Color: s.RGBA(248, 210, 180, 0), At: 1},
		}},
	}
}

func glassTint(dark, backdropActive bool) s.Color {
	if dark {
		return s.RGBA(56, 56, 60, 0.40)
	}
	if backdropActive {
		// 浅色胶囊使用较强的白色染色，保持标题栏按钮清晰。
		return s.RGBA(255, 255, 255, 0.78)
	}
	return s.RGBA(255, 255, 255, 0.32)
}

type capsuleKey struct {
	controls bool
	backdrop bool
	dark     bool
	clarity  float32
}

func (a *App) capsuleStyle() capsuleKey {
	cur := a.currentTheme()
	return capsuleKey{a.glassControls(), a.UsesWindowBackdrop(), cur.Dark, cur.GlassClarity}
}

func (a *App) styleCapsule(k capsuleKey, el ui.Element, radius float32, bg s.Color, interactive bool) ui.Element {
	if k.controls {
		return el.Style(
			s.Background(s.Transparent),
			s.BorderWidth(0),
			s.BorderColor(s.Transparent),
			s.Radius(radius),
		).Material(glass.Glass{
			Style:       glass.Regular,
			Tint:        glassTint(k.dark, k.backdrop),
			Interactive: interactive,
			Clarity:     k.clarity,
		})
	}
	attrs := []s.Attr{
		s.Background(bg),
		s.BorderWidth(1),
		s.BorderColor(func() s.Color { return a.currentTheme().SubtleBorder }),
		s.Radius(radius),
	}
	if interactive {
		attrs = append(attrs,
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Pressed(s.Background(s.Palette.SurfacePressed)),
		)
	}
	return el.Style(attrs...)
}

// SyncWindowBackdrop 强制将当前生效的窗口背景材质同步到原生窗口回调。
func (a *App) SyncWindowBackdrop() {
	a.syncThemeConfig()
	a.backdropSynced = false
	a.syncWindowBackdrop()
}

func (a *App) syncWindowBackdrop() {
	if a.onBackdropSync == nil && a.setDesktopBlur == nil {
		return
	}
	want := a.effectiveWindowBackdrop()
	if a.backdropSynced && a.syncedBackdrop == want {
		return
	}
	a.syncedBackdrop = want
	a.backdropSynced = true
	if a.setDesktopBlur != nil {
		a.setDesktopBlurActive(a.setDesktopBlur(want))
	} else {
		a.onBackdropSync(want)
	}
}
