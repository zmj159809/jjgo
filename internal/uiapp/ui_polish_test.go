package uiapp

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/theme"
	"jjgo/internal/uikit"
)

func rectDiffPixels(a, b *image.RGBA, r ui.Rect) int {
	diff := 0
	minX, minY := max(0, int(r.X)), max(0, int(r.Y))
	maxX, maxY := min(a.Bounds().Max.X, int(r.X+r.W)), min(a.Bounds().Max.Y, int(r.Y+r.H))
	for y := minY; y < maxY; y++ {
		for x := minX; x < maxX; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				diff++
			}
		}
	}
	return diff
}

func TestProjectTabsTruncateWithoutOverlapAtMinWidth(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		names []string
	}{
		{"five_long", []string{
			"very-long-repository-name-1",
			"very-long-repository-name-2",
			"very-long-repository-name-3",
			"very-long-repository-name-4",
			"very-long-repository-name-5",
		}},
		{"six_short", []string{"repo-1", "repo-2", "repo-3", "repo-4", "repo-5", "repo-6"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			app, _ := newTestModel(t, i18n.LocaleEn)
			for i, name := range tc.names {
				attachTestProject(app, fmt.Sprintf("p%d", i+1), name, t.TempDir(), []jj.Revision{
					{CommitID: "wc111", ChangeID: "kk111", CurrentWorkingCopy: true},
				})
			}
			tt := ui.NewTester(app.View, 960, 640)
			defer tt.Close()
			defer assertCleanReactivity(t, tt)
			tt.Frame()

			addRect, ok := tt.Find(app.tr.T("toolbar.tab_add"))
			if !ok || addRect.W <= 0 || addRect.H <= 0 {
				t.Fatalf("add button missing or clipped: ok=%v rect=%+v", ok, addRect)
			}
			var prevRight float32
			for i, name := range tc.names {
				closeLabel := app.tr.T("toolbar.tab_close") + " " + name
				closeRect, ok := tt.Find(closeLabel)
				if !ok || closeRect.W <= 0 || closeRect.H <= 0 {
					t.Fatalf("tab[%d] close button missing or clipped: ok=%v rect=%+v", i+1, ok, closeRect)
				}
				if i > 0 && closeRect.X < prevRight-1 {
					t.Fatalf("tab[%d] close button overlaps previous tab (x=%.1f < prevRight=%.1f)", i+1, closeRect.X, prevRight)
				}
				prevRight = closeRect.X + closeRect.W
			}
			if prevRight > addRect.X+1 {
				t.Fatalf("last tab close button overlaps add button (closeRight=%.1f > addX=%.1f)", prevRight, addRect.X)
			}
		})
	}
}

func TestToastsClearToolbarInStandaloneAndShellCompact(t *testing.T) {
	t.Parallel()

	t.Run("standalone_doctor_clickable", func(t *testing.T) {
		t.Parallel()
		app, _ := newTestModel(t, i18n.LocaleEn)
		newDiffPopoutTestProject(t, app)
		app.pushToast(uikit.ToastInfo, "Background status notification message")
		tt := ui.NewTester(app.View, 1280, 820)
		defer tt.Close()
		defer assertCleanReactivity(t, tt)
		tt.Frame()
		if err := tt.Click(app.tr.T("doctor.title")); err != nil {
			t.Fatalf("toast blocked standalone Doctor button: %v", err)
		}
	})

	t.Run("shell_compact_tabs_clickable", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name string
			w, h int
			zoom float32
		}{
			{"800x700_1x", 800, 700, 1},
			{"960x640_1.25x", 960, 640, 1.25},
		} {
			t.Run(tc.name, func(t *testing.T) {
				app, _ := newTestModel(t, i18n.LocaleEn)
				app.inShell = true
				app.cfg.UIZoom = tc.zoom
				app.syncThemeConfig()
				newDiffPopoutTestProject(t, app)
				app.pushToast(uikit.ToastInfo, "Background status notification message")
				shell := newWindowShell(WindowShellOptions{
					Title:           "jjgo",
					Width:           tc.w,
					Height:          tc.h,
					Translator:      app.tr,
					Theme:           app.ResolveFrameTheme,
					PaintBackground: app.PaintWindowBackground,
					HeaderLeading:   app.ViewHeaderLeading,
					HeaderActions:   app.ViewHeaderActions,
					Content:         app.ViewContent,
					Toasts:          uikit.ToastOptions{Placement: uikit.ToastTopEnd},
					ToastInset:      app.ViewToastInset,
				})
				shell.host = &stubWindowShellHost{title: "jjgo"}
				tt := ui.NewTester(shell.View, float32(tc.w), float32(tc.h))
				defer tt.Close()
				defer assertCleanReactivity(t, tt)
				tt.Frame()
				if err := tt.Click(app.tr.T("toolbar.view.files")); err != nil {
					t.Fatalf("toast blocked Files tab: %v", err)
				}
				if err := tt.Click(app.tr.T("toolbar.view.ops")); err != nil {
					t.Fatalf("toast blocked Operations tab: %v", err)
				}
			})
		}
	})
}

func TestToolbarWarningFitsAt860AndZoom110(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		w, h int
		zoom float32
	}{
		{"860x600_1x", 860, 600, 1},
		{"960x640_1.10x", 960, 640, 1.10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, _ := newTestModel(t, i18n.LocaleEn)
			app.cfg.UIZoom = tc.zoom
			app.syncThemeConfig()
			p := newDiffPopoutTestProject(t, app)
			p.DoctorUI.Identity = &jj.IdentityReport{}
			tt := ui.NewTester(app.View, float32(tc.w), float32(tc.h))
			defer tt.Close()
			defer assertCleanReactivity(t, tt)
			tt.Frame()

			logRect, okLog := tt.Find(app.tr.T("toolbar.view.log"))
			docRect, okDoc := tt.Find(app.tr.T("doctor.warning"))
			if !okLog || !okDoc {
				t.Fatalf("missing toolbar items: log=%v doc=%v", okLog, okDoc)
			}
			if logRect.Y <= docRect.Y {
				t.Fatalf("expected compact two-row layout at %s, got log=%+v doc=%+v", tc.name, logRect, docRect)
			}
			if docRect.X+docRect.W > float32(tc.w)-9 {
				t.Fatalf("doctor warning overflowed right edge at %s: doc=%+v w=%d", tc.name, docRect, tc.w)
			}
		})
	}
}

func TestGlassGroupAndStyleCapsuleStates(t *testing.T) {
	t.Parallel()

	t.Run("glass_group_reduce_transparency_opaque_capsules", func(t *testing.T) {
		t.Parallel()
		for _, id := range []string{theme.ThemeLiquidGlassLight, theme.ThemeLiquidGlassDark} {
			app, _ := newTestModel(t, i18n.LocaleEn)
			app.cfg.ThemeID = id
			app.syncThemeConfig()
			newDiffPopoutTestProject(t, app)
			tt := ui.NewTester(app.View, 1280, 820)
			defer tt.Close()
			defer assertCleanReactivity(t, tt)
			tt.SetVibrancy(true)
			tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
			tt.Frame()

			img := tt.Image()
			logRect, okLog := tt.Find(app.tr.T("toolbar.view.log"))
			refRect, okRef := tt.Find(app.tr.T("toolbar.refresh"))
			if !okLog || !okRef {
				t.Fatalf("%s: missing toolbar controls log=%v ref=%v", id, okLog, okRef)
			}
			bgPx := img.RGBAAt(4, 52)
			repoPx := img.RGBAAt(int(refRect.X+refRect.W/2), int(refRect.Y-2))
			switchPx := img.RGBAAt(int(logRect.X+logRect.W/2), int(logRect.Y-2))
			if repoPx == bgPx {
				t.Fatalf("%s: toolbar-actions-history capsule blended into raw background %v (switcher=%v)", id, bgPx, switchPx)
			}
		}
	})

	t.Run("classic_capsule_and_filter_hover_pressed_feedback", func(t *testing.T) {
		t.Parallel()
		for _, id := range []string{theme.ThemeJetBrainsDark, theme.ThemeLiquidGlassLight, theme.ThemeLiquidGlassDark} {
			tr := i18n.NewTranslator(i18n.LocaleEn)
			targets := []string{tr.T("review.filter_placeholder")}
			if id == theme.ThemeJetBrainsDark {
				targets = append(targets, tr.T("toolbar.commands"), tr.T("doctor.title"))
			}
			for _, label := range targets {
				app, _ := newTestModel(t, i18n.LocaleEn)
				app.cfg.ThemeID = id
				app.syncThemeConfig()
				newDiffPopoutTestProject(t, app)
				tt := ui.NewTester(app.View, 1280, 820)
				defer tt.Close()
				defer assertCleanReactivity(t, tt)
				tt.Frame()
				rect, ok := tt.Find(label)
				if !ok {
					t.Fatalf("%s: missing button %q", id, label)
				}
				cx, cy := rect.X+rect.W/2, rect.Y+rect.H/2
				tt.MoveTo(ui.Point{X: 0, Y: 0})
				idle := tt.Image()
				tt.MoveTo(ui.Point{X: cx, Y: cy})
				hover := tt.Image()
				tt.Press(ui.Point{X: cx, Y: cy}, 0)
				press := tt.Image()
				tt.Release(ui.Point{X: cx, Y: cy})
				if rectDiffPixels(idle, hover, rect) == 0 || rectDiffPixels(hover, press, rect) == 0 {
					t.Fatalf("%s button %q lost hover/pressed feedback (hoverDiff=%d pressDiff=%d)",
						id, label, rectDiffPixels(idle, hover, rect), rectDiffPixels(hover, press, rect))
				}
			}
		}
	})
}

func TestDiffPopoutHandlesHeaderProtectionAndLifecycle(t *testing.T) {
	t.Parallel()

	t.Run("handles_clear_titlebar_x_and_scrollbar", func(t *testing.T) {
		t.Parallel()
		app, _ := newTestModel(t, i18n.LocaleEn)
		newDiffPopoutTestProject(t, app)
		app.openDiffPopout()
		tt := ui.NewTester(app.View, 1200, 800)
		defer tt.Close()
		defer assertCleanReactivity(t, tt)
		tt.Frame()

		// Titlebar top padding + X top edge (y+7) must not drag panel vertically.
		origY := app.diffPopout.y
		tx := app.diffPopout.x + app.diffPopout.w - 20
		ty := origY + 7
		tt.Press(ui.Point{X: tx, Y: ty}, 0)
		tt.MoveTo(ui.Point{X: tx, Y: ty+30})
		tt.Release(ui.Point{X: tx, Y: ty+30})
		if !approxEq(app.diffPopout.y, origY) {
			t.Fatalf("top resize handle stole titlebar X drag: y %.1f -> %.1f", origY, app.diffPopout.y)
		}

		// Right-edge scrollbar zone (panelRight - 5) must not resize panel width.
		origW := app.diffPopout.w
		sx := app.diffPopout.x + app.diffPopout.w - 5
		sy := app.diffPopout.y + 200
		tt.Press(ui.Point{X: sx, Y: sy}, 0)
		tt.MoveTo(ui.Point{X: sx+30, Y: sy})
		tt.Release(ui.Point{X: sx+30, Y: sy})
		if !approxEq(app.diffPopout.w, origW) {
			t.Fatalf("right resize handle stole scrollbar drag: w %.1f -> %.1f", origW, app.diffPopout.w)
		}
	})

	t.Run("shell_caption_buttons_stay_accessible", func(t *testing.T) {
		t.Parallel()
		if runtime.GOOS != "windows" {
			t.Skip("Windows caption buttons only")
		}
		app, _ := newTestModel(t, i18n.LocaleEn)
		app.inShell = true
		newDiffPopoutTestProject(t, app)
		app.openDiffPopout()
		shell := newWindowShell(WindowShellOptions{
			Title:           "jjgo",
			Width:           1280,
			Height:          820,
			Translator:      app.tr,
			Theme:           app.ResolveFrameTheme,
			PaintBackground: app.PaintWindowBackground,
			HeaderLeading:   app.ViewHeaderLeading,
			HeaderActions:   app.ViewHeaderActions,
			Content:         app.ViewContent,
			Toasts:          uikit.ToastOptions{Placement: uikit.ToastTopEnd},
			ToastInset:      app.ViewToastInset,
		})
		shell.host = &stubWindowShellHost{title: "jjgo"}
		tt := ui.NewTester(shell.View, 1280, 820)
		defer tt.Close()
		defer assertCleanReactivity(t, tt)
		tt.Frame()
		app.diffPopout.x = 358
		app.diffPopout.y = 0
		app.diffPopout.maximized = true
		tt.Frame()
		if err := tt.Click(app.tr.T("window.close")); err != nil {
			t.Fatalf("maximized popout blocked window close: %v", err)
		}
		if err := tt.Click(app.tr.T("window.minimize")); err != nil {
			t.Fatalf("maximized popout blocked window minimize: %v", err)
		}
	})

	t.Run("bounds_preserved_and_closed_on_non_diff_views", func(t *testing.T) {
		t.Parallel()
		app, _ := newTestModel(t, i18n.LocaleEn)
		p := newDiffPopoutTestProject(t, app)
		app.openDiffPopout()
		tt := ui.NewTester(app.View, 1200, 800)
		defer tt.Close()
		defer assertCleanReactivity(t, tt)
		tt.Frame()
		wantX, wantY, wantW, wantH := app.diffPopout.x, app.diffPopout.y, app.diffPopout.w, app.diffPopout.h

		tt.Resize(0, 0)
		tt.Frame()
		tt.Resize(1200, 800)
		tt.Frame()
		if app.diffPopout.x != wantX || app.diffPopout.y != wantY || app.diffPopout.w != wantW || app.diffPopout.h != wantH {
			t.Fatalf("minimize clobbered bounds: got (%.1f,%.1f,%.1f,%.1f) want (%.1f,%.1f,%.1f,%.1f)",
				app.diffPopout.x, app.diffPopout.y, app.diffPopout.w, app.diffPopout.h, wantX, wantY, wantW, wantH)
		}

		tt.Resize(300, 200)
		tt.Frame()
		tt.Resize(1200, 800)
		tt.Frame()
		if app.diffPopout.w != wantW || app.diffPopout.h != wantH {
			t.Fatalf("small resize clobbered bounds: got (%.1f,%.1f) want (%.1f,%.1f)", app.diffPopout.w, app.diffPopout.h, wantW, wantH)
		}

		app.setActiveView(p, ViewOperations)
		tt.Frame()
		if app.diffPopout.open {
			t.Fatal("diffPopout remained open on ViewOperations")
		}
		app.openDiffPopout()
		app.setActiveView(p, ViewFiles)
		tt.Frame()
		if app.diffPopout.open {
			t.Fatal("diffPopout remained open on ViewFiles")
		}
		app.openDiffPopout()
		app.closeProject(p.ID)
		tt.Frame()
		if app.diffPopout.open {
			t.Fatal("diffPopout remained open over Welcome view")
		}
	})
}

func TestReduceTransparencySyncsNativeBackdrop(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	var synced []theme.WindowBackdrop
	cfg := config.DefaultConfig()
	cfg.ThemeID = theme.ThemeLiquidGlassDark
	cfg.WindowBackdrop = string(theme.BackdropAcrylic)
	app := NewApp(Options{
		ConfigPath: filepath.Join(t.TempDir(), "config.json"),
		Config:     cfg,
		Translator: i18n.NewTranslator(i18n.LocaleEn),
		OnBackdropSync: func(b theme.WindowBackdrop) {
			synced = append(synced, b)
		},
	})
	t.Cleanup(app.Close)
	tt := ui.NewTester(app.View, 1000, 700)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.SetVibrancy(true)
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	if len(synced) == 0 || synced[len(synced)-1] != theme.BackdropNone {
		t.Fatalf("ReduceTransparency did not clear OnBackdropSync: %v", synced)
	}
	tt.SetPreferences(ui.Preferences{ReduceTransparency: false})
	if synced[len(synced)-1] != theme.BackdropAcrylic {
		t.Fatalf("disabling ReduceTransparency did not restore acrylic: %v", synced)
	}
}

func TestScrollEdgeDoesNotWashOutStaticCardBorder(t *testing.T) {
	t.Parallel()
	app, _ := newTestModel(t, i18n.LocaleEn)
	app.cfg.ThemeID = theme.ThemeLiquidGlassLight
	app.syncThemeConfig()
	newDiffPopoutTestProject(t, app)
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.SetVibrancy(false)
	tt.Frame()

	refsBtn, ok := tt.Find(app.tr.T("refs.create"))
	if !ok {
		t.Fatal("missing refs create button")
	}
	// Static card top border sits at y = 43 (standalone header) + 48 (toolbar inset) = 91.
	topY := int(refsBtn.Y) - 12
	want := color.RGBA{R: app.theme.SubtleBorder.R, G: app.theme.SubtleBorder.G, B: app.theme.SubtleBorder.B, A: app.theme.SubtleBorder.A}
	found := false
	for y := topY - 4; y <= topY+4; y++ {
		if tt.Image().RGBAAt(100, y) == want {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("static refs-sidebar top border was washed out by glass-scroll-edge around y=%d (want %v)", topY, app.theme.SubtleBorder)
	}
}

func TestSettingsDefaultFontAndReadOnlySaveRollback(t *testing.T) {
	t.Parallel()

	t.Run("default_stack_preserves_glass_font", func(t *testing.T) {
		t.Parallel()
		app, _ := newTestModel(t, i18n.LocaleEn)
		app.cfg.ThemeID = theme.ThemeLiquidGlassLight
		app.syncThemeConfig()
		app.openSettingsDialog(SettingsTabFonts)
		tt := ui.NewTester(app.View, 1200, 800)
		defer tt.Close()
		defer assertCleanReactivity(t, tt)
		tt.Frame()
		if err := tt.Click("Default Stack"); err != nil {
			t.Fatalf("click Default Stack: %v", err)
		}
		if app.cfg.UIFontFamily != "" || app.theme.UI.Font != theme.GlassUIFontFamily {
			t.Fatalf("Default Stack overwrote glass font: cfg=%q active=%q want=%q",
				app.cfg.UIFontFamily, app.theme.UI.Font, theme.GlassUIFontFamily)
		}
	})

	t.Run("readonly_and_save_error_do_not_mutate_or_close", func(t *testing.T) {
		t.Parallel()
		ui.TakeTurn(t)
		roCfg := config.DefaultConfig()
		roCfg.Locale = i18n.LocaleEn
		roApp := NewApp(Options{
			ConfigPath:      filepath.Join(t.TempDir(), "config.json"),
			Config:          roCfg,
			ConfigLoadError: errors.New("broken json"),
			Translator:      i18n.NewTranslator(i18n.LocaleEn),
		})
		t.Cleanup(func() {
			roApp.Close()
			roApp.WaitIdle()
		})
		roApp.openSettingsDialog(SettingsTabAppearance)
		roApp.settingsDlg.ThemeID = theme.ThemeNord
		roApp.previewSettings()
		if roApp.applySettings() || roApp.settingsDlg.Saved || roApp.cfg.ThemeID != config.DefaultConfig().ThemeID {
			t.Fatalf("read-only Save mutated live state: saved=%v theme=%q", roApp.settingsDlg.Saved, roApp.cfg.ThemeID)
		}

		// Directory path triggers config.Save write error.
		badCfg := config.DefaultConfig()
		badCfg.Locale = i18n.LocaleEn
		badApp := NewApp(Options{
			ConfigPath: t.TempDir(),
			Config:     badCfg,
			Translator: i18n.NewTranslator(i18n.LocaleEn),
		})
		t.Cleanup(func() {
			badApp.Close()
			badApp.WaitIdle()
		})
		badApp.openSettingsDialog(SettingsTabAppearance)
		badApp.settingsDlg.ThemeID = theme.ThemeNord
		badApp.previewSettings()
		if badApp.applySettings() || badApp.settingsDlg.Saved || badApp.cfg.ThemeID != config.DefaultConfig().ThemeID {
			t.Fatalf("failed config.Save mutated live state: saved=%v theme=%q", badApp.settingsDlg.Saved, badApp.cfg.ThemeID)
		}
	})
}
