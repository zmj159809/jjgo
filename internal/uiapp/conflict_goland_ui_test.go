package uiapp

import (
	"context"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/theme"
	"jjgo/internal/workspace"
)

const (
	golandTestCommit = "0123456789abcdef0123456789abcdef01234567"
	golandTestChange = "wqwwtmlppkwl"
	golandRenderEnv  = "JJGO_RENDER_CONFLICT_GOLAND_DIR"
)

func newGolandConflictTestApp(t *testing.T, locale, themeID string, dark bool, files []jj.ConflictEntry, selected int, doc *conflictDocument) (*App, *ProjectUIState) {
	t.Helper()
	cfg := config.DefaultConfig()
	cfg.Locale = locale
	cfg.ThemeID = themeID
	a := NewApp(Options{Config: cfg, Translator: i18n.NewTranslator(locale)})
	t.Cleanup(a.Close)

	entry := config.ProjectEntry{ID: "goland-" + t.Name(), Name: "goland", Path: t.TempDir()}
	p := newProjectUIState(workspace.NewProject(entry, nil), nil, editor.DiffSplit, ViewConflict, themeID)
	a.projects[p.ID] = p
	a.setProjectOrder([]string{p.ID})
	a.setActiveProjectID(p.ID)

	if doc != nil && selected >= 0 && selected < len(files) {
		doc.filePath = files[selected].Path
		doc.applyEntryMeta(files[selected])
	}
	errMsg := ""
	if selected >= 0 && selected < len(files) && !files[selected].Manual {
		errMsg = a.tr.Tf("conflict.unsupportedDetail", files[selected].DescribeConflict())
	}
	p.ConflictUI = conflictUIState{
		rev:              jj.Revision{CommitID: golandTestCommit, ChangeID: golandTestChange},
		head:             jj.ConflictHead{Commit: golandTestCommit, Change: golandTestChange},
		files:            files,
		selected:         selected,
		block:            0,
		doc:              doc,
		loaded:           true,
		err:              errMsg,
		resolvedFiles:    []string{"src/done.go"},
		resolvedChangeID: golandTestChange,
		fileTreeRow:      -1,
		fileFlatRow:      -1,
	}
	a.theme = theme.Resolve(themeID, dark)
	return a, p
}

func maybeExportConflictPNG(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := strings.TrimSpace(os.Getenv(golandRenderEnv))
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	if err := png.Encode(f, tt.Image()); err != nil {
		_ = f.Close()
		t.Fatalf("encode %s: %v", path, err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close %s: %v", path, err)
	}
}

func sampleModDelSnapshot() string {
	return strings.Join([]string{
		"<<<<<<< conflict 1 of 1",
		"+++++++ side #1 (feat-refactor)",
		"package auth",
		"",
		"func VerifyToken(tok string) bool {",
		"\treturn len(tok) > 16",
		"}",
		"------- base",
		"package auth",
		"",
		"func VerifyToken(tok string) bool {",
		"\treturn tok != \"\"",
		"}",
		"+++++++ side #2 (cleanup-old)",
		">>>>>>> conflict 1 of 1 ends",
		"",
	}, "\n")
}

func sampleThreeSidedSnapshot() string {
	return strings.Join([]string{
		"#!/bin/sh",
		"<<<<<<< conflict 1 of 1",
		"+++++++ side #1 (main)",
		"echo \"mode=main\"",
		"TIMEOUT=30",
		"------- base",
		"echo \"mode=base\"",
		"TIMEOUT=10",
		"+++++++ side #2 (feat-alpha)",
		"echo \"mode=alpha\"",
		"TIMEOUT=20",
		"------- base",
		"echo \"mode=base\"",
		"TIMEOUT=10",
		"+++++++ side #3 (feat-beta) (no terminating newline)",
		"echo \"mode=beta\"",
		"TIMEOUT=60",
		">>>>>>> conflict 1 of 1 ends",
		"",
	}, "\n")
}

func sampleAddAddSnapshot() string {
	return strings.Join([]string{
		"<<<<<<< conflict 1 of 1",
		"+++++++ side #1 (feat-a)",
		"alpha=1",
		"------- base",
		"+++++++ side #2 (feat-b)",
		"beta=2",
		">>>>>>> conflict 1 of 1 ends",
		"",
	}, "\n")
}

func sampleGoLandFiles() []jj.ConflictEntry {
	return []jj.ConflictEntry{
		{
			Path:    "src/auth/token.go",
			Manual:  true,
			Kind:    jj.ConflictModifyDelete,
			Added:   []string{"file", "absent"},
			Removed: []string{"file"},
		},
		{
			Path:            "scripts/deploy.sh",
			Manual:          true,
			Kind:            jj.ConflictMultiSided,
			Added:           []string{"file+x", "file", "file"},
			Removed:         []string{"file", "file"},
			HasExecMismatch: true,
		},
		{
			Path:    "config/app.env",
			Manual:  true,
			Kind:    jj.ConflictAddAdd,
			Added:   []string{"file", "file"},
			Removed: []string{"absent"},
		},
		{
			Path:    "links/latest",
			Manual:  false,
			Kind:    jj.ConflictUnsupported,
			Added:   []string{"symlink", "file"},
			Removed: []string{"file"},
		},
	}
}

func TestConflictModifyDeleteCardAndSwitchTo3Way(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	d, err := parseConflictDocument(sampleModDelSnapshot())
	if err != nil {
		t.Fatalf("parse mod/del snapshot: %v", err)
	}
	files := sampleGoLandFiles()
	a, p := newGolandConflictTestApp(t, i18n.LocaleZhHans, theme.ThemeJetBrainsDark, true, files, 0, d)

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(&a.theme.UI)
		a.renderConflictView(p)
	}, 1280, 780)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.Frame()
	tt.Frame()
	assertNonFlatImage(t, tt.Image(), "conflict mod/del card")

	for _, want := range []string{
		a.tr.T("conflict.keepPresent"),
		a.tr.T("conflict.acceptDelete"),
		a.tr.T("conflict.openIn3Way"),
		a.tr.T("conflict.external"),
		a.tr.T("conflict.absentSide"),
		"Mod/Del",
		"add=file,absent rem=file",
	} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in mod/del card, texts=%q", want, tt.Texts())
		}
	}
	maybeExportConflictPNG(t, tt, "conflict-moddel-zh.png")

	// 点击“在三栏中编辑合并”切入三栏视图。
	if err := tt.Click(a.tr.T("conflict.openIn3Way")); err != nil {
		t.Fatalf("click openIn3Way: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !d.modifyDeleteShowMerge {
		t.Fatal("expected modifyDeleteShowMerge=true after click")
	}
	if !tt.HasText(a.tr.T("conflict.result")) || !tt.HasText(a.tr.T("conflict.acceptleft")) {
		t.Fatalf("expected 3-way merge toolbar after switching, texts=%q", tt.Texts())
	}
	maybeExportConflictPNG(t, tt, "conflict-moddel-3way-zh.png")
}

func TestConflictMultiSidedSideTabsUseBaseAndExecToggle(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	d, err := parseConflictDocument(sampleThreeSidedSnapshot())
	if err != nil {
		t.Fatalf("parse 3-sided snapshot: %v", err)
	}
	files := sampleGoLandFiles()
	a, p := newGolandConflictTestApp(t, i18n.LocaleZhHans, theme.ThemeJetBrainsDark, true, files, 1, d)

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(&a.theme.UI)
		a.renderConflictView(p)
	}, 1280, 780)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.Frame()
	tt.Frame()
	assertNonFlatImage(t, tt.Image(), "conflict 3-sided view")

	// 验证隐藏有歧义的 :ours/:theirs 按钮，展示 3-sided / No EOL / +x 徽标与“直接保留基线”按钮。
	if tt.HasText(a.tr.T("conflict.ours")) || tt.HasText(a.tr.T("conflict.theirs")) {
		t.Fatalf("expected :ours/:theirs hidden for 3-sided conflict, texts=%q", tt.Texts())
	}
	for _, want := range []string{
		"3-sided",
		"No EOL",
		"+x",
		a.tr.T("conflict.useBase"),
		a.tr.T("conflict.useBaseAll"),
		a.tr.T("conflict.execToggle"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in 3-sided view, texts=%q", want, tt.Texts())
		}
	}
	maybeExportConflictPNG(t, tt, "conflict-multisided-zh.png")

	// 点击左栏来源 tab 切换到第 2 侧（索引 1）。
	side2Label := conflictShortSideLabel(a.tr, d.sideLabels, 1)
	if err := tt.Click(side2Label); err != nil {
		t.Fatalf("click side 2 tab %q: %v", side2Label, err)
	}
	tt.Frame()
	tt.Frame()
	if d.blocks[0].leftSideIdx != 1 {
		t.Fatalf("leftSideIdx = %d, want 1", d.blocks[0].leftSideIdx)
	}

	// 点击“直接保留基线”，结果文本回到基线且冲突块标记为 done。
	if err := tt.Click(a.tr.T("conflict.useBase")); err != nil {
		t.Fatalf("click useBase: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !d.blocks[0].done {
		t.Fatal("expected block 0 marked done after clicking Use Base")
	}
	wantBadge := a.tr.Tf("conflict.position", 1, 1, 0) + " ✓"
	if !tt.HasText(wantBadge) {
		t.Fatalf("expected updated block badge %q after Use Base, texts=%q", wantBadge, tt.Texts())
	}
	got := bufferText(d.blocks[0].result.Buffer)
	want := d.blocks[0].baseChoiceText()
	if got != want {
		t.Fatalf("block 0 result = %q, want base %q", got, want)
	}
	maybeExportConflictPNG(t, tt, "conflict-multisided-base-zh.png")
}

func TestConflictSidebarBadgesAndUnsupportedDetail(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	files := sampleGoLandFiles()
	d, err := parseConflictDocument(sampleAddAddSnapshot())
	if err != nil {
		t.Fatalf("parse add/add snapshot: %v", err)
	}
	a, p := newGolandConflictTestApp(t, i18n.LocaleZhHans, theme.ThemeJetBrainsDark, true, files, 3, d)
	p.ConflictUI.doc = nil

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(&a.theme.UI)
		a.renderConflictView(p)
	}, 1280, 780)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.Frame()
	tt.Frame()
	assertNonFlatImage(t, tt.Image(), "conflict sidebar badges and unsupported")

	for _, want := range []string{
		"Add/Add",
		"Mod/Del",
		"3-sided",
		"unsupported",
		"add=symlink,file",
	} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in sidebar/unsupported view, texts=%q", want, tt.Texts())
		}
	}
	cache := p.ConflictUI.ensureConflictSidebarCache()
	it, ok := cache.byPath["links/latest"]
	if !ok {
		t.Fatal("missing links/latest in sidebar cache")
	}
	if !strings.Contains(it.detail, "add=symlink,file") {
		t.Fatalf("sidebar item detail = %q, want add=symlink,file", it.detail)
	}
	// 确认侧栏提示文本也包含精确构成信息。
	expectedErr := a.tr.Tf("conflict.unsupportedDetail", "add=symlink,file rem=file")
	if p.ConflictUI.err != expectedErr {
		t.Fatalf("err = %q, want %q", p.ConflictUI.err, expectedErr)
	}
	maybeExportConflictPNG(t, tt, "conflict-unsupported-zh.png")

	// 顺带验证 Add/Add 主视图也展示 Add/Add 徽标。
	p.ConflictUI.selected = 2
	p.ConflictUI.doc = d
	p.ConflictUI.err = ""
	d.filePath = files[2].Path
	d.applyEntryMeta(files[2])
	tt.Frame()
	if !tt.HasText("Add/Add") {
		t.Fatalf("expected Add/Add badge in add/add conflict view, texts=%q", tt.Texts())
	}
}

type fakeConflictRunner struct {
	fn func(ctx context.Context, req jj.RunRequest) jj.RunResult
}

func (f fakeConflictRunner) Run(ctx context.Context, req jj.RunRequest) jj.RunResult {
	return f.fn(ctx, req)
}

func setupAsyncConflictProject(t *testing.T, root string, runner jj.Runner, files []jj.ConflictEntry, selected int, doc *conflictDocument) (*App, *ProjectUIState, *ui.Tester, *uiQueue) {
	t.Helper()
	a, tt, q := newTestApp(t, i18n.LocaleZhHans)
	entry := config.ProjectEntry{ID: "async-" + t.Name(), Name: "async", Path: root}
	p := newProjectUIState(workspace.NewProject(entry, runner), nil, editor.DiffSplit, ViewConflict, theme.ThemeJetBrainsDark)
	a.projects[p.ID] = p
	a.setProjectOrder([]string{p.ID})
	a.setActiveProjectID(p.ID)
	if doc != nil && selected >= 0 && selected < len(files) {
		doc.filePath = files[selected].Path
		doc.applyEntryMeta(files[selected])
	}
	p.ConflictUI = conflictUIState{
		rev:              jj.Revision{CommitID: golandTestCommit, ChangeID: golandTestChange},
		head:             jj.ConflictHead{Commit: golandTestCommit, Change: golandTestChange},
		files:            files,
		selected:         selected,
		block:            0,
		doc:              doc,
		loaded:           true,
		resolvedChangeID: golandTestChange,
		fileTreeRow:      -1,
		fileFlatRow:      -1,
	}
	return a, p, tt, q
}

func TestConflictSetFileExecutableFailureReconcilesHeadAndOriginal(t *testing.T) {
	t.Parallel()
	const updatedCommit = "fedcba9876543210fedcba9876543210fedcba98"
	root := t.TempDir()
	rel := "scripts/deploy.sh"
	fullPath := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
		t.Fatal(err)
	}
	original := "conflict-original\n"
	if err := os.WriteFile(fullPath, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}

	d, err := parseConflictDocument(sampleThreeSidedSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	d.original = original
	d.acceptAllBase()
	wantText, err := d.resultText()
	if err != nil {
		t.Fatal(err)
	}

	var headCalls atomic.Int32
	runner := fakeConflictRunner{fn: func(_ context.Context, req jj.RunRequest) jj.RunResult {
		if len(req.Args) >= 2 && req.Args[0] == "log" {
			if headCalls.Add(1) == 1 {
				return jj.RunResult{Stdout: golandTestCommit + " " + golandTestChange + "\n"}
			}
			return jj.RunResult{Stdout: updatedCommit + " " + golandTestChange + "\n"}
		}
		if len(req.Args) >= 2 && req.Args[0] == "file" && req.Args[1] == "chmod" {
			return jj.RunResult{ExitCode: 1, Stderr: "chmod failed", Err: errors.New("chmod failed")}
		}
		return jj.RunResult{ExitCode: 1, Err: errors.New("unexpected command")}
	}}
	files := []jj.ConflictEntry{{
		Path:            rel,
		Manual:          true,
		Kind:            jj.ConflictMultiSided,
		Added:           []string{"file+x", "file", "file"},
		Removed:         []string{"file", "file"},
		HasExecMismatch: true,
	}}
	a, p, tt, q := setupAsyncConflictProject(t, root, runner, files, 0, d)
	a.finishConflictFile(p, "manual")
	waitUntil(t, tt, q, "chmod failure settled", func() bool { return !p.ConflictUI.busy })

	if !strings.Contains(p.ConflictUI.err, "chmod failed") {
		t.Fatalf("err = %q, want chmod failed", p.ConflictUI.err)
	}
	if p.ConflictUI.head.Commit != updatedCommit || p.ConflictUI.rev.CommitID != updatedCommit {
		t.Fatalf("head/rev not updated after chmod failure: head=%+v rev=%s", p.ConflictUI.head, p.ConflictUI.rev.CommitID)
	}
	if p.ConflictUI.doc == nil || p.ConflictUI.doc.original != wantText {
		t.Fatalf("doc.original not updated to written text after chmod failure: got=%v want=%q", p.ConflictUI.doc, wantText)
	}
}

func TestConflictFinishDeleteVerifyFailureClearsDoc(t *testing.T) {
	t.Parallel()
	const updatedCommit = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	root := t.TempDir()
	rel := "src/auth/token.go"
	fullPath := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
		t.Fatal(err)
	}
	original := "conflict-original\n"
	if err := os.WriteFile(fullPath, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}

	d, err := parseConflictDocument(sampleModDelSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	d.original = original

	var headCalls atomic.Int32
	runner := fakeConflictRunner{fn: func(_ context.Context, req jj.RunRequest) jj.RunResult {
		if len(req.Args) >= 2 && req.Args[0] == "log" {
			if headCalls.Add(1) == 1 {
				return jj.RunResult{Stdout: golandTestCommit + " " + golandTestChange + "\n"}
			}
			return jj.RunResult{Stdout: updatedCommit + " " + golandTestChange + "\n"}
		}
		if len(req.Args) >= 2 && req.Args[0] == "file" && req.Args[1] == "list" {
			return jj.RunResult{Stdout: "\"src/auth/token.go\"\tfile,absent\tfile\n"}
		}
		return jj.RunResult{ExitCode: 1, Err: errors.New("unexpected command")}
	}}
	files := []jj.ConflictEntry{{
		Path:    rel,
		Manual:  true,
		Kind:    jj.ConflictModifyDelete,
		Added:   []string{"file", "absent"},
		Removed: []string{"file"},
	}}
	a, p, tt, q := setupAsyncConflictProject(t, root, runner, files, 0, d)
	a.finishConflictDelete(p)
	waitUntil(t, tt, q, "delete verify failure settled", func() bool { return !p.ConflictUI.busy })

	if _, statErr := os.Stat(fullPath); !os.IsNotExist(statErr) {
		t.Fatalf("expected %s deleted on disk, statErr=%v", fullPath, statErr)
	}
	if p.ConflictUI.doc != nil {
		t.Fatal("expected s.doc cleared after post-remove verify failure")
	}
	if p.ConflictUI.head.Commit != updatedCommit || p.ConflictUI.rev.CommitID != updatedCommit {
		t.Fatalf("expected head/rev reconciled after post-remove verify failure: head=%+v rev=%s", p.ConflictUI.head, p.ConflictUI.rev.CommitID)
	}
	if !strings.Contains(p.ConflictUI.err, rel) {
		t.Fatalf("expected verify error mentioning %s, got %q", rel, p.ConflictUI.err)
	}
}

func TestConflictUseBaseAllClearsEditedCommonLines(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	d, err := parseConflictDocument(sampleThreeSidedSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	files := sampleGoLandFiles()
	a, p := newGolandConflictTestApp(t, i18n.LocaleZhHans, theme.ThemeJetBrainsDark, true, files, 1, d)

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(&a.theme.UI)
		a.renderConflictView(p)
	}, 1280, 780)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.Frame()
	tt.Frame()

	// 编辑公共首行，使 d.fullResultEdited 为 true。
	resBuf := d.mergeState.resultEd.Buffer
	resBuf.Edit(editor.Edit{Start: 0, End: len("#!/bin/sh"), Text: "#!/usr/bin/env sh"})
	tt.Frame()
	if !d.fullResultEdited {
		t.Fatal("expected fullResultEdited after editing common line")
	}

	if err := tt.Click(a.tr.T("conflict.useBaseAll")); err != nil {
		t.Fatalf("click useBaseAll: %v", err)
	}
	tt.Frame()
	tt.Frame()

	want, err := d.resultText()
	if err != nil {
		t.Fatalf("resultText: %v", err)
	}
	got := bufferText(d.mergeState.resultEd.Buffer)
	if got != want {
		t.Fatalf("resultEd buffer = %q, want %q", got, want)
	}
	if strings.Contains(got, "/usr/bin/env sh") {
		t.Fatalf("edited common line leaked into resultEd after useBaseAll: %q", got)
	}
}

func TestConflictMultiSidedTabClickSwapsInsteadOfSameSide(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	d, err := parseConflictDocument(sampleThreeSidedSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	files := sampleGoLandFiles()
	a, p := newGolandConflictTestApp(t, i18n.LocaleZhHans, theme.ThemeJetBrainsDark, true, files, 1, d)

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(&a.theme.UI)
		a.renderConflictView(p)
	}, 1280, 780)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.Frame()
	tt.Frame()

	if d.blocks[0].leftSideIdx != 0 || d.blocks[0].rightSideIdx != 2 {
		t.Fatalf("initial sides = (%d,%d), want (0,2)", d.blocks[0].leftSideIdx, d.blocks[0].rightSideIdx)
	}
	// 在左栏 tab 组点击右栏当前激活的第 3 侧，应交换为 (2,0) 而非 (2,2)。
	side3Label := conflictShortSideLabel(a.tr, d.sideLabels, 2)
	if err := tt.Click(side3Label); err != nil {
		t.Fatalf("click side 3 tab %q: %v", side3Label, err)
	}
	tt.Frame()
	tt.Frame()
	if d.blocks[0].leftSideIdx != 2 || d.blocks[0].rightSideIdx != 0 {
		t.Fatalf("sides after clicking opposite active side = (%d,%d), want (2,0)", d.blocks[0].leftSideIdx, d.blocks[0].rightSideIdx)
	}
}

func TestConflictEmptyModDelFailureKeepsCardClean(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	emptyModDel := strings.Join([]string{
		"<<<<<<< conflict 1 of 1",
		"+++++++ side #1 (deleted-here)",
		"------- base",
		"old",
		"+++++++ side #2 (emptied-here)",
		">>>>>>> conflict 1 of 1 ends",
		"",
	}, "\n")
	d, err := parseConflictDocument(emptyModDel)
	if err != nil {
		t.Fatalf("parse empty mod/del: %v", err)
	}
	files := []jj.ConflictEntry{{
		Path:    "empty.txt",
		Manual:  true,
		Kind:    jj.ConflictModifyDelete,
		Added:   []string{"absent", "file"},
		Removed: []string{"file"},
	}}
	runner := fakeConflictRunner{fn: func(_ context.Context, _ jj.RunRequest) jj.RunResult {
		return jj.RunResult{ExitCode: 1, Stderr: "head check failed", Err: errors.New("head check failed")}
	}}
	a, p, tt, q := setupAsyncConflictProject(t, t.TempDir(), runner, files, 0, d)
	if got := d.presentSideIdx(); got != 1 {
		t.Fatalf("presentSideIdx = %d, want 1 for add=absent,file with empty present file", got)
	}

	view := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(&a.theme.UI)
		a.renderConflictView(p)
	}, 1280, 780)
	defer view.Close()
	defer assertCleanReactivity(t, view)
	view.Frame()
	view.Frame()
	if err := view.Click(a.tr.T("conflict.keepPresent")); err != nil {
		t.Fatalf("click keepPresent: %v", err)
	}
	waitUntil(t, tt, q, "keepPresent failure settled", func() bool { return !p.ConflictUI.busy })
	if p.ConflictUI.err == "" {
		t.Fatal("expected error on simulated ConflictHead failure")
	}
	if d.dirty() || d.blocks[0].done {
		t.Fatalf("expected mod/del card to stay clean after save failure, dirty=%v done=%v", d.dirty(), d.blocks[0].done)
	}
}

func TestEmptyModifyDeleteSnapshotFallback(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	entry := jj.ConflictEntry{
		Path:    "empty_mod_del.txt",
		Manual:  true,
		Kind:    jj.ConflictModifyDelete,
		Added:   []string{"absent", "file"},
		Removed: []string{"file"},
	}
	d, err := parseConflictDocumentForEntry("", entry)
	if err != nil {
		t.Fatalf("parseConflictDocumentForEntry empty mod/del: %v", err)
	}
	if !d.isModifyDelete() || d.presentSideIdx() != 1 {
		t.Fatalf("got isModifyDelete=%v presentSideIdx=%d, want true, 1", d.isModifyDelete(), d.presentSideIdx())
	}

	a, p, _, _ := setupAsyncConflictProject(t, t.TempDir(), fakeConflictRunner{}, []jj.ConflictEntry{entry}, 0, d)
	view := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(&a.theme.UI)
		a.renderConflictView(p)
	}, 1280, 780)
	defer view.Close()
	defer assertCleanReactivity(t, view)
	view.Frame()
	for _, key := range []string{"conflict.keepPresent", "conflict.acceptDelete", "conflict.openIn3Way", "conflict.external"} {
		if _, ok := view.Find(a.tr.T(key)); !ok {
			t.Fatalf("expected button %q (%s) on empty mod/del card", a.tr.T(key), key)
		}
	}

	// d == nil 且存在解析错误时，仍须显示兜底卡片和外部合并工具按钮。
	p.ConflictUI.doc = nil
	p.ConflictUI.err = "parse failed"
	view.Frame()
	if _, ok := view.Find(a.tr.T("conflict.external")); !ok {
		t.Fatalf("expected fallback external tool button when doc is nil and err is set")
	}
}

func TestConflictModDelBackToDecisionCard(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	root := t.TempDir()
	entry := jj.ConflictEntry{
		Path:    "empty_mod_del.txt",
		Manual:  true,
		Kind:    jj.ConflictModifyDelete,
		Added:   []string{"absent", "file"},
		Removed: []string{"file"},
	}
	if err := os.WriteFile(filepath.Join(root, entry.Path), nil, 0600); err != nil {
		t.Fatal(err)
	}
	d, err := parseConflictDocumentForEntry("", entry)
	if err != nil {
		t.Fatalf("parseConflictDocumentForEntry empty mod/del: %v", err)
	}
	runner := fakeConflictRunner{fn: func(_ context.Context, req jj.RunRequest) jj.RunResult {
		if len(req.Args) > 0 && req.Args[0] == "log" {
			return jj.RunResult{Stdout: golandTestCommit + " " + golandTestChange + "\n"}
		}
		if strings.Contains(strings.Join(req.Args, " "), "file show") {
			return jj.RunResult{Stdout: ""}
		}
		return jj.RunResult{ExitCode: 1, Stderr: "unexpected args", Err: errors.New("unexpected args")}
	}}
	a, p, tt, q := setupAsyncConflictProject(t, root, runner, []jj.ConflictEntry{entry}, 0, d)
	a.theme = theme.Resolve(theme.ThemeJetBrainsLight, false)

	view := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(&a.theme.UI)
		a.renderConflictView(p)
		a.renderDialogs()
	}, 1280, 780)
	defer view.Close()
	defer assertCleanReactivity(t, view)
	view.Frame()
	view.Frame()

	// 1. 进入三栏视图后，无草稿点击「返回决策卡片」直接回到卡片且不弹窗。
	if err := view.Click(a.tr.T("conflict.openIn3Way")); err != nil {
		t.Fatalf("click openIn3Way: %v", err)
	}
	view.Frame()
	view.Frame()
	if !d.modifyDeleteShowMerge {
		t.Fatal("expected modifyDeleteShowMerge=true after clicking openIn3Way")
	}
	maybeExportConflictPNG(t, view, "conflict-moddel-3way-back-light.png")

	if err := view.Click(a.tr.T("conflict.backToModDel")); err != nil {
		t.Fatalf("click backToModDel (clean): %v", err)
	}
	view.Frame()
	view.Frame()
	if d.modifyDeleteShowMerge || a.confirmDlg.Open {
		t.Fatalf("expected immediate return without confirm dialog when clean, showMerge=%v confirmOpen=%v", d.modifyDeleteShowMerge, a.confirmDlg.Open)
	}

	// 2. 再次进入三栏并产生草稿编辑后，点击「返回决策卡片」应弹出确认框。
	if err := view.Click(a.tr.T("conflict.openIn3Way")); err != nil {
		t.Fatalf("click openIn3Way again: %v", err)
	}
	view.Frame()
	view.Frame()
	d.mergeState.resultEd.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "draft edit\n"})
	view.Frame()
	if !d.dirty() {
		t.Fatal("expected document to be dirty after editing result buffer")
	}
	if err := view.Click(a.tr.T("conflict.backToModDel")); err != nil {
		t.Fatalf("click backToModDel (dirty): %v", err)
	}
	view.Frame()
	view.Frame()
	if !a.confirmDlg.Open || !d.modifyDeleteShowMerge {
		t.Fatalf("expected confirm dialog open and stay in 3-way view, confirmOpen=%v showMerge=%v", a.confirmDlg.Open, d.modifyDeleteShowMerge)
	}
	if !view.HasText(a.tr.T("conflict.backToModDelConfirmTitle")) || !view.HasText(a.tr.T("conflict.backToModDelConfirmWarn")) {
		t.Fatalf("expected discard-draft warning copy in confirm dialog, texts=%q", view.Texts())
	}
	view.Advance(300 * time.Millisecond)
	view.Frame()
	maybeExportConflictPNG(t, view, "conflict-moddel-back-confirm-light.png")

	// 3. 取消后应停留在三栏视图并保留草稿。
	if err := view.Click(a.tr.T("dialog.cancel")); err != nil {
		t.Fatalf("click cancel: %v", err)
	}
	view.Frame()
	view.Frame()
	if a.confirmDlg.Open || !d.modifyDeleteShowMerge || !d.dirty() {
		t.Fatalf("expected cancel to keep draft and 3-way view, confirmOpen=%v showMerge=%v dirty=%v", a.confirmDlg.Open, d.modifyDeleteShowMerge, d.dirty())
	}

	// 4. 再次点击并确认后应丢弃草稿并回到决策卡片。
	if err := view.Click(a.tr.T("conflict.backToModDel")); err != nil {
		t.Fatalf("click backToModDel again: %v", err)
	}
	view.Frame()
	view.Frame()
	if err := view.Click(a.tr.T("dialog.confirm")); err != nil {
		t.Fatalf("click confirm: %v", err)
	}
	waitUntil(t, tt, q, "discard and return settled", func() bool {
		return !p.ConflictUI.busy && p.ConflictUI.doc != d
	})
	view.Frame()
	view.Frame()
	if p.ConflictUI.doc == nil {
		t.Fatalf("expected reloaded document after confirm, err=%q", p.ConflictUI.err)
	}
	if p.ConflictUI.doc.modifyDeleteShowMerge || p.ConflictUI.doc.dirty() {
		t.Fatalf("expected clean decision card after confirm, showMerge=%v dirty=%v", p.ConflictUI.doc.modifyDeleteShowMerge, p.ConflictUI.doc.dirty())
	}
	maybeExportConflictPNG(t, view, "conflict-moddel-returned-light.png")
}
