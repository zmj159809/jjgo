//go:build linux && !android && (amd64 || arm64)

package uiapp

import (
	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"
	"jjgo/internal/theme"
)

// MyGo 已在主线程全局加载 GTK 3。按需探测符号，兼容单后端 GTK 和旧版 libwayland。
func bindDesktopSymbol(name string, fn any) bool {
	addr, err := purego.Dlsym(purego.RTLD_DEFAULT, name)
	if err != nil || addr == 0 {
		return false
	}
	purego.RegisterFunc(fn, addr)
	return true
}

type desktopBlur interface {
	apply(theme.WindowBackdrop) bool
	close()
}

// BindDesktopBlur 只在窗口映射期间持有原生对象。GTK 重新显示时可能更换 wl_surface。
func (a *App) BindDesktopBlur(win *mygo.Window) {
	var backend desktopBlur
	refresh := func() {
		a.SyncWindowBackdrop()
		win.Invalidate()
	}
	attach := func() {
		if backend != nil {
			return
		}
		backend = newDesktopBlur(win.NativeHandle(), refresh)
		if backend != nil {
			a.setDesktopBlur = backend.apply
			refresh()
		}
	}
	detach := func() {
		if backend != nil {
			backend.close()
			backend = nil
			a.setDesktopBlur = nil
			a.desktopBlurActive = false
		}
	}
	if win.IsVisible() {
		attach()
	}
	win.OnShow(attach)
	win.OnHide(detach)
	win.OnClosed(detach)
}

func newDesktopBlur(gtkWindow uintptr, refresh func()) desktopBlur {
	var getWindow, getDisplay func(uintptr) uintptr
	var isType func(uintptr, uintptr) int32
	if gtkWindow == 0 || !bindDesktopSymbol("gtk_widget_get_window", &getWindow) ||
		!bindDesktopSymbol("gdk_window_get_display", &getDisplay) ||
		!bindDesktopSymbol("g_type_check_instance_is_a", &isType) {
		return nil
	}
	window := getWindow(gtkWindow)
	if window == 0 {
		return nil
	}
	display := getDisplay(window)
	var displayType func() uintptr
	if bindDesktopSymbol("gdk_wayland_display_get_type", &displayType) && isType(display, displayType()) != 0 {
		return newWaylandBlur(display, window, refresh)
	}
	if bindDesktopSymbol("gdk_x11_display_get_type", &displayType) && isType(display, displayType()) != 0 {
		return newX11Blur(window)
	}
	return nil
}

// 自动模式仅信任合成器明确公布的模糊能力。手动模式允许用户通过桌面规则模糊透明窗口。
func wantsDesktopBlur(mode theme.WindowBackdrop, advertised bool) bool {
	switch mode {
	case theme.BackdropNone, theme.BackdropInWindow:
		return false
	case theme.BackdropSystem:
		return true
	default:
		return advertised
	}
}

type x11Blur struct {
	window, screen, root, hint, cardinal uintptr
	composited                           func(uintptr) int32
	getProperty                          func(uintptr, uintptr, uintptr, uintptr, uintptr, int32, uintptr, uintptr, uintptr, uintptr) int32
	change                               func(uintptr, uintptr, uintptr, int32, int32, uintptr, int32)
	remove                               func(uintptr, uintptr)
	active                               bool
}

func newX11Blur(window uintptr) desktopBlur {
	x := &x11Blur{window: window}
	var screen, root func(uintptr) uintptr
	var atom func(string, int32) uintptr
	if !bindDesktopSymbol("gdk_window_get_screen", &screen) ||
		!bindDesktopSymbol("gdk_screen_is_composited", &x.composited) ||
		!bindDesktopSymbol("gdk_screen_get_root_window", &root) ||
		!bindDesktopSymbol("gdk_property_get", &x.getProperty) ||
		!bindDesktopSymbol("gdk_atom_intern", &atom) ||
		!bindDesktopSymbol("gdk_property_change", &x.change) ||
		!bindDesktopSymbol("gdk_property_delete", &x.remove) {
		return nil
	}
	x.screen = screen(window)
	x.root = root(x.screen)
	x.hint = atom("_KDE_NET_WM_BLUR_BEHIND_REGION", 0)
	x.cardinal = atom("CARDINAL", 0)
	return x
}

func (x *x11Blur) apply(mode theme.WindowBackdrop) bool {
	// KWin 在根窗口发布同名属性。只探测属性是否存在，不读取其内容。
	canComposite := wantsDesktopBlur(mode, true) && x.composited(x.screen) != 0
	enable := canComposite && (mode == theme.BackdropSystem || x.getProperty(x.root, x.hint, 0, 0, 4, 0, 0, 0, 0, 0) != 0)
	if enable != x.active {
		if enable {
			// 空的 CARDINAL 属性表示整个窗口，随窗口大小变化。
			x.change(x.window, x.hint, x.cardinal, 32, 0, 0, 0)
		} else {
			x.remove(x.window, x.hint)
		}
		x.active = enable
	}
	return enable
}

// X11 窗口销毁时一并移除其属性，OnClosed 时 GdkWindow 已失效。
func (x *x11Blur) close() {}
