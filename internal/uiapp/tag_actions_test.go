package uiapp

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestTagCreateAndDeleteFromLogAndSidebar(t *testing.T) {
	dir := createRealTestRepo(t)
	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && len(p.Revisions) >= 3
	})
	p := app.activeProject()

	var wcRev, parentRev *jj.Revision
	for i := range p.Revisions {
		r := p.Revisions[i]
		if r.Root {
			continue
		}
		if r.CurrentWorkingCopy {
			wcRev = &r
		} else if r.Summary() == "feat: initial file" {
			parentRev = &r
		}
	}
	if wcRev == nil || parentRev == nil {
		t.Fatalf("missing wc/parent revisions: %+v", p.Revisions)
	}

	// 1. Create tag from sidebar Tags header button.
	if err := tt.Click(app.tr.T("refs.tag_create")); err != nil {
		t.Fatalf("click sidebar Create Tag: %v", err)
	}
	tt.Frame()
	if !app.tagDlg.Open || app.tagDlg.TargetCommitID != wcRev.CommitID {
		t.Fatalf("unexpected tagDlg state: %+v", app.tagDlg)
	}
	app.tagDlg.Name = "v1.0.0"
	tt.Frame()
	if err := tt.Click(app.tr.T("dialog.save")); err != nil {
		t.Fatalf("click Save tag: %v", err)
	}
	waitUntil(t, tt, q, "v1.0.0 tag created", func() bool {
		return !p.Loading && p.hasLocalTag("v1.0.0")
	})
	if !tt.HasText("v1.0.0") {
		t.Fatalf("expected v1.0.0 visible in UI, texts=%q", tt.Texts())
	}

	// 2. Duplicate guard warns without --allow-move, then moves with --allow-move.
	app.openTagCreateDialog(p, parentRev.CommitID)
	app.tagDlg.Name = "v1.0.0"
	tt.Frame()
	if !tt.HasText(app.tr.T("dialog.tag.exists_hint")) {
		t.Fatalf("expected duplicate tag warning, texts=%q", tt.Texts())
	}
	app.tagDlg.AllowMove = true
	tt.Frame()
	if err := tt.Click(app.tr.T("dialog.save")); err != nil {
		t.Fatalf("click Save moved tag: %v", err)
	}
	waitUntil(t, tt, q, "v1.0.0 moved to parentRev", func() bool {
		if p.Loading {
			return false
		}
		for _, tg := range p.localTagsForCommit(parentRev.CommitID) {
			if tg.Name == "v1.0.0" {
				return true
			}
		}
		return false
	})
	if tt.HasText("v1.0.0@git") {
		t.Fatalf("expected v1.0.0@git hidden when HideGitTrackingRefs is enabled, texts=%q", tt.Texts())
	}

	// 3. Delete directly from the left sidebar row delete button.
	if err := tt.Click(app.tr.T("refs.tag_delete") + " v1.0.0"); err != nil {
		t.Fatalf("click sidebar Delete Tag: %v", err)
	}
	tt.Frame()
	if !app.confirmDlg.Open || !strings.Contains(app.confirmDlg.CommandPreview, "jj tag delete -- v1.0.0") {
		t.Fatalf("expected tag delete confirmation dialog, dlg=%+v", app.confirmDlg)
	}
	if err := tt.Click(app.tr.T("dialog.confirm")); err != nil {
		t.Fatalf("confirm tag delete from sidebar: %v", err)
	}
	waitUntil(t, tt, q, "v1.0.0 deleted from sidebar", func() bool {
		return !p.Loading && !p.hasLocalTag("v1.0.0")
	})

	// 4. Right-click a revision row in the Commit Graph to create a tag, then delete it from the same right-click menu.
	rowRect, ok := tt.Find("feat: initial file")
	if !ok {
		t.Fatalf("expected 'feat: initial file' row in log, texts=%q", tt.Texts())
	}
	tt.RightClickAt(rowRect.X+10, rowRect.Y+rowRect.H/2)
	if err := tt.ChooseMenuItem(app.tr.T("refs.tag_create")); err != nil {
		t.Fatalf("choose Create Tag from log context menu: %v", err)
	}
	tt.Frame()
	if !app.tagDlg.Open || app.tagDlg.TargetCommitID != parentRev.CommitID {
		t.Fatalf("unexpected tagDlg from log context menu: %+v", app.tagDlg)
	}
	app.tagDlg.Name = "v2.0.0"
	tt.Frame()
	if err := tt.Click(app.tr.T("dialog.save")); err != nil {
		t.Fatalf("save v2.0.0 tag: %v", err)
	}
	waitUntil(t, tt, q, "v2.0.0 tag created via context menu", func() bool {
		return !p.Loading && p.hasLocalTag("v2.0.0")
	})

	rowRect, ok = tt.Find("feat: initial file")
	if !ok {
		t.Fatalf("expected 'feat: initial file' row after tagging, texts=%q", tt.Texts())
	}
	tt.RightClickAt(rowRect.X+10, rowRect.Y+rowRect.H/2)
	if err := tt.ChooseMenuItem(app.tr.Tf("refs.tag_delete_named", "v2.0.0")); err != nil {
		t.Fatalf("choose Delete Tag from log context menu: %v", err)
	}
	tt.Frame()
	if !app.confirmDlg.Open || !strings.Contains(app.confirmDlg.CommandPreview, "jj tag delete -- v2.0.0") {
		t.Fatalf("expected delete confirmation for v2.0.0, dlg=%+v", app.confirmDlg)
	}
	if err := tt.Click(app.tr.T("dialog.confirm")); err != nil {
		t.Fatalf("confirm delete v2.0.0: %v", err)
	}
	waitUntil(t, tt, q, "v2.0.0 deleted via log context menu", func() bool {
		return !p.Loading && !p.hasLocalTag("v2.0.0")
	})
}

func TestTagPushToRemoteFromSidebarAndPushDialog(t *testing.T) {
	dir := createRealTestRepo(t)
	bareDir := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--bare", bareDir).CombinedOutput(); err != nil {
		t.Skipf("git init --bare unavailable: %v (%s)", err, string(out))
	}

	runner := jj.NewExecRunner("jj")
	ctx := context.Background()
	if res := runner.Run(ctx, jj.RunRequest{Dir: dir, Args: []string{"git", "remote", "add", "origin", bareDir}}); res.Err != nil {
		t.Fatalf("git remote add: %v (%s)", res.Err, res.Stderr)
	}
	client := jj.NewClient(dir, runner)
	opID, err := client.CurrentOpID(ctx, false)
	if err != nil {
		t.Fatalf("CurrentOpID: %v", err)
	}
	parentRevs, err := client.Log(ctx, opID, "@-", 1)
	if err != nil || len(parentRevs) == 0 {
		t.Fatalf("Log @-: %v", err)
	}
	if err := client.TagSet(ctx, "v1.0.0", parentRevs[0].CommitID, false); err != nil {
		t.Fatalf("TagSet: %v", err)
	}

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo, remote, and tag loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && len(p.Remotes) == 1 && p.hasLocalTag("v1.0.0")
	})
	p := app.activeProject()

	// 1. Click sidebar inline Push Tag button -> opens Push Dialog in "tags" scope with v1.0.0 checked.
	if err := tt.Click(app.tr.T("refs.tag_push") + " v1.0.0"); err != nil {
		t.Fatalf("click inline Push Tag: %v", err)
	}
	waitUntil(t, tt, q, "tag push dry-run completed", func() bool {
		return app.pushDlg.Open && !app.pushDlg.DryRunLoading && strings.Contains(app.pushDlg.DryRunOut, "v1.0.0")
	})
	if app.pushDlg.Scope != "tags" || !tt.HasText("-t v1.0.0") {
		t.Fatalf("unexpected pushDlg state for tag push: %+v, texts=%q", app.pushDlg, tt.Texts())
	}

	if err := tt.Click(app.tr.T("dialog.push.confirm")); err != nil {
		t.Fatalf("click Push Now: %v", err)
	}
	waitUntil(t, tt, q, "v1.0.0 pushed to remote", func() bool {
		if p.Loading {
			return false
		}
		for _, tg := range p.Tags {
			if tg.Name == "v1.0.0" && tg.Remote == "origin" && tg.Tracked {
				return true
			}
		}
		return false
	})

	gitTagsOut, err := exec.Command("git", "--git-dir="+bareDir, "tag", "-l").CombinedOutput()
	if err != nil || !strings.Contains(string(gitTagsOut), "v1.0.0") {
		t.Fatalf("expected v1.0.0 pushed to bare remote, got %q (err=%v)", string(gitTagsOut), err)
	}

	// 2. Delete local tag -> verify "deleted locally" appears -> push deletion via Push Dialog with Danger Confirm.
	if err := tt.Click(app.tr.T("refs.tag_delete") + " v1.0.0"); err != nil {
		t.Fatalf("click sidebar Delete Tag: %v", err)
	}
	tt.Frame()
	if err := tt.Click(app.tr.T("dialog.confirm")); err != nil {
		t.Fatalf("confirm local tag delete: %v", err)
	}
	waitUntil(t, tt, q, "v1.0.0 deleted locally", func() bool {
		return !p.Loading && !p.hasLocalTag("v1.0.0")
	})
	if !tt.HasText(app.tr.T("refs.deleted_local")) {
		t.Fatalf("expected %q badge for deleted local tag, texts=%q", app.tr.T("refs.deleted_local"), tt.Texts())
	}

	if err := tt.Click(app.tr.T("refs.tag_push") + " v1.0.0"); err != nil {
		t.Fatalf("click inline Push Tag for deletion: %v", err)
	}
	waitUntil(t, tt, q, "tag deletion dry-run completed", func() bool {
		return app.pushDlg.Open && !app.pushDlg.DryRunLoading && strings.Contains(app.pushDlg.DryRunOut, "v1.0.0")
	})
	if err := tt.Click(app.tr.T("dialog.push.confirm")); err != nil {
		t.Fatalf("click Push Now for tag deletion: %v", err)
	}
	tt.Frame()
	if !app.confirmDlg.Open {
		t.Fatalf("expected Danger Confirm dialog when pushing deleted tag, dryRun=%q", app.pushDlg.DryRunOut)
	}
	if err := tt.Click(app.tr.T("dialog.confirm")); err != nil {
		t.Fatalf("confirm remote tag deletion: %v", err)
	}
	waitUntil(t, tt, q, "remote tag deletion pushed", func() bool {
		if p.Loading {
			return false
		}
		for _, tg := range p.Tags {
			if tg.Name == "v1.0.0" && tg.Remote == "origin" {
				return false
			}
		}
		return true
	})

	gitTagsAfter, err := exec.Command("git", "--git-dir="+bareDir, "tag", "-l").CombinedOutput()
	if err != nil || strings.Contains(string(gitTagsAfter), "v1.0.0") {
		t.Fatalf("expected v1.0.0 removed from bare remote, got %q (err=%v)", string(gitTagsAfter), err)
	}
}
