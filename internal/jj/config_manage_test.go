package jj

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionAndInitGitRepoAndRepoConfig(t *testing.T) {
	requireJJ(t)
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("JJ_CONFIG", filepath.Join(t.TempDir(), "jj-config.toml"))
	ctx := context.Background()
	runner := NewExecRunner("jj")

	ver, err := Version(ctx, runner)
	if err != nil {
		t.Fatalf("Version: %v", err)
	}
	if !strings.Contains(strings.ToLower(ver), "jj") {
		t.Fatalf("unexpected version output: %q", ver)
	}

	dir := t.TempDir()
	if err := InitGitRepo(ctx, runner, dir); err != nil {
		t.Fatalf("InitGitRepo: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".jj")); err != nil {
		t.Fatalf("expected .jj directory after init: %v", err)
	}

	if err := SetJJConfig(ctx, runner, dir, "repo", "user.name", "JJ Test User"); err != nil {
		t.Fatalf("SetJJConfig user.name: %v", err)
	}
	if err := SetJJConfig(ctx, runner, dir, "repo", "user.email", "jjtest@example.com"); err != nil {
		t.Fatalf("SetJJConfig user.email: %v", err)
	}
	if err := SetJJConfig(ctx, runner, dir, "repo", "ui.merge-editor", "meld"); err != nil {
		t.Fatalf("SetJJConfig ui.merge-editor: %v", err)
	}

	snap, err := ReadJJConfig(ctx, runner, dir)
	if err != nil {
		t.Fatalf("ReadJJConfig: %v", err)
	}
	if snap.UserName != "JJ Test User" || snap.UserEmail != "jjtest@example.com" || snap.MergeEditor != "meld" {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
	if err := SetJJConfig(ctx, runner, dir, "repo", "invalid.key", "x"); err == nil {
		t.Fatal("expected error for disallowed config key")
	}
}
