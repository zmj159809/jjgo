package jj

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func TestApplyPartialChangeWithJJ(t *testing.T) {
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

func TestApplyPartialChangeRejectsMismatchedPatch(t *testing.T) {
	t.Parallel()
	change, client, original, _, _ := partialFixture(t)
	change.Patch.Hunks[0].Lines[0] = "-incorrect original content"
	if err := client.ApplyPartialChange(t.Context(), change); err == nil {
		t.Fatal("restore accepted a patch with mismatched text")
	}
	assertPartialText(t, client, "@", change.Path, original)
}

func TestApplyPartialChangeToVisibleHistoricalRevision(t *testing.T) {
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
	// JJ can still read the pre-rewrite commit by ID, even after it is hidden.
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
