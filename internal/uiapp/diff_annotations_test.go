package uiapp

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/workspace"
)

func TestDiffLineAnnotationsMapPatchCoordinates(t *testing.T) {
	t.Parallel()
	patch := editor.FilePatch{OldName: "previous.txt", NewName: "renamed.txt", Hunks: []editor.PatchHunk{
		{OldStart: 4, NewStart: 6, Lines: []string{" same", "-deleted", `\ No newline at end of file`, "+added", "+another"}},
		{OldStart: 40, NewStart: 46, Lines: []string{" unchanged text, different origins"}},
	}}
	ann := func(id, author, ts string) jj.FileAnnotation {
		return jj.FileAnnotation{ChangeID: id, AuthorName: author, Time: ts}
	}
	got := diffLineAnnotations(
		patch,
		map[int]jj.FileAnnotation{4: ann("qp", "Alice", "12-01 10:00"), 5: ann("qr", "Bob", "12-01 11:00"), 40: ann("qs", "Carol", "12-01 12:00")},
		map[int]jj.FileAnnotation{6: ann("qp", "Alice", "12-01 10:00"), 7: ann("xq", "Dave", "12-02 09:00"), 8: ann("xr", "Eve", "12-02 09:30"), 46: ann("xs", "Carol", "12-02 10:00")},
	)
	allFields := diffAnnotationFields{ShowChangeID: true, ShowAuthor: true, ShowTime: true}
	idOnly := diffAnnotationFields{ShowChangeID: true}
	authorTime := diffAnnotationFields{ShowAuthor: true, ShowTime: true}
	check := func(arr []diffAnnotationLine, sides []editor.DiffSide, indices []int, keys []string, fields diffAnnotationFields) {
		t.Helper()
		if len(arr) != len(keys) {
			t.Fatalf("annotations = %#v; want %d lines", arr, len(keys))
		}
		for i, item := range arr {
			if item.Side != sides[i] || item.Line != indices[i] || item.text(fields) != keys[i] {
				t.Errorf("annotation %d = %#v (%q), want %v %d %q", i, item, item.text(fields), sides[i], indices[i], keys[i])
			}
		}
	}
	old, new := editor.DiffOld, editor.DiffNew
	check(got.before, []editor.DiffSide{old, old, old}, []int{0, 1, 2}, []string{"qp", "qr", "qs"}, idOnly)
	check(got.after, []editor.DiffSide{new, new, new, new}, []int{0, 1, 2, 3}, []string{"qp", "xq", "xr", "xs"}, idOnly)
	check(got.unified, []editor.DiffSide{new, old, new, new, new}, []int{0, 1, 1, 2, 3}, []string{"qp", "qr", "xq", "xr", "qs → xs"}, idOnly)
	check(got.after, []editor.DiffSide{new, new, new, new}, []int{0, 1, 2, 3}, []string{
		"qp · Alice · 12-01 10:00",
		"xq · Dave · 12-02 09:00",
		"xr · Eve · 12-02 09:30",
		"xs · Carol · 12-02 10:00",
	}, allFields)
	check(got.after, []editor.DiffSide{new, new, new, new}, []int{0, 1, 2, 3}, []string{
		"Alice · 12-01 10:00",
		"Dave · 12-02 09:00",
		"Eve · 12-02 09:30",
		"Carol · 12-02 10:00",
	}, authorTime)
}

func TestDiffAnnotationContextMenu_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir, _, client := createShortM3Repo(t, "annotation")
	ctx := context.Background()
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, path), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("file.txt", "removed\nunchanged\n")
	if err := client.Commit(ctx, "before"); err != nil {
		t.Fatal(err)
	}
	write("file.txt", "added\nunchanged\n")
	write("second.txt", "different file\n")
	op, err := client.CurrentOpID(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	before, err := client.Log(ctx, op, "@-", 1)
	if err != nil || len(before) != 1 {
		t.Fatalf("before revision = %#v, %v", before, err)
	}
	after, err := client.Log(ctx, op, "@", 1)
	if err != nil || len(after) != 1 {
		t.Fatalf("after revision = %#v, %v", after, err)
	}

	app, queue := newTestModel(t, i18n.LocaleEn)
	p := newProjectUIState(&workspace.Project{Client: client}, nil, editor.DiffSplit, ViewLog, "")
	p.OpID = op
	curFile := "file.txt"
	ensureSignal(&p.DataRevSig, 0)
	ui.TakeTurn(t)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.DynamicOn(p.DataRevSig.Get, func(_ uint64) {
				app.renderPreviewPane(p, before[0].CommitID, after[0].CommitID, curFile, false)
			})
		})
	}, 1100, 540)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	choose := func(targetKey, action string) {
		t.Helper()
		row, ok := tt.Find(app.tr.T(targetKey))
		if !ok {
			t.Fatalf("menu target %s not found: %q", targetKey, tt.Texts())
		}
		tt.RightClickAt(ui.Point{X: row.X+row.W/2, Y: row.Y+row.H/2})
		if err := tt.ChooseMenuItem(app.tr.T(action)); err != nil {
			t.Fatalf("choose %s: %v (menu %q)", action, err, tt.Menu())
		}
	}
	app.loadSingleFileDiff(p, after[0].CommitID, "file.txt", false)
	waitUntil(t, tt, queue, "historical diff with blame header button", func() bool { return tt.HasText(app.tr.T("diff.blame")) })
	if tt.HasText(app.tr.T("diff.annotate.hint")) {
		t.Fatal("annotation header should be hidden when blame is off")
	}
	choose("diff.blame", "diff.annotate.show")

	assertBoth := func() {
		t.Helper()
		waitUntil(t, tt, queue, "removed and added line attribution", func() bool {
			lines := p.DiffAnnotations.lines
			return !p.DiffAnnotations.loading && len(lines.before) != 0 && lines.before[0].Before.ChangeID == before[0].ChangeIDShort && len(lines.after) != 0 && lines.after[0].After.ChangeID == after[0].ChangeIDShort
		})
	}
	assertBoth()
	if count := len(p.DiffState.Annotations); count != 0 {
		t.Fatalf("split annotations = %d", count)
	}
	p.DiffLayout = editor.DiffUnified
	p.bumpData()
	tt.Frame()
	assertBoth()
	if count := len(p.DiffState.Annotations); count != 0 {
		t.Fatalf("unified annotations = %d", count)
	}
	choose("diff.annotate.active", "diff.annotate.hide")
	if len(p.DiffAnnotations.lines.unified) != 0 || p.DiffAnnotations.shown {
		t.Fatal("hidden annotation stayed visible")
	}

	app.loadRangeSingleFileDiff(p, before[0].CommitID, after[0].CommitID, "file.txt", false)
	waitUntil(t, tt, queue, "range diff", func() bool { return tt.HasText(app.tr.T("diff.blame")) && !p.DiffLoading })
	choose("diff.blame", "diff.annotate.show")
	assertBoth()
	curFile = "second.txt"
	app.loadRangeSingleFileDiff(p, before[0].CommitID, after[0].CommitID, "second.txt", false)
	waitUntil(t, tt, queue, "new file without inherited annotations", func() bool { return tt.HasText(app.tr.T("diff.blame")) && !p.DiffAnnotations.shown && !p.DiffLoading })
	choose("diff.blame", "diff.annotate.show")
	waitUntil(t, tt, queue, "added file annotation", func() bool { return !p.DiffAnnotations.loading && len(p.DiffAnnotations.lines.after) != 0 })
	if lines := p.DiffAnnotations.lines; len(lines.before) != 0 || len(lines.after) != 1 {
		t.Fatalf("added file annotations = %#v", lines)
	}
}

type delayedAnnotationRunner struct{ started, canceled chan struct{} }

func (r delayedAnnotationRunner) Run(ctx context.Context, req jj.RunRequest) jj.RunResult {
	if !slices.Contains(req.Args, "annotate") {
		return jj.RunResult{}
	}
	close(r.started)
	<-ctx.Done()
	close(r.canceled)
	// 模拟命令在刚被取消时恰好返回成功结果。
	return jj.RunResult{Stdout: "{\"line\":1,\"change_id\":\"qp\",\"author_name\":\"Test\",\"time\":\"2026-12-02 10:00\"}\n"}
}

func TestStaleDiffAnnotationResultIsDropped(t *testing.T) {
	t.Parallel()
	app, tt, queue := newTestApp(t, i18n.LocaleEn)
	r := delayedAnnotationRunner{make(chan struct{}), make(chan struct{})}
	p := newProjectUIState(&workspace.Project{Client: jj.NewClient("", r)}, nil, editor.DiffSplit, ViewLog, "")
	p.DiffAnnotations.source = diffAnnotationSource{opID: "operation", afterRev: "commit", patch: editor.FilePatch{NewName: "file.txt", Hunks: []editor.PatchHunk{{NewStart: 1, Lines: []string{"+file"}}}}}
	defer p.resetDiffAnnotations()
	app.toggleDiffAnnotations(p)
	select {
	case <-r.started:
	case <-time.After(2 * time.Second):
		t.Fatal("annotation did not start")
	}
	p.clearLoadedDiff()
	select {
	case <-r.canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("changing the diff did not cancel attribution")
	}
	app.WaitIdle()
	queue.drain(tt)
	if p.DiffAnnotations.shown || len(p.DiffAnnotations.lines.unified) != 0 || p.DiffAnnotations.err != nil {
		t.Fatalf("stale request applied state %#v", p.DiffAnnotations)
	}
}
