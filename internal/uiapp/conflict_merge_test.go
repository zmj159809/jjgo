package uiapp

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/theme"
	"jjgo/internal/workspace"
)

func buildSampleConflictSnapshot() string {
	var b strings.Builder
	b.WriteString("package server\n\n")
	b.WriteString("import (\n\t\"fmt\"\n\t\"net/http\"\n\t\"time\"\n)\n\n")
	b.WriteString("type Config struct {\n")
	b.WriteString("<<<<<<< conflict 1 of 2\n")
	b.WriteString("+++++++ left\n")
	b.WriteString("\tHost    string\n")
	b.WriteString("\tPort    int\n")
	b.WriteString("\tReadTO  time.Duration\n")
	b.WriteString("------- base\n")
	b.WriteString("\tHost string\n")
	b.WriteString("\tPort int\n")
	b.WriteString("+++++++ right\n")
	b.WriteString("\tHost     string\n")
	b.WriteString("\tPort     int\n")
	b.WriteString("\tWriteTO  time.Duration\n")
	b.WriteString("\tMaxConns int\n")
	b.WriteString(">>>>>>> conflict 1 of 2 ends\n")
	b.WriteString("}\n\n")
	for i := 1; i <= 12; i++ {
		fmt.Fprintf(&b, "func helper%02d() int { return %d }\n", i, i)
	}
	b.WriteString("\nfunc Start(cfg Config) error {\n")
	b.WriteString("<<<<<<< conflict 2 of 2\n")
	b.WriteString("+++++++ left\n")
	b.WriteString("\taddr := fmt.Sprintf(\"%s:%d\", cfg.Host, cfg.Port)\n")
	b.WriteString("\tsrv := &http.Server{Addr: addr, ReadTimeout: cfg.ReadTO}\n")
	b.WriteString("------- base\n")
	b.WriteString("\taddr := fmt.Sprintf(\"%s:%d\", cfg.Host, cfg.Port)\n")
	b.WriteString("\tsrv := &http.Server{Addr: addr}\n")
	b.WriteString("+++++++ right\n")
	b.WriteString("\taddr := fmt.Sprintf(\"%s:%d\", cfg.Host, cfg.Port)\n")
	b.WriteString("\tsrv := &http.Server{Addr: addr, WriteTimeout: cfg.WriteTO}\n")
	b.WriteString("\tif cfg.MaxConns <= 0 {\n\t\treturn fmt.Errorf(\"invalid max conns\")\n\t}\n")
	b.WriteString(">>>>>>> conflict 2 of 2 ends\n")
	b.WriteString("\treturn srv.ListenAndServe()\n")
	b.WriteString("}\n")
	return b.String()
}

func TestConflictMergeLineSelectionFoldAndRibbon(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	snap := buildSampleConflictSnapshot()
	d, err := parseConflictDocument(snap)
	if err != nil {
		t.Fatalf("parseConflictDocument: %v", err)
	}
	d.filePath = "server.go"

	cfg := config.DefaultConfig()
	cfg.Locale = i18n.LocaleEn
	tr := i18n.NewTranslator(i18n.LocaleEn)
	a := NewApp(Options{Config: cfg, Translator: tr})
	t.Cleanup(a.Close)

	entry := config.ProjectEntry{ID: "m1", Name: "m1", Path: t.TempDir()}
	proj := workspace.NewProject(entry, nil)
	p := newProjectUIState(proj, nil, editor.DiffSplit, ViewConflict, "default")
	a.projects[p.ID] = p

	const commit = "0123456789abcdef0123456789abcdef01234567"
	p.ConflictUI = conflictUIState{
		rev:      jj.Revision{CommitID: commit, ChangeID: "wqwwtmlppkwl"},
		head:     jj.ConflictHead{Commit: commit, Change: "wqwwtmlppkwl"},
		files:    []jj.ConflictEntry{{Path: "server.go", Manual: true}},
		selected: 0,
		block:    0,
		doc:      d,
		loaded:   true,
	}

	tt := ui.NewTester(func() {
		a.renderConflictView(p)
	}, 1280, 820)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.Frame()
	assertNonFlatImage(t, tt.Image(), "conflict merge initial")

	// 默认折叠了 12 行未冲突上下文（保留上下各 3 行，隐藏 6 行）。
	if !d.mergeState.hasCollapsibleGaps() {
		t.Fatal("expected collapsible unchanged gap")
	}
	if d.mergeState.allGapsExpanded() {
		t.Fatal("expected unchanged gap collapsed by default")
	}
	if !tt.HasText(a.tr.T("conflict.unfoldAll")) {
		t.Fatalf("expected unfoldAll button, texts=%q", tt.Texts())
	}

	// 在冲突块 1 勾选左侧第 1、3 行，右侧第 4 行，分别点击应用后应按“左在上、右在下”合并。
	d.blocks[0].toggleLine(false, 0)
	d.blocks[0].toggleLine(false, 2)
	d.blocks[0].toggleLine(true, 3)
	d.mergeState.highlightsDirty = true
	p.ConflictUI.bump()
	tt.Frame()

	if err := tt.Click(a.tr.T("conflict.applyLeft")); err != nil {
		t.Fatalf("click applyLeft: %v", err)
	}
	if err := tt.Click(a.tr.T("conflict.applyRight")); err != nil {
		t.Fatalf("click applyRight: %v", err)
	}
	gotBlock0 := bufferText(d.blocks[0].result.Buffer)
	wantBlock0 := "\tHost    string\n\tReadTO  time.Duration\n\tMaxConns int\n"
	if gotBlock0 != wantBlock0 {
		t.Fatalf("block 0 combined = %q, want %q", gotBlock0, wantBlock0)
	}

	// 切换到冲突块 2，点击整块「接受右侧」。
	if err := tt.Click(a.tr.T("conflict.next")); err != nil {
		t.Fatalf("click next: %v", err)
	}
	if p.ConflictUI.block != 1 {
		t.Fatalf("block = %d, want 1", p.ConflictUI.block)
	}
	if err := tt.Click(a.tr.T("conflict.acceptright")); err != nil {
		t.Fatalf("click acceptright: %v", err)
	}
	tt.Frame()

	out, err := d.resultText()
	if err != nil {
		t.Fatalf("resultText: %v", err)
	}
	if !strings.Contains(out, wantBlock0) || !strings.Contains(out, "WriteTimeout: cfg.WriteTO") {
		t.Fatalf("unexpected merged result:\n%s", out)
	}
	if strings.Contains(out, "<<<<<<< conflict") {
		t.Fatal("merged result still contains conflict markers")
	}

	// 展开全部未冲突上下文。
	if err := tt.Click(a.tr.T("conflict.unfoldAll")); err != nil {
		t.Fatalf("click unfoldAll: %v", err)
	}
	tt.Frame()
	if !d.mergeState.allGapsExpanded() {
		t.Fatal("expected all gaps expanded")
	}

	// 直接编辑整文件结果编辑器后，resultText 必须保留编辑内容。
	resBuf := d.mergeState.resultEd.Buffer
	resBuf.Edit(editor.Edit{Start: 0, End: 0, Text: "// manual edit\n"})
	tt.Frame()
	if !d.fullResultEdited {
		t.Fatal("expected fullResultEdited after direct edit")
	}
	outEdited, err := d.resultText()
	if err != nil {
		t.Fatalf("resultText after edit: %v", err)
	}
	if !strings.HasPrefix(outEdited, "// manual edit\n") {
		t.Fatalf("direct edit lost, prefix=%q", outEdited[:min(40, len(outEdited))])
	}
}

func TestConflictMergeEmptySidesSafe(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	snap := "top\n<<<<<<< conflict 1 of 1\n+++++++ left\n------- base\n+++++++ right\nadded\n>>>>>>> conflict 1 of 1 ends\nbottom\n"
	d, err := parseConflictDocument(snap)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	cfg := config.DefaultConfig()
	cfg.Locale = i18n.LocaleEn
	a := NewApp(Options{Config: cfg, Translator: i18n.NewTranslator(i18n.LocaleEn)})
	t.Cleanup(a.Close)
	entry := config.ProjectEntry{ID: "m2", Name: "m2", Path: t.TempDir()}
	p := newProjectUIState(workspace.NewProject(entry, nil), nil, editor.DiffSplit, ViewConflict, "default")
	a.projects[p.ID] = p
	const commit = "0123456789abcdef0123456789abcdef01234567"
	p.ConflictUI = conflictUIState{
		rev:      jj.Revision{CommitID: commit, ChangeID: "abcdefghijkl"},
		head:     jj.ConflictHead{Commit: commit, Change: "abcdefghijkl"},
		files:    []jj.ConflictEntry{{Path: "empty.txt", Manual: true}},
		selected: 0,
		doc:      d,
		loaded:   true,
	}
	tt := ui.NewTester(func() {
		a.renderConflictView(p)
	}, 1280, 720)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.Frame()
	if err := tt.Click(a.tr.T("conflict.acceptright")); err != nil {
		t.Fatalf("acceptright: %v", err)
	}
	out, err := d.resultText()
	if err != nil {
		t.Fatalf("resultText: %v", err)
	}
	if out != "top\nadded\nbottom\n" {
		t.Fatalf("got %q, want %q", out, "top\nadded\nbottom\n")
	}
}

func TestConflictMergeUndoRedo(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	snap := buildSampleConflictSnapshot()
	d, err := parseConflictDocument(snap)
	if err != nil {
		t.Fatalf("parseConflictDocument: %v", err)
	}
	d.filePath = "server.go"

	cfg := config.DefaultConfig()
	cfg.Locale = i18n.LocaleEn
	a := NewApp(Options{Config: cfg, Translator: i18n.NewTranslator(i18n.LocaleEn)})
	t.Cleanup(a.Close)

	entry := config.ProjectEntry{ID: "u1", Name: "u1", Path: t.TempDir()}
	p := newProjectUIState(workspace.NewProject(entry, nil), nil, editor.DiffSplit, ViewConflict, "default")
	a.projects[p.ID] = p
	a.setProjectOrder([]string{p.ID})
	a.setActiveProjectID(p.ID)

	const commit = "0123456789abcdef0123456789abcdef01234567"
	p.ConflictUI = conflictUIState{
		rev:      jj.Revision{CommitID: commit, ChangeID: "wqwwtmlppkwl"},
		head:     jj.ConflictHead{Commit: commit, Change: "wqwwtmlppkwl"},
		files:    []jj.ConflictEntry{{Path: "server.go", Manual: true}},
		selected: 0,
		block:    0,
		doc:      d,
		loaded:   true,
	}

	tt := ui.NewTester(func() {
		a.installShortcuts()
		a.renderConflictView(p)
	}, 1280, 820)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.Frame()

	initialFull := bufferText(d.mergeState.resultEd.Buffer)
	if d.dirty() {
		t.Fatal("expected clean document initially")
	}

	// 空栈按 Ctrl+Z 不应触发全局 jj undo。
	tt.Key(ui.Ctrl, ui.KeyZ)
	tt.Frame()
	if p.writing || p.StatusErr != "" || p.ConflictUI.err != "" {
		t.Fatalf("unexpected global undo side effect: writing=%v statusErr=%q conflictErr=%q", p.writing, p.StatusErr, p.ConflictUI.err)
	}

	// 1. 通过装订线勾选框切换左侧第 3 行、右侧第 4 行。
	cbLeft, ok := tt.Find(a.tr.Tf("conflict.selectLeftLine", 12))
	if !ok {
		t.Fatalf("expected left checkbox for line 12; texts=%q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: cbLeft.X+cbLeft.W/2, Y: cbLeft.Y+cbLeft.H/2})
	tt.Frame()
	if !d.blocks[0].leftSelected[2] {
		t.Fatal("expected left line index 2 checked")
	}

	// 2. 点击「接受左侧」处理冲突块 0。
	if err := tt.Click(a.tr.T("conflict.acceptleft")); err != nil {
		t.Fatalf("click acceptleft: %v", err)
	}
	tt.Frame()
	if !d.blocks[0].done {
		t.Fatal("expected block 0 done after acceptleft")
	}
	afterAccept0 := bufferText(d.mergeState.resultEd.Buffer)

	// 3. 切到冲突块 1 并点击「接受右侧」。
	if err := tt.Click(a.tr.T("conflict.next")); err != nil {
		t.Fatalf("click next: %v", err)
	}
	if err := tt.Click(a.tr.T("conflict.acceptright")); err != nil {
		t.Fatalf("click acceptright: %v", err)
	}
	tt.Frame()
	if !d.blocks[1].done {
		t.Fatal("expected block 1 done after acceptright")
	}

	// 4. 手动展开未冲突上下文，然后在结果编辑器中直接编辑（零帧间隔立即按 Ctrl+Z）。
	if err := tt.Click(a.tr.T("conflict.unfoldAll")); err != nil {
		t.Fatalf("click unfoldAll: %v", err)
	}
	tt.Frame()
	if !d.mergeState.allGapsExpanded() {
		t.Fatal("expected gaps expanded")
	}
	resBuf := d.mergeState.resultEd.Buffer
	resBuf.Edit(editor.Edit{Start: 0, End: 0, Text: "// top note\n"})
	tt.Key(ui.Ctrl, ui.KeyZ)
	tt.Frame()
	if d.fullResultEdited {
		t.Fatal("expected fullResultEdited reverted after Ctrl+Z on direct edit")
	}
	if strings.HasPrefix(bufferText(resBuf), "// top note\n") {
		t.Fatal("expected direct edit undone")
	}
	if !d.mergeState.allGapsExpanded() {
		t.Fatal("expected manual gap expansion preserved after undoing direct edit")
	}

	// 5. 连续按 Ctrl+Z 撤销块 1 接受、块 0 接受与勾选操作。
	tt.Key(ui.Ctrl, ui.KeyZ)
	tt.Frame()
	if d.blocks[1].done {
		t.Fatal("expected block 1 unresolved after Ctrl+Z")
	}
	if bufferText(resBuf) != afterAccept0 {
		t.Fatal("expected full result buffer restored to post-accept0 state")
	}

	tt.Key(ui.Ctrl, ui.KeyZ)
	tt.Frame()
	if d.blocks[0].done || p.ConflictUI.block != 0 {
		t.Fatalf("expected block 0 unresolved and focused, done=%v block=%d", d.blocks[0].done, p.ConflictUI.block)
	}
	if !d.blocks[0].leftSelected[2] {
		t.Fatal("expected checkbox state preserved after undoing acceptleft")
	}
	if bufferText(resBuf) != initialFull {
		t.Fatal("expected full result buffer restored to initial text")
	}

	tt.Key(ui.Ctrl, ui.KeyZ)
	tt.Frame()
	if d.blocks[0].leftSelected[2] {
		t.Fatal("expected checkbox toggle undone after Ctrl+Z")
	}
	if d.dirty() {
		t.Fatal("expected document clean after undoing all steps")
	}

	// 6. 使用 Ctrl+Y 与 Ctrl+Shift+Z 逐步重做。
	tt.Key(ui.Ctrl, ui.KeyY)
	tt.Frame()
	if !d.blocks[0].leftSelected[2] {
		t.Fatal("expected checkbox toggle redone with Ctrl+Y")
	}
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyZ)
	tt.Frame()
	if !d.blocks[0].done {
		t.Fatal("expected block 0 acceptleft redone with Ctrl+Shift+Z")
	}
	tt.Key(ui.Ctrl, ui.KeyY)
	tt.Frame()
	if !d.blocks[1].done {
		t.Fatal("expected block 1 acceptright redone with Ctrl+Y")
	}

	// 7. 验证结果编辑器聚焦时，Ctrl+Z 仍走页面统一撤销栈。
	resEl, ok := tt.Find("Merge result (editable)")
	if !ok {
		t.Fatal("expected result editor element")
	}
	tt.ClickAt(ui.Point{X: resEl.X+20, Y: resEl.Y+20})
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyZ)
	tt.Frame()
	if d.blocks[1].done {
		t.Fatal("expected Ctrl+Z inside focused result editor to undo block 1 accept")
	}
	if d.fullResultEdited {
		t.Fatal("expected focused Ctrl+Z not to run raw buffer undo and flip fullResultEdited")
	}

	// 8. 验证外部直接修改 block.result.Buffer 也能被 Ctrl+Z 撤销。
	b0 := d.blocks[0].result.Buffer
	prevB0 := bufferText(b0)
	b0.Edit(editor.Edit{Start: 0, End: b0.Len(), Text: "external\n"})
	p.ConflictUI.bump()
	tt.Frame()
	if !strings.Contains(bufferText(resBuf), "external\n") {
		t.Fatal("expected external block edit synced into full result editor")
	}
	tt.Key(ui.Ctrl, ui.KeyZ)
	tt.Frame()
	if bufferText(d.blocks[0].result.Buffer) != prevB0 {
		t.Fatalf("expected external block edit undone, got %q want %q", bufferText(d.blocks[0].result.Buffer), prevB0)
	}
	if strings.Contains(bufferText(resBuf), "external\n") {
		t.Fatal("expected external block edit removed from full result editor after Ctrl+Z")
	}
}

func TestConflictMergeGutterArrowUsesSelectedLines(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	snap := buildSampleConflictSnapshot()
	d, err := parseConflictDocument(snap)
	if err != nil {
		t.Fatalf("parseConflictDocument: %v", err)
	}
	d.filePath = "server.go"

	cfg := config.DefaultConfig()
	cfg.Locale = i18n.LocaleEn
	a := NewApp(Options{Config: cfg, Translator: i18n.NewTranslator(i18n.LocaleEn)})
	t.Cleanup(a.Close)

	entry := config.ProjectEntry{ID: "g1", Name: "g1", Path: t.TempDir()}
	p := newProjectUIState(workspace.NewProject(entry, nil), nil, editor.DiffSplit, ViewConflict, "default")
	a.projects[p.ID] = p

	const commit = "0123456789abcdef0123456789abcdef01234567"
	p.ConflictUI = conflictUIState{
		rev:      jj.Revision{CommitID: commit, ChangeID: "wqwwtmlppkwl"},
		head:     jj.ConflictHead{Commit: commit, Change: "wqwwtmlppkwl"},
		files:    []jj.ConflictEntry{{Path: "server.go", Manual: true}},
		selected: 0,
		block:    0,
		doc:      d,
		loaded:   true,
	}

	tt := ui.NewTester(func() {
		a.renderConflictView(p)
	}, 1280, 820)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.Frame()

	// 勾选左侧第 1、3 行后点击装订线 »，应仅合入这两行而不是整块。
	for _, ln := range []int{10, 12} {
		cb, ok := tt.Find(a.tr.Tf("conflict.selectLeftLine", ln))
		if !ok {
			t.Fatalf("missing left checkbox for line %d", ln)
		}
		tt.ClickAt(ui.Point{X: cb.X+cb.W/2, Y: cb.Y+cb.H/2})
		tt.Frame()
	}
	leftArrowLabel := fmt.Sprintf("%s #1", a.tr.T("conflict.applyLeft"))
	leftArrow, ok := tt.Find(leftArrowLabel)
	if !ok {
		t.Fatalf("expected gutter left arrow label %q", leftArrowLabel)
	}
	tt.ClickAt(ui.Point{X: leftArrow.X+leftArrow.W/2, Y: leftArrow.Y+leftArrow.H/2})
	tt.Frame()
	wantLeft := "\tHost    string\n\tReadTO  time.Duration\n"
	if got := bufferText(d.blocks[0].result.Buffer); got != wantLeft {
		t.Fatalf("after left gutter arrow: got %q, want %q", got, wantLeft)
	}

	// 再勾选右侧第 4 行并点击装订线 «，应保留左侧选中行在上、右侧选中行在下。
	cbRight, ok := tt.Find(a.tr.Tf("conflict.selectRightLine", 13))
	if !ok {
		t.Fatalf("missing right checkbox for line 13")
	}
	tt.ClickAt(ui.Point{X: cbRight.X+cbRight.W/2, Y: cbRight.Y+cbRight.H/2})
	tt.Frame()
	rightArrowLabel := fmt.Sprintf("%s #1", a.tr.T("conflict.applyRight"))
	rightArrow, ok := tt.Find(rightArrowLabel)
	if !ok {
		t.Fatalf("expected gutter right arrow label %q", rightArrowLabel)
	}
	tt.ClickAt(ui.Point{X: rightArrow.X+rightArrow.W/2, Y: rightArrow.Y+rightArrow.H/2})
	tt.Frame()
	wantCombined := "\tHost    string\n\tReadTO  time.Duration\n\tMaxConns int\n"
	if got := bufferText(d.blocks[0].result.Buffer); got != wantCombined {
		t.Fatalf("after right gutter arrow: got %q, want %q", got, wantCombined)
	}

	// 未勾选任何行的块 2 点击装订线 «，仍应整块接受右侧。
	block2RightLabel := fmt.Sprintf("%s #2", a.tr.T("conflict.acceptRightTip"))
	block2Arrow, ok := tt.Find(block2RightLabel)
	if !ok {
		t.Fatalf("expected gutter block 2 right arrow label %q", block2RightLabel)
	}
	tt.ClickAt(ui.Point{X: block2Arrow.X+block2Arrow.W/2, Y: block2Arrow.Y+block2Arrow.H/2})
	tt.Frame()
	if got := bufferText(d.blocks[1].result.Buffer); !strings.Contains(got, "WriteTimeout: cfg.WriteTO") {
		t.Fatalf("expected whole right block accepted for block 2, got %q", got)
	}

	// Ctrl+Z 应撤销块 2 的装订线接受。
	tt.Key(ui.Ctrl, ui.KeyZ)
	tt.Frame()
	if d.blocks[1].done {
		t.Fatal("expected Ctrl+Z to undo block 2 gutter accept")
	}
}

func TestConflictMergeClickToSelectBlock(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	snap := buildSampleConflictSnapshot()
	d, err := parseConflictDocument(snap)
	if err != nil {
		t.Fatalf("parseConflictDocument: %v", err)
	}
	d.filePath = "server.go"

	cfg := config.DefaultConfig()
	cfg.Locale = i18n.LocaleEn
	a := NewApp(Options{Config: cfg, Translator: i18n.NewTranslator(i18n.LocaleEn)})
	t.Cleanup(a.Close)

	entry := config.ProjectEntry{ID: "c1", Name: "c1", Path: t.TempDir()}
	p := newProjectUIState(workspace.NewProject(entry, nil), nil, editor.DiffSplit, ViewConflict, "default")
	a.projects[p.ID] = p

	const commit = "0123456789abcdef0123456789abcdef01234567"
	p.ConflictUI = conflictUIState{
		rev:      jj.Revision{CommitID: commit, ChangeID: "wqwwtmlppkwl"},
		head:     jj.ConflictHead{Commit: commit, Change: "wqwwtmlppkwl"},
		files:    []jj.ConflictEntry{{Path: "server.go", Manual: true}},
		selected: 0,
		block:    0,
		doc:      d,
		loaded:   true,
	}

	tt := ui.NewTester(func() {
		a.renderConflictView(p)
	}, 1280, 820)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.Frame()

	ms := &d.mergeState
	if !tt.HasText(a.tr.Tf("conflict.position", 1, 2, 2)) {
		t.Fatalf("expected block badge 1/2, texts=%q", tt.Texts())
	}

	// 点击左栏中属于冲突块 2 的代码行，应立即激活块 2。
	leftEl, ok := tt.Find("Ours (left)")
	if !ok {
		t.Fatal("missing left editor")
	}
	b1LeftY := float32(ms.leftEd.LineTop(ms.leftRanges[1].start)-ms.leftEd.ScrollY()) + 6
	tt.ClickAt(ui.Point{X: leftEl.X+30, Y: leftEl.Y+b1LeftY})
	tt.Frame()
	if p.ConflictUI.block != 1 {
		t.Fatalf("after clicking left pane block 2: block=%d, want 1", p.ConflictUI.block)
	}
	if !tt.HasText(a.tr.Tf("conflict.position", 2, 2, 2)) {
		t.Fatalf("expected updated block badge 2/2, texts=%q", tt.Texts())
	}

	// 点击结果栏中属于冲突块 1 的代码行，应切回块 1。
	resEl, ok := tt.Find("Merge result (editable)")
	if !ok {
		t.Fatal("missing result editor")
	}
	b0ResY := float32(ms.resultEd.LineTop(ms.resultRanges[0].start)-ms.resultEd.ScrollY()) + 6
	tt.ClickAt(ui.Point{X: resEl.X+30, Y: resEl.Y+b0ResY})
	tt.Frame()
	if p.ConflictUI.block != 0 {
		t.Fatalf("after clicking result pane block 1: block=%d, want 0", p.ConflictUI.block)
	}

	// 点击右栏中属于冲突块 2 的代码行，应切到块 2。
	rightEl, ok := tt.Find("Theirs (right)")
	if !ok {
		t.Fatal("missing right editor")
	}
	b1RightY := float32(ms.rightEd.LineTop(ms.rightRanges[1].start)-ms.rightEd.ScrollY()) + 6
	tt.ClickAt(ui.Point{X: rightEl.X+30, Y: rightEl.Y+b1RightY})
	tt.Frame()
	if p.ConflictUI.block != 1 {
		t.Fatalf("after clicking right pane block 2: block=%d, want 1", p.ConflictUI.block)
	}

	// 点击装订线飘带中属于冲突块 1 的区域，应切回块 1。
	leftGM := computeConflictGutterMetrics(ms, false)
	b0GutterY := float32(ms.leftEd.LineTop(ms.leftRanges[0].start)-ms.leftEd.ScrollY()) + 6
	tt.ClickAt(ui.Point{X: leftEl.X+leftEl.W+leftGM.ribbonX0+leftGM.ribbonW/2, Y: leftEl.Y+b0GutterY})
	tt.Frame()
	if p.ConflictUI.block != 0 {
		t.Fatalf("after clicking left gutter block 1: block=%d, want 0", p.ConflictUI.block)
	}

	// 点击空白/未冲突行应保持当前块不变。
	unchangedY := float32(ms.leftEd.LineTop(0)-ms.leftEd.ScrollY()) + 6
	tt.ClickAt(ui.Point{X: leftEl.X+30, Y: leftEl.Y+unchangedY})
	tt.Frame()
	if p.ConflictUI.block != 0 {
		t.Fatalf("after clicking unchanged line: block=%d, want 0", p.ConflictUI.block)
	}
}

func TestCaptureConflictMergePreviews(t *testing.T) {
	outDir := strings.TrimSpace(os.Getenv("JJGO_CAPTURE_CONFLICT_PREVIEWS"))
	if outDir == "" {
		t.Skip("set JJGO_CAPTURE_CONFLICT_PREVIEWS to export PNG renders")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	save := func(name string, tt *ui.Tester) {
		t.Helper()
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}

	makeCase := func(dark, expand, resolveFirst bool, w, h int, name string) {
		t.Helper()
		d, err := parseConflictDocument(buildSampleConflictSnapshot())
		if err != nil {
			t.Fatal(err)
		}
		d.filePath = "server.go"
		cfg := config.DefaultConfig()
		cfg.Locale = i18n.LocaleZhHans
		cfg.ThemeID = theme.ThemeJetBrainsLight
		if dark {
			cfg.ThemeID = theme.ThemeJetBrainsDark
		}
		a := NewApp(Options{Config: cfg, Translator: i18n.NewTranslator(i18n.LocaleZhHans)})
		t.Cleanup(a.Close)
		entry := config.ProjectEntry{ID: name, Name: name, Path: t.TempDir()}
		p := newProjectUIState(workspace.NewProject(entry, nil), nil, editor.DiffSplit, ViewConflict, cfg.ThemeID)
		a.projects[p.ID] = p
		a.setProjectOrder([]string{p.ID})
		a.setActiveProjectID(p.ID)
		const commit = "0123456789abcdef0123456789abcdef01234567"
		p.ConflictUI = conflictUIState{
			rev:      jj.Revision{CommitID: commit, ChangeID: "wqwwtmlppkwl"},
			head:     jj.ConflictHead{Commit: commit, Change: "wqwwtmlppkwl"},
			files:    []jj.ConflictEntry{{Path: "server.go", Manual: true}},
			selected: 0,
			block:    0,
			doc:      d,
			loaded:   true,
		}
		tt := ui.NewTester(func() {
			c := ui.Current()
			resolved := theme.Resolve(cfg.ThemeID, dark)
			a.theme = resolved
			c.SetTheme(&resolved.UI)
			a.renderConflictView(p)
		}, float32(w), float32(h))
		defer tt.Close()
		defer assertCleanReactivity(t, tt)
		tt.Frame()
		d.blocks[0].toggleLine(false, 2)
		d.blocks[0].toggleLine(true, 3)
		d.mergeState.highlightsDirty = true
		if expand {
			d.mergeState.setAllGapsExpanded(true)
		}
		if resolveFirst {
			txt, _ := d.blocks[0].applySelectedLines(false)
			d.mergeState.replaceResultBlock(d, 0, txt)
			txt2, _ := d.blocks[0].applySelectedLines(true)
			d.mergeState.replaceResultBlock(d, 0, txt2)
			p.ConflictUI.block = 1
			d.blocks[1].toggleLine(false, 1)
			d.blocks[1].toggleLine(true, 2)
			d.mergeState.highlightsDirty = true
		}
		tt.Frame()
		tt.Frame()
		save(name, tt)
	}

	makeCase(false, false, false, 1280, 760, "conflict-merge-light-collapsed.png")
	makeCase(true, false, true, 1280, 760, "conflict-merge-dark-resolved.png")
	makeCase(false, true, false, 1280, 760, "conflict-merge-light-expanded.png")
	makeCase(false, false, false, 960, 640, "conflict-merge-narrow-960.png")
}
