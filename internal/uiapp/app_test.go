package uiapp

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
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

type uiQueue struct {
	mu      sync.Mutex
	pending []func()
	notify  chan struct{}
}

func (q *uiQueue) post(fn func()) {
	q.mu.Lock()
	q.pending = append(q.pending, fn)
	ch := q.notify
	q.mu.Unlock()
	if ch != nil {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (q *uiQueue) drain(tt *ui.Tester) bool {
	ranAny := false
	for {
		q.mu.Lock()
		batch := q.pending
		q.pending = nil
		q.mu.Unlock()
		if len(batch) == 0 {
			return ranAny
		}
		ranAny = true
		for _, fn := range batch {
			fn()
		}
		tt.Frame()
	}
}

func waitUntil(t *testing.T, tt *ui.Tester, q *uiQueue, desc string, cond func() bool) {
	t.Helper()
	q.drain(tt)
	tt.Frame()
	if cond() {
		return
	}
	deadline := time.NewTimer(20 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(40 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-q.notify:
			if q.drain(tt) {
				tt.Frame()
			}
		case <-ticker.C:
			q.drain(tt)
			tt.Frame()
		case <-deadline.C:
			t.Fatalf("timed out waiting for %s (texts=%q)", desc, tt.Texts())
		}
		if cond() {
			return
		}
	}
}

func requireJJBinary(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("jj"); err != nil {
		t.Skip("jj binary not found in PATH")
	}
}

func createRealTestRepo(t *testing.T) string {
	t.Helper()
	requireJJBinary(t)
	return cachedRealTestRepo(t)
}

func assertCleanReactivity(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal/theme reads: %v", u)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("owned writes outside handlers: %v", w)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Errorf("static effects: %v", se)
	}
	if sw := tt.StoreWrites(); len(sw) > 0 {
		t.Errorf("store writes outside handlers: %v", sw)
	}
	if dm := tt.DisposedMemos(); len(dm) > 0 {
		t.Errorf("disposed memos: %v", dm)
	}
}

func newTestApp(t *testing.T, locale string) (*App, *ui.Tester, *uiQueue) {
	return newTestAppWithWatcher(t, locale, nil)
}

func newTestAppWithWatcher(t *testing.T, locale string, factory workspace.WatcherFactory) (*App, *ui.Tester, *uiQueue) {
	t.Helper()
	return newTestAppWithOptions(t, locale, func(opts *Options) { opts.WatcherFactory = factory })
}

func newTestModel(t *testing.T, locale string) (*App, *uiQueue) {
	t.Helper()
	app, q := makeTestApp(t, locale, nil)
	t.Cleanup(func() {
		app.Close()
		app.WaitIdle()
	})
	return app, q
}

func makeTestApp(t *testing.T, locale string, configure func(*Options)) (*App, *uiQueue) {
	t.Helper()
	ui.TakeTurn(t)
	q := &uiQueue{notify: make(chan struct{}, 1)}
	cfg := config.DefaultConfig()
	cfg.Locale = locale
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	opts := Options{
		ConfigPath: cfgPath,
		Config:     cfg,
		Translator: i18n.NewTranslator(locale),
		PostUI:     q.post,
	}
	if configure != nil {
		configure(&opts)
	}
	if opts.ConfigPath == cfgPath {
		if err := config.Save(cfgPath, opts.Config); err != nil {
			t.Fatalf("seed test config: %v", err)
		}
	}
	return NewApp(opts), q
}

func newTestAppWithOptions(t *testing.T, locale string, configure func(*Options)) (*App, *ui.Tester, *uiQueue) {
	t.Helper()
	app, q := makeTestApp(t, locale, configure)
	tt := ui.NewTester(app.View, 1280, 820)
	t.Cleanup(tt.Close)
	t.Cleanup(func() { assertCleanReactivity(t, tt) })
	t.Cleanup(func() {
		app.Close()
		app.WaitIdle()
		q.drain(tt)
	})
	return app, tt, q
}

func TestWelcomeThemeAndLocaleSwitch(t *testing.T) {
	t.Parallel()
	app, tt, _ := newTestApp(t, i18n.LocaleEn)
	if !tt.HasText("Open a Jujutsu Repository") {
		t.Fatalf("expected English welcome heading, got %q", tt.Texts())
	}
	for _, label := range []string{"EN", "Follow System"} {
		if _, ok := tt.Find(label); ok {
			t.Fatalf("unexpected toolbar control %q", label)
		}
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
	}
	click("Settings")
	click("Follow System")
	click("Catppuccin Mocha")
	click("EN")
	click("中文")
	click("Save")
	if app.cfg.ThemeID != theme.ThemeCatppuccinMocha || app.tr.Locale() != i18n.LocaleZhHans || !tt.HasText("打开 Jujutsu 仓库") {
		t.Fatalf("settings did not apply: theme=%q locale=%q texts=%q", app.cfg.ThemeID, app.tr.Locale(), tt.Texts())
	}
}

func TestOpenRealJJRepoLogAndDiff_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createRealTestRepo(t)
	app, tt, q := newTestApp(t, i18n.LocaleEn)

	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo log and single-file diff loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && !p.DiffLoading && len(p.Revisions) >= 3 && p.DiffResult != nil
	})
	p := app.activeProject()

	if !tt.HasText("wip: edit hello") || !tt.HasText("feat: initial file") {
		t.Fatalf("expected revision summaries in Log view, texts=%q", tt.Texts())
	}
	if p.SelectedFile != "hello.txt" {
		t.Fatalf("SelectedFile = %q, want hello.txt", p.SelectedFile)
	}
	if !strings.Contains(p.DiffResult.Patch, "line2 modified") {
		t.Fatalf("expected patch content, got %q", p.DiffResult.Patch)
	}

	// 将 Diff 布局切换为 Unified，再切回 Split。
	if err := tt.Click("Unified"); err != nil {
		t.Fatalf("click Unified: %v", err)
	}
	if p.DiffLayout != editor.DiffUnified {
		t.Fatalf("expected DiffUnified, got %v", p.DiffLayout)
	}
	if err := tt.Click("Split"); err != nil {
		t.Fatalf("click Split: %v", err)
	}
	if p.DiffLayout != editor.DiffSplit {
		t.Fatalf("expected DiffSplit, got %v", p.DiffLayout)
	}
}

func TestWorkingCopyDescribeAndConsole_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createRealTestRepo(t)
	app, tt, q := newTestApp(t, i18n.LocaleEn)

	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && p.WorkingCopy != nil
	})

	if err := tt.Click("Working Copy"); err != nil {
		t.Fatalf("click Working Copy tab: %v", err)
	}
	if !tt.HasText("Working Copy (@)") {
		t.Fatalf("expected Working Copy header, texts=%q", tt.Texts())
	}

	p := app.activeProject()
	p.WCDescTextSig.Set("feat: updated from working copy")
	p.WCDescDirty = true
	tt.Frame()

	if err := tt.Click("Save Description"); err != nil {
		t.Fatalf("click Save Description: %v", err)
	}
	waitUntil(t, tt, q, "describe completed and refreshed", func() bool {
		return !p.Loading && p.WorkingCopy != nil && p.WorkingCopy.Summary() == "feat: updated from working copy"
	})

	// 从状态栏打开 JJ 控制台抽屉。
	var consoleBtnText string
	for _, txt := range tt.Texts() {
		if strings.HasPrefix(txt, "JJ Console (") {
			consoleBtnText = txt
			break
		}
	}
	if consoleBtnText == "" {
		t.Fatalf("JJ Console toggle button not found in texts %q", tt.Texts())
	}
	if err := tt.Click(consoleBtnText); err != nil {
		t.Fatalf("click JJ Console button: %v", err)
	}
	if !app.consoleOpen || !tt.HasText("JJ Command Console") {
		t.Fatalf("expected console drawer open, open=%v texts=%q", app.consoleOpen, tt.Texts())
	}
}

func TestDangerConfirmDialogCancelAndConfirm_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createRealTestRepo(t)
	app, tt, q := newTestApp(t, i18n.LocaleEn)

	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && p.WorkingCopy != nil && len(p.WCFiles) == 1
	})

	if err := tt.Click("Working Copy"); err != nil {
		t.Fatalf("click Working Copy: %v", err)
	}
	p := app.activeProject()
	waitUntil(t, tt, q, "wc diff loaded", func() bool {
		return !p.DiffLoading && p.WCSelectedFile == "hello.txt"
	})

	// 触发恢复文件 -> 必须打开带精确 jj 命令预览的确认对话框。
	if err := tt.Click("Restore File"); err != nil {
		t.Fatalf("click Restore File: %v", err)
	}
	if !app.confirmDlg.Open || !tt.HasText("Command to execute:") || !strings.Contains(app.confirmDlg.CommandPreview, "jj restore --changes-in") {
		t.Fatalf("expected danger confirm dialog with command preview, dlg=%+v texts=%q", app.confirmDlg, tt.Texts())
	}

	// 点击取消会关闭对话框且不修改文件。
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	if app.confirmDlg.Open || len(p.WCFiles) != 1 {
		t.Fatalf("expected dialog closed and file intact after Cancel, open=%v files=%d", app.confirmDlg.Open, len(p.WCFiles))
	}

	// 重新打开并确认 -> 恢复文件，使工作副本没有变更文件。
	if err := tt.Click("Restore File"); err != nil {
		t.Fatalf("click Restore File again: %v", err)
	}
	if err := tt.Click("Confirm"); err != nil {
		t.Fatalf("click Confirm: %v", err)
	}
	waitUntil(t, tt, q, "restore completed", func() bool {
		return !p.Loading && len(p.WCFiles) == 0
	})
}

func TestOpenNestedGitRepoPromptsColocateDialog(t *testing.T) {
	t.Parallel()
	requireJJBinary(t)
	outerDir, err := os.MkdirTemp("", "jjgo-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(outerDir) })

	cachedShortM3BaseRepo(t, outerDir)

	nestedGit := filepath.Join(outerDir, "git-only")
	if err := os.MkdirAll(nestedGit, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", nestedGit).CombinedOutput(); err != nil {
		t.Skipf("git init unavailable: %v (%s)", err, string(out))
	}
	if err := os.WriteFile(filepath.Join(nestedGit, "README.md"), []byte("git only\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", nestedGit, "add", "README.md").CombinedOutput(); err != nil {
		t.Fatalf("git add: %v (%s)", err, string(out))
	}
	if out, err := exec.Command("git", "-C", nestedGit, "-c", "user.name=Git Tester", "-c", "user.email=git@example.com", "commit", "-m", "init").CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v (%s)", err, string(out))
	}

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(nestedGit)
	waitUntil(t, tt, q, "colocate dialog opened", func() bool {
		return app.colocateDlg.Open
	})

	if len(app.projectOrder) != 0 {
		t.Fatalf("expected no project opened before colocate confirmation, got %v", app.projectOrder)
	}
	wantInfo, err := os.Stat(nestedGit)
	if err != nil {
		t.Fatal(err)
	}
	gotInfo, err := os.Stat(app.colocateDlg.Dir)
	if err != nil {
		t.Fatalf("stat colocateDlg.Dir %q: %v", app.colocateDlg.Dir, err)
	}
	if !os.SameFile(wantInfo, gotInfo) {
		t.Fatalf("colocateDlg.Dir = %q, want %q", app.colocateDlg.Dir, nestedGit)
	}
	if !tt.HasText("Initialize Jujutsu in Git Repository") {
		t.Fatalf("expected colocate dialog title in UI, texts=%q", tt.Texts())
	}

	if err := tt.Click("Initialize & Open"); err != nil {
		t.Fatalf("click Initialize & Open: %v", err)
	}
	waitUntil(t, tt, q, "nested git repo initialized and opened", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && !app.globalLoading
	})

	if len(app.projectOrder) != 1 {
		t.Fatalf("expected 1 open project after colocate init, got %v", app.projectOrder)
	}
	p := app.activeProject()
	projInfo, err := os.Stat(p.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(wantInfo, projInfo) {
		t.Fatalf("opened project path = %q, want %q (not outer %q)", p.Path, nestedGit, outerDir)
	}
	if jjInfo, err := os.Stat(filepath.Join(nestedGit, ".jj")); err != nil || !jjInfo.IsDir() {
		t.Fatalf("expected .jj directory created inside %q, err=%v", nestedGit, err)
	}
}

func TestContextMenuTargetAccuracyAndLeftClickDismiss(t *testing.T) {
	t.Parallel()
	app, tt, _ := newTestApp(t, i18n.LocaleEn)
	p := attachTestProject(app, "p-ctx-menu", "ctx-menu", "/tmp/ctx-menu", []jj.Revision{
		{
			ChangeID:           "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			ChangeIDShort:      "aa",
			CommitID:           "1111111111111111111111111111111111111111",
			Parents:            []string{"2222222222222222222222222222222222222222"},
			Description:        "wip: edit hello",
			CurrentWorkingCopy: true,
		},
		{
			ChangeID:       "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			ChangeIDShort:  "bb",
			CommitID:       "2222222222222222222222222222222222222222",
			Parents:        []string{"0000000000000000000000000000000000000000"},
			Description:    "feat: initial file",
			LocalBookmarks: jj.RefList{"main"},
		},
		{
			ChangeID:      "zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz",
			ChangeIDShort: "zz",
			CommitID:      "0000000000000000000000000000000000000000",
			Immutable:     true,
			Empty:         true,
			Root:          true,
		},
	})
	p.Bookmarks = []jj.Bookmark{
		{Name: "main", Present: true, TargetCommitID: "2222222222222222222222222222222222222222", TargetChangeID: "bbbbbbbb"},
	}
	tt.Frame()
	tt.Frame()

	// 1. 右键点击最后一行日志下方的空白区域时不得打开任何菜单。
	rootRect, ok := tt.Find("(root)")
	if !ok {
		t.Fatalf("expected (root) row in log, texts=%q", tt.Texts())
	}
	tt.RightClickAt(ui.Point{X: rootRect.X+10, Y: rootRect.Y+rootRect.H+80})
	if m := tt.Menu(); m != nil {
		t.Fatalf("expected no context menu in empty table space, got %q", m)
	}

	// 2. 右键点击未选中的修订行时选中该行并打开修订菜单。
	rowRect, ok := tt.Find("feat: initial file")
	if !ok {
		t.Fatalf("expected feat: initial file row, texts=%q", tt.Texts())
	}
	tt.RightClickAt(ui.Point{X: rowRect.X+10, Y: rowRect.Y+rowRect.H/2})
	if m := tt.Menu(); len(m) == 0 || m[0] != "New Here" {
		t.Fatalf("expected revision context menu, got %q", m)
	}
	if p.SelectedRow != 1 {
		t.Fatalf("expected right-clicked row 1 selected, got %d", p.SelectedRow)
	}
	if slices.Contains(tt.Menu(), app.tr.T("merge.open")) {
		t.Fatal("unexpected resolve action for a conflict-free revision")
	}
	if !slices.Contains(tt.Menu(), app.tr.T("detail.copy_change")) {
		t.Fatalf("change context menu is missing copy action: %q", tt.Menu())
	}
	selected := p.selectedRevision()
	if selected == nil {
		t.Fatal("right-clicked commit was not selected")
	}
	if err := tt.ChooseMenuItem(app.tr.T("detail.copy_change")); err != nil {
		t.Fatal(err)
	}
	if got, want := tt.Clipboard(), selected.DisplayChangeID(); got != want {
		t.Fatalf("copied change ID = %q, want %q", got, want)
	}

	// 3. 检查书签右键菜单前先关闭当前菜单。
	tt.CloseMenu()
	if m := tt.Menu(); m != nil {
		t.Fatalf("expected context menu closed, got %q", m)
	}

	// Rebase 使用所点击的节点作为目标，即使是不可变历史。
	for _, key := range []string{"node.rebase"} {
		tt.RightClickAt(ui.Point{X: rootRect.X+10, Y: rootRect.Y+rootRect.H/2})
		if err := tt.ChooseMenuItem(app.tr.T(key)); err != nil {
			t.Fatal(err)
		}
		if !app.confirmDlg.Open {
			t.Fatalf("%s did not request confirmation", key)
		}
		if err := tt.Click("Cancel"); err != nil {
			t.Fatal(err)
		}
		if app.confirmDlg.Open {
			t.Fatal("cancel did not dismiss confirmation")
		}
	}

	// 4. 右键点击书签行打开书签菜单。
	bmRect, ok := tt.Find("main")
	if !ok {
		t.Fatalf("expected bookmark 'main' in sidebar, texts=%q", tt.Texts())
	}
	tt.RightClickAt(ui.Point{X: bmRect.X+4, Y: bmRect.Y+bmRect.H/2})
	if m := tt.Menu(); len(m) == 0 || m[0] != "Switch to Bookmark" {
		t.Fatalf("expected bookmark context menu, got %q", m)
	}
	tt.CloseMenu()
	if m := tt.Menu(); m != nil {
		t.Fatalf("expected bookmark context menu closed, got %q", m)
	}
}

type staleOnceRunner struct {
	inner    jj.Runner
	injected atomic.Bool
}

func (r *staleOnceRunner) Run(ctx context.Context, req jj.RunRequest) jj.RunResult {
	if len(req.Args) >= 2 && req.Args[0] == "op" && req.Args[1] == "log" &&
		!slices.Contains(req.Args, "--ignore-working-copy") && r.injected.CompareAndSwap(false, true) {
		return jj.RunResult{
			Stderr:   "Error: The working copy is stale (not updated since operation ec3dee34dcd1).\n\nHint: Run `jj workspace update-stale` to update it.",
			ExitCode: 1,
			Err:      errors.New("exit status 1"),
		}
	}
	return r.inner.Run(ctx, req)
}

func TestOpeningStaleWorkspaceOffersRepair(t *testing.T) {
	t.Parallel()
	app, tt, q := newTestApp(t, i18n.LocaleEn)
	root := createRealTestRepo(t)
	p := attachTestProject(app, "stale-open", "stale-open", root, nil)
	p.OpenErrorDialogOnFailure = true
	runner := &staleOnceRunner{inner: jj.NewExecRunner("jj")}
	p.Project.Client = jj.NewClient(root, runner)

	app.RefreshProject(p, true)
	waitUntil(t, tt, q, "stale workspace error", func() bool {
		return !p.Loading && p.StatusErr != ""
	})
	if !tt.HasText("Could not open repository") {
		t.Fatalf("stale workspace did not open a repair dialog: %q", tt.Texts())
	}
	if !tt.HasText("jj workspace update-stale") {
		t.Fatalf("stale workspace dialog has no repair action: %q", tt.Texts())
	}
	if err := tt.Click("Update Stale Workspace"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "workspace loaded after stale repair", func() bool {
		return !p.Loading && p.WorkingCopy != nil && len(p.Revisions) != 0
	})
	if logs := runner.inner.(*jj.ExecRunner).Logs(); !slices.ContainsFunc(logs, func(entry jj.CommandLogEntry) bool {
		return strings.Contains(entry.Command, "workspace update-stale") && entry.ExitCode == 0
	}) {
		t.Fatalf("stale workspace repair command was not recorded as successful: %+v", logs)
	}
	if result := runner.inner.Run(context.Background(), jj.RunRequest{Dir: root, Args: []string{"status"}}); result.Err != nil {
		t.Fatalf("jj status after repair failed: %v (%s)", result.Err, result.Stderr)
	}
}

func TestAppendCommandLogCappedAndClearsTail(t *testing.T) {
	t.Parallel()
	app, _, _ := newTestApp(t, i18n.LocaleEn)
	for i := 1; i <= jj.MaxLogHistory+5; i++ {
		app.appendCommandLog(jj.CommandLogEntry{ID: uint64(i), Command: "cmd"})
	}
	if len(app.commandLogs) != jj.MaxLogHistory {
		t.Fatalf("len(commandLogs) = %d, want %d", len(app.commandLogs), jj.MaxLogHistory)
	}
	if app.commandLogs[0].ID != 6 || app.commandLogs[jj.MaxLogHistory-1].ID != jj.MaxLogHistory+5 {
		t.Fatalf("unexpected log window: first=%d last=%d", app.commandLogs[0].ID, app.commandLogs[jj.MaxLogHistory-1].ID)
	}
	full := app.commandLogs[:cap(app.commandLogs)]
	for i := jj.MaxLogHistory; i < len(full); i++ {
		if full[i].ID != 0 || full[i].Command != "" {
			t.Fatalf("evicted tail slot %d was not cleared: %+v", i, full[i])
		}
	}
	// Out-of-order ID falls back to runner.Logs() snapshot.
	app.appendCommandLog(jj.CommandLogEntry{ID: 1, Command: "old"})
	if len(app.commandLogs) != len(app.runner.Logs()) {
		t.Fatalf("out-of-order fallback did not sync with runner.Logs(): got %d want %d", len(app.commandLogs), len(app.runner.Logs()))
	}
}
