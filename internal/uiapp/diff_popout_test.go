package uiapp

import (
	"math"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func approxEq(a, b float32) bool {
	return math.Abs(float64(a-b)) <= 0.5
}

func newDiffPopoutTestProject(t *testing.T, app *App) *ProjectUIState {
	t.Helper()
	revs := []jj.Revision{
		{CommitID: "wc111", ChangeID: "kk111", Parents: []string{"par000"}, CurrentWorkingCopy: true},
	}
	p := attachTestProject(app, "proj-1", "demo", t.TempDir(), revs)
	p.SelectedCommitID = "wc111"
	p.SelectedFile = "main.go"
	p.DiffResult = &jj.DiffResult{
		Patch: "diff --git a/main.go b/main.go\n--- a/main.go\n+++ b/main.go\n@@ -1,1 +1,1 @@\n-old\n+new\n",
	}
	patches, err := editor.ParsePatch(p.DiffResult.Patch)
	if err != nil || len(patches) == 0 {
		t.Fatalf("parse patch: err=%v len=%d", err, len(patches))
	}
	p.DiffState.SetPatch(patches[0])
	return p
}

func TestDiffPopoutOverlayLifecycleDragResizeMaximizeAndZOrder(t *testing.T) {
	t.Parallel()
	app, _, _ := newTestApp(t, i18n.LocaleEn)
	p := newDiffPopoutTestProject(t, app)

	tt := ui.NewTester(app.View, 1200, 800)
	tt.Frame()

	// Pop out from inline header.
	if err := tt.Click(app.tr.T("diff.popout")); err != nil {
		t.Fatalf("click popout: %v", err)
	}
	tt.Frame()
	if !app.diffPopout.open || !app.diffPopout.initialized {
		t.Fatalf("expected diffPopout open and initialized, got %+v", app.diffPopout)
	}
	if !slices.Contains(tt.Texts(), app.tr.T("diff.popped_out_notice")) {
		t.Fatalf("expected docked-out placeholder in inline pane, got texts=%v", tt.Texts())
	}

	// Verify initial centered bounds (0.72 * 1200 = 864, 0.72 * 800 = 576).
	if !approxEq(app.diffPopout.w, 864) || !approxEq(app.diffPopout.h, 576) {
		t.Fatalf("unexpected initial size: got (%.2f, %.2f), want (864, 576)", app.diffPopout.w, app.diffPopout.h)
	}
	if !approxEq(app.diffPopout.x, 168) || !approxEq(app.diffPopout.y, 112) {
		t.Fatalf("unexpected initial position: got (%.2f, %.2f), want (168, 112)", app.diffPopout.x, app.diffPopout.y)
	}

	// Drag title bar to move window.
	dragStartX := app.diffPopout.x + 120
	dragStartY := app.diffPopout.y + 18
	tt.Press(dragStartX, dragStartY)
	tt.Move(dragStartX+40, dragStartY+30)
	tt.Release(dragStartX+40, dragStartY+30)
	if !approxEq(app.diffPopout.x, 208) || !approxEq(app.diffPopout.y, 142) {
		t.Fatalf("expected moved position (208, 142), got (%.2f, %.2f)", app.diffPopout.x, app.diffPopout.y)
	}

	// Drag bottom-right resize handle inward past min size; origin stays anchored, size clamps to minW/minH.
	brX := app.diffPopout.x + app.diffPopout.w - 3
	brY := app.diffPopout.y + app.diffPopout.h - 3
	tt.Press(brX, brY)
	tt.Move(brX-600, brY-400)
	tt.Release(brX-600, brY-400)
	if !approxEq(app.diffPopout.x, 208) || !approxEq(app.diffPopout.y, 142) {
		t.Fatalf("expected origin unchanged on BR resize, got (%.2f, %.2f)", app.diffPopout.x, app.diffPopout.y)
	}
	if !approxEq(app.diffPopout.w, diffPopoutMinW) || !approxEq(app.diffPopout.h, diffPopoutMinH) {
		t.Fatalf("expected min size (%.1f, %.1f), got (%.2f, %.2f)", diffPopoutMinW, diffPopoutMinH, app.diffPopout.w, app.diffPopout.h)
	}

	// Drag top-left resize handle outward; opposite (right/bottom) edge stays anchored.
	rightAnchor := app.diffPopout.x + app.diffPopout.w
	bottomAnchor := app.diffPopout.y + app.diffPopout.h
	tlX := app.diffPopout.x + 3
	tlY := app.diffPopout.y + 3
	tt.Press(tlX, tlY)
	tt.Move(tlX-60, tlY-50)
	tt.Release(tlX-60, tlY-50)
	if !approxEq(app.diffPopout.x, 148) || !approxEq(app.diffPopout.y, 92) {
		t.Fatalf("expected TL moved to (148, 92), got (%.2f, %.2f)", app.diffPopout.x, app.diffPopout.y)
	}
	if !approxEq(app.diffPopout.x+app.diffPopout.w, rightAnchor) || !approxEq(app.diffPopout.y+app.diffPopout.h, bottomAnchor) {
		t.Fatalf("expected right/bottom anchored at (%.2f, %.2f), got (%.2f, %.2f)",
			rightAnchor, bottomAnchor, app.diffPopout.x+app.diffPopout.w, app.diffPopout.y+app.diffPopout.h)
	}

	// Maximize and restore previous bounds.
	savedX, savedY, savedW, savedH := app.diffPopout.x, app.diffPopout.y, app.diffPopout.w, app.diffPopout.h
	if err := tt.Click(app.tr.T("diff.popout.maximize")); err != nil {
		t.Fatalf("click maximize: %v", err)
	}
	tt.Frame()
	if !app.diffPopout.maximized {
		t.Fatalf("expected maximized=true")
	}
	if err := tt.Click(app.tr.T("diff.popout.restore")); err != nil {
		t.Fatalf("click restore: %v", err)
	}
	tt.Frame()
	if app.diffPopout.maximized {
		t.Fatalf("expected maximized=false after restore")
	}
	if app.diffPopout.x != savedX || app.diffPopout.y != savedY || app.diffPopout.w != savedW || app.diffPopout.h != savedH {
		t.Fatalf("expected restored bounds (%.1f, %.1f, %.1f, %.1f), got (%.1f, %.1f, %.1f, %.1f)",
			savedX, savedY, savedW, savedH, app.diffPopout.x, app.diffPopout.y, app.diffPopout.w, app.diffPopout.h)
	}

	// Open partialDlg ("Select Hunks") and verify it renders above the floating diff overlay and receives input.
	patches, err := editor.ParsePatch(p.DiffResult.Patch)
	if err != nil || len(patches) == 0 {
		t.Fatalf("parse patch: err=%v len=%d", err, len(patches))
	}
	patch := patches[0]
	app.partialDlg = partialDialog{
		open:      true,
		projectID: p.ID,
		change: jj.PartialChange{
			OpID:     p.OpID,
			CommitID: p.SelectedCommitID,
			Path:     p.SelectedFile,
			Patch:    patch,
			Selected: make([]bool, len(patch.Hunks)),
		},
		excerpts: make([]string, len(patch.Hunks)),
	}
	tt.Frame()
	if !slices.Contains(tt.Texts(), app.tr.T("partial.title")) {
		t.Fatalf("expected partial dialog title visible above floating diff overlay, got texts=%v", tt.Texts())
	}
	if err := tt.Click(app.tr.T("dialog.cancel")); err != nil {
		t.Fatalf("click cancel on partial dialog above floating diff: %v", err)
	}
	tt.Frame()
	if app.partialDlg.open {
		t.Fatalf("expected partial dialog closed after clicking cancel")
	}

	// Dock back closes the floating overlay and restores the inline diff pane.
	if err := tt.Click(app.tr.T("diff.dock_back")); err != nil {
		t.Fatalf("click dock back: %v", err)
	}
	tt.Frame()
	if app.diffPopout.open {
		t.Fatalf("expected diffPopout.open=false after dock back")
	}
	if slices.Contains(tt.Texts(), app.tr.T("diff.popped_out_notice")) {
		t.Fatalf("expected inline diff pane restored after dock back")
	}
	if !slices.Contains(tt.Texts(), app.tr.T("diff.popout")) {
		t.Fatalf("expected popout button restored in inline header")
	}
}

func TestDiffPopoutOverlayFollowsActiveView(t *testing.T) {
	t.Parallel()
	app, _, _ := newTestApp(t, i18n.LocaleEn)
	p := newDiffPopoutTestProject(t, app)
	p.SelectedFile = "log_file.go"
	p.WCSelectedFile = "wc_file.go"
	p.CompareFromRev = "par000"
	p.CompareToRev = "wc111"
	p.CompareSelectedFile = "cmp_file.go"

	app.openDiffPopout()
	tt := ui.NewTester(app.View, 1200, 800)

	p.ActiveView = ViewLog
	tt.Frame()
	if !slices.Contains(tt.Texts(), "log_file.go") {
		t.Fatalf("expected ViewLog file in popout overlay, got %v", tt.Texts())
	}

	p.ActiveView = ViewWorkingCopy
	tt.Frame()
	if !slices.Contains(tt.Texts(), "wc_file.go") {
		t.Fatalf("expected ViewWorkingCopy file in popout overlay, got %v", tt.Texts())
	}

	p.ActiveView = ViewCompare
	tt.Frame()
	if !slices.Contains(tt.Texts(), "cmp_file.go") {
		t.Fatalf("expected ViewCompare file in popout overlay, got %v", tt.Texts())
	}
}
