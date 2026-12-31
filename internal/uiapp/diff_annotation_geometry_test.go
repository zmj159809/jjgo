package uiapp

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/uiapp/diffmodel"
)

func TestDiffAnnotationRailTracksVisibleRows(t *testing.T) {
	t.Parallel()
	app, _ := newTestModel(t, i18n.LocaleEn)
	p := new(ProjectUIState)
	patch := editor.FilePatch{OldName: "a.txt", NewName: "a.txt", Hunks: []editor.PatchHunk{
		{OldStart: 1, NewStart: 1, Lines: []string{"-removed", "+added"}},
		{OldStart: 40, NewStart: 40, Lines: []string{"-removed later", "+added later"}},
	}}
	for i := range 17 {
		patch.Hunks[0].Lines = append(patch.Hunks[0].Lines, fmt.Sprintf(" filler %d", i))
	}
	p.DiffState.SetPatch(patch)
	p.DiffAnnotations.source = diffAnnotationSource{opID: "op1", afterRev: "c1", patch: patch}
	p.SplitDiff.setModel(diffmodel.Build("a.txt", patch, "", "", false, false))
	ann := func(id, author, ts string) jj.FileAnnotation {
		return jj.FileAnnotation{ChangeID: id, AuthorName: author, Time: ts}
	}
	oldMap := map[int]jj.FileAnnotation{1: ann("qp", "Alice", "15:00"), 40: ann("qr", "Bob", "15:10")}
	newMap := map[int]jj.FileAnnotation{1: ann("xq", "Carol", "15:20"), 40: ann("xr", "Dave", "15:30")}
	p.DiffAnnotations.shown = true
	p.DiffAnnotations.oldByLine = oldMap
	p.DiffAnnotations.newByLine = newMap
	p.DiffAnnotations.lines = diffLineAnnotations(patch, oldMap, newMap)
	ensureSignal(&p.DataRevSig, 0)
	ui.TakeTurn(t)
	tt := ui.NewTester(func() {
		ui.DynamicOn(p.DataRevSig.Get, func(_ uint64) {
			app.renderAnnotatedDiff(p)
		})
	}, 960, 230)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)

	// Unified 模式仍使用原生 DiffView，归属列位于代码行左侧。
	p.DiffLayout = editor.DiffUnified
	p.DiffState.Layout = editor.DiffUnified
	p.DiffState.SetScrollY(0)
	p.bumpData()
	tt.Frame()
	assertDiffIDOnRow(t, tt, "qp · Alice · 15:00", "removed", ui.RoleDeletion)
	assertDiffIDOnRow(t, tt, "xq · Carol · 15:20", "added", ui.RoleInsertion)
	tt.SetZoom(1.4)
	tt.SetScale(1.25)
	tt.Frame()
	p.DiffState.SetScrollY(p.DiffState.LineTop(editor.DiffOld, 18) - 60)
	tt.Frame()
	assertDiffIDOnRow(t, tt, "qr · Bob · 15:10", "removed later", ui.RoleDeletion)
	assertDiffIDOnRow(t, tt, "xr · Dave · 15:30", "added later", ui.RoleInsertion)

	// Split 模式使用双栏 splitDiffView：旧归属在旧编辑器左侧，新归属在新编辑器右侧。
	tt.SetZoom(1)
	tt.SetScale(1)
	p.DiffLayout = editor.DiffSplit
	p.SplitDiff.scrollFromNew(0)
	p.bumpData()
	tt.Frame()
	beforeRect, okB := tt.Find("qp · Alice · 15:00")
	afterRect, okA := tt.Find("xq · Carol · 15:20")
	oldEdRect, okOld := tt.Find("Original file")
	newEdRect, okNew := tt.Find("Modified file")
	if !okB || !okA || !okOld || !okNew {
		t.Fatalf("missing split blame elements: before=%v after=%v old=%v new=%v texts=%v", okB, okA, okOld, okNew, tt.Texts())
	}
	if beforeRect.X+beforeRect.W > oldEdRect.X+1 {
		t.Fatalf("before blame should sit left of old editor: before=%+v old=%+v", beforeRect, oldEdRect)
	}
	if afterRect.X < newEdRect.X+newEdRect.W-1 {
		t.Fatalf("after blame should sit right of new editor: after=%+v new=%+v", afterRect, newEdRect)
	}
	// 滚动到第二个变更块后，归属列继续同步跟随。
	p.SplitDiff.scrollFromNew(p.SplitDiff.newEd.LineTop(18) - 40)
	tt.Frame()
	if !tt.HasText("qr · Bob · 15:10") || !tt.HasText("xr · Dave · 15:30") {
		t.Fatalf("split blame failed to track scrolled second hunk: texts=%v", tt.Texts())
	}
}

func assertDiffIDOnRow(t *testing.T, tt *ui.Tester, id, line string, role ui.AccessRole) {
	t.Helper()
	row, ok := tt.AccessByRole(role, line)
	if !ok || row.Bounds.H == 0 {
		t.Fatalf("editor row %q not visible: %#v", line, row)
	}
	for _, node := range tt.AccessAll() {
		if node.Name != id {
			continue
		}
		b := node.Bounds
		center := b.Y + b.H/2
		if b.H > 0 && b.X+b.W <= row.Bounds.X && center >= row.Bounds.Y && center < row.Bounds.Y+row.Bounds.H {
			return
		}
	}
	t.Fatalf("Change ID %q not to the left of %q on the same row (%#v): %#v", id, line, row.Bounds, tt.Texts())
}
