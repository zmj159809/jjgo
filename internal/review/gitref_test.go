package review

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"jjgo/internal/jj"
)

func TestGitRefSHA256DeepTreeAndPathBinding_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	requireJJAndGit(t)
	ctx := context.Background()
	local, remote := newShortTempDir(t), newShortTempDir(t)
	for _, dir := range []string{local, remote} {
		if out, err := exec.Command("git", "init", "--bare", "--object-format=sha256", dir).CombinedOutput(); err != nil {
			t.Fatalf("init SHA-256 fixture: %v: %s", err, out)
		}
	}
	b := NewGitRefBackend(local, 10*time.Second)
	rec := Record{ChangeID: "valid", Reviewer: "alice@example.com", Status: StatusConfirmed}
	data, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	blob, err := b.hashObjectLocked(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	entry := treeEntry{mode: "100644", typ: "blob", sha: blob}
	tree, err := b.buildTreeLocked(ctx, map[string]treeEntry{
		"auxiliary/a/b/c.txt":                     entry,
		reviewerKey(rec.Reviewer) + "/wrong.json": entry,
	})
	if err != nil {
		t.Fatal(err)
	}
	commit, err := b.commitTreeLocked(ctx, tree, nil, "nested review fixture")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.updateRefCASLocked(ctx, ReviewRef, commit, ""); err != nil {
		t.Fatal(err)
	}
	if err := b.updateRefCASLocked(ctx, ReviewRef, commit, ""); !errors.Is(err, errReviewRefChanged) {
		t.Fatalf("expected CAS conflict, got %v", err)
	}
	if records, err := b.LoadAll(ctx); err != nil || len(records) != 0 {
		t.Fatalf("record with mismatched path was accepted: %+v, %v", records, err)
	}
	if err := b.UpsertRecords(ctx, []Record{rec}); err != nil {
		t.Fatal(err)
	}
	if err := b.PushRemote(ctx, remote); err != nil {
		t.Fatal(err)
	}
	remoteBackend := NewGitRefBackend(remote, 10*time.Second)
	records, err := remoteBackend.LoadAll(ctx)
	if err != nil || len(records) != 1 || records[0].ChangeID != rec.ChangeID {
		t.Fatalf("unexpected records after push: %+v, %v", records, err)
	}
	out, _, _, err := remoteBackend.runGit(ctx, false, nil, "ls-tree", "-r", ReviewRef)
	if err != nil || !strings.Contains(out, "auxiliary/a/b/c.txt") {
		t.Fatalf("nested entry lost after record edit: %q, %v", out, err)
	}
}

func requireJJAndGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("jj"); err != nil {
		t.Skip("jj binary not found in PATH")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not found in PATH")
	}
}

func newShortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "jjgo-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func TestGitRefBackendColocatedAndNonColocated_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	requireJJAndGit(t)

	ctx := context.Background()
	runner := jj.NewExecRunner("jj")

	for _, tc := range []struct {
		name     string
		initArgs []string
	}{
		{"colocated", []string{"git", "init", "--colocate"}},
		{"non-colocated", []string{"git", "init", "--no-colocate"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repoDir := newShortTempDir(t)
			if res := runner.Run(ctx, jj.RunRequest{Dir: repoDir, UseDirOnly: true, Args: tc.initArgs}); res.Err != nil {
				t.Fatalf("jj init: %v (%s)", res.Err, res.Stderr)
			}
			if err := os.WriteFile(filepath.Join(repoDir, "main.go"), []byte("package main\n"), 0o644); err != nil {
				t.Fatal(err)
			}

			client := jj.NewClient(repoDir, runner)
			gitDir, err := client.GitRoot(ctx)
			if err != nil {
				t.Fatalf("GitRoot: %v", err)
			}

			backend := NewGitRefBackend(gitDir, 30*time.Second)
			rec := Record{
				ChangeID:         "kmpqrstuvwxyz123",
				ReviewedCommitID: "abc1234567890",
				Status:           StatusConfirmed,
				Note:             "Looks clean",
				ReviewedFiles:    map[string]bool{"main.go": true},
				Reviewer:         "alice@example.com",
				UpdatedAt:        time.Now().UTC().Truncate(time.Second),
			}
			if err := backend.UpsertRecords(ctx, []Record{rec}); err != nil {
				t.Fatalf("UpsertRecords: %v", err)
			}

			loaded, err := backend.LoadAll(ctx)
			if err != nil {
				t.Fatalf("LoadAll: %v", err)
			}
			if len(loaded) != 1 || loaded[0].ChangeID != rec.ChangeID || loaded[0].Status != StatusConfirmed || !loaded[0].ReviewedFiles["main.go"] {
				t.Fatalf("unexpected loaded records: %+v", loaded)
			}

			// 验证工作树、jj status、git 分支和 jj 书签均未被触碰。
			if tc.name == "colocated" {
				out, err := exec.Command("git", "-C", repoDir, "status", "--porcelain").CombinedOutput()
				if err != nil {
					t.Fatalf("git status: %v (%s)", err, string(out))
				}
				if !strings.Contains(string(out), "?? main.go") || strings.Contains(string(out), "jjgo") {
					t.Fatalf("unexpected git status: %q", string(out))
				}
				branches, _ := exec.Command("git", "-C", repoDir, "branch", "-a").CombinedOutput()
				if strings.Contains(string(branches), "jjgo") {
					t.Fatalf("review ref leaked into git branches: %q", string(branches))
				}
			}
			opID, err := client.CurrentOpID(ctx, false)
			if err != nil {
				t.Fatalf("CurrentOpID: %v", err)
			}
			bms, err := client.Bookmarks(ctx, opID)
			if err != nil {
				t.Fatalf("Bookmarks: %v", err)
			}
			for _, bm := range bms {
				if strings.Contains(bm.Name, "jjgo") || strings.Contains(bm.Name, "review") {
					t.Fatalf("review ref leaked into jj bookmarks: %+v", bm)
				}
			}
		})
	}
}

func TestGitRefUpsertDoesNotOverwriteNewerReviewOrAdvanceUnchangedRef(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not found in PATH")
	}
	ctx := context.Background()
	dir := newShortTempDir(t)
	if out, err := exec.Command("git", "init", "--bare", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %v (%s)", err, out)
	}
	backend := NewGitRefBackend(dir, 0)
	ref := func() string {
		t.Helper()
		out, err := exec.Command("git", "--git-dir", dir, "rev-parse", "--verify", ReviewRef).Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	current := Record{ChangeID: "kmpqrstuvwxyz123", Reviewer: "alice@example.com", Status: StatusConfirmed, UpdatedAt: time.Now().UTC()}
	if err := backend.UpsertRecords(ctx, []Record{current}); err != nil {
		t.Fatal(err)
	}
	before := ref()
	stale := current
	stale.Status = StatusPending
	stale.UpdatedAt = current.UpdatedAt.Add(-time.Second)
	if err := backend.UpsertRecords(ctx, []Record{stale, current}); err != nil {
		t.Fatal(err)
	}
	if after := ref(); after != before {
		t.Fatalf("stale or repeated backfill advanced ref: %s -> %s", before, after)
	}
}

func TestGitRefUpsertRejectsInvalidChangeIDWithoutPublishingBatch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	backend := newBareReviewBackend(t)
	recs := []Record{{ChangeID: "valid"}, {ChangeID: "../invalid"}}
	if err := backend.UpsertRecords(ctx, recs); err == nil || !strings.Contains(err.Error(), "invalid review change ID") {
		t.Fatalf("UpsertRecords error = %v, want invalid change ID", err)
	}
	if got, err := backend.LoadAll(ctx); err != nil || len(got) != 0 {
		t.Fatalf("rejected batch must not publish records: %+v, %v", got, err)
	}
}

func newBareReviewBackend(t *testing.T) *GitRefBackend {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not found in PATH")
	}
	dir := newShortTempDir(t)
	if out, err := exec.Command("git", "init", "--bare", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %v (%s)", err, out)
	}
	return NewGitRefBackend(dir, 0)
}

func TestGitRefSyncReturnsPersistedRecordsWhenPushFails_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	ctx := context.Background()
	local := newBareReviewBackend(t)
	remote := newBareReviewBackend(t)
	git := func(backend *GitRefBackend, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"--git-dir", backend.GitDir()}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git(local, "remote", "add", "origin", remote.GitDir())
	git(local, "remote", "set-url", "--push", "origin", filepath.Join(newShortTempDir(t), "missing.git"))

	older := Record{ChangeID: "same", Reviewer: "alice@example.com", Status: StatusPending, UpdatedAt: time.Now().UTC()}
	newer := older
	newer.Status = StatusConfirmed
	newer.UpdatedAt = older.UpdatedAt.Add(time.Second)
	otherReviewer := older
	otherReviewer.Reviewer = "bob@example.com"
	if err := local.UpsertRecords(ctx, []Record{older, otherReviewer}); err != nil {
		t.Fatal(err)
	}
	if err := remote.UpsertRecords(ctx, []Record{newer}); err != nil {
		t.Fatal(err)
	}
	before := git(remote, "rev-parse", ReviewRef)
	if err := local.PushRemote(ctx, remote.GitDir()); err == nil {
		t.Fatal("pushing divergent review history must not overwrite the remote")
	}
	if got := git(remote, "rev-parse", ReviewRef); got != before {
		t.Fatalf("remote moved on rejected push: %s -> %s", before, got)
	}

	legacyRef := "refs/jjgo/review-sync-tmp"
	localBefore := git(local, "rev-parse", ReviewRef)
	git(local, "update-ref", legacyRef, localBefore)
	fetchHeadPath := filepath.Join(local.GitDir(), "FETCH_HEAD")
	const fetchHeadSentinel = "preserve FETCH_HEAD\n"
	if err := os.WriteFile(fetchHeadPath, []byte(fetchHeadSentinel), 0o644); err != nil {
		t.Fatal(err)
	}

	recs, err := local.SyncRemote(ctx, "origin")
	if err == nil || !strings.Contains(err.Error(), "git push origin") {
		t.Fatalf("SyncRemote error = %v, want push failure", err)
	}
	assertMerged := func(recs []Record) {
		t.Helper()
		if len(recs) != 2 {
			t.Fatalf("want both reviewers, got %+v", recs)
		}
		byReviewer := make(map[string]Record)
		for _, rec := range recs {
			byReviewer[rec.Reviewer] = rec
		}
		if alice := byReviewer[newer.Reviewer]; alice.Status != newer.Status || !alice.UpdatedAt.Equal(newer.UpdatedAt) {
			t.Fatalf("want newer Alice record, got %+v", alice)
		}
		if bob := byReviewer[otherReviewer.Reviewer]; bob.Status != otherReviewer.Status {
			t.Fatalf("want Bob's independent review, got %+v", bob)
		}
	}
	assertMerged(recs)
	loaded, err := local.LoadAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assertMerged(loaded)
	if got := git(local, "for-each-ref", "--format=%(refname) %(objectname)", legacyRef+"*"); got != legacyRef+" "+localBefore {
		t.Fatalf("sync touched the other ref or left a temporary ref: %q", got)
	}
	if got, err := os.ReadFile(fetchHeadPath); err != nil || string(got) != fetchHeadSentinel {
		t.Fatalf("sync modified FETCH_HEAD: %q (%v)", got, err)
	}
}

func TestGitRefBackendMultiCloneSyncAndLatestUpdatedAtWins_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	requireJJAndGit(t)
	ctx := context.Background()

	bareDir := newShortTempDir(t)
	if out, err := exec.Command("git", "init", "--bare", bareDir).CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %v (%s)", err, string(out))
	}

	cloneA := newShortTempDir(t)
	if out, err := exec.Command("git", "clone", bareDir, cloneA).CombinedOutput(); err != nil {
		t.Fatalf("git clone A: %v (%s)", err, string(out))
	}
	if err := os.WriteFile(filepath.Join(cloneA, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"add", "README.md"},
		{"-c", "user.name=Init", "-c", "user.email=init@example.com", "commit", "-m", "init"},
		{"push", "-u", "origin", "HEAD"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", cloneA}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, string(out))
		}
	}

	cloneB := newShortTempDir(t)
	if out, err := exec.Command("git", "clone", bareDir, cloneB).CombinedOutput(); err != nil {
		t.Fatalf("git clone B: %v (%s)", err, string(out))
	}

	backendA := NewGitRefBackend(filepath.Join(cloneA, ".git"), 30*time.Second)
	backendB := NewGitRefBackend(filepath.Join(cloneB, ".git"), 30*time.Second)

	t1 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 1, 11, 0, 0, 0, time.UTC)

	if err := backendA.UpsertRecords(ctx, []Record{
		{ChangeID: "chg_a", ReviewedCommitID: "c1", Status: StatusConfirmed, Reviewer: "alice@example.com", UpdatedAt: t1},
		{ChangeID: "chg_shared", ReviewedCommitID: "c3", Status: StatusPending, Reviewer: "alice@example.com", UpdatedAt: t1},
	}); err != nil {
		t.Fatalf("backendA UpsertRecords: %v", err)
	}
	if _, err := backendA.SyncRemote(ctx, "origin"); err != nil {
		t.Fatalf("backendA SyncRemote: %v", err)
	}

	// B 写入自己的记录以及 chg_shared 在 t2 > t1 时的更新评审。
	if err := backendB.UpsertRecords(ctx, []Record{
		{ChangeID: "chg_b", ReviewedCommitID: "c2", Status: StatusConfirmed, Reviewer: "bob@example.com", UpdatedAt: t2},
		{ChangeID: "chg_shared", ReviewedCommitID: "c3", Status: StatusConfirmed, Reviewer: "bob@example.com", UpdatedAt: t2},
	}); err != nil {
		t.Fatalf("backendB UpsertRecords: %v", err)
	}
	recsB, err := backendB.SyncRemote(ctx, "origin")
	if err != nil {
		t.Fatalf("backendB SyncRemote: %v", err)
	}
	if len(recsB) != 4 {
		t.Fatalf("expected 4 per-reviewer records after B sync, got %d (%+v)", len(recsB), recsB)
	}

	// A 拉回并合并到本地 Store，以 UpdatedAt 最新者为准。
	recsA, err := backendA.SyncRemote(ctx, "origin")
	if err != nil {
		t.Fatalf("backendA SyncRemote 2: %v", err)
	}
	storeA, err := LoadStore(t.TempDir(), cloneA)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := storeA.MergeRecords(recsA)
	if err != nil || !changed {
		t.Fatalf("MergeRecords changed=%v err=%v", changed, err)
	}
	if got, ok := storeA.Get("chg_b"); !ok || got.Status != StatusConfirmed {
		t.Fatalf("expected chg_b confirmed in storeA, got %+v ok=%v", got, ok)
	}
	if got, ok := storeA.Get("chg_shared"); !ok || got.Status != StatusConfirmed || got.Reviewer != "bob@example.com" {
		t.Fatalf("expected chg_shared latest UpdatedAt (bob, confirmed), got %+v ok=%v", got, ok)
	}

	// Alice 在拉取 Bob 的更新记录后编辑本地备注：写入必须归属 Alice，
	// 且不得覆盖引用中 Bob 的文件。
	if err := storeA.SetNote(jj.Revision{ChangeID: "chg_shared", CommitID: "c3"}, "alice local note", "alice@example.com"); err != nil {
		t.Fatalf("SetNote: %v", err)
	}
	aliceShared, ok := storeA.Get("chg_shared")
	if !ok || aliceShared.Reviewer != "alice@example.com" || aliceShared.Note != "alice local note" {
		t.Fatalf("local note edit not attributed to alice: %+v ok=%v", aliceShared, ok)
	}
	if err := backendA.UpsertRecords(ctx, []Record{aliceShared}); err != nil {
		t.Fatalf("backendA UpsertRecords after note: %v", err)
	}
	all, err := backendA.LoadAll(ctx)
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	var aliceStored, bobStored *Record
	for i := range all {
		if all[i].ChangeID != "chg_shared" {
			continue
		}
		switch all[i].Reviewer {
		case "alice@example.com":
			aliceStored = &all[i]
		case "bob@example.com":
			bobStored = &all[i]
		}
	}
	if aliceStored == nil || aliceStored.Note != "alice local note" || aliceStored.Status != StatusPending {
		t.Fatalf("alice record not updated in her own path or lost her pending status: %+v", aliceStored)
	}
	if bobStored == nil || bobStored.Note != "" || bobStored.Status != StatusConfirmed {
		t.Fatalf("bob record was overwritten by alice's local edit: %+v", bobStored)
	}
}

func TestLSRemoteRefPresentRequiresExactRefName(t *testing.T) {
	t.Parallel()
	const sha = "6bd5c1a5ff0e303b8ff4ff7af94268c3b0f9f2c4"
	cases := []struct {
		name   string
		stdout string
		want   bool
	}{
		{"exact single line", sha + "\t" + ReviewRef + "\n", true},
		{"exact without trailer", sha + "\t" + ReviewRef, true},
		{"suffix match only", sha + "\trefs/foo/" + ReviewRef + "\n", false},
		{"other refs", sha + "\trefs/heads/main\n", false},
		{"empty output", "", false},
	}
	for _, tc := range cases {
		if got := lsRemoteRefPresent(tc.stdout, ReviewRef); got != tc.want {
			t.Fatalf("%s: lsRemoteRefPresent(%q) = %v, want %v", tc.name, tc.stdout, got, tc.want)
		}
	}
}

func TestNonInteractiveGitEnvStripsAmbientGitConfig(t *testing.T) {
	t.Parallel()
	env := nonInteractiveGitEnv([]string{
		"PATH=/usr/bin",
		"GIT_CONFIG_GLOBAL=/tmp/global",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_TRACE=1",
		"GIT_TRACE_PERFORMANCE=1",
		"GIT_CURL_VERBOSE=1",
		"GIT_TERMINAL_PROMPT=1",
		"GIT_SSH_COMMAND=ssh -v",
	})
	joined := strings.Join(env, "\n")
	for _, stripped := range []string{"GIT_CONFIG_GLOBAL=", "GIT_CONFIG_NOSYSTEM=", "GIT_TRACE=", "GIT_TRACE_PERFORMANCE=", "GIT_CURL_VERBOSE="} {
		if strings.Contains(joined, stripped) {
			t.Fatalf("expected %q to be stripped, got env:\n%s", stripped, joined)
		}
	}
	if !strings.Contains(joined, "PATH=/usr/bin") ||
		!strings.Contains(joined, "GIT_SSH_COMMAND=ssh -v") ||
		!strings.Contains(joined, "GIT_TERMINAL_PROMPT=0") {
		t.Fatalf("expected PATH/SSH to be preserved and prompt disabled, got env:\n%s", joined)
	}
}

func TestGitRefBackendUpsertSucceedsWithoutGitIdentity(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not found in PATH")
	}
	// 完全隔离 Git 配置，确保未配置 user.name/user.email。
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, key := range []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(key, "")
		_ = os.Unsetenv(key)
	}

	ctx := context.Background()
	backend := newBareReviewBackend(t)
	if out, err := exec.Command("git", "--git-dir", backend.GitDir(), "config", "user.useConfigOnly", "true").CombinedOutput(); err != nil {
		t.Fatalf("git config user.useConfigOnly: %v (%s)", err, out)
	}

	rec := Record{
		ChangeID:         "no_git_ident_1",
		ReviewedCommitID: "abc123",
		Status:           StatusConfirmed,
		Note:             "saved without git identity",
		Reviewer:         "jjonly@example.com",
		UpdatedAt:        time.Now().UTC().Truncate(time.Second),
	}
	if err := backend.UpsertRecords(ctx, []Record{rec}); err != nil {
		t.Fatalf("UpsertRecords without git identity failed: %v", err)
	}

	loaded, err := backend.LoadAll(ctx)
	if err != nil || len(loaded) != 1 || loaded[0].ChangeID != rec.ChangeID || loaded[0].Note != rec.Note {
		t.Fatalf("LoadAll after fallback identity upsert = %+v, err=%v", loaded, err)
	}
	identOut, err := exec.Command("git", "--git-dir", backend.GitDir(), "log", "-1", "--format=%an<%ae>|%cn<%ce>", ReviewRef).CombinedOutput()
	if err != nil {
		t.Fatalf("git log review ref: %v (%s)", err, identOut)
	}
	if got := strings.TrimSpace(string(identOut)); got != "jjgo<jjgo@local>|jjgo<jjgo@local>" {
		t.Fatalf("unexpected fallback commit identity: %q", got)
	}

	// 仓库中配置了真实 Git 身份时，UpsertRecords 必须予以保留。
	if out, err := exec.Command("git", "--git-dir", backend.GitDir(), "config", "user.name", "Real Dev").CombinedOutput(); err != nil {
		t.Fatalf("git config user.name: %v (%s)", err, out)
	}
	if out, err := exec.Command("git", "--git-dir", backend.GitDir(), "config", "user.email", "real@example.com").CombinedOutput(); err != nil {
		t.Fatalf("git config user.email: %v (%s)", err, out)
	}
	rec2 := rec
	rec2.ChangeID = "with_git_ident_2"
	rec2.UpdatedAt = rec.UpdatedAt.Add(time.Second)
	if err := backend.UpsertRecords(ctx, []Record{rec2}); err != nil {
		t.Fatalf("UpsertRecords with configured git identity failed: %v", err)
	}
	identOut2, err := exec.Command("git", "--git-dir", backend.GitDir(), "log", "-1", "--format=%an<%ae>|%cn<%ce>", ReviewRef).CombinedOutput()
	if err != nil {
		t.Fatalf("git log review ref 2: %v (%s)", err, identOut2)
	}
	if got := strings.TrimSpace(string(identOut2)); got != "Real Dev<real@example.com>|Real Dev<real@example.com>" {
		t.Fatalf("configured git identity was overridden: %q", got)
	}
}

func TestGitRefBackendCancelTerminatesProcessTreeAndReleasesLock(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not found in PATH")
	}
	t.Setenv("NO_PROXY", "127.0.0.1")
	t.Setenv("no_proxy", "127.0.0.1")

	started := make(chan struct{}, 1)
	stopped := make(chan struct{}, 1)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
			select {
			case stopped <- struct{}{}:
			default:
			}
		case <-release:
		}
	}))
	defer srv.Close()
	defer close(release)

	backend := newBareReviewBackend(t)
	if out, err := exec.Command("git", "--git-dir", backend.GitDir(), "remote", "add", "origin", srv.URL+"/review.git").CombinedOutput(); err != nil {
		t.Fatalf("git remote add: %v (%s)", err, out)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := backend.SyncRemote(ctx, "origin")
		done <- err
	}()

	select {
	case <-started:
	case err := <-done:
		t.Fatalf("SyncRemote exited before HTTP request arrived: %v", err)
	case <-ctx.Done():
		t.Fatalf("timed out waiting for git-remote-http request: %v", ctx.Err())
	}

	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected SyncRemote to fail after cancellation")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("SyncRemote did not exit promptly after cancellation")
	}

	select {
	case <-stopped:
	case <-time.After(4 * time.Second):
		t.Fatal("git-remote-http child outlived cancellation")
	}

	// 验证 backend.mu 已释放，且后续命令能正常执行。
	if _, err := backend.LoadAll(context.Background()); err != nil {
		t.Fatalf("LoadAll after cancelled SyncRemote failed: %v", err)
	}
}
