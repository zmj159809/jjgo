package jj

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestClassifyConflict(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		added    []string
		removed  []string
		wantKind ConflictKind
		wantExec bool
	}{
		{
			name:     "two-sided regular files",
			added:    []string{"file", "file"},
			removed:  []string{"file"},
			wantKind: ConflictTwoSided,
			wantExec: false,
		},
		{
			name:     "two-sided executable files",
			added:    []string{"file+x", "file+x"},
			removed:  []string{"file+x"},
			wantKind: ConflictTwoSided,
			wantExec: false,
		},
		{
			name:     "add/add empty removed",
			added:    []string{"file", "file"},
			removed:  nil,
			wantKind: ConflictAddAdd,
			wantExec: false,
		},
		{
			name:     "add/add single absent removed",
			added:    []string{"file", "file"},
			removed:  []string{"absent"},
			wantKind: ConflictAddAdd,
			wantExec: false,
		},
		{
			name:     "add/add multiple absent removed",
			added:    []string{"file", "file"},
			removed:  []string{"absent", "absent"},
			wantKind: ConflictAddAdd,
			wantExec: false,
		},
		{
			name:     "add/add exec mismatch",
			added:    []string{"file", "file+x"},
			removed:  []string{"absent"},
			wantKind: ConflictAddAdd,
			wantExec: true,
		},
		{
			name:     "modify/delete right absent",
			added:    []string{"file", "absent"},
			removed:  []string{"file"},
			wantKind: ConflictModifyDelete,
			wantExec: false,
		},
		{
			name:     "modify/delete left absent with exec mismatch",
			added:    []string{"absent", "file+x"},
			removed:  []string{"file"},
			wantKind: ConflictModifyDelete,
			wantExec: true,
		},
		{
			name:     "executable mode added differs",
			added:    []string{"file", "file+x"},
			removed:  []string{"file"},
			wantKind: ConflictExecutableMode,
			wantExec: true,
		},
		{
			name:     "executable mode removed differs",
			added:    []string{"file+x", "file+x"},
			removed:  []string{"file"},
			wantKind: ConflictExecutableMode,
			wantExec: true,
		},
		{
			name:     "two added with two non-absent removed falls back to multi-sided",
			added:    []string{"file", "file"},
			removed:  []string{"file", "file"},
			wantKind: ConflictMultiSided,
			wantExec: false,
		},
		{
			name:     "three-sided regular files",
			added:    []string{"file", "file", "file"},
			removed:  []string{"file", "file"},
			wantKind: ConflictMultiSided,
			wantExec: false,
		},
		{
			name:     "three-sided with exec mismatch",
			added:    []string{"file", "file+x", "file"},
			removed:  []string{"file", "file"},
			wantKind: ConflictMultiSided,
			wantExec: true,
		},
		{
			name:     "both added absent unsupported",
			added:    []string{"absent", "absent"},
			removed:  []string{"file"},
			wantKind: ConflictUnsupported,
			wantExec: false,
		},
		{
			name:     "both added absent preserves exec mismatch",
			added:    []string{"absent", "absent"},
			removed:  []string{"file", "file+x"},
			wantKind: ConflictUnsupported,
			wantExec: true,
		},
		{
			name:     "single added unsupported",
			added:    []string{"file"},
			removed:  nil,
			wantKind: ConflictUnsupported,
			wantExec: false,
		},
		{
			name:     "empty added and removed unsupported",
			added:    nil,
			removed:  nil,
			wantKind: ConflictUnsupported,
			wantExec: false,
		},
		{
			name:     "symlink in added unsupported",
			added:    []string{"symlink", "file"},
			removed:  []string{"file"},
			wantKind: ConflictUnsupported,
			wantExec: false,
		},
		{
			name:     "tree in removed unsupported",
			added:    []string{"file", "file"},
			removed:  []string{"tree"},
			wantKind: ConflictUnsupported,
			wantExec: false,
		},
		{
			name:     "empty token rejected even with exec mismatch",
			added:    []string{"file", "file+x", ""},
			removed:  []string{"file"},
			wantKind: ConflictUnsupported,
			wantExec: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			gotKind, gotExec := ClassifyConflict(tc.added, tc.removed)
			if gotKind != tc.wantKind || gotExec != tc.wantExec {
				t.Fatalf("ClassifyConflict(%v, %v) = (%v, %v), want (%v, %v)",
					tc.added, tc.removed, gotKind, gotExec, tc.wantKind, tc.wantExec)
			}
		})
	}

	wantStrings := map[ConflictKind]string{
		ConflictTwoSided:       "two-sided",
		ConflictAddAdd:         "add/add",
		ConflictModifyDelete:   "modify/delete",
		ConflictMultiSided:     "multi-sided",
		ConflictExecutableMode: "executable-mode",
		ConflictUnsupported:    "unsupported",
	}
	for kind, want := range wantStrings {
		if got := kind.String(); got != want {
			t.Fatalf("ConflictKind(%d).String() = %q, want %q", kind, got, want)
		}
	}
	if got := ConflictKind(250).String(); got != "ConflictKind(250)" {
		t.Fatalf("unknown ConflictKind.String() = %q", got)
	}

	entry := ConflictEntry{
		Added:   []string{"file", "file", "file"},
		Removed: []string{"file", "file"},
	}
	if got := entry.DescribeConflict(); got != "add=file,file,file rem=file,file" {
		t.Fatalf("DescribeConflict() = %q, want %q", got, "add=file,file,file rem=file,file")
	}
}

func runTestJJ(t *testing.T, runner *ExecRunner, dir string, args ...string) string {
	t.Helper()
	res := runner.Run(context.Background(), RunRequest{Dir: dir, Args: args})
	if err := resultError("jj "+strings.Join(args, " "), res); err != nil {
		t.Fatalf("jj %v failed: %v", args, err)
	}
	return strings.TrimSpace(res.Stdout)
}

func writeTestFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("MkdirAll(%s): %v", full, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", full, err)
	}
}

func createConflictBranch(t *testing.T, runner *ExecRunner, dir, baseRev, rel, content string, deleteFile bool, msg string) string {
	t.Helper()
	runTestJJ(t, runner, dir, "new", baseRev, "-m", msg)
	if deleteFile {
		if err := os.Remove(filepath.Join(dir, rel)); err != nil {
			t.Fatalf("Remove(%s): %v", rel, err)
		}
	} else {
		writeTestFile(t, dir, rel, content)
	}
	return runTestJJ(t, runner, dir, "log", "-r", "@", "--no-graph", "-T", "commit_id")
}

func TestConflictEntriesAddAdd(t *testing.T) {
	t.Parallel()
	dir, runner, client := initShortTestJJRepo(t)
	ctx := context.Background()

	base := runTestJJ(t, runner, dir, "log", "-r", "@", "--no-graph", "-T", "commit_id")
	sideA := createConflictBranch(t, runner, dir, base, "dup.txt", "alpha\n", false, "add alpha")
	sideB := createConflictBranch(t, runner, dir, base, "dup.txt", "beta\n", false, "add beta")
	runTestJJ(t, runner, dir, "new", sideA, sideB, "-m", "merge add/add")

	head, err := client.ConflictHead(ctx)
	if err != nil {
		t.Fatalf("ConflictHead: %v", err)
	}
	entries, err := client.ConflictEntries(ctx, head.Commit)
	if err != nil {
		t.Fatalf("ConflictEntries: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("ConflictEntries len = %d, want 1 (%+v)", len(entries), entries)
	}
	got := entries[0]
	if got.Path != "dup.txt" || !got.Manual || got.Kind != ConflictAddAdd || got.HasExecMismatch {
		t.Fatalf("unexpected add/add entry: %+v", got)
	}
	if !slices.Equal(got.Added, []string{"file", "file"}) {
		t.Fatalf("Added = %v, want [file file]", got.Added)
	}
	if len(got.Removed) != 0 && !slices.Equal(got.Removed, []string{"absent"}) {
		t.Fatalf("Removed = %v, want empty or [absent]", got.Removed)
	}
	t.Logf("add/add entry: %+v (%s)", got, got.DescribeConflict())
}

func TestConflictEntriesModifyDelete(t *testing.T) {
	t.Parallel()
	dir, runner, client := initShortTestJJRepo(t)
	ctx := context.Background()

	writeTestFile(t, dir, "note.txt", "base\n")
	base := runTestJJ(t, runner, dir, "log", "-r", "@", "--no-graph", "-T", "commit_id")
	sideMod := createConflictBranch(t, runner, dir, base, "note.txt", "modified\n", false, "modify note")
	sideDel := createConflictBranch(t, runner, dir, base, "note.txt", "", true, "delete note")
	runTestJJ(t, runner, dir, "new", sideMod, sideDel, "-m", "merge mod/del")

	head, err := client.ConflictHead(ctx)
	if err != nil {
		t.Fatalf("ConflictHead: %v", err)
	}
	entries, err := client.ConflictEntries(ctx, head.Commit)
	if err != nil {
		t.Fatalf("ConflictEntries: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("ConflictEntries len = %d, want 1 (%+v)", len(entries), entries)
	}
	got := entries[0]
	if got.Path != "note.txt" || !got.Manual || got.Kind != ConflictModifyDelete || got.HasExecMismatch {
		t.Fatalf("unexpected modify/delete entry: %+v", got)
	}
	if len(got.Added) != 2 || slices.Contains(got.Added, "file") == false || slices.Contains(got.Added, "absent") == false {
		t.Fatalf("Added = %v, want one file and one absent", got.Added)
	}
	if !slices.Equal(got.Removed, []string{"file"}) {
		t.Fatalf("Removed = %v, want [file]", got.Removed)
	}
	t.Logf("modify/delete entry: %+v (%s)", got, got.DescribeConflict())
}

func TestConflictEntriesNoTerminatingNewline(t *testing.T) {
	t.Parallel()
	dir, runner, client := initShortTestJJRepo(t)
	ctx := context.Background()

	writeTestFile(t, dir, "noeol.txt", "base")
	base := runTestJJ(t, runner, dir, "log", "-r", "@", "--no-graph", "-T", "commit_id")
	sideA := createConflictBranch(t, runner, dir, base, "noeol.txt", "left", false, "left noeol")
	sideB := createConflictBranch(t, runner, dir, base, "noeol.txt", "right", false, "right noeol")
	runTestJJ(t, runner, dir, "new", sideA, sideB, "-m", "merge noeol")

	head, err := client.ConflictHead(ctx)
	if err != nil {
		t.Fatalf("ConflictHead: %v", err)
	}
	entries, err := client.ConflictEntries(ctx, head.Commit)
	if err != nil {
		t.Fatalf("ConflictEntries: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("ConflictEntries len = %d, want 1 (%+v)", len(entries), entries)
	}
	got := entries[0]
	if got.Path != "noeol.txt" || !got.Manual || got.Kind != ConflictTwoSided || got.HasExecMismatch {
		t.Fatalf("unexpected no-EOL entry: %+v", got)
	}
	snap, err := client.ConflictSnapshot(ctx, head.Commit, "noeol.txt")
	if err != nil {
		t.Fatalf("ConflictSnapshot: %v", err)
	}
	if !strings.Contains(snap, "(no terminating newline)") {
		t.Fatalf("ConflictSnapshot missing no-terminating-newline marker:\n%s", snap)
	}
}

func TestConflictEntriesThreeSided(t *testing.T) {
	t.Parallel()
	dir, runner, client := initShortTestJJRepo(t)
	ctx := context.Background()

	writeTestFile(t, dir, "tri.txt", "base\n")
	base := runTestJJ(t, runner, dir, "log", "-r", "@", "--no-graph", "-T", "commit_id")
	sideA := createConflictBranch(t, runner, dir, base, "tri.txt", "one\n", false, "side one")
	sideB := createConflictBranch(t, runner, dir, base, "tri.txt", "two\n", false, "side two")
	sideC := createConflictBranch(t, runner, dir, base, "tri.txt", "three\n", false, "side three")
	runTestJJ(t, runner, dir, "new", sideA, sideB, sideC, "-m", "merge three-sided")

	head, err := client.ConflictHead(ctx)
	if err != nil {
		t.Fatalf("ConflictHead: %v", err)
	}
	entries, err := client.ConflictEntries(ctx, head.Commit)
	if err != nil {
		t.Fatalf("ConflictEntries: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("ConflictEntries len = %d, want 1 (%+v)", len(entries), entries)
	}
	got := entries[0]
	if got.Path != "tri.txt" || !got.Manual || got.Kind != ConflictMultiSided || got.HasExecMismatch {
		t.Fatalf("unexpected three-sided entry: %+v", got)
	}
	if !slices.Equal(got.Added, []string{"file", "file", "file"}) || !slices.Equal(got.Removed, []string{"file", "file"}) {
		t.Fatalf("unexpected terms: %+v (%s)", got, got.DescribeConflict())
	}
}

func TestConflictSetFileExecutable(t *testing.T) {
	t.Parallel()
	dir, runner, client := initShortTestJJRepo(t)
	ctx := context.Background()

	const rel = "run[1].sh"
	writeTestFile(t, dir, rel, "#!/bin/sh\necho ok\n")

	if err := client.SetFileExecutable(ctx, rel, true); err != nil {
		t.Fatalf("SetFileExecutable(true): %v", err)
	}
	gotExec := runTestJJ(t, runner, dir, "file", "list", "-T", `if(executable, "x", "n") ++ "\n"`, "--", filesetPath(rel))
	if gotExec != "x" {
		t.Fatalf("executable flag after chmod x = %q, want %q", gotExec, "x")
	}

	if err := client.SetFileExecutable(ctx, rel, false); err != nil {
		t.Fatalf("SetFileExecutable(false): %v", err)
	}
	gotNorm := runTestJJ(t, runner, dir, "file", "list", "-T", `if(executable, "x", "n") ++ "\n"`, "--", filesetPath(rel))
	if gotNorm != "n" {
		t.Fatalf("executable flag after chmod n = %q, want %q", gotNorm, "n")
	}
}
