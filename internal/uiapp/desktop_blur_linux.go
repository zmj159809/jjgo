//go:build linux && !android && (amd64 || arm64)

package uiapp

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"
	"jjgo/internal/theme"
)

// MyGo 1.0 已在主线程全局加载 GTK 4.14+（libgtk-4.so.1）。按需探测符号，
// 兼容单后端 GTK、缺失 libX11 和旧版 libwayland。
func bindDesktopSymbol(name string, fn any) bool {
	addr, err := purego.Dlsym(purego.RTLD_DEFAULT, name)
	if err != nil || addr == 0 {
		return false
	}
	purego.RegisterFunc(fn, addr)
	return true
}

func bindLibSymbol(lib uintptr, name string, fn any) bool {
	if lib != 0 {
		if addr, err := purego.Dlsym(lib, name); err == nil && addr != 0 {
			purego.RegisterFunc(fn, addr)
			return true
		}
	}
	return bindDesktopSymbol(name, fn)
}

var (
	x11LibOnce sync.Once
	x11Lib     uintptr
)

func openX11Lib() uintptr {
	x11LibOnce.Do(func() {
		if h, err := purego.Dlopen("libX11.so.6", purego.RTLD_NOW|purego.RTLD_LOCAL); err == nil {
			x11Lib = h
		}
	})
	return x11Lib
}

type desktopBlur interface {
	apply(theme.WindowBackdrop) bool
	close()
}

// BindDesktopBlur 只在窗口映射期间持有原生对象。GTK 重新显示时可能更换 wl_surface。
// 能力或模式变化通过 desktopBlurActiveSig 触发保留式绑定更新，不再调用 win.Invalidate()。
func (a *App) BindDesktopBlur(win *mygo.Window) {
	var backend desktopBlur
	refresh := func() {
		a.SyncWindowBackdrop()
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
			a.setDesktopBlurActive(false)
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
	var getNative, getSurface, getDisplay func(uintptr) uintptr
	var isType func(uintptr, uintptr) int32
	if gtkWindow == 0 || !bindDesktopSymbol("gtk_widget_get_native", &getNative) ||
		!bindDesktopSymbol("gtk_native_get_surface", &getSurface) ||
		!bindDesktopSymbol("gdk_surface_get_display", &getDisplay) ||
		!bindDesktopSymbol("g_type_check_instance_is_a", &isType) {
		return nil
	}
	native := getNative(gtkWindow)
	if native == 0 {
		return nil
	}
	surface := getSurface(native)
	if surface == 0 {
		return nil
	}
	display := getDisplay(surface)
	if display == 0 {
		return nil
	}
	var displayType func() uintptr
	if bindDesktopSymbol("gdk_wayland_display_get_type", &displayType) && isType(display, displayType()) != 0 {
		return newWaylandBlur(display, surface, refresh)
	}
	if bindDesktopSymbol("gdk_x11_display_get_type", &displayType) && isType(display, displayType()) != 0 {
		return newX11Blur(display, surface)
	}
	return nil
}

// 自动和云母需要合成器公布模糊能力。毛玻璃也允许桌面规则处理透明窗口。
func wantsDesktopBlur(mode theme.WindowBackdrop, advertised bool) bool {
	switch mode {
	case theme.BackdropNone, theme.BackdropInWindow:
		return false
	case theme.BackdropAcrylic:
		return true
	default:
		return advertised
	}
}

type x11Blur struct {
	display, dpy           uintptr
	root, xid              uint64
	hint, cardinal         uint64
	composited             func(display uintptr) int32
	trapPush               func(display uintptr)
	trapPop                func(display uintptr)
	getProperty            func(dpy uintptr, w, prop uint64, offset, length int64, del int32, reqType uint64, actualType *uint64, actualFormat *int32, nitems, bytesAfter *uint64, data *uintptr) int32
	change                 func(dpy uintptr, w, prop, typ uint64, format, mode int32, data uintptr, nelements int32) int32
	remove                 func(dpy uintptr, w, prop uint64) int32
	free                   func(data uintptr) int32
	flush                  func(dpy uintptr) int32
	active                 bool
}

func newX11Blur(display, surface uintptr) desktopBlur {
	lib := openX11Lib()
	x := &x11Blur{display: display}
	var getXDisplay, getXID func(uintptr) uintptr
	var atom func(display uintptr, name *byte) uint64
	var defaultRoot func(dpy uintptr) uint64
	if !bindDesktopSymbol("gdk_display_is_composited", &x.composited) ||
		!bindDesktopSymbol("gdk_x11_display_get_xdisplay", &getXDisplay) ||
		!bindDesktopSymbol("gdk_x11_surface_get_xid", &getXID) ||
		!bindDesktopSymbol("gdk_x11_get_xatom_by_name_for_display", &atom) ||
		!bindDesktopSymbol("gdk_x11_display_error_trap_push", &x.trapPush) ||
		!bindDesktopSymbol("gdk_x11_display_error_trap_pop_ignored", &x.trapPop) ||
		!bindLibSymbol(lib, "XDefaultRootWindow", &defaultRoot) ||
		!bindLibSymbol(lib, "XGetWindowProperty", &x.getProperty) ||
		!bindLibSymbol(lib, "XChangeProperty", &x.change) ||
		!bindLibSymbol(lib, "XDeleteProperty", &x.remove) ||
		!bindLibSymbol(lib, "XFree", &x.free) ||
		!bindLibSymbol(lib, "XFlush", &x.flush) {
		return nil
	}
	x.dpy = getXDisplay(display)
	x.xid = uint64(getXID(surface))
	if x.dpy == 0 || x.xid == 0 {
		return nil
	}
	x.root = defaultRoot(x.dpy)
	x.hint = atom(display, wlString("_KDE_NET_WM_BLUR_BEHIND_REGION"))
	x.cardinal = atom(display, wlString("CARDINAL"))
	if x.root == 0 || x.hint == 0 || x.cardinal == 0 {
		return nil
	}
	return x
}

func (x *x11Blur) hasBlurHint() bool {
	var actualType, nitems, bytesAfter uint64
	var actualFormat int32
	var data uintptr
	x.trapPush(x.display)
	// XGetWindowProperty 在属性不存在时也返回 Success(0)，需通过 actualType != None(0) 判断是否存在。
	status := x.getProperty(x.dpy, x.root, x.hint, 0, 4, 0, 0, &actualType, &actualFormat, &nitems, &bytesAfter, &data)
	x.trapPop(x.display)
	if data != 0 {
		x.free(data)
	}
	return status == 0 && actualType != 0
}

func (x *x11Blur) apply(mode theme.WindowBackdrop) bool {
	// KWin 在根窗口发布同名属性。只探测属性是否存在，不读取其内容。
	canComposite := wantsDesktopBlur(mode, true) && x.composited(x.display) != 0
	enable := canComposite && (mode == theme.BackdropAcrylic || x.hasBlurHint())
	if enable != x.active {
		x.trapPush(x.display)
		if enable {
			// 空的 CARDINAL 属性表示整个窗口，随窗口大小变化（PropModeReplace = 0）。
			x.change(x.dpy, x.xid, x.hint, x.cardinal, 32, 0, 0, 0)
		} else {
			x.remove(x.dpy, x.xid, x.hint)
		}
		x.flush(x.dpy)
		x.trapPop(x.display)
		x.active = enable
	}
	return enable
}

// X11 窗口销毁时一并移除其属性，OnClosed 时 GdkSurface/XID 可能已失效。
func (x *x11Blur) close() {}
