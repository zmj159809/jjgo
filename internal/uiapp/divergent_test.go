package uiapp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestDivergentCompareAndDiscard(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("JJ_CONFIG", filepath.Join(t.TempDir(), "config.toml"))
	dir, r, _ := createShortM3Repo(t, "forks")
	ctx := context.Background()
	run := func(args ...string) string {
		t.Helper()
		res := r.Run(ctx, jj.RunRequest{Dir: dir, Args: args})
		if res.Err != nil {
			t.Fatalf("%v: %v %s", args, res.Err, res.Stderr)
		}
		return strings.TrimSpace(res.Stdout)
	}
	if err := os.WriteFile(filepath.Join(dir, "fork.txt"), []byte("first\n"), 0644); err != nil {
		t.Fatal(err)
	}
	run("describe", "-m", "first version")
	older := run("log", "--no-graph", "-r", "@", "-T", "commit_id")
	if err := os.WriteFile(filepath.Join(dir, "fork.txt"), []byte("second\n"), 0644); err != nil {
		t.Fatal(err)
	}
	run("describe", "-m", "second version")
	run("new", "-m", "retain second")
	run("new", older, "-m", "retain first")
	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "divergence detected", func() bool { p := app.activeProject(); return p != nil && !p.Loading && len(p.Divergent) == 2 })
	p := app.activeProject()
	keep := p.Divergent[0]
	drop := p.Divergent[1]
	if keep.ChangeOffset == drop.ChangeOffset {
		t.Fatal("missing distinct JJ offsets")
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("Compare forks")
	waitUntil(t, tt, q, "fork comparison", func() bool { return p.ActiveView == ViewCompare && !p.CompareLoading })
	if p.CompareFromRev != keep.CommitID || p.CompareToRev != drop.CommitID || p.CompareErr != "" || len(p.CompareFiles) != 1 || p.CompareFiles[0].Path != "fork.txt" {
		t.Fatalf("wrong fork comparison: %v (%s)", p.CompareFiles, p.CompareErr)
	}
	click("Discard other fork…")
	if !app.confirmDlg.Open || !strings.Contains(app.confirmDlg.CommandPreview, drop.CommitID) {
		t.Fatal("missing exact target in confirmation")
	}
	click("Cancel")
	if len(p.Divergent) != 2 {
		t.Fatal("cancel discarded a fork")
	}
	click("Discard other fork…")
	click("Confirm")
	waitUntil(t, tt, q, "discarded only peer", func() bool { return !p.Loading && len(p.Divergent) == 0 })
	if got := run("log", "--no-graph", "-r", "change_id("+keep.ChangeID+")", "-T", "commit_id"); got != keep.CommitID {
		t.Fatalf("kept %s; want %s", got, keep.CommitID)
	}
}
