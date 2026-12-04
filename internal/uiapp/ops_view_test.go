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

func TestOperationsViewHidesAndShowsSnapshots(t *testing.T) {
	t.Parallel()
	dir := createRealTestRepo(t)
	runner := jj.NewExecRunner("jj")
	ctx := context.Background()
	runJJ := func(args ...string) {
		t.Helper()
		res := runner.Run(ctx, jj.RunRequest{Dir: dir, Args: args})
		if res.Err != nil {
			t.Fatalf("jj %v failed: %v (%s)", args, res.Err, res.Stderr)
		}
	}

	target := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(target, []byte("snap 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runJJ("status")
	if err := os.WriteFile(target, []byte("snap 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runJJ("status")
	runJJ("new", "-m", "after-snapshots")

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && len(p.Operations) >= 4
	})
	p := app.activeProject()

	if err := tt.Click(app.tr.T("toolbar.view.ops")); err != nil {
		t.Fatalf("click Operations: %v", err)
	}
	waitUntil(t, tt, q, "operations view loaded", func() bool {
		return p.ActiveView == ViewOperations && !p.OpShowLoading && strings.TrimSpace(p.OpShowText) != ""
	})

	visible, snapCount := filterVisibleOperations(p.Operations, false)
	if snapCount < 2 || len(visible) == 0 || len(visible) != len(p.Operations)-snapCount {
		t.Fatalf("unexpected filter counts: total=%d visible=%d snapCount=%d", len(p.Operations), len(visible), snapCount)
	}
	if p.OpsShowSnapshots {
		t.Fatal("expected OpsShowSnapshots false by default")
	}
	if tt.HasText("snapshot working copy") {
		t.Fatalf("expected snapshot operations hidden by default, texts=%q", tt.Texts())
	}
	showLabel := app.tr.Tf("ops.snapshots.show", snapCount)
	hideLabel := app.tr.Tf("ops.snapshots.hide", snapCount)
	if !tt.HasText(showLabel) {
		t.Fatalf("expected toggle %q, texts=%q", showLabel, tt.Texts())
	}
	if sel := p.selectedOperation(); sel == nil || sel.Snapshot {
		t.Fatalf("expected default selected op to be non-snapshot, got %+v", sel)
	}

	// Click Show Snapshots -> snapshots become visible and button switches to Hide Snapshots.
	if err := tt.Click(showLabel); err != nil {
		t.Fatalf("click Show Snapshots: %v", err)
	}
	tt.Frame()
	if !p.OpsShowSnapshots || !tt.HasText("snapshot working copy") || !tt.HasText(hideLabel) {
		t.Fatalf("expected snapshots visible, show=%v texts=%q", p.OpsShowSnapshots, tt.Texts())
	}

	// Click Hide Snapshots -> snapshots are hidden again.
	if err := tt.Click(hideLabel); err != nil {
		t.Fatalf("click Hide Snapshots: %v", err)
	}
	tt.Frame()
	if p.OpsShowSnapshots || tt.HasText("snapshot working copy") || !tt.HasText(showLabel) {
		t.Fatalf("expected snapshots hidden again, show=%v texts=%q", p.OpsShowSnapshots, tt.Texts())
	}
}
