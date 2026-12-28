//go:build linux && !android && (amd64 || arm64)

package uiapp

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/theme"
)

func TestDesktopBlurPreviewAndCapabilityChanges(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.ThemeID = theme.ThemeLiquidGlassDark
	cfg.WindowBackdrop = "mica" // 从其他平台载入，默认按自动模式处理。
	app := NewApp(Options{Config: cfg, Translator: i18n.NewTranslator(i18n.LocaleEn), EmbeddedHeader: true})
	t.Cleanup(app.Close)
	advertised := false
	app.setDesktopBlur = func(mode theme.WindowBackdrop) bool {
		return wantsDesktopBlur(mode, advertised)
	}
	shell := newWindowShell(WindowShellOptions{
		Theme: app.ResolveFrameTheme, UseBackdrop: app.UsesWindowBackdrop,
		InWindowGlass: app.InWindowGlass, Content: app.ViewContent,
	})
	if !shell.nativeOptions().Transparent {
		t.Fatal("Linux window must have an alpha channel")
	}
	tt := ui.NewTester(shell.View, 1280, 820)
	check := func(want bool) {
		t.Helper()
		tt.Frame()
		alpha := tt.Image().RGBAAt(640, 2).A
		if app.desktopBlurActive != want || (want && (alpha == 0 || alpha == 255)) || (!want && alpha != 255) {
			t.Fatalf("mode %q, advertised %v: active=%v, titlebar alpha=%d, want desktop blur %v", app.cfg.WindowBackdrop, advertised, app.desktopBlurActive, alpha, want)
		}
	}
	app.SyncWindowBackdrop()
	check(false)
	advertised = true
	app.SyncWindowBackdrop()
	check(true)
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	check(false)
	tt.SetPreferences(ui.Preferences{})
	check(true)
	advertised = false
	app.SyncWindowBackdrop()
	check(false)

	tt.Key(ui.Ctrl, ui.KeyComma)
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if !app.backdropOptionActive("") {
		t.Fatal("imported Mica preference should select Auto")
	}
	for _, step := range []struct {
		label  string
		active bool
	}{
		{"System Blur", true}, {"In-Window Glass", false}, {"Opaque", false},
		{"Auto (Recommended)", false}, {"System Blur", true}, {"Cancel", false},
	} {
		if err := tt.Click(step.label); err != nil {
			t.Fatal(err)
		}
		if app.desktopBlurActive != step.active {
			t.Fatalf("after %s: desktop blur = %v", step.label, app.desktopBlurActive)
		}
	}
	if app.cfg.WindowBackdrop != "mica" {
		t.Fatalf("cancel restored %q", app.cfg.WindowBackdrop)
	}
}

func TestWaylandBlurLifecycle(t *testing.T) {
	var requests []uintptr
	w := &waylandBlur{manager: 1, compositor: 2, surface: 3, blur: true}
	w.marshal = func(proxy uintptr, opcode uint32, iface uintptr, version, flags uint32, args *uintptr) uintptr {
		requests = append(requests, proxy)
		switch proxy {
		case w.compositor:
			return 4
		case w.manager:
			if opcode == 1 {
				return 5
			}
		}
		return 0
	}
	if !w.apply(theme.BackdropTabbed) || !w.apply(theme.BackdropSystem) || w.effect != 5 || len(requests) != 5 {
		t.Fatalf("expected one shared effect, got %v, effect %d", requests, w.effect)
	}
	if w.apply(theme.BackdropInWindow) || w.effect != 0 || len(requests) != 6 || requests[5] != 5 {
		t.Fatalf("in-window glass must release the effect, got %v", requests)
	}
	if !w.apply(theme.BackdropTabbed) {
		t.Fatal("could not re-enable desktop blur")
	}
	w.releaseManager()
	if w.manager != 0 || w.effect != 0 || w.blur || w.apply(theme.BackdropTabbed) {
		t.Fatal("lost manager must disable automatic desktop blur")
	}
}
