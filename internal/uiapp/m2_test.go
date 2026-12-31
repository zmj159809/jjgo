package uiapp

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/theme"
)

func TestBookmarkTreeKeepsFullRefIdentity(t *testing.T) {
	t.Parallel()
	root := buildBookmarkTree([]jj.Bookmark{
		{Name: "main"},
		{Name: "feat/ui/sidebar", Remote: "origin"},
		{Name: "feat/ui/sidebar", Remote: "upstream"},
		{Name: "feat/search"},
	})
	if len(root.leaves) != 1 || root.leaves[0].Name != "main" {
		t.Fatalf("unexpected root bookmarks: %+v", root.leaves)
	}
	feat := root.folders["feat"]
	if feat == nil || len(feat.leaves) != 1 || feat.leaves[0].Name != "feat/search" {
		t.Fatalf("unexpected feat folder: %+v", feat)
	}
	uiFolder := feat.folders["ui"]
	if uiFolder == nil || len(uiFolder.leaves) != 2 || uiFolder.leaves[0].FullName() != "feat/ui/sidebar@origin" || uiFolder.leaves[1].FullName() != "feat/ui/sidebar@upstream" {
		t.Fatalf("unexpected nested bookmarks: %+v", uiFolder)
	}
}

func TestBookmarkSidebarPrimaryFirst(t *testing.T) {
	t.Parallel()
	a, _ := newTestModel(t, i18n.LocaleEn)
	p := &ProjectUIState{}
	root := buildBookmarkTree([]jj.Bookmark{
		{Name: "aaa", Present: true},
		{Name: "feat/main", Present: true},
		{Name: "master", Present: true},
		{Name: "main", Present: true},
	})
	ui.TakeTurn(t)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { a.renderBookmarkTree(p, "local:", root, 0, false) })
	}, 320, 240)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.Frame()
	main, okMain := tt.Find("main")
	master, okMaster := tt.Find("master")
	folder, okFolder := tt.Find("feat")
	other, okOther := tt.Find("aaa")
	_, oldLabel := tt.Find("feat/")
	if !okMain || !okMaster || !okFolder || !okOther || oldLabel || !(main.Y < master.Y && master.Y < folder.Y && folder.Y < other.Y) {
		t.Fatalf("unexpected bookmark order or labels: %v", tt.Texts())
	}
}

func createNamedTestRepo(t *testing.T, folderName, desc string) string {
	t.Helper()
	requireJJBinary(t)
	dir := filepath.Join(shortTempDir(t, "jjgo-n-"), folderName)
	cachedNamedBaseRepo(t, dir)
	runner := jj.NewExecRunner("jj")
	ctx := context.Background()
	client := jj.NewClient(dir, runner)
	if err := client.Describe(ctx, "@", desc); err != nil {
		t.Fatalf("Describe: %v", err)
	}
	return dir
}

func TestMultiProjectTabsAndExternalWatcherRefresh_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()

	dirAlpha := createNamedTestRepo(t, "alpha-repo", "alpha initial")
	dirBeta := createNamedTestRepo(t, "beta-repo", "beta initial")

	var mu sync.Mutex
	triggers := make(map[string]func())
	factory := func(_ context.Context, dir string, onChange func()) (func(), error) {
		mu.Lock()
		triggers[dir] = onChange
		mu.Unlock()
		return func() {}, nil
	}

	app, tt, q := newTestAppWithWatcher(t, i18n.LocaleEn, factory)

	app.OpenDirectory(dirAlpha)
	waitUntil(t, tt, q, "alpha loaded", func() bool {
		p := app.activeProject()
		return p != nil && p.Name == "alpha-repo" && !p.Loading && len(p.Revisions) >= 2
	})

	app.OpenDirectory(dirBeta)
	waitUntil(t, tt, q, "beta loaded", func() bool {
		p := app.activeProject()
		return p != nil && p.Name == "beta-repo" && !p.Loading && len(p.Revisions) >= 2
	})

	if len(app.projectOrder) != 2 {
		t.Fatalf("expected 2 open tabs, got %d", len(app.projectOrder))
	}

	// 将 beta 切换到 Working Copy，然后点击 alpha-repo 标签 -> alpha 仍停留在 Log 视图。
	if err := tt.Click("Working Copy"); err != nil {
		t.Fatalf("click Working Copy: %v", err)
	}
	if err := tt.Click("alpha-repo"); err != nil {
		t.Fatalf("click alpha-repo tab: %v", err)
	}
	alphaProj := app.activeProject()
	if alphaProj.Name != "alpha-repo" || alphaProj.ActiveView != ViewLog {
		t.Fatalf("expected alpha-repo in ViewLog, got name=%q view=%v", alphaProj.Name, alphaProj.ActiveView)
	}

	// 模拟 alpha-repo 中的外部 jj CLI 变更并触发其 watcher。
	runner := jj.NewExecRunner("jj")
	if err := jj.NewClient(dirAlpha, runner).Describe(context.Background(), "@", "alpha external update"); err != nil {
		t.Fatalf("external describe: %v", err)
	}
	// jj root 可能将临时目录的短路径或符号链接展开为实际路径。
	opHeadsAlpha, err := jj.ResolveOpHeadsDir(alphaProj.Path)
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	trig := triggers[opHeadsAlpha]
	mu.Unlock()
	if trig == nil {
		t.Fatalf("missing watcher trigger for %q", opHeadsAlpha)
	}
	trig()
	waitUntil(t, tt, q, "alpha refreshed from external watcher", func() bool {
		return alphaProj.WorkingCopy != nil && alphaProj.WorkingCopy.Summary() == "alpha external update"
	})

	// 关闭 alpha-repo 标签 -> beta-repo 变为活动标签并保留 ViewWorkingCopy。
	app.closeProject(alphaProj.ID)
	tt.Frame()
	if len(app.projectOrder) != 1 || app.activeProject().Name != "beta-repo" || app.activeProject().ActiveView != ViewWorkingCopy {
		t.Fatalf("unexpected state after closing alpha: order=%v active=%v", app.projectOrder, app.activeProject())
	}
}

func TestBookmarkSidebarQuickSwitchAndDeleteConfirm_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()

	dir := createNamedTestRepo(t, "bm-repo", "feat: target commit")
	app, tt, q := newTestApp(t, i18n.LocaleEn)

	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && p.WorkingCopy != nil
	})
	p := app.activeProject()

	// 修订操作位于提交图行上，而非详情卡片中。
	if tt.HasText("New Here") {
		t.Fatal("duplicate detail action")
	}
	row, ok := tt.Find("feat: target commit")
	if !ok {
		t.Fatal("missing revision row")
	}
	tt.RightClickAt(ui.Point{X: row.X+5, Y: row.Y+row.H/2})
	if err := tt.ChooseMenuItem("Bookmarks and Workspaces", "Create Bookmark"); err != nil {
		t.Fatalf("click Create Bookmark: %v", err)
	}
	if !app.bookmarkDlg.Open {
		t.Fatal("expected bookmarkDlg open")
	}
	app.bookmarkDlg.nameSig.Set("feat/m2")
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("save bookmark: %v", err)
	}
	waitUntil(t, tt, q, "bookmark created", func() bool {
		return !p.Loading && len(p.localBookmarks()) == 1 && p.localBookmarks()[0].Name == "feat/m2"
	})

	if err := tt.Click("feat"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, visible := tt.Find("m2"); visible || !p.CollapsedBookmarkFolders["local:feat/"] {
		t.Fatalf("bookmark folder did not collapse: %v", p.CollapsedBookmarkFolders)
	}
	p.RefsSearchSig.Set("feat/m2")
	tt.Frame()
	if _, visible := tt.Find("m2"); !visible {
		t.Fatal("search did not expand the matching bookmark folder")
	}
	p.RefsSearchSig.Set("")
	tt.Frame()
	if _, visible := tt.Find("m2"); visible {
		t.Fatal("clearing search did not restore collapsed state")
	}
	if err := tt.Click("feat"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	oldWC := p.WorkingCopy.CommitID
	bm, ok := tt.Find("m2")
	if !ok {
		t.Fatal("bookmark missing from sidebar")
	}
	tt.RightClickAt(ui.Point{X: bm.X+4, Y: bm.Y+bm.H/2})
	if err := tt.ChooseMenuItem("Switch to Bookmark"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "switched via jj new", func() bool {
		return !p.Loading && p.WorkingCopy != nil && p.WorkingCopy.CommitID != oldWC
	})

	// 通过统一的危险确认对话框删除书签。
	app.promptBookmarkDelete(p, p.localBookmarks()[0])
	tt.Frame()
	if !app.confirmDlg.Open || app.confirmDlg.CommandPreview != jj.FormatCommandPreview(jj.BookmarkDeleteArgs("feat/m2")...) {
		t.Fatalf("expected danger confirm for bookmark delete, dlg=%+v", app.confirmDlg)
	}
	if err := tt.Click("Confirm"); err != nil {
		t.Fatalf("confirm bookmark delete: %v", err)
	}
	waitUntil(t, tt, q, "bookmark deleted", func() bool {
		return !p.Loading && len(p.localBookmarks()) == 0
	})
}

func TestHistoryRewriteOperationsAndSettings_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()

	dir := createNamedTestRepo(t, "hist-repo", "feat: two files")
	app, tt, q := newTestApp(t, i18n.LocaleEn)

	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && p.WorkingCopy != nil && len(p.WCFiles) == 2
	})
	p := app.activeProject()

	// 切换到 Working Copy 并全选文件，然后在打开 Split 对话框前取消勾选 b.txt。
	if err := tt.Click("Working Copy"); err != nil {
		t.Fatalf("click Working Copy: %v", err)
	}
	if err := tt.Click("Select All"); err != nil {
		t.Fatalf("click Select All: %v", err)
	}
	*p.wcCheckPtr("b.txt") = false
	tt.Frame()
	if got := p.checkedWCPaths(); len(got) != 1 || got[0] != "a.txt" {
		t.Fatalf("checkedWCPaths = %v, want [a.txt]", got)
	}

	// 打开 Split 对话框 -> a.txt 已预勾选 -> 确认拆分。
	if err := tt.Click("Split…"); err != nil {
		t.Fatalf("click Split…: %v", err)
	}
	if !app.splitDlg.Open {
		t.Fatal("expected split dialog open")
	}
	app.splitDlg.Message = "feat: only a"
	tt.Frame()
	if err := tt.Click("Split"); err != nil {
		t.Fatalf("confirm Split: %v", err)
	}
	waitUntil(t, tt, q, "split completed", func() bool {
		return !p.Loading && len(p.WCFiles) == 1 && p.WCFiles[0].Path == "b.txt"
	})

	// 打开 Operations 视图 -> 验证操作日志与详情已加载 -> 触发恢复确认对话框。
	if err := tt.Click("Operations"); err != nil {
		t.Fatalf("click Operations: %v", err)
	}
	// 无头 ui.Tester 不会自动过期 Toast；Split 成功提示位于 ToastTopEnd，会遮挡右上角的 Revert Operation 按钮。
	if tt.HasText("Close") {
		_ = tt.Click("Close")
	}
	waitUntil(t, tt, q, "operations and op show loaded", func() bool {
		return !p.OpShowLoading && len(p.Operations) >= 3 && strings.TrimSpace(p.OpShowText) != ""
	})
	if !tt.HasText("Operations Timeline (jj op log)") {
		t.Fatalf("expected Operations header, texts=%q", tt.Texts())
	}

	// 选择更早的操作（索引 1，非当前）并通过危险确认对话框恢复它。
	p.OpSelectedRow = 1
	p.SelectedOpIDSig.Set(p.Operations[1].ID)
	aTargetOp := p.Operations[1].ID
	aLoadOp := p.OpID
	app.loadOpShow(p, aLoadOp, aTargetOp)
	waitUntil(t, tt, q, "older op show loaded", func() bool {
		return !p.OpShowLoading && p.SelectedOpID == aTargetOp
	})
	if err := tt.Click("Revert Operation (jj op revert)"); err != nil {
		t.Fatalf("click Revert Operation: %v", err)
	}
	if !app.confirmDlg.Open || app.confirmDlg.CommandPreview != "jj op revert -- "+aTargetOp {
		t.Fatalf("expected confirmation for selected operation, dlg=%+v", app.confirmDlg)
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if p.OpID != aLoadOp {
		t.Fatal("canceling revert changed the operation")
	}
	if err := tt.Click("Restore to Operation (jj op restore)"); err != nil {
		t.Fatalf("click Restore to Operation: %v", err)
	}
	if !app.confirmDlg.Open || !strings.Contains(app.confirmDlg.CommandPreview, "jj op restore -- "+aTargetOp) {
		t.Fatalf("expected danger confirm for op restore, dlg=%+v", app.confirmDlg)
	}
	if err := tt.Click("Confirm"); err != nil {
		t.Fatalf("confirm op restore: %v", err)
	}
	waitUntil(t, tt, q, "op restore completed", func() bool {
		return !p.Loading && len(p.WCFiles) == 2
	})

	// 打开设置对话框，实时将主题切换为 Nord 并保存。
	app.openSettingsDialog()
	tt.Frame()
	if !tt.HasText("Settings") {
		t.Fatalf("expected Settings dialog, texts=%q", tt.Texts())
	}
	app.settingsDlg.ThemeID = theme.ThemeNord
	app.settingsDlg.LogLimitText = "150"
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("save Settings: %v", err)
	}
	if app.cfg.ThemeID != theme.ThemeNord || app.cfg.LogLimit != 150 {
		t.Fatalf("settings not applied: theme=%q limit=%d", app.cfg.ThemeID, app.cfg.LogLimit)
	}
}

func TestPushDialogDryRunAndDeletedDangerConfirm_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()

	dir := createNamedTestRepo(t, "push-repo", "feat: pushable")
	bareDir := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--bare", bareDir).CombinedOutput(); err != nil {
		t.Skipf("git init --bare unavailable: %v (%s)", err, string(out))
	}
	runner := jj.NewExecRunner("jj")
	ctx := context.Background()
	if res := runner.Run(ctx, jj.RunRequest{Dir: dir, Args: []string{"git", "remote", "add", "origin", bareDir}}); res.Err != nil {
		t.Fatalf("git remote add: %v", res.Err)
	}
	if res := runner.Run(ctx, jj.RunRequest{Dir: dir, Args: []string{"bookmark", "create", "main", "-r", "@"}}); res.Err != nil {
		t.Fatalf("bookmark create: %v", res.Err)
	}

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && len(p.Remotes) == 1
	})

	if err := tt.Click("Push"); err != nil {
		t.Fatalf("click Push: %v", err)
	}
	waitUntil(t, tt, q, "push dry-run completed", func() bool {
		return app.pushDlg.Open && !app.pushDlg.DryRunLoading
	})

	// 将范围切换为 --all，使 dry-run 显示 main 书签。
	app.pushDlg.Scope = "all"
	app.pushDlg.scopeSig.Set("all")
	app.runPushDryRun(app.activeProject())
	waitUntil(t, tt, q, "push dry-run all completed", func() bool {
		return !app.pushDlg.DryRunLoading && strings.Contains(app.pushDlg.DryRunOut, "main")
	})

	// 将范围切换为 --deleted，并验证点击 Push Now 会打开危险确认对话框。
	app.pushDlg.Scope = "deleted"
	app.pushDlg.scopeSig.Set("deleted")
	waitUntil(t, tt, q, "push dry-run deleted completed", func() bool {
		return !app.pushDlg.DryRunLoading
	})
	if err := tt.Click("Push Now"); err != nil {
		t.Fatalf("click Push Now: %v", err)
	}
	if !app.confirmDlg.Open || !strings.Contains(app.confirmDlg.CommandPreview, "--deleted") {
		t.Fatalf("expected danger confirm for deleted push, dlg=%+v", app.confirmDlg)
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("cancel danger confirm: %v", err)
	}
}

func TestBookmarkRenameTrackedKeepsLocalAndRemoteBookmarksVisible_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()

	dir := createNamedTestRepo(t, "bm-rename-repo", "feat: pushable")
	bareDir := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--bare", bareDir).CombinedOutput(); err != nil {
		t.Skipf("git init --bare unavailable: %v (%s)", err, string(out))
	}

	runner := jj.NewExecRunner("jj")
	ctx := context.Background()
	if res := runner.Run(ctx, jj.RunRequest{Dir: dir, Args: []string{"git", "remote", "add", "origin", bareDir}}); res.Err != nil {
		t.Fatalf("git remote add: %v (%s)", res.Err, res.Stderr)
	}
	client := jj.NewClient(dir, runner)
	opID, err := client.CurrentOpID(ctx, false)
	if err != nil {
		t.Fatalf("CurrentOpID: %v", err)
	}
	revs, err := client.Log(ctx, opID, "@", 1)
	if err != nil || len(revs) == 0 {
		t.Fatalf("Log @: %v", err)
	}
	if err := client.BookmarkCreate(ctx, "dev", revs[0].CommitID); err != nil {
		t.Fatalf("BookmarkCreate: %v", err)
	}
	if _, err := client.GitPush(ctx, jj.GitPushOptions{Remote: "origin", Bookmarks: []string{"dev"}}); err != nil {
		t.Fatalf("GitPush dev: %v", err)
	}

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo and tracked bookmark loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && len(p.localBookmarks()) == 1 && len(p.visibleRemoteBookmarks(true)) == 1
	})
	p := app.activeProject()

	app.openBookmarkRenameDialog(p, "dev")
	app.bookmarkDlg.nameSig.Set("feature/review")
	tt.Frame()
	if err := tt.Click(app.tr.T("dialog.save")); err != nil {
		t.Fatalf("click Save rename: %v", err)
	}
	waitUntil(t, tt, q, "bookmark renamed and reloaded", func() bool {
		return !p.Loading && len(p.localBookmarks()) == 2
	})
	tt.Frame()

	var hasFeature, hasDeletedDev, hasRemoteDev bool
	for _, bm := range p.Bookmarks {
		switch {
		case bm.Name == "feature/review" && !bm.IsRemote() && bm.Present:
			hasFeature = true
		case bm.Name == "dev" && !bm.IsRemote() && !bm.Present:
			hasDeletedDev = true
		case bm.Name == "dev" && bm.Remote == "origin" && bm.Present && bm.Tracked:
			hasRemoteDev = true
		}
	}
	if !hasFeature || !hasDeletedDev || !hasRemoteDev {
		t.Fatalf("unexpected bookmarks after rename: %+v", p.Bookmarks)
	}

	for _, want := range []string{"feature", "review", "dev", app.tr.T("refs.deleted_local"), "dev@origin"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q visible in sidebar after rename, texts=%q", want, tt.Texts())
		}
	}
}
