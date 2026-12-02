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

func TestGitRefBackendColocatedAndNonColocated(t *testing.T) {
	requireJJAndGit(t)
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("JJ_CONFIG", filepath.Join(t.TempDir(), "jj-config.toml"))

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

			// Verify working tree, jj status, git branches, and jj bookmarks are untouched.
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

func TestGitRefBackendMultiCloneSyncAndLatestUpdatedAtWins(t *testing.T) {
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

	// B writes its own record and an updated review for chg_shared at t2 > t1.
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

	// A syncs back and merges into local Store with latest UpdatedAt winning.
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

	// Alice edits her local note after pulling Bob's newer record: the write must be
	// attributed to Alice and must not overwrite Bob's file in the ref.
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
	if aliceStored == nil || aliceStored.Note != "alice local note" {
		t.Fatalf("alice record not updated in her own path: %+v", aliceStored)
	}
	if bobStored == nil || bobStored.Note != "" || bobStored.Status != StatusConfirmed {
		t.Fatalf("bob record was overwritten by alice's local edit: %+v", bobStored)
	}
}

func TestNonInteractiveGitEnvStripsAmbientGitConfig(t *testing.T) {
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
