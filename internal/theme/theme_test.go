package theme

import (
	"math"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestResolveThemes(t *testing.T) {
	if ControlRadius != 10 || PanelRadius != 14 {
		t.Fatalf("unexpected shared radii: control=%v panel=%v", ControlRadius, PanelRadius)
	}

	sysDark := Resolve(ThemeSystem, true)
	if !sysDark.Dark || sysDark.ID != ThemeSystem || sysDark.Chrome != ChromeOpaque || sysDark.UI.Radius != ControlRadius {
		t.Fatalf("expected dark opaque system theme, got %+v", sysDark)
	}

	sysLight := Resolve(ThemeSystem, false)
	if sysLight.Dark || sysLight.ID != ThemeSystem || sysLight.Chrome != ChromeOpaque || sysLight.UI.Radius != ControlRadius {
		t.Fatalf("expected light opaque system theme, got %+v", sysLight)
	}

	glassDark := Resolve(ThemeLiquidGlass, true)
	if !glassDark.Dark || glassDark.ID != ThemeLiquidGlass || glassDark.Chrome != ChromeLiquidGlass || glassDark.WindowBackdrop != BackdropTabbed || glassDark.GlassClarity != 0.35 || glassDark.UI.Radius != ControlRadius || glassDark.Editor == nil {
		t.Fatalf("invalid Liquid Glass dark system theme: %+v", glassDark)
	}

	glassLight := Resolve(ThemeLiquidGlass, false)
	if glassLight.Dark || glassLight.ID != ThemeLiquidGlass || glassLight.Chrome != ChromeLiquidGlass || glassLight.WindowBackdrop != BackdropTabbed || glassLight.GlassClarity != 0.35 || glassLight.UI.Radius != ControlRadius || glassLight.Editor == nil {
		t.Fatalf("invalid Liquid Glass light system theme: %+v", glassLight)
	}

	glassFixedLight := Resolve(ThemeLiquidGlassLight, true)
	if glassFixedLight.Dark || glassFixedLight.ID != ThemeLiquidGlassLight || glassFixedLight.Chrome != ChromeLiquidGlass || glassFixedLight.UI.Font != GlassUIFontFamily || glassFixedLight.MonoFont.Family != GlassMonoFontFamily || glassFixedLight.UI.Radius != ControlRadius {
		t.Fatalf("invalid Liquid Glass Light theme: %+v", glassFixedLight)
	}

	glassFixedDark := Resolve(ThemeLiquidGlassDark, false)
	if !glassFixedDark.Dark || glassFixedDark.ID != ThemeLiquidGlassDark || glassFixedDark.Chrome != ChromeLiquidGlass || glassFixedDark.UI.Font != GlassUIFontFamily || glassFixedDark.MonoFont.Family != GlassMonoFontFamily || glassFixedDark.UI.Radius != ControlRadius {
		t.Fatalf("invalid Liquid Glass Dark theme: %+v", glassFixedDark)
	}

	jbDark := Resolve(ThemeJetBrainsDark, false)
	if !jbDark.Dark || jbDark.UI.Background.A == 0 || jbDark.Editor == nil || jbDark.Chrome != ChromeOpaque || jbDark.WindowBackdrop != BackdropNone || jbDark.GlassClarity != 0 || jbDark.UI.Radius != ControlRadius {
		t.Fatalf("invalid JetBrains dark theme: %+v", jbDark)
	}

	jbLight := Resolve(ThemeJetBrainsLight, true)
	if jbLight.Dark || jbLight.UI.Background.A == 0 || jbLight.Editor == nil || jbLight.Chrome != ChromeOpaque || jbLight.WindowBackdrop != BackdropNone || jbLight.GlassClarity != 0 || jbLight.UI.Radius != ControlRadius {
		t.Fatalf("invalid JetBrains light theme: %+v", jbLight)
	}

	for _, id := range []string{ThemeCatppuccinMocha, ThemeTokyoNight, ThemeNord} {
		th := Resolve(id, false)
		if !th.Dark || th.ID != id || th.UI.Background.A == 0 || th.Editor == nil || th.Chrome != ChromeOpaque || th.WindowBackdrop != BackdropNone || th.GlassClarity != 0 || th.UI.Radius != ControlRadius {
			t.Fatalf("invalid dark theme %q: %+v", id, th)
		}
	}

	wantPresets := []PresetInfo{
		{ID: ThemeSystem, LabelKey: "theme.system"},
		{ID: ThemeLiquidGlass, LabelKey: "theme.liquid-glass"},
		{ID: ThemeLiquidGlassLight, LabelKey: "theme.liquid-glass-light"},
		{ID: ThemeLiquidGlassDark, LabelKey: "theme.liquid-glass-dark"},
		{ID: ThemeJetBrainsDark, LabelKey: "theme.jetbrains-dark"},
		{ID: ThemeJetBrainsLight, LabelKey: "theme.jetbrains-light"},
		{ID: ThemeCatppuccinMocha, LabelKey: "theme.catppuccin-mocha"},
		{ID: ThemeTokyoNight, LabelKey: "theme.tokyo-night"},
		{ID: ThemeNord, LabelKey: "theme.nord"},
	}
	gotPresets := Presets()
	if len(gotPresets) != 9 {
		t.Fatalf("Presets() len = %d, want 9", len(gotPresets))
	}
	for i, want := range wantPresets {
		if gotPresets[i] != want {
			t.Fatalf("Presets()[%d] = %+v, want %+v", i, gotPresets[i], want)
		}
	}

	fallback := Resolve("nonexistent", true)
	if fallback.ID != ThemeSystem || !fallback.Dark {
		t.Fatalf("expected fallback to system dark, got id=%q dark=%v", fallback.ID, fallback.Dark)
	}
}

func TestThemeClassificationHelpers(t *testing.T) {
	for _, id := range []string{ThemeSystem, ThemeLiquidGlass, ""} {
		if !FollowsSystem(id) {
			t.Fatalf("FollowsSystem(%q) = false, want true", id)
		}
	}
	for _, id := range []string{ThemeLiquidGlassLight, ThemeLiquidGlassDark, ThemeJetBrainsDark, ThemeJetBrainsLight, ThemeCatppuccinMocha, ThemeTokyoNight, ThemeNord, "custom"} {
		if FollowsSystem(id) {
			t.Fatalf("FollowsSystem(%q) = true, want false", id)
		}
	}

	for _, id := range []string{ThemeLiquidGlass, ThemeLiquidGlassLight, ThemeLiquidGlassDark} {
		if !IsLiquidGlass(id) {
			t.Fatalf("IsLiquidGlass(%q) = false, want true", id)
		}
	}
	for _, id := range []string{ThemeSystem, "", ThemeJetBrainsDark, ThemeJetBrainsLight, ThemeCatppuccinMocha, ThemeTokyoNight, ThemeNord, "custom"} {
		if IsLiquidGlass(id) {
			t.Fatalf("IsLiquidGlass(%q) = true, want false", id)
		}
	}
}

func TestEffectiveBackdrop(t *testing.T) {
	opaque := Resolve(ThemeJetBrainsDark, true)
	for _, override := range []string{"", "none", "tabbed", "mica", "acrylic", "MICA"} {
		if got := opaque.EffectiveBackdrop(override); got != BackdropNone {
			t.Fatalf("opaque theme EffectiveBackdrop(%q) = %q, want %q", override, got, BackdropNone)
		}
	}

	glass := Resolve(ThemeLiquidGlassLight, false)
	cases := []struct {
		override string
		want     WindowBackdrop
	}{
		{"", BackdropTabbed},
		{"   ", BackdropTabbed},
		{"unknown", BackdropTabbed},
		{"none", BackdropNone},
		{" NONE ", BackdropNone},
		{"tabbed", BackdropTabbed},
		{"system", BackdropSystem},
		{"in-window", BackdropInWindow},
		{" Tabbed ", BackdropTabbed},
		{"mica", BackdropMica},
		{" MICA ", BackdropMica},
		{"acrylic", BackdropAcrylic},
		{"\tAcrylic\n", BackdropAcrylic},
	}
	for _, tc := range cases {
		if got := glass.EffectiveBackdrop(tc.override); got != tc.want {
			t.Fatalf("glass.EffectiveBackdrop(%q) = %q, want %q", tc.override, got, tc.want)
		}
	}
}

func TestWithPreferences(t *testing.T) {
	orig := Resolve(ThemeLiquidGlassLight, false)
	origBorder := orig.UI.Border
	origSubtle := orig.SubtleBorder
	origDivider := orig.PanelDivider
	origMuted := orig.UI.TextMuted
	origAccent := orig.UI.Accent
	origAccentText := orig.UI.AccentText
	origFocusA := orig.UI.Focus.A
	origScrollbarA := orig.UI.Scrollbar.A
	origEditorPtr := orig.Editor
	origEditorBg := orig.Editor.Background

	hc := orig.WithPreferences(ui.Preferences{
		Accent:             style.Hex("#FF00FF"),
		HighContrast:       true,
		TextScale:          1.25,
		ReduceTransparency: true,
	})

	if hc.Editor == nil || hc.Editor == origEditorPtr {
		t.Fatalf("WithPreferences should return an independent Editor copy")
	}
	hc.Editor.Background = style.Hex("#000000")
	if orig.Editor.Background != origEditorBg {
		t.Fatalf("mutating returned Editor leaked into original theme")
	}

	if hc.UI.Accent != origAccent || hc.UI.AccentText != origAccentText {
		t.Fatalf("WithPreferences must preserve curated Accent/AccentText: got %+v/%+v, want %+v/%+v", hc.UI.Accent, hc.UI.AccentText, origAccent, origAccentText)
	}
	if hc.UI.Border != origBorder.Mix(orig.UI.Text, 0.45) {
		t.Fatalf("HighContrast UI.Border = %+v, want %+v", hc.UI.Border, origBorder.Mix(orig.UI.Text, 0.45))
	}
	if hc.SubtleBorder != origSubtle.Mix(orig.UI.Text, 0.45) {
		t.Fatalf("HighContrast SubtleBorder = %+v, want %+v", hc.SubtleBorder, origSubtle.Mix(orig.UI.Text, 0.45))
	}
	if hc.PanelDivider != origDivider.Mix(orig.UI.Text, 0.45) {
		t.Fatalf("HighContrast PanelDivider = %+v, want %+v", hc.PanelDivider, origDivider.Mix(orig.UI.Text, 0.45))
	}
	if hc.UI.TextMuted != origMuted.Mix(orig.UI.Text, 0.40) {
		t.Fatalf("HighContrast UI.TextMuted = %+v, want %+v", hc.UI.TextMuted, origMuted.Mix(orig.UI.Text, 0.40))
	}
	if hc.UI.Focus.A != 255 || orig.UI.Focus.A != origFocusA {
		t.Fatalf("HighContrast Focus.A = %d (orig %d), want 255", hc.UI.Focus.A, orig.UI.Focus.A)
	}
	if hc.UI.Scrollbar.A <= origScrollbarA {
		t.Fatalf("HighContrast Scrollbar.A = %d, expected > %d", hc.UI.Scrollbar.A, origScrollbarA)
	}
	if hc.WindowBackdrop != BackdropNone || hc.EffectiveBackdrop("") != BackdropNone ||
		hc.EffectiveBackdrop("acrylic") != BackdropNone || hc.EffectiveBackdrop("tabbed") != BackdropNone ||
		hc.EffectiveBackdrop("mica") != BackdropNone {
		t.Fatalf("ReduceTransparency should clear WindowBackdrop and ignore overrides, got %q", hc.WindowBackdrop)
	}
	if orig.WindowBackdrop != BackdropTabbed {
		t.Fatalf("original WindowBackdrop mutated to %q", orig.WindowBackdrop)
	}

	wantUI := orig.UI.FontSize * 1.25
	wantMono := orig.MonoFont.Size * 1.25
	if hc.UI.FontSize != wantUI || hc.MonoFont.Size != wantMono {
		t.Fatalf("TextScale 1.25 got ui=%v mono=%v, want %v/%v", hc.UI.FontSize, hc.MonoFont.Size, wantUI, wantMono)
	}

	small := orig.WithPreferences(ui.Preferences{TextScale: 0.2})
	if small.UI.FontSize != 11 || small.MonoFont.Size != 10 {
		t.Fatalf("small TextScale clamp got ui=%v mono=%v, want 11/10", small.UI.FontSize, small.MonoFont.Size)
	}

	large := orig.WithPreferences(ui.Preferences{TextScale: 4.0})
	if large.UI.FontSize != 24 || large.MonoFont.Size != 26 {
		t.Fatalf("large TextScale clamp got ui=%v mono=%v, want 24/26", large.UI.FontSize, large.MonoFont.Size)
	}

	unchanged := orig.WithPreferences(ui.Preferences{TextScale: 1})
	if unchanged.UI.FontSize != orig.UI.FontSize || unchanged.MonoFont.Size != orig.MonoFont.Size || unchanged.WindowBackdrop != BackdropTabbed {
		t.Fatalf("default preferences mutated theme unexpectedly: %+v", unchanged)
	}
}

func TestGraphLanesDistinctAndOpaque(t *testing.T) {
	themes := []AppTheme{
		Resolve(ThemeLiquidGlassLight, false),
		Resolve(ThemeLiquidGlassDark, true),
		Resolve(ThemeJetBrainsDark, true),
		Resolve(ThemeJetBrainsLight, false),
		Resolve(ThemeCatppuccinMocha, true),
		Resolve(ThemeTokyoNight, true),
		Resolve(ThemeNord, true),
	}
	for _, th := range themes {
		seen := make(map[uint32]bool, len(th.GraphLanes))
		for i, c := range th.GraphLanes {
			if c.A == 0 {
				t.Fatalf("theme %q lane %d is transparent", th.ID, i)
			}
			key := uint32(c.R)<<24 | uint32(c.G)<<16 | uint32(c.B)<<8 | uint32(c.A)
			if seen[key] {
				t.Fatalf("theme %q has duplicate lane color at %d", th.ID, i)
			}
			seen[key] = true
		}
	}
}

func wcagRelativeLuminance(c style.Color) float64 {
	linear := func(ch uint8) float64 {
		s := float64(ch) / 255.0
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}

func wcagContrastRatio(fg, bg style.Color) float64 {
	if fg.A < 255 {
		fg = fg.Over(bg)
	}
	l1 := wcagRelativeLuminance(fg)
	l2 := wcagRelativeLuminance(bg)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func TestAllThemesContrastWCAG(t *testing.T) {
	const minAA = 4.5
	variants := []struct {
		name  string
		th    AppTheme
		light bool
	}{
		{"system-light", Resolve(ThemeSystem, false), true},
		{"system-dark", Resolve(ThemeSystem, true), false},
		{"liquid-glass-light", Resolve(ThemeLiquidGlassLight, false), true},
		{"liquid-glass-dark", Resolve(ThemeLiquidGlassDark, true), false},
		{"jetbrains-light", Resolve(ThemeJetBrainsLight, false), true},
		{"jetbrains-dark", Resolve(ThemeJetBrainsDark, true), false},
		{"catppuccin-mocha", Resolve(ThemeCatppuccinMocha, true), false},
		{"tokyo-night", Resolve(ThemeTokyoNight, true), false},
		{"nord", Resolve(ThemeNord, true), false},
	}
	for _, v := range variants {
		t.Run(v.name, func(t *testing.T) {
			th := v.th
			selOnSurf := th.UI.Selection.Over(th.UI.Surface)
			pairs := []struct {
				name string
				fg   style.Color
				bg   style.Color
			}{
				{"Text on Surface", th.UI.Text, th.UI.Surface},
				{"Text on Background", th.UI.Text, th.UI.Background},
				{"Text on HeaderBg", th.UI.Text, th.HeaderBg},
				{"Text on SidebarBg", th.UI.Text, th.SidebarBg},
				{"Text on ConsoleBg", th.UI.Text, th.ConsoleBg},
				{"TextMuted on Surface", th.UI.TextMuted, th.UI.Surface},
				{"TextMuted on Background", th.UI.TextMuted, th.UI.Background},
				{"TextMuted on HeaderBg", th.UI.TextMuted, th.HeaderBg},
				{"TextMuted on SidebarBg", th.UI.TextMuted, th.SidebarBg},
				{"TextMuted on ConsoleBg", th.UI.TextMuted, th.ConsoleBg},
				{"TextMuted on SurfaceHover", th.UI.TextMuted, th.UI.SurfaceHover},
				{"TextMuted on SurfacePressed", th.UI.TextMuted, th.UI.SurfacePressed},
				{"AccentText on Accent", th.UI.AccentText, th.UI.Accent},
				{"AccentText on AccentHover", th.UI.AccentText, th.UI.AccentHover},
				{"AccentText on AccentPressed", th.UI.AccentText, th.UI.AccentPressed},
				{"AccentText on WorkingCopy", th.UI.AccentText, th.WorkingCopy},
				{"SelectedAccent on Surface", th.SelectedAccent, th.UI.Surface},
				{"SelectedAccent on Background", th.SelectedAccent, th.UI.Background},
				{"SelectedAccent on HeaderBg", th.SelectedAccent, th.HeaderBg},
				{"SelectedAccent on ConsoleBg", th.SelectedAccent, th.ConsoleBg},
				{"SelectedAccent on Selection(Surface)", th.SelectedAccent, selOnSurf},
				{"Danger on Surface", th.UI.Danger, th.UI.Surface},
				{"Warning on Surface", th.UI.Warning, th.UI.Surface},
				{"Success on Surface", th.UI.Success, th.UI.Surface},
				{"Added on Surface", th.Added, th.UI.Surface},
				{"Deleted on Surface", th.Deleted, th.UI.Surface},
				{"Renamed on Surface", th.Renamed, th.UI.Surface},
				{"Bookmark on Surface", th.Bookmark, th.UI.Surface},
				{"RemoteBookmark on Surface", th.RemoteBookmark, th.UI.Surface},
				{"Tag on Surface", th.Tag, th.UI.Surface},
				{"Workspace on Surface", th.Workspace, th.UI.Surface},
				{"Conflict on Surface", th.Conflict, th.UI.Surface},
				{"Divergent on Surface", th.Divergent, th.UI.Surface},
				{"Immutable on Surface", th.Immutable, th.UI.Surface},
				{"Immutable on Background", th.Immutable, th.UI.Background},
				{"ReviewUnreviewed on Surface", th.ReviewUnreviewed, th.UI.Surface},
				{"ReviewConfirmed on Surface", th.ReviewConfirmed, th.UI.Surface},
				{"ReviewPending on Surface", th.ReviewPending, th.UI.Surface},
				{"ReviewPending on HeaderBg", th.ReviewPending, th.HeaderBg},
				{"ReviewStale on Surface", th.ReviewStale, th.UI.Surface},
			}
			// 浅色主题的 Accent 同时承担文本前景；深色白字主按钮主题统一由 SelectedAccent 承担前景文本。
			if v.light {
				pairs = append(pairs,
					struct {
						name string
						fg   style.Color
						bg   style.Color
					}{"Accent(fg) on Surface", th.UI.Accent, th.UI.Surface},
					struct {
						name string
						fg   style.Color
						bg   style.Color
					}{"Accent(fg) on Background", th.UI.Accent, th.UI.Background},
					struct {
						name string
						fg   style.Color
						bg   style.Color
					}{"Accent(fg) on ConsoleBg", th.UI.Accent, th.ConsoleBg},
					struct {
						name string
						fg   style.Color
						bg   style.Color
					}{"Accent(fg) on HeaderBg", th.UI.Accent, th.HeaderBg},
				)
			}
			for _, pair := range pairs {
				ratio := wcagContrastRatio(pair.fg, pair.bg)
				if ratio < minAA {
					t.Errorf("%s [%s]: contrast ratio %.2f < %.1f (fg=#%02X%02X%02X bg=#%02X%02X%02X)",
						v.name, pair.name, ratio, minAA,
						pair.fg.R, pair.fg.G, pair.fg.B,
						pair.bg.R, pair.bg.G, pair.bg.B)
				}
			}
		})
	}
}

func TestLiquidGlassContrastWCAG(t *testing.T) {
	const minAA = 4.5
	variants := []AppTheme{
		Resolve(ThemeLiquidGlassLight, false),
		Resolve(ThemeLiquidGlassDark, true),
	}
	for _, th := range variants {
		selectionOnSurface := th.UI.Selection.Over(th.UI.Surface)
		pairs := []struct {
			name string
			fg   style.Color
			bg   style.Color
		}{
			{"Text on Surface", th.UI.Text, th.UI.Surface},
			{"Text on Background", th.UI.Text, th.UI.Background},
			{"Text on SidebarBg", th.UI.Text, th.SidebarBg},
			{"TextMuted on Surface", th.UI.TextMuted, th.UI.Surface},
			{"TextMuted on Background", th.UI.TextMuted, th.UI.Background},
			{"TextMuted on SidebarBg", th.UI.TextMuted, th.SidebarBg},
			{"AccentText on Accent", th.UI.AccentText, th.UI.Accent},
			{"SelectedAccent on Surface", th.SelectedAccent, th.UI.Surface},
			{"SelectedAccent on Selection over Surface", th.SelectedAccent, selectionOnSurface},
			{"Danger on Surface", th.UI.Danger, th.UI.Surface},
			{"Warning on Surface", th.UI.Warning, th.UI.Surface},
			{"Success on Surface", th.UI.Success, th.UI.Surface},
			{"Tag on Surface", th.Tag, th.UI.Surface},
			{"Workspace on Surface", th.Workspace, th.UI.Surface},
			{"Immutable on Surface", th.Immutable, th.UI.Surface},
		}
		for _, pair := range pairs {
			ratio := wcagContrastRatio(pair.fg, pair.bg)
			if ratio < minAA {
				t.Errorf("%s [%s]: contrast ratio %.2f < %.1f (fg=%+v bg=%+v)", th.ID, pair.name, ratio, minAA, pair.fg, pair.bg)
			}
		}
	}
}

func TestResolveWithTypographyAndRowDensity(t *testing.T) {
	th := ResolveWithOptions(ThemeTokyoNight, true, TypographyOptions{
		UIFontFamily:   "Microsoft YaHei UI",
		UIFontSize:     15,
		MonoFontFamily: "Cascadia Mono",
		MonoFontSize:   14,
	})
	if th.UI.Font != "Microsoft YaHei UI" || th.UI.FontSize != 15 {
		t.Fatalf("unexpected UI font: %q %v", th.UI.Font, th.UI.FontSize)
	}
	if th.MonoFont.Family != "Cascadia Mono" || th.MonoFont.Size != 14 {
		t.Fatalf("unexpected Mono font: %+v", th.MonoFont)
	}
	if th.HeaderBg.A == 0 || th.SidebarBg.A == 0 || th.CardBg.A == 0 || th.SubtleBorder.A == 0 || th.SelectedAccent.A == 0 || th.Workspace.A == 0 {
		t.Fatalf("missing surface hierarchy colors: %+v", th)
	}
	if RowHeight("compact") != 24 || RowHeight("comfortable") != 28 || RowHeight("spacious") != 32 {
		t.Fatalf("unexpected row heights")
	}
	bg, surf, acc, txt := PresetPreview(ThemeNord, false)
	if bg.A == 0 || surf.A == 0 || acc.A == 0 || txt.A == 0 {
		t.Fatalf("invalid preset preview swatches")
	}
	if !bg.IsSet() || !th.WorkingCopy.IsSet() || !th.UI.Focus.IsSet() {
		t.Fatalf("resolved theme colors must have IsSet() == true")
	}
	attached, ok := FromUI(&th.UI)
	if !ok || attached == nil || attached.ID != th.ID || attached.MonoFont != th.MonoFont {
		t.Fatalf("FromUI(&th.UI) = (%+v, %v), want attached AppTheme", attached, ok)
	}
	hc := th.WithPreferences(ui.Preferences{HighContrast: true, TextScale: 1.2})
	attachedHC, ok := FromUI(&hc.UI)
	if !ok || attachedHC == nil || attachedHC.UI.FontSize != hc.UI.FontSize || !hc.UI.Focus.IsSet() {
		t.Fatalf("FromUI(&hc.UI) = (%+v, %v), want updated preference theme", attachedHC, ok)
	}
	if th.MonoStyle() == (style.Attr{}) {
		t.Fatalf("expected non-empty MonoStyle()")
	}
}
