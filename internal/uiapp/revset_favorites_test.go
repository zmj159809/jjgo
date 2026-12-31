package uiapp

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func clickAccessibleButton(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleButton, name)
	if !ok {
		t.Fatalf("missing accessible button %q in %+v", name, tt.AccessAll())
	}
	tt.ClickAt(ui.Point{X: info.Bounds.X+info.Bounds.W/2, Y: info.Bounds.Y+info.Bounds.H/2})
	tt.Frame()
}

func requireSavedFavorite(t *testing.T, path, projectID string) []config.RevsetFavorite {
	t.Helper()
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}
	entry, ok := cfg.FindProject(projectID)
	if !ok {
		t.Fatalf("project %q missing from config", projectID)
	}
	return entry.RevsetFavorites
}

func TestRevsetFavoriteSaveEditReuseAndDelete(t *testing.T) {
	t.Parallel()
	app, tt, _ := newTestApp(t, i18n.LocaleEn)
	p := attachTestProject(app, "saved-revsets", "saved-revsets", "/tmp/saved-revsets", []jj.Revision{
		{ChangeID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", ChangeIDShort: "aa", CommitID: "1111111111111111111111111111111111111111", Description: "one"},
	})
	app.cfg.Projects = []config.ProjectEntry{{
		ID:   p.ID,
		Name: p.Name,
		Path: p.Path,
	}}
	if err := config.Save(app.cfgPath, app.cfg); err != nil {
		t.Fatalf("seed config.Save: %v", err)
	}
	p.OpID = "op"
	p.RevsetQuery = "mine()"
	p.LogSearchTextSig.Set("mine()")
	tt.Frame()

	if err := tt.Click(app.tr.T("log.saved.menu")); err != nil {
		t.Fatalf("open saved menu: %v", err)
	}
	tt.Frame()
	if err := tt.Click(app.tr.T("log.saved.save_current")); err != nil {
		t.Fatalf("open save-current dialog: %v", err)
	}
	tt.Frame()
	if !app.revsetFavDlg.Open || app.revsetFavDlg.Expression != "mine()" {
		t.Fatalf("unexpected save dialog state: %+v", app.revsetFavDlg)
	}
	app.revsetFavDlg.nameSig.Set("Mine only")
	tt.Frame()
	if err := tt.Click(app.tr.T("log.saved.dialog.save")); err != nil {
		t.Fatalf("save favorite: %v", err)
	}
	tt.Frame()
	favorites := requireSavedFavorite(t, app.cfgPath, p.ID)
	if len(favorites) != 1 || favorites[0].Name != "Mine only" || favorites[0].Expression != "mine()" {
		t.Fatalf("saved favorites = %#v, want Mine only / mine()", favorites)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.revsetFavDlg.Open {
		t.Fatal("Escape did not close saved Revset dialog")
	}
	p.RevsetQuery = ""
	p.LogSearchTextSig.Set("")
	tt.Frame()
	if err := tt.Click(app.tr.T("log.saved.menu")); err != nil {
		t.Fatalf("reopen saved menu: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Mine only"); err != nil {
		t.Fatalf("apply saved Revset: %v", err)
	}
	tt.Frame()
	if p.RevsetQuery != "mine()" || p.LogSearchText != "mine()" || p.RevsetPreset != "" {
		t.Fatalf("saved Revset not reused: query=%q draft=%q preset=%q", p.RevsetQuery, p.LogSearchText, p.RevsetPreset)
	}

	if err := tt.Click(app.tr.T("log.saved.menu")); err != nil {
		t.Fatalf("open saved menu for management: %v", err)
	}
	tt.Frame()
	if err := tt.Click(app.tr.T("log.saved.manage")); err != nil {
		t.Fatalf("open saved Revset manager: %v", err)
	}
	tt.Frame()
	clickAccessibleButton(t, tt, app.tr.Tf("log.saved.action.edit_named", "Mine only"))
	if app.revsetFavDlg.SelectedName != "Mine only" {
		t.Fatalf("edit did not select favorite: %+v", app.revsetFavDlg)
	}
	app.revsetFavDlg.nameSig.Set("Root only")
	app.revsetFavDlg.exprSig.Set("root()")
	tt.Frame()
	if err := tt.Click(app.tr.T("log.saved.dialog.save")); err != nil {
		t.Fatalf("update favorite: %v", err)
	}
	tt.Frame()
	favorites = requireSavedFavorite(t, app.cfgPath, p.ID)
	if len(favorites) != 1 || favorites[0].Name != "Root only" || favorites[0].Expression != "root()" {
		t.Fatalf("updated favorites = %#v, want Root only / root()", favorites)
	}

	clickAccessibleButton(t, tt, app.tr.Tf("log.saved.action.delete_named", "Root only"))
	favorites = requireSavedFavorite(t, app.cfgPath, p.ID)
	if len(favorites) != 0 {
		t.Fatalf("favorites after delete = %#v, want none", favorites)
	}
}

func TestSavedRevsetFavoriteAppliesRealQuery_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createRealTestRepo(t)
	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "real repository loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && len(p.Revisions) > 1
	})
	p := app.activeProject()
	app.cfg.UpdateProject(p.ID, func(entry *config.ProjectEntry) {
		entry.RevsetFavorites = []config.RevsetFavorite{{Name: "Root only", Expression: "root()"}}
	})
	tt.Frame()

	if err := tt.Click(app.tr.T("log.saved.menu")); err != nil {
		t.Fatalf("open saved Revset menu: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Root only"); err != nil {
		t.Fatalf("apply saved Revset: %v", err)
	}
	waitUntil(t, tt, q, "saved Revset query applied", func() bool {
		return !p.Loading && p.RevsetQuery == "root()" && len(p.Revisions) == 1 && p.Revisions[0].Root
	})
}
