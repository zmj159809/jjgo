package uiapp

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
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
}

func (q *uiQueue) post(fn func()) {
	q.mu.Lock()
	q.pending = append(q.pending, fn)
	q.mu.Unlock()
}

func (q *uiQueue) drain(tt *ui.Tester) {
	for {
		q.mu.Lock()
		batch := q.pending
		q.pending = nil
		q.mu.Unlock()
		if len(batch) == 0 {
			break
		}
		for _, fn := range batch {
			fn()
		}
		tt.Frame()
	}
}

func waitUntil(t *testing.T, tt *ui.Tester, q *uiQueue, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		q.drain(tt)
		tt.Frame()
		if cond() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s (texts=%q)", desc, tt.Texts())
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
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("JJ_CONFIG", filepath.Join(t.TempDir(), "jj-config.toml"))
	dir := t.TempDir()
	runner := jj.NewExecRunner("jj")
	ctx := context.Background()

	if res := runner.Run(ctx, jj.RunRequest{Dir: dir, UseDirOnly: true, Args: []string{"git", "init"}}); res.Err != nil {
		t.Fatalf("jj git init: %v (%s)", res.Err, res.Stderr)
	}
	for _, kv := range [][2]string{
		{"user.name", "UI Tester"},
		{"user.email", "tester@example.com"},
	} {
		if res := runner.Run(ctx, jj.RunRequest{Dir: dir, Args: []string{"config", "set", "--repo", kv[0], kv[1]}}); res.Err != nil {
			t.Fatalf("config set %s: %v (%s)", kv[0], res.Err, res.Stderr)
		}
	}

	target := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(target, []byte("line1\nline2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	client := jj.NewClient(dir, runner)
	if err := client.Commit(ctx, "feat: initial file"); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if err := os.WriteFile(target, []byte("line1\nline2 modified\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Describe(ctx, "@", "wip: edit hello"); err != nil {
		t.Fatalf("Describe: %v", err)
	}
	return dir
}

func newTestApp(t *testing.T, locale string) (*App, *ui.Tester, *uiQueue) {
	return newTestAppWithWatcher(t, locale, nil)
}

func newTestAppWithWatcher(t *testing.T, locale string, factory workspace.WatcherFactory) (*App, *ui.Tester, *uiQueue) {
	t.Helper()
	q := &uiQueue{}
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.DefaultConfig()
	cfg.Locale = locale
	app := NewApp(Options{
		ConfigPath:     cfgPath,
		Config:         cfg,
		Translator:     i18n.NewTranslator(locale),
		WatcherFactory: factory,
		PostUI:         q.post,
	})
	tt := ui.NewTester(app.View, 1280, 820)
	t.Cleanup(func() {
		app.Close()
		app.WaitIdle()
		q.drain(tt)
	})
	return app, tt, q
}

func TestWelcomeThemeAndLocaleSwitch(t *testing.T) {
	app, tt, _ := newTestApp(t, i18n.LocaleEn)

	if !tt.HasText("Open a Jujutsu Repository") {
		t.Fatalf("expected English welcome heading, got %q", tt.Texts())
	}

	// Switch language from EN to zh-Hans.
	if err := tt.Click("EN"); err != nil {
		t.Fatalf("click language toggle: %v", err)
	}
	if app.tr.Locale() != i18n.LocaleZhHans || !tt.HasText("打开 Jujutsu 仓库") {
		t.Fatalf("expected zh-Hans after toggle, locale=%q texts=%q", app.tr.Locale(), tt.Texts())
	}

	// Switch back to EN.
	if err := tt.Click("中文"); err != nil {
		t.Fatalf("click language toggle back: %v", err)
	}
	if app.tr.Locale() != i18n.LocaleEn || !tt.HasText("Open a Jujutsu Repository") {
		t.Fatalf("expected en after toggle back, locale=%q", app.tr.Locale())
	}

	// Open theme menu and switch across Milestone 2 themes (Catppuccin Mocha, Tokyo Night, Nord).
	for _, tc := range []struct {
		curLabel string
		pickText string
		wantID   string
	}{
		{"Follow System", "Catppuccin Mocha", theme.ThemeCatppuccinMocha},
		{"Catppuccin Mocha", "Tokyo Night", theme.ThemeTokyoNight},
		{"Tokyo Night", "Nord", theme.ThemeNord},
		{"Nord", "JetBrains Dark", theme.ThemeJetBrainsDark},
	} {
		if err := tt.Click(tc.curLabel); err != nil {
			t.Fatalf("open theme menu (%s): %v", tc.curLabel, err)
		}
		if err := tt.Click(tc.pickText); err != nil {
			t.Fatalf("pick theme (%s): %v", tc.pickText, err)
		}
		if app.cfg.ThemeID != tc.wantID || !tt.HasText(tc.pickText) {
			t.Fatalf("theme = %q, want %q (texts=%q)", app.cfg.ThemeID, tc.wantID, tt.Texts())
		}
	}
}

func TestOpenRealJJRepoLogAndDiff(t *testing.T) {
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

	// Toggle Diff layout to Unified and back to Split.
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

func TestWorkingCopyDescribeAndConsole(t *testing.T) {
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
	p.WCDescText = "feat: updated from working copy"
	p.WCDescDirty = true
	tt.Frame()

	if err := tt.Click("Save Description"); err != nil {
		t.Fatalf("click Save Description: %v", err)
	}
	waitUntil(t, tt, q, "describe completed and refreshed", func() bool {
		return !p.Loading && p.WorkingCopy != nil && p.WorkingCopy.Summary() == "feat: updated from working copy"
	})

	// Open JJ Console drawer from status bar.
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

func TestDangerConfirmDialogCancelAndConfirm(t *testing.T) {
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

	// Trigger Restore File -> must open confirmation dialog with exact jj command preview.
	if err := tt.Click("Restore File"); err != nil {
		t.Fatalf("click Restore File: %v", err)
	}
	if !app.confirmDlg.Open || !tt.HasText("Command to execute:") || !strings.Contains(app.confirmDlg.CommandPreview, "jj restore --changes-in") {
		t.Fatalf("expected danger confirm dialog with command preview, dlg=%+v texts=%q", app.confirmDlg, tt.Texts())
	}

	// Clicking Cancel dismisses without modifying files.
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	if app.confirmDlg.Open || len(p.WCFiles) != 1 {
		t.Fatalf("expected dialog closed and file intact after Cancel, open=%v files=%d", app.confirmDlg.Open, len(p.WCFiles))
	}

	// Re-open and Confirm -> restores file so working copy has 0 changed files.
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
	requireJJBinary(t)
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("JJ_CONFIG", filepath.Join(t.TempDir(), "jj-config.toml"))
	outerDir, err := os.MkdirTemp("", "jjgo-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(outerDir) })

	runner := jj.NewExecRunner("jj")
	ctx := context.Background()
	if res := runner.Run(ctx, jj.RunRequest{Dir: outerDir, UseDirOnly: true, Args: []string{"git", "init"}}); res.Err != nil {
		t.Fatalf("jj git init outer: %v (%s)", res.Err, res.Stderr)
	}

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
	dir := createRealTestRepo(t)
	runner := jj.NewExecRunner("jj")
	ctx := context.Background()
	if res := runner.Run(ctx, jj.RunRequest{Dir: dir, Args: []string{"bookmark", "create", "main", "-r", "@-"}}); res.Err != nil {
		t.Fatalf("bookmark create: %v (%s)", res.Err, res.Stderr)
	}

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && len(p.Revisions) >= 3 && len(p.localBookmarks()) == 1
	})
	p := app.activeProject()

	// 1. Right-clicking empty space below the last log row must NOT open any menu.
	rootRect, ok := tt.Find("(root)")
	if !ok {
		t.Fatalf("expected (root) row in log, texts=%q", tt.Texts())
	}
	tt.RightClickAt(rootRect.X+10, rootRect.Y+rootRect.H+80)
	if m := tt.Menu(); m != nil {
		t.Fatalf("expected no context menu in empty table space, got %q", m)
	}

	// 2. Right-clicking a non-selected revision row selects it and opens the revision menu.
	rowRect, ok := tt.Find("feat: initial file")
	if !ok {
		t.Fatalf("expected feat: initial file row, texts=%q", tt.Texts())
	}
	tt.RightClickAt(rowRect.X+10, rowRect.Y+rowRect.H/2)
	if m := tt.Menu(); len(m) == 0 || m[0] != "New Here" {
		t.Fatalf("expected revision context menu, got %q", m)
	}
	if p.SelectedRow != 1 {
		t.Fatalf("expected right-clicked row 1 selected, got %d", p.SelectedRow)
	}

	// 3. Close menu before checking bookmark context menu.
	tt.CloseMenu()
	if m := tt.Menu(); m != nil {
		t.Fatalf("expected context menu closed, got %q", m)
	}

	// 4. Right-clicking a bookmark row opens the bookmark menu.
	bmRect, ok := tt.Find("main")
	if !ok {
		t.Fatalf("expected bookmark 'main' in sidebar, texts=%q", tt.Texts())
	}
	tt.RightClickAt(bmRect.X+4, bmRect.Y+bmRect.H/2)
	if m := tt.Menu(); len(m) == 0 || m[0] != "New Change Here (jj new)" {
		t.Fatalf("expected bookmark context menu, got %q", m)
	}
	tt.CloseMenu()
	if m := tt.Menu(); m != nil {
		t.Fatalf("expected bookmark context menu closed, got %q", m)
	}
}
