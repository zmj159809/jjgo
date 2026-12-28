package uiapp

import (
	"runtime"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/theme"
)

const (
	panelRadius = theme.PanelRadius
	pillRadius  = float32(14)
	barRadius   = float32(17)
)

func (a *App) isLiquidGlass() bool {
	return a.theme.Chrome == theme.ChromeLiquidGlass
}

func (a *App) effectiveWindowBackdrop() theme.WindowBackdrop {
	if a.reduceTransparency {
		return theme.BackdropNone
	}
	mode := theme.Resolve(a.cfg.ThemeID, true).EffectiveBackdrop(a.cfg.WindowBackdrop)
	// Linux 的材质偏好在其他平台使用默认系统材质。
	if !inWindowGlassSupported() && (mode == theme.BackdropSystem || mode == theme.BackdropInWindow) {
		return theme.BackdropTabbed
	}
	return mode
}

// Wayland 和 X11 只负责模糊，应用按主题加底色以保持文字对比度。
func windowBackdropTint(c *ui.Context) ui.Color {
	if c.Vibrancy() {
		return ui.Transparent
	}
	return c.Theme().Background.Alpha(0.64)
}

func inWindowGlassSupported() bool {
	return runtime.GOOS != "windows" && runtime.GOOS != "darwin"
}

// glassChrome 报告当前帧 chrome 是否处于液态玻璃态（面板不再画不透明底色）：液态玻璃主题、
// 窗口背景材质未设为关闭、用户未开启降低透明度，且当前环境画得出玻璃（有系统材质，或可自绘窗口内玻璃）。
func (a *App) glassChrome(c *ui.Context) bool {
	if !a.isLiquidGlass() ||
		a.effectiveWindowBackdrop() == theme.BackdropNone ||
		c.Preferences().ReduceTransparency {
		return false
	}
	return c.Vibrancy() || inWindowGlassSupported()
}

// UsesWindowBackdrop 表示窗口背景由桌面合成器或系统原生材质提供。
func (a *App) UsesWindowBackdrop(c *ui.Context) bool {
	return a.glassChrome(c) && (c.Vibrancy() || a.desktopBlurActive)
}

// InWindowGlass 在显式选择窗口内玻璃或桌面无法提供模糊时使用自绘壁纸。
func (a *App) InWindowGlass(c *ui.Context) bool {
	return a.glassChrome(c) && !c.Vibrancy() && !a.desktopBlurActive
}

func (a *App) applyGlassPanel(c *ui.Context, el ui.Element, opaque ui.Color) ui.Element {
	switch {
	case a.UsesWindowBackdrop(c):
		return el
	case a.InWindowGlass(c):
		return el.Background(ui.Transparent).Material(glass.Glass{
			Style:   glass.Regular,
			Tint:    a.glassTint(false),
			Clarity: a.theme.GlassClarity,
		})
	default:
		return el.Background(opaque)
	}
}

// paintInWindowGlassWallpaper 在窗口根元素最底层铺一层柔和壁纸，作为窗口内液态玻璃的底。
// 颜色随主题深浅切换。
func paintInWindowGlassWallpaper(c *ui.Context) {
	dark := c.Theme().Dark
	c.Root().Children(func() {
		ui.Column(c).Key("glass-wallpaper").Absolute().Left(0).Top(0).Right(0).Bottom(0).
			PassThrough().ZIndex(-1).LinearGradient(inWindowWallpaperBase(dark)).Children(func() {
			for _, glow := range inWindowWallpaperGlows(dark) {
				ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough().RadialGradient(glow)
			}
		})
	})
}

// inWindowWallpaperBase 是窗口内壁纸的底色渐变（135° 对角，浅色清爽 / 深色沉稳）。
func inWindowWallpaperBase(dark bool) ui.LinearGradient {
	if dark {
		return ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{
			{Color: ui.RGBA(23, 28, 38, 255), At: 0},
			{Color: ui.RGBA(31, 26, 38, 255), At: 0.5},
			{Color: ui.RGBA(36, 28, 24, 255), At: 1},
		}}
	}
	return ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{
		{Color: ui.RGBA(220, 233, 251, 255), At: 0},
		{Color: ui.RGBA(238, 227, 247, 255), At: 0.45},
		{Color: ui.RGBA(251, 233, 221, 255), At: 0.8},
		{Color: ui.RGBA(228, 242, 236, 255), At: 1},
	}}
}

// inWindowWallpaperGlows 是壁纸上的几团柔和色晕，给玻璃材质提供可折射的明暗变化。
func inWindowWallpaperGlows(dark bool) []ui.RadialGradient {
	if dark {
		return []ui.RadialGradient{
			{Center: ui.Point{X: 0.12, Y: 0.08}, Radius: 640, Oklab: true, Stops: []ui.GradientStop{
				{Color: ui.RGBA(42, 76, 116, 180), At: 0},
				{Color: ui.RGBA(42, 76, 116, 0), At: 1},
			}},
			{Center: ui.Point{X: 0.92, Y: 0.12}, Radius: 560, Oklab: true, Stops: []ui.GradientStop{
				{Color: ui.RGBA(82, 54, 106, 170), At: 0},
				{Color: ui.RGBA(82, 54, 106, 0), At: 1},
			}},
			{Center: ui.Point{X: 0.85, Y: 0.92}, Radius: 680, Oklab: true, Stops: []ui.GradientStop{
				{Color: ui.RGBA(107, 67, 38, 150), At: 0},
				{Color: ui.RGBA(107, 67, 38, 0), At: 1},
			}},
		}
	}
	return []ui.RadialGradient{
		{Center: ui.Point{X: 0.12, Y: 0.08}, Radius: 640, Oklab: true, Stops: []ui.GradientStop{
			{Color: ui.RGBA(191, 216, 250, 215), At: 0},
			{Color: ui.RGBA(191, 216, 250, 0), At: 1},
		}},
		{Center: ui.Point{X: 0.92, Y: 0.12}, Radius: 560, Oklab: true, Stops: []ui.GradientStop{
			{Color: ui.RGBA(232, 199, 240, 180), At: 0},
			{Color: ui.RGBA(232, 199, 240, 0), At: 1},
		}},
		{Center: ui.Point{X: 0.85, Y: 0.92}, Radius: 680, Oklab: true, Stops: []ui.GradientStop{
			{Color: ui.RGBA(248, 210, 180, 200), At: 0},
			{Color: ui.RGBA(248, 210, 180, 0), At: 1},
		}},
	}
}

func (a *App) glassTint(backdropActive bool) ui.Color {
	if a.theme.Dark {
		return ui.RGBA(56, 56, 60, 0.40)
	}
	if backdropActive {
		// Over transparent DWM/AppKit regions the swap-chain pixel beneath glass is (0,0,0,0),
		// so Light mode uses a stronger white frost tint to keep capsules luminous and legible.
		return ui.RGBA(255, 255, 255, 0.78)
	}
	return ui.RGBA(255, 255, 255, 0.32)
}

func (a *App) styleCapsule(c *ui.Context, el ui.Element, radius float32, bg ui.Color, interactive bool) ui.Element {
	if a.isLiquidGlass() {
		return el.Background(ui.Transparent).Border(0, ui.Transparent).Radius(radius).Material(glass.Glass{
			Style:       glass.Regular,
			Tint:        a.glassTint(a.UsesWindowBackdrop(c)),
			Interactive: interactive,
			Clarity:     a.theme.GlassClarity,
		})
	}
	if interactive && !el.IsDisabled() {
		t := c.Theme()
		switch {
		case el.Pressed():
			bg = t.SurfacePressed
		case el.Hovered():
			bg = t.SurfaceHover
		}
	}
	return el.Background(bg).Border(1, a.theme.SubtleBorder).Radius(radius)
}

// SyncWindowBackdrop 强制将当前生效的窗口背景材质同步到原生窗口回调。
func (a *App) SyncWindowBackdrop() {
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
		a.desktopBlurActive = a.setDesktopBlur(want)
	} else {
		a.onBackdropSync(want)
	}
}
