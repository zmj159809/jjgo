package uiapp

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/color/palette"
	stddraw "image/draw"
	"image/gif"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/review"
	"jjgo/internal/theme"
)

const docsCaptureEnv = "JJGO_CAPTURE_DOCS"

func TestCaptureWorkspaceTracking(t *testing.T) {
	if os.Getenv(docsCaptureEnv) != "1" {
		t.Skip("set JJGO_CAPTURE_DOCS=1 to generate the workspace preview")
	}
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git("init", "-q")
	for _, folder := range []string{"downloads", "drafts", "src"} {
		if err := os.Mkdir(filepath.Join(root, folder), 0755); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range map[string]string{
		"src/main.go": "package main", "src/draft.go": "package main", "src/server.go": "package main",
		".gitignore": "/downloads/\n*.log\n.env.local\n", "downloads/archive.zip": "", "drafts/notes.txt": "",
		".env.local": "", "README.md": "", "build.log": "", "notes.txt": "",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	git("add", "-f", "--", ".gitignore", "README.md", "src/main.go", "src/server.go")
	app, _, queue := newTestApp(t, i18n.LocaleZhHans)
	project := &ProjectUIState{Path: root, BrowserSelectedRow: -1}
	project.BrowserTree.Open.Add("src")
	const width, height = 480, 546
	tester := ui.NewTester(func(ctx *ui.Context) {
		app.loadWorkspaceFileTree(project, false)
		app.renderWorkspaceFileSidebar(ctx, project)
	}, width, height)
	tester.SetZoom(1.5)
	waitUntil(t, tester, queue, "expanded workspace tree", func() bool { return tester.HasText("main.go") })
	if !tester.HasText("已忽略") || !tester.HasText("未跟踪") {
		t.Fatalf("missing workspace status badges: %v", tester.Texts())
	}
	preview := image.NewRGBA(image.Rect(0, 0, width*2, height))
	stddraw.Draw(preview, image.Rect(0, 0, width, height), tester.Image(), image.Point{}, stddraw.Src)
	tester.SetDark(true)
	tester.Frame()
	stddraw.Draw(preview, image.Rect(width, 0, width*2, height), tester.Image(), image.Point{}, stddraw.Src)
	docsSavePNG(t, "workspace-tracking.png", preview)
}

type docsCapture struct {
	images []*image.RGBA
	delays []int
}

func (c *docsCapture) add(tt *ui.Tester, delay time.Duration) {
	c.images = append(c.images, cloneDocsImage(tt.Image()))
	c.delays = append(c.delays, int(delay/time.Millisecond/10))
}

func (c *docsCapture) addMarked(tt *ui.Tester, delay time.Duration, x, y float32) {
	img := cloneDocsImage(tt.Image())
	docsDrawPointer(img, int(x), int(y))
	c.images = append(c.images, img)
	c.delays = append(c.delays, int(delay/time.Millisecond/10))
}

func cloneDocsImage(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Bounds())
	stddraw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, stddraw.Src)
	return dst
}

func docsDrawPointer(img *image.RGBA, x, y int) {
	if x <= 0 || y <= 0 || x >= img.Bounds().Dx() || y >= img.Bounds().Dy() {
		return
	}
	ring := color.RGBA{R: 255, G: 170, B: 64, A: 255}
	core := color.RGBA{R: 255, G: 255, B: 255, A: 245}
	for dy := -18; dy <= 18; dy++ {
		for dx := -18; dx <= 18; dx++ {
			d := dx*dx + dy*dy
			px, py := x+dx, y+dy
			if px < 0 || py < 0 || px >= img.Bounds().Dx() || py >= img.Bounds().Dy() {
				continue
			}
			switch {
			case d >= 220 && d <= 300:
				img.SetRGBA(px, py, ring)
			case d <= 14:
				img.SetRGBA(px, py, core)
			}
		}
	}
}

func docsImagePath(name string) string {
	return filepath.Join("..", "..", "docs", "images", name)
}

func docsEnsureDir(t *testing.T) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(docsImagePath("placeholder")), 0o755); err != nil {
		t.Fatal(err)
	}
}

func docsSavePNG(t *testing.T, name string, img image.Image) {
	t.Helper()
	docsEnsureDir(t)
	file, err := os.Create(docsImagePath(name))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
}

func docsSaveGIF(t *testing.T, name string, capture docsCapture) {
	t.Helper()
	docsEnsureDir(t)
	width := 1000
	height := 625
	anim := &gif.GIF{LoopCount: 0}
	for _, src := range capture.images {
		dstRect := image.Rect(0, 0, width, height)
		scaled := image.NewRGBA(dstRect)
		xdraw.CatmullRom.Scale(scaled, dstRect, src, src.Bounds(), xdraw.Src, nil)
		frame := image.NewPaletted(dstRect, palette.Plan9)
		stddraw.FloydSteinberg.Draw(frame, dstRect, scaled, image.Point{})
		anim.Image = append(anim.Image, frame)
	}
	anim.Delay = capture.delays
	anim.Disposal = make([]byte, len(anim.Image))
	file, err := os.Create(docsImagePath(name))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := gif.EncodeAll(file, anim); err != nil {
		t.Fatal(err)
	}
}

func docsClick(t *testing.T, tt *ui.Tester, label string) (float32, float32) {
	t.Helper()
	rect, ok := tt.Find(label)
	if !ok {
		t.Fatalf("docs capture: missing clickable label %q in %q", label, tt.Texts())
	}
	x, y := rect.X+rect.W/2, rect.Y+rect.H/2
	if err := tt.Click(label); err != nil {
		t.Fatalf("docs capture: click %q: %v", label, err)
	}
	tt.Frame()
	return x, y
}

func docsClickAccessible(t *testing.T, tt *ui.Tester, label string) (float32, float32) {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleButton, label)
	if !ok {
		t.Fatalf("docs capture: missing accessible button %q", label)
	}
	x, y := info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2
	tt.ClickAt(x, y)
	tt.Frame()
	return x, y
}

func prepareDocsRepo(t *testing.T) string {
	t.Helper()
	source := createRealTestRepo(t)
	buildDir, err := filepath.Abs(filepath.Join("..", "..", "build"))
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(buildDir, "docs-demo")
	for _, target := range []string{dst, filepath.Join(buildDir, "docs-workspace")} {
		rel, err := filepath.Rel(buildDir, target)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Fatalf("unsafe docs capture path %q", target)
		}
		if err := os.RemoveAll(target); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(target) })
	}
	copyTestDir(t, source, dst)
	runner := jj.NewExecRunner("jj")
	client := jj.NewClient(dst, runner)
	ctx := context.Background()

	docsFile := filepath.Join(dst, "docs", "workflow.md")
	if err := os.MkdirAll(filepath.Dir(docsFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(docsFile, []byte("# jjgo workflow\n\nReview, compare, and time-travel safely.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Describe(ctx, "@", "docs: refresh onboarding"); err != nil {
		t.Fatal(err)
	}
	if err := client.Commit(ctx, "docs: refresh onboarding"); err != nil {
		t.Fatal(err)
	}
	if err := client.BookmarkCreate(ctx, "main", "@-"); err != nil {
		t.Fatal(err)
	}
	if err := client.BookmarkCreate(ctx, "feat/ui", "@"); err != nil {
		t.Fatal(err)
	}
	if err := client.TagSet(ctx, "v0.4.0", "@-", true); err != nil {
		t.Fatal(err)
	}
	workspacePath := filepath.Join(buildDir, "docs-workspace")
	if err := client.WorkspaceAdd(ctx, workspacePath, "docs-preview", "@-"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "hello.txt"), []byte("line1\nline2 polished\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Describe(ctx, "@", "wip: polish graph highlights"); err != nil {
		t.Fatal(err)
	}
	return dst
}

func waitDocsLoaded(t *testing.T, app *App, tt *ui.Tester, queue *uiQueue) *ProjectUIState {
	t.Helper()
	waitUntil(t, tt, queue, "docs repository loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && len(p.Revisions) >= 4
	})
	tt.SetSize(1440, 900)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	return app.activeProject()
}

func loadDocsView(t *testing.T, app *App, tt *ui.Tester, queue *uiQueue, p *ProjectUIState, view ViewKind) {
	t.Helper()
	if view == ViewCompare && (p.CompareFromRev == "" || p.CompareToRev == "") && len(p.Revisions) >= 2 {
		fromCommit, toCommit := "", ""
		for _, rev := range p.Revisions {
			switch rev.Summary() {
			case "feat: initial file":
				fromCommit = rev.CommitID
			case "wip: polish graph highlights":
				toCommit = rev.CommitID
			}
		}
		if fromCommit == "" {
			fromCommit = p.Revisions[len(p.Revisions)-2].CommitID
		}
		if toCommit == "" {
			toCommit = p.Revisions[0].CommitID
		}
		app.openCompare(p, fromCommit, toCommit)
	} else {
		app.setActiveView(p, view)
	}
	waitUntil(t, tt, queue, fmt.Sprintf("docs view %d loaded", view), func() bool {
		switch view {
		case ViewWorkingCopy:
			return p.ActiveView == view && !p.DiffLoading && (len(p.WCFiles) == 0 || p.DiffResult != nil)
		case ViewCompare:
			return p.ActiveView == view && !p.CompareLoading && !p.DiffLoading && p.DiffResult != nil && len(p.CompareFiles) > 0
		case ViewOperations:
			return p.ActiveView == view && !p.Loading && !p.OpShowLoading && p.OpShowText != "" && len(p.Operations) > 1
		case ViewFiles:
			return p.ActiveView == view && !p.FileTreeLoading
		default:
			return p.ActiveView == view && !p.Loading
		}
	})
	tt.Frame()
}

func TestGenerateDocsAssets(t *testing.T) {
	if os.Getenv(docsCaptureEnv) != "1" {
		t.Skip("set " + docsCaptureEnv + "=1 to regenerate docs screenshots and demos")
	}
	repo := prepareDocsRepo(t)
	app, tt, queue := newTestApp(t, i18n.LocaleEn)
	app.cfg.ThemeID = theme.ThemeJetBrainsDark
	app.OpenDirectory(repo)
	p := waitDocsLoaded(t, app, tt, queue)
	for i, rev := range p.Revisions {
		if rev.Summary() == "docs: refresh onboarding" {
			app.onSelectLogRevision(p, i, rev)
			waitUntil(t, tt, queue, "docs hero revision files", func() bool {
				return p.SelectedCommitID == rev.CommitID && !p.DiffLoading && len(p.Files) > 0
			})
			break
		}
	}

	tt.Frame()
	docsSavePNG(t, "screenshot-main.png", tt.Image())
	docsSavePNG(t, "hero-main.png", tt.Image())

	for i := range p.Revisions {
		if p.Revisions[i].Summary() != "docs: refresh onboarding" {
			continue
		}
		rev := p.Revisions[i]
		rev.Mine = false
		rev.AuthorName = "Alice Chen"
		rev.AuthorEmail = "alice@example.com"
		p.Revisions[i] = rev
		p.GraphRows = jj.BuildGraph(p.Revisions)
		app.onSelectLogRevision(p, i, rev)
		waitUntil(t, tt, queue, "docs review files loaded", func() bool {
			return p.SelectedCommitID == rev.CommitID && !p.DiffLoading && len(p.Files) > 0
		})
		if p.ReviewStore != nil {
			_ = p.ReviewStore.SetStatus(rev, review.StatusPending, "tester@example.com")
			_ = p.ReviewStore.SetNote(rev, "检查 API 错误处理与回退路径。", "tester@example.com")
			_ = p.ReviewStore.SetFileReviewed(rev, p.Files[0].Path, "tester@example.com", true)
		}
		p.syncReviewNoteFromStore(&rev)
		tt.Frame()
		tt.Advance(220 * time.Millisecond)
		tt.Frame()
		docsSavePNG(t, "view-code-review.png", tt.Image())
		break
	}

	revsetCapture := docsCapture{}
	revsetCapture.add(tt, 1600*time.Millisecond)
	tt.Key(ui.Ctrl, ui.KeyF)
	tt.Type("root()")
	tt.Frame()
	revsetCapture.add(tt, 900*time.Millisecond)
	tt.Key(0, ui.KeyEnter)
	waitUntil(t, tt, queue, "docs root revset", func() bool {
		return !p.Loading && p.RevsetQuery == "root()" && len(p.Revisions) == 1
	})
	revsetCapture.add(tt, 1900*time.Millisecond)
	docsSaveGIF(t, "demo-revset.gif", revsetCapture)

	app.cfg.UpdateProject(p.ID, func(entry *config.ProjectEntry) {
		entry.RevsetFavorites = []config.RevsetFavorite{
			{Name: "Review queue", Expression: "mine() | conflicts()"},
			{Name: "Root only", Expression: "root()"},
			{Name: "Current history", Expression: "::@"},
		}
	})
	p.RevsetQuery = "root()"
	p.LogSearchText = "root()"
	tt.Frame()
	favoritesCapture := docsCapture{}
	favoritesCapture.add(tt, 1200*time.Millisecond)
	x, y := docsClick(t, tt, app.tr.T("log.saved.menu"))
	favoritesCapture.addMarked(tt, 1400*time.Millisecond, x, y)
	x, y = docsClick(t, tt, app.tr.T("log.saved.manage"))
	tt.Advance(260 * time.Millisecond)
	tt.Frame()
	favoritesCapture.addMarked(tt, 2400*time.Millisecond, x, y)
	docsSaveGIF(t, "demo-revset-favorites.gif", favoritesCapture)
	docsSavePNG(t, "dialog-revset-favorites.png", tt.Image())
	app.revsetFavDlg.Open = false
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if err := tt.Click(app.tr.T("log.search_clear")); err == nil {
		waitUntil(t, tt, queue, "docs revset cleared", func() bool { return !p.Loading && p.RevsetQuery == "" })
	}

	viewCapture := docsCapture{}
	loadDocsView(t, app, tt, queue, p, ViewLog)
	viewCapture.add(tt, 1400*time.Millisecond)
	for _, view := range []struct {
		kind ViewKind
		name string
	}{
		{ViewWorkingCopy, "view-working-copy.png"},
		{ViewCompare, "view-compare.png"},
		{ViewOperations, "view-operations.png"},
		{ViewFiles, "view-files.png"},
	} {
		loadDocsView(t, app, tt, queue, p, view.kind)
		if view.kind == ViewFiles {
			app.requestWorkspaceFile(p, "hello.txt")
			waitUntil(t, tt, queue, "docs file editor loaded", func() bool {
				doc := p.FileDocuments["hello.txt"]
				return p.FileActivePath == "hello.txt" && doc != nil && !p.FileEditorBusy
			})
		}
		docsSavePNG(t, view.name, tt.Image())
		viewCapture.add(tt, 1500*time.Millisecond)
	}
	docsSaveGIF(t, "demo-views.gif", viewCapture)

	loadDocsView(t, app, tt, queue, p, ViewLog)
	paletteCapture := docsCapture{}
	paletteCapture.add(tt, 1200*time.Millisecond)
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyA)
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	paletteCapture.add(tt, 1200*time.Millisecond)
	tt.Type("Files")
	tt.Frame()
	paletteCapture.add(tt, 2000*time.Millisecond)
	docsSavePNG(t, "dialog-command-palette.png", tt.Image())
	docsSaveGIF(t, "demo-command-palette.gif", paletteCapture)
	app.cmdPaletteOpen = false
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	if !app.closeProject(p.ID) {
		t.Fatal("docs capture: close demo project")
	}
	app.cfg.Projects = []config.ProjectEntry{
		{ID: "demo", Name: "jjgo-demo", Path: repo},
		{ID: "widgets", Name: "desktop-widget", Path: filepath.Join(filepath.Dir(repo), "desktop-widget")},
		{ID: "musicfree", Name: "musicfree-plugin", Path: filepath.Join(filepath.Dir(repo), "musicfree-plugin")},
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	docsSavePNG(t, "welcome-recent.png", tt.Image())
	recentCapture := docsCapture{}
	recentCapture.add(tt, 1500*time.Millisecond)
	removeLabel := app.tr.Tf("welcome.remove_recent_named", "desktop-widget")
	x, y = docsClickAccessible(t, tt, removeLabel)
	recentCapture.addMarked(tt, 2200*time.Millisecond, x, y)
	docsSaveGIF(t, "demo-recent-history.gif", recentCapture)
}
