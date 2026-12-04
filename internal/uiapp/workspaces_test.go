package uiapp

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestGraphCurrentWorkspaceBadgeAndWorkspacesDisplay(t *testing.T) {
	dir := createRealTestRepo(t)
	runner := jj.NewExecRunner("jj")
	ctx := context.Background()

	ws2Dir := filepath.Join(t.TempDir(), "ws-feature")
	if res := runner.Run(ctx, jj.RunRequest{
		Dir:  dir,
		Args: []string{"workspace", "add", ws2Dir, "--name", "ws-feature"},
	}); res.Err != nil {
		t.Fatalf("jj workspace add: %v (%s)", res.Err, res.Stderr)
	}
	if err := jj.NewClient(ws2Dir, runner).Describe(ctx, "@", "feat: secondary workspace work"); err != nil {
		t.Fatalf("describe secondary workspace: %v", err)
	}

	app, tt, q := newTestApp(t, i18n.LocaleZhHans)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo and workspaces loaded (zh-Hans)", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && len(p.Workspaces) == 2 && len(p.Revisions) >= 3
	})
	p := app.activeProject()

	if !tt.HasText("当前工作区") {
		t.Fatalf("expected prominent '当前工作区' badge in graph, texts=%q", tt.Texts())
	}
	if slices.Contains(tt.Texts(), "@") {
		t.Fatalf("unexpected bare '@' badge text in UI, texts=%q", tt.Texts())
	}
	for _, want := range []string{"工作区 (2)", "default", "ws-feature", "当前"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q visible in UI, texts=%q", want, tt.Texts())
		}
	}

	var wsFeature jj.Workspace
	for _, ws := range p.Workspaces {
		if ws.Name == "ws-feature" {
			wsFeature = ws
			break
		}
	}
	if wsFeature.TargetCommitID == "" || wsFeature.Root == "" {
		t.Fatalf("missing ws-feature metadata: %+v", wsFeature)
	}

	// Click the workspace root path in the sidebar row to jump to its commit.
	if err := tt.Click(wsFeature.Root); err != nil {
		t.Fatalf("click ws-feature sidebar row: %v", err)
	}
	tt.Frame()
	if p.SelectedCommitID != wsFeature.TargetCommitID {
		t.Fatalf("SelectedCommitID = %q, want %q", p.SelectedCommitID, wsFeature.TargetCommitID)
	}

	// Open ws-feature in a new project tab using the inline action button.
	if err := tt.Click(app.tr.T("refs.workspace_open_tab") + " ws-feature"); err != nil {
		t.Fatalf("click open ws-feature tab: %v", err)
	}
	waitUntil(t, tt, q, "ws-feature opened in second tab", func() bool {
		ap := app.activeProject()
		if len(app.projectOrder) != 2 || ap == nil || ap.Loading {
			return false
		}
		cur := ap.currentWorkspace()
		return cur != nil && cur.Name == "ws-feature"
	})

	// Also verify English localization.
	appEn, ttEn, qEn := newTestApp(t, i18n.LocaleEn)
	appEn.OpenDirectory(dir)
	waitUntil(t, ttEn, qEn, "repo and workspaces loaded (en)", func() bool {
		ap := appEn.activeProject()
		return ap != nil && !ap.Loading && len(ap.Workspaces) == 2
	})
	if !ttEn.HasText("Current Workspace") {
		t.Fatalf("expected 'Current Workspace' badge in English UI, texts=%q", ttEn.Texts())
	}
	if !ttEn.HasText("Workspaces (2)") {
		t.Fatalf("expected 'Workspaces (2)' header in English UI, texts=%q", ttEn.Texts())
	}
}
