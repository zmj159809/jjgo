package uiapp

import (
	"jjgo/internal/i18n"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNodeActionConfirmation_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createRealTestRepo(t)
	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repository ready", func() bool { p := app.activeProject(); return p != nil && !p.Loading && p.WorkingCopy != nil })
	p := app.activeProject()
	source := *p.WorkingCopy
	target := p.findRevisionByCommitID(source.Parents[0])
	if target == nil {
		t.Fatal("no test target")
	}
	app.promptRebaseHere(p, source)
	if app.confirmDlg.Open {
		t.Fatal("offered self rebase")
	}
	app.promptRebaseHere(p, *target)
	tt.Frame()
	if !strings.Contains(app.confirmDlg.CommandPreview, "rebase -r") || !strings.Contains(app.confirmDlg.CommandPreview, target.CommitID) {
		t.Fatal("missing pinned rebase preview")
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	app.promptRebaseHere(p, *target)
	tt.Frame()
	path := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(path, []byte("edit while dialog open"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Confirm"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "stale confirmation refused", func() bool { return !p.Loading && p.StatusErr != "" })
	if data, e := os.ReadFile(path); e != nil || string(data) != "edit while dialog open" {
		t.Fatalf("stale confirm clobbered %q", data)
	}
}
