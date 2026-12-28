package theme

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	onetheme "github.com/oneo-me/onevra/source/theme"
)

const (
	ThemeSystem           = "system"
	ThemeLiquidGlass      = "liquid-glass"
	ThemeLiquidGlassLight = "liquid-glass-light"
	ThemeLiquidGlassDark  = "liquid-glass-dark"
	ThemeJetBrainsDark    = "jetbrains-dark"
	ThemeJetBrainsLight   = "jetbrains-light"
	ThemeCatppuccinMocha  = "catppuccin-mocha"
	ThemeTokyoNight       = "tokyo-night"
	ThemeNord             = "nord"
)

const (
	UIFontFamily        = "Segoe UI, Microsoft YaHei UI"
	MonoFontFamily      = "JetBrains Mono, Cascadia Mono, Consolas, Microsoft YaHei UI"
	GlassUIFontFamily   = "SF Pro Text, Segoe UI Variable Text, Segoe UI, PingFang SC, Microsoft YaHei UI"
	GlassMonoFontFamily = "SF Mono, Cascadia Mono, JetBrains Mono, Consolas, Microsoft YaHei UI"
	DefaultUIFontSize   = float32(13)
	DefaultMonoFontSize = float32(12.5)
	ControlRadius       = float32(10)
	PanelRadius         = float32(14)
)

// ChromeMaterial 描述窗口栏位与控件铬层的材质模式。
type ChromeMaterial uint8

const (
	ChromeOpaque ChromeMaterial = iota
	ChromeLiquidGlass
)

// WindowBackdrop 描述窗口的系统级背景透传材质。
type WindowBackdrop string

const (
	BackdropNone     WindowBackdrop = ""
	BackdropSystem   WindowBackdrop = "system"
	BackdropInWindow WindowBackdrop = "in-window"
	BackdropTabbed   WindowBackdrop = "tabbed"
	BackdropMica     WindowBackdrop = "mica"
	BackdropAcrylic  WindowBackdrop = "acrylic"
)

// TypographyOptions 在主题预设之上自定义界面字体与等宽字体及其字号。
type TypographyOptions struct {
	UIFontFamily   string
	UIFontSize     float32
	MonoFontFamily string
	MonoFontSize   float32
}

// PresetInfo 描述一个可选的主题预设。
type PresetInfo struct {
	ID       string
	LabelKey string
}

// AppTheme 聚合 Onevra/MyGo UI 令牌、编辑器主题、DAG 泳道色及 JJ 状态颜色。
type AppTheme struct {
	ID               string
	Dark             bool
	Chrome           ChromeMaterial
	WindowBackdrop   WindowBackdrop
	GlassClarity     float32
	UI               ui.Theme
	Editor           *editor.Theme
	MonoFont         ui.Font
	GraphLanes       [8]ui.Color
	WorkingCopy      ui.Color
	Workspace        ui.Color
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
	HeaderBg         ui.Color
	SidebarBg        ui.Color
	CardBg           ui.Color
	SubtleBorder     ui.Color
	SelectedAccent   ui.Color
}

// Presets 按显示顺序返回所有可用主题预设。
func Presets() []PresetInfo {
	return []PresetInfo{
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
}

// Resolve 构建指定预设 id 的 AppTheme；当 id 为 "system" 时依据 systemDark 选择明暗主题。
func Resolve(id string, systemDark bool) AppTheme {
	return ResolveWithOptions(id, systemDark, TypographyOptions{})
}

// ResolveWithOptions 构建指定预设 id 的 AppTheme，并应用可选的字体排版覆盖配置。
func ResolveWithOptions(id string, systemDark bool, opts TypographyOptions) AppTheme {
	var th AppTheme
	switch id {
	case ThemeLiquidGlass:
		if systemDark {
			th = buildLiquidGlassDark(ThemeLiquidGlass)
		} else {
			th = buildLiquidGlassLight(ThemeLiquidGlass)
		}
	case ThemeLiquidGlassLight:
		th = buildLiquidGlassLight(ThemeLiquidGlassLight)
	case ThemeLiquidGlassDark:
		th = buildLiquidGlassDark(ThemeLiquidGlassDark)
	case ThemeJetBrainsDark:
		th = buildJetBrainsDark(ThemeJetBrainsDark)
	case ThemeJetBrainsLight:
		th = buildJetBrainsLight(ThemeJetBrainsLight)
	case ThemeCatppuccinMocha:
		th = buildCatppuccinMocha()
	case ThemeTokyoNight:
		th = buildTokyoNight()
	case ThemeNord:
		th = buildNord()
	default:
		if systemDark {
			th = buildJetBrainsDark(ThemeSystem)
		} else {
			th = buildJetBrainsLight(ThemeSystem)
		}
	}
	if fam := strings.TrimSpace(opts.UIFontFamily); fam != "" {
		th.UI.Font = fam
	}
	if opts.UIFontSize > 0 {
		th.UI.FontSize = min(max(opts.UIFontSize, 11), 18)
	}
	if fam := strings.TrimSpace(opts.MonoFontFamily); fam != "" {
		th.MonoFont.Family = fam
	}
	if opts.MonoFontSize > 0 {
		th.MonoFont.Size = min(max(opts.MonoFontSize, 10), 20)
	}
	return th
}

// PresetPreview 返回主题预览卡片所需的代表性色板（bg、surface、accent、text）。
func PresetPreview(id string, systemDark bool) (bg, surface, accent, text ui.Color) {
	th := Resolve(id, systemDark)
	return th.UI.Background, th.UI.Surface, th.UI.Accent, th.UI.Text
}

// FollowsSystem 报告主题预设 id 是否跟随系统明暗外观。
func FollowsSystem(id string) bool {
	switch id {
	case ThemeSystem, ThemeLiquidGlass, "":
		return true
	default:
		return false
	}
}

// IsLiquidGlass 报告主题预设 id 是否属于液态玻璃家族。
func IsLiquidGlass(id string) bool {
	switch id {
	case ThemeLiquidGlass, ThemeLiquidGlassLight, ThemeLiquidGlassDark:
		return true
	default:
		return false
	}
}

// RowHeight 将行密度设置（"compact"、"comfortable"、"spacious"）转换为 DIP 单位的行高。
func RowHeight(density string) float32 {
	switch density {
	case "compact":
		return 24
	case "spacious":
		return 32
	default:
		return 28
	}
}

// EffectiveBackdrop 结合主题材质与可选覆盖字符串返回最终生效的窗口背景材质。
func (t AppTheme) EffectiveBackdrop(override string) WindowBackdrop {
	if t.Chrome != ChromeLiquidGlass || t.WindowBackdrop == BackdropNone {
		return BackdropNone
	}
	switch strings.ToLower(strings.TrimSpace(override)) {
	case "none":
		return BackdropNone
	case string(BackdropSystem):
		return BackdropSystem
	case string(BackdropInWindow):
		return BackdropInWindow
	case string(BackdropTabbed):
		return BackdropTabbed
	case string(BackdropMica):
		return BackdropMica
	case string(BackdropAcrylic):
		return BackdropAcrylic
	default:
		return t.WindowBackdrop
	}
}

// WithPreferences 返回应用了系统辅助功能偏好的主题副本，不修改共享指针，
// 并保留主题校准后的 Accent 以维持 WCAG 对比度。
func (t AppTheme) WithPreferences(p ui.Preferences) AppTheme {
	if t.Editor != nil {
		ed := *t.Editor
		t.Editor = &ed
	}
	if p.HighContrast {
		t.UI.Border = t.UI.Border.Mix(t.UI.Text, 0.45)
		t.SubtleBorder = t.SubtleBorder.Mix(t.UI.Text, 0.45)
		t.PanelDivider = t.PanelDivider.Mix(t.UI.Text, 0.45)
		t.UI.TextMuted = t.UI.TextMuted.Mix(t.UI.Text, 0.40)
		t.UI.Focus.A = 255
		t.UI.Scrollbar = t.UI.Scrollbar.Alpha(1.6)
	}
	if p.TextScale > 0 && p.TextScale != 1 {
		t.UI.FontSize = min(max(t.UI.FontSize*p.TextScale, 11), 24)
		t.MonoFont.Size = min(max(t.MonoFont.Size*p.TextScale, 10), 26)
	}
	if p.ReduceTransparency {
		t.WindowBackdrop = BackdropNone
	}
	return t
}

// --- 主题预设构建内部辅助 ---

func finalizeTheme(id string, base ui.Theme, activeLine ui.Color, uiFont, monoFont string, th AppTheme) AppTheme {
	base.Radius = ControlRadius
	base.Font = uiFont
	base.FontSize = DefaultUIFontSize
	ed := editor.DefaultTheme(&base)
	if base.Dark {
		ed.Background = base.Background
	} else {
		ed.Background = base.Surface
	}
	ed.ActiveLine = activeLine
	th.ID = id
	th.Dark = base.Dark
	th.UI = base
	th.Editor = ed
	th.MonoFont = ui.Font{Family: monoFont, Size: DefaultMonoFontSize, Features: "tnum"}
	return th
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
	base.TextMuted = ui.Hex("#ABAFB6")
	base.Accent = ui.Hex("#2B62D6")
	base.AccentHover = ui.Hex("#336FE6")
	base.AccentPressed = ui.Hex("#2152BA")
	base.AccentText = ui.Hex("#FFFFFF")
	base.Danger = ui.Hex("#E67474")
	base.Warning = ui.Hex("#E5A93C")
	base.Success = ui.Hex("#6BA370")
	base.Selection = ui.RGBA(53, 116, 240, 0.24)
	base.Focus = ui.Hex("#3574F0")
	base.Scrollbar = ui.RGBA(223, 225, 229, 0.25)

	return finalizeTheme(id, base, ui.RGBA(255, 255, 255, 0.04), UIFontFamily, MonoFontFamily, AppTheme{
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
		WorkingCopy:      ui.Hex("#2B62D6"),
		Workspace:        ui.Hex("#2CB5E8"),
		Bookmark:         ui.Hex("#6BA370"),
		RemoteBookmark:   ui.Hex("#45B8AC"),
		Tag:              ui.Hex("#C778DD"),
		Conflict:         ui.Hex("#E67474"),
		Divergent:        ui.Hex("#E5A93C"),
		Immutable:        ui.Hex("#9196A0"),
		Added:            ui.Hex("#6BA370"),
		Modified:         ui.Hex("#4C9EFF"),
		Deleted:          ui.Hex("#E67474"),
		Renamed:          ui.Hex("#C778DD"),
		ReviewUnreviewed: ui.Hex("#ABAFB6"),
		ReviewConfirmed:  ui.Hex("#6BA370"),
		ReviewPending:    ui.Hex("#E5A93C"),
		ReviewStale:      ui.Hex("#E67474"),
		ConsoleBg:        ui.Hex("#18191C"),
		PanelDivider:     ui.Hex("#2F3136"),
		HeaderBg:         ui.Hex("#1A1B1E"),
		SidebarBg:        ui.Hex("#232529"),
		CardBg:           ui.Hex("#2B2D30"),
		SubtleBorder:     ui.Hex("#2E3035"),
		SelectedAccent:   ui.Hex("#82B4FF"),
	})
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
	base.TextMuted = ui.Hex("#606470")
	base.Accent = ui.Hex("#2E65D1")
	base.AccentHover = ui.Hex("#2656B8")
	base.AccentPressed = ui.Hex("#1E479C")
	base.AccentText = ui.Hex("#FFFFFF")
	base.Danger = ui.Hex("#D63C3C")
	base.Warning = ui.Hex("#935F0B")
	base.Success = ui.Hex("#27843F")
	base.Selection = ui.RGBA(53, 116, 240, 0.16)
	base.Focus = ui.Hex("#2E65D1")
	base.Scrollbar = ui.RGBA(30, 32, 37, 0.24)

	return finalizeTheme(id, base, ui.RGBA(0, 0, 0, 0.03), UIFontFamily, MonoFontFamily, AppTheme{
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
		WorkingCopy:      ui.Hex("#2E65D1"),
		Workspace:        ui.Hex("#0B7EA8"),
		Bookmark:         ui.Hex("#27843F"),
		RemoteBookmark:   ui.Hex("#0C8378"),
		Tag:              ui.Hex("#8B3FC4"),
		Conflict:         ui.Hex("#D63C3C"),
		Divergent:        ui.Hex("#935F0B"),
		Immutable:        ui.Hex("#6B717B"),
		Added:            ui.Hex("#27843F"),
		Modified:         ui.Hex("#2864D8"),
		Deleted:          ui.Hex("#D63C3C"),
		Renamed:          ui.Hex("#8B3FC4"),
		ReviewUnreviewed: ui.Hex("#606470"),
		ReviewConfirmed:  ui.Hex("#27843F"),
		ReviewPending:    ui.Hex("#935F0B"),
		ReviewStale:      ui.Hex("#D63C3C"),
		ConsoleBg:        ui.Hex("#F0F2F5"),
		PanelDivider:     ui.Hex("#E1E4EA"),
		HeaderBg:         ui.Hex("#ECEEF3"),
		SidebarBg:        ui.Hex("#F2F4F8"),
		CardBg:           ui.Hex("#FFFFFF"),
		SubtleBorder:     ui.Hex("#E3E6ED"),
		SelectedAccent:   ui.Hex("#1E50B8"),
	})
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
	base.TextMuted = ui.Hex("#B2B8CF")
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

	return finalizeTheme(ThemeCatppuccinMocha, base, ui.RGBA(205, 214, 244, 0.05), UIFontFamily, MonoFontFamily, AppTheme{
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
		Workspace:        ui.Hex("#74C7EC"),
		Bookmark:         ui.Hex("#A6E3A1"),
		RemoteBookmark:   ui.Hex("#94E2D5"),
		Tag:              ui.Hex("#CBA6F7"),
		Conflict:         ui.Hex("#F38BA8"),
		Divergent:        ui.Hex("#F9E2AF"),
		Immutable:        ui.Hex("#999DB0"),
		Added:            ui.Hex("#A6E3A1"),
		Modified:         ui.Hex("#89B4FA"),
		Deleted:          ui.Hex("#F38BA8"),
		Renamed:          ui.Hex("#CBA6F7"),
		ReviewUnreviewed: ui.Hex("#B2B8CF"),
		ReviewConfirmed:  ui.Hex("#A6E3A1"),
		ReviewPending:    ui.Hex("#F9E2AF"),
		ReviewStale:      ui.Hex("#F38BA8"),
		ConsoleBg:        ui.Hex("#181825"),
		PanelDivider:     ui.Hex("#313244"),
		HeaderBg:         ui.Hex("#181825"),
		SidebarBg:        ui.Hex("#242436"),
		CardBg:           ui.Hex("#313244"),
		SubtleBorder:     ui.Hex("#36374B"),
		SelectedAccent:   ui.Hex("#B4D0FB"),
	})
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
	base.TextMuted = ui.Hex("#AFB2C3")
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

	return finalizeTheme(ThemeTokyoNight, base, ui.RGBA(192, 202, 245, 0.05), UIFontFamily, MonoFontFamily, AppTheme{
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
		Workspace:        ui.Hex("#2AC3DE"),
		Bookmark:         ui.Hex("#9ECE6A"),
		RemoteBookmark:   ui.Hex("#73DACA"),
		Tag:              ui.Hex("#BB9AF7"),
		Conflict:         ui.Hex("#F7768E"),
		Divergent:        ui.Hex("#E0AF68"),
		Immutable:        ui.Hex("#8A91AE"),
		Added:            ui.Hex("#9ECE6A"),
		Modified:         ui.Hex("#7AA2F7"),
		Deleted:          ui.Hex("#F7768E"),
		Renamed:          ui.Hex("#BB9AF7"),
		ReviewUnreviewed: ui.Hex("#AFB2C3"),
		ReviewConfirmed:  ui.Hex("#9ECE6A"),
		ReviewPending:    ui.Hex("#E0AF68"),
		ReviewStale:      ui.Hex("#F7768E"),
		ConsoleBg:        ui.Hex("#16161E"),
		PanelDivider:     ui.Hex("#292E42"),
		HeaderBg:         ui.Hex("#16161E"),
		SidebarBg:        ui.Hex("#1F2335"),
		CardBg:           ui.Hex("#24283B"),
		SubtleBorder:     ui.Hex("#2B314A"),
		SelectedAccent:   ui.Hex("#A9C4FA"),
	})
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
	base.TextMuted = ui.Hex("#C6CDD7")
	base.Accent = ui.Hex("#88C0D0")
	base.AccentHover = ui.Hex("#9ACCD9")
	base.AccentPressed = ui.Hex("#73ACBC")
	base.AccentText = ui.Hex("#2E3440")
	base.Danger = ui.Hex("#D9A2A7")
	base.Warning = ui.Hex("#EBCB8B")
	base.Success = ui.Hex("#A3BE8C")
	base.Selection = ui.RGBA(136, 192, 208, 0.25)
	base.Focus = ui.Hex("#88C0D0")
	base.Scrollbar = ui.RGBA(236, 239, 244, 0.24)

	return finalizeTheme(ThemeNord, base, ui.RGBA(236, 239, 244, 0.05), UIFontFamily, MonoFontFamily, AppTheme{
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
		Workspace:        ui.Hex("#99B3CD"),
		Bookmark:         ui.Hex("#A3BE8C"),
		RemoteBookmark:   ui.Hex("#8FBCBB"),
		Tag:              ui.Hex("#C4A7BF"),
		Conflict:         ui.Hex("#D9A2A7"),
		Divergent:        ui.Hex("#EBCB8B"),
		Immutable:        ui.Hex("#A8B0C1"),
		Added:            ui.Hex("#A3BE8C"),
		Modified:         ui.Hex("#88C0D0"),
		Deleted:          ui.Hex("#D9A2A7"),
		Renamed:          ui.Hex("#C4A7BF"),
		ReviewUnreviewed: ui.Hex("#C6CDD7"),
		ReviewConfirmed:  ui.Hex("#A3BE8C"),
		ReviewPending:    ui.Hex("#EBCB8B"),
		ReviewStale:      ui.Hex("#D9A2A7"),
		ConsoleBg:        ui.Hex("#272C36"),
		PanelDivider:     ui.Hex("#434C5E"),
		HeaderBg:         ui.Hex("#272C36"),
		SidebarBg:        ui.Hex("#353C4A"),
		CardBg:           ui.Hex("#3B4252"),
		SubtleBorder:     ui.Hex("#404859"),
		SelectedAccent:   ui.Hex("#BBE1EC"),
	})
}

func buildLiquidGlassLight(id string) AppTheme {
	base := *onetheme.LightPalette()
	base.Dark = false
	base.Background = ui.Hex("#F5F5F7")
	base.Surface = ui.Hex("#FFFFFF")
	base.SurfaceHover = ui.Hex("#EBEBF0")
	base.SurfacePressed = ui.Hex("#DFDFE6")
	base.Border = ui.Hex("#D1D1D6")
	base.Text = ui.Hex("#1D1D1F")
	base.TextMuted = ui.Hex("#5C5C62")
	base.Accent = ui.Hex("#0066D4")
	base.AccentHover = ui.Hex("#005CC0")
	base.AccentPressed = ui.Hex("#004DA3")
	base.AccentText = ui.Hex("#FFFFFF")
	base.Danger = ui.Hex("#D70015")
	base.Warning = ui.Hex("#A65300")
	base.Success = ui.Hex("#1E7B34")
	base.Selection = ui.RGBA(0, 113, 236, 0.14)
	base.Focus = ui.RGBA(0, 113, 236, 0.55)
	base.Scrollbar = ui.RGBA(29, 29, 31, 0.24)

	return finalizeTheme(id, base, ui.RGBA(0, 0, 0, 0.03), GlassUIFontFamily, GlassMonoFontFamily, AppTheme{
		Chrome:         ChromeLiquidGlass,
		WindowBackdrop: BackdropTabbed,
		GlassClarity:   0.35,
		GraphLanes: [8]ui.Color{
			ui.Hex("#0071EC"),
			ui.Hex("#1E7B34"),
			ui.Hex("#AD5600"),
			ui.Hex("#8944AB"),
			ui.Hex("#0071A4"),
			ui.Hex("#D70015"),
			ui.Hex("#3634A3"),
			ui.Hex("#A05A00"),
		},
		WorkingCopy:      ui.Hex("#0066D4"),
		Workspace:        ui.Hex("#0071A4"),
		Bookmark:         ui.Hex("#1E7B34"),
		RemoteBookmark:   ui.Hex("#0071A4"),
		Tag:              ui.Hex("#8944AB"),
		Conflict:         ui.Hex("#D70015"),
		Divergent:        ui.Hex("#A65300"),
		Immutable:        ui.Hex("#636366"),
		Added:            ui.Hex("#1E7B34"),
		Modified:         ui.Hex("#0066D4"),
		Deleted:          ui.Hex("#D70015"),
		Renamed:          ui.Hex("#8944AB"),
		ReviewUnreviewed: ui.Hex("#5C5C62"),
		ReviewConfirmed:  ui.Hex("#1E7B34"),
		ReviewPending:    ui.Hex("#A65300"),
		ReviewStale:      ui.Hex("#D70015"),
		ConsoleBg:        ui.Hex("#F2F2F7"),
		PanelDivider:     ui.Hex("#DCDCE0"),
		HeaderBg:         ui.Hex("#ECECF0"),
		SidebarBg:        ui.Hex("#EFEFF4"),
		CardBg:           ui.Hex("#FFFFFF"),
		SubtleBorder:     ui.Hex("#E5E5EA"),
		SelectedAccent:   ui.Hex("#005FC7"),
	})
}

func buildLiquidGlassDark(id string) AppTheme {
	base := *onetheme.DarkPalette()
	base.Dark = true
	base.Background = ui.Hex("#1C1C1E")
	base.Surface = ui.Hex("#2C2C2E")
	base.SurfaceHover = ui.Hex("#38383A")
	base.SurfacePressed = ui.Hex("#444446")
	base.Border = ui.Hex("#3A3A3C")
	base.Text = ui.Hex("#F5F5F7")
	base.TextMuted = ui.Hex("#B3B3B7")
	base.Accent = ui.Hex("#0068D0")
	base.AccentHover = ui.Hex("#0973DD")
	base.AccentPressed = ui.Hex("#0057B0")
	base.AccentText = ui.Hex("#FFFFFF")
	base.Danger = ui.Hex("#FF6961")
	base.Warning = ui.Hex("#FFB340")
	base.Success = ui.Hex("#30D158")
	base.Selection = ui.RGBA(10, 132, 255, 0.24)
	base.Focus = ui.RGBA(10, 132, 255, 0.72)
	base.Scrollbar = ui.RGBA(245, 245, 247, 0.26)

	return finalizeTheme(id, base, ui.RGBA(255, 255, 255, 0.045), GlassUIFontFamily, GlassMonoFontFamily, AppTheme{
		Chrome:         ChromeLiquidGlass,
		WindowBackdrop: BackdropTabbed,
		GlassClarity:   0.35,
		GraphLanes: [8]ui.Color{
			ui.Hex("#64B5FF"),
			ui.Hex("#30D158"),
			ui.Hex("#FFB340"),
			ui.Hex("#DA8FFF"),
			ui.Hex("#64D2FF"),
			ui.Hex("#FF6961"),
			ui.Hex("#7D7AFF"),
			ui.Hex("#FFD426"),
		},
		WorkingCopy:      ui.Hex("#0068D0"),
		Workspace:        ui.Hex("#64D2FF"),
		Bookmark:         ui.Hex("#30D158"),
		RemoteBookmark:   ui.Hex("#64D2FF"),
		Tag:              ui.Hex("#DA8FFF"),
		Conflict:         ui.Hex("#FF6961"),
		Divergent:        ui.Hex("#FFB340"),
		Immutable:        ui.Hex("#98989D"),
		Added:            ui.Hex("#30D158"),
		Modified:         ui.Hex("#74B9FF"),
		Deleted:          ui.Hex("#FF6961"),
		Renamed:          ui.Hex("#DA8FFF"),
		ReviewUnreviewed: ui.Hex("#B3B3B7"),
		ReviewConfirmed:  ui.Hex("#30D158"),
		ReviewPending:    ui.Hex("#FFB340"),
		ReviewStale:      ui.Hex("#FF6961"),
		ConsoleBg:        ui.Hex("#161618"),
		PanelDivider:     ui.Hex("#38383A"),
		HeaderBg:         ui.Hex("#202023"),
		SidebarBg:        ui.Hex("#232326"),
		CardBg:           ui.Hex("#2C2C2E"),
		SubtleBorder:     ui.Hex("#323235"),
		SelectedAccent:   ui.Hex("#74B9FF"),
	})
}
