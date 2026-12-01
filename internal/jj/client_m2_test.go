package jj

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBookmarkRemoteAndOpTimeTravelWithRealJJ(t *testing.T) {
	dir, runner, client := initTestJJRepo(t)
	ctx := context.Background()

	// Create bare git remote for real push/fetch/track tests.
	bareDir := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--bare", bareDir).CombinedOutput(); err != nil {
		t.Skipf("git init --bare unavailable: %v (%s)", err, string(out))
	}
	if res := runner.Run(ctx, RunRequest{Dir: dir, Args: []string{"git", "remote", "add", "origin", bareDir}}); res.Err != nil {
		t.Fatalf("git remote add: %v (%s)", res.Err, res.Stderr)
	}

	// Verify op_heads resolver works on primary repo.
	opHeadsDir, err := ResolveOpHeadsDir(dir)
	if err != nil || opHeadsDir == "" {
		t.Fatalf("ResolveOpHeadsDir: dir=%q err=%v", opHeadsDir, err)
	}

	// Commit base file and second file.
	if err := os.WriteFile(filepath.Join(dir, "base.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Commit(ctx, "feat: base commit"); err != nil {
		t.Fatalf("Commit 1: %v", err)
	}
	opAfterBase, err := client.CurrentOpID(ctx, false)
	if err != nil {
		t.Fatalf("CurrentOpID: %v", err)
	}

	opID, _ := client.CurrentOpID(ctx, false)
	revs, _ := client.Log(ctx, opID, "@-", 1)
	if len(revs) != 1 {
		t.Fatalf("expected 1 parent revision, got %d", len(revs))
	}
	baseCommitID := revs[0].CommitID

	// Create bookmark -> set -> advance -> rename -> push dry-run & push -> track/untrack -> delete/forget.
	if err := client.BookmarkCreate(ctx, "main", baseCommitID); err != nil {
		t.Fatalf("BookmarkCreate: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "next.txt"), []byte("next\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Commit(ctx, "feat: second commit"); err != nil {
		t.Fatalf("Commit 2: %v", err)
	}
	opID, _ = client.CurrentOpID(ctx, false)
	revs2, _ := client.Log(ctx, opID, "@-", 1)
	secondCommitID := revs2[0].CommitID

	if err := client.BookmarkAdvance(ctx, []string{"main"}, secondCommitID); err != nil {
		t.Fatalf("BookmarkAdvance: %v", err)
	}
	if err := client.BookmarkSet(ctx, "main", baseCommitID, true); err != nil {
		t.Fatalf("BookmarkSet backwards: %v", err)
	}
	if err := client.BookmarkSet(ctx, "main", secondCommitID, false); err != nil {
		t.Fatalf("BookmarkSet forward: %v", err)
	}
	if err := client.BookmarkCreate(ctx, "temp-bm", baseCommitID); err != nil {
		t.Fatalf("BookmarkCreate temp: %v", err)
	}
	if err := client.BookmarkRename(ctx, "temp-bm", "renamed-bm"); err != nil {
		t.Fatalf("BookmarkRename: %v", err)
	}

	// Verify Remotes, Bookmarks, Tags, OpLog, OpShow at opID.
	opID, _ = client.CurrentOpID(ctx, false)
	remotes, err := client.Remotes(ctx, opID)
	if err != nil || len(remotes) != 1 || remotes[0].Name != "origin" {
		t.Fatalf("Remotes = %+v, err=%v", remotes, err)
	}
	bms, err := client.Bookmarks(ctx, opID)
	if err != nil || len(bms) < 2 {
		t.Fatalf("Bookmarks = %+v, err=%v", bms, err)
	}
	if _, err := client.Tags(ctx, opID); err != nil {
		t.Fatalf("Tags: %v", err)
	}

	// Push dry-run & real push --all.
	dryOut, err := client.GitPush(ctx, GitPushOptions{Remote: "origin", All: true, DryRun: true})
	if err != nil || !strings.Contains(dryOut, "main") {
		t.Fatalf("GitPush dry-run: out=%q err=%v", dryOut, err)
	}
	if _, err := client.GitPush(ctx, GitPushOptions{Remote: "origin", Bookmarks: []string{"main"}}); err != nil {
		t.Fatalf("GitPush main: %v", err)
	}
	if _, err := client.GitFetch(ctx, "origin", false); err != nil {
		t.Fatalf("GitFetch: %v", err)
	}

	// Untrack and re-track main@origin.
	if err := client.BookmarkUntrack(ctx, "main", "origin"); err != nil {
		t.Fatalf("BookmarkUntrack: %v", err)
	}
	if err := client.BookmarkTrack(ctx, "main", "origin"); err != nil {
		t.Fatalf("BookmarkTrack: %v", err)
	}

	// Forget renamed-bm, delete main.
	if err := client.BookmarkForget(ctx, "renamed-bm", false); err != nil {
		t.Fatalf("BookmarkForget: %v", err)
	}
	if err := client.BookmarkDelete(ctx, "main"); err != nil {
		t.Fatalf("BookmarkDelete: %v", err)
	}

	// OpLog + OpShow + OpRestore back to opAfterBase.
	opID, _ = client.CurrentOpID(ctx, false)
	ops, err := client.OpLog(ctx, opID, 20)
	if err != nil || len(ops) < 3 {
		t.Fatalf("OpLog = %d, err=%v", len(ops), err)
	}
	showOut, err := client.OpShow(ctx, opID, ops[0].ID)
	if err != nil || strings.TrimSpace(showOut) == "" {
		t.Fatalf("OpShow: out=%q err=%v", showOut, err)
	}

	if err := client.OpRestore(ctx, opAfterBase); err != nil {
		t.Fatalf("OpRestore: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "next.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected next.txt absent after OpRestore to base, stat err=%v", err)
	}
}

func TestHistoryRewritingWithRealJJ(t *testing.T) {
	dir, _, client := initTestJJRepo(t)
	ctx := context.Background()

	// Create commit A with alpha.txt
	if err := os.WriteFile(filepath.Join(dir, "alpha.txt"), []byte("a1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Commit(ctx, "feat: alpha"); err != nil {
		t.Fatalf("Commit alpha: %v", err)
	}

	// Create commit B (@) modifying alpha.txt and adding beta.txt + gamma.txt
	if err := os.WriteFile(filepath.Join(dir, "alpha.txt"), []byte("a1\na2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "beta.txt"), []byte("b1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gamma.txt"), []byte("g1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Describe(ctx, "@", "feat: multi-file"); err != nil {
		t.Fatalf("Describe: %v", err)
	}

	// Split beta.txt into a separate first commit non-interactively.
	opID, _ := client.CurrentOpID(ctx, true)
	revs, _ := client.Log(ctx, opID, "@", 1)
	wcCommitID := revs[0].CommitID
	if err := client.Split(ctx, SplitOptions{
		CommitID: wcCommitID,
		Paths:    []string{"beta.txt"},
		Message:  "feat: split beta",
	}); err != nil {
		t.Fatalf("Split: %v", err)
	}

	opID, _ = client.CurrentOpID(ctx, false)
	splitParent, _ := client.Log(ctx, opID, "@-", 1)
	if len(splitParent) != 1 || splitParent[0].Summary() != "feat: split beta" {
		t.Fatalf("expected split parent 'feat: split beta', got %+v", splitParent)
	}
	parentFiles, _ := client.RevisionFiles(ctx, opID, splitParent[0].CommitID)
	if len(parentFiles) != 1 || parentFiles[0].Path != "beta.txt" {
		t.Fatalf("expected only beta.txt in split commit, got %+v", parentFiles)
	}

	// Absorb alpha.txt from @ into ancestor "feat: alpha" (leaving gamma.txt in @).
	wcNow, _ := client.Log(ctx, opID, "@", 1)
	if err := client.Absorb(ctx, wcNow[0].CommitID, "alpha.txt"); err != nil {
		t.Fatalf("Absorb: %v", err)
	}

	// Duplicate @- and Rebase it onto root's child (feat: alpha).
	opID, _ = client.CurrentOpID(ctx, false)
	allRevs, _ := client.Log(ctx, opID, "", 20)
	var alphaRev, splitRev *Revision
	for i := range allRevs {
		switch allRevs[i].Summary() {
		case "feat: alpha":
			cp := allRevs[i]
			alphaRev = &cp
		case "feat: split beta":
			cp := allRevs[i]
			splitRev = &cp
		}
	}
	if alphaRev == nil || splitRev == nil {
		t.Fatalf("missing alpha or split rev: %+v", allRevs)
	}
	if err := client.Duplicate(ctx, splitRev.CommitID, "", ""); err != nil {
		t.Fatalf("Duplicate: %v", err)
	}

	// Squash @ into @- (using destination message).
	opID, _ = client.CurrentOpID(ctx, false)
	wcBeforeSquash, _ := client.Log(ctx, opID, "@", 1)
	splitNow, _ := client.Log(ctx, opID, "@-", 1)
	if err := client.Squash(ctx, SquashOptions{
		FromCommitID:   wcBeforeSquash[0].CommitID,
		IntoCommitID:   splitNow[0].CommitID,
		UseDestMessage: true,
	}); err != nil {
		t.Fatalf("Squash: %v", err)
	}

	// Rebase the squashed commit onto alphaRev.
	opID, _ = client.CurrentOpID(ctx, false)
	targetRev, _ := client.Log(ctx, opID, "@-", 1)
	if err := client.Rebase(ctx, RebaseOptions{
		Mode:           "revision",
		TargetCommitID: targetRev[0].CommitID,
		DestMode:       "onto",
		DestRev:        alphaRev.CommitID,
	}); err != nil {
		t.Fatalf("Rebase: %v", err)
	}
}

func TestFormatRemoteErrorClassification(t *testing.T) {
	timeoutErr := FormatRemoteError("jj git fetch", RunResult{
		Err: errors.New("command timed out after 10s"),
	})
	if timeoutErr == nil || !strings.Contains(timeoutErr.Error(), "[remote-timeout]") {
		t.Fatalf("expected [remote-timeout] hint, got %v", timeoutErr)
	}

	authErr := FormatRemoteError("jj git push", RunResult{
		Stderr: "fatal: could not read Username for 'https://github.com': terminal prompts disabled",
		Err:    errors.New("exit status 1"),
	})
	if authErr == nil || !strings.Contains(authErr.Error(), "[remote-auth]") {
		t.Fatalf("expected [remote-auth] hint, got %v", authErr)
	}
}
