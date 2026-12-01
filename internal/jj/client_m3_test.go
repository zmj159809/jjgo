package jj

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 1x1 transparent PNG bytes.
const testPNG1x1Base64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII="

func initShortTestJJRepo(t *testing.T) (string, *ExecRunner, *Client) {
	t.Helper()
	requireJJ(t)
	base, err := os.MkdirTemp("", "jjgo-m3-")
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
	runner := NewExecRunner("jj")
	ctx := context.Background()

	if res := runner.Run(ctx, RunRequest{Dir: dir, UseDirOnly: true, Args: []string{"git", "init"}}); res.Err != nil {
		t.Fatalf("jj git init: %v (%s)", res.Err, res.Stderr)
	}
	for _, kv := range [][2]string{
		{"user.name", "M3 Tester"},
		{"user.email", "m3@example.com"},
	} {
		if res := runner.Run(ctx, RunRequest{Dir: dir, Args: []string{"config", "set", "--repo", kv[0], kv[1]}}); res.Err != nil {
			t.Fatalf("config set: %v (%s)", res.Err, res.Stderr)
		}
	}
	return dir, runner, NewClient(dir, runner)
}

func TestRangeDiffFileShowAndMergeWithRealJJ(t *testing.T) {
	dir, _, client := initShortTestJJRepo(t)
	ctx := context.Background()

	pngBytes, err := base64.StdEncoding.DecodeString(testPNG1x1Base64)
	if err != nil {
		t.Fatal(err)
	}

	// Commit 1 (base)
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "icon.png"), pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Commit(ctx, "feat: base"); err != nil {
		t.Fatalf("Commit 1: %v", err)
	}
	op1, _ := client.CurrentOpID(ctx, false)
	baseRevs, _ := client.Log(ctx, op1, "@-", 1)
	baseCommit := baseRevs[0].CommitID

	// Commit 2 (target)
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# v2\nupdated\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "added.json"), []byte(`{"ok":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Commit(ctx, "feat: v2"); err != nil {
		t.Fatalf("Commit 2: %v", err)
	}
	op2, _ := client.CurrentOpID(ctx, false)
	v2Revs, _ := client.Log(ctx, op2, "@-", 1)
	v2Commit := v2Revs[0].CommitID

	// 1. DiffRangeFiles & DiffRangeSingleFileGit
	files, err := client.DiffRangeFiles(ctx, op2, baseCommit, v2Commit)
	if err != nil {
		t.Fatalf("DiffRangeFiles: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 changed files between base and v2, got %+v", files)
	}

	diffRes, err := client.DiffRangeSingleFileGit(ctx, op2, baseCommit, v2Commit, "README.md", 1024*1024)
	if err != nil || !strings.Contains(diffRes.Patch, "+# v2") {
		t.Fatalf("DiffRangeSingleFileGit: res=%+v err=%v", diffRes, err)
	}

	// 2. FileShowBytes: text, binary PNG, missing in base, and size truncation
	mdRes, err := client.FileShowBytes(ctx, op2, v2Commit, "README.md", 1024*1024)
	if err != nil || mdRes.Missing || mdRes.Truncated || !strings.Contains(string(mdRes.Data), "updated") {
		t.Fatalf("FileShowBytes README.md: res=%+v err=%v", mdRes, err)
	}

	pngRes, err := client.FileShowBytes(ctx, op2, baseCommit, "icon.png", 1024*1024)
	if err != nil || !bytes.Equal(pngRes.Data, pngBytes) {
		t.Fatalf("FileShowBytes icon.png binary mismatch: len=%d want=%d err=%v", len(pngRes.Data), len(pngBytes), err)
	}

	missingRes, err := client.FileShowBytes(ctx, op2, baseCommit, "added.json", 1024*1024)
	if err != nil || !missingRes.Missing {
		t.Fatalf("expected Missing=true for added.json in baseCommit, got res=%+v err=%v", missingRes, err)
	}

	truncRes, err := client.FileShowBytes(ctx, op2, v2Commit, "README.md", 3)
	if err != nil || !truncRes.Truncated || len(truncRes.Data) != 0 {
		t.Fatalf("expected Truncated=true when maxBytes=3, got res=%+v err=%v", truncRes, err)
	}

	// 3. Merge creates multi-parent commit
	if err := client.New(ctx, baseCommit); err != nil {
		t.Fatalf("New side branch: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "side.txt"), []byte("side\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Describe(ctx, "@", "feat: side"); err != nil {
		t.Fatalf("Describe side: %v", err)
	}
	op3, _ := client.CurrentOpID(ctx, false)
	sideRevs, _ := client.Log(ctx, op3, "@", 1)
	sideCommit := sideRevs[0].CommitID

	if err := client.Merge(ctx, v2Commit, sideCommit, "merge: v2 + side"); err != nil {
		t.Fatalf("Merge: %v", err)
	}
	op4, _ := client.CurrentOpID(ctx, false)
	mergeRevs, _ := client.Log(ctx, op4, "@", 1)
	if len(mergeRevs) != 1 || len(mergeRevs[0].Parents) != 2 {
		t.Fatalf("expected 2-parent merge commit, got %+v", mergeRevs)
	}
}
