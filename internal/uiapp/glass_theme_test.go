package uiapp

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/theme"
	"jjgo/internal/uikit"
)

type stubWindowShellHost struct {
	minimized, closed, invalidations int
	maximized                        bool
	title                            string
}

func (h *stubWindowShellHost) Invalidate()       { h.invalidations++ }
func (h *stubWindowShellHost) Minimize()         { h.minimized++ }
func (h *stubWindowShellHost) ToggleMaximize()   { h.maximized = !h.maximized }
func (h *stubWindowShellHost) IsMaximized() bool { return h.maximized }
func (h *stubWindowShellHost) Close()            { h.closed++ }
func (h *stubWindowShellHost) Title() string     { return h.title }

func assertNonFlatImage(t *testing.T, img *image.RGBA, label string) {
	t.Helper()
	if img == nil || img.Bounds().Empty() {
		t.Fatalf("%s: expected non-empty rendered image", label)
	}
	b := img.Bounds()
	first := img.RGBAAt(b.Min.X, b.Min.Y)
	seen := map[color.RGBA]struct{}{first: {}}
	stepX := max(1, b.Dx()/64)
	stepY := max(1, b.Dy()/64)
	for y := b.Min.Y; y < b.Max.Y; y += stepY {
		for x := b.Min.X; x < b.Max.X; x += stepX {
			seen[img.RGBAAt(x, y)] = struct{}{}
			if len(seen) >= 8 {
				return
			}
		}
	}
	t.Fatalf("%s: rendered frame lacks pixel variation (unique sampled colors=%d)", label, len(seen))
}

func TestUnifiedRoundedChromeAllViewsAndCompactToolbar(t *testing.T) {
	t.Parallel()

	for _, themeID := range []string{theme.ThemeLiquidGlassLight, theme.ThemeLiquidGlassDark, theme.ThemeJetBrainsDark} {
		t.Run(themeID, func(t *testing.T) {
			t.Parallel()
			ui.TakeTurn(t)
			q := &uiQueue{notify: make(chan struct{}, 1)}
			cfgPath := filepath.Join(t.TempDir(), "config.json")
			cfg := config.DefaultConfig()
			cfg.Locale = i18n.LocaleEn
			cfg.ThemeID = themeID

			app := NewApp(Options{
				ConfigPath: cfgPath,
				Config:     cfg,
				Translator: i18n.NewTranslator(i18n.LocaleEn),
				PostUI:     q.post,
			})
			tt := ui.NewTester(app.View, 1280, 820)
			defer tt.Close()
			defer assertCleanReactivity(t, tt)
			tt.SetVibrancy(true)
			defer func() {
				app.Close()
				app.WaitIdle()
				q.drain(tt)
			}()

			// Welcome view renders cleanly without a project toolbar.
			if !tt.HasText("Open a Jujutsu Repository") {
				t.Fatalf("missing welcome heading in %s: %q", themeID, tt.Texts())
			}
			assertNonFlatImage(t, tt.Image(), themeID+" welcome wide")

			repoDir := t.TempDir()
			if err := os.WriteFile(filepath.Join(repoDir, "hello.txt"), []byte("hello glass\n"), 0o600); err != nil {
				t.Fatalf("write test workspace file: %v", err)
			}
			p := attachTestProject(app, "p-glass", "glass-repo", repoDir, []jj.Revision{
				{
					ChangeID:           "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
					ChangeIDShort:      "aa",
					CommitID:           "1111111111111111111111111111111111111111",
					Parents:            []string{"2222222222222222222222222222222222222222"},
					Description:        "feat: liquid glass chrome",
					CurrentWorkingCopy: true,
				},
				{
					ChangeID:       "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
					ChangeIDShort:  "bb",
					CommitID:       "2222222222222222222222222222222222222222",
					Description:    "chore: base commit",
					LocalBookmarks: jj.RefList{"main"},
				},
			})
			p.Operations = []jj.Operation{
				{ID: "op-current-1234567890", Description: "describe commit", User: "dev@example.com", Time: "2026-04-12 10:00:00", Current: true},
				{ID: "op-prev-0987654321", Description: "new empty commit", User: "dev@example.com", Time: "2026-04-12 09:55:00"},
			}
			p.ConflictUI.loaded = true
			p.ConflictUI.rev = p.Revisions[0]
			tt.Frame()

			for _, size := range []struct {
				name string
				w, h int
			}{
				{"wide", 1280, 820},
				{"compact", 800, 700},
			} {
				tt.Resize(float32(size.w), float32(size.h))
				tt.Frame()

				for _, tab := range []struct {
					label string
					want  ViewKind
				}{
					{app.tr.T("toolbar.view.working"), ViewWorkingCopy},
					{app.tr.T("toolbar.view.compare"), ViewCompare},
					{app.tr.T("toolbar.view.ops"), ViewOperations},
					{app.tr.T("toolbar.view.files"), ViewFiles},
					{app.tr.T("toolbar.view.log"), ViewLog},
				} {
					if err := tt.Click(tab.label); err != nil {
						t.Fatalf("%s (%s): click floating toolbar tab %q: %v", themeID, size.name, tab.label, err)
					}
					if p.ActiveView != tab.want {
						t.Fatalf("%s (%s): ActiveView = %v, want %v", themeID, size.name, p.ActiveView, tab.want)
					}
					q.drain(tt)
					tt.Frame()
					assertNonFlatImage(t, tt.Image(), themeID+" "+size.name+" "+tab.label)
				}

				// Conflict view also renders with an opaque card surface.
				p.setActiveViewValue(ViewConflict)
				tt.Frame()
				if !tt.HasText(app.tr.T("conflict.none")) {
					t.Fatalf("%s (%s): conflict view missing empty notice, texts=%q", themeID, size.name, tt.Texts())
				}
				assertNonFlatImage(t, tt.Image(), themeID+" "+size.name+" conflict")

				// Verify wide vs compact floating toolbar geometry.
				logRect, okLog := tt.Find(app.tr.T("toolbar.view.log"))
				doctorLabel := app.tr.T("doctor.title")
				if p.DoctorUI.Identity != nil && !p.DoctorUI.Identity.Healthy() {
					doctorLabel = app.tr.T("doctor.warning")
				}
				docRect, okDoc := tt.Find(doctorLabel)
				if !okLog || !okDoc {
					t.Fatalf("%s (%s): missing toolbar controls log=%v doctor(%q)=%v", themeID, size.name, okLog, doctorLabel, okDoc)
				}
				if size.name == "compact" && logRect.Y <= docRect.Y {
					t.Fatalf("%s (compact): expected view switcher on second row below main row, log=%+v doctor=%+v", themeID, logRect, docRect)
				}
				if size.name == "wide" && logRect.Y >= docRect.Y+docRect.H {
					t.Fatalf("%s (wide): expected view switcher inline with main row, log=%+v doctor=%+v", themeID, logRect, docRect)
				}

				// Click floating glass Doctor capsule button and close its dialog.
				p.setActiveViewValue(ViewLog)
				tt.Frame()
				if err := tt.Click(doctorLabel); err != nil {
					t.Fatalf("%s (%s): click Doctor button %q: %v", themeID, size.name, doctorLabel, err)
				}
				if !p.DoctorUI.Open {
					t.Fatalf("%s (%s): Doctor dialog did not open", themeID, size.name)
				}
				assertNonFlatImage(t, tt.Image(), themeID+" "+size.name+" doctor")
				if err := tt.Click(app.tr.T("doctor.close")); err != nil {
					t.Fatalf("%s (%s): close Doctor dialog: %v", themeID, size.name, err)
				}
				if p.DoctorUI.Open {
					t.Fatalf("%s (%s): Doctor dialog did not close", themeID, size.name)
				}
				app.WaitIdle()
				q.drain(tt)
				tt.Frame()
			}
		})
	}
}

func TestWindowShellBackdropAndAccessibilityFallbacks(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)

	var synced []theme.WindowBackdrop
	q := &uiQueue{notify: make(chan struct{}, 1)}
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.DefaultConfig()
	cfg.Locale = i18n.LocaleEn
	cfg.ThemeID = theme.ThemeSystem

	tr := i18n.NewTranslator(i18n.LocaleEn)
	app := NewApp(Options{
		ConfigPath:     cfgPath,
		Config:         cfg,
		Translator:     tr,
		PostUI:         q.post,
		EmbeddedHeader: true,
		OnBackdropSync: func(b theme.WindowBackdrop) {
			synced = append(synced, b)
		},
	})
	shell := newWindowShell(WindowShellOptions{
		Title:           "jjgo",
		Width:           1280,
		Height:          820,
		MinWidth:        960,
		MinHeight:       640,
		StateKey:        "main",
		Translator:      tr,
		Theme:           app.ResolveFrameTheme,
		PaintBackground: app.PaintWindowBackground,
		HeaderLeading:   app.ViewHeaderLeading,
		HeaderActions:   app.ViewHeaderActions,
		Content:         app.ViewContent,
		Toasts:          uikit.ToastOptions{Placement: uikit.ToastTopEnd, Inset: 44},
	})
	host := &stubWindowShellHost{title: "jjgo"}
	shell.host = host

	// Verify native window options enable vibrancy at creation on Windows/macOS.
	native := shell.nativeOptions()
	if native.TitleBarStyle != mygo.TitleBarHidden || native.HideWindowButtons != (runtime.GOOS == "windows") {
		t.Fatalf("unexpected native window options: %+v", native)
	}
	if runtime.GOOS == "windows" && native.Vibrancy != mygo.VibrancyTabbed {
		t.Fatalf("Windows initial Vibrancy = %q, want %q", native.Vibrancy, mygo.VibrancyTabbed)
	}

	tt := ui.NewTester(shell.View, 1280, 820)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	defer func() {
		app.Close()
		app.WaitIdle()
		q.drain(tt)
	}()
	tt.SetVibrancy(true)
	tt.SetDark(true)

	// Transition 1: initial ThemeSystem -> BackdropNone, opaque titlebar background.
	if len(synced) != 1 || synced[0] != theme.BackdropNone {
		t.Fatalf("initial backdrop sync = %v, want [none]", synced)
	}
	if px := tt.Image().RGBAAt(640, 2); px.A != 255 {
		t.Fatalf("classic ThemeSystem titlebar pixel = %v, want opaque A=255", px)
	}

	// Transition 2: switch to ThemeLiquidGlass -> BackdropTabbed, tinted titlebar.
	app.setTheme(theme.ThemeLiquidGlass)
	tt.Frame()
	if len(synced) != 2 || synced[1] != theme.BackdropTabbed {
		t.Fatalf("after ThemeLiquidGlass sync = %v, want [none tabbed]", synced)
	}
	autoAlpha := tt.Image().RGBAAt(640, 2).A
	if runtime.GOOS != "darwin" && (autoAlpha == 0 || autoAlpha == 255) {
		t.Fatalf("automatic desktop tint alpha = %d, want translucent", autoAlpha)
	}
	// Welcome card center remains opaque even while surrounding backdrop is transparent.
	if px := tt.Image().RGBAAt(640, 410); px.A != 255 {
		t.Fatalf("Welcome card center pixel = %v, want opaque A=255", px)
	}

	// Attach a project in Log view: verify refs-sidebar and toolbar gap stay transparent for DWM while center log card stays opaque.
	attachTestProject(app, "p-shell-px", "shell-repo", t.TempDir(), []jj.Revision{
		{
			ChangeID:           "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			ChangeIDShort:      "aa",
			CommitID:           "1111111111111111111111111111111111111111",
			Description:        "feat: dual-layer glass",
			CurrentWorkingCopy: true,
		},
	})
	tt.Frame()
	if px := tt.Image().RGBAAt(40, 740); px.A != autoAlpha {
		t.Fatalf("sidebar alpha = %d, want titlebar alpha %d", px.A, autoAlpha)
	}
	// Seamless transition below the 48-DIP titlebar without an opaque scroll-edge seam.
	if px := tt.Image().RGBAAt(4, 52); px.A != autoAlpha {
		t.Fatalf("toolbar margin alpha = %d, want titlebar alpha %d", px.A, autoAlpha)
	}
	if px := tt.Image().RGBAAt(640, 410); px.A != 255 {
		t.Fatalf("log content card pixel under Vibrancy = %v, want opaque A=255", px)
	}

	// Verify Light mode glass pill over transparent titlebar stays luminous frosted white instead of dark gray.
	app.setTheme(theme.ThemeLiquidGlassLight)
	tt.SetDark(false)
	tt.Frame()
	if cmdRect, ok := tt.Find(app.tr.T("toolbar.commands")); ok {
		// Sample top-center inside the pill (past the 14-DIP rounded corners) to inspect the glass surface.
		px := tt.Image().RGBAAt(int(cmdRect.X+cmdRect.W/2), int(cmdRect.Y+2))
		if px.A != 255 || px.R < 200 || px.G < 200 || px.B < 200 {
			t.Fatalf("Light mode glass pill over transparent titlebar = %v (bounds=%+v), want luminous frosted light (>=200)", px, cmdRect)
		}
	} else {
		t.Fatalf("missing command palette header pill in Light mode")
	}
	tt.SetDark(true)

	// Switch to Liquid Glass Dark + Acrylic backdrop.
	app.cfg.ThemeID = theme.ThemeLiquidGlassDark
	app.syncThemeConfig()
	app.cfg.WindowBackdrop = string(theme.BackdropAcrylic)
	app.SyncWindowBackdrop()
	tt.Frame()
	if synced[len(synced)-1] != theme.BackdropAcrylic {
		t.Fatalf("after Acrylic sync = %v, want last=acrylic", synced)
	}
	acrylicAlpha := tt.Image().RGBAAt(640, 2).A
	if runtime.GOOS != "darwin" && (acrylicAlpha == 0 || acrylicAlpha >= autoAlpha) {
		t.Fatalf("Acrylic alpha %d must be below Auto %d", acrylicAlpha, autoAlpha)
	}

	// Accessibility fallback: ReduceTransparency must force opaque titlebar & sidebar surfaces.
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	if px := tt.Image().RGBAAt(640, 2); px.A != 255 {
		t.Fatalf("ReduceTransparency titlebar pixel = %v, want opaque A=255", px)
	}
	if px := tt.Image().RGBAAt(40, 740); px.A != 255 {
		t.Fatalf("ReduceTransparency refs-sidebar pixel = %v, want opaque A=255", px)
	}
	tt.SetPreferences(ui.Preferences{ReduceTransparency: false})
	if px := tt.Image().RGBAAt(640, 2); px.A != acrylicAlpha {
		t.Fatalf("restored titlebar alpha = %d, want %d", px.A, acrylicAlpha)
	}
	if px := tt.Image().RGBAAt(40, 740); px.A != acrylicAlpha {
		t.Fatalf("restored sidebar alpha = %d, want %d", px.A, acrylicAlpha)
	}

	// Windows 和 Linux 在原生材质不可用时回退到窗口内玻璃。
	tt.SetVibrancy(false)
	if runtime.GOOS != "darwin" {
		img := tt.Image()
		titlebar, corner := img.RGBAAt(640, 2), img.RGBAAt(10, 10)
		if titlebar.A != 255 {
			t.Fatalf("in-window glass titlebar pixel = %v, want opaque A=255", titlebar)
		}
		if titlebar == corner {
			t.Fatalf("in-window glass wallpaper should be a gradient, both samples = %v", titlebar)
		}
	} else {
		if px := tt.Image().RGBAAt(640, 2); px.A != 255 {
			t.Fatalf("Vibrancy=false titlebar pixel = %v, want opaque A=255", px)
		}
		if px := tt.Image().RGBAAt(40, 740); px.A != 255 {
			t.Fatalf("Vibrancy=false refs-sidebar pixel = %v, want opaque A=255", px)
		}
	}
	tt.SetVibrancy(true)

	// Transition 4: WindowBackdrop="none" -> BackdropNone and opaque titlebar.
	app.cfg.WindowBackdrop = "none"
	app.SyncWindowBackdrop()
	tt.Frame()
	if synced[len(synced)-1] != theme.BackdropNone {
		t.Fatalf("after WindowBackdrop=none sync = %v, want last=none", synced)
	}
	if px := tt.Image().RGBAAt(640, 2); px.A != 255 {
		t.Fatalf("WindowBackdrop=none titlebar pixel = %v, want opaque A=255", px)
	}

	// Transition 5: switch to ThemeJetBrainsDark -> BackdropNone and opaque titlebar.
	app.cfg.WindowBackdrop = ""
	app.setTheme(theme.ThemeJetBrainsDark)
	tt.Frame()
	if app.effectiveWindowBackdrop() != theme.BackdropNone {
		t.Fatalf("JetBrainsDark effective backdrop = %q, want none", app.effectiveWindowBackdrop())
	}
	if px := tt.Image().RGBAAt(640, 2); px.A != 255 {
		t.Fatalf("JetBrainsDark titlebar pixel = %v, want opaque A=255", px)
	}

	// Verify Windows caption buttons work with WindowShell translator labels.
	if runtime.GOOS == "windows" {
		for _, label := range []string{"Minimize", "Maximize", "Restore", "Close"} {
			if err := tt.Click(label); err != nil {
				t.Fatalf("click WindowShell caption button %q: %v", label, err)
			}
		}
		if host.minimized != 1 || host.closed != 1 || host.maximized {
			t.Fatalf("unexpected caption host state: %+v", host)
		}
	}
}

func TestDesktopBackdropTintsAndLegacyPreferences(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("macOS uses native materials without the shared tint")
	}
	t.Parallel()
	for _, id := range []string{theme.ThemeLiquidGlassDark, theme.ThemeLiquidGlassLight} {
		t.Run(id, func(t *testing.T) {
			ui.TakeTurn(t)
			cfg := config.DefaultConfig()
			cfg.ThemeID = id
			app := NewApp(Options{Config: cfg, Translator: i18n.NewTranslator(i18n.LocaleEn)})
			t.Cleanup(app.Close)
			tt := ui.NewTester(app.View, 1280, 820)
			defer tt.Close()
			defer assertCleanReactivity(t, tt)
			tt.SetVibrancy(true)
			sample := func(value string) color.RGBA {
				app.cfg.WindowBackdrop = value
				app.syncThemeConfig()
				tt.Frame()
				return tt.Image().RGBAAt(640, 2)
			}
			auto, mica, acrylic := sample(""), sample("mica"), sample("acrylic")
			if !(0 < acrylic.A && acrylic.A < auto.A && auto.A < mica.A && mica.A < 255) {
				t.Fatalf("unexpected alpha order: acrylic=%d auto=%d mica=%d", acrylic.A, auto.A, mica.A)
			}
			if sample("tabbed") != auto || sample("system") != acrylic {
				t.Fatal("legacy backdrop preferences must match Auto and Acrylic")
			}
			wallpaper := sample("in-window")
			if wallpaper.A != 255 || wallpaper == sample("none") {
				t.Fatal("explicit in-window glass should draw its own wallpaper even when vibrancy is available")
			}
			tt.SetVibrancy(false)
			if sample("") != wallpaper || sample("mica") != wallpaper {
				t.Fatal("Auto and Mica should fall back to the in-window wallpaper")
			}
		})
	}
}

func TestInWindowGlassBackdrop(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	if runtime.GOOS == "darwin" {
		t.Skip("in-window glass fallback is unavailable on this platform")
	}

	cfg := config.DefaultConfig()
	cfg.Locale = i18n.LocaleEn
	cfg.ThemeID = theme.ThemeLiquidGlassLight
	app := NewApp(Options{Config: cfg, Translator: i18n.NewTranslator(i18n.LocaleEn)})
	t.Cleanup(app.Close)
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.Frame()

	// 1. 自动模式下未检测到桌面模糊：根背景是自绘壁纸渐变，而不是主题纯色。
	img := tt.Image()
	titlebar, corner := img.RGBAAt(640, 2), img.RGBAAt(10, 10)
	if titlebar.A != 255 || corner.A != 255 {
		t.Fatalf("in-window wallpaper pixels = %v / %v, want opaque", titlebar, corner)
	}
	if titlebar == corner {
		t.Fatalf("in-window wallpaper should be a gradient, both samples = %v", titlebar)
	}

	// 2. 侧栏走 glass 材质（与不透明侧栏底色不同），内容卡片保持不透明。
	attachTestProject(app, "p-glass-inwindow", "glass-inwindow-repo", t.TempDir(), []jj.Revision{
		{
			ChangeID:           "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			ChangeIDShort:      "aa",
			CommitID:           "1111111111111111111111111111111111111111",
			Description:        "feat: in-window glass",
			CurrentWorkingCopy: true,
		},
	})
	tt.Frame()
	glassImg := tt.Image()
	glassSidebar := glassImg.RGBAAt(40, 300)
	if glassSidebar.A != 255 {
		t.Fatalf("in-window glass sidebar pixel = %v, want opaque composite over wallpaper", glassSidebar)
	}
	if px := glassImg.RGBAAt(640, 410); px.A != 255 {
		t.Fatalf("log content card pixel under in-window glass = %v, want opaque A=255", px)
	}

	// 3. WindowBackdrop="none"：关闭玻璃，根背景与侧栏回到不透明主题底色。
	app.cfg.WindowBackdrop = "none"
	app.syncThemeConfig()
	tt.Frame()
	opaqueImg := tt.Image()
	if opaqueSidebar := opaqueImg.RGBAAt(40, 300); opaqueSidebar == glassSidebar {
		t.Fatalf("opaque sidebar should differ from glass sidebar, both %v", opaqueSidebar)
	}
	if a, b := opaqueImg.RGBAAt(640, 2), opaqueImg.RGBAAt(10, 10); a != b {
		t.Fatalf("opaque fallback titlebar should be flat theme background, got %v / %v", a, b)
	}

	// 4. Reduce Transparency：即使开着窗口内玻璃也必须回退为不透明底色。
	app.cfg.WindowBackdrop = ""
	app.syncThemeConfig()
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	tt.Frame()
	reduceImg := tt.Image()
	if a, b := reduceImg.RGBAAt(640, 2), reduceImg.RGBAAt(10, 10); a != b {
		t.Fatalf("ReduceTransparency titlebar should be flat theme background, got %v / %v", a, b)
	}
	if reduceImg.RGBAAt(40, 300) == glassSidebar {
		t.Fatalf("ReduceTransparency sidebar should be opaque, got glass pixel %v", glassSidebar)
	}
}

func TestLiquidGlassFollowsSystemAndPreferences(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)

	type themeSyncCall struct {
		dark         bool
		followSystem bool
	}
	var syncCalls []themeSyncCall

	cfg := config.DefaultConfig()
	cfg.Locale = i18n.LocaleEn
	cfg.ThemeID = theme.ThemeLiquidGlass

	app := NewApp(Options{
		ConfigPath: filepath.Join(t.TempDir(), "config.json"),
		Config:     cfg,
		Translator: i18n.NewTranslator(i18n.LocaleEn),
		OnThemeSync: func(dark, followSystem bool) {
			syncCalls = append(syncCalls, themeSyncCall{dark: dark, followSystem: followSystem})
		},
	})
	t.Cleanup(app.Close)

	if len(syncCalls) == 0 || !syncCalls[len(syncCalls)-1].followSystem {
		t.Fatalf("expected ThemeLiquidGlass to send followSystem=true to OnThemeSync, got %+v", syncCalls)
	}

	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.SetDark(false)
	if app.theme.Dark {
		t.Fatal("expected ThemeLiquidGlass to resolve Light palette when system dark=false")
	}
	baseFontSize := app.theme.UI.FontSize

	tt.SetDark(true)
	if !app.theme.Dark {
		t.Fatal("expected ThemeLiquidGlass to resolve Dark palette when system dark=true")
	}

	tt.SetPreferences(ui.Preferences{HighContrast: true, TextScale: 1.25})
	if app.theme.UI.Focus.A != 255 {
		t.Fatalf("HighContrast Focus.A = %d, want 255", app.theme.UI.Focus.A)
	}
	if app.theme.UI.FontSize <= baseFontSize+2 {
		t.Fatalf("TextScale 1.25 did not scale FontSize: base=%v scaled=%v", baseFontSize, app.theme.UI.FontSize)
	}
}

func TestSettingsAppearanceBackdropPreviewRollbackAndSave(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)

	var synced []theme.WindowBackdrop
	q := &uiQueue{notify: make(chan struct{}, 1)}
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.DefaultConfig()
	cfg.Locale = i18n.LocaleEn

	app := NewApp(Options{
		ConfigPath: cfgPath,
		Config:     cfg,
		Translator: i18n.NewTranslator(i18n.LocaleEn),
		PostUI:     q.post,
		OnBackdropSync: func(b theme.WindowBackdrop) {
			synced = append(synced, b)
		},
	})
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	defer func() {
		app.Close()
		app.WaitIdle()
		q.drain(tt)
	}()

	// Open Settings via Ctrl+, and advance past the dialog open animation before inspecting pixels.
	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if !app.settingsDlg.Open {
		t.Fatal("Ctrl+, did not open Settings dialog")
	}
	if tt.HasText("Window Backdrop") {
		t.Fatal("Window Backdrop picker should stay hidden for non-glass themes")
	}

	// Verify Liquid Glass Auto uses a split light+dark swatch distinct from Liquid Glass Light.
	// tt.Find returns the label text rect, so the 33x20 swatch sits immediately to its left.
	autoRect, okAuto := tt.Find("Liquid Glass Auto")
	lightRect, okLight := tt.Find("Liquid Glass Light")
	if !okAuto || !okLight {
		t.Fatalf("missing Liquid Glass Auto/Light cards: auto=%v light=%v texts=%q", okAuto, okLight, tt.Texts())
	}
	img := tt.Image()
	swatchY := int(autoRect.Y + autoRect.H/2)
	swatchRight := int(autoRect.X) - 4
	swatchMid := int(autoRect.X) - 21
	swatchLeft := int(autoRect.X) - 40
	hasLightLeft, hasDarkRight := false, false
	var autoStrip []color.RGBA
	for x := swatchLeft; x <= swatchRight; x++ {
		px := img.RGBAAt(x, swatchY)
		if (x-swatchLeft)%3 == 0 {
			autoStrip = append(autoStrip, px)
		}
		if x < swatchMid && px.R >= 230 && px.G >= 230 && px.B >= 230 {
			hasLightLeft = true
		}
		if x >= swatchMid && px.R <= 55 && px.G <= 55 && px.B <= 60 {
			hasDarkRight = true
		}
	}
	if !hasLightLeft || !hasDarkRight {
		t.Fatalf("Liquid Glass Auto swatch should show split light+dark halves (leftLight=%v rightDark=%v rect=%+v strip=%v)", hasLightLeft, hasDarkRight, autoRect, autoStrip)
	}
	lightSwatchY := int(lightRect.Y + lightRect.H/2)
	hasLightSurface, hasLightAccent := false, false
	for x := int(lightRect.X) - 40; x <= int(lightRect.X)-4; x++ {
		px := img.RGBAAt(x, lightSwatchY)
		if px.R >= 245 && px.G >= 245 && px.B >= 245 {
			hasLightSurface = true
		}
		if px.B >= 200 && px.R <= 40 {
			hasLightAccent = true
		}
	}
	if !hasLightSurface || !hasLightAccent {
		t.Fatalf("Liquid Glass Light swatch missing light/accent bars (light=%v accent=%v rect=%+v)", hasLightSurface, hasLightAccent, lightRect)
	}

	altLabel, altValue, altBackdrop := "Acrylic", string(theme.BackdropAcrylic), theme.BackdropAcrylic

	// Click Liquid Glass Auto and verify Window Backdrop picker appears.
	if err := tt.Click("Liquid Glass Auto"); err != nil {
		t.Fatalf("click Liquid Glass Auto: %v", err)
	}
	if runtime.GOOS != "darwin" {
		for _, name := range []string{"Auto (Recommended)", "Mica", "Acrylic", "In-Window Glass", "Opaque"} {
			if !tt.HasText(name) {
				t.Fatalf("missing backdrop choice %q", name)
			}
		}
	}
	if !tt.HasText("Window Backdrop") || !tt.HasText(altLabel) {
		t.Fatalf("expected Window Backdrop and %s controls after selecting Liquid Glass Auto, texts=%q", altLabel, tt.Texts())
	}

	// Click the non-default backdrop and verify live preview & OnBackdropSync callback.
	if err := tt.Click(altLabel); err != nil {
		t.Fatalf("click %s: %v", altLabel, err)
	}
	if app.cfg.ThemeID != theme.ThemeLiquidGlass || app.cfg.WindowBackdrop != altValue {
		t.Fatalf("live preview failed: theme=%q backdrop=%q", app.cfg.ThemeID, app.cfg.WindowBackdrop)
	}
	if app.theme.ID != theme.ThemeLiquidGlass || app.theme.WindowBackdrop != altBackdrop {
		t.Fatalf("live preview did not sync active theme: id=%q backdrop=%q", app.theme.ID, app.theme.WindowBackdrop)
	}
	if len(synced) == 0 || synced[len(synced)-1] != altBackdrop {
		t.Fatalf("OnBackdropSync did not receive %q: %v", altBackdrop, synced)
	}

	// Click Cancel and verify full rollback.
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	if app.settingsDlg.Open {
		t.Fatal("Cancel did not close Settings dialog")
	}
	if app.cfg.ThemeID != theme.ThemeSystem || app.cfg.WindowBackdrop != "" {
		t.Fatalf("Cancel did not roll back settings: theme=%q backdrop=%q", app.cfg.ThemeID, app.cfg.WindowBackdrop)
	}
	if app.theme.ID != theme.ThemeSystem || app.theme.WindowBackdrop != theme.BackdropNone {
		t.Fatalf("Cancel did not roll back active theme: id=%q backdrop=%q", app.theme.ID, app.theme.WindowBackdrop)
	}
	if synced[len(synced)-1] != theme.BackdropNone {
		t.Fatalf("Cancel did not roll back backdrop sync: %v", synced)
	}

	// Re-open, select Liquid Glass Dark + 另一种材质，点击 Save，并验证持久化配置。
	saveLabel, saveValue, saveBackdrop := "Mica", string(theme.BackdropMica), theme.BackdropMica
	if runtime.GOOS != "darwin" {
		saveLabel, saveValue, saveBackdrop = "In-Window Glass", "in-window", theme.BackdropInWindow
	}
	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	if err := tt.Click("Liquid Glass Dark"); err != nil {
		t.Fatalf("click Liquid Glass Dark: %v", err)
	}
	if err := tt.Click(saveLabel); err != nil {
		t.Fatalf("click %s: %v", saveLabel, err)
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("click Save: %v", err)
	}
	if app.cfg.ThemeID != theme.ThemeLiquidGlassDark || app.cfg.WindowBackdrop != saveValue {
		t.Fatalf("Save did not update in-memory config: theme=%q backdrop=%q", app.cfg.ThemeID, app.cfg.WindowBackdrop)
	}
	if app.theme.ID != theme.ThemeLiquidGlassDark || app.theme.WindowBackdrop != saveBackdrop {
		t.Fatalf("Save did not sync active theme: id=%q backdrop=%q", app.theme.ID, app.theme.WindowBackdrop)
	}
	if synced[len(synced)-1] != saveBackdrop {
		t.Fatalf("Save did not keep %q synced: %v", saveBackdrop, synced)
	}

	persisted, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("config.Load(%q): %v", cfgPath, err)
	}
	if persisted.ThemeID != theme.ThemeLiquidGlassDark || persisted.WindowBackdrop != saveValue {
		t.Fatalf("persisted config mismatch: theme=%q backdrop=%q", persisted.ThemeID, persisted.WindowBackdrop)
	}
}

func TestSettingsThemeAndZoomLivePreviewRollbackSaveAndSystemSync(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)

	q := &uiQueue{notify: make(chan struct{}, 1)}
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.DefaultConfig()
	cfg.Locale = i18n.LocaleEn
	cfg.ThemeID = theme.ThemeJetBrainsDark
	cfg.UIZoom = 1.0

	var themeSyncCalls []struct {
		dark, followSystem bool
	}
	app := NewApp(Options{
		ConfigPath: cfgPath,
		Config:     cfg,
		Translator: i18n.NewTranslator(i18n.LocaleEn),
		PostUI:     q.post,
		OnThemeSync: func(dark, followSystem bool) {
			themeSyncCalls = append(themeSyncCalls, struct{ dark, followSystem bool }{dark, followSystem})
		},
	})
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	defer func() {
		app.Close()
		app.WaitIdle()
		q.drain(tt)
	}()

	tt.SetDark(true)
	tt.Frame()
	if !app.theme.Dark || app.theme.ID != theme.ThemeJetBrainsDark {
		t.Fatalf("initial theme = %q (dark=%v), want jetbrains-dark dark", app.theme.ID, app.theme.Dark)
	}
	basePx := tt.Image().RGBAAt(20, 200)
	if basePx.R > 60 || basePx.G > 60 || basePx.B > 65 {
		t.Fatalf("expected dark background pixel initially, got %v", basePx)
	}

	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	baseHeading, ok := tt.Find("Theme (Live Preview)")
	if !ok {
		t.Fatalf("missing Theme (Live Preview) heading, texts=%q", tt.Texts())
	}

	// 1. Live preview light theme and 125% zoom.
	if err := tt.Click("JetBrains Light"); err != nil {
		t.Fatalf("click JetBrains Light: %v", err)
	}
	if app.theme.Dark || app.theme.ID != theme.ThemeJetBrainsLight {
		t.Fatalf("live preview did not switch to light theme: id=%q dark=%v", app.theme.ID, app.theme.Dark)
	}
	lightPx := tt.Image().RGBAAt(int(baseHeading.X+baseHeading.W+12), int(baseHeading.Y+baseHeading.H/2))
	if lightPx.R < 220 || lightPx.G < 220 || lightPx.B < 225 {
		t.Fatalf("expected light card surface pixel after preview, got %v", lightPx)
	}
	if err := tt.Click("125%"); err != nil {
		t.Fatalf("click 125%%: %v", err)
	}
	tt.Frame()
	zoomedHeading, ok := tt.Find("Theme (Live Preview)")
	if !ok {
		t.Fatalf("missing Theme (Live Preview) heading after zoom, texts=%q", tt.Texts())
	}
	if zoomedHeading.H <= baseHeading.H*1.15 {
		t.Fatalf("125%% zoom preview did not enlarge rendered text: base=%+v zoomed=%+v", baseHeading, zoomedHeading)
	}

	// 2. Cancel rolls back both theme and zoom visually.
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if !app.theme.Dark || app.theme.ID != theme.ThemeJetBrainsDark {
		t.Fatalf("Cancel did not roll back active theme: id=%q dark=%v", app.theme.ID, app.theme.Dark)
	}
	revertPx := tt.Image().RGBAAt(20, 200)
	if revertPx.R > 60 || revertPx.G > 60 || revertPx.B > 65 {
		t.Fatalf("expected dark background pixel after Cancel rollback, got %v", revertPx)
	}
	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	reopenHeading, ok := tt.Find("Theme (Live Preview)")
	if !ok {
		t.Fatalf("missing Theme (Live Preview) heading after Cancel reopen, texts=%q", tt.Texts())
	}
	if reopenHeading.H >= baseHeading.H*1.10 {
		t.Fatalf("Cancel did not roll back UI zoom: base=%+v reopened=%+v", baseHeading, reopenHeading)
	}

	// 3. Re-select light theme + 125% zoom and Save.
	if err := tt.Click("JetBrains Light"); err != nil {
		t.Fatalf("click JetBrains Light for save: %v", err)
	}
	if err := tt.Click("125%"); err != nil {
		t.Fatalf("click 125%% for save: %v", err)
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("click Save: %v", err)
	}
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if app.theme.Dark || app.theme.ID != theme.ThemeJetBrainsLight {
		t.Fatalf("Save did not keep light theme active: id=%q dark=%v", app.theme.ID, app.theme.Dark)
	}
	savedPx := tt.Image().RGBAAt(20, 200)
	if savedPx.R < 220 || savedPx.G < 220 || savedPx.B < 225 {
		t.Fatalf("expected light background pixel after Save, got %v", savedPx)
	}
	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	savedHeading, ok := tt.Find("Theme (Live Preview)")
	if !ok {
		t.Fatalf("missing Theme (Live Preview) heading after Save reopen, texts=%q", tt.Texts())
	}
	if savedHeading.H <= baseHeading.H*1.15 {
		t.Fatalf("Save did not keep 125%% zoom active: base=%+v saved=%+v", baseHeading, savedHeading)
	}

	// 4. setTheme must sync native theme source before triggering themeConfigSig.
	themeSyncCalls = nil
	app.setTheme(theme.ThemeJetBrainsDark)
	tt.Frame()
	if !app.theme.Dark || app.theme.ID != theme.ThemeJetBrainsDark {
		t.Fatalf("setTheme(jetbrains-dark) failed: id=%q dark=%v", app.theme.ID, app.theme.Dark)
	}
	// Verify switching back to ThemeSystem updates native theme source with followSystem=true
	// before BindFrameTheme queries the host dark state.
	seenOrderOK := false
	app.onThemeSync = func(dark, followSystem bool) {
		if followSystem && app.theme.ID != theme.ThemeSystem {
			seenOrderOK = true
		}
		themeSyncCalls = append(themeSyncCalls, struct{ dark, followSystem bool }{dark, followSystem})
	}
	app.setTheme(theme.ThemeSystem)
	tt.Frame()
	if !seenOrderOK {
		t.Fatalf("setTheme(system) called syncThemeConfig before syncNativeTheme; calls=%+v", themeSyncCalls)
	}
	if app.theme.ID != theme.ThemeSystem {
		t.Fatalf("setTheme(system) did not update active theme: id=%q", app.theme.ID)
	}
}

func TestRowDensityDoctorCapsuleAndAnnotateLiveUpdate(t *testing.T) {
	t.Parallel()
	app, tt, _ := newTestApp(t, i18n.LocaleEn)
	p := attachTestProject(app, "p-live", "live", "/tmp/live", []jj.Revision{
		{ChangeID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", ChangeIDShort: "aa", CommitID: "1111111111111111111111111111111111111111", Description: "first commit", CurrentWorkingCopy: true},
		{ChangeID: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", ChangeIDShort: "bb", CommitID: "2222222222222222222222222222222222222222", Description: "second commit"},
	})
	p.bumpData()
	tt.SetVibrancy(true)
	tt.Frame()

	// 1. RowDensity updates Log table row height immediately and rolls back on close without Save.
	r1, ok1 := tt.Find("first commit")
	r2, ok2 := tt.Find("second commit")
	if !ok1 || !ok2 {
		t.Fatalf("missing log rows: ok1=%v ok2=%v texts=%q", ok1, ok2, tt.Texts())
	}
	baseGap := r2.Y - r1.Y
	app.openSettingsDialog(SettingsTabAppearance)
	tt.Frame()
	app.settingsDlg.RowDensity = "compact"
	app.previewSettings()
	tt.Frame()
	rc1, _ := tt.Find("first commit")
	rc2, _ := tt.Find("second commit")
	compactGap := rc2.Y - rc1.Y
	if compactGap >= baseGap-1 {
		t.Fatalf("compact RowDensity did not shrink row spacing: base=%v compact=%v", baseGap, compactGap)
	}
	app.closeSettingsDialog()
	tt.Frame()
	rr1, _ := tt.Find("first commit")
	rr2, _ := tt.Find("second commit")
	if got := rr2.Y - rr1.Y; got != baseGap {
		t.Fatalf("closing Settings without Save did not roll back row spacing: base=%v got=%v", baseGap, got)
	}

	// 2. Doctor capsule rebuilds between opaque and Liquid Glass themes.
	doctorTitle := app.tr.T("doctor.title")
	docBefore, okDoc := tt.Find(doctorTitle)
	if !okDoc {
		t.Fatalf("missing doctor button %q, texts=%q", doctorTitle, tt.Texts())
	}
	pxOpaque := tt.Image().RGBAAt(int(docBefore.X-8), int(docBefore.Y+docBefore.H/2))
	app.setTheme(theme.ThemeLiquidGlassDark)
	tt.Frame()
	docAfter, okDocAfter := tt.Find(doctorTitle)
	if !okDocAfter {
		t.Fatalf("missing doctor button %q after glass switch, texts=%q", doctorTitle, tt.Texts())
	}
	pxGlass := tt.Image().RGBAAt(int(docAfter.X-8), int(docAfter.Y+docAfter.H/2))
	if pxOpaque == pxGlass {
		t.Fatalf("doctor capsule did not visually update when switching to liquid glass: %v", pxGlass)
	}

	// 3. Annotate field signal stays in sync with previewSettings/revertSettingsPreview.
	app.openSettingsDialog(SettingsTabJujutsu)
	app.settingsDlg.AnnotateShowAuthor = false
	app.previewSettings()
	if app.annotateFieldsValue().ShowAuthor {
		t.Fatal("previewSettings did not sync annotateFieldsSig")
	}
	app.revertSettingsPreview()
	if !app.annotateFieldsValue().ShowAuthor {
		t.Fatal("revertSettingsPreview did not roll back annotateFieldsSig")
	}
}
