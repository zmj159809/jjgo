package uiapp

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestNarrowWorkspaceAndCompareShortcut(t *testing.T) {
	a, tt, _ := newTestApp(t, i18n.LocaleEn)
	p := &ProjectUIState{
		ID: "layout-test", Name: "Example Repository", ActiveView: ViewCompare,
		CompareSplitRatio: 34,
		Revisions:         []jj.Revision{{CommitID: "newer"}, {CommitID: "older"}},
	}
	a.projects[p.ID] = p
	a.projectOrder = []string{p.ID}
	a.activeProjectID = p.ID
	tt.SetSize(960, 640)

	for _, label := range []string{a.tr.T("toolbar.settings"), p.Name, a.tr.T("toolbar.view.compare"), a.tr.T("toolbar.refresh")} {
		node, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("missing %q button at minimum window size", label)
		}
		if node.Bounds.X < 0 || node.Bounds.X+node.Bounds.W > 960 {
			t.Errorf("%q button extends beyond the window: %+v", label, node.Bounds)
		}
	}
	p.LogSelection.Add("newer")
	p.LogSelection.Add("older")
	tt.Key(ui.Ctrl, ui.KeyD)
	if p.CompareFromInput != "older" || p.CompareToInput != "newer" || p.LogSelection.Len() != 0 {
		t.Fatalf("compare shortcut: from=%q to=%q selection=%d", p.CompareFromInput, p.CompareToInput, p.LogSelection.Len())
	}
}
