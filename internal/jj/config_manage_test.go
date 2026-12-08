package jj

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionAndInitGitRepoAndRepoConfig(t *testing.T) {
	t.Parallel()
	requireJJ(t)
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
	const diffEditor = `["C:\\Program Files\\Tool\\diff.exe","--new window","quote\"argument"]`
	if err := SetJJConfig(ctx, runner, dir, "repo", "ui.diff-editor", diffEditor); err != nil {
		t.Fatalf("SetJJConfig ui.diff-editor: %v", err)
	}

	snap, err := ReadJJConfig(ctx, runner, dir, "repo")
	if err != nil {
		t.Fatalf("ReadJJConfig: %v", err)
	}
	if snap.UserName != "JJ Test User" || snap.UserEmail != "jjtest@example.com" || snap.MergeEditor != "meld" {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
	if snap.DiffEditor != diffEditor {
		t.Fatalf("editor arguments did not round trip: %q", snap.DiffEditor)
	}
	if err := SetJJConfig(ctx, runner, dir, "repo", "invalid.key", "x"); err == nil {
		t.Fatal("expected error for disallowed config key")
	}
}

func TestReadJJConfigScopeSeparation(t *testing.T) {
	requireJJ(t)
	ctx := context.Background()
	runner := NewExecRunner("jj")
	userFile := filepath.Join(t.TempDir(), "jj-config.toml")
	repoDir := t.TempDir()
	t.Setenv("JJ_CONFIG", userFile)

	if err := InitGitRepo(ctx, runner, repoDir); err != nil {
		t.Fatalf("InitGitRepo: %v", err)
	}
	if err := SetJJConfig(ctx, runner, repoDir, "user", "user.name", "User Scope"); err != nil {
		t.Fatalf("set user name: %v", err)
	}
	if err := SetJJConfig(ctx, runner, repoDir, "repo", "user.name", "Repo Scope"); err != nil {
		t.Fatalf("set repo name: %v", err)
	}

	userSnap, err := ReadJJConfig(ctx, runner, repoDir, "user")
	if err != nil {
		t.Fatalf("read user scope: %v", err)
	}
	repoSnap, err := ReadJJConfig(ctx, runner, repoDir, "repo")
	if err != nil {
		t.Fatalf("read repo scope: %v", err)
	}

	if userSnap.UserName != "User Scope" || userSnap.Scope != "user" {
		t.Fatalf("unexpected user snapshot: %+v", userSnap)
	}
	if repoSnap.UserName != "Repo Scope" || repoSnap.Scope != "repo" {
		t.Fatalf("unexpected repo snapshot: %+v", repoSnap)
	}
	if userSnap.ConfigPath != userFile {
		t.Fatalf("user config path = %q, want %q", userSnap.ConfigPath, userFile)
	}
	if repoSnap.ConfigPath == "" || repoSnap.ConfigPath == userFile {
		t.Fatalf("unexpected repo config path: %q", repoSnap.ConfigPath)
	}
}
