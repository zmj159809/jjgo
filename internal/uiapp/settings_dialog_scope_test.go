package uiapp

import (
	"context"
	"path/filepath"
	"testing"

	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestSettingsScopeSwitchShowsScopedConfig_Slow(t *testing.T) {
	markSlowTest(t)
	requireJJBinary(t)

	userFile := filepath.Join(t.TempDir(), "jj-config.toml")
	t.Setenv("JJ_CONFIG", userFile)
	dir := createNamedTestRepo(t, "scope-repo", "scope test")
	ctx := context.Background()
	runner := jj.NewExecRunner("jj")
	if err := jj.SetJJConfig(ctx, runner, dir, "user", "user.name", "User Scope"); err != nil {
		t.Fatalf("set user name: %v", err)
	}
	if err := jj.SetJJConfig(ctx, runner, dir, "repo", "user.name", "Repo Scope"); err != nil {
		t.Fatalf("set repo name: %v", err)
	}

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading
	})
	app.openSettingsDialog(SettingsTabJujutsu)
	waitUntil(t, tt, q, "repo scoped config loaded", func() bool {
		return !app.settingsDlg.JJLoading &&
			app.settingsDlg.JJConfigScope == "repo" &&
			app.settingsDlg.JJUserName == "Repo Scope" &&
			app.settingsDlg.JJConfigPath != userFile
	})

	if err := tt.Click("Global (--user)"); err != nil {
		t.Fatalf("click user scope: %v", err)
	}
	waitUntil(t, tt, q, "user scoped config loaded", func() bool {
		return !app.settingsDlg.JJLoading &&
			app.settingsDlg.JJConfigScope == "user" &&
			app.settingsDlg.JJUserName == "User Scope" &&
			app.settingsDlg.JJConfigPath == userFile
	})
}
