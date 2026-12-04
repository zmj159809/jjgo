package theme

import "testing"

func TestResolveThemes(t *testing.T) {
	sysDark := Resolve(ThemeSystem, true)
	if !sysDark.Dark || sysDark.ID != ThemeSystem {
		t.Fatalf("expected dark system theme, got %+v", sysDark)
	}

	sysLight := Resolve(ThemeSystem, false)
	if sysLight.Dark || sysLight.ID != ThemeSystem {
		t.Fatalf("expected light system theme, got %+v", sysLight)
	}

	jbDark := Resolve(ThemeJetBrainsDark, false)
	if !jbDark.Dark || jbDark.UI.Background.A == 0 || jbDark.Editor == nil {
		t.Fatalf("invalid JetBrains dark theme: %+v", jbDark)
	}

	jbLight := Resolve(ThemeJetBrainsLight, true)
	if jbLight.Dark || jbLight.UI.Background.A == 0 || jbLight.Editor == nil {
		t.Fatalf("invalid JetBrains light theme: %+v", jbLight)
	}

	for _, id := range []string{ThemeCatppuccinMocha, ThemeTokyoNight, ThemeNord} {
		th := Resolve(id, false)
		if !th.Dark || th.ID != id || th.UI.Background.A == 0 || th.Editor == nil {
			t.Fatalf("invalid dark theme %q: %+v", id, th)
		}
	}

	if got := len(Presets()); got != 6 {
		t.Fatalf("Presets() len = %d, want 6", got)
	}

	fallback := Resolve("nonexistent", true)
	if fallback.ID != ThemeSystem || !fallback.Dark {
		t.Fatalf("expected fallback to system dark, got id=%q dark=%v", fallback.ID, fallback.Dark)
	}
}

func TestGraphLanesDistinctAndOpaque(t *testing.T) {
	themes := []AppTheme{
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
}
