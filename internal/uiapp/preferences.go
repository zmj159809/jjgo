package uiapp

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/branding"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/theme"
)

const (
	preferencesAppearance = iota
	preferencesFonts
	preferencesJujutsu
	preferencesShortcuts
	preferencesAbout
)

const preferencesPrefix = "dialog.settings."

var preferencesPages = [...]struct {
	id   string
	icon func() *ui.SVG
}{
	{"appearance", lucide.Palette},
	{"fonts", lucide.Type},
	{"jujutsu", lucide.GitBranch},
	{"shortcuts", lucide.Keyboard},
	{"about", lucide.Info},
}

// SettingsDialogState holds the window's editable preferences until Save.
type SettingsDialogState struct {
	Open               bool
	Page               int
	ThemeID            string
	Locale             string
	UIFontFamily       string
	MonoFontFamily     string
	BookmarkMode       string
	JJBinary           string
	LogLimitText       string
	RemoteTimeoutTxt   string
	ReviewGuardEnabled bool
	SelfEmailAliases   string
	ValidationKey      string
}

func (a *App) openSettingsDialog() {
	if a.settingsDlg.Open {
		return
	}
	loc := a.cfg.Locale
	if loc != i18n.LocaleZhHans && loc != i18n.LocaleEn {
		loc = ""
	}
	a.settingsDlg = SettingsDialogState{
		Open:               true,
		ThemeID:            a.cfg.ThemeID,
		Locale:             loc,
		UIFontFamily:       a.cfg.UIFontFamily,
		MonoFontFamily:     a.cfg.MonoFontFamily,
		BookmarkMode:       a.cfg.BookmarkSwitchMode,
		JJBinary:           a.cfg.JJBinary,
		LogLimitText:       strconv.Itoa(a.cfg.LogLimit),
		RemoteTimeoutTxt:   strconv.Itoa(a.cfg.RemoteTimeoutSec),
		ReviewGuardEnabled: a.cfg.ReviewGuardEnabled,
		SelfEmailAliases:   formatAliasesCSV(a.cfg.SelfEmailAliases),
	}
}

func (a *App) preferencesThemeID() string {
	if a.settingsDlg.Open && a.settingsDlg.ThemeID != "" {
		return a.settingsDlg.ThemeID
	}
	return a.cfg.ThemeID
}

func (a *App) renderSettingsDialog(c *ui.Context) {
	t := c.Theme()
	draft := &a.settingsDlg
	title := a.tr.T(preferencesPrefix + "title")
	components.Dialog(c.Key("settings-dialog"), &draft.Open, components.DialogOptions{Label: title}, func(panel ui.Element) {
		_, h := c.Size()
		panel.Width(748).Height(min(536, max(0, h-88))).Padding(0).Gap(0).Background(t.Background)
		ui.Row(c).FillWidth().Shrink(0).Height(58).Padding(0, 22).Gap(10).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.Settings()).Size(19, 19).TextColor(t.Accent)
			components.Text(c, title).Bold().FontSize(19)
		})
		ui.Box(c).FillWidth().Height(1).Shrink(0).Background(t.Border)
		ui.Row(c).Fill().MinHeight(0).Children(func() {
			a.renderPreferencesSidebar(c)
			ui.Box(c).Width(1).Shrink(0).Background(t.Border)
			page := preferencesPages[draft.Page]
			pageKey := preferencesPrefix + "page." + page.id
			ui.Scroll(c.Key(page.id)).Fill().MinWidth(0).MinHeight(0).Padding(20, 24).Gap(14).Children(func() {
				ui.Column(c).FillWidth().Gap(3).Children(func() {
					components.Text(c, a.tr.T(pageKey)).Bold().FontSize(21)
					components.Text(c, a.tr.T(pageKey+".description")).FontSize(13).TextColor(t.TextMuted)
				})
				switch draft.Page {
				case preferencesAppearance:
					a.renderAppearancePreferences(c)
				case preferencesFonts:
					a.renderFontPreferences(c)
				case preferencesJujutsu:
					a.renderJujutsuPreferences(c)
				case preferencesShortcuts:
					a.renderShortcutPreferences(c)
				case preferencesAbout:
					a.renderAboutPreferences(c)
				}
			})
		})
		ui.Box(c).FillWidth().Height(1).Shrink(0).Background(t.Border)
		ui.Row(c).FillWidth().Shrink(0).Height(60).Padding(0, 22).AlignItems(ui.Center).Gap(8).Children(func() {
			if draft.ValidationKey != "" {
				components.Text(c, a.tr.T(draft.ValidationKey)).FontSize(12).TextColor(t.Danger).Grow(1)
			} else {
				components.Text(c, a.tr.T(preferencesPrefix+"local")).FontSize(12).TextColor(t.TextMuted).Grow(1)
			}
			components.Button(c.Key("settings-cancel-btn"), a.tr.T("dialog.cancel"), components.ButtonSecondary).
				OnClick(func() { draft.Open = false })
			components.Button(c.Key("settings-save-btn"), a.tr.T("dialog.save"), components.ButtonPrimary).
				OnClick(a.applySettings)
		})
	})
}

func (a *App) renderPreferencesSidebar(c *ui.Context) {
	t := c.Theme()
	tabs := ui.TabsBase(c.Key("settings-categories"), &a.settingsDlg.Page, len(preferencesPages))
	tabs.List.Column().FocusGroup(ui.Vertical).Width(190).Padding(12).Gap(4).
		Background(t.Background.Mix(t.Text, .03)).Children(func() {
		for i, page := range preferencesPages {
			label := a.tr.T(preferencesPrefix + "page." + page.id)
			tab := tabs.Tab(i).FillWidth().Label(label).AlignItems(ui.Center).Padding(9, 10).Gap(9).Radius(t.Radius)
			selected := i == a.settingsDlg.Page
			if selected {
				tab.Background(t.SurfaceHover).Border(1, t.Border)
			} else {
				tab.Border(1, ui.Color{})
				if tab.Hovered() {
					tab.Background(t.Surface)
				}
			}
			tab.Children(func() {
				iconColor := t.TextMuted
				if selected {
					iconColor = t.Accent
				}
				components.Icon(c, page.icon()).Size(16, 16).Shrink(0).TextColor(iconColor)
				text := components.Text(c, label).SingleLine()
				if selected {
					text.Bold()
				}
			})
		}
	})
}

func preferencesCard(c *ui.Context, key string, build func()) {
	t := c.Theme()
	ui.Column(c.Key(key)).FillWidth().Padding(14).Gap(10).
		Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Children(build)
}

func (a *App) preferencesInput(c *ui.Context, id string, value *string, placeholder string) {
	ui.Column(c.Key(id)).FillWidth().Gap(4).Children(func() {
		label := a.tr.T(preferencesPrefix + id)
		components.Text(c, label).Bold().FontSize(12)
		components.TextBox(c, value, components.TextBoxOptions{}).Label(label).Placeholder(placeholder).FillWidth()
	})
}

func (a *App) preferencesSelect(c *ui.Context, id string, value *string, options []string, label func(string) string) {
	ui.Column(c.Key(id)).FillWidth().Gap(4).Children(func() {
		fieldLabel := a.tr.T(preferencesPrefix + id)
		components.Text(c, fieldLabel).Bold().FontSize(12)
		sel := components.Select(c.Key("select"), value)
		sel.Trigger.FillWidth().Label(fieldLabel).Children(func() {
			components.Text(c, label(*value)).SingleLine()
		})
		sel.Popup(func(_ ui.Element) {
			for _, option := range options {
				sel.Item(option).Children(func() { components.Text(c, label(option)).SingleLine() })
			}
		})
	})
}

func (a *App) renderAppearancePreferences(c *ui.Context) {
	draft := &a.settingsDlg
	preferencesCard(c, "appearance-card", func() {
		presets := theme.Presets()
		ids := make([]string, 0, len(presets))
		for _, preset := range presets {
			ids = append(ids, preset.ID)
		}
		a.preferencesSelect(c, "theme", &draft.ThemeID, ids, func(id string) string {
			for _, preset := range presets {
				if id == preset.ID {
					return a.tr.T(preset.LabelKey)
				}
			}
			return a.tr.T("theme.system")
		})
		a.preferencesSelect(c, "locale", &draft.Locale, []string{"", i18n.LocaleZhHans, i18n.LocaleEn}, func(value string) string {
			switch value {
			case i18n.LocaleZhHans:
				return "简体中文"
			case i18n.LocaleEn:
				return "English"
			default:
				return a.tr.T(preferencesPrefix + "locale_system")
			}
		})
	})
}

func (a *App) renderFontPreferences(c *ui.Context) {
	t := c.Theme()
	draft := &a.settingsDlg
	preferencesCard(c, "font-inputs", func() {
		a.preferencesInput(c, "ui_font", &draft.UIFontFamily, theme.UIFontFamily)
		a.preferencesInput(c, "mono_font", &draft.MonoFontFamily, theme.MonoFontFamily)
	})
	sample := theme.Resolve(a.preferencesThemeID(), t.Dark).WithFontFamilies(draft.UIFontFamily, draft.MonoFontFamily)
	preferencesCard(c, "font-preview", func() {
		components.Text(c, a.tr.T(preferencesPrefix+"font_preview")).FontSize(12).TextColor(t.TextMuted)
		components.Text(c, a.tr.T(preferencesPrefix+"font_sample")).Font(sample.UI.Font).FontSize(16)
		components.Text(c, "jj log -r 'ancestors(@, 5)'  0123456789").Font(sample.MonoFont.Family).FontSize(14)
	})
}

func (a *App) renderJujutsuPreferences(c *ui.Context) {
	t := c.Theme()
	draft := &a.settingsDlg
	preferencesCard(c, "jujutsu-commands", func() {
		a.preferencesInput(c, "jj_binary", &draft.JJBinary, config.DefaultJJBinary)
		components.Text(c, a.tr.T(preferencesPrefix+"jj_binary_hint")).FontSize(12).TextColor(t.TextMuted)
		a.preferencesSelect(c, "bm_mode", &draft.BookmarkMode, []string{"new", "edit"}, func(value string) string {
			if value == "edit" {
				return a.tr.T(preferencesPrefix + "bm_mode_edit")
			}
			return a.tr.T(preferencesPrefix + "bm_mode_new")
		})
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			ui.Column(c.Key("limit-column")).Grow(1).MinWidth(0).Children(func() {
				a.preferencesInput(c, "log_limit", &draft.LogLimitText, "")
			})
			ui.Column(c.Key("timeout-column")).Grow(1).MinWidth(0).Children(func() {
				a.preferencesInput(c, "remote_timeout", &draft.RemoteTimeoutTxt, "")
			})
		})
	})
	preferencesCard(c, "jujutsu-review", func() {
		components.Text(c, a.tr.T(preferencesPrefix+"review")).FontSize(12).Bold().TextColor(t.TextMuted)
		components.Checkbox(c.Key("settings-review-guard"), &draft.ReviewGuardEnabled, a.tr.T(preferencesPrefix+"review_guard"))
		components.Text(c, a.tr.T("review.git_store_help")).FontSize(12).TextColor(t.TextMuted).FillWidth()
		a.preferencesInput(c, "self_aliases", &draft.SelfEmailAliases, a.tr.T(preferencesPrefix+"self_aliases_placeholder"))
	})
}

type preferencesShortcut struct {
	action string
	keys   []string
}

func (a *App) renderShortcutPreferences(c *ui.Context) {
	// These are application shortcuts registered by installShortcuts, not the
	// platform's native menu accelerators or text-editing bindings.
	a.preferencesShortcutGroup(c, "application", []preferencesShortcut{
		{"toolbar.open_repo", []string{"Ctrl+O"}},
		{"dialog.settings.title", []string{"Ctrl+,"}},
	})
	a.preferencesShortcutGroup(c, "navigation", []preferencesShortcut{
		{"toolbar.view.log", []string{"Alt+1"}},
		{"toolbar.view.working", []string{"Alt+2", "Ctrl+K"}},
		{"toolbar.view.compare", []string{"Alt+3"}},
		{"toolbar.view.ops", []string{"Alt+4"}},
	})
	a.preferencesShortcutGroup(c, "repository", []preferencesShortcut{
		{"toolbar.new", []string{"Ctrl+N"}},
		{"toolbar.merge", []string{"Ctrl+M"}},
		{preferencesPrefix + "compare_selection", []string{"Ctrl+D"}},
		{"toolbar.fetch", []string{"Ctrl+T"}},
		{"toolbar.push", []string{"Ctrl+Shift+K"}},
		{"toolbar.undo", []string{"Ctrl+Z"}},
		{"toolbar.redo", []string{"Ctrl+Y", "Ctrl+Shift+Z"}},
		{"toolbar.refresh", []string{"F5"}},
	})
}

func (a *App) preferencesShortcutGroup(c *ui.Context, id string, shortcuts []preferencesShortcut) {
	t := c.Theme()
	preferencesCard(c, id, func() {
		components.Text(c, a.tr.T(preferencesPrefix+"shortcut_group."+id)).FontSize(12).Bold().TextColor(t.TextMuted)
		for _, shortcut := range shortcuts {
			ui.Row(c.Key(shortcut.action)).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				components.Text(c, a.tr.T(shortcut.action)).Grow(1)
				for _, keys := range shortcut.keys {
					components.Text(c, keys).SingleLine().Font(a.theme.MonoFont.Family).FontSize(12).
						Padding(3, 7).Radius(t.Radius).Border(1, t.Border).Background(t.Background)
				}
			})
		}
	})
}

func (a *App) renderAboutPreferences(c *ui.Context) {
	t := c.Theme()
	preferencesCard(c, "about-identity", func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Image(c, branding.Mark()).Size(30, 30)
			components.Text(c, "jjgo").Bold().FontSize(24)
		})
		version := mygo.App.Version()
		if version == "" {
			version = a.tr.T(preferencesPrefix + "dev_build")
		} else {
			version = a.tr.Tf(preferencesPrefix+"version", version)
		}
		components.Text(c, version).TextColor(t.TextMuted)
	})
	if a.cfgPath != "" {
		preferencesCard(c, "about-config", func() {
			components.Text(c, a.tr.T(preferencesPrefix+"config_path")).Bold().FontSize(12)
			components.Text(c, a.cfgPath).Font(a.theme.MonoFont.Family).SingleLine().Ellipsis("…").Tooltip(a.cfgPath)
			services := c.Services()
			ui.Row(c).Children(func() {
				components.Button(c, a.tr.T(preferencesPrefix+"copy_path"), components.ButtonSecondary).
					OnClick(func() { services.WriteClipboard(a.cfgPath) })
			})
		})
	}
}

func (a *App) applySettings() {
	draft := &a.settingsDlg
	logLimit, err := strconv.Atoi(strings.TrimSpace(draft.LogLimitText))
	if err != nil || logLimit <= 0 {
		draft.Page = preferencesJujutsu
		draft.ValidationKey = preferencesPrefix + "invalid_log_limit"
		return
	}
	remoteTimeout, err := strconv.Atoi(strings.TrimSpace(draft.RemoteTimeoutTxt))
	if err != nil || remoteTimeout <= 0 || int64(remoteTimeout) > int64((1<<63-1)/time.Second) {
		draft.Page = preferencesJujutsu
		draft.ValidationKey = preferencesPrefix + "invalid_remote_timeout"
		return
	}

	if draft.ThemeID != "" {
		a.cfg.ThemeID = draft.ThemeID
	}
	a.cfg.UIFontFamily = strings.TrimSpace(draft.UIFontFamily)
	a.cfg.MonoFontFamily = strings.TrimSpace(draft.MonoFontFamily)
	if draft.BookmarkMode == "edit" {
		a.cfg.BookmarkSwitchMode = "edit"
	} else {
		a.cfg.BookmarkSwitchMode = "new"
	}
	a.cfg.JJBinary = strings.TrimSpace(draft.JJBinary)
	if a.cfg.JJBinary == "" {
		a.cfg.JJBinary = config.DefaultJJBinary
	}
	a.cfg.LogLimit = logLimit
	a.cfg.RemoteTimeoutSec = remoteTimeout
	a.cfg.ReviewGuardEnabled = draft.ReviewGuardEnabled
	a.cfg.SelfEmailAliases = parseAliasesCSV(draft.SelfEmailAliases)

	if draft.Locale != a.cfg.Locale {
		a.cfg.Locale = draft.Locale
		locale := draft.Locale
		if locale == "" {
			locale = a.systemLocale
		}
		a.tr.SetLocale(locale)
		if a.onLocaleSync != nil {
			a.onLocaleSync(draft.Locale)
		}
	}
	a.runner.SetConfig(a.cfg.JJBinary, time.Duration(a.cfg.RemoteTimeoutSec)*time.Second)
	a.saveConfigQuietly()
	draft.Open = false

	if p := a.activeProject(); p != nil {
		p.ToastMsg = a.tr.T("toast.settings_saved")
	} else {
		a.globalToast = a.tr.T("toast.settings_saved")
	}
}
