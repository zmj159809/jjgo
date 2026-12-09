package uiapp

import (
	"context"
	"strings"
	"testing"

	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestParallelizeMultiSelection_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir, r, _ := createShortM3Repo(t, "parallelize")
	ctx := context.Background()
	run := func(args ...string) string {
		t.Helper()
		res := r.Run(ctx, jj.RunRequest{Dir: dir, Args: args})
		if res.Err != nil {
			t.Fatalf("%v: %v %s", args, res.Err, res.Stderr)
		}
		return strings.TrimSpace(res.Stdout)
	}
	rev := func(revset, template string) string {
		t.Helper()
		return strings.TrimSpace(run("log", "-r", revset, "--no-graph", "-T", template))
	}

	run("describe", "-m", "para base", "-r", "@")
	baseID := rev("@", "commit_id")
	run("new", "-m", "para one")
	firstID, firstChange := rev("@", "commit_id"), rev("@", "change_id")
	run("new", "-m", "para two")
	secondID, secondChange := rev("@", "commit_id"), rev("@", "change_id")

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "parallelize repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && tt.HasText("para one") && tt.HasText("para two")
	})
	p := app.activeProject()

	p.LogSelection.Clear()
	p.LogSelection.Add(firstID)
	p.LogSelection.Add(secondID)
	tt.Frame()
	if !tt.HasText("2 revisions selected:") || !tt.HasText("Parallelize...") {
		t.Fatalf("expected 2-selection banner with Parallelize, texts=%q", tt.Texts())
	}

	if err := tt.Click("Parallelize..."); err != nil {
		t.Fatalf("click Parallelize: %v", err)
	}
	tt.Frame()
	if !app.confirmDlg.Open {
		t.Fatal("expected confirm dialog to open for parallelize")
	}
	preview := app.confirmDlg.CommandPreview
	if !strings.Contains(preview, "jj parallelize") {
		t.Fatalf("expected command preview to contain %q, got %q", "jj parallelize", preview)
	}
	for _, id := range []string{firstID, secondID} {
		if !strings.Contains(preview, id) {
			t.Fatalf("expected command preview %q to contain %q", preview, id)
		}
	}

	if err := tt.Click("Confirm"); err != nil {
		t.Fatalf("click Confirm: %v", err)
	}
	waitUntil(t, tt, q, "revisions parallelized", func() bool {
		if p.Loading {
			return false
		}
		seen := 0
		for _, r := range p.Revisions {
			if r.ChangeID != firstChange && r.ChangeID != secondChange {
				continue
			}
			seen++
			if len(r.Parents) != 1 || r.Parents[0] != baseID {
				return false
			}
		}
		return seen == 2
	})
}
