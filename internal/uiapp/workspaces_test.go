package uiapp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestGraphCurrentWorkspaceBadgeAndWorkspacesDisplay_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createRealTestRepo(t)
	runner := jj.NewExecRunner("jj")
	ctx := context.Background()

	ws2Dir := filepath.Join(shortTempDir(t, "jjgo-ws-"), "ws-feature")
	if res := runner.Run(ctx, jj.RunRequest{
		Dir:  dir,
		Args: []string{"workspace", "add", ws2Dir, "--name", "ws-feature"},
	}); res.Err != nil {
		t.Fatalf("jj workspace add: %v (%s)", res.Err, res.Stderr)
	}
	if err := jj.NewClient(ws2Dir, runner).Describe(ctx, "@", "feat: secondary workspace work"); err != nil {
		t.Fatalf("describe secondary workspace: %v", err)
	}

	app, tt, q := newTestApp(t, i18n.LocaleZhHans)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo and workspaces loaded (zh-Hans)", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && len(p.Workspaces) == 2 && len(p.Revisions) >= 3
	})
	p := app.activeProject()

	if !tt.HasText("当前工作区") {
		t.Fatalf("expected prominent '当前工作区' badge in graph, texts=%q", tt.Texts())
	}
	if slices.Contains(tt.Texts(), "@") {
		t.Fatalf("unexpected bare '@' badge text in UI, texts=%q", tt.Texts())
	}
	for _, want := range []string{"工作区 (2)", "default", "ws-feature", "当前"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q visible in UI, texts=%q", want, tt.Texts())
		}
	}

	var wsFeature jj.Workspace
	for _, ws := range p.Workspaces {
		if ws.Name == "ws-feature" {
			wsFeature = ws
			break
		}
	}
	if wsFeature.TargetCommitID == "" || wsFeature.Root == "" {
		t.Fatalf("missing ws-feature metadata: %+v", wsFeature)
	}

	// 点击侧边栏行中的工作区根路径以跳转到其提交。
	if err := tt.Click(wsFeature.Root); err != nil {
		t.Fatalf("click ws-feature sidebar row: %v", err)
	}
	tt.Frame()
	if p.SelectedCommitID != wsFeature.TargetCommitID {
		t.Fatalf("SelectedCommitID = %q, want %q", p.SelectedCommitID, wsFeature.TargetCommitID)
	}

	// 使用内联操作按钮在新项目标签页中打开 ws-feature。
	if err := tt.Click(app.tr.T("refs.workspace_open_tab") + " ws-feature"); err != nil {
		t.Fatalf("click open ws-feature tab: %v", err)
	}
	waitUntil(t, tt, q, "ws-feature opened in second tab", func() bool {
		ap := app.activeProject()
		if len(app.projectOrder) != 2 || ap == nil || ap.Loading {
			return false
		}
		cur := ap.currentWorkspace()
		return cur != nil && cur.Name == "ws-feature"
	})

	// 同时验证英文本地化。
	appEn, ttEn, qEn := newTestApp(t, i18n.LocaleEn)
	appEn.OpenDirectory(dir)
	waitUntil(t, ttEn, qEn, "repo and workspaces loaded (en)", func() bool {
		ap := appEn.activeProject()
		return ap != nil && !ap.Loading && len(ap.Workspaces) == 2
	})
	if !ttEn.HasText("Current Workspace") {
		t.Fatalf("expected 'Current Workspace' badge in English UI, texts=%q", ttEn.Texts())
	}
	if !ttEn.HasText("Workspaces (2)") {
		t.Fatalf("expected 'Workspaces (2)' header in English UI, texts=%q", ttEn.Texts())
	}
}

type legacyWorkspaceRemoveRunner struct {
	base jj.Runner
}

func (r *legacyWorkspaceRemoveRunner) Run(ctx context.Context, req jj.RunRequest) jj.RunResult {
	if len(req.Args) >= 2 && req.Args[0] == "workspace" && req.Args[1] == "remove" {
		return jj.RunResult{
			ExitCode: 2,
			Stderr:   "error: unrecognized subcommand 'remove'\n",
			Err:      errors.New("exit status 2"),
		}
	}
	return r.base.Run(ctx, req)
}

func TestWorkspaceCreateFromBookmarkAndChangeAndDelete_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createRealTestRepo(t)
	runner := jj.NewExecRunner("jj")
	ctx := context.Background()
	if res := runner.Run(ctx, jj.RunRequest{
		Dir:  dir,
		Args: []string{"bookmark", "create", "feat/auth", "-r", "@-"},
	}); res.Err != nil {
		t.Fatalf("bookmark create: %v (%s)", res.Err, res.Stderr)
	}

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo and bookmark loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && len(p.localBookmarks()) == 1 && len(p.Workspaces) == 1
	})
	p := app.activeProject()

	// 1. 通过书签右键菜单从书签创建工作区。
	bmRect, ok := tt.Find("auth")
	if !ok {
		t.Fatalf("expected bookmark leaf 'auth' in sidebar, texts=%q", tt.Texts())
	}
	tt.RightClickAt(ui.Point{X: bmRect.X+4, Y: bmRect.Y+bmRect.H/2})
	if err := tt.ChooseMenuItem(app.tr.T("refs.workspace_from_bookmark")); err != nil {
		t.Fatalf("choose New Workspace from Bookmark: %v", err)
	}
	tt.Frame()
	if !app.wsCreateDlg.Open || app.wsCreateDlg.Name != "feat-auth" {
		t.Fatalf("unexpected wsCreateDlg state from bookmark: %+v", app.wsCreateDlg)
	}
	featAuthDest := filepath.Join(shortTempDir(t, "jjgo-ws-"), "feat-auth")
	app.wsCreateDlg.Dest = featAuthDest
	app.wsCreateDlg.destSig.Set(featAuthDest)
	app.wsCreateDlg.DestDirty = true
	tt.Frame()

	if err := tt.Click(app.tr.T("dialog.workspace.confirm_create")); err != nil {
		t.Fatalf("click Create Workspace (from bookmark): %v", err)
	}
	waitUntil(t, tt, q, "feat-auth workspace created and opened in tab", func() bool {
		ap := app.activeProject()
		return len(app.projectOrder) == 2 && ap != nil && !ap.Loading && !p.Loading && len(p.Workspaces) == 2
	})

	// 切回主标签页并确认默认工作区不可删除。
	app.switchProject(p.ID)
	tt.Frame()
	if _, hasDelDefault := tt.Find(app.tr.T("refs.workspace_delete") + " default"); hasDelDefault {
		t.Fatalf("default workspace must not expose a delete button, texts=%q", tt.Texts())
	}

	// 2. 通过提交图右键菜单从指定变更创建工作区（OpenAfter=false）。
	rowRect, ok := tt.Find("feat: initial file")
	if !ok {
		t.Fatalf("expected 'feat: initial file' row in log, texts=%q", tt.Texts())
	}
	tt.RightClickAt(ui.Point{X: rowRect.X+10, Y: rowRect.Y+rowRect.H/2})
	if err := tt.ChooseMenuItem(app.tr.T("log.menu.bookmarks"), app.tr.T("refs.workspace_from_change")); err != nil {
		t.Fatalf("choose New Workspace from Change: %v", err)
	}
	tt.Frame()
	if !app.wsCreateDlg.Open {
		t.Fatalf("expected wsCreateDlg open from change context menu")
	}
	wsChangeDest := filepath.Join(shortTempDir(t, "jjgo-ws-"), "ws-change")
	app.wsCreateDlg.nameSig.Set("ws-change")
	app.wsCreateDlg.Dest = wsChangeDest
	app.wsCreateDlg.destSig.Set(wsChangeDest)
	app.wsCreateDlg.DestDirty = true
	app.wsCreateDlg.OpenAfter = false
	app.wsCreateDlg.openAfterSig.Set(false)
	tt.Frame()

	if err := tt.Click(app.tr.T("dialog.workspace.confirm_create")); err != nil {
		t.Fatalf("click Create Workspace (from change): %v", err)
	}
	waitUntil(t, tt, q, "ws-change workspace created", func() bool {
		return !p.Loading && len(p.Workspaces) == 3
	})

	// 3. 使用 jj workspace remove 删除 ws-change -> 删除工作区及磁盘上的目录。
	if err := tt.Click(app.tr.T("refs.workspace_delete") + " ws-change"); err != nil {
		t.Fatalf("click Delete Workspace ws-change: %v", err)
	}
	tt.Frame()
	if !app.confirmDlg.Open {
		t.Fatal("expected delete confirmation dialog for ws-change")
	}
	if err := tt.Click(app.tr.T("dialog.confirm")); err != nil {
		t.Fatalf("confirm delete ws-change: %v", err)
	}
	waitUntil(t, tt, q, "ws-change removed", func() bool {
		return !p.Loading && len(p.Workspaces) == 2
	})
	if _, statErr := os.Stat(wsChangeDest); !os.IsNotExist(statErr) {
		t.Fatalf("expected ws-change folder removed from disk, statErr=%v", statErr)
	}

	// 4. 模拟不支持 workspace remove 的旧版 jj -> 回退为 forget 并显示手动删除提示。
	p.Project.Client.Runner = &legacyWorkspaceRemoveRunner{base: p.Project.Client.Runner}
	if err := tt.Click(app.tr.T("refs.workspace_delete") + " feat-auth"); err != nil {
		t.Fatalf("click Delete Workspace feat-auth: %v", err)
	}
	tt.Frame()
	if err := tt.Click(app.tr.T("dialog.confirm")); err != nil {
		t.Fatalf("confirm delete feat-auth: %v", err)
	}
	waitUntil(t, tt, q, "feat-auth forgotten with manual notice", func() bool {
		return !p.Loading && len(p.Workspaces) == 1 && app.wsForgetNotice.Open && len(app.projectOrder) == 1
	})
	if !tt.HasText(app.tr.T("dialog.workspace.forget_notice_title")) {
		t.Fatalf("expected manual deletion notice dialog, texts=%q", tt.Texts())
	}
	if _, statErr := os.Stat(featAuthDest); statErr != nil {
		t.Fatalf("expected feat-auth folder preserved on disk after forget fallback, statErr=%v", statErr)
	}
	if err := tt.Click(app.tr.T("dialog.workspace.forget_notice_ok")); err != nil {
		t.Fatalf("dismiss forget notice dialog: %v", err)
	}
	if app.wsForgetNotice.Open {
		t.Fatal("expected forget notice dialog closed after clicking OK")
	}
}
