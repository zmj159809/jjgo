package jj

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func TestApplyPartialChangeWithJJ_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	for _, action := range []PartialAction{PartialSplit, PartialSquash, PartialRestore} {
		t.Run(string(action), func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			change, client, original, selected, retained := partialFixture(t)
			change.Action = action
			if err := client.ApplyPartialChange(ctx, change); err != nil {
				t.Fatal(err)
			}
			if action == PartialRestore {
				assertPartialText(t, client, "@", change.Path, retained)
			} else {
				assertPartialText(t, client, "@", change.Path, original)
				assertPartialText(t, client, "@-", change.Path, selected)
			}
			assertPartialText(t, client, "@", "unrelated.txt", "working copy\n")
			assertPartialText(t, client, "@-", "unrelated.txt", "base\n")
			if action == PartialSplit {
				const messageTemplate = `description.first_line() ++ "\n"`
				res := client.Runner.Run(ctx, RunRequest{Dir: client.RepoPath, Args: []string{"log", "-G", "-r", "@-", "-T", messageTemplate}})
				if err := resultError("jj log", res); err != nil || strings.TrimSpace(res.Stdout) != change.Message {
					t.Fatalf("split description = %q, error %v", res.Stdout, err)
				}
			}
		})
	}
}

func TestApplyPartialChangeRejectsModifiedWorkingCopy(t *testing.T) {
	t.Parallel()
	change, client, original, _, _ := partialFixture(t)
	writePartialFixture(t, client, change.Path, original+"edited outside app")
	if err := client.ApplyPartialChange(t.Context(), change); err == nil {
		t.Fatal("restore accepted a stale working copy diff")
	}
	assertPartialText(t, client, "@", change.Path, original+"edited outside app")
}

func TestApplyPartialChangesAcrossFilesInOneAction(t *testing.T) {
	t.Parallel()
	first, client, original, selected, _ := partialFixture(t)
	ctx := t.Context()
	secondDiff, err := client.DiffSingleFileGit(ctx, first.OpID, first.CommitID, "unrelated.txt", 0)
	if err != nil {
		t.Fatal(err)
	}
	secondPatches, err := editor.ParsePatch(secondDiff.Patch)
	if err != nil || len(secondPatches) != 1 || len(secondPatches[0].Hunks) != 1 {
		t.Fatalf("second file patch = %+v, error %v", secondPatches, err)
	}
	first.Action = PartialSplit
	second := PartialChange{
		OpID: first.OpID, CommitID: first.CommitID, Path: "unrelated.txt", Patch: secondPatches[0],
		Selected: []bool{true}, Action: PartialSplit,
	}
	if err := client.ApplyPartialChanges(ctx, []PartialChange{first, second}); err != nil {
		t.Fatal(err)
	}
	assertPartialText(t, client, "@", first.Path, original)
	assertPartialText(t, client, "@-", first.Path, selected)
	assertPartialText(t, client, "@-", second.Path, "working copy\n")
}

func TestApplyPartialChangeSelectedLineWithJJ(t *testing.T) {
	t.Parallel()
	change, client, original, _, _ := partialFixture(t)
	change.Action = PartialSplit
	change.Selected = []bool{false, false}
	change.SelectedLines = make([][]bool, len(change.Patch.Hunks))
	for i, hunk := range change.Patch.Hunks {
		change.SelectedLines[i] = make([]bool, len(hunk.Lines))
		if i == 0 {
			for j, line := range hunk.Lines {
				if strings.HasPrefix(line, "+") {
					change.SelectedLines[i][j] = true
				}
			}
		}
	}
	if err := client.ApplyPartialChange(t.Context(), change); err != nil {
		t.Fatal(err)
	}
	selectedTree := "first\nfirst changed\n" + strings.Repeat("middle\n", 16) + "last\n"
	assertPartialText(t, client, "@-", change.Path, selectedTree)
	assertPartialText(t, client, "@", change.Path, original)
}

func TestSelectedPartialPatchAppliesOnlySelectedChangedLines(t *testing.T) {
	patches, err := editor.ParsePatch("diff --git a/file.txt b/file.txt\n--- a/file.txt\n+++ b/file.txt\n@@ -2 +2 @@\n-old\n+new\n")
	if err != nil || len(patches) != 1 {
		t.Fatalf("parse patch: %v, %+v", err, patches)
	}
	file := partialEditFile{Path: "file.txt", Patch: patches[0], Selected: []bool{false}, SelectedLines: [][]bool{{false, true}}}
	got, err := selectedPartialPatch(file, false).Apply("before\nold\nafter\n")
	if err != nil || got != "before\nold\nnew\nafter\n" {
		t.Fatalf("selected insertion result = %q, error %v", got, err)
	}
	file.SelectedLines[0] = []bool{true, false}
	got, err = selectedPartialPatch(file, false).Apply("before\nold\nafter\n")
	if err != nil || got != "before\nafter\n" {
		t.Fatalf("selected deletion result = %q, error %v", got, err)
	}
}

func TestApplyPartialChangeRejectsMismatchedPatch_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	change, client, original, _, _ := partialFixture(t)
	change.Patch.Hunks[0].Lines[0] = "-incorrect original content"
	if err := client.ApplyPartialChange(t.Context(), change); err == nil {
		t.Fatal("restore accepted a patch with mismatched text")
	}
	assertPartialText(t, client, "@", change.Path, original)
}

func TestApplyPartialChangeToVisibleHistoricalRevision_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	change, client, original, _, retained := partialFixture(t)
	ctx := t.Context()
	if err := client.New(ctx); err != nil {
		t.Fatal(err)
	}
	op, err := client.CurrentOpID(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	change.OpID = op
	if err := client.ApplyPartialChange(ctx, change); err != nil {
		t.Fatal(err)
	}
	assertPartialText(t, client, "@-", change.Path, retained)
	assertPartialText(t, client, "@", change.Path, retained)

	change.OpID, err = client.CurrentOpID(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	// 即使重写前提交已被隐藏，JJ 仍可通过 ID 读取它。
	assertPartialText(t, client, change.CommitID, change.Path, original)
	if err := client.ApplyPartialChange(ctx, change); err == nil {
		t.Fatal("restore accepted a hidden revision")
	}
	assertPartialText(t, client, "@-", change.Path, retained)
}

func TestApplyPartialChangeRejectsSymlinks(t *testing.T) {
	t.Parallel()
	dir, runner, client := initTestJJRepo(t)
	ctx := t.Context()
	const name = "link"
	link := filepath.Join(dir, name)
	if err := os.Symlink("left", link); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	res := runner.Run(ctx, RunRequest{Dir: dir, Args: []string{"commit", "-m", "base"}})
	if err := resultError("jj commit", res); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("right", link); err != nil {
		t.Fatal(err)
	}
	op, err := client.CurrentOpID(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	revs, err := client.LogLite(ctx, op, "@", 1)
	if err != nil || len(revs) != 1 {
		t.Fatalf("working copy revision = %v, error %v", revs, err)
	}
	commit := revs[0].CommitID
	diff, err := client.DiffSingleFileGit(ctx, op, commit, name, 0)
	if err != nil {
		t.Fatal(err)
	}
	patches, err := editor.ParsePatch(diff.Patch)
	if err != nil || len(patches) != 1 || len(patches[0].Hunks) != 1 {
		t.Fatalf("expected a symlink hunk, got %v, error %v", patches, err)
	}
	change := PartialChange{
		OpID: op, CommitID: commit, Path: name, Patch: patches[0], Selected: []bool{true}, Action: PartialRestore,
	}
	if err := client.ApplyPartialChange(ctx, change); err == nil {
		t.Fatal("restore accepted a symlink")
	}
	if target, err := os.Readlink(link); err != nil || target != "right" {
		t.Fatalf("working copy symlink = %q, error %v", target, err)
	}
}

func partialFixture(t *testing.T) (PartialChange, *Client, string, string, string) {
	t.Helper()
	dir, runner, client := initTestJJRepo(t)
	ctx := t.Context()
	const name = "path + with spaces.txt"
	const first, last = "first\n", "last\n"
	const firstChanged, lastChanged = "first changed\n", "last changed"
	middle := strings.Repeat("middle\n", 16)
	writePartialFixture(t, client, name, first+middle+last)
	writePartialFixture(t, client, "unrelated.txt", "base\n")
	res := runner.Run(ctx, RunRequest{Dir: dir, Args: []string{"commit", "-m", "base"}})
	if err := resultError("jj commit", res); err != nil {
		t.Fatal(err)
	}
	original := firstChanged + middle + lastChanged
	writePartialFixture(t, client, name, original)
	writePartialFixture(t, client, "unrelated.txt", "working copy\n")
	op, err := client.CurrentOpID(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	revisions, err := client.LogLite(ctx, op, "@", 1)
	if err != nil || len(revisions) != 1 {
		t.Fatalf("working copy revision = %v, error %v", revisions, err)
	}
	commit := revisions[0].CommitID
	diff, err := client.DiffSingleFileGit(ctx, op, commit, name, 0)
	if err != nil {
		t.Fatal(err)
	}
	patches, err := editor.ParsePatch(diff.Patch)
	if err != nil || len(patches) != 1 || len(patches[0].Hunks) != 2 {
		t.Fatalf("expected two hunks for %q, got %v, error %v", name, patches, err)
	}
	change := PartialChange{
		OpID: op, CommitID: commit, Path: name, Patch: patches[0], Selected: []bool{true, false},
		Action: PartialRestore, Message: "Selected first hunk",
	}
	return change, client, original, firstChanged + middle + last, first + middle + lastChanged
}

func writePartialFixture(t *testing.T, client *Client, file, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(client.RepoPath, file), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func assertPartialText(t *testing.T, client *Client, rev, file, want string) {
	t.Helper()
	ctx := context.Background()
	op, err := client.CurrentOpID(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	got, err := client.FileShowBytes(ctx, op, rev, file, 0)
	if err != nil || string(got.Data) != want {
		t.Fatalf("%s %s = %q, error %v, want %q", rev, file, got.Data, err, want)
	}
}

func TestPartialFileHasSelectionAndChunkCounts(t *testing.T) {
	t.Parallel()
	patchText := strings.Join([]string{
		"diff --git a/sample.go b/sample.go",
		"--- a/sample.go",
		"+++ b/sample.go",
		"@@ -1,4 +1,4 @@",
		" ctx0",
		"-old1",
		"+new1",
		" ctx1",
		"-old2",
		"+new2",
		"@@ -10,2 +10,1 @@",
		"-old3",
		"-old4",
		"+new3",
		"\\ No newline at end of file",
		"",
	}, "\n")
	patches, err := editor.ParsePatch(patchText)
	if err != nil || len(patches) != 1 || len(patches[0].Hunks) != 2 {
		t.Fatalf("parse patch: err=%v patches=%+v", err, patches)
	}
	p := patches[0]

	// 仅选中上下文行和 EOF 标记行不得视为有效选中。
	contextOnly := PartialChange{
		Path:          "sample.go",
		Patch:         p,
		SelectedLines: [][]bool{{true, false, false, true, false, false}, {false, false, false, true}},
	}
	if PartialFileHasSelection(contextOnly) {
		t.Fatal("expected context/EOF-only selection to be false")
	}
	if sel, total := PartialChangeChunkCounts(contextOnly); sel != 0 || total != 3 {
		t.Fatalf("contextOnly chunk counts = (%d, %d), want (0, 3)", sel, total)
	}

	// 整块选中第一个 hunk（含 2 个由上下文分隔的连续变更块）。
	wholeFirst := PartialChange{Path: "sample.go", Patch: p, Selected: []bool{true, false}}
	if !PartialFileHasSelection(wholeFirst) {
		t.Fatal("expected wholeFirst to have selection")
	}
	if sel, total := PartialChangeChunkCounts(wholeFirst); sel != 2 || total != 3 {
		t.Fatalf("wholeFirst chunk counts = (%d, %d), want (2, 3)", sel, total)
	}

	// 在第二个 hunk 内部按非连续行选中：[-old3(on), -old4(off), +new3(on)] 拆分为 3 子段（已选 2 段）。
	splitInner := PartialChange{
		Path:          "sample.go",
		Patch:         p,
		Selected:      []bool{false, false},
		SelectedLines: [][]bool{{false, false, false, false, false, false}, {true, false, true, false}},
	}
	if sel, total := PartialChangeChunkCounts(splitInner); sel != 2 || total != 5 {
		t.Fatalf("splitInner chunk counts = (%d, %d), want (2, 5)", sel, total)
	}

	// Selected[i]=true 覆盖 SelectedLines[i]。
	overrideAll := PartialChange{
		Path:          "sample.go",
		Patch:         p,
		Selected:      []bool{true, true},
		SelectedLines: [][]bool{{false, false, false, false, false, false}, {false, false, false, false}},
	}
	if sel, total := PartialChangeChunkCounts(overrideAll); sel != 3 || total != 3 {
		t.Fatalf("overrideAll chunk counts = (%d, %d), want (3, 3)", sel, total)
	}
}
