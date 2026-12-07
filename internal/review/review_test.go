package review

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"jjgo/internal/jj"
)

func TestStoreRollbackOnFailedWriteAndEmptyFingerprintReconfirm(t *testing.T) {
	s := EmptyStore("repo")
	rev := jj.Revision{ChangeID: "change", CommitID: "commit1", ContentFingerprint: "previous"}
	if err := s.SetStatus(rev, StatusConfirmed, "alice"); err != nil {
		t.Fatal(err)
	}
	blocker := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s.path = filepath.Join(blocker, "review.json")
	rev.CommitID, rev.ContentFingerprint = "commit2", ""
	if err := s.BatchConfirm([]jj.Revision{rev}, "alice"); err == nil {
		t.Fatal("expected write failure")
	}
	if got, _ := s.Get(rev.ChangeID); got.ReviewedCommitID != "commit1" || got.ContentFingerprint != "previous" {
		t.Fatalf("failed write changed the review: %+v", got)
	}
	s.path = filepath.Join(t.TempDir(), "review.json")
	if err := s.SetStatus(rev, StatusConfirmed, "alice"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(rev.ChangeID); got.ReviewedCommitID != "commit2" || got.ContentFingerprint != "" {
		t.Fatalf("new confirmation retained an old fingerprint: %+v", got)
	}
}

func initReviewTestRepo(t *testing.T) (string, *jj.ExecRunner, *jj.Client) {
	t.Helper()
	if _, err := exec.LookPath("jj"); err != nil {
		t.Skip("jj binary not found in PATH")
	}
	dir := shortTempDir(t, "jjgo-rev-")
	cachedReviewBaseRepo(t, dir)
	runner := jj.NewExecRunner("jj")
	return dir, runner, jj.NewClient(dir, runner)
}

func TestReviewStoreLifecycleStaleAndAliases(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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

func TestRevisionContentFingerprintWithRealJJ_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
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

func TestMergeGuardWithRealJJ_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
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
func TestMergeGuardMultiCommitSourceWithSelfTip_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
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

func TestMergeCheckResultTruncatedBlocksWithoutIssues(t *testing.T) {
	t.Parallel()
	if (MergeCheckResult{}).HasBlocking() {
		t.Fatal("empty MergeCheckResult must not block")
	}
	if !(MergeCheckResult{Truncated: true}).HasBlocking() {
		t.Fatal("truncated MergeCheckResult with zero issues must still block")
	}
}

func TestEvaluateRejectsUnboundConfirmedRecord(t *testing.T) {
	t.Parallel()
	unbound := Record{
		ChangeID: "chg1",
		Status:   StatusConfirmed,
	}
	for _, rev := range []jj.Revision{
		{ChangeID: "chg1", CommitID: "c1", ContentFingerprint: "fp1"},
		{ChangeID: "chg1", CommitID: "c1"},
		{ChangeID: "chg1"},
	} {
		isOther, eff := Evaluate(rev, &unbound, nil)
		if !isOther || eff == EffectiveConfirmed {
			t.Fatalf("unbound confirmed record must not evaluate as confirmed for %+v: got (%v, %v)", rev, isOther, eff)
		}
		if eff != EffectiveStale {
			t.Fatalf("expected EffectiveStale for unbound confirmed record on %+v, got %v", rev, eff)
		}
	}

	// A fingerprint-only confirmed record confirms when the revision has the matching
	// fingerprint, but stays stale when the revision lacks a fingerprint to compare against.
	fpOnly := Record{
		ChangeID:           "chg1",
		Status:             StatusConfirmed,
		ContentFingerprint: "fp1",
	}
	if _, eff := Evaluate(jj.Revision{ChangeID: "chg1", CommitID: "c1", ContentFingerprint: "fp1"}, &fpOnly, nil); eff != EffectiveConfirmed {
		t.Fatalf("matching fingerprint should confirm, got %v", eff)
	}
	if _, eff := Evaluate(jj.Revision{ChangeID: "chg1", CommitID: "c1"}, &fpOnly, nil); eff != EffectiveStale {
		t.Fatalf("fingerprint-only record without rev fingerprint should be stale, got %v", eff)
	}
}

func TestCheckMergeParenthesizesUnionRevsetsWithRealJJ_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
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
	commitAt := func(parent, file, desc string, asAlice bool) jj.Revision {
		t.Helper()
		if parent != "" {
			if err := client.New(ctx, parent); err != nil {
				t.Fatalf("New(%s): %v", parent, err)
			}
		}
		writeFile(file, desc+"\n")
		if err := client.Commit(ctx, desc); err != nil {
			t.Fatalf("Commit(%s): %v", desc, err)
		}
		if asAlice {
			makeAlice("@-")
		}
		op, _ := client.CurrentOpID(ctx, false)
		revs, err := client.Log(ctx, op, "@-", 1)
		if err != nil || len(revs) != 1 {
			t.Fatalf("Log(%s): %v (%d)", desc, err, len(revs))
		}
		return revs[0]
	}

	base := commitAt("", "base.txt", "feat: base", false)

	// Target branch has an unreviewed Alice commit that is already part of target.
	targetAlice := commitAt(base.CommitID, "target_alice.txt", "feat: target alice", true)
	targetTip := commitAt(targetAlice.CommitID, "target_self.txt", "feat: target self", false)

	// Branch A: unreviewed Alice ancestor topped by a self commit.
	aliceA := commitAt(base.CommitID, "alice_a.txt", "feat: alice a", true)
	tipA := commitAt(aliceA.CommitID, "self_a.txt", "feat: self a", false)

	// Branch B: unreviewed Alice ancestor topped by a self commit.
	aliceB := commitAt(base.CommitID, "alice_b.txt", "feat: alice b", true)
	tipB := commitAt(aliceB.CommitID, "self_b.txt", "feat: self b", false)

	opID, _ := client.CurrentOpID(ctx, false)
	store := EmptyStore(dir)

	unionSource := tipA.CommitID + " | " + tipB.CommitID
	res, err := CheckMerge(ctx, client, opID, targetTip.CommitID, unionSource, store, nil)
	if err != nil {
		t.Fatalf("CheckMerge union source: %v", err)
	}
	if !res.HasBlocking() || res.UnreviewedCount != 2 {
		t.Fatalf("expected 2 unreviewed Alice ancestors across union source, got %+v", res)
	}
	found := make(map[string]bool, len(res.Issues))
	for _, issue := range res.Issues {
		found[issue.Revision.ChangeID] = true
	}
	if !found[aliceA.ChangeID] || !found[aliceB.ChangeID] || found[targetAlice.ChangeID] {
		t.Fatalf("unexpected issues for union source: got %+v, want {%s, %s} without %s", found, aliceA.ChangeID, aliceB.ChangeID, targetAlice.ChangeID)
	}

	// Union target revset excludes both targetTip and tipA ancestors, leaving only aliceB.
	unionTarget := targetTip.CommitID + " | " + tipA.CommitID
	resUnionTarget, err := CheckMerge(ctx, client, opID, unionTarget, unionSource, store, nil)
	if err != nil {
		t.Fatalf("CheckMerge union target: %v", err)
	}
	if !resUnionTarget.HasBlocking() || resUnionTarget.UnreviewedCount != 1 || resUnionTarget.Issues[0].Revision.ChangeID != aliceB.ChangeID {
		t.Fatalf("expected only aliceB (%s) unreviewed with union target, got %+v", aliceB.ChangeID, resUnionTarget)
	}

	// Empty targetRev with union source also inspects ancestors of every branch in the union.
	resNoTarget, err := CheckMerge(ctx, client, opID, "", unionSource, store, nil)
	if err != nil {
		t.Fatalf("CheckMerge union without target: %v", err)
	}
	if !resNoTarget.HasBlocking() || resNoTarget.UnreviewedCount != 2 {
		t.Fatalf("expected 2 unreviewed Alice ancestors with empty target, got %+v", resNoTarget)
	}
}

func TestMergeRecordsAndRecordsFromMapDeterministicTieBreak(t *testing.T) {
	t.Parallel()
	ts := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	alice := Record{
		ChangeID:         "chg_tie",
		ReviewedCommitID: "c1",
		Status:           StatusPending,
		Note:             "alice",
		Reviewer:         "alice@example.com",
		UpdatedAt:        ts,
	}
	bob := Record{
		ChangeID:         "chg_tie",
		ReviewedCommitID: "c1",
		Status:           StatusConfirmed,
		Note:             "bob",
		Reviewer:         "bob@example.com",
		UpdatedAt:        ts,
	}

	var expected Record
	for i := 0; i < 20; i++ {
		storeAB := EmptyStore(t.TempDir())
		changed, err := storeAB.MergeRecords([]Record{alice, bob})
		if err != nil || !changed {
			t.Fatalf("iter %d storeAB MergeRecords: changed=%v err=%v", i, changed, err)
		}
		// Re-merging identical records must be a no-op.
		if changedAgain, err := storeAB.MergeRecords([]Record{alice, bob}); err != nil || changedAgain {
			t.Fatalf("iter %d repeated MergeRecords: changed=%v err=%v", i, changedAgain, err)
		}

		storeBA := EmptyStore(t.TempDir())
		if _, err := storeBA.MergeRecords([]Record{bob, alice}); err != nil {
			t.Fatalf("iter %d storeBA MergeRecords: %v", i, err)
		}

		gotAB, okAB := storeAB.Get("chg_tie")
		gotBA, okBA := storeBA.Get("chg_tie")
		if !okAB || !okBA {
			t.Fatalf("iter %d missing chg_tie: okAB=%v okBA=%v", i, okAB, okBA)
		}
		if gotAB.Reviewer != gotBA.Reviewer || gotAB.Status != gotBA.Status || gotAB.Note != gotBA.Note {
			t.Fatalf("iter %d non-deterministic equal-timestamp merge: AB=%+v BA=%+v", i, gotAB, gotBA)
		}
		if i == 0 {
			expected = gotAB
		} else if gotAB.Reviewer != expected.Reviewer || gotAB.Status != expected.Status {
			t.Fatalf("iter %d merge winner drifted: got %+v want %+v", i, gotAB, expected)
		}
	}

	m := map[string]Record{
		"c/3.json": {ChangeID: "3", Reviewer: "c@example.com"},
		"a/1.json": {ChangeID: "1", Reviewer: "a@example.com"},
		"b/2.json": {ChangeID: "2", Reviewer: "b@example.com"},
	}
	for i := 0; i < 20; i++ {
		got := recordsFromMap(m)
		if len(got) != 3 || got[0].ChangeID != "1" || got[1].ChangeID != "2" || got[2].ChangeID != "3" {
			t.Fatalf("iter %d non-deterministic recordsFromMap order: %+v", i, got)
		}
	}
}
