package uiapp

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/theme"
)

func TestDuplicateDialogDefaultsAndPreview(t *testing.T) {
	t.Parallel()
	a, _ := newTestModel(t, i18n.LocaleZhHans)
	a.theme = theme.Resolve(theme.ThemeJetBrainsDark, true)
	rev := jj.Revision{
		ChangeID:    "kpxmzqvr",
		CommitID:    "7a3f1c2d9e8b",
		Description: "feat(ui): 新增设置项",
	}
	p := &ProjectUIState{
		ID:        "dup-test",
		Name:      "jjgo",
		Revisions: []jj.Revision{rev},
		Bookmarks: []jj.Bookmark{
			{Name: "main", TargetCommitID: "111122223333"},
			{Name: "dev", TargetCommitID: "444455556666"},
			{Name: "feat/ui", TargetCommitID: "777788889999"},
		},
	}
	a.projects[p.ID] = p

	a.openDuplicateDialog(p, rev)
	if !a.duplicateDlg.Open {
		t.Fatal("expected duplicate dialog to open")
	}
	if a.duplicateDlg.DestMode != "onto" {
		t.Fatalf("default DestMode = %q, want %q", a.duplicateDlg.DestMode, "onto")
	}
	if a.duplicateDlg.DestRev != "@-" {
		t.Fatalf("default DestRev = %q, want %q", a.duplicateDlg.DestRev, "@-")
	}

	ui.TakeTurn(t)
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(&a.theme.UI)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
			a.renderDuplicateDialog()
		})
	}, 720, 520)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)

	if outDir := os.Getenv("JJGO_RENDER_DUPLICATE_DIR"); outDir != "" {
		saveTesterPNG(t, tt, filepath.Join(outDir, "duplicate_dialog_default.png"))
	}

	// 点击书签芯片应更新 DestRev。
	if err := tt.Click("main"); err != nil {
		t.Fatalf("click main chip: %v", err)
	}
	if a.duplicateDlg.DestRev != "main" {
		t.Fatalf("DestRev after clicking main = %q, want %q", a.duplicateDlg.DestRev, "main")
	}

	// 留空目标修订后，命令预览应回退为无 -o/-A/-B 形式并可正常渲染。
	a.duplicateDlg.destRevSig.Set("")
	tt.Frame()
	if outDir := os.Getenv("JJGO_RENDER_DUPLICATE_DIR"); outDir != "" {
		saveTesterPNG(t, tt, filepath.Join(outDir, "duplicate_dialog_empty.png"))
	}
	wantEmpty := jj.FormatCommandPreview(jj.DuplicateArgs(p.changeTarget(rev.CommitID), "onto", "")...)
	if got := jj.FormatCommandPreview(jj.DuplicateArgs(p.changeTarget(rev.CommitID), a.duplicateDlg.DestMode, a.duplicateDlg.DestRev)...); got != wantEmpty {
		t.Fatalf("empty preview = %q, want %q", got, wantEmpty)
	}
}

func saveTesterPNG(t *testing.T, tt *ui.Tester, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
}
