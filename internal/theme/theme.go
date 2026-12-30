package theme

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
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

// AppKey 将扩展的 AppTheme 挂载到 MyGo *ui.Theme 上，供保留式绑定通过 c.Theme() 读取。
var AppKey = ui.NewThemeKey[*AppTheme]()

// FromUI 从 *ui.Theme 读取已挂载的 *AppTheme。
func FromUI(t *ui.Theme) (*AppTheme, bool) {
	return AppKey.Lookup(t)
}

// AppTheme 聚合 MyGo UI 令牌、编辑器主题、DAG 泳道色及 JJ 状态颜色。
type AppTheme struct {
	ID               string
	Dark             bool
	Chrome           ChromeMaterial
	WindowBackdrop   WindowBackdrop
	GlassClarity     float32
	UI               ui.Theme
	Editor           *editor.Theme
	MonoFont         editor.Font
	GraphLanes       [8]style.Color
	WorkingCopy      style.Color
	Workspace        style.Color
	Bookmark         style.Color
	RemoteBookmark   style.Color
	Tag              style.Color
	Conflict         style.Color
	Divergent        style.Color
	Immutable        style.Color
	Added            style.Color
	Modified         style.Color
	Deleted          style.Color
	Renamed          style.Color
	ReviewUnreviewed style.Color
	ReviewConfirmed  style.Color
	ReviewPending    style.Color
	ReviewStale      style.Color
	ConsoleBg        style.Color
	PanelDivider     style.Color
	HeaderBg         style.Color
	SidebarBg        style.Color
	CardBg           style.Color
	SubtleBorder     style.Color
	SelectedAccent   style.Color
}

// MonoStyle 返回适用于 1.0 Element.Style(...) 的等宽字体样式属性组合。
func (t AppTheme) MonoStyle() style.Attr {
	attrs := make([]style.Attr, 0, 3)
	if t.MonoFont.Family != "" {
		attrs = append(attrs, style.Font(t.MonoFont.Family))
	}
	if t.MonoFont.Size > 0 {
		attrs = append(attrs, style.FontSize(t.MonoFont.Size))
	}
	if t.MonoFont.Features != "" {
		attrs = append(attrs, style.FontFeatures(t.MonoFont.Features))
	}
	return style.Of(attrs...)
}

func (t *AppTheme) attachToUI() {
	cp := *t
	t.UI = *AppKey.With(&t.UI, &cp)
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
	th.attachToUI()
	return th
}

// PresetPreview 返回主题预览卡片所需的代表性色板（bg、surface、accent、text）。
func PresetPreview(id string, systemDark bool) (bg, surface, accent, text style.Color) {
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
		text := t.UI.Resolve(t.UI.Text)
		t.UI.Border = t.UI.Resolve(t.UI.Border).Mix(text, 0.45)
		t.SubtleBorder = t.UI.Resolve(t.SubtleBorder).Mix(text, 0.45)
		t.PanelDivider = t.UI.Resolve(t.PanelDivider).Mix(text, 0.45)
		t.UI.TextMuted = t.UI.Resolve(t.UI.TextMuted).Mix(text, 0.40)
		focus := t.UI.Resolve(t.UI.Focus)
		focus.A = 255
		t.UI.Focus = focus
		t.UI.Scrollbar = t.UI.Resolve(t.UI.Scrollbar).Alpha(1.6)
	}
	if p.TextScale > 0 && p.TextScale != 1 {
		t.UI.FontSize = min(max(t.UI.FontSize*p.TextScale, 11), 24)
		t.MonoFont.Size = min(max(t.MonoFont.Size*p.TextScale, 10), 26)
	}
	if p.ReduceTransparency {
		t.WindowBackdrop = BackdropNone
	}
	t.attachToUI()
	return t
}

// --- 主题预设构建内部辅助 ---

func finalizeTheme(id string, base ui.Theme, activeLine style.Color, uiFont, monoFont string, th AppTheme) AppTheme {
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
	th.MonoFont = editor.Font{Family: monoFont, Size: DefaultMonoFontSize, Features: "tnum"}
	return th
}

func buildJetBrainsDark(id string) AppTheme {
	base := *ui.DarkTheme()
	base.Dark = true
	base.Background = style.Hex("#1E1F22")
	base.Surface = style.Hex("#2B2D30")
	base.SurfaceHover = style.Hex("#35373B")
	base.SurfacePressed = style.Hex("#3E4147")
	base.Border = style.Hex("#393B40")
	base.Text = style.Hex("#DFE1E5")
	base.TextMuted = style.Hex("#ABAFB6")
	base.Accent = style.Hex("#2B62D6")
	base.AccentHover = style.Hex("#336FE6")
	base.AccentPressed = style.Hex("#2152BA")
	base.AccentText = style.Hex("#FFFFFF")
	base.Danger = style.Hex("#E67474")
	base.Warning = style.Hex("#E5A93C")
	base.Success = style.Hex("#6BA370")
	base.Selection = style.RGBA(53, 116, 240, 0.24)
	base.Focus = style.Hex("#3574F0")
	base.Scrollbar = style.RGBA(223, 225, 229, 0.25)

	return finalizeTheme(id, base, style.RGBA(255, 255, 255, 0.04), UIFontFamily, MonoFontFamily, AppTheme{
		GraphLanes: [8]style.Color{
			style.Hex("#4C9EFF"),
			style.Hex("#59C173"),
			style.Hex("#E5A93C"),
			style.Hex("#C778DD"),
			style.Hex("#45B8AC"),
			style.Hex("#F07178"),
			style.Hex("#82AAFF"),
			style.Hex("#FFCB6B"),
		},
		WorkingCopy:      style.Hex("#2B62D6"),
		Workspace:        style.Hex("#2CB5E8"),
		Bookmark:         style.Hex("#6BA370"),
		RemoteBookmark:   style.Hex("#45B8AC"),
		Tag:              style.Hex("#C778DD"),
		Conflict:         style.Hex("#E67474"),
		Divergent:        style.Hex("#E5A93C"),
		Immutable:        style.Hex("#9196A0"),
		Added:            style.Hex("#6BA370"),
		Modified:         style.Hex("#4C9EFF"),
		Deleted:          style.Hex("#E67474"),
		Renamed:          style.Hex("#C778DD"),
		ReviewUnreviewed: style.Hex("#ABAFB6"),
		ReviewConfirmed:  style.Hex("#6BA370"),
		ReviewPending:    style.Hex("#E5A93C"),
		ReviewStale:      style.Hex("#E67474"),
		ConsoleBg:        style.Hex("#18191C"),
		PanelDivider:     style.Hex("#2F3136"),
		HeaderBg:         style.Hex("#1A1B1E"),
		SidebarBg:        style.Hex("#232529"),
		CardBg:           style.Hex("#2B2D30"),
		SubtleBorder:     style.Hex("#2E3035"),
		SelectedAccent:   style.Hex("#82B4FF"),
	})
}

func buildJetBrainsLight(id string) AppTheme {
	base := *ui.LightTheme()
	base.Dark = false
	base.Background = style.Hex("#F7F8FA")
	base.Surface = style.Hex("#FFFFFF")
	base.SurfaceHover = style.Hex("#EDF0F5")
	base.SurfacePressed = style.Hex("#DFE4EC")
	base.Border = style.Hex("#D8DCE3")
	base.Text = style.Hex("#1E2025")
	base.TextMuted = style.Hex("#606470")
	base.Accent = style.Hex("#2E65D1")
	base.AccentHover = style.Hex("#2656B8")
	base.AccentPressed = style.Hex("#1E479C")
	base.AccentText = style.Hex("#FFFFFF")
	base.Danger = style.Hex("#D63C3C")
	base.Warning = style.Hex("#935F0B")
	base.Success = style.Hex("#27843F")
	base.Selection = style.RGBA(53, 116, 240, 0.16)
	base.Focus = style.Hex("#2E65D1")
	base.Scrollbar = style.RGBA(30, 32, 37, 0.24)

	return finalizeTheme(id, base, style.RGBA(0, 0, 0, 0.03), UIFontFamily, MonoFontFamily, AppTheme{
		GraphLanes: [8]style.Color{
			style.Hex("#2864D8"),
			style.Hex("#258540"),
			style.Hex("#B86B00"),
			style.Hex("#8B3FC4"),
			style.Hex("#0D8A7E"),
			style.Hex("#C73848"),
			style.Hex("#3B5BDB"),
			style.Hex("#9C6F19"),
		},
		WorkingCopy:      style.Hex("#2E65D1"),
		Workspace:        style.Hex("#0B7EA8"),
		Bookmark:         style.Hex("#27843F"),
		RemoteBookmark:   style.Hex("#0C8378"),
		Tag:              style.Hex("#8B3FC4"),
		Conflict:         style.Hex("#D63C3C"),
		Divergent:        style.Hex("#935F0B"),
		Immutable:        style.Hex("#6B717B"),
		Added:            style.Hex("#27843F"),
		Modified:         style.Hex("#2864D8"),
		Deleted:          style.Hex("#D63C3C"),
		Renamed:          style.Hex("#8B3FC4"),
		ReviewUnreviewed: style.Hex("#606470"),
		ReviewConfirmed:  style.Hex("#27843F"),
		ReviewPending:    style.Hex("#935F0B"),
		ReviewStale:      style.Hex("#D63C3C"),
		ConsoleBg:        style.Hex("#F0F2F5"),
		PanelDivider:     style.Hex("#E1E4EA"),
		HeaderBg:         style.Hex("#ECEEF3"),
		SidebarBg:        style.Hex("#F2F4F8"),
		CardBg:           style.Hex("#FFFFFF"),
		SubtleBorder:     style.Hex("#E3E6ED"),
		SelectedAccent:   style.Hex("#1E50B8"),
	})
}

func buildCatppuccinMocha() AppTheme {
	base := *ui.DarkTheme()
	base.Dark = true
	base.Background = style.Hex("#1E1E2E")
	base.Surface = style.Hex("#313244")
	base.SurfaceHover = style.Hex("#3B3D52")
	base.SurfacePressed = style.Hex("#45475A")
	base.Border = style.Hex("#45475A")
	base.Text = style.Hex("#CDD6F4")
	base.TextMuted = style.Hex("#B2B8CF")
	base.Accent = style.Hex("#89B4FA")
	base.AccentHover = style.Hex("#9EC2FB")
	base.AccentPressed = style.Hex("#74A0E8")
	base.AccentText = style.Hex("#11111B")
	base.Danger = style.Hex("#F38BA8")
	base.Warning = style.Hex("#F9E2AF")
	base.Success = style.Hex("#A6E3A1")
	base.Selection = style.RGBA(137, 180, 250, 0.25)
	base.Focus = style.Hex("#89B4FA")
	base.Scrollbar = style.RGBA(205, 214, 244, 0.25)

	return finalizeTheme(ThemeCatppuccinMocha, base, style.RGBA(205, 214, 244, 0.05), UIFontFamily, MonoFontFamily, AppTheme{
		GraphLanes: [8]style.Color{
			style.Hex("#89B4FA"),
			style.Hex("#A6E3A1"),
			style.Hex("#F9E2AF"),
			style.Hex("#CBA6F7"),
			style.Hex("#94E2D5"),
			style.Hex("#F38BA8"),
			style.Hex("#FAB387"),
			style.Hex("#74C7EC"),
		},
		WorkingCopy:      style.Hex("#89B4FA"),
		Workspace:        style.Hex("#74C7EC"),
		Bookmark:         style.Hex("#A6E3A1"),
		RemoteBookmark:   style.Hex("#94E2D5"),
		Tag:              style.Hex("#CBA6F7"),
		Conflict:         style.Hex("#F38BA8"),
		Divergent:        style.Hex("#F9E2AF"),
		Immutable:        style.Hex("#999DB0"),
		Added:            style.Hex("#A6E3A1"),
		Modified:         style.Hex("#89B4FA"),
		Deleted:          style.Hex("#F38BA8"),
		Renamed:          style.Hex("#CBA6F7"),
		ReviewUnreviewed: style.Hex("#B2B8CF"),
		ReviewConfirmed:  style.Hex("#A6E3A1"),
		ReviewPending:    style.Hex("#F9E2AF"),
		ReviewStale:      style.Hex("#F38BA8"),
		ConsoleBg:        style.Hex("#181825"),
		PanelDivider:     style.Hex("#313244"),
		HeaderBg:         style.Hex("#181825"),
		SidebarBg:        style.Hex("#242436"),
		CardBg:           style.Hex("#313244"),
		SubtleBorder:     style.Hex("#36374B"),
		SelectedAccent:   style.Hex("#B4D0FB"),
	})
}

func buildTokyoNight() AppTheme {
	base := *ui.DarkTheme()
	base.Dark = true
	base.Background = style.Hex("#1A1B26")
	base.Surface = style.Hex("#24283B")
	base.SurfaceHover = style.Hex("#2F3549")
	base.SurfacePressed = style.Hex("#3B4261")
	base.Border = style.Hex("#3B4261")
	base.Text = style.Hex("#C0CAF5")
	base.TextMuted = style.Hex("#AFB2C3")
	base.Accent = style.Hex("#7AA2F7")
	base.AccentHover = style.Hex("#8FB3FA")
	base.AccentPressed = style.Hex("#658EE0")
	base.AccentText = style.Hex("#15161E")
	base.Danger = style.Hex("#F7768E")
	base.Warning = style.Hex("#E0AF68")
	base.Success = style.Hex("#9ECE6A")
	base.Selection = style.RGBA(122, 162, 247, 0.25)
	base.Focus = style.Hex("#7AA2F7")
	base.Scrollbar = style.RGBA(192, 202, 245, 0.25)

	return finalizeTheme(ThemeTokyoNight, base, style.RGBA(192, 202, 245, 0.05), UIFontFamily, MonoFontFamily, AppTheme{
		GraphLanes: [8]style.Color{
			style.Hex("#7AA2F7"),
			style.Hex("#9ECE6A"),
			style.Hex("#E0AF68"),
			style.Hex("#BB9AF7"),
			style.Hex("#73DACA"),
			style.Hex("#F7768E"),
			style.Hex("#2AC3DE"),
			style.Hex("#FF9E64"),
		},
		WorkingCopy:      style.Hex("#7AA2F7"),
		Workspace:        style.Hex("#2AC3DE"),
		Bookmark:         style.Hex("#9ECE6A"),
		RemoteBookmark:   style.Hex("#73DACA"),
		Tag:              style.Hex("#BB9AF7"),
		Conflict:         style.Hex("#F7768E"),
		Divergent:        style.Hex("#E0AF68"),
		Immutable:        style.Hex("#8A91AE"),
		Added:            style.Hex("#9ECE6A"),
		Modified:         style.Hex("#7AA2F7"),
		Deleted:          style.Hex("#F7768E"),
		Renamed:          style.Hex("#BB9AF7"),
		ReviewUnreviewed: style.Hex("#AFB2C3"),
		ReviewConfirmed:  style.Hex("#9ECE6A"),
		ReviewPending:    style.Hex("#E0AF68"),
		ReviewStale:      style.Hex("#F7768E"),
		ConsoleBg:        style.Hex("#16161E"),
		PanelDivider:     style.Hex("#292E42"),
		HeaderBg:         style.Hex("#16161E"),
		SidebarBg:        style.Hex("#1F2335"),
		CardBg:           style.Hex("#24283B"),
		SubtleBorder:     style.Hex("#2B314A"),
		SelectedAccent:   style.Hex("#A9C4FA"),
	})
}

func buildNord() AppTheme {
	base := *ui.DarkTheme()
	base.Dark = true
	base.Background = style.Hex("#2E3440")
	base.Surface = style.Hex("#3B4252")
	base.SurfaceHover = style.Hex("#434C5E")
	base.SurfacePressed = style.Hex("#4C566A")
	base.Border = style.Hex("#4C566A")
	base.Text = style.Hex("#ECEFF4")
	base.TextMuted = style.Hex("#C6CDD7")
	base.Accent = style.Hex("#88C0D0")
	base.AccentHover = style.Hex("#9ACCD9")
	base.AccentPressed = style.Hex("#73ACBC")
	base.AccentText = style.Hex("#2E3440")
	base.Danger = style.Hex("#D9A2A7")
	base.Warning = style.Hex("#EBCB8B")
	base.Success = style.Hex("#A3BE8C")
	base.Selection = style.RGBA(136, 192, 208, 0.25)
	base.Focus = style.Hex("#88C0D0")
	base.Scrollbar = style.RGBA(236, 239, 244, 0.24)

	return finalizeTheme(ThemeNord, base, style.RGBA(236, 239, 244, 0.05), UIFontFamily, MonoFontFamily, AppTheme{
		GraphLanes: [8]style.Color{
			style.Hex("#88C0D0"),
			style.Hex("#A3BE8C"),
			style.Hex("#EBCB8B"),
			style.Hex("#B48EAD"),
			style.Hex("#8FBCBB"),
			style.Hex("#BF616A"),
			style.Hex("#81A1C1"),
			style.Hex("#D08770"),
		},
		WorkingCopy:      style.Hex("#88C0D0"),
		Workspace:        style.Hex("#99B3CD"),
		Bookmark:         style.Hex("#A3BE8C"),
		RemoteBookmark:   style.Hex("#8FBCBB"),
		Tag:              style.Hex("#C4A7BF"),
		Conflict:         style.Hex("#D9A2A7"),
		Divergent:        style.Hex("#EBCB8B"),
		Immutable:        style.Hex("#A8B0C1"),
		Added:            style.Hex("#A3BE8C"),
		Modified:         style.Hex("#88C0D0"),
		Deleted:          style.Hex("#D9A2A7"),
		Renamed:          style.Hex("#C4A7BF"),
		ReviewUnreviewed: style.Hex("#C6CDD7"),
		ReviewConfirmed:  style.Hex("#A3BE8C"),
		ReviewPending:    style.Hex("#EBCB8B"),
		ReviewStale:      style.Hex("#D9A2A7"),
		ConsoleBg:        style.Hex("#272C36"),
		PanelDivider:     style.Hex("#434C5E"),
		HeaderBg:         style.Hex("#272C36"),
		SidebarBg:        style.Hex("#353C4A"),
		CardBg:           style.Hex("#3B4252"),
		SubtleBorder:     style.Hex("#404859"),
		SelectedAccent:   style.Hex("#BBE1EC"),
	})
}

func buildLiquidGlassLight(id string) AppTheme {
	base := *ui.LightTheme()
	base.Dark = false
	base.Background = style.Hex("#F5F5F7")
	base.Surface = style.Hex("#FFFFFF")
	base.SurfaceHover = style.Hex("#EBEBF0")
	base.SurfacePressed = style.Hex("#DFDFE6")
	base.Border = style.Hex("#D1D1D6")
	base.Text = style.Hex("#1D1D1F")
	base.TextMuted = style.Hex("#5C5C62")
	base.Accent = style.Hex("#0066D4")
	base.AccentHover = style.Hex("#005CC0")
	base.AccentPressed = style.Hex("#004DA3")
	base.AccentText = style.Hex("#FFFFFF")
	base.Danger = style.Hex("#D70015")
	base.Warning = style.Hex("#A65300")
	base.Success = style.Hex("#1E7B34")
	base.Selection = style.RGBA(0, 113, 236, 0.14)
	base.Focus = style.RGBA(0, 113, 236, 0.55)
	base.Scrollbar = style.RGBA(29, 29, 31, 0.24)

	return finalizeTheme(id, base, style.RGBA(0, 0, 0, 0.03), GlassUIFontFamily, GlassMonoFontFamily, AppTheme{
		Chrome:         ChromeLiquidGlass,
		WindowBackdrop: BackdropTabbed,
		GlassClarity:   0.35,
		GraphLanes: [8]style.Color{
			style.Hex("#0071EC"),
			style.Hex("#1E7B34"),
			style.Hex("#AD5600"),
			style.Hex("#8944AB"),
			style.Hex("#0071A4"),
			style.Hex("#D70015"),
			style.Hex("#3634A3"),
			style.Hex("#A05A00"),
		},
		WorkingCopy:      style.Hex("#0066D4"),
		Workspace:        style.Hex("#0071A4"),
		Bookmark:         style.Hex("#1E7B34"),
		RemoteBookmark:   style.Hex("#0071A4"),
		Tag:              style.Hex("#8944AB"),
		Conflict:         style.Hex("#D70015"),
		Divergent:        style.Hex("#A65300"),
		Immutable:        style.Hex("#636366"),
		Added:            style.Hex("#1E7B34"),
		Modified:         style.Hex("#0066D4"),
		Deleted:          style.Hex("#D70015"),
		Renamed:          style.Hex("#8944AB"),
		ReviewUnreviewed: style.Hex("#5C5C62"),
		ReviewConfirmed:  style.Hex("#1E7B34"),
		ReviewPending:    style.Hex("#A65300"),
		ReviewStale:      style.Hex("#D70015"),
		ConsoleBg:        style.Hex("#F2F2F7"),
		PanelDivider:     style.Hex("#DCDCE0"),
		HeaderBg:         style.Hex("#ECECF0"),
		SidebarBg:        style.Hex("#EFEFF4"),
		CardBg:           style.Hex("#FFFFFF"),
		SubtleBorder:     style.Hex("#E5E5EA"),
		SelectedAccent:   style.Hex("#005FC7"),
	})
}

func buildLiquidGlassDark(id string) AppTheme {
	base := *ui.DarkTheme()
	base.Dark = true
	base.Background = style.Hex("#1C1C1E")
	base.Surface = style.Hex("#2C2C2E")
	base.SurfaceHover = style.Hex("#38383A")
	base.SurfacePressed = style.Hex("#444446")
	base.Border = style.Hex("#3A3A3C")
	base.Text = style.Hex("#F5F5F7")
	base.TextMuted = style.Hex("#B3B3B7")
	base.Accent = style.Hex("#0068D0")
	base.AccentHover = style.Hex("#0973DD")
	base.AccentPressed = style.Hex("#0057B0")
	base.AccentText = style.Hex("#FFFFFF")
	base.Danger = style.Hex("#FF6961")
	base.Warning = style.Hex("#FFB340")
	base.Success = style.Hex("#30D158")
	base.Selection = style.RGBA(10, 132, 255, 0.24)
	base.Focus = style.RGBA(10, 132, 255, 0.72)
	base.Scrollbar = style.RGBA(245, 245, 247, 0.26)

	return finalizeTheme(id, base, style.RGBA(255, 255, 255, 0.045), GlassUIFontFamily, GlassMonoFontFamily, AppTheme{
		Chrome:         ChromeLiquidGlass,
		WindowBackdrop: BackdropTabbed,
		GlassClarity:   0.35,
		GraphLanes: [8]style.Color{
			style.Hex("#64B5FF"),
			style.Hex("#30D158"),
			style.Hex("#FFB340"),
			style.Hex("#DA8FFF"),
			style.Hex("#64D2FF"),
			style.Hex("#FF6961"),
			style.Hex("#7D7AFF"),
			style.Hex("#FFD426"),
		},
		WorkingCopy:      style.Hex("#0068D0"),
		Workspace:        style.Hex("#64D2FF"),
		Bookmark:         style.Hex("#30D158"),
		RemoteBookmark:   style.Hex("#64D2FF"),
		Tag:              style.Hex("#DA8FFF"),
		Conflict:         style.Hex("#FF6961"),
		Divergent:        style.Hex("#FFB340"),
		Immutable:        style.Hex("#98989D"),
		Added:            style.Hex("#30D158"),
		Modified:         style.Hex("#74B9FF"),
		Deleted:          style.Hex("#FF6961"),
		Renamed:          style.Hex("#DA8FFF"),
		ReviewUnreviewed: style.Hex("#B3B3B7"),
		ReviewConfirmed:  style.Hex("#30D158"),
		ReviewPending:    style.Hex("#FFB340"),
		ReviewStale:      style.Hex("#FF6961"),
		ConsoleBg:        style.Hex("#161618"),
		PanelDivider:     style.Hex("#38383A"),
		HeaderBg:         style.Hex("#202023"),
		SidebarBg:        style.Hex("#232326"),
		CardBg:           style.Hex("#2C2C2E"),
		SubtleBorder:     style.Hex("#323235"),
		SelectedAccent:   style.Hex("#74B9FF"),
	})
}
