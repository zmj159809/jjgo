package jj

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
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
	if err := SetJJConfigJSON(ctx, runner, dir, "repo", `revset-aliases."mine()"`, `"mine()"`); err != nil {
		t.Fatalf("SetJJConfigJSON revset alias: %v", err)
	}
	if err := SetJJConfigJSON(ctx, runner, dir, "repo", "aliases.mine", `["log", "-r", "mine()"]`); err != nil {
		t.Fatalf("SetJJConfigJSON command alias: %v", err)
	}
	if err := SetJJConfigNote(ctx, runner, dir, "repo", `revset-aliases."mine()"`, "Personal revset for reviews"); err != nil {
		t.Fatalf("SetJJConfigNote: %v", err)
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
	if got := jjConfigEntryValue(snap.Entries, `revset-aliases."mine()"`); got != `"mine()"` {
		t.Fatalf("revset alias did not round trip: %q", got)
	}
	var aliasArgs []string
	if raw := jjConfigEntryValue(snap.Entries, "aliases.mine"); json.Unmarshal([]byte(raw), &aliasArgs) != nil || !slices.Equal(aliasArgs, []string{"log", "-r", "mine()"}) {
		t.Fatalf("command alias did not round trip: %q", raw)
	}
	if snap.Notes[`revset-aliases."mine()"`] != "Personal revset for reviews" {
		t.Fatalf("note did not round trip: %+v", snap.Notes)
	}
	if len(snap.Entries) == 0 {
		t.Fatal("expected configuration-file entries")
	}
	for _, entry := range snap.Entries {
		if entry.Source == "default" {
			t.Fatalf("default configuration leaked into snapshot: %+v", entry)
		}
	}
	if err := SetJJConfig(ctx, runner, dir, "repo", "bad..key", "x"); err == nil {
		t.Fatal("expected error for invalid dotted config key")
	}
	if err := SetJJConfigJSON(ctx, runner, dir, "repo", "aliases.bad", "not-json"); err == nil {
		t.Fatal("expected error for invalid JSON value")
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
	if err := SetJJConfigJSON(ctx, runner, repoDir, "user", "aliases.shared", `["user-value"]`); err != nil {
		t.Fatalf("set user alias: %v", err)
	}
	if _, err := os.Stat(userFile); err != nil {
		t.Fatalf("user config file was not created: %v", err)
	}
	if err := SetJJConfigJSON(ctx, runner, repoDir, "repo", "aliases.shared", `["repo-value"]`); err != nil {
		t.Fatalf("set repo alias: %v", err)
	}
	if err := SetJJConfigNote(ctx, runner, repoDir, "user", "aliases.shared", "user note"); err != nil {
		t.Fatalf("set user note: %v", err)
	}
	if err := SetJJConfigNote(ctx, runner, repoDir, "repo", "aliases.shared", "repo note"); err != nil {
		t.Fatalf("set repo note: %v", err)
	}

	userSnap, err := ReadJJConfig(ctx, runner, repoDir, "user")
	if err != nil {
		t.Fatalf("read user scope: %v", err)
	}
	repoSnap, err := ReadJJConfig(ctx, runner, repoDir, "repo")
	if err != nil {
		t.Fatalf("read repo scope: %v", err)
	}

	if got := jjConfigEntryValue(userSnap.Entries, "aliases.shared"); !strings.Contains(got, "user-value") {
		t.Fatalf("user alias = %q", got)
	}
	if got := jjConfigEntryValue(repoSnap.Entries, "aliases.shared"); !strings.Contains(got, "repo-value") {
		t.Fatalf("repo alias = %q", got)
	}
	if userSnap.Notes["aliases.shared"] != "user note" || repoSnap.Notes["aliases.shared"] != "repo note" {
		t.Fatalf("notes did not stay separated: user=%q repo=%q", userSnap.Notes["aliases.shared"], repoSnap.Notes["aliases.shared"])
	}
	userEntry := findJJConfigEntry(userSnap.Entries, "aliases.shared")
	repoEntry := findJJConfigEntry(repoSnap.Entries, "aliases.shared")
	if userEntry.OtherScope != "repo" || !strings.Contains(userEntry.OtherValue, "repo-value") {
		t.Fatalf("user snapshot missing repo conflict: %+v", userEntry)
	}
	if repoEntry.OtherScope != "user" || !strings.Contains(repoEntry.OtherValue, "user-value") {
		t.Fatalf("repo snapshot missing user conflict: %+v", repoEntry)
	}
	if userSnap.OtherNotes["aliases.shared"] != "repo note" || repoSnap.OtherNotes["aliases.shared"] != "user note" {
		t.Fatalf("other-scope notes missing: user=%q repo=%q", userSnap.OtherNotes["aliases.shared"], repoSnap.OtherNotes["aliases.shared"])
	}
	if userSnap.ConfigPath != userFile {
		t.Fatalf("user config path = %q, want %q", userSnap.ConfigPath, userFile)
	}
	if repoSnap.ConfigPath == "" || repoSnap.ConfigPath == userFile {
		t.Fatalf("unexpected repo config path: %q", repoSnap.ConfigPath)
	}
}

func findJJConfigEntry(entries []JJConfigEntry, name string) JJConfigEntry {
	for _, entry := range entries {
		if entry.Name == name {
			return entry
		}
	}
	return JJConfigEntry{}
}

func jjConfigEntryValue(entries []JJConfigEntry, name string) string {
	for _, entry := range entries {
		if entry.Name == name {
			return entry.Value
		}
	}
	return ""
}
