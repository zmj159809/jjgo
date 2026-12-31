package uiapp

import (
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
)

func TestCorruptConfigRemainsUntouched(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	const broken = "{invalid json"
	if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	_, loadErr := config.Load(path)
	app := NewApp(Options{ConfigPath: path, ConfigLoadError: loadErr, Config: config.DefaultConfig()})
	ui.TakeTurn(t)
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	if !tt.HasText("Settings are read-only this session") {
		t.Fatalf("expected a visible configuration error: %q", tt.Texts())
	}
	app.setTheme(theme.ThemeSystem)
	if data, err := os.ReadFile(path); err != nil || string(data) != broken {
		t.Fatalf("corrupt config was replaced: %q, %v", data, err)
	}
}

func TestPreferencesSixTabsLivePreviewRollbackAndSave(t *testing.T) {
	t.Parallel()
	app, tt, _ := newTestApp(t, i18n.LocaleEn)

	if app.appIcon == nil {
		t.Fatal("expected embedded appIcon decoded in NewApp")
	}
	if bmp, ok := app.appIcon.(*ui.Bitmap); !ok {
		t.Fatalf("expected *ui.Bitmap appIcon, got %T", app.appIcon)
	} else if w, h := bmp.Size(); w != 192 || h != 192 {
		t.Fatalf("expected scaled appIcon 192x192, got %dx%d", w, h)
	}
	// 欢迎视图显示主要操作按钮。
	for _, want := range []string{"Open Local Repository…", "Import GitHub", "Initialize JJ Repo…"} {
		if !tt.HasText(want) {
			t.Fatalf("welcome view missing CTA %q, texts=%q", want, tt.Texts())
		}
	}

	// 通过 Ctrl+, 快捷键打开偏好设置。
	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	if !app.settingsDlg.Open {
		t.Fatal("Ctrl+, did not open Preferences dialog")
	}

	// 实时预览主题与字号，然后取消 -> 必须回滚！
	if err := tt.Click("Tokyo Night"); err != nil {
		t.Fatalf("click Tokyo Night: %v", err)
	}
	if app.cfg.ThemeID != theme.ThemeTokyoNight {
		t.Fatalf("expected live preview ThemeTokyoNight, got %q", app.cfg.ThemeID)
	}
	if err := tt.Click("Fonts"); err != nil {
		t.Fatalf("click Fonts tab: %v", err)
	}
	if !tt.HasText("Live Typography Preview") {
		t.Fatalf("expected Live Typography Preview on Fonts tab, texts=%q", tt.Texts())
	}
	if err := tt.Click("Cascadia Mono"); err != nil {
		t.Fatalf("click Cascadia Mono preset: %v", err)
	}
	if !strings.Contains(app.cfg.MonoFontFamily, "Cascadia Mono") {
		t.Fatalf("expected live preview MonoFontFamily updated, got %q", app.cfg.MonoFontFamily)
	}

	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	if app.settingsDlg.Open {
		t.Fatal("Cancel did not close Preferences")
	}
	if app.cfg.ThemeID != theme.ThemeSystem || app.cfg.MonoFontFamily != "" {
		t.Fatalf("Cancel did not roll back live preview: theme=%q mono=%q", app.cfg.ThemeID, app.cfg.MonoFontFamily)
	}

	// 通过左上角设置按钮重新打开，检查其余所有标签页，然后保存。
	if err := tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	wantKeys := "Ctrl + Shift + A / Ctrl + P"
	if ui.Cmd == ui.Super {
		wantKeys = "Cmd + Shift + A / Cmd + P"
	}
	for _, tab := range []string{"Jujutsu", "Integrations", "Shortcuts", "About", "Fonts"} {
		if err := tt.Click(tab); err != nil {
			t.Fatalf("click %s tab: %v", tab, err)
		}
		if tab == "Shortcuts" && !tt.HasText(wantKeys) {
			t.Fatalf("Shortcuts tab missing command palette shortcut, texts=%q", tt.Texts())
		}
		if tab == "About" && !tt.HasText("Environment & Diagnostics") {
			t.Fatalf("About tab missing diagnostics section, texts=%q", tt.Texts())
		}
	}
	if err := tt.Click("Appearance"); err != nil {
		t.Fatalf("click Appearance tab: %v", err)
	}
	if err := tt.Click("Nord"); err != nil {
		t.Fatalf("click Nord: %v", err)
	}
	if err := tt.Click("110%"); err != nil {
		t.Fatalf("click 110%% zoom: %v", err)
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("click Save: %v", err)
	}
	if app.cfg.ThemeID != theme.ThemeNord || app.cfg.UIZoom < 1.09 || app.cfg.UIZoom > 1.11 {
		t.Fatalf("Save did not persist appearance changes: theme=%q zoom=%v", app.cfg.ThemeID, app.cfg.UIZoom)
	}
}

func TestRemoveRecentRepositoryFromWelcome(t *testing.T) {
	t.Parallel()
	alphaDir := t.TempDir()
	betaDir := t.TempDir()
	app, tt, _ := newTestAppWithOptions(t, i18n.LocaleEn, func(opts *Options) {
		opts.Config.Projects = []config.ProjectEntry{
			{ID: "recent-alpha", Name: "alpha-recent", Path: alphaDir},
			{ID: "recent-beta", Name: "beta-recent", Path: betaDir},
		}
	})
	if err := config.Save(app.cfgPath, app.cfg); err != nil {
		t.Fatalf("seed config.Save: %v", err)
	}

	removeLabel := app.tr.Tf("welcome.remove_recent_named", "alpha-recent")
	info, ok := tt.AccessByRole(ui.RoleButton, removeLabel)
	if !ok {
		t.Fatalf("missing recent repository remove button %q in %+v", removeLabel, tt.AccessAll())
	}
	tt.ClickAt(ui.Point{X: info.Bounds.X+info.Bounds.W/2, Y: info.Bounds.Y+info.Bounds.H/2})
	tt.Frame()

	if _, ok := app.cfg.FindProject("recent-alpha"); ok {
		t.Fatal("removed recent repository remains in app config")
	}
	if _, ok := app.cfg.FindProject("recent-beta"); !ok {
		t.Fatal("unrelated recent repository was removed")
	}
	if _, err := os.Stat(alphaDir); err != nil {
		t.Fatalf("removing history deleted the repository directory: %v", err)
	}
	if _, ok := tt.Find("alpha-recent"); ok {
		t.Fatalf("removed recent repository still appears in welcome list: %q", tt.Texts())
	}
	if _, ok := tt.Find("beta-recent"); !ok {
		t.Fatalf("unexpected welcome history after removal: %q", tt.Texts())
	}
	if !tt.HasText(app.tr.Tf("toast.recent_removed", "alpha-recent")) {
		t.Fatalf("missing removal confirmation in %q", tt.Texts())
	}

	saved, err := config.Load(app.cfgPath)
	if err != nil {
		t.Fatalf("Load saved config: %v", err)
	}
	if _, ok := saved.FindProject("recent-alpha"); ok {
		t.Fatal("recent repository removal was not persisted")
	}
	if _, ok := saved.FindProject("recent-beta"); !ok {
		t.Fatal("persisted config lost the unrelated recent repository")
	}
}

func TestCommandPaletteFilterAndExecute(t *testing.T) {
	t.Parallel()
	app, tt, _ := newTestApp(t, i18n.LocaleEn)

	tt.Key(ui.Cmd|ui.Shift, ui.KeyA)
	tt.Frame()
	if !app.cmdPaletteOpen {
		t.Fatal("Ctrl+Shift+A did not open Command Palette")
	}
	tt.Type("Tokyo Night")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	if app.cmdPaletteOpen {
		t.Fatal("Command Palette did not close after activation")
	}
	if app.cfg.ThemeID != theme.ThemeTokyoNight {
		t.Fatalf("expected Tokyo Night applied via Command Palette, got %q", app.cfg.ThemeID)
	}
}

func TestCtrlDCompareAndCtrlSSaveFile_Slow(t *testing.T) {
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

	// 在 LogSelection 中选中 2 个非根修订并按 Ctrl+D。
	p.LogSelection.Clear()
	p.LogSelection.Add(p.Revisions[0].CommitID)
	p.LogSelection.Add(p.Revisions[1].CommitID)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyD)
	waitUntil(t, tt, q, "Ctrl+D opens Compare view", func() bool {
		return p.ActiveView == ViewCompare && !p.CompareLoading
	})
	if p.CompareFromRev == "" || p.CompareToRev == "" || p.CompareFromRev == p.CompareToRev {
		t.Fatalf("unexpected Compare revisions after Ctrl+D: from=%q to=%q", p.CompareFromRev, p.CompareToRev)
	}

	// 切换到 Files 视图，修改 hello.txt，然后按 Ctrl+S 保存。
	if err := tt.Click("Files"); err != nil {
		t.Fatalf("click Files: %v", err)
	}
	waitUntil(t, tt, q, "files tree loaded", func() bool {
		return p.ActiveView == ViewFiles && tt.HasText("hello.txt")
	})
	if err := tt.Click("hello.txt"); err != nil {
		t.Fatalf("click hello.txt: %v", err)
	}
	waitUntil(t, tt, q, "hello.txt opened", func() bool {
		return p.FileDocuments["hello.txt"] != nil
	})
	doc := p.FileDocuments["hello.txt"]
	doc.Editor.Buffer.Edit(editor.Edit{Start: 0, End: doc.Editor.Buffer.Len(), Text: "saved via ctrl+s\n"})
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyS)
	waitUntil(t, tt, q, "Ctrl+S saved file", func() bool {
		return !doc.Editor.Buffer.Modified() && !p.Loading
	})
	got, err := os.ReadFile(filepath.Join(dir, "hello.txt"))
	if err != nil || string(got) != "saved via ctrl+s\n" {
		t.Fatalf("unexpected file contents after Ctrl+S: %q (err=%v)", string(got), err)
	}
}

func TestHideGitTrackingRefsPreference(t *testing.T) {
	t.Parallel()
	app, tt, _ := newTestApp(t, i18n.LocaleEn)
	if !app.cfg.HideGitTrackingRefs {
		t.Fatal("expected HideGitTrackingRefs enabled by default")
	}
	p := attachTestProject(app, "p-hide-git", "hide-git", "/tmp/hide-git", []jj.Revision{
		{
			ChangeID:           "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			ChangeIDShort:      "aa",
			CommitID:           "1111111111111111111111111111111111111111",
			Parents:            []string{"2222222222222222222222222222222222222222"},
			Description:        "wip: current",
			CurrentWorkingCopy: true,
		},
		{
			ChangeID:        "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			ChangeIDShort:   "bb",
			CommitID:        "2222222222222222222222222222222222222222",
			Description:     "feat: initial file",
			LocalBookmarks:  jj.RefList{"main"},
			RemoteBookmarks: jj.RefList{"main@git"},
		},
	})
	p.Bookmarks = []jj.Bookmark{
		{Name: "main", Present: true, TargetCommitID: "2222222222222222222222222222222222222222", TargetChangeID: "bbbbbbbb"},
		{Name: "main", Remote: "git", Present: true, Tracked: true, Synced: true, TargetCommitID: "2222222222222222222222222222222222222222", TargetChangeID: "bbbbbbbb"},
	}
	p.bumpData()
	tt.Frame()

	// @git 跟踪引用默认必须在 Remotes 侧边栏和 Log 摘要徽章中都隐藏。
	if tt.HasText("main@git") {
		t.Fatalf("expected main@git hidden by default, texts=%q", tt.Texts())
	}

	// 打开 Settings -> Jujutsu，取消勾选隐藏本地 @git 跟踪引用，验证实时预览，取消后回滚。
	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	if err := tt.Click("Jujutsu"); err != nil {
		t.Fatalf("click Jujutsu tab: %v", err)
	}
	if r, ok := tt.Find("JJ Executable & Environment"); !ok {
		t.Fatalf("missing Jujutsu heading in texts=%q", tt.Texts())
	} else {
		tt.Scroll(ui.Point{X: r.X+r.W/2, Y: r.Y+r.H/2}, 0, 400)
		tt.Frame()
	}
	if err := tt.Click("Hide local @git tracking refs in Remotes and Log"); err != nil {
		t.Fatalf("toggle hide @git checkbox: %v", err)
	}
	tt.Frame()
	if !tt.HasText("main@git") || app.cfg.HideGitTrackingRefs {
		t.Fatalf("expected live preview to reveal main@git")
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	if tt.HasText("main@git") || !app.cfg.HideGitTrackingRefs {
		t.Fatalf("expected Cancel to roll back HideGitTrackingRefs")
	}

	// 重新打开、取消勾选并保存 -> 持久化为 false 并保持 main@git 可见。
	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	if err := tt.Click("Jujutsu"); err != nil {
		t.Fatalf("click Jujutsu tab: %v", err)
	}
	if r, ok := tt.Find("JJ Executable & Environment"); !ok {
		t.Fatalf("missing Jujutsu heading in texts=%q", tt.Texts())
	} else {
		tt.Scroll(ui.Point{X: r.X+r.W/2, Y: r.Y+r.H/2}, 0, 400)
		tt.Frame()
	}
	if err := tt.Click("Hide local @git tracking refs in Remotes and Log"); err != nil {
		t.Fatalf("toggle hide @git checkbox: %v", err)
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("click Save: %v", err)
	}
	if app.cfg.HideGitTrackingRefs || !tt.HasText("main@git") {
		t.Fatalf("expected Save to persist HideGitTrackingRefs=false and show main@git")
	}
}

func TestLogListUsesTranslucentSelectionColor(t *testing.T) {
	t.Parallel()
	app, tt, _ := newTestApp(t, i18n.LocaleEn)
	p := attachTestProject(app, "p-sel-color", "sel-color", "/tmp/sel-color", []jj.Revision{
		{ChangeID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", ChangeIDShort: "aa", CommitID: "1111111111111111111111111111111111111111", Description: "wip", CurrentWorkingCopy: true},
		{ChangeID: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", ChangeIDShort: "bb", CommitID: "2222222222222222222222222222222222222222", Description: "base"},
	})
	tt.Frame()
	if !tt.HasText("wip") || p.SelectedCommitIDSig.Peek() != p.Revisions[0].CommitID {
		t.Fatalf("expected the working copy row to be selected, got %q", tt.Texts())
	}
	if alpha := app.theme.UI.Selection.A; alpha == 0 || alpha >= 200 {
		t.Fatalf("expected translucent selection to preserve row contrast, got alpha=%d", alpha)
	}
}

func TestImmutableRowVisualDistinction(t *testing.T) {
	t.Parallel()
	for _, tid := range []string{theme.ThemeJetBrainsDark, theme.ThemeJetBrainsLight} {
		app, _, _ := newTestApp(t, i18n.LocaleEn)
		app.theme = theme.Resolve(tid, tid == theme.ThemeJetBrainsDark)

		mut := jj.Revision{CommitID: "a1", ChangeID: "qpvuntsm", Description: "feat: wip"}
		imm := jj.Revision{CommitID: "b1", ChangeID: "zzzzzzzz", Description: "release: v1", Immutable: true}

		mP, _, mS, mM := logRowColors(app.theme, mut, false)
		iP, iR, iS, iM := logRowColors(app.theme, imm, false)
		if iP != app.theme.Immutable || iS != app.theme.Immutable {
			t.Fatalf("theme %s: expected immutable row to use Immutable gray, got prefix=%+v summary=%+v", tid, iP, iS)
		}
		if iP == mP || iS == mS || iM == mM || iR.A == 0 {
			t.Fatalf("theme %s: expected immutable row colors distinct from mutable row", tid)
		}

		_, _, mSelS, _ := logRowColors(app.theme, mut, true)
		iSelP, _, iSelS, iSelM := logRowColors(app.theme, imm, true)
		if iSelS == mSelS || iSelP == app.theme.SelectedAccent || iSelM == s.Transparent {
			t.Fatalf("theme %s: expected selected immutable row to stay muted yet legible", tid)
		}
	}
}

func TestAnnotationFieldsPreferenceCheckboxes(t *testing.T) {
	t.Parallel()
	app, tt, _ := newTestApp(t, i18n.LocaleEn)
	if !app.cfg.AnnotateShowChangeID || !app.cfg.AnnotateShowAuthor || !app.cfg.AnnotateShowTime {
		t.Fatal("expected all 3 annotation fields enabled by default")
	}

	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	if err := tt.Click("Jujutsu"); err != nil {
		t.Fatalf("click Jujutsu tab: %v", err)
	}
	if r, ok := tt.Find("JJ Executable & Environment"); !ok {
		t.Fatalf("missing Jujutsu heading in texts=%q", tt.Texts())
	} else {
		tt.Scroll(ui.Point{X: r.X+r.W/2, Y: r.Y+r.H/2}, 0, 400)
		tt.Frame()
	}
	if err := tt.Click("Author"); err != nil {
		t.Fatalf("uncheck Author: %v", err)
	}
	if err := tt.Click("Modified Time"); err != nil {
		t.Fatalf("uncheck Modified Time: %v", err)
	}
	if app.cfg.AnnotateShowAuthor || app.cfg.AnnotateShowTime || !app.cfg.AnnotateShowChangeID {
		t.Fatalf("expected live preview update, got id=%v author=%v time=%v", app.cfg.AnnotateShowChangeID, app.cfg.AnnotateShowAuthor, app.cfg.AnnotateShowTime)
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	if !app.cfg.AnnotateShowAuthor || !app.cfg.AnnotateShowTime {
		t.Fatalf("expected Cancel to roll back annotation fields")
	}

	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	if err := tt.Click("Jujutsu"); err != nil {
		t.Fatalf("click Jujutsu tab: %v", err)
	}
	if r, ok := tt.Find("JJ Executable & Environment"); !ok {
		t.Fatalf("missing Jujutsu heading in texts=%q", tt.Texts())
	} else {
		tt.Scroll(ui.Point{X: r.X+r.W/2, Y: r.Y+r.H/2}, 0, 400)
		tt.Frame()
	}
	if err := tt.Click("Change ID"); err != nil {
		t.Fatalf("uncheck Change ID: %v", err)
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("click Save: %v", err)
	}
	if app.cfg.AnnotateShowChangeID || !app.cfg.AnnotateShowAuthor || !app.cfg.AnnotateShowTime {
		t.Fatalf("expected Save to persist unchecked Change ID, got id=%v author=%v time=%v", app.cfg.AnnotateShowChangeID, app.cfg.AnnotateShowAuthor, app.cfg.AnnotateShowTime)
	}
}

func TestAddRepoMenuShowsAndReopensRecentRepo_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir1 := createRealTestRepo(t)
	dir2 := createRealTestRepo(t)

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir1)
	waitUntil(t, tt, q, "first repo loaded", func() bool {
		return len(app.projectOrder) == 1 && app.activeProject() != nil && !app.activeProject().Loading
	})
	id1 := app.activeProject().ID

	app.OpenDirectory(dir2)
	waitUntil(t, tt, q, "second repo loaded", func() bool {
		return len(app.projectOrder) == 2 && app.activeProject() != nil && app.activeProject().ID != id1 && !app.activeProject().Loading
	})
	id2 := app.activeProject().ID

	// 关闭第二个仓库标签，使其出现在 "+" 菜单的最近仓库列表中。
	app.closeProject(id2)
	tt.Frame()
	if len(app.projectOrder) != 1 || app.projects[id2] != nil {
		t.Fatalf("expected second repo closed, order=%v", app.projectOrder)
	}

	if err := tt.Click(app.tr.T("toolbar.tab_add")); err != nil {
		t.Fatalf("click Add Repository button: %v", err)
	}
	tt.Frame()
	openEntry := filepath.Base(dir1) + "  (" + dir1 + ")"
	closedEntry := filepath.Base(dir2) + "  (" + dir2 + ")"
	if tt.HasText(openEntry) {
		t.Fatalf("already-open repo %q should not be listed in recent menu: %q", openEntry, tt.Texts())
	}
	if !tt.HasText(app.tr.T("welcome.recent")) || !tt.HasText(closedEntry) {
		t.Fatalf("expected closed recent repo %q in Add Repository menu, got %q", closedEntry, tt.Texts())
	}

	if err := tt.Click(closedEntry); err != nil {
		t.Fatalf("click recent repo menu item %q: %v", closedEntry, err)
	}
	waitUntil(t, tt, q, "recent repo reopened", func() bool {
		p := app.activeProject()
		return len(app.projectOrder) == 2 && p != nil && p.ID == id2 && !p.Loading
	})
}
