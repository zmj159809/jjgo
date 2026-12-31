package uiapp

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/theme"
	"jjgo/internal/uiapp/diffmodel"
	"jjgo/internal/workspace"
)

func TestSplitDiffModelFullFileFoldingAndFallback(t *testing.T) {
	t.Parallel()
	var oldLines, newLines []string
	for i := 1; i <= 40; i++ {
		line := fmt.Sprintf("line %02d value = alpha", i)
		oldLines = append(oldLines, line)
		switch i {
		case 2:
			newLines = append(newLines, "line 02 value = beta")
		case 25:
			newLines = append(newLines, line, "inserted line A", "inserted line B")
		default:
			newLines = append(newLines, line)
		}
	}
	oldFull := strings.Join(oldLines, "\n") + "\n"
	newFull := strings.Join(newLines, "\n") + "\n"
	patchText := strings.Join([]string{
		"diff --git a/demo.go b/demo.go",
		"--- a/demo.go",
		"+++ b/demo.go",
		"@@ -1,5 +1,5 @@",
		" line 01 value = alpha",
		"-line 02 value = alpha",
		"+line 02 value = beta",
		" line 03 value = alpha",
		" line 04 value = alpha",
		" line 05 value = alpha",
		"@@ -23,5 +23,7 @@",
		" line 23 value = alpha",
		" line 24 value = alpha",
		" line 25 value = alpha",
		"+inserted line A",
		"+inserted line B",
		" line 26 value = alpha",
		" line 27 value = alpha",
		"",
	}, "\n")
	patches, err := editor.ParsePatch(patchText)
	if err != nil || len(patches) != 1 {
		t.Fatalf("parse patch: %v", err)
	}

	m := diffmodel.Build("demo.go", patches[0], oldFull, newFull, true, false)
	if !m.FullFile {
		t.Fatal("expected fullFile=true for matching full texts")
	}
	if len(m.OldFileNums) != 0 || len(m.NewFileNums) != 0 {
		t.Fatalf("fullFile model should omit line number arrays: old=%d new=%d", len(m.OldFileNums), len(m.NewFileNums))
	}
	if !m.HasRaw || diffmodel.DisplayLineNum(m.OldFileNums, 0, m.FullFile) != 1 || diffmodel.DisplayLineNum(m.NewFileNums, 4, m.FullFile) != 5 {
		t.Fatalf("fullFile raw flag or display line num mismatch: hasRaw=%v", m.HasRaw)
	}
	cleared := m
	cleared.ClearRawText()
	if cleared.HasRaw || cleared.RawOldText != "" || cleared.RawNewText != "" {
		t.Fatalf("ClearRawText left raw text retained: hasRaw=%v", cleared.HasRaw)
	}
	if len(m.Chunks) != 2 {
		t.Fatalf("chunks = %d, want 2", len(m.Chunks))
	}
	if m.Chunks[0].Kind != diffmodel.ChunkModified || len(m.Chunks[0].OldWords) == 0 || len(m.Chunks[0].NewWords) == 0 {
		t.Fatalf("chunk 0 expected modified with word diff spans, got %+v", m.Chunks[0])
	}
	if m.Chunks[1].Kind != diffmodel.ChunkAdded || m.Chunks[1].OldStart != m.Chunks[1].OldEnd || m.Chunks[1].NewEnd-m.Chunks[1].NewStart != 2 {
		t.Fatalf("chunk 1 expected pure add of 2 lines, got %+v", m.Chunks[1])
	}
	if len(m.Gaps) != 2 {
		t.Fatalf("expected 2 collapsible unchanged gaps (middle + trailing), got %+v", m.Gaps)
	}
	for _, g := range m.Gaps {
		if g.OldEnd-g.OldStart != g.NewEnd-g.NewStart {
			t.Fatalf("asymmetric gap: %+v", g)
		}
		if g.OldEnd >= m.OldLineCount || g.NewEnd >= m.NewLineCount {
			t.Fatalf("gap reaches EOF line boundary (unsafe for SetReplacements): %+v (old=%d new=%d)", g, m.OldLineCount, m.NewLineCount)
		}
	}

	// ignoreWhitespace=true 或全文不匹配时优雅降级为紧凑模式。
	wsFallback := diffmodel.Build("demo.go", patches[0], oldFull, newFull, true, true)
	if wsFallback.FullFile || len(wsFallback.Chunks) != 2 || len(wsFallback.CompactHeaders) == 0 || len(wsFallback.OldFileNums) == 0 {
		t.Fatalf("ignoreWhitespace should fall back to compact mode: full=%v chunks=%d hdrs=%d nums=%d", wsFallback.FullFile, len(wsFallback.Chunks), len(wsFallback.CompactHeaders), len(wsFallback.OldFileNums))
	}
	mismatchFallback := diffmodel.Build("demo.go", patches[0], "different file\n", newFull, true, false)
	if mismatchFallback.FullFile || len(mismatchFallback.Chunks) != 2 {
		t.Fatalf("mismatched full text should fall back to compact mode: full=%v chunks=%d", mismatchFallback.FullFile, len(mismatchFallback.Chunks))
	}

	// 新增文件与删除文件支持全文模式。
	addPatch, _ := editor.ParsePatch("diff --git a/new.txt b/new.txt\nnew file mode 100644\n--- /dev/null\n+++ b/new.txt\n@@ -0,0 +1,2 @@\n+hello\n+world\n")
	addModel := diffmodel.Build("new.txt", addPatch[0], "", "hello\nworld\n", true, false)
	if !addModel.FullFile || addModel.OldLineCount != 0 || addModel.NewLineCount != 2 || len(addModel.Chunks) != 1 || addModel.Chunks[0].Kind != diffmodel.ChunkAdded {
		t.Fatalf("added file model mismatch: %+v", addModel)
	}
	delPatch, _ := editor.ParsePatch("diff --git a/old.txt b/old.txt\ndeleted file mode 100644\n--- a/old.txt\n+++ /dev/null\n@@ -1,2 +0,0 @@\n-bye\n-now\n")
	delModel := diffmodel.Build("old.txt", delPatch[0], "bye\nnow\n", "", true, false)
	if !delModel.FullFile || delModel.OldLineCount != 2 || delModel.NewLineCount != 0 || len(delModel.Chunks) != 1 || delModel.Chunks[0].Kind != diffmodel.ChunkDeleted {
		t.Fatalf("deleted file model mismatch: %+v", delModel)
	}
}

func TestSplitDiffAnchorScrollMappingMonotonic(t *testing.T) {
	t.Parallel()
	anchors := []diffmodel.ScrollAnchor{
		{OldY: 0, NewY: 0},
		{OldY: 100, NewY: 100}, // pure add chunk start
		{OldY: 100, NewY: 700}, // pure add chunk end (+600px on new)
		{OldY: 500, NewY: 1100},
	}
	if got := diffmodel.MapAnchorScrollY(anchors, 0, 300, 200, 800, true); got != 0 {
		t.Fatalf("top mapping = %.1f, want 0", got)
	}
	if got := diffmodel.MapAnchorScrollY(anchors, 200, 300, 200, 800, true); got != 800 {
		t.Fatalf("bottom mapping = %.1f, want 800", got)
	}
	prev := -1.0
	for sy := 0.0; sy <= 800.0; sy += 25 {
		oy := diffmodel.MapAnchorScrollY(anchors, sy, 300, 800, 200, false)
		if oy < prev-0.01 {
			t.Fatalf("new->old mapping not monotonic at %.1f: %.2f < %.2f", sy, oy, prev)
		}
		prev = oy
	}
}

func TestSplitDiffViewDualSideCheckboxesAndWCTreeSync(t *testing.T) {
	t.Parallel()
	app, _ := newTestModel(t, i18n.LocaleZhHans)
	p := attachTestProject(app, "proj-split", "demo", t.TempDir(), []jj.Revision{
		{CommitID: "wc111", ChangeID: "kk111", Parents: []string{"p0"}, CurrentWorkingCopy: true},
	})
	p.OpID = "op1"
	p.setActiveViewValue(ViewWorkingCopy)
	p.DiffLayout = editor.DiffSplit
	p.WCFiles = []jj.ChangedFile{{Path: "demo.go", Status: "M"}}
	p.WCFileTreeData = buildFileTree(p.WCFiles)
	p.WCSelectedFile = "demo.go"
	ensureSignal(&p.WCSelectedFileSig, "demo.go").Set("demo.go")

	oldFull := "a\nold1\nb\nc\nd\ne\nf\ng\nh\nold2\ni\n"
	newFull := "a\nnew1\nb\nc\nd\ne\nf\ng\nh\nnew2\ni\n"
	patchText := strings.Join([]string{
		"diff --git a/demo.go b/demo.go",
		"--- a/demo.go",
		"+++ b/demo.go",
		"@@ -1,3 +1,3 @@",
		" a",
		"-old1",
		"+new1",
		" b",
		"@@ -9,3 +9,3 @@",
		" h",
		"-old2",
		"+new2",
		" i",
		"",
	}, "\n")
	patches, err := editor.ParsePatch(patchText)
	if err != nil || len(patches) != 1 {
		t.Fatalf("parse patch: %v", err)
	}
	p.DiffResult = &jj.DiffResult{Patch: patchText}
	p.DiffState.SetPatch(patches[0])
	p.DiffAnnotations.source = diffAnnotationSource{opID: "op1", afterRev: "wc111", patch: patches[0]}
	p.diffLoadedKey = diffLoadKey{opID: "op1", afterRev: "wc111", filePath: "demo.go"}
	p.SplitDiff.setModel(diffmodel.Build("demo.go", patches[0], oldFull, newFull, true, false))

	ui.TakeTurn(t)
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.Frame()

	// 1. 单独勾选旧侧第 2 行（-old1）→ 左侧文件树立刻切换为三态并显示部分更改计数。
	if err := tt.Click("Select old line 2"); err != nil {
		t.Fatalf("click old line 2 checkbox: %v", err)
	}
	tt.Frame()
	st := app.wcFileCheckState(p, "demo.go")
	if st.state != ui.CheckMixed || !st.partial || st.sel <= 0 || st.sel >= st.total {
		t.Fatalf("expected CheckMixed after selecting old line 2, got %+v", st)
	}
	wantLabel := app.tr.Tf("wc.partial_changes_count", st.sel, st.total)
	if !tt.HasText(wantLabel) {
		t.Fatalf("expected WC tree partial count label %q, texts=%v", wantLabel, tt.Texts())
	}

	// 2. 继续勾选剩余所有变更行 → 自动提升为整文件选中 CheckOn。
	for _, label := range []string{"Select new line 2", "Select old line 10", "Select new line 10"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
		tt.Frame()
	}
	if st := app.wcFileCheckState(p, "demo.go"); st.state != ui.CheckOn || st.partial {
		t.Fatalf("expected full-file promotion CheckOn after selecting all changed lines, got %+v", st)
	}

	// 3. 从整文件选中取消勾选单行（新侧第 10 行）→ 自动展开为部分选中 CheckMixed。
	if err := tt.Click("Select new line 10"); err != nil {
		t.Fatalf("uncheck new line 10 from full-file selection: %v", err)
	}
	tt.Frame()
	if st := app.wcFileCheckState(p, "demo.go"); st.state != ui.CheckMixed || !st.partial {
		t.Fatalf("expected CheckMixed after unchecking 1 line from whole file, got %+v", st)
	}
	if app.isSplitLineSelected(p, "demo.go", 1, 2) {
		t.Fatal("expected new line 10 (hunk 1, line 2) to be unchecked")
	}
	if !app.isSplitLineSelected(p, "demo.go", 0, 1) || !app.isSplitLineSelected(p, "demo.go", 0, 2) || !app.isSplitLineSelected(p, "demo.go", 1, 1) {
		t.Fatal("expected all other changed lines to remain checked after single-line uncheck")
	}
}

func TestSplitDiffReadOnlyAndFoldExpandControls(t *testing.T) {
	t.Parallel()
	app, _ := newTestModel(t, i18n.LocaleEn)
	p := attachTestProject(app, "proj-fold", "demo", t.TempDir(), []jj.Revision{
		{CommitID: "wc111", ChangeID: "kk111", Parents: []string{"p0"}, CurrentWorkingCopy: true},
	})
	p.OpID = "op1"
	p.setActiveViewValue(ViewLog)
	p.SelectedCommitID = "wc111"
	ensureSignal(&p.SelectedCommitIDSig, "wc111").Set("wc111")
	p.SelectedFile = "demo.go"
	ensureSignal(&p.SelectedFileSig, "demo.go").Set("demo.go")
	p.Files = []jj.ChangedFile{{Path: "demo.go", Status: "M"}}
	p.FileTreeData = buildFileTree(p.Files)

	var oldLines, newLines []string
	for i := 1; i <= 30; i++ {
		l := fmt.Sprintf("line %02d", i)
		oldLines = append(oldLines, l)
		if i == 2 {
			newLines = append(newLines, "line 02 changed")
		} else if i == 28 {
			newLines = append(newLines, "line 28 changed")
		} else {
			newLines = append(newLines, l)
		}
	}
	patchText := strings.Join([]string{
		"diff --git a/demo.go b/demo.go",
		"--- a/demo.go",
		"+++ b/demo.go",
		"@@ -1,3 +1,3 @@",
		" line 01",
		"-line 02",
		"+line 02 changed",
		" line 03",
		"@@ -27,3 +27,3 @@",
		" line 27",
		"-line 28",
		"+line 28 changed",
		" line 29",
		"",
	}, "\n")
	patches, err := editor.ParsePatch(patchText)
	if err != nil || len(patches) != 1 {
		t.Fatalf("parse patch: %v", err)
	}
	p.DiffResult = &jj.DiffResult{Patch: patchText}
	p.DiffState.SetPatch(patches[0])
	p.DiffAnnotations.source = diffAnnotationSource{opID: "op1", afterRev: "wc111", patch: patches[0]}
	p.diffLoadedKey = diffLoadKey{opID: "op1", afterRev: "wc111", filePath: "demo.go"}
	p.SplitDiff.setModel(diffmodel.Build("demo.go", patches[0], strings.Join(oldLines, "\n")+"\n", strings.Join(newLines, "\n")+"\n", true, false))

	ui.TakeTurn(t)
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.Frame()

	// Log 视图为只读：不得出现行级复选框或 >> 还原按钮。
	if _, ok := tt.Find("Select old line 2"); ok {
		t.Fatal("read-only Log split diff must not render line checkboxes")
	}
	if _, ok := tt.Find(app.tr.T("diff.revert_chunk_tip") + " #1"); ok {
		t.Fatal("read-only Log split diff must not render >> revert buttons")
	}
	// Blame 未开启时，diff-annotation-header 不应占位显示。
	if tt.HasText(app.tr.T("diff.annotate.hint")) {
		t.Fatal("annotation hint banner should not render when blame is off")
	}
	// 标题栏折叠切换按钮应可用，且未修改行默认处于折叠状态。
	if p.SplitDiff.allGapsExpanded() {
		t.Fatal("expected middle unchanged gap to start collapsed")
	}
	if err := tt.Click(app.tr.T("diff.expand_all")); err != nil {
		t.Fatalf("click Expand All: %v", err)
	}
	tt.Frame()
	if !p.SplitDiff.allGapsExpanded() {
		t.Fatal("expected all gaps expanded after clicking Expand All")
	}
	if err := tt.Click(app.tr.T("diff.collapse_all")); err != nil {
		t.Fatalf("click Collapse Unchanged: %v", err)
	}
	tt.Frame()
	if p.SplitDiff.allGapsExpanded() {
		t.Fatal("expected gaps collapsed again after clicking Collapse Unchanged")
	}
}

func TestSplitDiffRevertChunkConfirmAndSettingsRestore_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createNamedTestRepo(t, "split-revert", "base")
	client := jj.NewClient(dir, jj.NewExecRunner("jj"))
	ctx := context.Background()

	var baseLines, modLines []string
	for i := 1; i <= 24; i++ {
		l := fmt.Sprintf("line %02d", i)
		baseLines = append(baseLines, l)
		switch i {
		case 2:
			modLines = append(modLines, "line 02 modified")
		case 22:
			modLines = append(modLines, "line 22 modified")
		default:
			modLines = append(modLines, l)
		}
	}
	filePath := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(filePath, []byte(strings.Join(baseLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Commit(ctx, "initial file"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filePath, []byte(strings.Join(modLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	app, tt, queue := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, queue, "repo opened", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && p.WorkingCopy != nil && len(p.WCFiles) == 1
	})
	p := app.activeProject()
	app.setActiveView(p, ViewWorkingCopy)
	waitUntil(t, tt, queue, "wc diff loaded with 2 chunks", func() bool {
		return !p.Loading && !p.DiffLoading && p.SplitDiff.ready() && len(p.SplitDiff.model.Chunks) == 2
	})

	// 1. 默认开启确认框：点击第 1 个块的 >> 弹出确认框，点取消不执行还原。
	revert1 := app.tr.T("diff.revert_chunk_tip") + " #1"
	if err := tt.Click(revert1); err != nil {
		t.Fatalf("click revert chunk #1: %v", err)
	}
	tt.Frame()
	if !app.confirmDlg.Open || app.confirmDlg.DontAskLabel == "" {
		t.Fatalf("expected chunk revert confirm dialog with dont-ask option, got %+v", app.confirmDlg)
	}
	if err := tt.Click(app.tr.T("dialog.cancel")); err != nil {
		t.Fatalf("click cancel: %v", err)
	}
	tt.Frame()
	if app.cfg.SkipChunkRevertConfirm {
		t.Fatal("canceling confirm dialog must not set SkipChunkRevertConfirm")
	}

	// 2. 再次点击 >>，勾选“不再询问”并确认 → 0ms 立即原地移除第 1 块且不触发 DiffLoading 闪烁，
	// 随后后台执行快速直连 jj restore 生成真实可见的 restore oplog 并无快照同步 @ 与 p.Operations，同时记住偏好。
	if err := tt.Click(revert1); err != nil {
		t.Fatalf("re-click revert chunk #1: %v", err)
	}
	tt.Frame()
	if err := tt.Click(app.tr.T("diff.revert_chunk_dont_ask")); err != nil {
		t.Fatalf("check dont-ask checkbox: %v", err)
	}
	prevOpID := p.OpID
	if err := tt.Click(app.tr.T("dialog.confirm")); err != nil {
		t.Fatalf("click confirm revert: %v", err)
	}
	tt.Frame()
	// 0ms 即时反馈：无需等待后台 jj 完成，视图已立即更新且不进入 DiffLoading 白屏、不锁死按钮。
	if p.DiffLoading {
		t.Fatal("optimistic chunk revert must not flash DiffLoading")
	}
	if p.Loading {
		t.Fatal("optimistic chunk revert must not lock toolbar/buttons with p.Loading")
	}
	if !p.SplitDiff.ready() || len(p.SplitDiff.model.Chunks) != 1 {
		t.Fatalf("expected immediate 1 remaining chunk after optimistic revert, got ready=%v chunks=%d", p.SplitDiff.ready(), len(p.SplitDiff.model.Chunks))
	}
	waitUntil(t, tt, queue, "chunk 1 restored via jj restore and oplog synced", func() bool {
		return !p.Loading && !p.chunkRevert.active && !p.DiffLoading && p.OpID != prevOpID && p.SplitDiff.ready() && len(p.SplitDiff.model.Chunks) == 1
	})
	if len(p.Operations) == 0 || p.Operations[0].Snapshot || !strings.Contains(strings.ToLower(p.Operations[0].Description), "restore") {
		t.Fatalf("expected visible non-snapshot restore op immediately in p.Operations[0], got %+v", p.Operations)
	}
	if !app.cfg.SkipChunkRevertConfirm {
		t.Fatal("expected SkipChunkRevertConfirm=true after confirming with dont-ask checked")
	}
	afterChunk1, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(afterChunk1), "line 02 modified") || !strings.Contains(string(afterChunk1), "line 22 modified") {
		t.Fatalf("expected chunk 1 reverted and chunk 2 preserved, got:\n%s", string(afterChunk1))
	}

	// 3. 在设置页恢复“还原代码块前弹出确认框”开关。
	app.openSettingsDialog(SettingsTabJujutsu)
	tt.Frame()
	if app.settingsDlg.ConfirmChunkRevert {
		t.Fatal("expected settings ConfirmChunkRevert=false before restoring")
	}
	confirmRow := app.tr.T("settings.jj.confirm_chunk_revert")
	revealSettingsRow(t, tt, confirmRow)
	if err := tt.Click(confirmRow); err != nil {
		t.Fatalf("toggle settings confirm_chunk_revert: %v", err)
	}
	if !app.applySettings() {
		t.Fatal("applySettings failed")
	}
	app.closeSettingsDialog()
	tt.Frame()
	if app.cfg.SkipChunkRevertConfirm {
		t.Fatal("expected SkipChunkRevertConfirm=false after restoring in Settings")
	}

	// 4. 再次将偏好设为跳过确认，点击剩余块的 >> 立即清空当前文件，
	// 并在同帧紧接着触发 Ctrl+Z (execUndo)，验证自动衔接在 jj restore 完成后逐块撤回第 2 块（保留第 1 块已还原）。
	app.cfg.SkipChunkRevertConfirm = true
	tt.Frame()
	prevOpID = p.OpID
	if err := tt.Click(revert1); err != nil {
		t.Fatalf("click direct revert chunk #1 (former chunk 2): %v", err)
	}
	if app.confirmDlg.Open {
		t.Fatal("expected direct revert without confirm dialog when SkipChunkRevertConfirm=true")
	}
	tt.Frame()
	if len(p.WCFiles) != 0 {
		t.Fatalf("expected clean file removed optimistically on same frame, got %d WCFiles", len(p.WCFiles))
	}
	// 立刻发起撤销（验证 deferAfterChunkRevert 不会丢操作，且逐块撤销）。
	app.execUndo(p)
	waitUntil(t, tt, queue, "immediate undo after chunk 2 revert completed", func() bool {
		return !p.Loading && !p.chunkRevert.active && !p.DiffLoading && p.OpID != prevOpID && len(p.WCFiles) == 1 && p.SplitDiff.ready() && len(p.SplitDiff.model.Chunks) == 1
	})
	afterUndo2, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(afterUndo2), "line 22 modified") || strings.Contains(string(afterUndo2), "line 02 modified") {
		t.Fatalf("expected first Ctrl+Z to restore only chunk 2 and keep chunk 1 reverted, got:\n%s", string(afterUndo2))
	}

	// 5. 验证第二次撤回可将第 1 块也完整恢复。
	if err := client.Undo(ctx); err != nil {
		t.Fatalf("second jj undo after chunk 1 revert: %v", err)
	}
	afterUndo1, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(afterUndo1), "line 02 modified") || !strings.Contains(string(afterUndo1), "line 22 modified") {
		t.Fatalf("expected second jj undo to restore chunk 1 as well, got:\n%s", string(afterUndo1))
	}
}

func TestSplitDiffOptimisticRevertAnchorScrollAndSelectionPreservation(t *testing.T) {
	dir := t.TempDir()
	var oldLines, newLines []string
	for i := 1; i <= 80; i++ {
		l := fmt.Sprintf("line %02d body content", i)
		oldLines = append(oldLines, l)
		switch i {
		case 3:
			newLines = append(newLines, "line 03 changed")
		case 40:
			newLines = append(newLines, "line 40 changed")
		case 74:
			newLines = append(newLines, "line 74 changed")
		default:
			newLines = append(newLines, l)
		}
	}
	oldFull := strings.Join(oldLines, "\n") + "\n"
	newFull := strings.Join(newLines, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(dir, "long.go"), []byte(newFull), 0o644); err != nil {
		t.Fatal(err)
	}

	patchText := strings.Join([]string{
		"diff --git a/long.go b/long.go",
		"--- a/long.go",
		"+++ b/long.go",
		"@@ -1,6 +1,6 @@",
		" line 01 body content",
		" line 02 body content",
		"-line 03 body content",
		"+line 03 changed",
		" line 04 body content",
		" line 05 body content",
		" line 06 body content",
		"@@ -37,7 +37,7 @@",
		" line 37 body content",
		" line 38 body content",
		" line 39 body content",
		"-line 40 body content",
		"+line 40 changed",
		" line 41 body content",
		" line 42 body content",
		" line 43 body content",
		"@@ -71,7 +71,7 @@",
		" line 71 body content",
		" line 72 body content",
		" line 73 body content",
		"-line 74 body content",
		"+line 74 changed",
		" line 75 body content",
		" line 76 body content",
		" line 77 body content",
		"",
	}, "\n")
	patches, err := editor.ParsePatch(patchText)
	if err != nil || len(patches) != 1 {
		t.Fatalf("ParsePatch: err=%v", err)
	}

	app := NewApp(Options{Config: config.DefaultConfig(), Translator: i18n.NewTranslator(i18n.LocaleEn)})
	app.cfg.SkipChunkRevertConfirm = true
	proj := workspace.NewProject(config.ProjectEntry{ID: "opt-revert", Name: "opt", Path: dir}, nil)
	p := newProjectUIState(proj, nil, editor.DiffSplit, ViewWorkingCopy, "")
	p.OpID = strings.Repeat("a", 128)
	p.WorkingCopy = &jj.Revision{CommitID: strings.Repeat("b", 40), ChangeID: "kxy", CurrentWorkingCopy: true}
	p.WCFiles = []jj.ChangedFile{{Status: "M", Path: "long.go"}}
	p.WCFileTreeData = buildFileTree(p.WCFiles)
	openAllTreeDirs(ensureSet(&p.WCFileTreeOpen), p.WCFileTreeData)
	p.syncWCCheckboxes(p.WCFiles)
	p.WCSelectedFile = "long.go"
	ensureSignal(&p.WCSelectedFileSig, "long.go").Set("long.go")
	p.DiffResult = &jj.DiffResult{Path: "long.go", Patch: patchText}
	p.DiffState.SetPatch(patches[0])
	p.DiffAnnotations.source = diffAnnotationSource{opID: p.OpID, afterRev: p.WorkingCopy.CommitID, patch: patches[0]}
	p.SplitDiff.setModel(diffmodel.Build("long.go", patches[0], oldFull, newFull, true, false))
	app.projects[p.ID] = p
	app.setProjectOrder([]string{p.ID})
	app.setActiveProjectID(p.ID)

	ui.TakeTurn(t)
	tt := ui.NewTester(func() {
		app.renderPreviewPane(p, "", p.WorkingCopy.CommitID, "long.go", false)
	}, 960, 260)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.Frame()

	// 先勾选第 1 块的新行（第 3 行），模拟用户已局部勾选要提交的代码。
	app.toggleSplitDiffLine(p, p.WorkingCopy.CommitID, "long.go", 0, 3)
	if st := app.wcFileCheckState(p, "long.go"); st.state != ui.CheckMixed || st.sel != 1 {
		t.Fatalf("expected CheckMixed with sel=1 before revert, got %+v", st)
	}

	// 滚动到第 74 行（第 3 块）并记录锚点第 72 行的屏幕 Y 坐标。
	p.SplitDiff.goToChunk(2)
	tt.Frame()
	anchorScreenYBefore := p.SplitDiff.oldEd.LineTop(71) - p.SplitDiff.oldEd.ScrollY()

	// 立即乐观还原第 3 块（不触发后台 jj，仅验证纯原地更新与队列合并）。
	ch3 := p.SplitDiff.model.Chunks[2]
	change3 := chunkRevertChange(p.OpID, p.WorkingCopy.CommitID, "long.go", p.SplitDiff.model.Patch, ch3)
	// 阻止后台 goroutine 跑 nil runner，先单独验证核心原地逻辑：
	p.chunkRevert.active = true // 仅将任务入队以便验证队列合并与 0ms 状态
	if !app.tryOptimisticRevertSplitChunk(p, change3, [2]int{ch3.OldStart, ch3.OldEnd}) {
		t.Fatal("expected optimistic revert to succeed")
	}
	tt.Frame()

	// 1. 左侧锚点第 72 行屏幕 Y 坐标保持精确不变（±1px），未跳回顶部且未折叠刚还原区域。
	anchorScreenYAfter := p.SplitDiff.oldEd.LineTop(71) - p.SplitDiff.oldEd.ScrollY()
	if math.Abs(anchorScreenYAfter-anchorScreenYBefore) > 1.5 {
		t.Fatalf("anchor line screen Y jumped after chunk revert: before=%.2f after=%.2f (scrollY=%.2f)", anchorScreenYBefore, anchorScreenYAfter, p.SplitDiff.oldEd.ScrollY())
	}
	if len(p.SplitDiff.model.Chunks) != 2 {
		t.Fatalf("expected 2 chunks left, got %d", len(p.SplitDiff.model.Chunks))
	}
	// 包含第 74 行的尾段折叠区必须保持展开，防止在用户眼前突然缩拢。
	for _, g := range p.SplitDiff.model.Gaps {
		if ch3.OldStart <= g.OldEnd && ch3.OldEnd >= g.OldStart && !g.Expanded {
			t.Fatalf("gap %+v covering reverted chunk should stay expanded", g)
		}
	}

	// 2. 第 1 块的新行勾选状态精确保留（未被清空！）。
	if st := app.wcFileCheckState(p, "long.go"); st.state != ui.CheckMixed || st.sel != 1 {
		t.Fatalf("expected chunk #1 line selection preserved as CheckMixed(1), got %+v", st)
	}

	// 3. 连续快速再还原第 2 块（第 40 行）→ 按 FIFO 排入 2 条独立 restore 任务（不合并），保障逐块可见 oplog 与逐块撤回。
	ch2 := p.SplitDiff.model.Chunks[1]
	change2 := chunkRevertChange(p.OpID, p.WorkingCopy.CommitID, "long.go", p.SplitDiff.model.Patch, ch2)
	if !app.tryOptimisticRevertSplitChunk(p, change2, [2]int{ch2.OldStart, ch2.OldEnd}) {
		t.Fatal("expected second rapid optimistic revert to succeed")
	}
	if len(p.chunkRevert.pending) != 2 {
		t.Fatalf("expected rapid reverts queued as 2 distinct FIFO restore tasks, got %d", len(p.chunkRevert.pending))
	}
	if p.chunkRevert.pending[0].expectedDisk != newFull {
		t.Fatal("first queued task must preserve initial expectedDisk")
	}
	if strings.Contains(p.chunkRevert.pending[0].targetDisk, "line 74 changed") || !strings.Contains(p.chunkRevert.pending[0].targetDisk, "line 40 changed") {
		t.Fatal("first queued task should revert only chunk 3 and preserve chunk 2")
	}
	if strings.Contains(p.chunkRevert.pending[1].targetDisk, "line 40 changed") || strings.Contains(p.chunkRevert.pending[1].targetDisk, "line 74 changed") {
		t.Fatal("second queued task targetDisk should have both chunk 3 and chunk 2 reverted")
	}
	if !strings.Contains(p.chunkRevert.pending[1].targetDisk, "line 03 changed") {
		t.Fatal("second queued task targetDisk must preserve untouched chunk 1")
	}
	// 仅剩第 1 块且原本只勾了第 1 块的新行（2 行中的 1 行）→ 依然精准保持 CheckMixed！
	if st := app.wcFileCheckState(p, "long.go"); st.state != ui.CheckMixed || st.sel != 1 {
		t.Fatalf("expected chunk #1 partial selection preserved after second revert, got %+v", st)
	}
}

func TestChunkRevertSyncHintAndMergeCurrentBadge(t *testing.T) {
	t.Parallel()
	app, _ := newTestModel(t, i18n.LocaleZhHans)
	p := newProjectUIState(&workspace.Project{
		ID:     "p-sync",
		Name:   "sync",
		Path:   t.TempDir(),
		Client: jj.NewClient(t.TempDir(), noopTestRunner{}),
	}, nil, editor.DiffSplit, ViewOperations, "default")
	app.projects[p.ID] = p
	app.setProjectOrder([]string{p.ID})
	app.setActiveProjectID(p.ID)

	// 1. mergeSyncedOperations 向前拼接新操作时，必须清除旧头节点残留的 Current 徽章。
	p.Operations = []jj.Operation{
		{ID: "op-old-head", Description: "commit a", Current: true},
		{ID: "op-older", Description: "root", Root: true, Current: false},
	}
	p.OpsPagination.HasMore = false
	p.OpsPagination.LoadedOpID = "op-old-head"
	app.mergeSyncedOperations(p, workspace.WorkingCopySyncResult{
		OpID: "op-new-2",
		Operations: []jj.Operation{
			{ID: "op-new-2", Description: "restore into commit x", Current: true},
			{ID: "op-new-1", Description: "restore into commit y", Current: false},
			{ID: "op-old-head", Description: "commit a", Current: true},
		},
	})
	if len(p.Operations) != 4 {
		t.Fatalf("expected 4 merged operations, got %d", len(p.Operations))
	}
	currentCount := 0
	for i, op := range p.Operations {
		if op.Current {
			currentCount++
			if i != 0 || op.ID != "op-new-2" {
				t.Fatalf("unexpected Current badge at index %d (%s)", i, op.ID)
			}
		}
	}
	if currentCount != 1 {
		t.Fatalf("expected exactly 1 Current operation, got %d", currentCount)
	}

	// 2. 后台 chunkRevert.syncing 期间不锁 p.Loading，并在状态栏与操作历史标题栏显示非阻塞提示。
	p.chunkRevert.syncing = true
	p.ToastMsg = "old toast"
	ui.TakeTurn(t)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			app.renderOperationsView(p)
			app.renderStatusBar()
		})
	}, 1280, 760)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	if p.Loading {
		t.Fatal("background chunk revert syncing must not lock p.Loading")
	}
	if !tt.HasText(app.tr.T("status.syncing_ops")) {
		t.Fatalf("expected syncing hint %q in UI", app.tr.T("status.syncing_ops"))
	}

	// 队列有剩余项时显示排队计数。
	p.chunkRevert.pending = []chunkRevertTask{{}, {}}
	p.bumpData()
	tt.Frame()
	wantQueued := app.tr.Tf("status.syncing_ops_queued", 2)
	if !tt.HasText(wantQueued) {
		t.Fatalf("expected queued syncing hint %q in UI", wantQueued)
	}

	// 3. 校验快速撤销判定边界。
	base := &jj.Revision{
		ChangeID:    "chg1",
		CommitID:    "abc123",
		Parents:     []string{"par1"},
		Description: "desc",
		Empty:       true,
	}
	sameNonEmpty := *base
	sameNonEmpty.Parents = []string{"par1"}
	sameNonEmpty.Empty = false
	if !sameWCMetadata(base, &sameNonEmpty) {
		t.Fatal("sameWCMetadata should allow Empty to flip on chunk restore/undo")
	}
	diffParent := sameNonEmpty
	diffParent.Parents = []string{"par2"}
	if sameWCMetadata(base, &diffParent) {
		t.Fatal("sameWCMetadata must reject changed Parents")
	}
	if !isWCRestoreOpForCommit("restore into commit abc123def", "abc123") {
		t.Fatal("expected matching restore into commit prefix to pass")
	}
	if isWCRestoreOpForCommit("restore into commit other", "abc123") {
		t.Fatal("must reject restore targeting a different commit")
	}
}

func TestSplitDiffFastUndoPreservesView_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createNamedTestRepo(t, "split-fast-undo", "base")
	client := jj.NewClient(dir, jj.NewExecRunner("jj"))
	ctx := context.Background()

	var baseLines, modLines []string
	for i := 1; i <= 24; i++ {
		l := fmt.Sprintf("line %02d", i)
		baseLines = append(baseLines, l)
		switch i {
		case 2:
			modLines = append(modLines, "line 02 modified")
		case 22:
			modLines = append(modLines, "line 22 modified")
		default:
			modLines = append(modLines, l)
		}
	}
	filePath := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(filePath, []byte(strings.Join(baseLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Commit(ctx, "initial file"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filePath, []byte(strings.Join(modLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	app, tt, queue := newTestApp(t, i18n.LocaleEn)
	app.cfg.SkipChunkRevertConfirm = true
	app.OpenDirectory(dir)
	waitUntil(t, tt, queue, "repo opened", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && p.WorkingCopy != nil && len(p.WCFiles) == 1
	})
	p := app.activeProject()
	app.setActiveView(p, ViewWorkingCopy)
	waitUntil(t, tt, queue, "wc diff loaded with 2 chunks", func() bool {
		return !p.Loading && !p.DiffLoading && p.SplitDiff.ready() && len(p.SplitDiff.model.Chunks) == 2
	})

	revert2 := app.tr.T("diff.revert_chunk_tip") + " #2"
	if err := tt.Click(revert2); err != nil {
		t.Fatalf("click revert chunk #2: %v", err)
	}
	tt.Frame()
	if !tt.HasText(app.tr.T("status.syncing_ops")) && !p.chunkRevert.active {
		t.Fatalf("expected non-blocking syncing hint while chunk restore is in flight")
	}
	waitUntil(t, tt, queue, "chunk 2 restore synced to op log", func() bool {
		return !p.chunkRevert.active && len(p.SplitDiff.model.Chunks) == 1 &&
			len(p.Operations) > 0 && strings.Contains(p.Operations[0].Description, "restore into commit ")
	})

	prevOpID := p.OpID
	prevOpsLen := len(p.Operations)
	oldEdPtr := &p.SplitDiff.oldEd
	sawDiffLoading := false

	app.execUndo(p)
	waitUntil(t, tt, queue, "fast undo restored chunk 2 in-place", func() bool {
		if p.DiffLoading {
			sawDiffLoading = true
		}
		return !p.Loading && p.OpID != prevOpID && p.SplitDiff.ready() && len(p.SplitDiff.model.Chunks) == 2
	})
	if sawDiffLoading {
		t.Fatal("fast undo must not flash p.DiffLoading")
	}
	if &p.SplitDiff.oldEd != oldEdPtr {
		t.Fatal("fast undo must reuse SplitDiff editor instance")
	}
	if len(p.Operations) < prevOpsLen+1 || !strings.HasPrefix(p.Operations[0].Description, "undo: ") {
		t.Fatalf("expected undo op synced immediately, got ops=%#v", p.Operations[:min(2, len(p.Operations))])
	}
	currentCount := 0
	for _, op := range p.Operations {
		if op.Current {
			currentCount++
		}
	}
	if currentCount != 1 {
		t.Fatalf("expected exactly 1 Current op after fast undo, got %d", currentCount)
	}
	restored, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(restored), "line 02 modified") || !strings.Contains(string(restored), "line 22 modified") {
		t.Fatalf("expected both chunks restored after undo, got:\n%s", string(restored))
	}
}

func TestSplitOverviewMarkerRect(t *testing.T) {
	t.Parallel()
	bar := ui.Rect{X: 100, Y: 0, W: splitDiffOverviewWidth, H: 400}

	near := func(a, b float32) bool { return math.Abs(float64(a-b)) < 0.01 }

	// 2-line file inside a 400px viewport: line 2 (20..40px) stays compact at 20px, not 200px.
	shortMod := splitOverviewMarkerRect(bar, 20, 40, 400)
	if !near(shortMod.X, 102) || !near(shortMod.W, splitDiffOverviewWidth-4) || !near(shortMod.Y, 20) || !near(shortMod.H, 20) {
		t.Fatalf("2-line modified marker = %+v, want {X:102 Y:20 W:6 H:20}", shortMod)
	}

	// 3-line added file inside a 400px viewport: occupies 0..60px, not full bar height.
	shortAdd := splitOverviewMarkerRect(bar, 0, 60, 400)
	if !near(shortAdd.Y, 0) || !near(shortAdd.H, 60) {
		t.Fatalf("3-line added marker = %+v, want Y=0 H=60", shortAdd)
	}

	// Long file taller than viewport: scales proportionally across the whole document.
	longMod := splitOverviewMarkerRect(bar, 1000, 1040, 2000)
	if !near(longMod.Y, 200) || !near(longMod.H, 8) {
		t.Fatalf("long-file marker = %+v, want Y=200 H=8", longMod)
	}

	// Zero-line chunk (pure deletion on new side) still renders a crisp 3px tick.
	delTick := splitOverviewMarkerRect(bar, 120, 120, 400)
	if !near(delTick.Y, 120) || !near(delTick.H, 3) {
		t.Fatalf("zero-line deletion tick = %+v, want Y=120 H=3", delTick)
	}

	// Bottom-edge zero-line chunk clamps inside the overview bar rect.
	offsetBar := ui.Rect{X: 100, Y: 10, W: splitDiffOverviewWidth, H: 400}
	bottomTick := splitOverviewMarkerRect(offsetBar, 400, 400, 400)
	if !near(bottomTick.Y, 407) || !near(bottomTick.H, 3) {
		t.Fatalf("bottom-edge tick = %+v, want Y=407 H=3", bottomTick)
	}

	if empty := splitOverviewMarkerRect(ui.Rect{}, 0, 20, 400); empty.H != 0 {
		t.Fatalf("empty bar rect should return zero marker, got %+v", empty)
	}
	if zeroScale := splitOverviewMarkerRect(bar, 0, 20, 0); zeroScale.H != 0 {
		t.Fatalf("zero scaleH should return zero marker, got %+v", zeroScale)
	}
}

func TestSplitDiffPaletteDarkAddedTintAndSoftRibbons(t *testing.T) {
	t.Parallel()
	app, _ := newTestModel(t, i18n.LocaleEn)

	colorDist := func(a, b s.Color) float64 {
		dr := float64(int(a.R) - int(b.R))
		dg := float64(int(a.G) - int(b.G))
		db := float64(int(a.B) - int(b.B))
		return math.Sqrt(dr*dr + dg*dg + db*db)
	}

	checkTheme := func(themeID string, dark bool) splitDiffPalette {
		app.setTheme(themeID)
		var pal splitDiffPalette
		ui.TakeTurn(t)
		tt := ui.NewTester(func() {
			app.BindFrameTheme()
			pal = app.buildSplitDiffPalette()
		}, 400, 200)
		defer tt.Close()
		defer assertCleanReactivity(t, tt)
		tt.SetDark(dark)
		tt.Frame()
		return pal
	}

	darkPal := checkTheme(theme.ThemeJetBrainsDark, true)
	darkTheme := theme.Resolve(theme.ThemeJetBrainsDark, true)
	prevAdded := blendOverBG(darkPal.bg, darkTheme.Added, 0.20)
	if got, prev := colorDist(darkPal.addedLine, darkPal.bg), colorDist(prevAdded, darkPal.bg); got <= prev+4 {
		t.Fatalf("dark addedLine dist from bg = %.2f (col=%+v), want noticeably stronger than previous 0.20 blend %.2f (col=%+v)", got, darkPal.addedLine, prev, prevAdded)
	}
	if darkPal.addedLine.G <= prevAdded.G {
		t.Fatalf("dark addedLine green channel %d should exceed previous %d", darkPal.addedLine.G, prevAdded.G)
	}
	if darkPal.modRibbon.A >= 55 || darkPal.modStroke.A >= 90 {
		t.Fatalf("dark connector ribbon should be softened, got ribA=%d strkA=%d", darkPal.modRibbon.A, darkPal.modStroke.A)
	}

	lightPal := checkTheme(theme.ThemeJetBrainsLight, false)
	if lightPal.modRibbon.A >= 42 || lightPal.modStroke.A >= 80 {
		t.Fatalf("light connector ribbon should be softened, got ribA=%d strkA=%d", lightPal.modRibbon.A, lightPal.modStroke.A)
	}
}

func TestSplitDiffReadOnlyCompareOverviewAndGutter(t *testing.T) {
	t.Parallel()
	app, _ := newTestModel(t, i18n.LocaleEn)
	app.theme = theme.Resolve(theme.ThemeJetBrainsDark, true)
	app.setTheme(theme.ThemeJetBrainsDark)

	p := attachTestProject(app, "proj-compare", "demo", t.TempDir(), []jj.Revision{
		{CommitID: "revA", ChangeID: "chA", Parents: []string{"root"}},
		{CommitID: "revB", ChangeID: "chB", Parents: []string{"revA"}, CurrentWorkingCopy: true},
	})
	p.OpID = "op1"
	p.setActiveViewValue(ViewCompare)
	p.DiffLayout = editor.DiffSplit
	p.CompareFromRev = "revA"
	p.CompareToRev = "revB"
	p.CompareFiles = []jj.ChangedFile{{Path: "README.md", Status: "M"}}
	p.CompareFileTreeData = buildFileTree(p.CompareFiles)
	p.CompareSelectedFile = "README.md"
	ensureSignal(&p.CompareSelectedFileSig, "README.md").Set("README.md")

	oldFull := "title\nold line\n"
	newFull := "title\nnew line\n"
	patchText := strings.Join([]string{
		"diff --git a/README.md b/README.md",
		"--- a/README.md",
		"+++ b/README.md",
		"@@ -1,2 +1,2 @@",
		" title",
		"-old line",
		"+new line",
		"",
	}, "\n")
	patches, err := editor.ParsePatch(patchText)
	if err != nil || len(patches) != 1 {
		t.Fatalf("parse patch: %v", err)
	}
	p.DiffResult = &jj.DiffResult{Patch: patchText}
	p.DiffState.SetPatch(patches[0])
	p.DiffAnnotations.source = diffAnnotationSource{opID: "op1", beforeRev: "revA", afterRev: "revB", patch: patches[0]}
	p.diffLoadedKey = diffLoadKey{opID: "op1", beforeRev: "revA", afterRev: "revB", filePath: "README.md"}
	p.SplitDiff.setModel(diffmodel.Build("README.md", patches[0], oldFull, newFull, true, false))

	ui.TakeTurn(t)
	tt := ui.NewTester(func() {
		app.BindFrameTheme()
		app.renderSplitDiffView(p, "revB", "README.md", false)
	}, 960, 400)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.SetDark(true)
	tt.Frame()
	if !p.SplitDiff.themeDark {
		t.Fatal("expected split diff to render with dark theme")
	}

	if _, ok := tt.Find("Select old line 2"); ok {
		t.Fatal("read-only compare split diff must not render checkboxes")
	}
	if _, ok := tt.Find(app.tr.T("diff.revert_chunk_tip") + " #1"); ok {
		t.Fatal("read-only compare split diff must not render revert buttons")
	}
	if p.SplitDiff.overviewHeight <= 0 {
		t.Fatalf("expected overviewHeight > 0 after frame, got %.2f", p.SplitDiff.overviewHeight)
	}
	oldH, newH, vh := p.SplitDiff.docHeights()
	scaleH := max(max(oldH, newH), max(vh, float64(p.SplitDiff.overviewHeight)))
	ch := p.SplitDiff.model.Chunks[0]
	rect := splitOverviewMarkerRect(
		ui.Rect{X: 0, Y: 0, W: splitDiffOverviewWidth, H: p.SplitDiff.overviewHeight},
		p.SplitDiff.newEd.LineTop(ch.NewStart),
		p.SplitDiff.newEd.LineTop(ch.NewEnd),
		scaleH,
	)
	if rect.H <= 0 || rect.H > 40 {
		t.Fatalf("2-line compare overview marker should be compact (~1 line height), got %+v (oldH=%.1f newH=%.1f vh=%.1f barH=%.1f)", rect, oldH, newH, vh, p.SplitDiff.overviewHeight)
	}
	if newH > vh {
		t.Fatalf("expected 2-line file to fit inside 400px viewport: newH=%.1f vh=%.1f", newH, vh)
	}
	// Clicking overview bar on a file that fits in the viewport must keep ScrollY at 0.
	p.SplitDiff.scrollFromNew(0)
	tt.ClickAt(ui.Point{X: 955, Y: 300})
	tt.Frame()
	if got := p.SplitDiff.newEd.ScrollY(); got != 0 {
		t.Fatalf("clicking overview bar on short file should not scroll, got ScrollY=%.2f", got)
	}
}
