package jj

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestResultErrorClassifiesStaleWorkingCopy(t *testing.T) {
	err := resultError("jj op log", RunResult{
		Stderr:   "Error: The working copy is stale (not updated since operation ec3dee34dcd1).",
		ExitCode: 1,
		Err:      errors.New("exit status 1"),
	})
	if !errors.Is(err, ErrStaleWorkingCopy) {
		t.Fatalf("stale working-copy error = %v, want ErrStaleWorkingCopy", err)
	}
}

func TestCommitArgs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		paths []string
		want  []string
	}{
		{"all files", nil, []string{"commit", "-m", "feat: x"}},
		{"blank paths commit all", []string{"  ", "./"}, []string{"commit", "-m", "feat: x"}},
		{
			"selected files",
			[]string{"b.txt", `dir\a b.txt`, "/leading.txt"},
			[]string{"commit", "-m", "feat: x", "--", `root-file:"b.txt"`, `root-file:"dir/a b.txt"`, `root-file:"/leading.txt"`},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := CommitArgs("feat: x", tc.paths...); !slices.Equal(got, tc.want) {
				t.Fatalf("CommitArgs = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCommitOnlySelectedPaths(t *testing.T) {
	t.Parallel()
	_, _, client := initTestJJRepo(t)
	ctx := t.Context()
	writePartialFixture(t, client, "keep.txt", "keep\n")
	writePartialFixture(t, client, "move.txt", "move\n")
	if err := client.Commit(ctx, "feat: base"); err != nil {
		t.Fatal(err)
	}
	writePartialFixture(t, client, "keep.txt", "keep changed\n")
	writePartialFixture(t, client, "move.txt", "move changed\n")
	if err := client.Commit(ctx, "feat: only keep", "keep.txt"); err != nil {
		t.Fatal(err)
	}
	// The checked file lands in the commit; the rest stays in the new
	// working-copy commit.
	assertPartialText(t, client, "@-", "keep.txt", "keep changed\n")
	assertPartialText(t, client, "@-", "move.txt", "move\n")
	assertPartialText(t, client, "@", "keep.txt", "keep changed\n")
	assertPartialText(t, client, "@", "move.txt", "move changed\n")
}

func requireJJ(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("jj"); err != nil {
		t.Skip("jj binary not found in PATH")
	}
}

func initTestJJRepo(t *testing.T) (string, *ExecRunner, *Client) {
	t.Helper()
	requireJJ(t)
	dir := shortTempDir(t, "jjgo-jj-")
	cachedJJBaseRepo(t, dir)
	runner := NewExecRunner("jj")
	return dir, runner, NewClient(dir, runner)
}

func TestDetectRepoAndGitColocate(t *testing.T) {
	t.Parallel()
	requireJJ(t)
	ctx := context.Background()
	runner := NewExecRunner("jj")

	plainDir := t.TempDir()
	kind, _, err := DetectRepo(ctx, runner, plainDir)
	if err != nil {
		t.Fatalf("DetectRepo plain: %v", err)
	}
	if kind != RepoKindNone {
		t.Fatalf("expected RepoKindNone, got %v", kind)
	}

	gitDir := t.TempDir()
	gitCmd := exec.Command("git", "init", gitDir)
	if out, err := gitCmd.CombinedOutput(); err != nil {
		t.Skipf("git init unavailable: %v (%s)", err, string(out))
	}
	kind, root, err := DetectRepo(ctx, runner, gitDir)
	if err != nil || kind != RepoKindGit {
		t.Fatalf("expected RepoKindGit, got kind=%v root=%q err=%v", kind, root, err)
	}

	if err := GitInitColocate(ctx, runner, gitDir); err != nil {
		t.Fatalf("GitInitColocate: %v", err)
	}
	kind, root, err = DetectRepo(ctx, runner, gitDir)
	if err != nil || kind != RepoKindJJ {
		t.Fatalf("expected RepoKindJJ after colocate, got kind=%v root=%q err=%v", kind, root, err)
	}
}

func TestDetectRepoNestedGitInsideJJ(t *testing.T) {
	t.Parallel()
	requireJJ(t)
	outerDir, err := os.MkdirTemp("", "jjgo-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(outerDir) })

	runner := NewExecRunner("jj")
	ctx := context.Background()
	if res := runner.Run(ctx, RunRequest{Dir: outerDir, UseDirOnly: true, Args: []string{"git", "init"}}); res.Err != nil {
		t.Fatalf("jj git init outer: %v (%s)", res.Err, res.Stderr)
	}

	nestedGit := filepath.Join(outerDir, "git-only")
	if err := os.MkdirAll(nestedGit, 0o755); err != nil {
		t.Fatal(err)
	}
	gitCmd := exec.Command("git", "init", nestedGit)
	if out, err := gitCmd.CombinedOutput(); err != nil {
		t.Skipf("git init unavailable: %v (%s)", err, string(out))
	}
	nestedSub := filepath.Join(nestedGit, "sub", "dir")
	if err := os.MkdirAll(nestedSub, 0o755); err != nil {
		t.Fatal(err)
	}

	for _, target := range []string{nestedGit, nestedSub} {
		kind, root, err := DetectRepo(ctx, runner, target)
		if err != nil || kind != RepoKindGit || !sameDirectory(root, nestedGit) {
			t.Fatalf("DetectRepo(%q) = (kind=%v, root=%q, err=%v), want RepoKindGit at %q", target, kind, root, err, nestedGit)
		}
	}

	kind, root, err := DetectRepo(ctx, runner, outerDir)
	if err != nil || kind != RepoKindJJ || !sameDirectory(root, outerDir) {
		t.Fatalf("DetectRepo(%q) = (kind=%v, root=%q, err=%v), want RepoKindJJ at %q", outerDir, kind, root, err, outerDir)
	}

	if err := GitInitColocate(ctx, runner, nestedGit); err != nil {
		t.Fatalf("GitInitColocate: %v", err)
	}
	for _, target := range []string{nestedGit, nestedSub} {
		kind, root, err := DetectRepo(ctx, runner, target)
		if err != nil || kind != RepoKindJJ || !sameDirectory(root, nestedGit) {
			t.Fatalf("DetectRepo(%q) after colocate = (kind=%v, root=%q, err=%v), want RepoKindJJ at %q", target, kind, root, err, nestedGit)
		}
	}
}

func TestClientCoreWorkflowWithRealJJ_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir, runner, client := initTestJJRepo(t)
	ctx := context.Background()

	// Create nested file and commit it.
	subDir := filepath.Join(dir, "pkg", "hello")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fileA := filepath.Join(subDir, "greet.txt")
	if err := os.WriteFile(fileA, []byte("hello\nworld\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := client.Commit(ctx, "feat: add greet"); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	// Add a bookmark and tag on the parent commit (@-) to test refList unmarshaling.
	if r := runner.Run(ctx, RunRequest{Dir: dir, Args: []string{"bookmark", "create", "main", "-r", "@-"}}); r.Err != nil {
		t.Fatalf("bookmark create: %v (%s)", r.Err, r.Stderr)
	}

	// Modify file in new @ and create another file.
	if err := os.WriteFile(fileA, []byte("hello\njujutsu\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Describe(ctx, "@", "wip: update greet"); err != nil {
		t.Fatalf("Describe: %v", err)
	}

	opID, err := client.CurrentOpID(ctx, true)
	if err != nil || opID == "" {
		t.Fatalf("CurrentOpID: op=%q err=%v", opID, err)
	}

	revs, err := client.Log(ctx, opID, "", 50)
	if err != nil {
		t.Fatalf("Log: %v", err)
	}
	if len(revs) < 3 {
		t.Fatalf("expected >= 3 revisions (@, feat: add greet, root), got %d", len(revs))
	}

	var wc, parentRev *Revision
	for i := range revs {
		if revs[i].CurrentWorkingCopy {
			wc = &revs[i]
		}
		if revs[i].Summary() == "feat: add greet" {
			parentRev = &revs[i]
		}
	}
	if wc == nil || parentRev == nil {
		t.Fatalf("missing expected revisions in log: %+v", revs)
	}
	if len(parentRev.LocalBookmarks) == 0 || parentRev.LocalBookmarks[0] != "main" {
		t.Fatalf("expected bookmark 'main' on parentRev, got %v", parentRev.LocalBookmarks)
	}

	// Two-stage file list & single-file diff using CommitID + --at-op.
	files, err := client.RevisionFiles(ctx, opID, wc.CommitID)
	if err != nil {
		t.Fatalf("RevisionFiles: %v", err)
	}
	if len(files) != 1 || files[0].Path != "pkg/hello/greet.txt" || files[0].Status != FileModified {
		t.Fatalf("unexpected files: %+v", files)
	}

	diffRes, err := client.DiffSingleFileGit(ctx, opID, wc.CommitID, files[0].Path, 1024*1024)
	if err != nil {
		t.Fatalf("DiffSingleFileGit: %v", err)
	}
	if diffRes.Truncated || !strings.Contains(diffRes.Patch, "+jujutsu") {
		t.Fatalf("unexpected diff result: %+v", diffRes)
	}

	// Verify size threshold truncation protection.
	truncRes, err := client.DiffSingleFileGit(ctx, opID, wc.CommitID, files[0].Path, 10)
	if err != nil {
		t.Fatalf("DiffSingleFileGit truncated: %v", err)
	}
	if !truncRes.Truncated {
		t.Fatalf("expected Truncated=true when maxBytes=10, got %+v", truncRes)
	}

	// Test Restore on single file (note: jj restore rewrites @ into a new CommitID).
	if err := client.Restore(ctx, wc.CommitID, files[0].Path); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	opAfterRestore, err := client.CurrentOpID(ctx, false)
	if err != nil {
		t.Fatalf("CurrentOpID after restore: %v", err)
	}
	revsAfterRestore, err := client.Log(ctx, opAfterRestore, "@", 1)
	if err != nil || len(revsAfterRestore) != 1 {
		t.Fatalf("Log @ after restore: revs=%d err=%v", len(revsAfterRestore), err)
	}
	wcAfterRestore := revsAfterRestore[0]
	filesAfter, err := client.RevisionFiles(ctx, opAfterRestore, wcAfterRestore.CommitID)
	if err != nil {
		t.Fatalf("RevisionFiles after restore: %v", err)
	}
	if len(filesAfter) != 0 {
		t.Fatalf("expected 0 changed files after restore, got %+v", filesAfter)
	}

	// Test Undo and Redo.
	if err := client.Undo(ctx); err != nil {
		t.Fatalf("Undo: %v", err)
	}
	opAfterUndo, _ := client.CurrentOpID(ctx, false)
	revsUndo, _ := client.Log(ctx, opAfterUndo, "@", 1)
	filesUndo, _ := client.RevisionFiles(ctx, opAfterUndo, revsUndo[0].CommitID)
	if len(filesUndo) != 1 {
		t.Fatalf("expected change restored by Undo, got %+v", filesUndo)
	}
	if err := client.Redo(ctx); err != nil {
		t.Fatalf("Redo: %v", err)
	}

	// Test New, Edit, and Abandon.
	if err := client.New(ctx, parentRev.CommitID); err != nil {
		t.Fatalf("New: %v", err)
	}
	opNew, _ := client.CurrentOpID(ctx, false)
	revsNew, _ := client.Log(ctx, opNew, "@", 1)
	if len(revsNew) != 1 {
		t.Fatalf("expected 1 revision for @, got %d", len(revsNew))
	}
	newWC := revsNew[0]
	if err := client.Abandon(ctx, newWC.CommitID); err != nil {
		t.Fatalf("Abandon: %v", err)
	}
	if err := client.Edit(ctx, parentRev.CommitID); err != nil {
		t.Fatalf("Edit: %v", err)
	}

	if len(runner.Logs()) == 0 {
		t.Fatal("expected ExecRunner to record command logs")
	}
}

func TestLogLiteAndContentFingerprints(t *testing.T) {
	t.Parallel()
	dir, _, client := initTestJJRepo(t)
	ctx := context.Background()

	if err := os.WriteFile(filepath.Join(dir, "sample.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Commit(ctx, "feat: sample commit"); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	opID, err := client.CurrentOpID(ctx, false)
	if err != nil {
		t.Fatalf("CurrentOpID: %v", err)
	}

	full, err := client.Log(ctx, opID, "@-", 1)
	if err != nil || len(full) != 1 {
		t.Fatalf("Log: %v (%d)", err, len(full))
	}
	lite, err := client.LogLite(ctx, opID, "@-", 1)
	if err != nil || len(lite) != 1 {
		t.Fatalf("LogLite: %v (%d)", err, len(lite))
	}
	if lite[0].CommitID != full[0].CommitID || lite[0].ChangeID != full[0].ChangeID || lite[0].Description != full[0].Description {
		t.Fatalf("LogLite metadata mismatch: lite=%+v full=%+v", lite[0], full[0])
	}
	if lite[0].ContentFingerprint != "" {
		t.Fatalf("expected empty ContentFingerprint from LogLite, got %q", lite[0].ContentFingerprint)
	}

	fps, err := client.ContentFingerprints(ctx, opID, []string{full[0].CommitID, full[0].CommitID, "deadbeefdeadbeefdeadbeefdeadbeefdeadbeef"})
	if err != nil {
		t.Fatalf("ContentFingerprints: %v", err)
	}
	if got := fps[full[0].CommitID]; got == "" || got != full[0].ContentFingerprint {
		t.Fatalf("ContentFingerprints[%s] = %q, want %q", full[0].CommitID, got, full[0].ContentFingerprint)
	}
}
