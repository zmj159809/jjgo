package uiapp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestCompareViewDisplaysAndCopiesChangeIDs_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createRealTestRepo(t)
	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && len(p.Revisions) >= 2
	})
	p := app.activeProject()

	var v1, v2 *jj.Revision
	for i := range p.Revisions {
		r := p.Revisions[i]
		if r.Root {
			continue
		}
		if r.CurrentWorkingCopy {
			v2 = &r
		} else if v1 == nil {
			v1 = &r
		}
	}
	if v1 == nil || v2 == nil {
		t.Fatalf("expected working copy and parent revisions, got %+v", p.Revisions)
	}

	app.openCompare(p, v1.CommitID, v2.CommitID)
	waitUntil(t, tt, q, "compare by commit IDs loaded", func() bool {
		return p.ActiveView == ViewCompare && !p.CompareLoading
	})

	if p.CompareFromInput != v1.DisplayChangeID() || p.CompareToInput != v2.DisplayChangeID() {
		t.Fatalf("expected Change IDs in From/To inputs, got from=%q to=%q (want %q, %q)",
			p.CompareFromInput, p.CompareToInput, v1.DisplayChangeID(), v2.DisplayChangeID())
	}
	if p.CompareFromRev != v1.CommitID || p.CompareToRev != v2.CommitID {
		t.Fatalf("expected exact Commit IDs preserved, got from=%q to=%q", p.CompareFromRev, p.CompareToRev)
	}
	if !tt.HasText(v1.DisplayChangeID()) || !tt.HasText(v2.DisplayChangeID()) {
		t.Fatalf("expected both Change IDs (%q, %q) visible in Compare view, texts=%q",
			v1.DisplayChangeID(), v2.DisplayChangeID(), tt.Texts())
	}

	if err := tt.Click(app.tr.T("compare.swap")); err != nil {
		t.Fatalf("click Swap after commit ID open: %v", err)
	}
	waitUntil(t, tt, q, "swapped commit IDs compare loaded", func() bool {
		return !p.CompareLoading && p.CompareFromRev == v2.CommitID && p.CompareToRev == v1.CommitID
	})
	if p.CompareFromInput != v2.DisplayChangeID() || p.CompareToInput != v1.DisplayChangeID() {
		t.Fatalf("expected swapped Change IDs in inputs, got from=%q to=%q", p.CompareFromInput, p.CompareToInput)
	}
	// 测试复制按钮前先交换回来。
	if err := tt.Click(app.tr.T("compare.swap")); err != nil {
		t.Fatalf("click Swap back: %v", err)
	}
	waitUntil(t, tt, q, "swapped back compare loaded", func() bool {
		return !p.CompareLoading && p.CompareFromRev == v1.CommitID && p.CompareToRev == v2.CommitID
	})

	if err := tt.Click(app.tr.T("detail.copy_change") + " " + app.tr.T("compare.from")); err != nil {
		t.Fatalf("click copy From Change ID: %v", err)
	}
	if got := tt.Clipboard(); got != v1.DisplayChangeID() {
		t.Fatalf("From Change ID clipboard = %q, want %q", got, v1.DisplayChangeID())
	}

	if err := tt.Click(app.tr.T("detail.copy_change") + " " + app.tr.T("compare.to")); err != nil {
		t.Fatalf("click copy To Change ID: %v", err)
	}
	if got := tt.Clipboard(); got != v2.DisplayChangeID() {
		t.Fatalf("To Change ID clipboard = %q, want %q", got, v2.DisplayChangeID())
	}

	// 使用 revset 表达式（@- -> @）进行对比，并验证 Change ID 能正常解析与交换。
	app.runCompare(p, "@-", "@")
	waitUntil(t, tt, q, "compare by revsets loaded", func() bool {
		return !p.CompareLoading && p.CompareFromMeta != nil && p.CompareToMeta != nil
	})
	if p.CompareFromInput != "@-" || p.CompareToInput != "@" {
		t.Fatalf("expected symbolic revset inputs preserved, got from=%q to=%q", p.CompareFromInput, p.CompareToInput)
	}
	if p.CompareFromMeta.DisplayChangeID() != v1.DisplayChangeID() || p.CompareToMeta.DisplayChangeID() != v2.DisplayChangeID() {
		t.Fatalf("unexpected resolved Change IDs for @-/@: from=%q to=%q (want %q, %q)",
			p.CompareFromMeta.DisplayChangeID(), p.CompareToMeta.DisplayChangeID(),
			v1.DisplayChangeID(), v2.DisplayChangeID())
	}
	if !tt.HasText(v1.DisplayChangeID()) || !tt.HasText(v2.DisplayChangeID()) {
		t.Fatalf("expected resolved Change IDs visible for @-/@, texts=%q", tt.Texts())
	}

	if err := tt.Click(app.tr.T("compare.swap")); err != nil {
		t.Fatalf("click Swap: %v", err)
	}
	waitUntil(t, tt, q, "swapped compare loaded", func() bool {
		return !p.CompareLoading && p.CompareFromRev == "@" && p.CompareToRev == "@-"
	})
	if p.CompareFromMeta == nil || p.CompareToMeta == nil ||
		p.CompareFromMeta.DisplayChangeID() != v2.DisplayChangeID() ||
		p.CompareToMeta.DisplayChangeID() != v1.DisplayChangeID() {
		t.Fatalf("metadata did not swap cleanly: from=%+v to=%+v", p.CompareFromMeta, p.CompareToMeta)
	}
}

func TestComparePickerShowsAllRevisionsAndSearch_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createRealTestRepo(t)
	runner := jj.NewExecRunner("jj")
	ctx := context.Background()
	runJJ := func(args ...string) string {
		t.Helper()
		res := runner.Run(ctx, jj.RunRequest{Dir: dir, Args: args})
		if res.Err != nil {
			t.Fatalf("jj %v failed: %v (%s)", args, res.Err, res.Stderr)
		}
		return strings.TrimSpace(res.Stdout)
	}

	if err := os.WriteFile(filepath.Join(dir, "archived.txt"), []byte("archived\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runJJ("describe", "-m", "archived-milestone-commit")
	archivedID := runJJ("log", "--no-graph", "-r", "@", "-T", "commit_id")
	runJJ("new")

	if err := os.WriteFile(filepath.Join(dir, "mid.txt"), []byte("mid\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runJJ("describe", "-m", "mid-immutable-head")
	midID := runJJ("log", "--no-graph", "-r", "@", "-T", "commit_id")
	runJJ("new", "-m", "latest-mutable-commit")

	// 将 midID 标记为不可变头部，使 archived-milestone-commit 不在默认 builtin_log() 范围内。
	runJJ("config", "set", "--repo", `revset-aliases."immutable_heads()"`, midID)

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && len(p.Revisions) >= 2
	})
	p := app.activeProject()

	for _, r := range p.Revisions {
		if r.CommitID == archivedID {
			t.Fatalf("expected archived commit %s excluded from default log, got %+v", archivedID, p.Revisions)
		}
	}

	app.setActiveView(p, ViewCompare)
	waitUntil(t, tt, q, "all revisions loaded for Compare picker", func() bool {
		return p.ActiveView == ViewCompare && !p.CompareAllRevsLoading && len(p.CompareAllRevs) > len(p.Revisions)
	})

	var archived, mid *jj.Revision
	for i := range p.CompareAllRevs {
		r := p.CompareAllRevs[i]
		switch r.CommitID {
		case archivedID:
			archived = &r
		case midID:
			mid = &r
		}
	}
	if archived == nil || mid == nil {
		t.Fatalf("expected archived and mid revisions in CompareAllRevs, got %+v", p.CompareAllRevs)
	}

	// 打开 From 选择器并搜索不在默认日志中的已归档提交。
	if err := tt.Click(app.tr.T("compare.pick_from")); err != nil {
		t.Fatalf("click From picker: %v", err)
	}
	tt.Frame()
	if !p.CompareFromPickerOpen {
		t.Fatal("expected From picker popover open")
	}
	tt.Type("archived-milestone")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	waitUntil(t, tt, q, "picked archived commit from searchable all() picker", func() bool {
		return !p.CompareFromPickerOpen && !p.CompareLoading && p.CompareFromRev == archived.CommitID
	})
	if p.CompareFromInput != archived.DisplayChangeID() {
		t.Fatalf("From input = %q, want %q", p.CompareFromInput, archived.DisplayChangeID())
	}

	// 打开 To 选择器，验证 From 选择器保持关闭，并按 Change ID 搜索。
	if err := tt.Click(app.tr.T("compare.pick_to")); err != nil {
		t.Fatalf("click To picker: %v", err)
	}
	tt.Frame()
	if !p.CompareToPickerOpen || p.CompareFromPickerOpen {
		t.Fatalf("unexpected picker open state: from=%v to=%v", p.CompareFromPickerOpen, p.CompareToPickerOpen)
	}
	tt.Type(mid.DisplayChangeID())
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	waitUntil(t, tt, q, "picked mid commit by Change ID", func() bool {
		return !p.CompareToPickerOpen && !p.CompareLoading && p.CompareToRev == mid.CommitID
	})
	if p.CompareToInput != mid.DisplayChangeID() {
		t.Fatalf("To input = %q, want %q", p.CompareToInput, mid.DisplayChangeID())
	}
}

func TestLogMenuCompareWithWorkingCopy(t *testing.T) {
	t.Parallel()
	app, tt, q := newTestApp(t, i18n.LocaleEn)
	wc := jj.Revision{
		CommitID:           "wc11111111111111",
		ChangeID:           "ww11111111111111",
		ChangeIDShort:      "ww",
		Parents:            []string{"feat111111111111"},
		Description:        "current wc",
		CurrentWorkingCopy: true,
	}
	feat := jj.Revision{
		CommitID:      "feat111111111111",
		ChangeID:      "ff11111111111111",
		ChangeIDShort: "ff",
		Parents:       []string{"root000000000000"},
		Description:   "feature branch",
	}
	root := jj.Revision{
		CommitID:      "root000000000000",
		ChangeID:      "zzzzzzzzzzzzzzzz",
		ChangeIDShort: "zz",
		Root:          true,
		Immutable:     true,
	}
	p := attachTestProject(app, "proj-cmp-menu", "demo", t.TempDir(), []jj.Revision{wc, feat, root})
	p.OpID = "op1"
	p.setActiveViewValue(ViewLog)
	tt.Frame()

	// 旧菜单项应已移除。
	if err := tt.RightClick("feature branch"); err != nil {
		t.Fatalf("right-click feature branch: %v", err)
	}
	if len(tt.Menu()) == 0 {
		t.Fatal("expected context menu open on feature branch")
	}
	if err := tt.ChooseMenuItem("Compare and History", "Compare with Parent"); err == nil {
		t.Fatal("expected removed 'Compare with Parent' menu item to be absent")
	}
	tt.CloseMenu()

	// 非当前工作区提交应能直接与当前工作区 (@) 对比。
	if err := tt.RightClick("feature branch"); err != nil {
		t.Fatalf("right-click feature branch: %v", err)
	}
	if err := tt.ChooseMenuItem("Compare and History", "Compare with Working Copy"); err != nil {
		t.Fatalf("choose Compare with Working Copy: %v", err)
	}
	waitUntil(t, tt, q, "compare with working copy settled", func() bool {
		return p.ActiveView == ViewCompare && !p.CompareLoading && !p.CompareAllRevsLoading
	})
	if p.CompareFromRev != feat.CommitID || p.CompareToRev != wc.CommitID {
		t.Fatalf("compare range = (%q, %q), want (%q, %q)", p.CompareFromRev, p.CompareToRev, feat.CommitID, wc.CommitID)
	}
	if p.CompareFromInput != feat.DisplayChangeID() || p.CompareToInput != wc.DisplayChangeID() {
		t.Fatalf("compare inputs = (%q, %q), want (%q, %q)", p.CompareFromInput, p.CompareToInput, feat.DisplayChangeID(), wc.DisplayChangeID())
	}

	// 右键当前工作区 (@) 本身时该菜单项应禁用。
	app.setActiveView(p, ViewLog)
	tt.Frame()
	featRect, ok := tt.Find("feature branch")
	if !ok {
		t.Fatalf("missing feature branch row in texts=%q", tt.Texts())
	}
	wcRect, ok := tt.Find(wc.DisplayChangeID())
	if !ok {
		// RichText 可能拆分 prefix/rest；退回使用 feature branch 上方一行坐标。
		wcRect = ui.Rect{X: featRect.X, Y: featRect.Y - featRect.H - 12, W: featRect.W, H: featRect.H}
		if badgeRect, bok := tt.Find(app.tr.T("badge.working_copy")); bok {
			wcRect.Y = badgeRect.Y
			wcRect.H = badgeRect.H
		}
	}
	tt.RightClickAt(ui.Point{X: wcRect.X+10, Y: wcRect.Y+wcRect.H/2})
	if len(tt.Menu()) == 0 {
		t.Fatal("expected context menu open on @")
	}
	if p.SelectedCommitID != wc.CommitID {
		t.Fatalf("expected @ selected on right-click, got %q (want %q)", p.SelectedCommitID, wc.CommitID)
	}
	if err := tt.ChooseMenuItem("Compare and History", "Compare with Working Copy"); err == nil {
		t.Fatal("expected 'Compare with Working Copy' disabled on @")
	}
	tt.CloseMenu()
	if p.ActiveView != ViewLog {
		t.Fatalf("expected active view to remain ViewLog when disabled, got %v", p.ActiveView)
	}

	// 缺少 WorkingCopy 或 OpID 时也应禁用。
	savedWC := p.WorkingCopy
	p.WorkingCopy = nil
	tt.Frame()
	if err := tt.RightClick("feature branch"); err != nil {
		t.Fatalf("right-click feature branch with nil WC: %v", err)
	}
	if len(tt.Menu()) == 0 {
		t.Fatal("expected context menu open on feature branch with nil WC")
	}
	if err := tt.ChooseMenuItem("Compare and History", "Compare with Working Copy"); err == nil {
		t.Fatal("expected 'Compare with Working Copy' disabled when WorkingCopy is nil")
	}
	tt.CloseMenu()
	p.WorkingCopy = savedWC

	savedOp := p.OpID
	p.OpID = ""
	tt.Frame()
	if err := tt.RightClick("feature branch"); err != nil {
		t.Fatalf("right-click feature branch with empty OpID: %v", err)
	}
	if len(tt.Menu()) == 0 {
		t.Fatal("expected context menu open on feature branch with empty OpID")
	}
	if err := tt.ChooseMenuItem("Compare and History", "Compare with Working Copy"); err == nil {
		t.Fatal("expected 'Compare with Working Copy' disabled when OpID is empty")
	}
	tt.CloseMenu()
	p.OpID = savedOp

	// 校验中文文案。
	tr := i18n.NewTranslator(i18n.LocaleZhHans)
	if got := tr.T("compare.with_working_copy"); got != "与当前工作区对比" {
		t.Fatalf("zh-Hans compare.with_working_copy = %q, want %q", got, "与当前工作区对比")
	}
}
