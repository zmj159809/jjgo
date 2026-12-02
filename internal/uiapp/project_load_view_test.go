package uiapp

import (
	"context"
	"path/filepath"
	"testing"

	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestInitialRepositoryLoadErrorAndRetry(t *testing.T) {
	dir := createRealTestRepo(t)
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	a.runner.SetConfig(filepath.Join(t.TempDir(), "missing-jj"), 0)
	a.OpenDirectory(dir)
	waitUntil(t, tt, q, "initial repository error", func() bool {
		p := a.activeProject()
		return p != nil && !p.Loading && p.StatusErr != ""
	})
	p := a.activeProject()
	if !tt.HasText(a.tr.T("repo.load_failed")) || tt.HasText(a.tr.T("log.empty_revs")) {
		t.Fatalf("initial failure must not show an empty revision list: %q", tt.Texts())
	}
	if err := tt.Click(a.tr.T("repo.copy_error")); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != p.StatusErr {
		t.Fatalf("clipboard = %q, want %q", tt.Clipboard(), p.StatusErr)
	}

	a.runner.SetConfig("jj", 0)
	if err := tt.Click(a.tr.T("toolbar.refresh")); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(a.tr.T("repo.loading")) {
		t.Fatalf("retry must show repository loading: %q", tt.Texts())
	}
	waitUntil(t, tt, q, "visible revision after retry", func() bool {
		return !p.Loading && p.OpID != "" && tt.HasText("wip: edit hello")
	})
}

func TestWatcherRefreshCompletesSupersededLoad(t *testing.T) {
	dir := createRealTestRepo(t)
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	opID, err := jj.NewClient(dir, a.runner).CurrentOpID(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	// Do not drain UI work while starting the second generation: its result
	// supersedes the original open request even if that request finishes first.
	a.activateRepo(dir)
	p := a.activeProject()
	a.refreshProjectAtOp(p, opID)
	waitUntil(t, tt, q, "completed watcher snapshot", func() bool { return p.OpID == opID })
	if p.Loading || p.BusyMsg != "" || p.StatusErr != "" || !tt.HasText("wip: edit hello") {
		t.Fatalf("watcher left stale load state: loading=%v busy=%q error=%q texts=%q", p.Loading, p.BusyMsg, p.StatusErr, tt.Texts())
	}
}
