package jj

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui/editor"
)

type scriptedChangeRunner struct {
	mu        sync.Mutex
	active    atomic.Int32
	maxActive atomic.Int32
	handler   func(ctx context.Context, req RunRequest) RunResult
	calls     [][]string
}

func (r *scriptedChangeRunner) Run(ctx context.Context, req RunRequest) RunResult {
	cur := r.active.Add(1)
	for {
		prev := r.maxActive.Load()
		if cur <= prev || r.maxActive.CompareAndSwap(prev, cur) {
			break
		}
	}
	defer r.active.Add(-1)

	r.mu.Lock()
	r.calls = append(r.calls, slices.Clone(req.Args))
	r.mu.Unlock()
	return r.handler(ctx, req)
}

func (r *scriptedChangeRunner) recordedCalls() [][]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([][]string, len(r.calls))
	for i, c := range r.calls {
		out[i] = slices.Clone(c)
	}
	return out
}

func mustParseSinglePatch(t *testing.T, text string) editor.FilePatch {
	t.Helper()
	patches, err := editor.ParsePatch(text)
	if err != nil || len(patches) != 1 {
		t.Fatalf("ParsePatch failed: err=%v count=%d", err, len(patches))
	}
	return patches[0]
}

func TestChangeScopeValidation(t *testing.T) {
	t.Parallel()
	patch := mustParseSinglePatch(t, "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1,2 +1,2 @@ func alpha()\n ctx\n-old\n+new\n")
	validPartial := PartialChange{
		OpID:     "op1",
		CommitID: "c1",
		Path:     "a.go",
		Patch:    patch,
		Selected: []bool{true},
	}

	invalidCases := []struct {
		name  string
		scope ChangeScope
	}{
		{"zero value", ChangeScope{}},
		{"unknown mode", ChangeScope{Mode: ChangeScopeMode(99)}},
		{"all with full paths", ChangeScope{Mode: ChangeScopeAll, FullPaths: []string{"a.go"}}},
		{"all with partial", ChangeScope{Mode: ChangeScopeAll, PartialChanges: []PartialChange{validPartial}}},
		{"empty subset", ChangeScope{Mode: ChangeScopeSubset}},
		{"empty path", ChangeScope{Mode: ChangeScopeSubset, FullPaths: []string{""}}},
		{"dot path", ChangeScope{Mode: ChangeScopeSubset, FullPaths: []string{"."}}},
		{"abs slash path", ChangeScope{Mode: ChangeScopeSubset, FullPaths: []string{"/etc/passwd"}}},
		{"traversal path", ChangeScope{Mode: ChangeScopeSubset, FullPaths: []string{"../secret"}}},
		{"backslash path", ChangeScope{Mode: ChangeScopeSubset, FullPaths: []string{`dir\file.go`}}},
		{"trailing slash", ChangeScope{Mode: ChangeScopeSubset, FullPaths: []string{"dir/"}}},
		{"nul byte", ChangeScope{Mode: ChangeScopeSubset, FullPaths: []string{"a\x00b"}}},
		{"duplicate full path", ChangeScope{Mode: ChangeScopeSubset, FullPaths: []string{"b.go", "b.go"}}},
		{"duplicate partial path", ChangeScope{Mode: ChangeScopeSubset, PartialChanges: []PartialChange{validPartial, validPartial}}},
		{"mutual exclusion violation", ChangeScope{Mode: ChangeScopeSubset, FullPaths: []string{"a.go"}, PartialChanges: []PartialChange{validPartial}}},
		{"partial missing opID", ChangeScope{Mode: ChangeScopeSubset, PartialChanges: []PartialChange{{CommitID: "c1", Path: "a.go", Patch: patch, Selected: []bool{true}}}}},
		{"partial missing commitID", ChangeScope{Mode: ChangeScopeSubset, PartialChanges: []PartialChange{{OpID: "op1", Path: "a.go", Patch: patch, Selected: []bool{true}}}}},
		{"partial empty selection", ChangeScope{Mode: ChangeScopeSubset, PartialChanges: []PartialChange{{OpID: "op1", CommitID: "c1", Path: "a.go", Patch: patch, Selected: []bool{false}}}}},
		{"partial context only", ChangeScope{Mode: ChangeScopeSubset, PartialChanges: []PartialChange{{OpID: "op1", CommitID: "c1", Path: "a.go", Patch: patch, SelectedLines: [][]bool{{true, false, false}}}}}},
		{"partial selected len mismatch", ChangeScope{Mode: ChangeScopeSubset, PartialChanges: []PartialChange{{OpID: "op1", CommitID: "c1", Path: "a.go", Patch: patch, Selected: []bool{true, false}}}}},
		{"partial selectedLines hunk mismatch", ChangeScope{Mode: ChangeScopeSubset, PartialChanges: []PartialChange{{OpID: "op1", CommitID: "c1", Path: "a.go", Patch: patch, SelectedLines: [][]bool{{true, false, true}, {true}}}}}},
		{"partial selectedLines row mismatch", ChangeScope{Mode: ChangeScopeSubset, PartialChanges: []PartialChange{{OpID: "op1", CommitID: "c1", Path: "a.go", Patch: patch, SelectedLines: [][]bool{{true}}}}}},
		{"partial binary patch", ChangeScope{Mode: ChangeScopeSubset, PartialChanges: []PartialChange{{OpID: "op1", CommitID: "c1", Path: "a.go", Patch: editor.FilePatch{OldName: "a.go", NewName: "a.go", Binary: true, Hunks: patch.Hunks}, Selected: []bool{true}}}}},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.scope.Validate(); !errors.Is(err, ErrInvalidScope) {
				t.Fatalf("Validate() = %v, want ErrInvalidScope", err)
			}
		})
	}

	special := "dir with spaces/file[1].txt"
	orig := ChangeScope{
		Mode:           ChangeScopeSubset,
		FullPaths:      []string{special, "b.go"},
		PartialChanges: []PartialChange{clonePartialChangeDeep(validPartial)},
	}
	orig.PartialChanges[0].SelectedLines = [][]bool{{false, false, true}}
	orig.PartialChanges[0].Selected = []bool{false}

	cloned, err := orig.Clone()
	if err != nil {
		t.Fatalf("Clone() unexpected error: %v", err)
	}
	orig.FullPaths[0] = "mutated.go"
	orig.PartialChanges[0].SelectedLines[0][2] = false
	orig.PartialChanges[0].Patch.Hunks[0].Lines[2] = "+MUTATED"
	if cloned.FullPaths[0] != "b.go" || cloned.FullPaths[1] != special {
		t.Fatalf("Clone() full paths mutated or unsorted: %v", cloned.FullPaths)
	}
	if !cloned.PartialChanges[0].SelectedLines[0][2] || cloned.PartialChanges[0].Patch.Hunks[0].Lines[2] != "+new" {
		t.Fatalf("Clone() did not deep-copy partial patch/bitmap: %+v", cloned.PartialChanges[0])
	}
}

func TestTrimPatchPrefixAndBinary(t *testing.T) {
	t.Parallel()
	res := buildDiffPrefixResult("a.txt", RunResult{
		Stdout:          "line1\nline2\npartial-中文\xE4\xB8",
		StdoutTotal:     128,
		StdoutTruncated: true,
	}, 24)
	if !res.Truncated || res.Binary {
		t.Fatalf("unexpected flags: %+v", res)
	}
	if res.Patch != "line1\nline2\n" {
		t.Fatalf("Patch = %q, want %q", res.Patch, "line1\nline2\n")
	}

	noNL := buildDiffPrefixResult("a.txt", RunResult{
		Stdout:          "single-very-long-line",
		StdoutTotal:     100,
		StdoutTruncated: true,
	}, 10)
	if !noNL.Truncated || noNL.Patch != "" {
		t.Fatalf("no-newline prefix = %+v, want empty patch with Truncated=true", noNL)
	}

	bin := buildDiffPrefixResult("img.png", RunResult{
		Stdout:          "diff --git a/img.png b/img.png\nGIT binary patch\nliteral 4\n",
		StdoutTotal:     100,
		StdoutTruncated: true,
	}, 40)
	if !bin.Binary || bin.Patch != "" {
		t.Fatalf("binary prefix = %+v, want Binary=true and empty Patch", bin)
	}
}

func TestChangeCollectorLimitsAndConcurrency(t *testing.T) {
	t.Parallel()

	t.Run("summary truncated fails", func(t *testing.T) {
		r := &scriptedChangeRunner{handler: func(ctx context.Context, req RunRequest) RunResult {
			if slices.Contains(req.Args, "--summary") {
				return RunResult{Stdout: "A a.go\n", StdoutTruncated: true, StdoutTotal: DefaultSummaryMaxBytes + 1}
			}
			return RunResult{}
		}}
		_, err := NewClient(t.TempDir(), r).BuildChangeContext(t.Context(), "op1", "c1", ChangeScope{Mode: ChangeScopeAll}, ChangeContextOptions{})
		if !errors.Is(err, ErrSummaryTruncated) {
			t.Fatalf("got %v, want ErrSummaryTruncated", err)
		}
	})

	t.Run("candidate limit exceeded fails", func(t *testing.T) {
		r := &scriptedChangeRunner{handler: func(ctx context.Context, req RunRequest) RunResult {
			if slices.Contains(req.Args, "--summary") {
				return RunResult{Stdout: "A a.go\nA b.go\nA c.go\n"}
			}
			return RunResult{}
		}}
		cc := NewClient(t.TempDir(), r).NewChangeCollector(ChangeCollectorOptions{MaxCandidateFiles: 2})
		_, err := cc.BuildChangeContext(t.Context(), "op1", "c1", ChangeScope{Mode: ChangeScopeAll}, ChangeContextOptions{})
		if !errors.Is(err, ErrCandidateLimitExceeded) {
			t.Fatalf("got %v, want ErrCandidateLimitExceeded", err)
		}
	})

	t.Run("stat failure degrades without failing context", func(t *testing.T) {
		r := &scriptedChangeRunner{handler: func(ctx context.Context, req RunRequest) RunResult {
			if slices.Contains(req.Args, "--summary") {
				return RunResult{Stdout: "M a.go\n"}
			}
			if slices.Contains(req.Args, "--stat") {
				return RunResult{Stdout: "a.go | 1 +\n", StdoutTruncated: true, StdoutTotal: DefaultStatMaxBytes + 1}
			}
			if slices.Contains(req.Args, "log") && slices.Contains(req.Args, `json(description) ++ "\n"`) {
				return RunResult{Stdout: "\"desc\"\n", StdoutTruncated: true}
			}
			if slices.Contains(req.Args, "log") {
				return RunResult{Err: errors.New("boom")}
			}
			return RunResult{}
		}}
		ctx, err := NewClient(t.TempDir(), r).BuildChangeContext(t.Context(), "op1", "c1", ChangeScope{Mode: ChangeScopeAll}, ChangeContextOptions{
			IncludeExistingDescription: true,
			IncludeRecentSubjects:      true,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if ctx.StatAvailable || len(ctx.Files) != 1 || ctx.Files[0].StatKnown {
			t.Fatalf("expected stat degraded to unknown: %+v", ctx)
		}
		if ctx.ExistingDescription != "" || ctx.ExistingDescriptionOmittedReason != "truncated" {
			t.Fatalf("expected truncated desc omitted: %+v", ctx)
		}
		if len(ctx.RecentSubjects) != 0 || ctx.RecentSubjectsOmittedReason != "error" {
			t.Fatalf("expected failed subjects omitted: %+v", ctx)
		}
	})

	t.Run("scaled diff stat marks approximate", func(t *testing.T) {
		r := &scriptedChangeRunner{handler: func(ctx context.Context, req RunRequest) RunResult {
			if slices.Contains(req.Args, "--summary") {
				return RunResult{Stdout: "M big.go\nM small.go\n"}
			}
			if slices.Contains(req.Args, "--stat") {
				return RunResult{Stdout: "big.go | 100 +++-\nsmall.go | 2 +-\n"}
			}
			return RunResult{}
		}}
		cc := NewClient(t.TempDir(), r).NewChangeCollector(ChangeCollectorOptions{})
		got, err := cc.BuildChangeContext(t.Context(), "op1", "c1", ChangeScope{Mode: ChangeScopeAll}, ChangeContextOptions{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !got.Files[0].StatKnown || !got.Files[0].StatApprox || got.Files[0].Added != 75 || got.Files[0].Deleted != 25 {
			t.Fatalf("big.go stat = %+v, want known approx +75/-25", got.Files[0])
		}
		if !got.Files[1].StatKnown || got.Files[1].StatApprox || got.Files[1].Added != 1 || got.Files[1].Deleted != 1 {
			t.Fatalf("small.go stat = %+v, want known exact +1/-1", got.Files[1])
		}
	})

	t.Run("unparseable stat marks StatAvailable false", func(t *testing.T) {
		r := &scriptedChangeRunner{handler: func(ctx context.Context, req RunRequest) RunResult {
			if slices.Contains(req.Args, "--summary") {
				return RunResult{Stdout: "M a.go\n"}
			}
			if slices.Contains(req.Args, "--stat") {
				return RunResult{Stdout: "unexpected stat format\n"}
			}
			return RunResult{}
		}}
		got, err := NewClient(t.TempDir(), r).BuildChangeContext(t.Context(), "op1", "c1", ChangeScope{Mode: ChangeScopeAll}, ChangeContextOptions{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.StatAvailable || len(got.Files) != 1 || got.Files[0].StatKnown {
			t.Fatalf("expected StatAvailable=false on unparseable stat: %+v", got)
		}
	})

	t.Run("revset metacharacters rejected in snapshot IDs", func(t *testing.T) {
		r := &scriptedChangeRunner{handler: func(ctx context.Context, req RunRequest) RunResult {
			t.Fatal("unexpected subprocess call for invalid snapshot ID")
			return RunResult{}
		}}
		cc := NewClient(t.TempDir(), r).NewChangeCollector(ChangeCollectorOptions{})
		for _, bad := range []string{"abc) | all() | (", "-r", "a~b", "a b", "a:b"} {
			if _, err := cc.BuildChangeContext(t.Context(), "op1", bad, ChangeScope{Mode: ChangeScopeAll}, ChangeContextOptions{}); !errors.Is(err, ErrInvalidScope) {
				t.Fatalf("commitID=%q err=%v, want ErrInvalidScope", bad, err)
			}
			if _, err := cc.BuildChangeContext(t.Context(), bad, "c1", ChangeScope{Mode: ChangeScopeAll}, ChangeContextOptions{}); !errors.Is(err, ErrInvalidScope) {
				t.Fatalf("opID=%q err=%v, want ErrInvalidScope", bad, err)
			}
		}
	})

	t.Run("concurrency cap of 2 and cancel stops queued calls", func(t *testing.T) {
		started := make(chan struct{}, 10)
		release := make(chan struct{})
		r := &scriptedChangeRunner{handler: func(ctx context.Context, req RunRequest) RunResult {
			started <- struct{}{}
			select {
			case <-release:
				return RunResult{Stdout: "diff --git a/a.go b/a.go\n"}
			case <-ctx.Done():
				return RunResult{Err: ctx.Err()}
			}
		}}
		cc := NewClient(t.TempDir(), r).NewChangeCollector(ChangeCollectorOptions{})
		ctx, cancel := context.WithCancel(t.Context())
		var wg sync.WaitGroup
		errs := make([]error, 5)
		for i := range 5 {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				_, errs[idx] = cc.DiffSingleFileGitPrefix(ctx, "op1", "c1", fmt.Sprintf("f%d.go", idx), 1024)
			}(i)
		}
		<-started
		<-started
		time.Sleep(30 * time.Millisecond)
		if got := r.maxActive.Load(); got > 2 {
			t.Fatalf("maxActive = %d, want <= 2", got)
		}
		cancel()
		close(release)
		wg.Wait()
		if got := len(r.recordedCalls()); got != 2 {
			t.Fatalf("expected only 2 launched subprocesses before cancel, got %d", got)
		}
		canceled := 0
		for _, err := range errs {
			if errors.Is(err, context.Canceled) {
				canceled++
			}
		}
		if canceled < 3 {
			t.Fatalf("expected queued calls canceled, errs=%v", errs)
		}
	})

	t.Run("source per-side truncation and total budget hide content", func(t *testing.T) {
		secret := "TOP_SECRET_MARKER_CONTENT_1234567890"
		r := &scriptedChangeRunner{handler: func(ctx context.Context, req RunRequest) RunResult {
			if slices.Contains(req.Args, "log") {
				return RunResult{Stdout: `["parent1"]` + "\n"}
			}
			if slices.Contains(req.Args, "file") && slices.Contains(req.Args, "show") {
				if req.MaxStdoutBytes > 0 && len(secret) >= req.MaxStdoutBytes {
					return RunResult{Stdout: secret[:req.MaxStdoutBytes], StdoutTotal: int64(len(secret)), StdoutTruncated: true}
				}
				return RunResult{Stdout: "0123456789abcdef"}
			}
			return RunResult{}
		}}
		cc := NewClient(t.TempDir(), r).NewChangeCollector(ChangeCollectorOptions{
			SourceFileMaxBytes: 16,
			SourceTotalBytes:   24,
		})
		_, err := cc.ReadDiffFileSide(t.Context(), "op1", "c1", ChangedFile{Path: "big.txt", Status: FileModified}, FileSideNew)
		if !errors.Is(err, ErrSourceTruncated) || strings.Contains(err.Error(), secret[:8]) {
			t.Fatalf("per-file truncation err = %v", err)
		}
		_, err = cc.ReadDiffFileSide(t.Context(), "op1", "c1", ChangedFile{Path: "small.txt", Status: FileModified}, FileSideNew)
		if !errors.Is(err, ErrSourceBudgetExceeded) {
			t.Fatalf("budget exhaustion err = %v, want ErrSourceBudgetExceeded", err)
		}
	})
}

func TestBuildChangeContextAndScopedReads_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := shortTempDir(t, "jjgo-change-ctx-")
	cachedJJBaseRepo(t, dir)
	runner := NewExecRunner("jj")
	client := NewClient(dir, runner)
	ctx := t.Context()

	writeFile := func(rel, content string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mustRun := func(args ...string) {
		t.Helper()
		res := runner.Run(ctx, RunRequest{Dir: dir, Args: args})
		if res.Err != nil {
			t.Fatalf("jj %v failed: %v (%s)", args, res.Err, res.Stderr)
		}
	}

	middle := strings.Repeat("ctx middle line\n", 18)
	specialPath := "dir with spaces/file[1].txt"

	writeFile("a.go", "package p\nfunc alpha() {\n\treturn \"oldA0\"\n}\n"+middle+"func beta() {\n\treturn \"oldA1\"\n}\n")
	writeFile("b.go", "package p\nconst b = \"oldB\"\n")
	writeFile("c.go", "package p\nconst c = \"oldC\"\n")
	mustRun("commit", "-m", "hist-subject-1")
	mustRun("new")
	mustRun("commit", "-m", "")
	mustRun("describe", "-r", "@-", "-m", "hist-subject-2")
	writeFile("empty_marker.txt", "temp\n")
	mustRun("commit", "-m", "   \n  ")

	// Target working commit
	mustRun("describe", "-m", "EXISTING_DESC_MARKER")
	writeFile("a.go", "package p\nfunc alpha() {\n\treturn \"A_HUNK0_MARKER\"\n}\n"+middle+"func beta() {\n\treturn \"A_HUNK1_MARKER\"\n}\n")
	writeFile("b.go", "package p\nconst b = \"B_FULL_MARKER\"\n")
	writeFile("c.go", "package p\nconst c = \"C_UNSEL_MARKER\"\n")
	writeFile(specialPath, "SPECIAL_PATH_MARKER\nline2\n")
	writeFile("bin.dat", "\x00\x01\x02\x03\x04\x05binary")

	opID, err := client.CurrentOpID(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	revs, err := client.LogLite(ctx, opID, "@", 1)
	if err != nil || len(revs) != 1 {
		t.Fatalf("LogLite(@): %v, %+v", err, revs)
	}
	commitID := revs[0].CommitID

	// Write external disk modification AFTER capturing opID; read-only APIs must NOT snapshot it.
	writeFile("untracked_after_op.txt", "DISK_ONLY_MARKER\n")

	// 1. All scope
	allCtx, err := client.BuildChangeContext(ctx, opID, commitID, ChangeScope{Mode: ChangeScopeAll}, ChangeContextOptions{
		IncludeExistingDescription: true,
		IncludeRecentSubjects:      true,
	})
	if err != nil {
		t.Fatalf("BuildChangeContext(All): %v", err)
	}
	var gotPaths []string
	for _, sf := range allCtx.Files {
		gotPaths = append(gotPaths, sf.File.Path)
		if sf.File.Path == "untracked_after_op.txt" {
			t.Fatal("BuildChangeContext snapshotted external disk edits")
		}
	}
	if !slices.Equal(gotPaths, []string{"a.go", "b.go", "bin.dat", "c.go", specialPath}) {
		t.Fatalf("All scope paths = %v", gotPaths)
	}
	if allCtx.ExistingDescription != "EXISTING_DESC_MARKER" {
		t.Fatalf("ExistingDescription = %q", allCtx.ExistingDescription)
	}
	if !slices.Contains(allCtx.RecentSubjects, "hist-subject-1") || !slices.Contains(allCtx.RecentSubjects, "hist-subject-2") {
		t.Fatalf("RecentSubjects missing expected entries: %v", allCtx.RecentSubjects)
	}
	if slices.Contains(allCtx.RecentSubjects, "EXISTING_DESC_MARKER") {
		t.Fatalf("RecentSubjects leaked target commit description: %v", allCtx.RecentSubjects)
	}

	// 2. Partial + mixed Subset scope
	rawADiff, err := client.DiffSingleFileGit(ctx, opID, commitID, "a.go", 0)
	if err != nil {
		t.Fatal(err)
	}
	aPatch := mustParseSinglePatch(t, rawADiff.Patch)
	if len(aPatch.Hunks) != 2 {
		t.Fatalf("expected 2 hunks in a.go, got %d (%s)", len(aPatch.Hunks), rawADiff.Patch)
	}
	// Select ONLY the '+' line of hunk 0
	selectedLines := make([][]bool, len(aPatch.Hunks))
	for i, h := range aPatch.Hunks {
		selectedLines[i] = make([]bool, len(h.Lines))
		if i == 0 {
			for j, ln := range h.Lines {
				if strings.HasPrefix(ln, "+") {
					selectedLines[i][j] = true
				}
			}
		}
	}
	partialA := PartialChange{
		OpID:          opID,
		CommitID:      commitID,
		Path:          "a.go",
		Patch:         aPatch,
		SelectedLines: selectedLines,
	}

	mixedCtx, err := client.BuildChangeContext(ctx, opID, commitID, ChangeScope{
		Mode:           ChangeScopeSubset,
		FullPaths:      []string{"b.go", specialPath},
		PartialChanges: []PartialChange{partialA},
	}, ChangeContextOptions{
		IncludeExistingDescription: true,
		IncludeRecentSubjects:      true,
	})
	if err != nil {
		t.Fatalf("BuildChangeContext(Subset): %v", err)
	}
	if mixedCtx.ExistingDescription != "" || mixedCtx.ExistingDescriptionOmittedReason != "subset" {
		t.Fatalf("Subset should omit existing description: %q (%q)", mixedCtx.ExistingDescription, mixedCtx.ExistingDescriptionOmittedReason)
	}
	if len(mixedCtx.Files) != 3 || mixedCtx.Files[0].File.Path != "a.go" || mixedCtx.Files[1].File.Path != "b.go" || mixedCtx.Files[2].File.Path != specialPath {
		t.Fatalf("mixed scope files = %+v", mixedCtx.Files)
	}
	if !mixedCtx.Files[0].Partial || !mixedCtx.Files[0].StatKnown || mixedCtx.Files[0].StatApprox || mixedCtx.Files[0].Added != 1 || mixedCtx.Files[0].Deleted != 0 {
		t.Fatalf("partial file stat = %+v, want exact +1/-0", mixedCtx.Files[0])
	}

	// BuildSelectedPartialPatch: only selected '+' line, no section header, no context, no hunk 1
	scoped, err := client.BuildSelectedPartialPatch(ctx, opID, commitID, partialA, 64<<10)
	if err != nil {
		t.Fatalf("BuildSelectedPartialPatch: %v", err)
	}
	if !strings.Contains(scoped.Patch, "A_HUNK0_MARKER") || strings.Contains(scoped.Patch, "A_HUNK1_MARKER") ||
		strings.Contains(scoped.Patch, "oldA0") || strings.Contains(scoped.Patch, "func alpha") || strings.Contains(scoped.Patch, "ctx middle") {
		t.Fatalf("unexpected scoped partial patch:\n%s", scoped.Patch)
	}
	if scoped.Added != 1 || scoped.Deleted != 0 {
		t.Fatalf("scoped counts = +%d/-%d, want +1/-0", scoped.Added, scoped.Deleted)
	}

	// Whole hunk selection strips Section header and context lines too
	wholeHunkA := PartialChange{OpID: opID, CommitID: commitID, Path: "a.go", Patch: aPatch, Selected: []bool{true, false}}
	scopedHunk, err := client.BuildSelectedPartialPatch(ctx, opID, commitID, wholeHunkA, 64<<10)
	if err != nil {
		t.Fatalf("BuildSelectedPartialPatch(whole hunk): %v", err)
	}
	if strings.Contains(scopedHunk.Patch, "func alpha") || strings.Contains(scopedHunk.Patch, "ctx middle") || strings.Contains(scopedHunk.Patch, "A_HUNK1_MARKER") {
		t.Fatalf("whole hunk patch leaked header/context/unselected:\n%s", scopedHunk.Patch)
	}
	if scopedHunk.Added != 1 || scopedHunk.Deleted != 1 {
		t.Fatalf("whole hunk counts = +%d/-%d, want +1/-1", scopedHunk.Added, scopedHunk.Deleted)
	}

	// Truncated raw patch MUST fail rather than falling back to full file
	if _, err := client.BuildSelectedPartialPatch(ctx, opID, commitID, partialA, 32); !errors.Is(err, ErrPatchTruncated) {
		t.Fatalf("expected ErrPatchTruncated, got %v", err)
	}
	// Mismatched patch MUST fail
	badPatch := aPatch
	badPatch.Hunks = slices.Clone(aPatch.Hunks)
	badPatch.Hunks[0].Lines = slices.Clone(aPatch.Hunks[0].Lines)
	badPatch.Hunks[0].Lines[0] = "tampered"
	if _, err := client.BuildSelectedPartialPatch(ctx, opID, commitID, PartialChange{OpID: opID, CommitID: commitID, Path: "a.go", Patch: badPatch, Selected: []bool{true, false}}, 64<<10); !errors.Is(err, ErrPatchMismatch) {
		t.Fatalf("expected ErrPatchMismatch, got %v", err)
	}

	// Stale subset path or ID
	if _, err := client.BuildChangeContext(ctx, opID, commitID, ChangeScope{Mode: ChangeScopeSubset, FullPaths: []string{"missing.go"}}, ChangeContextOptions{}); !errors.Is(err, ErrSelectionStale) {
		t.Fatalf("missing path err = %v, want ErrSelectionStale", err)
	}
	wrongID := partialA
	wrongID.CommitID = "deadbeef"
	if _, err := client.BuildChangeContext(ctx, opID, commitID, ChangeScope{Mode: ChangeScopeSubset, PartialChanges: []PartialChange{wrongID}}, ChangeContextOptions{}); !errors.Is(err, ErrSelectionStale) {
		t.Fatalf("wrong commitID err = %v, want ErrSelectionStale", err)
	}

	// DiffSingleFileGitPrefix preserves complete prefix lines while DiffSingleFileGit clears Patch
	pref, err := client.DiffSingleFileGitPrefix(ctx, opID, commitID, "a.go", 120)
	if err != nil {
		t.Fatal(err)
	}
	if !pref.Truncated || pref.Patch == "" || !strings.HasSuffix(pref.Patch, "\n") || len(pref.Patch) > 120 {
		t.Fatalf("DiffSingleFileGitPrefix = %+v", pref)
	}
	fullTrunc, err := client.DiffSingleFileGit(ctx, opID, commitID, "a.go", 120)
	if err != nil {
		t.Fatal(err)
	}
	if !fullTrunc.Truncated || fullTrunc.Patch != "" {
		t.Fatalf("DiffSingleFileGit truncation behavior changed: %+v", fullTrunc)
	}
	binPref, err := client.DiffSingleFileGitPrefix(ctx, opID, commitID, "bin.dat", 64<<10)
	if err != nil {
		t.Fatal(err)
	}
	if !binPref.Binary || binPref.Patch != "" {
		t.Fatalf("binary prefix = %+v", binPref)
	}

	// Empty commit succeeds with 0 files
	mustRun("new")
	emptyOp, err := client.CurrentOpID(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	emptyRevs, err := client.LogLite(ctx, emptyOp, "@", 1)
	if err != nil || len(emptyRevs) != 1 {
		t.Fatal(err)
	}
	emptyCtx, err := client.BuildChangeContext(ctx, emptyOp, emptyRevs[0].CommitID, ChangeScope{Mode: ChangeScopeAll}, ChangeContextOptions{})
	if err != nil || len(emptyCtx.Files) != 0 {
		t.Fatalf("empty commit ctx = %+v, err=%v", emptyCtx, err)
	}
}

func TestReadDiffFileSideAndMergeBaseline_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := shortTempDir(t, "jjgo-source-sides-")
	cachedJJBaseRepo(t, dir)
	runner := NewExecRunner("jj")
	client := NewClient(dir, runner)
	ctx := t.Context()

	writeFile := func(rel, content string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mustRun := func(args ...string) {
		t.Helper()
		res := runner.Run(ctx, RunRequest{Dir: dir, Args: args})
		if res.Err != nil {
			t.Fatalf("jj %v failed: %v (%s)", args, res.Err, res.Stderr)
		}
	}

	writeFile("mod.txt", "old-mod\n")
	writeFile("del.txt", "old-del\n")
	writeFile("old_name.txt", "old-renamed\n")
	writeFile("merge.txt", "line1\nline2\nline3\n")
	mustRun("commit", "-m", "base")
	baseOp, err := client.CurrentOpID(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	baseRevs, err := client.LogLite(ctx, baseOp, "@-", 1)
	if err != nil {
		t.Fatal(err)
	}
	baseID := baseRevs[0].CommitID

	// Single-parent commit with M, A, D, R
	writeFile("mod.txt", "new-mod\n")
	writeFile("add.txt", "new-add\n")
	if err := os.Remove(filepath.Join(dir, "del.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, "old_name.txt"), filepath.Join(dir, "new_name.txt")); err != nil {
		t.Fatal(err)
	}
	writeFile("new_name.txt", "new-renamed\n")
	writeFile("merge.txt", "line1-left\nline2\nline3\n")
	mustRun("commit", "-m", "left")
	leftOp, err := client.CurrentOpID(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	leftRevs, err := client.LogLite(ctx, leftOp, "@-", 1)
	if err != nil {
		t.Fatal(err)
	}
	leftID := leftRevs[0].CommitID

	cc := client.NewChangeCollector(ChangeCollectorOptions{})
	oldMod, err := cc.ReadDiffFileSide(ctx, leftOp, leftID, ChangedFile{Path: "mod.txt", Status: FileModified}, FileSideOld)
	if err != nil || string(oldMod.Data) != "old-mod\n" {
		t.Fatalf("old mod = %q (err=%v)", oldMod.Data, err)
	}
	newMod, err := cc.ReadDiffFileSide(ctx, leftOp, leftID, ChangedFile{Path: "mod.txt", Status: FileModified}, FileSideNew)
	if err != nil || string(newMod.Data) != "new-mod\n" {
		t.Fatalf("new mod = %q (err=%v)", newMod.Data, err)
	}
	oldAdd, err := cc.ReadDiffFileSide(ctx, leftOp, leftID, ChangedFile{Path: "add.txt", Status: FileAdded}, FileSideOld)
	if err != nil || !oldAdd.Missing {
		t.Fatalf("old add = %+v (err=%v), want Missing", oldAdd, err)
	}
	newAdd, err := cc.ReadDiffFileSide(ctx, leftOp, leftID, ChangedFile{Path: "add.txt", Status: FileAdded}, FileSideNew)
	if err != nil || string(newAdd.Data) != "new-add\n" {
		t.Fatalf("new add = %q (err=%v)", newAdd.Data, err)
	}
	oldDel, err := cc.ReadDiffFileSide(ctx, leftOp, leftID, ChangedFile{Path: "del.txt", Status: FileDeleted}, FileSideOld)
	if err != nil || string(oldDel.Data) != "old-del\n" {
		t.Fatalf("old del = %q (err=%v)", oldDel.Data, err)
	}
	newDel, err := cc.ReadDiffFileSide(ctx, leftOp, leftID, ChangedFile{Path: "del.txt", Status: FileDeleted}, FileSideNew)
	if err != nil || !newDel.Missing {
		t.Fatalf("new del = %+v (err=%v), want Missing", newDel, err)
	}
	oldRen, err := cc.ReadDiffFileSide(ctx, leftOp, leftID, ChangedFile{Path: "new_name.txt", OldPath: "old_name.txt", Status: FileRenamed}, FileSideOld)
	if err != nil || string(oldRen.Data) != "old-renamed\n" {
		t.Fatalf("old rename = %q (err=%v)", oldRen.Data, err)
	}
	newRen, err := cc.ReadDiffFileSide(ctx, leftOp, leftID, ChangedFile{Path: "new_name.txt", OldPath: "old_name.txt", Status: FileRenamed}, FileSideNew)
	if err != nil || string(newRen.Data) != "new-renamed\n" {
		t.Fatalf("new rename = %q (err=%v)", newRen.Data, err)
	}
	if _, err := cc.ReadDiffFileSide(ctx, leftOp, leftID, ChangedFile{Path: "new_name.txt", Status: FileRenamed}, FileSideOld); !errors.Is(err, ErrInvalidScope) {
		t.Fatalf("rename without old path err = %v, want ErrInvalidScope", err)
	}

	// Merge commit: old side baseline is ambiguous and MUST return ErrBaselineAmbiguous
	mustRun("new", baseID)
	writeFile("merge.txt", "line1\nline2\nline3-right\n")
	mustRun("commit", "-m", "right")
	rightOp, err := client.CurrentOpID(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	rightRevs, err := client.LogLite(ctx, rightOp, "@-", 1)
	if err != nil {
		t.Fatal(err)
	}
	rightID := rightRevs[0].CommitID

	mustRun("new", leftID, rightID, "-m", "merge")
	writeFile("merge.txt", "line1-left\nline2-merge\nline3-right\n")
	writeFile("merge_added.txt", "added-in-merge\n")
	mergeOp, err := client.CurrentOpID(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	mergeRevs, err := client.LogLite(ctx, mergeOp, "@", 1)
	if err != nil {
		t.Fatal(err)
	}
	mergeID := mergeRevs[0].CommitID

	pInfo, err := cc.InspectCommitParents(ctx, mergeOp, mergeID)
	if err != nil || !pInfo.BaselineAmbiguous || len(pInfo.Parents) != 2 {
		t.Fatalf("InspectCommitParents(merge) = %+v (err=%v)", pInfo, err)
	}
	if _, err := cc.ReadDiffFileSide(ctx, mergeOp, mergeID, ChangedFile{Path: "merge.txt", Status: FileModified}, FileSideOld); !errors.Is(err, ErrBaselineAmbiguous) {
		t.Fatalf("merge old side err = %v, want ErrBaselineAmbiguous", err)
	}
	mergeAddedNew, err := cc.ReadDiffFileSide(ctx, mergeOp, mergeID, ChangedFile{Path: "merge_added.txt", Status: FileAdded}, FileSideNew)
	if err != nil || string(mergeAddedNew.Data) != "added-in-merge\n" {
		t.Fatalf("merge added new side = %q (err=%v)", mergeAddedNew.Data, err)
	}
}
