package uiapp

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestDiffAnnotationRailTracksVisibleRows(t *testing.T) {
	t.Parallel()
	app, _, _ := newTestApp(t, i18n.LocaleEn)
	p := new(ProjectUIState)
	patch := editor.FilePatch{OldName: "a.txt", NewName: "a.txt", Hunks: []editor.PatchHunk{
		{OldStart: 1, NewStart: 1, Lines: []string{"-removed", "+added"}},
		{OldStart: 40, NewStart: 40, Lines: []string{"-removed later", "+added later"}},
	}}
	for i := range 17 {
		patch.Hunks[0].Lines = append(patch.Hunks[0].Lines, fmt.Sprintf(" filler %d", i))
	}
	p.DiffState.SetPatch(patch)
	ann := func(id, author, ts string) jj.FileAnnotation {
		return jj.FileAnnotation{ChangeID: id, AuthorName: author, Time: ts}
	}
	p.DiffAnnotations.lines = diffLineAnnotations(
		patch,
		map[int]jj.FileAnnotation{1: ann("qp", "Alice", "15:00"), 40: ann("qr", "Bob", "15:10")},
		map[int]jj.FileAnnotation{1: ann("xq", "Carol", "15:20"), 40: ann("xr", "Dave", "15:30")},
	)
	tt := ui.NewTester(func(c *ui.Context) { app.renderAnnotatedDiff(c, p) }, 720, 230)
	for _, layout := range []editor.DiffLayout{editor.DiffSplit, editor.DiffUnified} {
		p.DiffLayout = layout
		p.DiffState.Layout = layout
		p.DiffState.SetScrollY(0)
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
	}
}

func assertDiffIDOnRow(t *testing.T, tt *ui.Tester, id, line string, role ui.Role) {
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
