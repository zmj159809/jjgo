package uiapp

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestJJConfigRowsAndFilters(t *testing.T) {
	t.Parallel()

	snapshot := jj.JJConfigSnapshot{
		UserName: "JJ User",
		Notes: map[string]string{
			`revset-aliases."mine()"`: "Review scope",
			"aliases.mine":            "Shortcut",
		},
		Entries: []jj.JJConfigEntry{
			{Name: "user.name", Value: `"JJ User"`, Source: "repo"},
			{Name: `revset-aliases."mine()"`, Value: `"mine()"`, Source: "repo"},
			{Name: "aliases.mine", Value: `["log"]`, Source: "user"},
			{Name: "ui.log-page-size", Value: "100", Source: "default"},
		},
	}
	rows := jjConfigRowsFromSnapshot(snapshot)
	if len(rows) != 3 {
		t.Fatalf("row count = %d, want 3", len(rows))
	}
	if rows[0].Name != `revset-aliases."mine()"` || rows[0].Note != "Review scope" {
		t.Fatalf("unexpected revset row: %+v", rows[0])
	}

	revsets := filteredJJConfigRows(rows, jjConfigFilterRevsets, "")
	if len(revsets) != 1 || rows[revsets[0]].Name != `revset-aliases."mine()"` {
		t.Fatalf("revset filter = %v", revsets)
	}
	aliases := filteredJJConfigRows(rows, jjConfigFilterAliases, "")
	if len(aliases) != 1 || rows[aliases[0]].Name != "aliases.mine" {
		t.Fatalf("alias filter = %v", aliases)
	}
	if got := filteredJJConfigRows(rows, jjConfigFilterAll, "Shortcut"); len(got) != 1 || rows[got[0]].Name != "aliases.mine" {
		t.Fatalf("search filter = %v", got)
	}

	rows[2].EditValue = "50"
	modified := filteredJJConfigRows(rows, jjConfigFilterModified, "")
	if len(modified) != 1 || rows[modified[0]].Name != "ui.log-page-size" {
		t.Fatalf("modified filter = %v", modified)
	}

	rows[0].Note = "Updated review scope"
	modified = filteredJJConfigRows(rows, jjConfigFilterModified, "")
	if len(modified) != 2 || rows[modified[0]].Name != `revset-aliases."mine()"` {
		t.Fatalf("note modification filter = %v", modified)
	}
}

func TestSettingsSavePersistsJJConfigNote_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()

	dir := createRealTestRepo(t)
	ctx := context.Background()
	runner := jj.NewExecRunner("jj")
	if err := jj.SetJJConfigJSON(ctx, runner, dir, "repo", `revset-aliases."mine()"`, `"mine()"`); err != nil {
		t.Fatalf("set revset alias: %v", err)
	}

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading
	})
	app.openSettingsDialog(SettingsTabJujutsu)
	waitUntil(t, tt, q, "jj config loaded", func() bool {
		return !app.settingsDlg.JJLoading && len(app.settingsDlg.JJConfigRows) > 0
	})

	found := false
	for index := range app.settingsDlg.JJConfigRows {
		if app.settingsDlg.JJConfigRows[index].Name == `revset-aliases."mine()"` {
			app.settingsDlg.JJConfigRows[index].Note = "Personal review scope"
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("revset row missing from settings: %+v", app.settingsDlg.JJConfigRows)
	}
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("click Save: %v", err)
	}
	waitUntil(t, tt, q, "jj config note saved", func() bool {
		snap, err := jj.ReadJJConfig(ctx, runner, dir, "repo")
		return err == nil && snap.Notes[`revset-aliases."mine()"`] == "Personal review scope"
	})
}

func TestSettingsScopeSwitchShowsScopedConfig_Slow(t *testing.T) {
	markSlowTest(t)
	requireJJBinary(t)

	userFile := filepath.Join(t.TempDir(), "jj-config.toml")
	t.Setenv("JJ_CONFIG", userFile)
	dir := createNamedTestRepo(t, "scope-repo", "scope test")
	ctx := context.Background()
	runner := jj.NewExecRunner("jj")
	if err := jj.SetJJConfigJSON(ctx, runner, dir, "user", "aliases.shared", `["user-value"]`); err != nil {
		t.Fatalf("set user alias: %v", err)
	}
	if err := jj.SetJJConfigJSON(ctx, runner, dir, "repo", "aliases.shared", `["repo-value"]`); err != nil {
		t.Fatalf("set repo alias: %v", err)
	}
	if err := jj.SetJJConfigNote(ctx, runner, dir, "user", "aliases.shared", "user note"); err != nil {
		t.Fatalf("set user note: %v", err)
	}
	if err := jj.SetJJConfigNote(ctx, runner, dir, "repo", "aliases.shared", "repo note"); err != nil {
		t.Fatalf("set repo note: %v", err)
	}

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading
	})
	app.openSettingsDialog(SettingsTabJujutsu)
	waitUntil(t, tt, q, "repo scoped config loaded", func() bool {
		row, ok := findJJConfigRow(app, "aliases.shared")
		return !app.settingsDlg.JJLoading && ok &&
			row.EditValue == `["repo-value"]` && row.Note == "repo note"
	})
	if app.settingsDlg.JJConfigScope != "repo" {
		t.Fatalf("initial scope = %q, want repo", app.settingsDlg.JJConfigScope)
	}
	repoRow, _ := findJJConfigRow(app, "aliases.shared")
	if !strings.Contains(repoRow.OtherValue, "user-value") || repoRow.OtherNote != "user note" {
		t.Fatalf("repo row missing user conflict: %+v", repoRow)
	}

	if err := tt.Click("Global (--user)"); err != nil {
		t.Fatalf("click user scope: %v", err)
	}
	waitUntil(t, tt, q, "user scoped config loaded", func() bool {
		row, ok := findJJConfigRow(app, "aliases.shared")
		return !app.settingsDlg.JJLoading && ok &&
			row.EditValue == `["user-value"]` && row.Note == "user note" &&
			app.settingsDlg.JJConfigPath == userFile
	})
	userRow, _ := findJJConfigRow(app, "aliases.shared")
	if !strings.Contains(userRow.OtherValue, "repo-value") || userRow.OtherNote != "repo note" {
		t.Fatalf("user row missing repo conflict: %+v", userRow)
	}
}

func findJJConfigRow(app *App, name string) (JJConfigRow, bool) {
	for _, row := range app.settingsDlg.JJConfigRows {
		if row.Name == name {
			return row, true
		}
	}
	return JJConfigRow{}, false
}
