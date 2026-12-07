package uiapp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/workspace"
)

func TestClosingFirstTabAmongThreeDoesNotSkipOrDuplicateKeys(t *testing.T) {
	t.Parallel()
	tr := i18n.NewTranslator(i18n.LocaleEn)
	a := NewApp(Options{Config: config.DefaultConfig(), Translator: tr})
	t.Cleanup(a.Close)

	for _, name := range []string{"tab-a", "tab-b", "tab-c"} {
		entry := config.ProjectEntry{ID: name, Name: name, Path: t.TempDir()}
		proj := workspace.NewProject(entry, nil)
		p := newProjectUIState(proj, nil, editor.DiffSplit, ViewLog, "default")
		a.projects[p.ID] = p
		a.projectOrder = append(a.projectOrder, p.ID)
	}
	a.activeProjectID = "tab-a"

	tt := ui.NewTester(func(c *ui.Context) {
		a.renderProjectTabsInline(c)
	}, 1280, 120)
	tt.Frame()

	if err := tt.Click(a.tr.T("toolbar.tab_close") + " tab-a"); err != nil {
		t.Fatalf("close tab-a: %v", err)
	}
	tt.Frame()

	if len(a.projectOrder) != 2 || a.projectOrder[0] != "tab-b" || a.projectOrder[1] != "tab-c" {
		t.Fatalf("projectOrder = %v, want [tab-b tab-c]", a.projectOrder)
	}
	if !tt.HasText("tab-b") || !tt.HasText("tab-c") || tt.HasText("tab-a") {
		t.Fatalf("unexpected tab texts after closing tab-a: %q", tt.Texts())
	}
}

func TestWriteWorkspaceTextFileAtomicReplaceLeavesNoTempFiles(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(path, []byte("longer original content\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeWorkspaceTextFile(root, "notes.txt", "short\n", "longer original content\n"); err != nil {
		t.Fatalf("atomic write failed: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "short\n" {
		t.Fatalf("content = %q (err=%v), want %q", string(got), err, "short\n")
	}
	if err := writeWorkspaceTextFile(root, "notes.txt", "overwrite\n", "stale baseline"); err == nil {
		t.Fatal("expected stale baseline to be rejected")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".jjgo-tmp-") {
			t.Fatalf("leftover temp file %q", entry.Name())
		}
	}
}

func TestWorkspaceEditorOpenAndSaveRunAsyncOffUIThread(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	p := &ProjectUIState{Path: root, FileSplitRatio: 30, BrowserSelectedRow: -1, FileTreeGen: 1}

	a.openWorkspaceFile(p, "a.txt")
	if !p.FileEditorBusy || p.FileDocuments["a.txt"] != nil {
		t.Fatalf("expected openWorkspaceFile to run asynchronously off UI thread (busy=%v doc=%v)", p.FileEditorBusy, p.FileDocuments["a.txt"] != nil)
	}
	a.WaitIdle()
	q.drain(tt)
	doc := p.FileDocuments["a.txt"]
	if p.FileEditorBusy || doc == nil {
		t.Fatalf("expected a.txt opened after drain (busy=%v err=%q)", p.FileEditorBusy, p.FileEditorErr)
	}

	doc.Editor.Buffer.Edit(editor.Edit{Start: 0, End: doc.Editor.Buffer.Len(), Text: "updated\n"})
	a.saveWorkspaceFile(p, "a.txt", nil)
	if !p.FileEditorBusy {
		t.Fatal("expected saveWorkspaceFile to run asynchronously off UI thread")
	}
	a.WaitIdle()
	q.drain(tt)
	if p.FileEditorBusy || doc.Editor.Buffer.Modified() || doc.Original != "updated\n" {
		t.Fatalf("save did not complete cleanly: busy=%v mod=%v orig=%q err=%q", p.FileEditorBusy, doc.Editor.Buffer.Modified(), doc.Original, p.FileEditorErr)
	}
}

func TestConflictManualVerifyFailureAllowsRetryAndReconcilesWorkingCopy_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	root := createRealTestRepo(t)
	c := jj.NewClient(root, jj.NewExecRunner("jj"))
	ctx := t.Context()
	run := func(args ...string) string {
		t.Helper()
		r := c.Runner.Run(ctx, jj.RunRequest{Dir: root, Args: args})
		if r.Err != nil {
			t.Fatalf("jj %v: %v %s", args, r.Err, r.Stderr)
		}
		return strings.TrimSpace(r.Stdout)
	}
	writeConflictFile := func(val string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "conflict.txt"), []byte("top\n"+val+"\nbottom\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeConflictFile("base")
	run("new", "-m", "left")
	writeConflictFile("left")
	left := run("log", "--no-graph", "-r", "@", "-T", "commit_id")
	run("new", "@-", "-m", "right")
	writeConflictFile("right")
	run("new", left, "@")

	a, tt, q := newTestApp(t, i18n.LocaleEn)
	a.OpenDirectory(root)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := a.activeProject()
		return p != nil && !p.Loading && p.WorkingCopy != nil
	})
	p := a.activeProject()
	staleWC := *p.WorkingCopy

	// Create an unsnapshotted edit in @ before opening the conflict view.
	if err := os.WriteFile(filepath.Join(root, "unrelated.txt"), []byte("dirty\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.openConflictView(p, staleWC)
	s := &p.ConflictUI
	waitUntil(t, tt, q, "working copy conflict doc loaded directly", func() bool {
		return s.loaded && !s.busy && (s.doc != nil || s.err != "")
	})
	if s.err != "" || s.doc == nil || s.rev.CommitID != s.head.Commit {
		t.Fatalf("expected @ conflict view to reconcile snapshot directly: err=%q doc=%v rev=%q head=%q", s.err, s.doc != nil, s.rev.CommitID, s.head.Commit)
	}

	// Write text that still contains JJ conflict markers to force post-write verification failure.
	b := &s.doc.blocks[0]
	b.done = true
	b.result.Buffer.Edit(editor.Edit{
		Start: 0,
		End:   b.result.Buffer.Len(),
		Text:  "<<<<<<< conflict 1 of 1\n+++++++ left\nleft\n%%%%%%% diff\n-base\n+right\n>>>>>>> conflict 1 of 1 ends\n",
	})
	a.finishConflictFile(p, "manual")
	waitUntil(t, tt, q, "failed verification surfaced", func() bool {
		return !s.busy && s.err != ""
	})
	if !strings.Contains(s.err, "still reports a conflict") {
		t.Fatalf("unexpected verification error: %q", s.err)
	}

	// Now fix the block text and retry Save and verify without discarding.
	b.result.Buffer.Edit(editor.Edit{Start: 0, End: b.result.Buffer.Len(), Text: "resolved-clean\n"})
	a.finishConflictFile(p, "manual")
	waitUntil(t, tt, q, "retry save verified conflict resolved", func() bool {
		return !s.busy && len(s.files) == 0 && s.loaded
	})
	if s.err != "" {
		t.Fatalf("retry save failed after verification error: %q", s.err)
	}
}

func TestConflictBusyCancelUnblocksResolution(t *testing.T) {
	t.Parallel()
	tr := i18n.NewTranslator(i18n.LocaleEn)
	a := NewApp(Options{Config: config.DefaultConfig(), Translator: tr})
	t.Cleanup(a.Close)

	entry := config.ProjectEntry{ID: "c1", Name: "c1", Path: t.TempDir()}
	proj := workspace.NewProject(entry, nil)
	p := newProjectUIState(proj, nil, editor.DiffSplit, ViewConflict, "default")
	a.projects[p.ID] = p
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.ConflictUI = conflictUIState{busy: true, cancel: cancel}

	tt := ui.NewTester(func(c *ui.Context) {
		a.renderConflictView(c, p)
	}, 1280, 720)
	tt.Frame()
	if err := tt.Click(a.tr.T("conflict.cancel")); err != nil {
		t.Fatalf("click cancel during busy conflict resolution: %v", err)
	}
	if ctx.Err() == nil {
		t.Fatal("expected cancel button to cancel active conflict context")
	}
}
