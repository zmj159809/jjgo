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
	if a.reduceTransparency {
		return theme.BackdropNone
	}
	return theme.Resolve(a.cfg.ThemeID, true).EffectiveBackdrop(backdropPreference(a.cfg.WindowBackdrop))
}

// frameBackdrop 只使用当前帧的主题和实际可用的材质。系统能力变化时保留用户的选择。
func (a *App) frameBackdrop(c *ui.Context) theme.WindowBackdrop {
	mode := a.theme.WindowBackdrop
	if mode == theme.BackdropNone || mode == theme.BackdropInWindow || c.Vibrancy() || a.desktopBlurActive {
		return mode
	}
	if runtime.GOOS == "darwin" {
		return theme.BackdropNone
	}
	return theme.BackdropInWindow
}

func (a *App) glassChrome(c *ui.Context) bool {
	return a.frameBackdrop(c) != theme.BackdropNone
}

// macOS 的「仅窗口内玻璃」保留玻璃控件，Windows 和 Linux 的「不透明」使用纯色控件。
func (a *App) glassControls(c *ui.Context) bool {
	if runtime.GOOS == "darwin" {
		return a.theme.Chrome == theme.ChromeLiquidGlass && !a.reduceTransparency
	}
	return a.glassChrome(c)
}

func (a *App) UsesWindowBackdrop(c *ui.Context) bool {
	mode := a.frameBackdrop(c)
	return mode != theme.BackdropNone && mode != theme.BackdropInWindow
}

// PaintWindowBackground 在原生窗口和独立视图中使用相同的底色和透光层次。
func (a *App) PaintWindowBackground(c *ui.Context) {
	mode := a.frameBackdrop(c)
	switch mode {
	case theme.BackdropNone:
		c.Root().Background(c.Theme().Background)
	case theme.BackdropInWindow:
		c.Root().Background(ui.Transparent)
		paintInWindowGlassWallpaper(c)
	default:
		c.Root().Background(windowBackdropTint(c.Theme(), mode))
	}
}

func windowBackdropTint(t *ui.Theme, mode theme.WindowBackdrop) ui.Color {
	if runtime.GOOS == "darwin" {
		return ui.Transparent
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

func (a *App) applyGlassPanel(c *ui.Context, el ui.Element, opaque ui.Color) ui.Element {
	switch a.frameBackdrop(c) {
	case theme.BackdropNone:
		return el.Background(opaque)
	case theme.BackdropInWindow:
		return el.Background(ui.Transparent).Material(glass.Glass{
			Style:   glass.Regular,
			Tint:    a.glassTint(false),
			Clarity: a.theme.GlassClarity,
		})
	default:
		return el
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
		// 浅色胶囊使用较强的白色染色，保持标题栏按钮清晰。
		return ui.RGBA(255, 255, 255, 0.78)
	}
	return ui.RGBA(255, 255, 255, 0.32)
}

func (a *App) styleCapsule(c *ui.Context, el ui.Element, radius float32, bg ui.Color, interactive bool) ui.Element {
	if a.glassControls(c) {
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
