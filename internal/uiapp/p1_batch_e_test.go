package uiapp

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/workspace"
)

func TestCloseProjectCancelsContextClosesDialogsAndBlocksCrossRepoFallback(t *testing.T) {
	t.Parallel()
	tr := i18n.NewTranslator(i18n.LocaleEn)
	a := NewApp(Options{Config: config.DefaultConfig(), Translator: tr})
	t.Cleanup(a.Close)

	pA := newProjectUIState(workspace.NewProject(config.ProjectEntry{ID: "proj-a", Name: "repo-a", Path: t.TempDir()}, nil), nil, editor.DiffSplit, ViewLog, "default")
	pB := newProjectUIState(workspace.NewProject(config.ProjectEntry{ID: "proj-b", Name: "repo-b", Path: t.TempDir()}, nil), nil, editor.DiffSplit, ViewLog, "default")
	a.projects[pA.ID] = pA
	a.projects[pB.ID] = pB
	a.projectOrder = []string{pA.ID, pB.ID}
	a.activeProjectID = pA.ID

	ctxA := pA.bgContext()
	a.dropDlg = DropActionDialogState{Open: true, ProjectID: pA.ID}
	a.guardDlg = MergeGuardDialogState{Open: true, ProjectID: pA.ID}
	a.remotesDlg = RemotesDialogState{Open: true, ProjectID: pA.ID}

	if !a.closeProject(pA.ID) {
		t.Fatal("expected clean project A to close")
	}
	if ctxA.Err() == nil {
		t.Fatal("expected closing project A to cancel its background context")
	}
	if a.dropDlg.Open || a.guardDlg.Open || a.remotesDlg.Open {
		t.Fatalf("expected dialogs owned by closed project A to close: drop=%v guard=%v remotes=%v", a.dropDlg.Open, a.guardDlg.Open, a.remotesDlg.Open)
	}

	open := true
	if got := a.dialogProject(pA.ID, &open); got != nil || open {
		t.Fatalf("dialogProject fell back to another project after close: got=%v open=%v", got, open)
	}
}

func TestCloseOtherTabForWorkspaceRootRefusesDirtyTab(t *testing.T) {
	t.Parallel()
	tr := i18n.NewTranslator(i18n.LocaleEn)
	a := NewApp(Options{Config: config.DefaultConfig(), Translator: tr})
	t.Cleanup(a.Close)

	rootA := t.TempDir()
	rootB := t.TempDir()
	pA := newProjectUIState(workspace.NewProject(config.ProjectEntry{ID: "ws-a", Name: "ws-a", Path: rootA}, nil), nil, editor.DiffSplit, ViewLog, "default")
	pB := newProjectUIState(workspace.NewProject(config.ProjectEntry{ID: "ws-b", Name: "ws-b", Path: rootB}, nil), nil, editor.DiffSplit, ViewFiles, "default")
	doc := &workspaceFileDocument{Original: "old"}
	doc.Editor.Buffer = editor.NewBuffer("old")
	doc.Editor.Insert("dirty")
	pB.FileDocuments["file.txt"] = doc
	pB.FileTabs = []string{"file.txt"}
	pB.FileActivePath = "file.txt"

	a.projects[pA.ID] = pA
	a.projects[pB.ID] = pB
	a.projectOrder = []string{pA.ID, pB.ID}
	a.activeProjectID = pA.ID

	if a.closeOtherTabForWorkspaceRoot(rootB, pA.ID) {
		t.Fatal("expected closeOtherTabForWorkspaceRoot to return false when target workspace has unsaved edits")
	}
	if a.projects[pB.ID] == nil {
		t.Fatal("dirty workspace tab was unexpectedly closed")
	}
}

func TestReopenLastProjectsPreservesOrderAndActiveTab_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dirAlpha := createNamedTestRepo(t, "alpha-restore", "feat: alpha")
	dirBeta := createNamedTestRepo(t, "beta-restore", "feat: beta")

	cfg := config.DefaultConfig()
	now := time.Now()
	eAlpha := cfg.UpsertProject(dirAlpha, now)
	eBeta := cfg.UpsertProject(dirBeta, now.Add(time.Second))
	cfg.OpenProjectIDs = []string{eAlpha.ID, eBeta.ID}
	cfg.ActiveProjectID = eAlpha.ID

	tr := i18n.NewTranslator(i18n.LocaleEn)
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	a.cfg = cfg
	a.tr = tr
	a.ReopenLastProjects()
	waitUntil(t, tt, q, "both repos restored", func() bool {
		return a.pendingOpens == 0 && !a.globalLoading && len(a.projectOrder) == 2
	})
	a.WaitIdle()
	q.drain(tt)

	if a.projectOrder[0] != eAlpha.ID || a.projectOrder[1] != eBeta.ID {
		t.Fatalf("restored projectOrder = %v, want [%s %s]", a.projectOrder, eAlpha.ID, eBeta.ID)
	}
	if a.activeProjectID != eAlpha.ID {
		t.Fatalf("restored activeProjectID = %q, want %q", a.activeProjectID, eAlpha.ID)
	}
}

func TestPushDialogMonotonicDryRunGenAndDisabledWhileLoading(t *testing.T) {
	t.Parallel()
	tr := i18n.NewTranslator(i18n.LocaleEn)
	a := NewApp(Options{Config: config.DefaultConfig(), Translator: tr})
	t.Cleanup(a.Close)

	p := newProjectUIState(workspace.NewProject(config.ProjectEntry{ID: "push-p", Name: "push-p", Path: t.TempDir()}, jj.NewExecRunner("jj")), nil, editor.DiffSplit, ViewLog, "default")
	p.Remotes = []jj.Remote{{Name: "origin", URL: "https://example.com/repo.git"}}
	a.projects[p.ID] = p
	a.activeProjectID = p.ID

	a.openPushDialogWith(p, "", "", false, false)
	firstGen := a.pushDlg.DryRunGen
	a.pushDlg.Open = false
	a.openPushDialogWith(p, "", "", false, false)
	secondGen := a.pushDlg.DryRunGen
	if secondGen <= firstGen {
		t.Fatalf("expected DryRunGen to increase monotonically across reopens: first=%d second=%d", firstGen, secondGen)
	}

	a.pushDlg.DryRunLoading = true
	a.pushDlg.DryRunOut = ""
	tt := ui.NewTester(func(c *ui.Context) {
		a.renderPushDialog(c)
	}, 1280, 800)
	tt.Frame()
	_ = tt.Click(a.tr.T("dialog.push.confirm"))
	if !a.pushDlg.Open {
		t.Fatal("push dialog submitted while dry-run was still loading")
	}
}

func TestDraftGuardAndFailedWritePreservesWCDescDirty(t *testing.T) {
	t.Parallel()
	dir := createRealTestRepo(t)
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	a.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := a.activeProject()
		return p != nil && !p.Loading && p.WorkingCopy != nil
	})
	p := a.activeProject()

	p.WCDescText = "unsaved description"
	p.WCDescDirty = true
	a.runWriteOpInternal(p, "", true, func(context.Context, *jj.Client) error {
		return errors.New("boom")
	})
	waitUntil(t, tt, q, "failed write surfaced", func() bool {
		return !p.Loading && p.StatusErr == "boom"
	})
	if !p.WCDescDirty || p.WCDescText != "unsaved description" {
		t.Fatalf("failed write cleared WCDescDirty=%v text=%q", p.WCDescDirty, p.WCDescText)
	}

	doc := &workspaceFileDocument{Original: "a"}
	doc.Editor.Buffer = editor.NewBuffer("a")
	doc.Editor.Insert("dirty")
	p.FileDocuments["hello.txt"] = doc
	p.StatusErr = ""

	a.promptAbandon(p, *p.WorkingCopy)
	if a.confirmDlg.Open || p.StatusErr != a.tr.T("node.dirty") {
		t.Fatalf("promptAbandon did not block on dirty draft: open=%v err=%q", a.confirmDlg.Open, p.StatusErr)
	}
	p.StatusErr = ""
	a.executeDropAction(p, DropActionDialogState{SourceIDs: []string{p.WorkingCopy.CommitID}, TargetID: p.Revisions[len(p.Revisions)-1].CommitID, Action: dropRebaseOnto})
	if p.StatusErr != a.tr.T("node.dirty") {
		t.Fatalf("executeDropAction did not block on dirty draft: err=%q", p.StatusErr)
	}
}

func TestComparePickerItemsCacheReuseAndInvalidation(t *testing.T) {
	t.Parallel()
	tr := i18n.NewTranslator(i18n.LocaleEn)
	a := NewApp(Options{Config: config.DefaultConfig(), Translator: tr})
	t.Cleanup(a.Close)

	p := &ProjectUIState{
		OpID: "op1",
		Revisions: []jj.Revision{
			{CommitID: "c1", ChangeID: "ch1", Description: "first"},
		},
		Bookmarks: []jj.Bookmark{
			{Name: "main", Present: true, TargetCommitID: "c1"},
		},
	}

	items1, _ := a.buildComparePickerItems(p)
	items2, _ := a.buildComparePickerItems(p)
	if len(items1) == 0 || &items1[0] != &items2[0] {
		t.Fatal("expected buildComparePickerItems to return cached slice on unchanged state")
	}

	p.OpID = "op2"
	items3, _ := a.buildComparePickerItems(p)
	if &items1[0] == &items3[0] {
		t.Fatal("expected buildComparePickerItems to rebuild cache after OpID change")
	}
}
