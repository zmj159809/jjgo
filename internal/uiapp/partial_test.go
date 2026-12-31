package uiapp

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/workspace"
)

func TestPartialDialogSelectsHunkAndBlocksStaleRevision(t *testing.T) {
	app, _ := newTestModel(t, i18n.LocaleEn)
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
	ui.TakeTurn(t)
	view := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			app.renderPreviewPane(project, "parent", "child", "notes.txt", false)
			app.renderPartialDialog()
		})
	}, 1280, 760)
	defer view.Close()
	defer assertCleanReactivity(t, view)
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
	project.bumpData()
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

	app, _ := newTestModel(t, i18n.LocaleEn)
	project := newProjectUIState(&workspace.Project{ID: "partial-multi"}, nil, editor.DiffSplit, ViewWorkingCopy, "")
	project.OpID = "current"
	project.WorkingCopy = &jj.Revision{CommitID: "commit"}
	project.SelectedCommitID = "other-log-commit"
	change := jj.PartialChange{OpID: "current", CommitID: "commit", Path: "file.txt", Patch: patches[0], Selected: []bool{true}}
	app.rememberPartialChange(project, change)
	app.projects[project.ID] = project
	if got := app.partialSelectionCount(project.ID); got != 1 {
		t.Fatalf("partialSelectionCount = %d, want 1", got)
	}
	app.openPartialBatchDialog(project)
	if !app.partialDlg.open || !app.partialDlg.batch || len(app.partialDlg.changes) != 1 || app.partialDlg.changes[0].Path != "file.txt" {
		t.Fatalf("batch dialog lost remembered file selection: %+v", app.partialDlg)
	}
}

func TestPartialSelectionScopedToWorkingCopy(t *testing.T) {
	patches, err := editor.ParsePatch("diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1 +1 @@\n-old\n+new\n")
	if err != nil || len(patches) != 1 {
		t.Fatalf("parse patch: %v", err)
	}
	app, _ := newTestModel(t, i18n.LocaleEn)
	p := newProjectUIState(&workspace.Project{ID: "scope"}, nil, editor.DiffSplit, ViewLog, "")
	p.OpID = "op1"
	p.WorkingCopy = &jj.Revision{CommitID: "wcB"}
	p.SelectedCommitID = "logA"
	app.projects[p.ID] = p

	// 仅存在 logA 的选中记录时，WC 统计与批次弹窗必须忽略它。
	app.rememberPartialChange(p, jj.PartialChange{OpID: "op1", CommitID: "logA", Path: "a.txt", Patch: patches[0], Selected: []bool{true}})
	if got := app.partialSelectionCount(p.ID); got != 0 {
		t.Fatalf("logA selection leaked into WC count: got %d", got)
	}
	app.openPartialBatchDialog(p)
	if app.partialDlg.open {
		t.Fatal("logA selection leaked into WC batch dialog")
	}

	// 切换到 wcB 的记录后，即使 Log 仍停留在 logA，WC 统计与批次弹窗也应准确命中 wcB。
	app.rememberPartialChange(p, jj.PartialChange{OpID: "op1", CommitID: "wcB", Path: "a.txt", Patch: patches[0], Selected: []bool{true}})
	if got := app.partialSelectionCount(p.ID); got != 1 {
		t.Fatalf("wcB selection hidden by logA SelectedCommitID: got %d", got)
	}
	app.openPartialBatchDialog(p)
	if !app.partialDlg.open || !app.partialDlg.batch || len(app.partialDlg.changes) != 1 || app.partialDlg.changes[0].CommitID != "wcB" {
		t.Fatalf("unexpected batch dialog state: %+v", app.partialDlg)
	}
}

func TestPartialDualSideCrossHunkAndPerLineDialog(t *testing.T) {
	patchText := strings.Join([]string{
		"diff --git a/notes.txt b/notes.txt",
		"--- a/notes.txt",
		"+++ b/notes.txt",
		"@@ -1,2 +1,2 @@",
		" ctx",
		"-old1",
		"+new1",
		"@@ -10,1 +10,1 @@",
		"-old2",
		"+new2",
		"",
	}, "\n")
	patches, err := editor.ParsePatch(patchText)
	if err != nil || len(patches) != 1 || len(patches[0].Hunks) != 2 {
		t.Fatalf("parse patch: err=%v, patches=%+v", err, patches)
	}
	patch := patches[0]

	// 跨 hunk 范围不再清空结果。
	cross := partialLinesForDiffRange(patch, editor.DiffLineRange{Side: editor.DiffNew, Start: 0, End: 5})
	if !cross[0][2] || !cross[1][1] {
		t.Fatalf("expected cross-hunk selection preserved, got %v", cross)
	}
	// mergePartialDiffRange 合并旧侧与新侧时保留已有选择。
	merged := mergePartialDiffRange(cross, patch, editor.DiffLineRange{Side: editor.DiffOld, Start: 1, End: 1})
	if !merged[0][1] || !merged[0][2] || !merged[1][1] {
		t.Fatalf("expected both old and new selections preserved, got %v", merged)
	}
	// uiapp 与 jj 共用判定口径：纯上下文行不算选中。
	ctxOnly := jj.PartialChange{Path: "notes.txt", Patch: patch, SelectedLines: [][]bool{{true, false, false}, {false, false}}}
	if partialFileHasSelection(ctxOnly) {
		t.Fatal("uiapp partialFileHasSelection must reject context-only selection")
	}

	// 验证 togglePartialLine 会将整块选中展开为逐行选中后再翻转目标行。
	ch := jj.PartialChange{Path: "notes.txt", Patch: patch, Selected: []bool{true, false}}
	if !togglePartialLine(&ch, 0, 2) {
		t.Fatal("togglePartialLine returned false on added line")
	}
	if ch.Selected[0] || !ch.SelectedLines[0][1] || ch.SelectedLines[0][2] {
		t.Fatalf("unexpected state after expanding hunk 0 and toggling line 2: selected=%v lines=%v", ch.Selected, ch.SelectedLines)
	}
	if got := partialHunkCheckState(ch, 0); got != ui.CheckMixed {
		t.Fatalf("hunk 0 check state = %v, want CheckMixed", got)
	}
	if togglePartialLine(&ch, 0, 0) {
		t.Fatal("togglePartialLine must ignore context line")
	}

	// 通过 UI 交互独立选择旧行(-old1)与新行(+new2)并点击加入跨文件选择。
	app, _ := newTestModel(t, i18n.LocaleEn)
	p := newProjectUIState(&workspace.Project{ID: "dlg-lines"}, nil, editor.DiffSplit, ViewWorkingCopy, "")
	p.OpID = "op1"
	p.WorkingCopy = &jj.Revision{CommitID: "wc1", Parents: []string{"p0"}}
	p.Revisions = []jj.Revision{*p.WorkingCopy}
	p.DiffResult = &jj.DiffResult{Patch: patchText}
	p.DiffAnnotations.source = diffAnnotationSource{opID: "op1", afterRev: "wc1", patch: patch}
	app.projects[p.ID] = p

	ui.TakeTurn(t)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			app.renderPreviewPaneEx(p, "p0", "wc1", "notes.txt", false, false, false)
			app.renderPartialDialog()
		})
	}, 1280, 760)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	if err := tt.Click("Select Hunks or Lines…"); err != nil {
		t.Fatal(err)
	}
	if !togglePartialLine(&app.partialDlg.change, 0, 1) || !togglePartialLine(&app.partialDlg.change, 1, 1) {
		t.Fatal("failed to toggle dual-side lines")
	}
	bumpSignal(&app.partialDlg.revSig)
	tt.Frame()
	if !tt.HasText("2 changed lines selected from the Diff") {
		t.Fatalf("expected 2 changed lines label, texts=%v", tt.Texts())
	}
	if err := tt.Click("Keep for Multi-file Action"); err != nil {
		t.Fatal(err)
	}
	saved, ok := app.wcPartialChange(p, "notes.txt")
	if !ok {
		t.Fatalf("expected remembered partial change for notes.txt (open=%v dlg=%+v selections=%+v)", app.partialDlg.open, app.partialDlg.change, app.partialSelections)
	}
	if !saved.SelectedLines[0][1] || saved.SelectedLines[0][2] || saved.SelectedLines[1][0] || !saved.SelectedLines[1][1] {
		t.Fatalf("saved dual-side lines mismatch: %v", saved.SelectedLines)
	}
}

func TestWorkingCopyTreeTriStateAndPartialLabel(t *testing.T) {
	var b strings.Builder
	b.WriteString("diff --git a/src/diff_popout.go b/src/diff_popout.go\n--- a/src/diff_popout.go\n+++ b/src/diff_popout.go\n")
	for i := 0; i < 9; i++ {
		line := i*10 + 1
		fmt.Fprintf(&b, "@@ -%d +%d @@\n-old%d\n+new%d\n", line, line, i, i)
	}
	patches, err := editor.ParsePatch(b.String())
	if err != nil || len(patches) != 1 || len(patches[0].Hunks) != 9 {
		t.Fatalf("parse 9-hunk patch: err=%v patches=%+v", err, patches)
	}

	app, _ := newTestModel(t, i18n.LocaleZhHans)
	p := newProjectUIState(&workspace.Project{ID: "wc-tree"}, nil, editor.DiffSplit, ViewWorkingCopy, "")
	p.OpID = "op1"
	p.WorkingCopy = &jj.Revision{CommitID: "wc1", ChangeID: "chg1", Parents: []string{"p0"}}
	p.WCFiles = []jj.ChangedFile{
		{Path: "src/console.go", Status: "M"},
		{Path: "src/diff_popout.go", Status: "M"},
		{Path: "src/doctor.go", Status: "M"},
	}
	p.WCFileTreeData = buildFileTree(p.WCFiles)
	openAllTreeDirs(ensureSet(&p.WCFileTreeOpen), p.WCFileTreeData)
	p.syncWCCheckboxes(p.WCFiles)
	app.projects[p.ID] = p

	selected := make([]bool, 9)
	selected[0], selected[2], selected[5] = true, true, true
	app.rememberPartialChange(p, jj.PartialChange{
		OpID:     "op1",
		CommitID: "wc1",
		Path:     "src/diff_popout.go",
		Patch:    patches[0],
		Selected: selected,
	})

	ui.TakeTurn(t)
	tt := ui.NewTester(func() {
		ui.DynamicOn(app.localeSig.Get, func(_ string) { app.renderWorkingCopyView(p) })
	}, 1100, 760)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	if !tt.HasText("9 个中的 3 个发生更改") {
		t.Fatalf("expected zh-Hans partial count label, texts=%v", tt.Texts())
	}
	if got := p.WCFileTreeData.checkStateUnder("src", func(path string) ui.CheckState { return app.wcFileCheckState(p, path).state }); got != ui.CheckMixed {
		t.Fatalf("src dir state = %v, want CheckMixed", got)
	}

	app.setLocale(i18n.LocaleEn)
	tt.Frame()
	if !tt.HasText("3 of 9 changes") {
		t.Fatalf("expected en partial count label, texts=%v", tt.Texts())
	}

	// 将部分选中文件切为整文件勾选，应清除 partial entry 并变成 CheckOn。
	app.setWCFileChecked(p, "src/diff_popout.go", true)
	tt.Frame()
	if _, ok := app.wcPartialChange(p, "src/diff_popout.go"); ok {
		t.Fatal("expected partial entry removed after whole-file check")
	}
	if st := app.wcFileCheckState(p, "src/diff_popout.go"); st.state != ui.CheckOn || st.partial {
		t.Fatalf("file state after whole-file check = %+v, want CheckOn", st)
	}
	if tt.HasText("3 of 9 changes") {
		t.Fatal("partial label remained visible after whole-file check")
	}

	// 重新添加部分选中后点击 Clear 应同时清空整文件与部分选中。
	app.rememberPartialChange(p, jj.PartialChange{
		OpID:     "op1",
		CommitID: "wc1",
		Path:     "src/diff_popout.go",
		Patch:    patches[0],
		Selected: selected,
	})
	tt.Frame()
	if err := tt.Click("Clear"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := app.wcSelectionSummary(p).allPaths(); len(got) != 0 {
		t.Fatalf("expected Clear to remove all whole and partial selections, got %v", got)
	}
}

func TestExecCommitWithPartialAndFullFiles_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createNamedTestRepo(t, "partial-commit", "base wip")
	runner := jj.NewExecRunner("jj")
	client := jj.NewClient(dir, runner)
	ctx := t.Context()
	middle := strings.Repeat("middle\n", 16)
	writeFile := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("a.txt", "first\n"+middle+"last\n")
	writeFile("b.txt", "b base\n")
	res := runner.Run(ctx, jj.RunRequest{Dir: dir, Args: []string{"commit", "-m", "base"}})
	if res.ExitCode != 0 {
		t.Fatalf("base commit failed: %s", res.Stderr)
	}
	writeFile("a.txt", "first changed\n"+middle+"last changed\n")
	writeFile("b.txt", "b modified\n")
	writeFile("added.txt", "brand new\n")

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && p.WorkingCopy != nil && len(p.WCFiles) == 3
	})
	p := app.activeProject()
	diff, err := client.DiffSingleFileGit(ctx, p.OpID, p.WorkingCopy.CommitID, "a.txt", 0)
	if err != nil {
		t.Fatal(err)
	}
	patches, err := editor.ParsePatch(diff.Patch)
	if err != nil || len(patches) != 1 || len(patches[0].Hunks) != 2 {
		t.Fatalf("parse a.txt patch: err=%v patches=%+v", err, patches)
	}
	// a.txt 仅选中第 0 个 hunk；added.txt 整文件勾选；b.txt 不勾选。
	app.rememberPartialChange(p, jj.PartialChange{
		OpID:     p.OpID,
		CommitID: p.WorkingCopy.CommitID,
		Path:     "a.txt",
		Patch:    patches[0],
		Selected: []bool{true, false},
	})
	app.setWCFileChecked(p, "added.txt", true)

	app.execCommit(p, "feat: mixed partial commit")
	waitUntil(t, tt, q, "mixed partial commit done", func() bool {
		return !p.Loading && len(p.WCFiles) == 2 && p.StatusErr == ""
	})

	op, err := client.CurrentOpID(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	assertFile := func(rev, name, want string) {
		t.Helper()
		got, err := client.FileShowBytes(ctx, op, rev, name, 0)
		if err != nil || string(got.Data) != want {
			t.Fatalf("%s %s = %q (err=%v), want %q", rev, name, string(got.Data), err, want)
		}
	}
	assertFile("@-", "a.txt", "first changed\n"+middle+"last\n")
	assertFile("@-", "added.txt", "brand new\n")
	assertFile("@-", "b.txt", "b base\n")
	assertFile("@", "a.txt", "first changed\n"+middle+"last changed\n")
	assertFile("@", "b.txt", "b modified\n")

	msgRes := runner.Run(ctx, jj.RunRequest{Dir: dir, Args: []string{"log", "--no-graph", "-r", "@-", "-T", "description.first_line()"}})
	if msgRes.ExitCode != 0 || strings.TrimSpace(msgRes.Stdout) != "feat: mixed partial commit" {
		t.Fatalf("committed description = %q (err=%s)", msgRes.Stdout, msgRes.Stderr)
	}
}
