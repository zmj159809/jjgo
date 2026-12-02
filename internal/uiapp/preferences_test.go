package uiapp

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/theme"
)

func TestPreferencesCategoriesAndLocalSave(t *testing.T) {
	app, tt, _ := newTestApp(t, i18n.LocaleEn)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v (texts=%q)", label, err, tt.Texts())
		}
	}
	requireText := func(label string) {
		t.Helper()
		if !tt.HasText(label) {
			t.Fatalf("expected %q, got %q", label, tt.Texts())
		}
	}

	tt.Key(ui.Ctrl, ui.KeyComma)
	for _, page := range []int{preferencesAppearance, preferencesFonts, preferencesJujutsu, preferencesShortcuts, preferencesAbout} {
		requireText(app.tr.T(preferencesPrefix + "page." + preferencesPages[page].id))
	}
	click("Fonts")
	requireText("Font preview")
	fill := func(label, value string) {
		t.Helper()
		field, ok := tt.AccessByRole(ui.RoleTextField, label)
		if !ok {
			t.Fatalf("missing text field %q", label)
		}
		b := field.Bounds
		tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
		tt.Type(value)
	}
	fill("Interface font families", "Segoe UI")
	fill("Monospace font families", "Consolas")

	click("Jujutsu")
	requireText(app.tr.T(preferencesPrefix + "jj_binary"))
	click("Keyboard Shortcuts")
	for _, keys := range []string{"Ctrl+,", "Ctrl+O", "Alt+1", "Alt+2", "Ctrl+K"} {
		requireText(keys)
	}
	click("About")
	requireText("Local configuration file")
	requireText(app.cfgPath)
	if app.cfg.UIFontFamily != "" || app.cfg.MonoFontFamily != "" {
		t.Fatal("font edits should be staged until Save")
	}
	click("Save")

	cfg, err := config.Load(app.cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UIFontFamily != "Segoe UI" || cfg.MonoFontFamily != "Consolas" {
		t.Fatalf("font edits not persisted across category navigation: %#v", cfg)
	}
	want := theme.Resolve(cfg.ThemeID, false).WithFontFamilies(cfg.UIFontFamily, cfg.MonoFontFamily)
	if app.theme.UI.Font != want.UI.Font || app.theme.MonoFont.Family != want.MonoFont.Family {
		t.Fatalf("font edits not applied: UI=%q monospace=%q", app.theme.UI.Font, app.theme.MonoFont.Family)
	}

	tt.Key(ui.Ctrl, ui.KeyComma)
	if want := preferencesAppearance; app.settingsDlg.Page != want {
		t.Fatalf("opening preferences: active category = %d, want %d", app.settingsDlg.Page, want)
	}
	click("Fonts")
	if app.settingsDlg.UIFontFamily != cfg.UIFontFamily || app.settingsDlg.MonoFontFamily != cfg.MonoFontFamily {
		t.Fatal("reopening preferences did not load saved font settings")
	}
	tt.Key(0, ui.KeyEscape)
	if app.settingsDlg.Open {
		t.Fatal("Escape did not dismiss Preferences")
	}
}

func TestPreferencesRejectInvalidNumbersAndResetJJPath(t *testing.T) {
	app, tt, _ := newTestApp(t, i18n.LocaleEn)
	app.cfg.JJBinary = "custom-jj"
	a := &app.settingsDlg
	app.openSettingsDialog()
	clickSave := func() {
		t.Helper()
		tt.Frame()
		if err := tt.Click("Save"); err != nil {
			t.Fatalf("click Save: %v (texts=%q)", err, tt.Texts())
		}
	}
	a.JJBinary = "  "
	a.LogLimitText = "0"
	clickSave()
	if !a.Open || a.Page != preferencesJujutsu || !tt.HasText(app.tr.T(preferencesPrefix+"invalid_log_limit")) {
		t.Fatalf("invalid log limit should keep Preferences open on Jujutsu: texts=%q", tt.Texts())
	}
	a.LogLimitText = "150"
	a.RemoteTimeoutTxt = "not a number"
	clickSave()
	if !a.Open || !tt.HasText(app.tr.T(preferencesPrefix+"invalid_remote_timeout")) {
		t.Fatalf("invalid remote timeout should keep Preferences open: texts=%q", tt.Texts())
	}
	if app.cfg.JJBinary != "custom-jj" || app.cfg.LogLimit != config.DefaultLogLimit {
		t.Fatalf("invalid preferences must not apply any changes: jj=%q log limit=%d", app.cfg.JJBinary, app.cfg.LogLimit)
	}
	a.RemoteTimeoutTxt = "60"
	clickSave()
	if a.Open || app.cfg.JJBinary != config.DefaultJJBinary || app.cfg.LogLimit != 150 || app.cfg.RemoteTimeoutSec != 60 {
		t.Fatalf("expected valid preferences to save with default jj binary: open=%v, cfg=%#v", a.Open, app.cfg)
	}
}
