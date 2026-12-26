package uiapp

import (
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
	return theme.Resolve(a.cfg.ThemeID, true).EffectiveBackdrop(a.cfg.WindowBackdrop)
}

// UsesWindowBackdrop 报告当前帧是否应保持窗口背景与侧栏透明以透出系统级背景材质。
func (a *App) UsesWindowBackdrop(c *ui.Context) bool {
	return a.isLiquidGlass() &&
		a.effectiveWindowBackdrop() != theme.BackdropNone &&
		c.Vibrancy() &&
		!c.Preferences().ReduceTransparency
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
	if a.onBackdropSync == nil {
		return
	}
	want := a.effectiveWindowBackdrop()
	if a.backdropSynced && a.syncedBackdrop == want {
		return
	}
	a.syncedBackdrop = want
	a.backdropSynced = true
	a.onBackdropSync(want)
}
