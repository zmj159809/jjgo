package uiapp

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestLogDiffReadOnlyAndOpenInWorkingCopy(t *testing.T) {
	t.Parallel()
	app, _ := newTestModel(t, i18n.LocaleEn)
	revs := []jj.Revision{
		{CommitID: "wc111", ChangeID: "kk111", Parents: []string{"hist1"}, CurrentWorkingCopy: true},
		{CommitID: "hist1", ChangeID: "hh111", Parents: []string{"root0"}},
	}
	p := attachTestProject(app, "proj-ro", "demo", t.TempDir(), revs)
	p.WCFiles = []jj.ChangedFile{{Path: "notes.txt", Status: "M"}}
	p.WCFileTreeData = buildFileTree(p.WCFiles)
	p.Files = []jj.ChangedFile{{Path: "notes.txt", Status: "M"}}
	p.FileTreeData = buildFileTree(p.Files)
	p.OpID = "op1"
	patchText := "diff --git a/notes.txt b/notes.txt\n--- a/notes.txt\n+++ b/notes.txt\n@@ -1,1 +1,1 @@\n-old\n+new\n"
	patches, err := editor.ParsePatch(patchText)
	if err != nil || len(patches) == 0 {
		t.Fatalf("parse patch: %v", err)
	}
	p.DiffResult = &jj.DiffResult{Patch: patchText}
	p.DiffState.SetPatch(patches[0])
	p.DiffState.SetSelectedLines(editor.DiffLineRange{Side: editor.DiffNew, Start: 0, End: 0}, true)

	// Historical commit: read-only, no partial buttons, no jump-to-WC button.
	p.setActiveViewValue(ViewLog)
	p.SelectedCommitID = "hist1"
	ensureSignal(&p.SelectedCommitIDSig, "hist1").Set("hist1")
	p.SelectedFile = "notes.txt"
	ensureSignal(&p.SelectedFileSig, "notes.txt").Set("notes.txt")
	p.DiffAnnotations.source = diffAnnotationSource{opID: "op1", afterRev: "hist1", patch: patches[0]}
	p.diffLoadedKey = diffLoadKey{opID: "op1", afterRev: "hist1", filePath: "notes.txt"}
	ui.TakeTurn(t)
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.Frame()
	if p.DiffState.LineSelection {
		t.Fatal("Log view should disable LineSelection")
	}
	if slices.Contains(tt.Texts(), app.tr.T("partial.open")) {
		t.Fatal("Log view must not show Select Hunks button")
	}
	if !slices.Contains(tt.Texts(), app.tr.T("diff.readonly_badge")) {
		t.Fatal("Log view missing read-only badge")
	}
	if slices.Contains(tt.Texts(), app.tr.T("diff.open_in_wc")) {
		t.Fatal("Log view must hide Open in Working Copy button for historical commits")
	}

	// Working copy commit (@) in Log: still read-only, jump button visible and reuses loaded diff.
	p.SelectedCommitID = "wc111"
	ensureSignal(&p.SelectedCommitIDSig, "wc111").Set("wc111")
	p.DiffAnnotations.source = diffAnnotationSource{opID: "op1", afterRev: "wc111", patch: patches[0]}
	p.diffLoadedKey = diffLoadKey{opID: "op1", afterRev: "wc111", filePath: "notes.txt"}
	tt.Frame()
	if p.DiffState.LineSelection {
		t.Fatal("Log view should remain read-only even on @ commit")
	}
	if err := tt.Click(app.tr.T("diff.open_in_wc")); err != nil {
		t.Fatalf("click Open in Working Copy: %v", err)
	}
	tt.Frame()
	if p.ActiveView != ViewWorkingCopy || p.WCSelectedFile != "notes.txt" {
		t.Fatalf("expected jump to WorkingCopy/notes.txt, got view=%v file=%q", p.ActiveView, p.WCSelectedFile)
	}
	if p.DiffResult == nil || p.diffLoadedKey.afterRev != "wc111" || p.diffLoadedKey.filePath != "notes.txt" {
		t.Fatalf("expected diff reused on Log->WC jump, got key=%+v res=%v", p.diffLoadedKey, p.DiffResult)
	}

	// Cross-view stale diff cleanup and SelectedLines reset.
	p.DiffState.SetSelectedLines(editor.DiffLineRange{Side: editor.DiffNew, Start: 0, End: 0}, true)
	p.clearLoadedDiff()
	if _, ok := p.DiffState.SelectedLines(); ok {
		t.Fatal("clearLoadedDiff must clear SelectedLines")
	}
	p.DiffResult = &jj.DiffResult{Patch: patchText}
	p.WorkingCopy = nil
	app.setActiveView(p, ViewWorkingCopy)
	if p.DiffResult != nil {
		t.Fatal("Log->WorkingCopy with nil WorkingCopy left stale DiffResult")
	}
}
