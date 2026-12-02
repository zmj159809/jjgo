package theme

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	onetheme "github.com/oneo-me/onevra/source/theme"
)

const (
	ThemeSystem          = "system"
	ThemeJetBrainsDark   = "jetbrains-dark"
	ThemeJetBrainsLight  = "jetbrains-light"
	ThemeCatppuccinMocha = "catppuccin-mocha"
	ThemeTokyoNight      = "tokyo-night"
	ThemeNord            = "nord"
)

const (
	UIFontFamily   = "Segoe UI, Microsoft YaHei UI"
	MonoFontFamily = "JetBrains Mono, Cascadia Mono, Consolas, Microsoft YaHei UI"
)

// PresetInfo describes a selectable theme preset.
type PresetInfo struct {
	ID       string
	LabelKey string
}

// Presets returns all available theme presets in display order.
func Presets() []PresetInfo {
	return []PresetInfo{
		{ID: ThemeSystem, LabelKey: "theme.system"},
		{ID: ThemeJetBrainsDark, LabelKey: "theme.jetbrains-dark"},
		{ID: ThemeJetBrainsLight, LabelKey: "theme.jetbrains-light"},
		{ID: ThemeCatppuccinMocha, LabelKey: "theme.catppuccin-mocha"},
		{ID: ThemeTokyoNight, LabelKey: "theme.tokyo-night"},
		{ID: ThemeNord, LabelKey: "theme.nord"},
	}
}

// AppTheme bundles Onevra/MyGo UI tokens, editor theme, DAG lanes, and JJ status colors.
type AppTheme struct {
	ID               string
	Dark             bool
	UI               ui.Theme
	Editor           *editor.Theme
	MonoFont         ui.Font
	GraphLanes       [8]ui.Color
	WorkingCopy      ui.Color
	Bookmark         ui.Color
	RemoteBookmark   ui.Color
	Tag              ui.Color
	Conflict         ui.Color
	Divergent        ui.Color
	Immutable        ui.Color
	Added            ui.Color
	Modified         ui.Color
	Deleted          ui.Color
	Renamed          ui.Color
	ReviewUnreviewed ui.Color
	ReviewConfirmed  ui.Color
	ReviewPending    ui.Color
	ReviewStale      ui.Color
	ConsoleBg        ui.Color
	PanelDivider     ui.Color
}

// Resolve builds an AppTheme for preset id using systemDark when id is "system".
func Resolve(id string, systemDark bool) AppTheme {
	switch id {
	case ThemeJetBrainsDark:
		return buildJetBrainsDark(ThemeJetBrainsDark)
	case ThemeJetBrainsLight:
		return buildJetBrainsLight(ThemeJetBrainsLight)
	case ThemeCatppuccinMocha:
		return buildCatppuccinMocha()
	case ThemeTokyoNight:
		return buildTokyoNight()
	case ThemeNord:
		return buildNord()
	default:
		if systemDark {
			return buildJetBrainsDark(ThemeSystem)
		}
		return buildJetBrainsLight(ThemeSystem)
	}
}

// WithFontFamilies prepends optional user font stacks to the preset fallbacks.
// Empty overrides leave the preset intact.
func (t AppTheme) WithFontFamilies(uiFamily, monoFamily string) AppTheme {
	t.UI.Font = fontStack(uiFamily, t.UI.Font)
	t.MonoFont.Family = fontStack(monoFamily, t.MonoFont.Family)
	return t
}

func fontStack(requested, fallback string) string {
	families := make([]string, 0, 4)
	for _, stack := range []string{requested, fallback} {
		for family := range strings.SplitSeq(stack, ",") {
			family = strings.TrimSpace(family)
			if family == "" {
				continue
			}
			duplicate := false
			for _, other := range families {
				if strings.EqualFold(other, family) {
					duplicate = true
					break
				}
			}
			if !duplicate {
				families = append(families, family)
			}
		}
	}
	return strings.Join(families, ", ")
}

func buildJetBrainsDark(id string) AppTheme {
	base := *onetheme.DarkPalette()
	base.Dark = true
	base.Background = ui.Hex("#1E1F22")
	base.Surface = ui.Hex("#2B2D30")
	base.SurfaceHover = ui.Hex("#35373B")
	base.SurfacePressed = ui.Hex("#3E4147")
	base.Border = ui.Hex("#393B40")
	base.Text = ui.Hex("#DFE1E5")
	base.TextMuted = ui.Hex("#8C919B")
	base.Accent = ui.Hex("#3574F0")
	base.AccentHover = ui.Hex("#4682F5")
	base.AccentPressed = ui.Hex("#2B61CE")
	base.AccentText = ui.Hex("#FFFFFF")
	base.Danger = ui.Hex("#E05555")
	base.Warning = ui.Hex("#E5A93C")
	base.Success = ui.Hex("#57965C")
	base.Selection = ui.RGBA(53, 116, 240, 0.28)
	base.Focus = ui.Hex("#3574F0")
	base.Scrollbar = ui.RGBA(223, 225, 229, 0.25)
	base.Radius = 6
	base.Font = UIFontFamily
	base.FontSize = 13

	ed := editor.DefaultTheme(&base)
	ed.Background = ui.Hex("#1E1F22")
	ed.ActiveLine = ui.RGBA(255, 255, 255, 0.04)

	return AppTheme{
		ID:       id,
		Dark:     true,
		UI:       base,
		Editor:   ed,
		MonoFont: ui.Font{Family: MonoFontFamily, Size: 12.5, Features: "tnum"},
		GraphLanes: [8]ui.Color{
			ui.Hex("#4C9EFF"),
			ui.Hex("#59C173"),
			ui.Hex("#E5A93C"),
			ui.Hex("#C778DD"),
			ui.Hex("#45B8AC"),
			ui.Hex("#F07178"),
			ui.Hex("#82AAFF"),
			ui.Hex("#FFCB6B"),
		},
		WorkingCopy:      ui.Hex("#3574F0"),
		Bookmark:         ui.Hex("#57965C"),
		RemoteBookmark:   ui.Hex("#45B8AC"),
		Tag:              ui.Hex("#C778DD"),
		Conflict:         ui.Hex("#E05555"),
		Divergent:        ui.Hex("#E5A93C"),
		Immutable:        ui.Hex("#7A808C"),
		Added:            ui.Hex("#57965C"),
		Modified:         ui.Hex("#4C9EFF"),
		Deleted:          ui.Hex("#E05555"),
		Renamed:          ui.Hex("#C778DD"),
		ReviewUnreviewed: ui.Hex("#8C919B"),
		ReviewConfirmed:  ui.Hex("#57965C"),
		ReviewPending:    ui.Hex("#E5A93C"),
		ReviewStale:      ui.Hex("#E05555"),
		ConsoleBg:        ui.Hex("#18191C"),
		PanelDivider:     ui.Hex("#2F3136"),
	}
}

func buildJetBrainsLight(id string) AppTheme {
	base := *onetheme.LightPalette()
	base.Dark = false
	base.Background = ui.Hex("#F7F8FA")
	base.Surface = ui.Hex("#FFFFFF")
	base.SurfaceHover = ui.Hex("#EDF0F5")
	base.SurfacePressed = ui.Hex("#DFE4EC")
	base.Border = ui.Hex("#D8DCE3")
	base.Text = ui.Hex("#1E2025")
	base.TextMuted = ui.Hex("#6C707E")
	base.Accent = ui.Hex("#3574F0")
	base.AccentHover = ui.Hex("#2B63D9")
	base.AccentPressed = ui.Hex("#2354BD")
	base.AccentText = ui.Hex("#FFFFFF")
	base.Danger = ui.Hex("#D63C3C")
	base.Warning = ui.Hex("#C27D0E")
	base.Success = ui.Hex("#298A42")
	base.Selection = ui.RGBA(53, 116, 240, 0.18)
	base.Focus = ui.Hex("#3574F0")
	base.Scrollbar = ui.RGBA(30, 32, 37, 0.24)
	base.Radius = 6
	base.Font = UIFontFamily
	base.FontSize = 13

	ed := editor.DefaultTheme(&base)
	ed.Background = ui.Hex("#FFFFFF")
	ed.ActiveLine = ui.RGBA(0, 0, 0, 0.03)

	return AppTheme{
		ID:       id,
		Dark:     false,
		UI:       base,
		Editor:   ed,
		MonoFont: ui.Font{Family: MonoFontFamily, Size: 12.5, Features: "tnum"},
		GraphLanes: [8]ui.Color{
			ui.Hex("#2864D8"),
			ui.Hex("#258540"),
			ui.Hex("#B86B00"),
			ui.Hex("#8B3FC4"),
			ui.Hex("#0D8A7E"),
			ui.Hex("#C73848"),
			ui.Hex("#3B5BDB"),
			ui.Hex("#9C6F19"),
		},
		WorkingCopy:      ui.Hex("#3574F0"),
		Bookmark:         ui.Hex("#298A42"),
		RemoteBookmark:   ui.Hex("#0D8A7E"),
		Tag:              ui.Hex("#8B3FC4"),
		Conflict:         ui.Hex("#D63C3C"),
		Divergent:        ui.Hex("#C27D0E"),
		Immutable:        ui.Hex("#7A808C"),
		Added:            ui.Hex("#298A42"),
		Modified:         ui.Hex("#2864D8"),
		Deleted:          ui.Hex("#D63C3C"),
		Renamed:          ui.Hex("#8B3FC4"),
		ReviewUnreviewed: ui.Hex("#6C707E"),
		ReviewConfirmed:  ui.Hex("#298A42"),
		ReviewPending:    ui.Hex("#C27D0E"),
		ReviewStale:      ui.Hex("#D63C3C"),
		ConsoleBg:        ui.Hex("#F0F2F5"),
		PanelDivider:     ui.Hex("#E1E4EA"),
	}
}

func buildCatppuccinMocha() AppTheme {
	base := *onetheme.DarkPalette()
	base.Dark = true
	base.Background = ui.Hex("#1E1E2E")
	base.Surface = ui.Hex("#313244")
	base.SurfaceHover = ui.Hex("#3B3D52")
	base.SurfacePressed = ui.Hex("#45475A")
	base.Border = ui.Hex("#45475A")
	base.Text = ui.Hex("#CDD6F4")
	base.TextMuted = ui.Hex("#A6ADC8")
	base.Accent = ui.Hex("#89B4FA")
	base.AccentHover = ui.Hex("#9EC2FB")
	base.AccentPressed = ui.Hex("#74A0E8")
	base.AccentText = ui.Hex("#11111B")
	base.Danger = ui.Hex("#F38BA8")
	base.Warning = ui.Hex("#F9E2AF")
	base.Success = ui.Hex("#A6E3A1")
	base.Selection = ui.RGBA(137, 180, 250, 0.25)
	base.Focus = ui.Hex("#89B4FA")
	base.Scrollbar = ui.RGBA(205, 214, 244, 0.25)
	base.Radius = 6
	base.Font = UIFontFamily
	base.FontSize = 13

	ed := editor.DefaultTheme(&base)
	ed.Background = ui.Hex("#1E1E2E")
	ed.ActiveLine = ui.RGBA(205, 214, 244, 0.05)

	return AppTheme{
		ID:       ThemeCatppuccinMocha,
		Dark:     true,
		UI:       base,
		Editor:   ed,
		MonoFont: ui.Font{Family: MonoFontFamily, Size: 12.5, Features: "tnum"},
		GraphLanes: [8]ui.Color{
			ui.Hex("#89B4FA"),
			ui.Hex("#A6E3A1"),
			ui.Hex("#F9E2AF"),
			ui.Hex("#CBA6F7"),
			ui.Hex("#94E2D5"),
			ui.Hex("#F38BA8"),
			ui.Hex("#FAB387"),
			ui.Hex("#74C7EC"),
		},
		WorkingCopy:      ui.Hex("#89B4FA"),
		Bookmark:         ui.Hex("#A6E3A1"),
		RemoteBookmark:   ui.Hex("#94E2D5"),
		Tag:              ui.Hex("#CBA6F7"),
		Conflict:         ui.Hex("#F38BA8"),
		Divergent:        ui.Hex("#F9E2AF"),
		Immutable:        ui.Hex("#7F849C"),
		Added:            ui.Hex("#A6E3A1"),
		Modified:         ui.Hex("#89B4FA"),
		Deleted:          ui.Hex("#F38BA8"),
		Renamed:          ui.Hex("#CBA6F7"),
		ReviewUnreviewed: ui.Hex("#A6ADC8"),
		ReviewConfirmed:  ui.Hex("#A6E3A1"),
		ReviewPending:    ui.Hex("#F9E2AF"),
		ReviewStale:      ui.Hex("#F38BA8"),
		ConsoleBg:        ui.Hex("#181825"),
		PanelDivider:     ui.Hex("#313244"),
	}
}

func buildTokyoNight() AppTheme {
	base := *onetheme.DarkPalette()
	base.Dark = true
	base.Background = ui.Hex("#1A1B26")
	base.Surface = ui.Hex("#24283B")
	base.SurfaceHover = ui.Hex("#2F3549")
	base.SurfacePressed = ui.Hex("#3B4261")
	base.Border = ui.Hex("#3B4261")
	base.Text = ui.Hex("#C0CAF5")
	base.TextMuted = ui.Hex("#787C99")
	base.Accent = ui.Hex("#7AA2F7")
	base.AccentHover = ui.Hex("#8FB3FA")
	base.AccentPressed = ui.Hex("#658EE0")
	base.AccentText = ui.Hex("#15161E")
	base.Danger = ui.Hex("#F7768E")
	base.Warning = ui.Hex("#E0AF68")
	base.Success = ui.Hex("#9ECE6A")
	base.Selection = ui.RGBA(122, 162, 247, 0.25)
	base.Focus = ui.Hex("#7AA2F7")
	base.Scrollbar = ui.RGBA(192, 202, 245, 0.25)
	base.Radius = 6
	base.Font = UIFontFamily
	base.FontSize = 13

	ed := editor.DefaultTheme(&base)
	ed.Background = ui.Hex("#1A1B26")
	ed.ActiveLine = ui.RGBA(192, 202, 245, 0.05)

	return AppTheme{
		ID:       ThemeTokyoNight,
		Dark:     true,
		UI:       base,
		Editor:   ed,
		MonoFont: ui.Font{Family: MonoFontFamily, Size: 12.5, Features: "tnum"},
		GraphLanes: [8]ui.Color{
			ui.Hex("#7AA2F7"),
			ui.Hex("#9ECE6A"),
			ui.Hex("#E0AF68"),
			ui.Hex("#BB9AF7"),
			ui.Hex("#73DACA"),
			ui.Hex("#F7768E"),
			ui.Hex("#2AC3DE"),
			ui.Hex("#FF9E64"),
		},
		WorkingCopy:      ui.Hex("#7AA2F7"),
		Bookmark:         ui.Hex("#9ECE6A"),
		RemoteBookmark:   ui.Hex("#73DACA"),
		Tag:              ui.Hex("#BB9AF7"),
		Conflict:         ui.Hex("#F7768E"),
		Divergent:        ui.Hex("#E0AF68"),
		Immutable:        ui.Hex("#565F89"),
		Added:            ui.Hex("#9ECE6A"),
		Modified:         ui.Hex("#7AA2F7"),
		Deleted:          ui.Hex("#F7768E"),
		Renamed:          ui.Hex("#BB9AF7"),
		ReviewUnreviewed: ui.Hex("#787C99"),
		ReviewConfirmed:  ui.Hex("#9ECE6A"),
		ReviewPending:    ui.Hex("#E0AF68"),
		ReviewStale:      ui.Hex("#F7768E"),
		ConsoleBg:        ui.Hex("#16161E"),
		PanelDivider:     ui.Hex("#292E42"),
	}
}

func buildNord() AppTheme {
	base := *onetheme.DarkPalette()
	base.Dark = true
	base.Background = ui.Hex("#2E3440")
	base.Surface = ui.Hex("#3B4252")
	base.SurfaceHover = ui.Hex("#434C5E")
	base.SurfacePressed = ui.Hex("#4C566A")
	base.Border = ui.Hex("#4C566A")
	base.Text = ui.Hex("#ECEFF4")
	base.TextMuted = ui.Hex("#9AA5B8")
	base.Accent = ui.Hex("#88C0D0")
	base.AccentHover = ui.Hex("#9ACCD9")
	base.AccentPressed = ui.Hex("#73ACBC")
	base.AccentText = ui.Hex("#2E3440")
	base.Danger = ui.Hex("#BF616A")
	base.Warning = ui.Hex("#EBCB8B")
	base.Success = ui.Hex("#A3BE8C")
	base.Selection = ui.RGBA(136, 192, 208, 0.25)
	base.Focus = ui.Hex("#88C0D0")
	base.Scrollbar = ui.RGBA(236, 239, 244, 0.24)
	base.Radius = 6
	base.Font = UIFontFamily
	base.FontSize = 13

	ed := editor.DefaultTheme(&base)
	ed.Background = ui.Hex("#2E3440")
	ed.ActiveLine = ui.RGBA(236, 239, 244, 0.05)

	return AppTheme{
		ID:       ThemeNord,
		Dark:     true,
		UI:       base,
		Editor:   ed,
		MonoFont: ui.Font{Family: MonoFontFamily, Size: 12.5, Features: "tnum"},
		GraphLanes: [8]ui.Color{
			ui.Hex("#88C0D0"),
			ui.Hex("#A3BE8C"),
			ui.Hex("#EBCB8B"),
			ui.Hex("#B48EAD"),
			ui.Hex("#8FBCBB"),
			ui.Hex("#BF616A"),
			ui.Hex("#81A1C1"),
			ui.Hex("#D08770"),
		},
		WorkingCopy:      ui.Hex("#88C0D0"),
		Bookmark:         ui.Hex("#A3BE8C"),
		RemoteBookmark:   ui.Hex("#8FBCBB"),
		Tag:              ui.Hex("#B48EAD"),
		Conflict:         ui.Hex("#BF616A"),
		Divergent:        ui.Hex("#EBCB8B"),
		Immutable:        ui.Hex("#7B88A1"),
		Added:            ui.Hex("#A3BE8C"),
		Modified:         ui.Hex("#88C0D0"),
		Deleted:          ui.Hex("#BF616A"),
		Renamed:          ui.Hex("#B48EAD"),
		ReviewUnreviewed: ui.Hex("#9AA5B8"),
		ReviewConfirmed:  ui.Hex("#A3BE8C"),
		ReviewPending:    ui.Hex("#EBCB8B"),
		ReviewStale:      ui.Hex("#BF616A"),
		ConsoleBg:        ui.Hex("#272C36"),
		PanelDivider:     ui.Hex("#434C5E"),
	}
}
