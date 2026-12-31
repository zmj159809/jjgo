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
	cfg.WindowBackdrop = "mica"
	app := NewApp(Options{Config: cfg, Translator: i18n.NewTranslator(i18n.LocaleEn), EmbeddedHeader: true})
	t.Cleanup(func() {
		app.Close()
		app.WaitIdle()
	})
	advertised := false
	app.setDesktopBlur = func(mode theme.WindowBackdrop) bool {
		return wantsDesktopBlur(mode, advertised)
	}
	shell := newWindowShell(WindowShellOptions{
		Theme: app.ResolveFrameTheme, PaintBackground: app.PaintWindowBackground, Content: app.ViewContent,
	})
	if !shell.nativeOptions().Transparent {
		t.Fatal("Linux window must have an alpha channel")
	}
	ui.TakeTurn(t)
	tt := ui.NewTester(shell.View, 1280, 820)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	check := func(want bool) {
		t.Helper()
		tt.Frame()
		active := app.desktopBlurActiveSig.Peek()
		alpha := tt.Image().RGBAAt(640, 2).A
		if active != want || (want && (alpha == 0 || alpha == 255)) || (!want && alpha != 255) {
			t.Fatalf("mode %q, advertised %v: active=%v, titlebar alpha=%d, want desktop blur %v", app.cfg.WindowBackdrop, advertised, active, alpha, want)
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
	if backdropPreference(app.settingsDlg.WindowBackdrop) != "mica" {
		t.Fatal("Mica selection should survive a compositor fallback")
	}
	for _, step := range []struct {
		label  string
		active bool
	}{
		{"Acrylic", true}, {"In-Window Glass", false}, {"Opaque", false},
		{"Auto (Recommended)", false}, {"Mica", false}, {"Acrylic", true}, {"Cancel", false},
	} {
		if err := tt.Click(step.label); err != nil {
			t.Fatal(err)
		}
		if active := app.desktopBlurActiveSig.Peek(); active != step.active {
			t.Fatalf("after %s: desktop blur = %v", step.label, active)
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
	if !w.apply(theme.BackdropTabbed) || !w.apply(theme.BackdropAcrylic) || w.effect != 5 || len(requests) != 5 {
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

func TestX11BlurLifecycle(t *testing.T) {
	composited := true
	rootHintType := uint64(0)
	var (
		traps   int
		flushes int
		freed   []uintptr
		changes int
		removes int
		lastXID uint64
		lastTyp uint64
	)
	x := &x11Blur{
		display:  1,
		dpy:      2,
		root:     3,
		xid:      42,
		hint:     100,
		cardinal: 200,
		composited: func(uintptr) int32 {
			if composited {
				return 1
			}
			return 0
		},
		trapPush: func(uintptr) { traps++ },
		trapPop:  func(uintptr) { traps-- },
		getProperty: func(_ uintptr, w, prop uint64, _, _ int64, _ int32, _ uint64, actualType *uint64, _ *int32, _, _ *uint64, data *uintptr) int32 {
			if w != 3 || prop != 100 {
				t.Fatalf("unexpected root query: w=%d prop=%d", w, prop)
			}
			*actualType = rootHintType
			*data = 0xdead
			return 0 // Success even when actualType == None(0)
		},
		free: func(p uintptr) int32 {
			freed = append(freed, p)
			return 0
		},
		change: func(_ uintptr, w, prop, typ uint64, format, mode int32, data uintptr, nelements int32) int32 {
			if prop != 100 || format != 32 || mode != 0 || data != 0 || nelements != 0 {
				t.Fatalf("unexpected XChangeProperty args: prop=%d format=%d mode=%d data=%#x n=%d", prop, format, mode, data, nelements)
			}
			lastXID, lastTyp = w, typ
			changes++
			return 0
		},
		remove: func(_ uintptr, w, prop uint64) int32 {
			if w != 42 || prop != 100 {
				t.Fatalf("unexpected XDeleteProperty args: w=%d prop=%d", w, prop)
			}
			removes++
			return 0
		},
		flush: func(uintptr) int32 {
			flushes++
			return 0
		},
	}

	if x.apply(theme.BackdropTabbed) || changes != 0 || len(freed) != 1 || traps != 0 {
		t.Fatalf("absent root hint must not enable blur: changes=%d freed=%v traps=%d", changes, freed, traps)
	}
	rootHintType = 200
	if !x.apply(theme.BackdropMica) || changes != 1 || lastXID != 42 || lastTyp != 200 || flushes != 1 || traps != 0 {
		t.Fatalf("present root hint must enable blur: changes=%d xid=%d typ=%d flushes=%d traps=%d", changes, lastXID, lastTyp, flushes, traps)
	}
	if x.apply(theme.BackdropInWindow) || removes != 1 || flushes != 2 || traps != 0 {
		t.Fatalf("in-window mode must remove blur hint: removes=%d flushes=%d traps=%d", removes, flushes, traps)
	}
	rootHintType = 0
	if !x.apply(theme.BackdropAcrylic) || changes != 2 || flushes != 3 || traps != 0 {
		t.Fatalf("acrylic must enable blur when composited even without root hint: changes=%d flushes=%d traps=%d", changes, flushes, traps)
	}
	composited = false
	if x.apply(theme.BackdropAcrylic) || removes != 2 || flushes != 4 || traps != 0 {
		t.Fatalf("non-composited display must disable blur: removes=%d flushes=%d traps=%d", removes, flushes, traps)
	}
	if newDesktopBlur(0, func() {}) != nil {
		t.Fatal("zero GTK window handle must return nil")
	}
}
