package uiapp

import (
	"testing"

	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestOperationsViewHidesAndShowsSnapshots(t *testing.T) {
	t.Parallel()
	app, tt, _ := newTestApp(t, i18n.LocaleEn)
	p := attachTestProject(app, "p-ops-snap", "ops-snap", "/tmp/ops-snap", nil)
	p.ActiveView = ViewOperations
	p.Operations = []jj.Operation{
		{ID: "op-444444444444", Description: "new empty commit", User: "tester", Time: "2026-12-08 00:04", Current: true},
		{ID: "op-333333333333", Description: "snapshot working copy", User: "tester", Time: "2026-12-08 00:03", Snapshot: true},
		{ID: "op-222222222222", Description: "snapshot working copy", User: "tester", Time: "2026-12-08 00:02", Snapshot: true},
		{ID: "op-111111111111", Description: "initialize repo", User: "tester", Time: "2026-12-08 00:01", Root: true},
	}
	p.OpSelectedRow = p.resolveOpSelectionRow(p.Operations)
	p.SelectedOpID = p.Operations[p.OpSelectedRow].ID
	p.OpShowText = "operation op-444444444444 detail"
	tt.Frame()
	tt.Frame()

	visible, snapCount := filterVisibleOperations(p.Operations, false)
	if snapCount < 2 || len(visible) == 0 || len(visible) != len(p.Operations)-snapCount {
		t.Fatalf("unexpected filter counts: total=%d visible=%d snapCount=%d", len(p.Operations), len(visible), snapCount)
	}
	if p.OpsShowSnapshots {
		t.Fatal("expected OpsShowSnapshots false by default")
	}
	if tt.HasText("snapshot working copy") {
		t.Fatalf("expected snapshot operations hidden by default, texts=%q", tt.Texts())
	}
	showLabel := app.tr.Tf("ops.snapshots.show", snapCount)
	hideLabel := app.tr.Tf("ops.snapshots.hide", snapCount)
	if !tt.HasText(showLabel) {
		t.Fatalf("expected toggle %q, texts=%q", showLabel, tt.Texts())
	}
	if sel := p.selectedOperation(); sel == nil || sel.Snapshot {
		t.Fatalf("expected default selected op to be non-snapshot, got %+v", sel)
	}

	// Click Show Snapshots -> snapshots become visible and button switches to Hide Snapshots.
	if err := tt.Click(showLabel); err != nil {
		t.Fatalf("click Show Snapshots: %v", err)
	}
	tt.Frame()
	if !p.OpsShowSnapshots || !tt.HasText("snapshot working copy") || !tt.HasText(hideLabel) {
		t.Fatalf("expected snapshots visible, show=%v texts=%q", p.OpsShowSnapshots, tt.Texts())
	}

	// Click Hide Snapshots -> snapshots are hidden again.
	if err := tt.Click(hideLabel); err != nil {
		t.Fatalf("click Hide Snapshots: %v", err)
	}
	tt.Frame()
	if p.OpsShowSnapshots || tt.HasText("snapshot working copy") || !tt.HasText(showLabel) {
		t.Fatalf("expected snapshots hidden again, show=%v texts=%q", p.OpsShowSnapshots, tt.Texts())
	}
}
