//go:build linux && !android && (amd64 || arm64)

package uiapp

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
	"jjgo/internal/theme"
)

var (
	waylandLibOnce sync.Once
	waylandLib     uintptr
)

func openWaylandLib() uintptr {
	waylandLibOnce.Do(func() {
		if h, err := purego.Dlopen("libwayland-client.so.0", purego.RTLD_NOW|purego.RTLD_LOCAL); err == nil {
			waylandLib = h
		}
	})
	return waylandLib
}

func waylandSymbolAddr(lib uintptr, name string) uintptr {
	if lib != 0 {
		if addr, err := purego.Dlsym(lib, name); err == nil && addr != 0 {
			return addr
		}
	}
	addr, err := purego.Dlsym(purego.RTLD_DEFAULT, name)
	if err != nil {
		return 0
	}
	return addr
}

// libwayland-client 的 wl_interface / wl_message ABI。协议描述符和监听表必须
// 在所有代理的整个生命周期内有效。wl_argument 在 64 位平台占一个机器字。
type wlInterface struct {
	name                 *byte
	version, methodCount int32
	methods              *wlMessage
	eventCount           int32
	events               *wlMessage
}

type wlMessage struct {
	name, signature *byte
	types           *uintptr
}

func wlString(s string) *byte { return &[]byte(s + "\x00")[0] }

const (
	managerName              = "ext_background_effect_manager_v1"
	wlDisplayGetRegistry     = 1
	wlRegistryBind           = 0
	wlCompositorCreateRegion = 1
	wlRegionAdd              = 1
	managerGetEffect         = 1
	effectSetBlurRegion      = 1
	capabilityBlur           = 1
	marshalDestroy           = 1
)

// 对应 wayland-scanner 从 ext-background-effect-v1.xml 生成的 v1 描述符。
// types 从每条消息的第一个参数开始，libwayland 也会在输出调试日志时读取它。
var (
	effectTypes    [4]uintptr
	effectRequests = [...]wlMessage{
		{wlString("destroy"), wlString(""), &effectTypes[0]},
		{wlString("set_blur_region"), wlString("?o"), &effectTypes[3]},
	}
	effectInterface = wlInterface{
		name: wlString("ext_background_effect_surface_v1"), version: 1,
		methodCount: int32(len(effectRequests)), methods: &effectRequests[0],
	}
	managerRequests = [...]wlMessage{
		{wlString("destroy"), wlString(""), &effectTypes[0]},
		{wlString("get_background_effect"), wlString("no"), &effectTypes[1]},
	}
	managerInterface = wlInterface{
		name: wlString(managerName), version: 1,
		methodCount: int32(len(managerRequests)), methods: &managerRequests[0],
		eventCount: 1, events: &wlMessage{wlString("capabilities"), wlString("u"), &effectTypes[0]},
	}
	registryListener = [...]uintptr{purego.NewCallback(onWaylandGlobal), purego.NewCallback(onWaylandGlobalRemove)}
	managerListener  = [...]uintptr{purego.NewCallback(onBlurCapabilities)}
	// GTK 主线程派发事件。用 registry 代理做索引，避免将 Go 对象交给 C 长期持有。
	waylandWindows = map[uintptr]*waylandBlur{}
)

type waylandBlur struct {
	registry, compositor, surface uintptr
	manager, effect               uintptr
	global                        uint32
	blur                          bool
	refresh                       func()
	marshal                       func(proxy uintptr, opcode uint32, iface uintptr, version, flags uint32, args *uintptr) uintptr
	listen                        func(proxy uintptr, listener *uintptr, data uintptr) int32
	destroyProxy                  func(uintptr)
	regionInterface               uintptr
}

func newWaylandBlur(display, surface uintptr, refresh func()) desktopBlur {
	libWL := openWaylandLib()
	w := &waylandBlur{refresh: refresh}
	var getDisplay, getCompositor, getSurface func(uintptr) uintptr
	if !bindDesktopSymbol("gdk_wayland_display_get_wl_display", &getDisplay) ||
		!bindDesktopSymbol("gdk_wayland_display_get_wl_compositor", &getCompositor) ||
		!bindDesktopSymbol("gdk_wayland_surface_get_wl_surface", &getSurface) ||
		!bindLibSymbol(libWL, "wl_proxy_marshal_array_flags", &w.marshal) ||
		!bindLibSymbol(libWL, "wl_proxy_add_listener", &w.listen) ||
		!bindLibSymbol(libWL, "wl_proxy_destroy", &w.destroyProxy) {
		return nil
	}
	wlDisplay := getDisplay(display)
	w.compositor, w.surface = getCompositor(display), getSurface(surface)
	registryInterface := waylandSymbolAddr(libWL, "wl_registry_interface")
	if effectTypes[1] == 0 {
		wlSurfaceIface := waylandSymbolAddr(libWL, "wl_surface_interface")
		wlRegionIface := waylandSymbolAddr(libWL, "wl_region_interface")
		if wlSurfaceIface == 0 || wlRegionIface == 0 {
			return nil
		}
		effectTypes = [4]uintptr{0, uintptr(unsafe.Pointer(&effectInterface)), wlSurfaceIface, wlRegionIface}
	}
	w.regionInterface = effectTypes[3]
	if w.surface == 0 || w.compositor == 0 || registryInterface == 0 || wlDisplay == 0 {
		return nil
	}
	// 借用 GTK 的连接与默认事件队列，异步等待 capabilities，避免嵌套 dispatch。
	w.registry = w.marshal(wlDisplay, wlDisplayGetRegistry, registryInterface, 1, 0, new(uintptr))
	if w.registry == 0 {
		return nil
	}
	if w.listen(w.registry, &registryListener[0], w.registry) != 0 {
		w.destroyProxy(w.registry)
		return nil
	}
	waylandWindows[w.registry] = w
	return w
}

func onWaylandGlobal(key, registry uintptr, id uint32, name *byte, version uint32) {
	w := waylandWindows[key]
	if w == nil || w.manager != 0 || version < 1 {
		return
	}
	if unix.BytePtrToString(name) != managerName {
		return
	}
	args := [...]uintptr{uintptr(id), uintptr(unsafe.Pointer(managerInterface.name)), 1, 0}
	w.manager = w.marshal(registry, wlRegistryBind, uintptr(unsafe.Pointer(&managerInterface)), 1, 0, &args[0])
	if w.manager != 0 {
		w.global = id
		if w.listen(w.manager, &managerListener[0], key) != 0 {
			w.releaseManager()
		}
	}
}

func onWaylandGlobalRemove(key, _ uintptr, id uint32) {
	if w := waylandWindows[key]; w != nil && w.global == id {
		w.releaseManager()
		w.refresh()
	}
}

func onBlurCapabilities(key, manager uintptr, flags uint32) {
	if w := waylandWindows[key]; w != nil && w.manager == manager {
		w.blur = flags&capabilityBlur != 0
		w.refresh()
	}
}

// destroy 请求均为 opcode 0，WL_MARSHAL_FLAG_DESTROY 同时释放客户端代理。
func (w *waylandBlur) destroy(proxy uintptr) {
	if proxy != 0 {
		w.marshal(proxy, 0, 0, 1, marshalDestroy, nil)
	}
}

func (w *waylandBlur) apply(mode theme.WindowBackdrop) bool {
	enable := wantsDesktopBlur(mode, w.blur)
	if !enable || !w.blur {
		w.destroy(w.effect)
		w.effect = 0
		return enable
	}
	if w.effect != 0 {
		return true
	}
	region := w.marshal(w.compositor, wlCompositorCreateRegion, w.regionInterface, 1, 0, new(uintptr))
	if region == 0 {
		return false
	}
	defer w.destroy(region)
	// 协议按 surface 实际大小裁剪区域，缩放和调整窗口大小无需重建。
	rect := [...]uintptr{0, 0, 1 << 24, 1 << 24}
	w.marshal(region, wlRegionAdd, 0, 1, 0, &rect[0])
	args := [...]uintptr{0, w.surface}
	w.effect = w.marshal(w.manager, managerGetEffect, uintptr(unsafe.Pointer(&effectInterface)), 1, 0, &args[0])
	if w.effect == 0 {
		return false
	}
	w.marshal(w.effect, effectSetBlurRegion, 0, 1, 0, &region)
	return true
}

func (w *waylandBlur) releaseManager() {
	w.destroy(w.effect)
	w.destroy(w.manager)
	w.effect, w.manager, w.global, w.blur = 0, 0, 0, false
}

func (w *waylandBlur) close() {
	delete(waylandWindows, w.registry)
	w.releaseManager()
	w.destroyProxy(w.registry)
}
