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

func TestBookmarkRemoteAndOpTimeTravelWithRealJJ_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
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

func TestOpRevertConsole(t *testing.T) {
	t.Parallel()
	_, runner, client := initTestJJRepo(t)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	runner.ClearLogs()
	calls := 0
	runner.SetOnCommand(func(CommandLogEntry) { calls++ })
	base, err := client.CurrentOpID(ctx, true)
	must(err)
	revs, err := client.Log(ctx, base, "@", 1)
	must(err)
	if len(revs) != 1 {
		t.Fatalf("expected full revision result, got %v", revs)
	}
	must(client.BookmarkCreate(ctx, "first", revs[0].CommitID))
	target, err := client.CurrentOpID(ctx, false)
	must(err)
	must(client.BookmarkCreate(ctx, "later", revs[0].CommitID))
	must(client.OpRevert(ctx, target))
	head, err := client.CurrentOpID(ctx, false)
	must(err)
	bookmarks, err := client.Bookmarks(ctx, head)
	must(err)
	localCount := 0
	for _, bookmark := range bookmarks {
		if bookmark.Remote == "" {
			localCount++
			if bookmark.Name != "later" {
				t.Fatalf("unexpected local bookmark after revert: %v", bookmarks)
			}
		}
	}
	if localCount != 1 || head == target {
		t.Fatalf("revert did not preserve later bookmark: %v", bookmarks)
	}
	logs := runner.Logs()
	want := []string{"jj bookmark create -r " + revs[0].CommitID[:12] + " -- first", "jj bookmark create -r " + revs[0].CommitID[:12] + " -- later", "jj op revert -- " + target[:12]}
	if calls != 3 || len(logs) != len(want) {
		t.Fatalf("query was logged or mutation missing: %v (callbacks: %d)", logs, calls)
	}
	for i, entry := range logs {
		if entry.Command != want[i] || entry.ExitCode != 0 {
			t.Errorf("log %d = %q (exit %d), want %q", i, entry.Command, entry.ExitCode, want[i])
		}
	}
}

func TestConsoleChangePrefix(t *testing.T) {
	t.Parallel()
	dir, runner, _ := initTestJJRepo(t)
	ctx := context.Background()
	runner.ClearLogs()
	res := runner.Run(ctx, RunRequest{Dir: dir, Args: []string{"new"}})
	if res.Err != nil {
		t.Fatalf("jj new: %v (%s)", res.Err, res.Stderr)
	}
	// Compare against the same shortest-prefix template used by the log view.
	lookup := runner.Run(ctx, RunRequest{Dir: dir, Args: []string{"log", "--ignore-working-copy", "--no-graph", "-r", "@", "-T",
		`change_id.short(8) ++ " " ++ change_id.shortest().prefix() ++ " " ++ commit_id.short(8)`}})
	fields := strings.Fields(lookup.Stdout)
	if lookup.Err != nil || len(fields) != 3 {
		t.Fatalf("read JJ prefix: %+v", lookup)
	}
	original, shortest, commit := fields[0], fields[1], fields[2]
	if !strings.Contains(res.Stderr, original+" "+commit) {
		t.Fatalf("raw result did not keep original summary: %q", res.Stderr)
	}
	logs := runner.Logs()
	if len(logs) != 1 || !strings.Contains(logs[0].Stderr, " "+shortest+" "+commit) {
		t.Fatalf("console did not show JJ prefix %q or logged a lookup: %+v", shortest, logs)
	}
}

func TestConsoleExactCommitTarget(t *testing.T) {
	t.Parallel()
	dir, runner, client := initTestJJRepo(t)
	ctx := t.Context()
	res := runner.Run(ctx, RunRequest{Dir: dir, Args: []string{"log", "--no-graph", "-r", "@", "-T", `commit_id ++ " " ++ change_id.shortest().prefix()`}})
	fields := strings.Fields(res.Stdout)
	if res.Err != nil || len(fields) != 2 || len(fields[0]) < 12 {
		t.Fatalf("lookup: %v (%s)", res.Err, res.Stdout)
	}
	commitID, change := fields[0], fields[1]
	runner.ClearLogs()
	if err := client.Describe(ctx, commitID, "rewritten by test"); err != nil {
		t.Fatal(err)
	}
	entries := runner.Logs()
	if len(entries) != 1 || entries[0].TargetChanges != change+" ("+commitID[:12]+")" {
		t.Fatalf("expected one annotated mutation, got %+v", entries)
	}
	res = runner.Run(ctx, RunRequest{Dir: dir, Args: []string{"log", "--no-graph", "-r", "@", "-T", `description`}})
	if res.Err != nil || strings.TrimSpace(res.Stdout) != "rewritten by test" {
		t.Fatalf("exact revision was not updated: %v (%s)", res.Err, res.Stdout)
	}
}

func TestConsoleFormatting(t *testing.T) {
	t.Parallel()
	changeID := strings.Repeat("kz", 16)
	line := "Working copy : " + changeID + " https://secret@example.invalid/repo"
	if got := truncateCaptured(line); got != "Working copy : "+changeID+" [redacted URL]" {
		t.Fatalf("console should keep unresolved change IDs and redact URLs: %q", got)
	}
	if got := shortenConsoleChangeIDs(changeID, map[string]string{changeID: "kzk"}, false); got != "kzk" {
		t.Fatalf("console did not use the resolved prefix: %q", got)
	}
	for _, args := range [][]string{{"op", "show"}, {"file", "show"}, {"diff"}, {"resolve", "--list"}, {"git", "push", "--dry-run"}, {"git", "remote", "list"}} {
		if logOperation(args) {
			t.Errorf("recorded query: %v", args)
		}
	}
}

func TestHistoryRewritingWithRealJJ_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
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
	t.Parallel()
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

func TestTagSetAndDelete_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	_, _, client := initTestJJRepo(t)
	ctx := context.Background()

	opID, err := client.CurrentOpID(ctx, false)
	if err != nil {
		t.Fatalf("CurrentOpID: %v", err)
	}
	parentRevs, err := client.Log(ctx, opID, "@-", 1)
	if err != nil || len(parentRevs) == 0 {
		t.Fatalf("Log @-: %v", err)
	}
	wcRevs, err := client.Log(ctx, opID, "@", 1)
	if err != nil || len(wcRevs) == 0 {
		t.Fatalf("Log @: %v", err)
	}
	parentID := parentRevs[0].CommitID
	wcID := wcRevs[0].CommitID

	findLocalTag := func(tags []Tag, name string) *Tag {
		for i := range tags {
			if tags[i].Remote == "" && tags[i].Present && tags[i].Name == name {
				cp := tags[i]
				return &cp
			}
		}
		return nil
	}

	if err := client.TagSet(ctx, "v1.0.0", parentID, false); err != nil {
		t.Fatalf("TagSet initial: %v", err)
	}
	opID, _ = client.CurrentOpID(ctx, false)
	tags, err := client.Tags(ctx, opID)
	if err != nil {
		t.Fatalf("Tags after create: %v", err)
	}
	if tg := findLocalTag(tags, "v1.0.0"); tg == nil || tg.TargetCommitID != parentID {
		t.Fatalf("unexpected tags after create: %+v", tags)
	}

	if err := client.TagSet(ctx, "v1.0.0", wcID, false); err == nil {
		t.Fatal("expected TagSet without --allow-move to fail for existing tag")
	}
	if err := client.TagSet(ctx, "v1.0.0", wcID, true); err != nil {
		t.Fatalf("TagSet --allow-move: %v", err)
	}
	opID, _ = client.CurrentOpID(ctx, false)
	tags, err = client.Tags(ctx, opID)
	if err != nil {
		t.Fatalf("Tags after move: %v", err)
	}
	if tg := findLocalTag(tags, "v1.0.0"); tg == nil || tg.TargetCommitID != wcID {
		t.Fatalf("unexpected tags after move: %+v", tags)
	}

	if err := client.TagDelete(ctx, "v1.0.0"); err != nil {
		t.Fatalf("TagDelete: %v", err)
	}
	opID, _ = client.CurrentOpID(ctx, false)
	tags, err = client.Tags(ctx, opID)
	if err != nil {
		t.Fatalf("Tags after delete: %v", err)
	}
	if tg := findLocalTag(tags, "v1.0.0"); tg != nil {
		t.Fatalf("expected local tag removed after delete, got %+v", tags)
	}
}

func TestTagPushAndTrackWithRealJJ_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir, runner, client := initTestJJRepo(t)
	ctx := context.Background()

	bareDir := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--bare", bareDir).CombinedOutput(); err != nil {
		t.Skipf("git init --bare unavailable: %v (%s)", err, string(out))
	}
	if res := runner.Run(ctx, RunRequest{Dir: dir, Args: []string{"git", "remote", "add", "origin", bareDir}}); res.Err != nil {
		t.Fatalf("git remote add: %v (%s)", res.Err, res.Stderr)
	}
	if err := os.WriteFile(filepath.Join(dir, "release.txt"), []byte("v1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Commit(ctx, "feat: release v1.0.0"); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	opID, err := client.CurrentOpID(ctx, false)
	if err != nil {
		t.Fatalf("CurrentOpID: %v", err)
	}
	parentRevs, err := client.Log(ctx, opID, "@-", 1)
	if err != nil || len(parentRevs) == 0 {
		t.Fatalf("Log @-: %v", err)
	}
	targetID := parentRevs[0].CommitID

	if err := client.TagSet(ctx, "v1.0.0", targetID, false); err != nil {
		t.Fatalf("TagSet: %v", err)
	}

	dryOut, err := client.GitPush(ctx, GitPushOptions{Remote: "origin", Tags: []string{"v1.0.0"}, DryRun: true})
	if err != nil || !strings.Contains(dryOut, "v1.0.0") {
		t.Fatalf("GitPush tag dry-run: out=%q err=%v", dryOut, err)
	}
	if _, err := client.GitPush(ctx, GitPushOptions{Remote: "origin", Tags: []string{"v1.0.0"}}); err != nil {
		t.Fatalf("GitPush tag: %v", err)
	}

	gitTagsOut, err := exec.Command("git", "--git-dir="+bareDir, "tag", "-l").CombinedOutput()
	if err != nil || !strings.Contains(string(gitTagsOut), "v1.0.0") {
		t.Fatalf("expected v1.0.0 on bare remote, got %q (err=%v)", string(gitTagsOut), err)
	}

	opID, _ = client.CurrentOpID(ctx, false)
	tags, err := client.Tags(ctx, opID)
	if err != nil {
		t.Fatalf("Tags after push: %v", err)
	}
	var remoteTag *Tag
	for i := range tags {
		if tags[i].Name == "v1.0.0" && tags[i].Remote == "origin" {
			cp := tags[i]
			remoteTag = &cp
			break
		}
	}
	if remoteTag == nil || !remoteTag.Tracked {
		t.Fatalf("expected tracked v1.0.0@origin tag after push, got %+v", tags)
	}

	if err := client.TagUntrack(ctx, "v1.0.0", "origin"); err != nil {
		t.Fatalf("TagUntrack: %v", err)
	}
	if err := client.TagTrack(ctx, "v1.0.0", "origin"); err != nil {
		t.Fatalf("TagTrack: %v", err)
	}

	if err := client.TagDelete(ctx, "v1.0.0"); err != nil {
		t.Fatalf("TagDelete: %v", err)
	}
	opID, _ = client.CurrentOpID(ctx, false)
	tagsAfterDel, err := client.Tags(ctx, opID)
	if err != nil {
		t.Fatalf("Tags after delete: %v", err)
	}
	var deletedLocal *Tag
	for i := range tagsAfterDel {
		if tagsAfterDel[i].Name == "v1.0.0" && tagsAfterDel[i].Remote == "" {
			cp := tagsAfterDel[i]
			deletedLocal = &cp
			break
		}
	}
	if deletedLocal == nil || deletedLocal.Present {
		t.Fatalf("expected deleted local tag entry with Present=false, got %+v", tagsAfterDel)
	}
	if _, err := client.GitPush(ctx, GitPushOptions{Remote: "origin", Tags: []string{"v1.0.0"}}); err != nil {
		t.Fatalf("GitPush deleted tag: %v", err)
	}
	gitTagsAfter, err := exec.Command("git", "--git-dir="+bareDir, "tag", "-l").CombinedOutput()
	if err != nil || strings.Contains(string(gitTagsAfter), "v1.0.0") {
		t.Fatalf("expected v1.0.0 deleted on bare remote, got %q (err=%v)", string(gitTagsAfter), err)
	}
}

func TestBookmarksListAfterRenamingTrackedBookmarkWithRealJJ_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir, runner, client := initTestJJRepo(t)
	ctx := context.Background()

	bareDir := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--bare", bareDir).CombinedOutput(); err != nil {
		t.Skipf("git init --bare unavailable: %v (%s)", err, string(out))
	}
	if res := runner.Run(ctx, RunRequest{Dir: dir, Args: []string{"git", "remote", "add", "origin", bareDir}}); res.Err != nil {
		t.Fatalf("git remote add: %v (%s)", res.Err, res.Stderr)
	}
	if err := os.WriteFile(filepath.Join(dir, "work.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Commit(ctx, "feat: dev commit"); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	opID, err := client.CurrentOpID(ctx, false)
	if err != nil {
		t.Fatalf("CurrentOpID: %v", err)
	}
	revs, err := client.Log(ctx, opID, "@-", 1)
	if err != nil || len(revs) == 0 {
		t.Fatalf("Log @-: %v", err)
	}
	if err := client.BookmarkCreate(ctx, "dev", revs[0].CommitID); err != nil {
		t.Fatalf("BookmarkCreate: %v", err)
	}
	if _, err := client.GitPush(ctx, GitPushOptions{Remote: "origin", Bookmarks: []string{"dev"}}); err != nil {
		t.Fatalf("GitPush dev: %v", err)
	}

	if err := client.BookmarkRename(ctx, "dev", "feature/review"); err != nil {
		t.Fatalf("BookmarkRename: %v", err)
	}

	opID, err = client.CurrentOpID(ctx, false)
	if err != nil {
		t.Fatalf("CurrentOpID after rename: %v", err)
	}
	bms, err := client.Bookmarks(ctx, opID)
	if err != nil {
		t.Fatalf("Bookmarks after rename: %v", err)
	}

	var deletedDev, remoteDev, localFeat *Bookmark
	for i := range bms {
		b := &bms[i]
		switch {
		case b.Name == "dev" && b.Remote == "":
			deletedDev = b
		case b.Name == "dev" && b.Remote == "origin":
			remoteDev = b
		case b.Name == "feature/review" && b.Remote == "":
			localFeat = b
		}
	}
	if deletedDev == nil || deletedDev.Present {
		t.Fatalf("expected deleted local 'dev' (Present=false), got %+v", bms)
	}
	if remoteDev == nil || !remoteDev.Present || !remoteDev.Tracked {
		t.Fatalf("expected tracked remote 'dev@origin' (Present=true, Tracked=true), got %+v", bms)
	}
	if localFeat == nil || !localFeat.Present || localFeat.TargetCommitID == "" || localFeat.TargetChangeID == "" {
		t.Fatalf("expected present local 'feature/review' with targets, got %+v", bms)
	}
}
