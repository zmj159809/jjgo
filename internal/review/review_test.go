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
	if err := store.SetNote(aliceRev, "line 1\nline 2"); err != nil {
		t.Fatalf("SetNote: %v", err)
	}
	if err := store.SetFileReviewed(aliceRev, "api.go", true); err != nil {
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
