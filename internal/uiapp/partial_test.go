package uiapp

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/workspace"
)

func TestPartialDialogSelectsHunkAndBlocksStaleRevision(t *testing.T) {
	app, _, _ := newTestApp(t, i18n.LocaleEn)
	project := newProjectUIState(&workspace.Project{ID: "partial"}, nil, editor.DiffSplit, ViewLog, "")
	app.projects[project.ID] = project
	project.OpID = "current"
	project.Revisions = []jj.Revision{{CommitID: "child", Parents: []string{"parent"}}}
	patches, err := editor.ParsePatch("diff --git a/notes.txt b/notes.txt\n--- a/notes.txt\n+++ b/notes.txt\n@@ -1 +1 @@\n-old first\n+new first\n@@ -10 +10 @@\n-old last\n+new last\n")
	if err != nil || len(patches) != 1 {
		t.Fatalf("parse partial diff: %v, %+v", err, patches)
	}
	project.DiffResult = &jj.DiffResult{Patch: "patch"}
	project.DiffAnnotations.source = diffAnnotationSource{opID: project.OpID, afterRev: "child", patch: patches[0]}
	view := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			app.renderDiffBody(c, project, "parent", "child", "notes.txt", false)
			app.renderPartialDialog(c)
		})
	}, 1000, 760)
	if err := view.Click("Select Hunks or Lines…"); err != nil {
		t.Fatal(err)
	}
	if err := view.Click("Old line 10 · New line 10"); err != nil {
		t.Fatal(err)
	}
	if !app.partialDlg.open || app.partialDlg.change.Selected[0] || !app.partialDlg.change.Selected[1] {
		t.Fatalf("checkbox edited the wrong hunk: %v", app.partialDlg.change.Selected)
	}
	project.OpID = "later"
	view.Frame()
	if !view.HasText("The repository changed. Reopen the diff to select hunks again.") {
		t.Fatal("stale diff warning not visible")
	}
	_ = view.Click("Restore Selected Hunks")
	if !app.partialDlg.open || project.Loading {
		t.Fatal("a stale selection started a write")
	}
}

func TestPartialLinesForDiffRangeAndRememberedFiles(t *testing.T) {
	patches, err := editor.ParsePatch("diff --git a/file.txt b/file.txt\n--- a/file.txt\n+++ b/file.txt\n@@ -1,2 +1,2 @@\n same\n-old\n+new\n")
	if err != nil || len(patches) != 1 {
		t.Fatalf("parse patch: %v, %+v", err, patches)
	}
	selected := partialLinesForDiffRange(patches[0], editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1})
	if len(selected) != 1 || selected[0][1] || !selected[0][2] {
		t.Fatalf("selected patch lines = %v, want only the added line", selected)
	}

	app, _, _ := newTestApp(t, i18n.LocaleEn)
	project := newProjectUIState(&workspace.Project{ID: "partial-multi"}, nil, editor.DiffSplit, ViewLog, "")
	project.OpID = "current"
	project.SelectedCommitID = "commit"
	change := jj.PartialChange{OpID: "current", CommitID: "commit", Path: "file.txt", Patch: patches[0], Selected: []bool{true}}
	app.rememberPartialChange(project, change)
	app.projects[project.ID] = project
	app.openPartialBatchDialog(project)
	if !app.partialDlg.open || !app.partialDlg.batch || len(app.partialDlg.changes) != 1 || app.partialDlg.changes[0].Path != "file.txt" {
		t.Fatalf("batch dialog lost remembered file selection: %+v", app.partialDlg)
	}
}
