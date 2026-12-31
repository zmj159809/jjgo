package uiapp

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/workspace"
)

func TestSplitRatiosPersistAndRestore(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.DefaultConfig()
	entry := cfg.UpsertProject(t.TempDir(), time.Now())
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatalf("seed config.Save: %v", err)
	}
	app := NewApp(Options{ConfigPath: cfgPath, Config: cfg, Translator: i18n.NewTranslator(i18n.LocaleEn)})
	defer app.Close()

	proj := &workspace.Project{ID: entry.ID, Name: entry.Name, Path: entry.Path}
	p := newProjectUIState(proj, nil, editor.DiffSplit, ViewLog, "default")
	p.SplitSignals.Refs.Set(24)
	p.SplitSignals.Files.Set(37)
	p.SplitSignals.Log.Set(61)
	p.SplitSignals.PreviewSide.Set(44)
	p.SplitSignals.Conflict.Set(23)

	app.syncProjectSplitRatios(p)
	app.flushPendingConfigSave()
	app.WaitIdle()

	loaded, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	gotEntry, ok := loaded.FindProject(entry.ID)
	if !ok {
		t.Fatal("missing saved project")
	}
	if gotEntry.SplitRatios["refs"] != 24 || gotEntry.SplitRatios["files"] != 37 || gotEntry.SplitRatios["log"] != 61 || gotEntry.SplitRatios["preview_side"] != 44 || gotEntry.SplitRatios["conflict"] != 23 {
		t.Fatalf("unexpected persisted ratios: %+v", gotEntry.SplitRatios)
	}

	restored := newProjectUIState(proj, nil, editor.DiffSplit, ViewLog, "default")
	gotEntry.SplitRatios["ops"] = 99 // 无效比例应被忽略
	restored.applySavedSplitRatios(gotEntry.SplitRatios)
	if restored.RefsSplitRatio != 24 || restored.FileSplitRatio != 37 || restored.LogSplitRatio != 61 || restored.Preview.SideSplitRatio != 44 || restored.ConflictSplitRatio != 23 {
		t.Fatalf("unexpected restored ratios: refs=%v files=%v log=%v preview=%v conflict=%v", restored.RefsSplitRatio, restored.FileSplitRatio, restored.LogSplitRatio, restored.Preview.SideSplitRatio, restored.ConflictSplitRatio)
	}
	if restored.OpsSplitRatio != 48 {
		t.Fatalf("out-of-range ratio overwrote default: %v", restored.OpsSplitRatio)
	}
}

func TestJumpToRevisionByIDSelectsVisibleCommit(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	app, _, _ := newTestApp(t, i18n.LocaleEn)
	p := newProjectUIState(&workspace.Project{ID: "p1", Name: "repo", Path: t.TempDir(), Client: jj.NewClient(t.TempDir(), noopTestRunner{})}, nil, editor.DiffSplit, ViewCompare, "default")
	p.OpID = "op-1"
	p.Revisions = []jj.Revision{
		{CommitID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", ChangeID: "kpqrstuv", ChangeIDShort: "kp"},
		{CommitID: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", ChangeID: "zyxwvuts", ChangeIDShort: "zy"},
	}

	app.jumpToRevisionByID(p, "", "zy")
	if p.ActiveView != ViewLog || p.SelectedCommitID != "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" || p.SelectedRow != 1 {
		t.Fatalf("unexpected jump state: view=%v commit=%q row=%d", p.ActiveView, p.SelectedCommitID, p.SelectedRow)
	}

	app.jumpToRevisionByID(p, "cccccccccccccccccccccccccccccccccccccccc", "mn")
	if p.RevsetQuery != "cccccccccccccccccccccccccccccccccccccccc" || p.LogSearchText != "cccccccccccccccccccccccccccccccccccccccc" {
		t.Fatalf("missing fallback revset query: %q / %q", p.RevsetQuery, p.LogSearchText)
	}
}
