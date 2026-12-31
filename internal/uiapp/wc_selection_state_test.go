package uiapp

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/workspace"
)

type fakeCommitRunner struct {
	handler func(ctx context.Context, req jj.RunRequest) jj.RunResult
}

func (f fakeCommitRunner) Run(ctx context.Context, req jj.RunRequest) jj.RunResult {
	return f.handler(ctx, req)
}

func testPatch(t *testing.T, path string) editor.FilePatch {
	t.Helper()
	patches, err := editor.ParsePatch(
		"diff --git a/" + path + " b/" + path + "\n" +
			"--- a/" + path + "\n" +
			"+++ b/" + path + "\n" +
			"@@ -1 +1 @@\n" +
			"-old\n" +
			"+new\n",
	)
	if err != nil || len(patches) != 1 {
		t.Fatalf("ParsePatch(%s): err=%v", path, err)
	}
	return patches[0]
}

func testWCProject(t *testing.T, opID, commitID string, files []string) (*App, *ProjectUIState) {
	t.Helper()
	app, _ := newTestModel(t, i18n.LocaleEn)
	runner := fakeCommitRunner{handler: func(context.Context, jj.RunRequest) jj.RunResult { return jj.RunResult{} }}
	proj := &workspace.Project{ID: "wc-sel", Client: jj.NewClient(t.TempDir(), runner)}
	p := newProjectUIState(proj, nil, editor.DiffSplit, ViewWorkingCopy, "")
	p.OpID = opID
	p.WorkingCopy = &jj.Revision{CommitID: commitID, ChangeID: "chg1", Parents: []string{"p0"}}
	p.WCFiles = make([]jj.ChangedFile, len(files))
	for i, f := range files {
		p.WCFiles[i] = jj.ChangedFile{Path: f, Status: jj.FileModified}
	}
	p.WCFileTreeData = buildFileTree(p.WCFiles)
	p.syncWCCheckboxes(p.WCFiles)
	app.projects[p.ID] = p
	return app, p
}

func makeSnapshot(opID, commitID string, files []string) workspace.Snapshot {
	wcFiles := make([]jj.ChangedFile, len(files))
	for i, f := range files {
		wcFiles[i] = jj.ChangedFile{Path: f, Status: jj.FileModified}
	}
	return workspace.Snapshot{
		OpID:        opID,
		WorkingCopy: &jj.Revision{CommitID: commitID, ChangeID: "chg1", Parents: []string{"p0"}},
		WCFiles:     wcFiles,
	}
}

func TestWCSelectionInitialAndExplicitTransitions(t *testing.T) {
	app, p := testWCProject(t, "op1", "c1", []string{"a.go", "b.go"})
	if p.WCSelectionMode != WCSelectionAll || p.WCSelectionVersion != 0 {
		t.Fatalf("initial = (%v, %d), want (All, 0)", p.WCSelectionMode, p.WCSelectionVersion)
	}
	scope, mode, err := app.wcAISelectionScope(p)
	if err != nil || mode != WCSelectionAll || scope.Mode != jj.ChangeScopeAll {
		t.Fatalf("initial scope = (%+v, %v, %v)", scope, mode, err)
	}

	// No-op uncheck must not bump version.
	app.setWCFileChecked(p, "a.go", false)
	if p.WCSelectionVersion != 0 {
		t.Fatalf("no-op uncheck bumped version to %d", p.WCSelectionVersion)
	}

	// Check one file -> Subset, version 1.
	app.setWCFileChecked(p, "a.go", true)
	if p.WCSelectionMode != WCSelectionSubset || p.WCSelectionVersion != 1 {
		t.Fatalf("after check a.go = (%v, %d)", p.WCSelectionMode, p.WCSelectionVersion)
	}

	// Check all remaining files full -> All, version 2.
	app.setWCFileChecked(p, "b.go", true)
	if p.WCSelectionMode != WCSelectionAll || p.WCSelectionVersion != 2 {
		t.Fatalf("after checking all full = (%v, %d)", p.WCSelectionMode, p.WCSelectionVersion)
	}

	// Partial selection on one file while other is full -> Subset even when all files touched.
	patch := testPatch(t, "a.go")
	app.rememberPartialChange(p, jj.PartialChange{
		OpID: "op1", CommitID: "c1", Path: "a.go", Patch: patch,
		SelectedLines: [][]bool{{false, true}},
	})
	if p.WCSelectionMode != WCSelectionSubset || p.WCSelectionVersion != 3 {
		t.Fatalf("all touched with partial = (%v, %d)", p.WCSelectionMode, p.WCSelectionVersion)
	}
	// Verify deep clone from wcAISelectionScope.
	subScope, subMode, err := app.wcAISelectionScope(p)
	if err != nil || subMode != WCSelectionSubset || !slices.Equal(subScope.FullPaths, []string{"b.go"}) || len(subScope.PartialChanges) != 1 {
		t.Fatalf("subset scope = (%+v, %v, %v)", subScope, subMode, err)
	}
	subScope.PartialChanges[0].SelectedLines[0][1] = false
	saved, ok := app.wcPartialChange(p, "a.go")
	if !ok || !saved.SelectedLines[0][1] {
		t.Fatal("mutating returned scope mutated app partial selection")
	}

	// Explicit uncheck of last selected items returns to All.
	app.setWCFileChecked(p, "b.go", false)
	if p.WCSelectionMode != WCSelectionSubset {
		t.Fatalf("expected still Subset with partial a.go, got %v", p.WCSelectionMode)
	}
	app.rememberPartialChange(p, jj.PartialChange{
		OpID: "op1", CommitID: "c1", Path: "a.go", Patch: patch,
		SelectedLines: [][]bool{{false, false}},
	})
	if p.WCSelectionMode != WCSelectionAll {
		t.Fatalf("explicitly removing last partial should return to All, got %v", p.WCSelectionMode)
	}

	// Explicit setAllWCChecked(false) from Subset returns to All.
	app.setWCFileChecked(p, "a.go", true)
	app.setAllWCChecked(p, false)
	if p.WCSelectionMode != WCSelectionAll {
		t.Fatalf("setAllWCChecked(false) from Subset = %v, want All", p.WCSelectionMode)
	}
}

func TestWCSelectionInvalidationAcrossOpAndDeletion(t *testing.T) {
	app, p := testWCProject(t, "op1", "c1", []string{"a.go", "b.go"})
	patchA := testPatch(t, "a.go")

	// An operation-only update retains the exact commit's selection.
	app.rememberPartialChange(p, jj.PartialChange{
		OpID: "op1", CommitID: "c1", Path: "a.go", Patch: patchA,
		SelectedLines: [][]bool{{false, true}},
	})
	p.applySnapshot(makeSnapshot("op2", "c1", []string{"a.go", "b.go"}), app)
	scope, mode, err := app.wcAISelectionScope(p)
	if err != nil || mode != WCSelectionSubset || len(scope.PartialChanges) != 1 || scope.PartialChanges[0].OpID != "op2" || !scope.PartialChanges[0].SelectedLines[0][1] {
		t.Fatalf("operation-only refresh lost selection: %v, %v", mode, err)
	}
	p.applySnapshot(makeSnapshot("op3", "c2", []string{"a.go", "b.go"}), app)
	if p.WCSelectionMode != WCSelectionInvalidated {
		t.Fatalf("commit change with active WC partial = %v, want Invalidated", p.WCSelectionMode)
	}
	if _, _, err := app.wcAISelectionScope(p); !errors.Is(err, jj.ErrSelectionStale) {
		t.Fatalf("wcAISelectionScope on Invalidated = %v, want ErrSelectionStale", err)
	}
	// Subsequent empty refresh and setAllWCChecked(false) must NOT clear Invalidated.
	p.applySnapshot(makeSnapshot("op3", "c2", nil), app)
	app.setAllWCChecked(p, false)
	if p.WCSelectionMode != WCSelectionInvalidated {
		t.Fatalf("Invalidated cleared automatically: %v", p.WCSelectionMode)
	}
	// Explicit resetWCSelectionToAll clears Invalidated.
	app.resetWCSelectionToAll(p)
	if p.WCSelectionMode != WCSelectionAll {
		t.Fatalf("resetWCSelectionToAll = %v, want All", p.WCSelectionMode)
	}

	// Non-WC historical partial selection cleared on opID change must NOT invalidate WC!
	p.applySnapshot(makeSnapshot("op4", "c4", []string{"a.go", "b.go"}), app)
	app.setWCFileChecked(p, "a.go", true)
	app.rememberPartialChange(p, jj.PartialChange{
		OpID: "op4", CommitID: "hist-commit", Path: "a.go", Patch: patchA,
		Selected: []bool{true},
	})
	vBefore := p.WCSelectionVersion
	p.applySnapshot(makeSnapshot("op5", "c4", []string{"a.go", "b.go"}), app)
	if p.WCSelectionMode != WCSelectionSubset || p.WCSelectionVersion != vBefore {
		t.Fatalf("bookmark-only refresh + historical partial invalidated WC: mode=%v ver=%d->%d", p.WCSelectionMode, vBefore, p.WCSelectionVersion)
	}

	// Deleting one checked file (even when all files were checked) invalidates!
	app.setWCFileChecked(p, "b.go", true)
	if p.WCSelectionMode != WCSelectionAll {
		t.Fatalf("expected All when both files checked, got %v", p.WCSelectionMode)
	}
	p.applySnapshot(makeSnapshot("op5", "c4", []string{"a.go"}), app)
	if p.WCSelectionMode != WCSelectionInvalidated {
		t.Fatalf("deleting checked file b.go = %v, want Invalidated", p.WCSelectionMode)
	}
	// Re-selecting a valid file clears Invalidated.
	app.setWCFileChecked(p, "a.go", true)
	if p.WCSelectionMode != WCSelectionAll {
		t.Fatalf("explicitly checking remaining file a.go = %v, want All", p.WCSelectionMode)
	}

	// Direct syncWCCheckboxes deleting a checked path invalidates.
	p.WCFiles = []jj.ChangedFile{{Path: "a.go"}, {Path: "b.go"}}
	app.setWCFileChecked(p, "b.go", true)
	p.syncWCCheckboxes([]jj.ChangedFile{{Path: "a.go"}})
	if p.WCSelectionMode != WCSelectionInvalidated {
		t.Fatalf("syncWCCheckboxes deleting checked b.go = %v, want Invalidated", p.WCSelectionMode)
	}
}

func TestWCSelectionCoverageRecalculatedOnRefresh(t *testing.T) {
	// Explicit full selection of all current files becomes Subset when a new unchecked file arrives.
	app, p := testWCProject(t, "op1", "c1", []string{"a.go", "b.go"})
	app.setAllWCChecked(p, true)
	if p.WCSelectionMode != WCSelectionAll {
		t.Fatalf("all checked = %v, want All", p.WCSelectionMode)
	}
	vBefore := p.WCSelectionVersion
	p.applySnapshot(makeSnapshot("op1", "c1", []string{"a.go", "b.go", "c.go"}), app)
	if p.WCSelectionMode != WCSelectionSubset || p.WCSelectionVersion != vBefore+1 {
		t.Fatalf("after adding c.go = (%v, %d), want (Subset, %d)", p.WCSelectionMode, p.WCSelectionVersion, vBefore+1)
	}
	scope, mode, err := app.wcAISelectionScope(p)
	if err != nil || mode != WCSelectionSubset || !slices.Equal(scope.FullPaths, []string{"a.go", "b.go"}) {
		t.Fatalf("scope after adding c.go = (%+v, %v, %v)", scope, mode, err)
	}

	// Explicit zero-check stays All when a new file arrives.
	app.setAllWCChecked(p, false)
	if p.WCSelectionMode != WCSelectionAll {
		t.Fatalf("zero-check = %v, want All", p.WCSelectionMode)
	}
	vZero := p.WCSelectionVersion
	p.applySnapshot(makeSnapshot("op1", "c1", []string{"a.go", "b.go", "c.go", "d.go"}), app)
	if p.WCSelectionMode != WCSelectionAll || p.WCSelectionVersion != vZero {
		t.Fatalf("zero-check after adding d.go = (%v, %d), want (All, %d)", p.WCSelectionMode, p.WCSelectionVersion, vZero)
	}

	// Removing an unchecked file so the remaining checked files cover 100% recalculates to All.
	app.setWCFileChecked(p, "a.go", true)
	if p.WCSelectionMode != WCSelectionSubset {
		t.Fatalf("checked a.go only = %v, want Subset", p.WCSelectionMode)
	}
	p.applySnapshot(makeSnapshot("op1", "c1", []string{"a.go"}), app)
	if p.WCSelectionMode != WCSelectionAll {
		t.Fatalf("after unchecked files removed = %v, want All", p.WCSelectionMode)
	}
}

func TestWCSelectionRebindAndPatchVerification(t *testing.T) {
	app, p := testWCProject(t, "op1", "c1", []string{"a.go", "b.go"})
	patchA := testPatch(t, "a.go")
	app.rememberPartialChange(p, jj.PartialChange{
		OpID: "op1", CommitID: "c1", Path: "a.go", Patch: patchA,
		SelectedLines: [][]bool{{false, true}},
	})
	// Rebind across changed commit WITHOUT patch verification marks unverified and wcAISelectionScope invalidates.
	app.rebindPartialSelectionsFrom(p, "op1", "c1", "op2", "c2", p.WCFiles, true, nil)
	p.OpID = "op2"
	p.WorkingCopy = &jj.Revision{CommitID: "c2", ChangeID: "chg1", Parents: []string{"p0"}}
	if _, _, err := app.wcAISelectionScope(p); !errors.Is(err, jj.ErrSelectionStale) || p.WCSelectionMode != WCSelectionInvalidated {
		t.Fatalf("unverified rebound partial should invalidate: mode=%v err=%v", p.WCSelectionMode, err)
	}

	// Rebind WITH matching patch verification clears unverified.
	app, p = testWCProject(t, "op1", "c1", []string{"a.go", "b.go"})
	app.rememberPartialChange(p, jj.PartialChange{
		OpID: "op1", CommitID: "c1", Path: "a.go", Patch: patchA,
		SelectedLines: [][]bool{{false, true}},
	})
	app.rebindPartialSelectionsFrom(p, "op1", "c1", "op2", "c2", p.WCFiles, true, map[string]editor.FilePatch{"a.go": patchA})
	p.OpID = "op2"
	p.WorkingCopy = &jj.Revision{CommitID: "c2", ChangeID: "chg1", Parents: []string{"p0"}}
	if _, mode, err := app.wcAISelectionScope(p); err != nil || mode != WCSelectionSubset {
		t.Fatalf("verified rebound partial failed: mode=%v err=%v", mode, err)
	}

	// verifyWCPartialPatch mismatch invalidates.
	badPatch := testPatch(t, "a.go")
	badPatch.Hunks[0].Lines[1] = "+different"
	if app.verifyWCPartialPatch(p, "a.go", badPatch) || p.WCSelectionMode != WCSelectionInvalidated {
		t.Fatalf("mismatched patch verify should invalidate, mode=%v", p.WCSelectionMode)
	}

	// Pruning a missing WC file during rebind invalidates.
	app, p = testWCProject(t, "op1", "c1", []string{"a.go", "b.go"})
	app.rememberPartialChange(p, jj.PartialChange{
		OpID: "op1", CommitID: "c1", Path: "a.go", Patch: patchA,
		SelectedLines: [][]bool{{false, true}},
	})
	app.rebindPartialSelectionsFrom(p, "op1", "c1", "op2", "c2", []jj.ChangedFile{{Path: "b.go"}}, true, nil)
	if p.WCSelectionMode != WCSelectionInvalidated {
		t.Fatalf("pruning missing WC partial = %v, want Invalidated", p.WCSelectionMode)
	}
}

func TestExecCommitSelectionLifecycle(t *testing.T) {
	t.Run("full commit resets selection to All", func(t *testing.T) {
		app, q := newTestModel(t, i18n.LocaleEn)
		runner := fakeCommitRunner{handler: func(ctx context.Context, req jj.RunRequest) jj.RunResult {
			return jj.RunResult{}
		}}
		proj := &workspace.Project{ID: "commit-full", Client: jj.NewClient(t.TempDir(), runner)}
		p := newProjectUIState(proj, nil, editor.DiffSplit, ViewWorkingCopy, "")
		p.OpID = "op1"
		p.WorkingCopy = &jj.Revision{CommitID: "c1", Parents: []string{"p0"}}
		p.WCFiles = []jj.ChangedFile{{Path: "a.go"}, {Path: "b.go"}}
		p.syncWCCheckboxes(p.WCFiles)
		app.projects[p.ID] = p
		app.setWCFileChecked(p, "a.go", true)

		app.execCommit(p, "feat: a only")
		app.WaitIdle()
		drainUIQueue(q)
		if p.WCSelectionMode != WCSelectionAll {
			t.Fatalf("after full commit success = %v, want All", p.WCSelectionMode)
		}
	})

	t.Run("mixed commit split ok squash fail invalidates remaining scope", func(t *testing.T) {
		app, q := newTestModel(t, i18n.LocaleEn)
		opHex := strings.Repeat("a", 128)
		commitHex := strings.Repeat("b", 40)
		patchA := testPatch(t, "a.go")
		runner := fakeCommitRunner{handler: func(ctx context.Context, req jj.RunRequest) jj.RunResult {
			if slices.Contains(req.Args, "squash") {
				return jj.RunResult{Err: errors.New("squash failed"), ExitCode: 1, Stderr: "squash failed"}
			}
			if slices.Contains(req.Args, "op") && slices.Contains(req.Args, "log") {
				return jj.RunResult{Stdout: opHex + "\n"}
			}
			if slices.Contains(req.Args, "log") {
				return jj.RunResult{Stdout: `{"commit_id":"` + commitHex + `","current_working_copy":true}` + "\n"}
			}
			if slices.Contains(req.Args, "--types") {
				return jj.RunResult{Stdout: "FF a.go\n"}
			}
			return jj.RunResult{}
		}}
		proj := &workspace.Project{ID: "commit-mixed", Client: jj.NewClient(t.TempDir(), runner)}
		p := newProjectUIState(proj, nil, editor.DiffSplit, ViewWorkingCopy, "")
		p.OpID = opHex
		p.WorkingCopy = &jj.Revision{CommitID: commitHex, Parents: []string{"p0"}}
		p.WCFiles = []jj.ChangedFile{{Path: "a.go"}, {Path: "b.go"}}
		p.syncWCCheckboxes(p.WCFiles)
		app.projects[p.ID] = p
		app.rememberPartialChange(p, jj.PartialChange{
			OpID: opHex, CommitID: commitHex, Path: "a.go", Patch: patchA,
			SelectedLines: [][]bool{{false, true}},
		})
		app.setWCFileChecked(p, "b.go", true)

		app.execCommit(p, "feat: mixed")
		app.WaitIdle()
		drainUIQueue(q)
		if p.WCSelectionMode != WCSelectionInvalidated {
			t.Fatalf("after split ok + squash fail = %v, want Invalidated", p.WCSelectionMode)
		}
		if len(app.partialSelections[p.ID]) != 0 {
			t.Fatalf("expected consumed partial selections cleared, got %+v", app.partialSelections[p.ID])
		}
	})
}

func drainUIQueue(q *uiQueue) {
	for {
		q.mu.Lock()
		if len(q.pending) == 0 {
			q.mu.Unlock()
			return
		}
		batch := q.pending
		q.pending = nil
		q.mu.Unlock()
		for _, fn := range batch {
			fn()
		}
	}
}

func TestWCSelectionDivergenceCaught(t *testing.T) {
	app, p := testWCProject(t, "op1", "c1", []string{"a.go", "b.go"})
	// Simulate direct checkbox mutation bypassing setWCFileChecked while mode is still All.
	*p.wcCheckPtr("a.go") = true
	if _, _, err := app.wcAISelectionScope(p); !errors.Is(err, jj.ErrSelectionStale) || p.WCSelectionMode != WCSelectionInvalidated {
		t.Fatalf("diverged All should invalidate: mode=%v err=%v", p.WCSelectionMode, err)
	}
}
