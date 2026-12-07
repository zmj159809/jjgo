package jj

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckoutPullHeadUsesFetchedCommitAndCleansRef_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not found in PATH")
	}
	local, runner, client := initTestJJRepo(t)
	ctx := t.Context()
	if err := resultError("enable automatic bookmark tracking", runner.Run(ctx, RunRequest{
		Dir: local, Args: []string{"config", "set", "--repo", "git.auto-local-bookmark", "true"},
	})); err != nil {
		t.Fatal(err)
	}
	if err := client.BookmarkCreate(ctx, "head", "@"); err != nil {
		t.Fatal(err)
	}
	remote := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(ctx, "git", args...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-b", "main", remote)
	path := filepath.Join(remote, "pull.txt")
	if err := os.WriteFile(path, []byte("from pull request\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("-C", remote, "add", "pull.txt")
	git("-C", remote, "-c", "user.name=PR Fixture", "-c", "user.email=fixture@example.com", "commit", "-m", "PR-only head")
	expected := git("-C", remote, "rev-parse", "HEAD")
	git("-C", remote, "update-ref", "refs/pull/12/head", expected)
	gitDir, err := client.GitRoot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	fetch := func(ctx context.Context, dir, ref string) error {
		_, err := runPullGit(ctx, dir, "fetch", "--no-tags", "--no-write-fetch-head", "--refmap=", "--", remote, "refs/pull/12/head:"+ref)
		return err
	}
	parent := func() string {
		t.Helper()
		res := runner.Run(ctx, RunRequest{Dir: local, Args: []string{"log", "--no-graph", "-r", "@-", "-T", "commit_id"}})
		if res.Err != nil {
			t.Fatal(resultError("jj log", res))
		}
		return strings.TrimSpace(res.Stdout)
	}
	previous := parent()
	localHead := func() string {
		t.Helper()
		res := runner.Run(ctx, RunRequest{Dir: local, Args: []string{"log", "--no-graph", "-r", "head", "-T", "commit_id"}})
		if res.Err != nil {
			t.Fatal(resultError("jj log", res))
		}
		return strings.TrimSpace(res.Stdout)
	}
	originalHead := localHead()
	if err := client.CheckoutPullHead(ctx, strings.Repeat("1", 40), fetch); err == nil || parent() != previous {
		t.Fatalf("advanced remote branch changed the working copy: %v", err)
	}
	if err := client.CheckoutPullHead(ctx, expected, fetch); err != nil {
		t.Fatal(err)
	}
	if actual := parent(); actual != expected {
		t.Fatalf("working-copy parent=%q want %q", actual, expected)
	}
	if after := localHead(); after != originalHead {
		t.Fatalf("local head bookmark changed from %q to %q", originalHead, after)
	}
	if data, err := os.ReadFile(filepath.Join(local, "pull.txt")); err != nil || string(data) != "from pull request\n" {
		t.Fatalf("working-copy file=%q error=%v", data, err)
	}
	if refs := git("--git-dir", gitDir, "for-each-ref", "refs/remotes/jjgo-pull-*"); refs != "" {
		t.Fatalf("left temporary refs: %s", refs)
	}
}
