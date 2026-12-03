package review

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"jjgo/internal/jj"
)

func initReviewTestRepo(t *testing.T) (string, *jj.ExecRunner, *jj.Client) {
	t.Helper()
	if _, err := exec.LookPath("jj"); err != nil {
		t.Skip("jj binary not found in PATH")
	}
	base, err := os.MkdirTemp("", "jjgo-rev-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })

	appData := filepath.Join(base, "appdata")
	_ = os.MkdirAll(appData, 0o755)
	t.Setenv("APPDATA", appData)
	t.Setenv("JJ_CONFIG", filepath.Join(base, "jj-config.toml"))

	dir := filepath.Join(base, "repo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	runner := jj.NewExecRunner("jj")
	ctx := context.Background()
	if res := runner.Run(ctx, jj.RunRequest{Dir: dir, UseDirOnly: true, Args: []string{"git", "init"}}); res.Err != nil {
		t.Fatalf("jj git init: %v (%s)", res.Err, res.Stderr)
	}
	for _, kv := range [][2]string{
		{"user.name", "Self User"},
		{"user.email", "self@example.com"},
	} {
		if res := runner.Run(ctx, jj.RunRequest{Dir: dir, Args: []string{"config", "set", "--repo", kv[0], kv[1]}}); res.Err != nil {
			t.Fatalf("config set: %v (%s)", res.Err, res.Stderr)
		}
	}
	return dir, runner, jj.NewClient(dir, runner)
}

func TestReviewStoreLifecycleStaleAndAliases(t *testing.T) {
	reviewsDir := t.TempDir()
	repoPath := filepath.Join(t.TempDir(), "demo")

	store, err := LoadStore(reviewsDir, repoPath)
	if err != nil {
		t.Fatalf("LoadStore: %v", err)
	}

	selfRev := jj.Revision{ChangeID: "self1", CommitID: "c1", AuthorEmail: "self@example.com", Mine: true}
	aliasRev := jj.Revision{ChangeID: "alias1", CommitID: "c2", AuthorEmail: "work@company.com", Mine: false}
	aliceRev := jj.Revision{ChangeID: "alice1", CommitID: "c3", AuthorName: "Alice", AuthorEmail: "alice@example.com", Mine: false, Description: "feat: api"}

	if !IsSelf(selfRev, nil) {
		t.Fatal("expected Mine rev to be self")
	}
	if IsSelf(aliasRev, nil) {
		t.Fatal("expected aliasRev to be non-self without alias list")
	}
	if !IsSelf(aliasRev, []string{" Work@Company.com "}) {
		t.Fatal("expected aliasRev to match SelfEmailAliases case-insensitively")
	}

	// Unreviewed by default.
	isOther, eff := Evaluate(aliceRev, nil, nil)
	if !isOther || eff != EffectiveUnreviewed {
		t.Fatalf("Evaluate nil = (%v, %v), want (true, unreviewed)", isOther, eff)
	}

	// Pending -> Note -> File Reviewed -> Confirmed -> Reload -> Stale when CommitID changes.
	if err := store.SetStatus(aliceRev, StatusPending, "self@example.com"); err != nil {
		t.Fatalf("SetStatus pending: %v", err)
	}
	if err := store.SetNote(aliceRev, "line 1\nline 2", "self@example.com"); err != nil {
		t.Fatalf("SetNote: %v", err)
	}
	if err := store.SetFileReviewed(aliceRev, "api.go", "self@example.com", true); err != nil {
		t.Fatalf("SetFileReviewed: %v", err)
	}
	if err := store.SetStatus(aliceRev, StatusConfirmed, "self@example.com"); err != nil {
		t.Fatalf("SetStatus confirmed: %v", err)
	}

	reloaded, err := LoadStore(reviewsDir, repoPath)
	if err != nil {
		t.Fatalf("Reload store: %v", err)
	}
	rec, ok := reloaded.Get(aliceRev.ChangeID)
	if !ok || rec.Note != "line 1\nline 2" || !rec.ReviewedFiles["api.go"] {
		t.Fatalf("unexpected reloaded record: %+v ok=%v", rec, ok)
	}
	_, eff = Evaluate(aliceRev, &rec, nil)
	if eff != EffectiveConfirmed {
		t.Fatalf("expected EffectiveConfirmed, got %v", eff)
	}

	done, total := reloaded.ReviewedFileCount(aliceRev.ChangeID, []jj.ChangedFile{{Path: "api.go"}, {Path: "api_test.go"}})
	if done != 1 || total != 2 {
		t.Fatalf("ReviewedFileCount = (%d, %d), want (1, 2)", done, total)
	}

	// CommitID changed on same ChangeID -> Stale.
	aliceUpdated := aliceRev
	aliceUpdated.CommitID = "c3-rebased"
	_, effStale := Evaluate(aliceUpdated, &rec, nil)
	if effStale != EffectiveStale {
		t.Fatalf("expected EffectiveStale after CommitID update, got %v", effStale)
	}

	md := ExportMarkdown("demo", []jj.Revision{selfRev, aliceUpdated}, reloaded, nil)
	if !strings.Contains(md, "[STALE]") || !strings.Contains(md, "line 1") {
		t.Fatalf("unexpected ExportMarkdown output:\n%s", md)
	}
}

func TestEvaluateUsesContentFingerprintWhenPresent(t *testing.T) {
	base := jj.Revision{ChangeID: "chg1", CommitID: "c1", ContentFingerprint: "fp1"}
	rec := Record{
		ChangeID:           "chg1",
		Status:             StatusConfirmed,
		ReviewedCommitID:   "c1",
		ContentFingerprint: "fp1",
	}

	// Rebase/description-only edit: CommitID changes but content fingerprint does not.
	rebased := base
	rebased.CommitID = "c2"
	if _, eff := Evaluate(rebased, &rec, nil); eff != EffectiveConfirmed {
		t.Fatalf("same content fingerprint should stay confirmed, got %v", eff)
	}

	// Actual content change invalidates the review.
	changed := base
	changed.CommitID = "c2"
	changed.ContentFingerprint = "fp2"
	if _, eff := Evaluate(changed, &rec, nil); eff != EffectiveStale {
		t.Fatalf("changed content fingerprint should be stale, got %v", eff)
	}

	// Legacy records without a fingerprint keep the CommitID fallback.
	legacy := rec
	legacy.ContentFingerprint = ""
	if _, eff := Evaluate(base, &legacy, nil); eff != EffectiveConfirmed {
		t.Fatalf("legacy record with same CommitID should stay confirmed, got %v", eff)
	}
	if _, eff := Evaluate(rebased, &legacy, nil); eff != EffectiveStale {
		t.Fatalf("legacy record with changed CommitID should be stale, got %v", eff)
	}
}

func TestParseCatFileBatchSkipsOversizedObjects(t *testing.T) {
	payload := "aaa blob 4\nabcd\n" +
		"bbb blob 8\n01234567\n" +
		"ccc blob 4\nefgh\n" +
		"ddd missing\n"

	got, err := parseCatFileBatch([]byte(payload), 4, 0)
	if err != nil {
		t.Fatalf("parseCatFileBatch: %v", err)
	}
	if len(got) != 2 || string(got["aaa"]) != "abcd" || string(got["ccc"]) != "efgh" {
		t.Fatalf("unexpected blobs with per-blob cap: %+v", got)
	}

	got, err = parseCatFileBatch([]byte(payload), 0, 4)
	if err != nil {
		t.Fatalf("parseCatFileBatch total cap: %v", err)
	}
	if len(got) != 1 || string(got["aaa"]) != "abcd" {
		t.Fatalf("unexpected blobs with total cap: %+v", got)
	}
}

func TestRevisionContentFingerprintWithRealJJ(t *testing.T) {
	dir, _, client := initReviewTestRepo(t)
	ctx := context.Background()

	if err := os.WriteFile(filepath.Join(dir, "fingerprint.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Commit(ctx, "feat: fingerprint"); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	op1, _ := client.CurrentOpID(ctx, false)
	revs, err := client.Log(ctx, op1, "@-", 1)
	if err != nil || len(revs) != 1 {
		t.Fatalf("Log: %v (%d revs)", err, len(revs))
	}
	original := revs[0]
	if original.ContentFingerprint == "" {
		t.Fatal("expected a non-empty content fingerprint")
	}

	// Description-only edit must not change the fingerprint.
	if err := client.Describe(ctx, original.CommitID, "feat: fingerprint renamed"); err != nil {
		t.Fatalf("Describe: %v", err)
	}
	op2, _ := client.CurrentOpID(ctx, false)
	afterDesc, err := client.Log(ctx, op2, original.ChangeID, 1)
	if err != nil || len(afterDesc) != 1 {
		t.Fatalf("Log after describe: %v (%d revs)", err, len(afterDesc))
	}
	if afterDesc[0].CommitID == original.CommitID {
		t.Fatal("expected CommitID to change after describe")
	}
	if afterDesc[0].ContentFingerprint != original.ContentFingerprint {
		t.Fatalf("description-only edit changed fingerprint: %s -> %s", original.ContentFingerprint, afterDesc[0].ContentFingerprint)
	}

	// Changing the file content must change the fingerprint.
	if err := client.Edit(ctx, original.ChangeID); err != nil {
		t.Fatalf("Edit: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fingerprint.txt"), []byte("v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Snapshot the working copy so the edit is visible at the logged operation.
	op3, _ := client.CurrentOpID(ctx, true)
	afterEdit, err := client.Log(ctx, op3, original.ChangeID, 1)
	if err != nil || len(afterEdit) != 1 {
		t.Fatalf("Log after edit: %v (%d revs)", err, len(afterEdit))
	}
	if afterEdit[0].ContentFingerprint == original.ContentFingerprint {
		t.Fatal("content change did not change the fingerprint")
	}
}

func TestMergeGuardWithRealJJ(t *testing.T) {
	dir, runner, client := initReviewTestRepo(t)
	ctx := context.Background()

	if err := os.WriteFile(filepath.Join(dir, "main.txt"), []byte("main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Commit(ctx, "feat: main work"); err != nil {
		t.Fatalf("Commit main: %v", err)
	}
	op1, _ := client.CurrentOpID(ctx, false)
	mainRevs, _ := client.Log(ctx, op1, "@-", 1)
	mainID := mainRevs[0].CommitID

	// Create branch from root's child (or main) authored by Alice (!mine()).
	if err := client.New(ctx, mainID); err != nil {
		t.Fatalf("New alice branch: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "alice.txt"), []byte("alice\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Describe(ctx, "@", "feat: alice change"); err != nil {
		t.Fatalf("Describe alice: %v", err)
	}
	if res := runner.Run(ctx, jj.RunRequest{Dir: dir, Args: []string{"metaedit", "--author", "Alice <alice@example.com>", "@"}}); res.Err != nil {
		t.Fatalf("metaedit author: %v (%s)", res.Err, res.Stderr)
	}
	op2, _ := client.CurrentOpID(ctx, false)
	aliceRevs, _ := client.Log(ctx, op2, "@", 1)
	aliceRev := aliceRevs[0]

	store, err := LoadStore(t.TempDir(), dir)
	if err != nil {
		t.Fatal(err)
	}

	// MergeGuard blocks unreviewed Alice commit.
	res, err := CheckMerge(ctx, client, op2, mainID, aliceRev.CommitID, store, nil)
	if err != nil {
		t.Fatalf("CheckMerge: %v", err)
	}
	if !res.HasBlocking() || res.UnreviewedCount != 1 {
		t.Fatalf("expected 1 unreviewed blocking issue, got %+v", res)
	}

	// With alice@example.com in SelfEmailAliases, MergeGuard allows it.
	resAlias, err := CheckMerge(ctx, client, op2, mainID, aliceRev.CommitID, store, []string{"alice@example.com"})
	if err != nil || resAlias.HasBlocking() {
		t.Fatalf("expected no blocking issues with SelfEmailAliases, got %+v err=%v", resAlias, err)
	}

	// BatchConfirm resolves the block without aliases.
	if err := store.BatchConfirm([]jj.Revision{aliceRev}, "self@example.com"); err != nil {
		t.Fatal(err)
	}
	resConfirmed, err := CheckMerge(ctx, client, op2, mainID, aliceRev.CommitID, store, nil)
	if err != nil || resConfirmed.HasBlocking() {
		t.Fatalf("expected no blocking issues after BatchConfirm, got %+v err=%v", resConfirmed, err)
	}
}

// TestMergeGuardMultiCommitSourceWithSelfTip guards against the original revset bug where only
// the source tip was inspected: a branch with two Alice commits topped by a self commit must
// still report both Alice commits as blocking.
func TestMergeGuardMultiCommitSourceWithSelfTip(t *testing.T) {
	dir, runner, client := initReviewTestRepo(t)
	ctx := context.Background()

	writeFile := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	makeAlice := func(rev string) {
		t.Helper()
		if res := runner.Run(ctx, jj.RunRequest{Dir: dir, Args: []string{"metaedit", "--author", "Alice <alice@example.com>", rev}}); res.Err != nil {
			t.Fatalf("metaedit author %s: %v (%s)", rev, res.Err, res.Stderr)
		}
	}

	writeFile("base.txt", "base\n")
	if err := client.Commit(ctx, "feat: base"); err != nil {
		t.Fatalf("Commit base: %v", err)
	}
	op1, _ := client.CurrentOpID(ctx, false)
	baseRevs, _ := client.Log(ctx, op1, "@-", 1)
	baseID := baseRevs[0].CommitID

	if err := client.New(ctx, baseID); err != nil {
		t.Fatalf("New: %v", err)
	}
	writeFile("alice1.txt", "alice 1\n")
	if err := client.Commit(ctx, "feat: alice one"); err != nil {
		t.Fatalf("Commit alice one: %v", err)
	}
	makeAlice("@-")

	writeFile("alice2.txt", "alice 2\n")
	if err := client.Commit(ctx, "feat: alice two"); err != nil {
		t.Fatalf("Commit alice two: %v", err)
	}
	makeAlice("@-")

	// Tip of the source branch is authored by self, which previously made the whole
	// revset empty and let every Alice commit through.
	writeFile("self.txt", "self\n")
	if err := client.Commit(ctx, "feat: self tip"); err != nil {
		t.Fatalf("Commit self tip: %v", err)
	}

	op2, _ := client.CurrentOpID(ctx, false)
	sourceRevs, err := client.Log(ctx, op2, "@-", 1)
	if err != nil || len(sourceRevs) != 1 {
		t.Fatalf("Log source tip: %v (%d revs)", err, len(sourceRevs))
	}
	sourceTip := sourceRevs[0]
	if !sourceTip.Mine {
		t.Fatalf("expected source tip to be self-authored, got %+v", sourceTip)
	}

	store, err := LoadStore(t.TempDir(), dir)
	if err != nil {
		t.Fatal(err)
	}
	res, err := CheckMerge(ctx, client, op2, baseID, sourceTip.CommitID, store, nil)
	if err != nil {
		t.Fatalf("CheckMerge: %v", err)
	}
	if !res.HasBlocking() || res.UnreviewedCount != 2 {
		t.Fatalf("expected 2 unreviewed Alice commits, got %+v", res)
	}
	if res.Truncated {
		t.Fatalf("did not expect truncation, got %+v", res)
	}
}
