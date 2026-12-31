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
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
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

const (
	docsCaptureEnv       = "JJGO_CAPTURE_DOCS"
	docsDemoPath         = "demo/jjgo-demo"
	docsConflictDemoPath = "demo/conflict-demo"
	docsWorkspacePath    = "demo/jjgo-workspace"
	docsDemoUser         = "demo@jjgo-demo"
	docsDemoHost         = "demo-host"
	docsDemoHome         = "demo-home"
	docsDemoUserName     = "demo"
)

type docsRedactRule struct {
	re          *regexp.Regexp
	replacement string
}

type docsRedactor struct {
	rules           []docsRedactRule
	forbiddenSubstr []string
	forbiddenRe     []*regexp.Regexp
	seenSubstr      map[string]struct{}
	seenRule        map[string]struct{}
}

func newDocsRedactor(repo, displayPath, workspacePath string) *docsRedactor {
	r := &docsRedactor{
		seenSubstr: make(map[string]struct{}),
		seenRule:   make(map[string]struct{}),
	}
	type rawRule struct {
		pattern     string
		replacement string
		forbid      bool
	}
	var raw []rawRule
	addPath := func(p, repl string) {
		if strings.TrimSpace(p) == "" {
			return
		}
		candidates := []string{p}
		if abs, err := filepath.Abs(p); err == nil {
			candidates = append(candidates, abs)
		}
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			candidates = append(candidates, resolved)
		}
		for _, c := range candidates {
			slash := filepath.ToSlash(c)
			escaped := strings.ReplaceAll(c, `\`, `\\`)
			for _, variant := range []string{c, slash, escaped} {
				raw = append(raw, rawRule{pattern: variant, replacement: repl, forbid: true})
			}
		}
	}

	if workspacePath != "" {
		addPath(workspacePath, docsWorkspacePath)
	}
	addPath(repo, displayPath)
	buildDir := filepath.Dir(repo)
	if buildDir != "" && buildDir != "." && buildDir != repo {
		addPath(buildDir, docsDemoUserName)
		repoRoot := filepath.Dir(buildDir)
		if repoRoot != "" && repoRoot != "." && repoRoot != buildDir && len(repoRoot) > 4 {
			addPath(repoRoot, docsDemoUserName)
		}
	}
	if home, err := os.UserHomeDir(); err == nil && len(home) > 4 {
		addPath(home, docsDemoHome)
	}

	for _, marker := range []string{"docs-demo", "docs-workspace", "docs-conflict-demo"} {
		r.addForbiddenSubstr(marker)
	}

	hosts := make(map[string]struct{})
	if h, err := os.Hostname(); err == nil && strings.TrimSpace(h) != "" {
		hosts[strings.TrimSpace(h)] = struct{}{}
	}
	if h := strings.TrimSpace(os.Getenv("COMPUTERNAME")); h != "" {
		hosts[h] = struct{}{}
	}
	if h := strings.TrimSpace(os.Getenv("HOSTNAME")); h != "" {
		hosts[h] = struct{}{}
	}
	for h := range hosts {
		if short, _, ok := strings.Cut(h, "."); ok && strings.TrimSpace(short) != "" {
			hosts[strings.TrimSpace(short)] = struct{}{}
		}
	}

	users := make(map[string]struct{})
	if u, err := user.Current(); err == nil && strings.TrimSpace(u.Username) != "" {
		full := strings.TrimSpace(u.Username)
		if _, after, ok := strings.Cut(full, `\`); ok && strings.TrimSpace(after) != "" {
			raw = append(raw, rawRule{pattern: full, replacement: docsDemoUserName, forbid: true})
			users[strings.TrimSpace(after)] = struct{}{}
		} else {
			users[full] = struct{}{}
		}
	}
	for _, envKey := range []string{"USERNAME", "USER"} {
		if val := strings.TrimSpace(os.Getenv(envKey)); val != "" {
			users[val] = struct{}{}
		}
	}

	for u := range users {
		for h := range hosts {
			raw = append(raw, rawRule{pattern: u + "@" + h, replacement: docsDemoUser, forbid: true})
		}
	}
	for h := range hosts {
		if len(h) >= 3 && !strings.EqualFold(h, "localhost") {
			raw = append(raw, rawRule{pattern: h, replacement: docsDemoHost, forbid: true})
		}
	}

	sort.Slice(raw, func(i, j int) bool {
		if len(raw[i].pattern) != len(raw[j].pattern) {
			return len(raw[i].pattern) > len(raw[j].pattern)
		}
		return raw[i].pattern < raw[j].pattern
	})
	for _, item := range raw {
		r.addLiteralRule(item.pattern, item.replacement, item.forbid)
	}
	for u := range users {
		if len(u) >= 3 {
			re := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(u) + `\b`)
			r.rules = append(r.rules, docsRedactRule{re: re, replacement: docsDemoUserName})
			r.forbiddenRe = append(r.forbiddenRe, re)
		}
	}
	return r
}

func (r *docsRedactor) addLiteralRule(pattern, replacement string, forbid bool) {
	if pattern == "" {
		return
	}
	key := strings.ToLower(pattern)
	if _, ok := r.seenRule[key]; !ok {
		r.seenRule[key] = struct{}{}
		r.rules = append(r.rules, docsRedactRule{
			re:          regexp.MustCompile("(?i)" + regexp.QuoteMeta(pattern)),
			replacement: replacement,
		})
	}
	if forbid {
		r.addForbiddenSubstr(pattern)
	}
}

func (r *docsRedactor) addForbiddenSubstr(s string) {
	if s == "" {
		return
	}
	key := strings.ToLower(s)
	if _, ok := r.seenSubstr[key]; ok {
		return
	}
	r.seenSubstr[key] = struct{}{}
	r.forbiddenSubstr = append(r.forbiddenSubstr, s)
}

func (r *docsRedactor) withOpUsers(ops []jj.Operation) *docsRedactor {
	extra := &docsRedactor{
		rules:           slices.Clone(r.rules),
		forbiddenSubstr: slices.Clone(r.forbiddenSubstr),
		forbiddenRe:     slices.Clone(r.forbiddenRe),
		seenSubstr:      make(map[string]struct{}, len(r.seenSubstr)),
		seenRule:        make(map[string]struct{}, len(r.seenRule)),
	}
	for k := range r.seenSubstr {
		extra.seenSubstr[k] = struct{}{}
	}
	for k := range r.seenRule {
		extra.seenRule[k] = struct{}{}
	}
	var opUsers []string
	for _, op := range ops {
		u := strings.TrimSpace(op.User)
		// jj 根操作的 user 为单个 "@" 占位符，不能作为子串规则或泄露禁用词。
		if u != "" && u != "@" && !strings.EqualFold(u, docsDemoUser) {
			opUsers = append(opUsers, u)
		}
	}
	sort.Slice(opUsers, func(i, j int) bool {
		return len(opUsers[i]) > len(opUsers[j])
	})
	var added []docsRedactRule
	for _, u := range opUsers {
		key := strings.ToLower(u)
		if _, ok := extra.seenRule[key]; !ok {
			extra.seenRule[key] = struct{}{}
			added = append(added, docsRedactRule{
				re:          regexp.MustCompile("(?i)" + regexp.QuoteMeta(u)),
				replacement: docsDemoUser,
			})
		}
		extra.addForbiddenSubstr(u)
	}
	if len(added) > 0 {
		extra.rules = append(added, extra.rules...)
	}
	return extra
}

func (r *docsRedactor) redact(text string) string {
	out := text
	for _, rule := range r.rules {
		out = rule.re.ReplaceAllLiteralString(out, rule.replacement)
	}
	return out
}

func assertDocsTextsSanitized(t *testing.T, tt *ui.Tester, viewName string, r *docsRedactor) {
	t.Helper()
	joined := strings.Join(tt.Texts(), "\n")
	lower := strings.ToLower(joined)
	for _, bad := range r.forbiddenSubstr {
		if strings.Contains(lower, strings.ToLower(bad)) {
			t.Fatalf("docs capture %s leaked sensitive text matching %q", viewName, bad)
		}
	}
	for _, re := range r.forbiddenRe {
		if re.MatchString(joined) {
			t.Fatalf("docs capture %s leaked sensitive text matching pattern %q", viewName, re.String())
		}
	}
}

func withDocsSanitizedFrame(t *testing.T, tt *ui.Tester, p *ProjectUIState, displayPath string, base *docsRedactor, fn func(r *docsRedactor)) {
	t.Helper()
	r := base.withOpUsers(p.Operations)

	origPath := p.Path
	origOpShowText := p.OpShowText
	origOps := p.Operations
	origWorkspaces := p.Workspaces
	origOpsCache := p.opsPageCache
	origRefsCache := p.refsCache

	p.Path = displayPath
	p.OpShowText = r.redact(origOpShowText)
	if len(origOps) > 0 {
		redactedOps := make([]jj.Operation, len(origOps))
		for i, op := range origOps {
			if strings.TrimSpace(op.User) != "" {
				op.User = docsDemoUser
			}
			op.Description = r.redact(op.Description)
			redactedOps[i] = op
		}
		p.Operations = redactedOps
		p.opsPageCache = opsPageViewCache{}
	}
	if len(origWorkspaces) > 0 {
		redactedWS := make([]jj.Workspace, len(origWorkspaces))
		for i, ws := range origWorkspaces {
			if ws.Root != "" {
				ws.Root = r.redact(ws.Root)
			}
			redactedWS[i] = ws
		}
		p.Workspaces = redactedWS
		p.refsCache = refsSidebarCache{}
	}
	p.bumpData()
	tt.Frame()

	defer func() {
		p.Path = origPath
		p.OpShowText = origOpShowText
		p.Operations = origOps
		p.Workspaces = origWorkspaces
		p.opsPageCache = origOpsCache
		p.refsCache = origRefsCache
		p.bumpData()
		tt.Frame()
	}()

	fn(r)
}

type docsVariant struct {
	name    string
	locale  string
	themeID string
	dark    bool
}

var docsVariants = []docsVariant{
	{name: "en-dark", locale: i18n.LocaleEn, themeID: theme.ThemeJetBrainsDark, dark: true},
	{name: "en-light", locale: i18n.LocaleEn, themeID: theme.ThemeJetBrainsLight, dark: false},
	{name: "zh-dark", locale: i18n.LocaleZhHans, themeID: theme.ThemeJetBrainsDark, dark: true},
	{name: "zh-light", locale: i18n.LocaleZhHans, themeID: theme.ThemeJetBrainsLight, dark: false},
}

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
	project := newTestProject("", "tracking", root)
	ensureSet(&project.BrowserTreeOpen).Add("src")
	const width, height = 480, 546
	ui.TakeTurn(t)
	tester := ui.NewTester(func() {
		app.loadWorkspaceFileTree(project, false)
		app.renderWorkspaceFileSidebar(project)
	}, width, height)
	defer tester.Close()
	defer assertCleanReactivity(t, tester)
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
	return docsVariantImagePath("en-dark", name)
}

func docsVariantImagePath(variant, name string) string {
	if variant == "" || variant == "en-dark" {
		return filepath.Join("..", "..", "docs", "images", name)
	}
	return filepath.Join("..", "..", "docs", "images", variant, name)
}

func docsEnsureDir(t *testing.T, variant string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(docsVariantImagePath(variant, "placeholder")), 0o755); err != nil {
		t.Fatal(err)
	}
}

func docsSavePNG(t *testing.T, name string, img image.Image) {
	t.Helper()
	docsSaveVariantPNG(t, "en-dark", name, img)
}

func docsSaveVariantPNG(t *testing.T, variant, name string, img image.Image) {
	t.Helper()
	docsEnsureDir(t, variant)
	file, err := os.Create(docsVariantImagePath(variant, name))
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
	docsSaveVariantGIF(t, "en-dark", name, capture)
}

func docsSaveVariantGIF(t *testing.T, variant, name string, capture docsCapture) {
	t.Helper()
	docsEnsureDir(t, variant)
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
	file, err := os.Create(docsVariantImagePath(variant, name))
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
	tt.ClickAt(ui.Point{X: x, Y: y})
	tt.Frame()
	return x, y
}

func prepareDocsRepo(t *testing.T) (string, string) {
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
	return dst, workspacePath
}

func waitDocsLoaded(t *testing.T, app *App, tt *ui.Tester, queue *uiQueue) *ProjectUIState {
	t.Helper()
	waitUntil(t, tt, queue, "docs repository loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && !p.ReviewBusy && len(p.Revisions) >= 4
	})
	tt.Resize(1440, 900)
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
	for _, v := range docsVariants {
		t.Run(v.name, func(t *testing.T) {
			generateDocsAssetsForVariant(t, v)
			captureDocsConflictViewForVariant(t, v)
		})
	}
}

func generateDocsAssetsForVariant(t *testing.T, v docsVariant) {
	t.Helper()
	repo, workspacePath := prepareDocsRepo(t)
	redactor := newDocsRedactor(repo, docsDemoPath, workspacePath)
	app, tt, queue := newTestApp(t, v.locale)
	app.cfg.ThemeID = v.themeID
	app.syncThemeConfig()
	app.theme = theme.Resolve(v.themeID, v.dark)
	tt.SetDark(v.dark)
	app.OpenDirectory(repo)
	p := waitDocsLoaded(t, app, tt, queue)
	for i, rev := range p.Revisions {
		if rev.Summary() == "docs: refresh onboarding" {
			app.onSelectLogRevision(p, i, rev)
			waitUntil(t, tt, queue, "docs hero revision files", func() bool {
				return p.SelectedCommitID == rev.CommitID && p.FilesLoadedCommitID == rev.CommitID && len(p.Files) > 0 && p.SelectedFile != "" && !p.DiffLoading && p.DiffResult != nil
			})
			break
		}
	}

	withDocsSanitizedFrame(t, tt, p, docsDemoPath, redactor, func(r *docsRedactor) {
		if !tt.HasText(docsDemoPath) {
			t.Fatalf("docs capture hero-main.png missing sanitized status path %q", docsDemoPath)
		}
		assertDocsTextsSanitized(t, tt, "hero-main.png", r)
		if v.name == "en-dark" {
			docsSaveVariantPNG(t, v.name, "screenshot-main.png", tt.Image())
		}
		docsSaveVariantPNG(t, v.name, "hero-main.png", tt.Image())
	})

	reviewNote := "Check API error handling and fallback paths."
	favs := []config.RevsetFavorite{
		{Name: "Review queue", Expression: "mine() | conflicts()"},
		{Name: "Root only", Expression: "root()"},
		{Name: "Current history", Expression: "::@"},
	}
	paletteQuery := "Files"
	if v.locale == i18n.LocaleZhHans {
		reviewNote = "检查 API 错误处理与回退路径。"
		favs = []config.RevsetFavorite{
			{Name: "待评审队列", Expression: "mine() | conflicts()"},
			{Name: "仅根提交", Expression: "root()"},
			{Name: "当前历史", Expression: "::@"},
		}
		paletteQuery = "文件"
	}

	revsetCapture := docsCapture{}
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
			return p.SelectedCommitID == rev.CommitID && p.FilesLoadedCommitID == rev.CommitID && len(p.Files) > 0 && p.SelectedFile != "" && !p.DiffLoading && p.DiffResult != nil
		})
		if p.ReviewStore != nil {
			_ = p.ReviewStore.SetStatus(rev, review.StatusPending, "tester@example.com")
			_ = p.ReviewStore.SetNote(rev, reviewNote, "tester@example.com")
			_ = p.ReviewStore.SetFileReviewed(rev, p.Files[0].Path, "tester@example.com", true)
			p.reviewGraph = reviewGraphCache{}
		}
		p.syncReviewNoteFromStore(&rev)
		withDocsSanitizedFrame(t, tt, p, docsDemoPath, redactor, func(r *docsRedactor) {
			tt.Advance(220 * time.Millisecond)
			tt.Frame()
			assertDocsTextsSanitized(t, tt, "view-code-review.png", r)
			docsSaveVariantPNG(t, v.name, "view-code-review.png", tt.Image())
			revsetCapture.add(tt, 1600*time.Millisecond)
		})
		break
	}

	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("root()")
	withDocsSanitizedFrame(t, tt, p, docsDemoPath, redactor, func(r *docsRedactor) {
		assertDocsTextsSanitized(t, tt, "demo-revset.gif (typing)", r)
		revsetCapture.add(tt, 900*time.Millisecond)
	})
	tt.Key(0, ui.KeyEnter)
	waitUntil(t, tt, queue, "docs root revset", func() bool {
		return !p.Loading && p.RevsetQuery == "root()" && len(p.Revisions) == 1
	})
	withDocsSanitizedFrame(t, tt, p, docsDemoPath, redactor, func(r *docsRedactor) {
		assertDocsTextsSanitized(t, tt, "demo-revset.gif (filtered)", r)
		revsetCapture.add(tt, 1900*time.Millisecond)
	})
	docsSaveVariantGIF(t, v.name, "demo-revset.gif", revsetCapture)

	app.cfg.UpdateProject(p.ID, func(entry *config.ProjectEntry) {
		entry.RevsetFavorites = favs
	})
	p.RevsetQuery = "root()"
	p.LogSearchTextSig.Set("root()")
	favoritesCapture := docsCapture{}
	withDocsSanitizedFrame(t, tt, p, docsDemoPath, redactor, func(r *docsRedactor) {
		assertDocsTextsSanitized(t, tt, "demo-revset-favorites.gif (initial)", r)
		favoritesCapture.add(tt, 1200*time.Millisecond)
		x, y := docsClick(t, tt, app.tr.T("log.saved.menu"))
		favoritesCapture.addMarked(tt, 1400*time.Millisecond, x, y)
		x, y = docsClick(t, tt, app.tr.T("log.saved.manage"))
		tt.Advance(260 * time.Millisecond)
		tt.Frame()
		assertDocsTextsSanitized(t, tt, "dialog-revset-favorites.png", r)
		favoritesCapture.addMarked(tt, 2400*time.Millisecond, x, y)
		docsSaveVariantGIF(t, v.name, "demo-revset-favorites.gif", favoritesCapture)
		docsSaveVariantPNG(t, v.name, "dialog-revset-favorites.png", tt.Image())
		app.closeRevsetFavoriteDialog()
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	})
	if err := tt.Click(app.tr.T("log.search_clear")); err == nil {
		waitUntil(t, tt, queue, "docs revset cleared", func() bool { return !p.Loading && p.RevsetQuery == "" })
	}

	viewCapture := docsCapture{}
	loadDocsView(t, app, tt, queue, p, ViewLog)
	withDocsSanitizedFrame(t, tt, p, docsDemoPath, redactor, func(r *docsRedactor) {
		assertDocsTextsSanitized(t, tt, "demo-views.gif (log)", r)
		viewCapture.add(tt, 1400*time.Millisecond)
	})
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
		withDocsSanitizedFrame(t, tt, p, docsDemoPath, redactor, func(r *docsRedactor) {
			if view.kind == ViewOperations && len(p.Operations) > 0 && !tt.HasText(docsDemoUser) {
				t.Fatalf("docs capture %s missing sanitized user %q", view.name, docsDemoUser)
			}
			assertDocsTextsSanitized(t, tt, view.name, r)
			docsSaveVariantPNG(t, v.name, view.name, tt.Image())
			viewCapture.add(tt, 1500*time.Millisecond)
		})
	}
	docsSaveVariantGIF(t, v.name, "demo-views.gif", viewCapture)

	loadDocsView(t, app, tt, queue, p, ViewLog)
	paletteCapture := docsCapture{}
	withDocsSanitizedFrame(t, tt, p, docsDemoPath, redactor, func(r *docsRedactor) {
		paletteCapture.add(tt, 1200*time.Millisecond)
		tt.Key(ui.Cmd|ui.Shift, ui.KeyA)
		tt.Frame()
		tt.Advance(220 * time.Millisecond)
		tt.Frame()
		assertDocsTextsSanitized(t, tt, "demo-command-palette.gif (open)", r)
		paletteCapture.add(tt, 1200*time.Millisecond)
		tt.Type(paletteQuery)
		tt.Frame()
		assertDocsTextsSanitized(t, tt, "dialog-command-palette.png", r)
		paletteCapture.add(tt, 2000*time.Millisecond)
		docsSaveVariantPNG(t, v.name, "dialog-command-palette.png", tt.Image())
		docsSaveVariantGIF(t, v.name, "demo-command-palette.gif", paletteCapture)
		app.setCmdPaletteOpen(false)
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	})

	app.cfg.Projects = []config.ProjectEntry{
		{ID: "demo", Name: "jjgo-demo", Path: docsDemoPath},
		{ID: "widgets", Name: "desktop-widget", Path: "demo/desktop-widget"},
		{ID: "musicfree", Name: "musicfree-plugin", Path: "demo/musicfree-plugin"},
	}
	if !app.closeProject(p.ID) {
		t.Fatal("docs capture: close demo project")
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	assertDocsTextsSanitized(t, tt, "welcome-recent.png", redactor)
	docsSaveVariantPNG(t, v.name, "welcome-recent.png", tt.Image())
	recentCapture := docsCapture{}
	recentCapture.add(tt, 1500*time.Millisecond)
	removeLabel := app.tr.Tf("welcome.remove_recent_named", "desktop-widget")
	x, y := docsClickAccessible(t, tt, removeLabel)
	assertDocsTextsSanitized(t, tt, "demo-recent-history.gif (removed)", redactor)
	recentCapture.addMarked(tt, 2200*time.Millisecond, x, y)
	docsSaveVariantGIF(t, v.name, "demo-recent-history.gif", recentCapture)
}

func TestCaptureConflictDocsAsset(t *testing.T) {
	if os.Getenv(docsCaptureEnv) != "1" {
		t.Skip("set " + docsCaptureEnv + "=1 to capture conflict view docs screenshot")
	}
	for _, v := range docsVariants {
		t.Run(v.name, func(t *testing.T) {
			captureDocsConflictViewForVariant(t, v)
		})
	}
}

func prepareDocsConflictRepo(t *testing.T) string {
	t.Helper()
	source := createRealTestRepo(t)
	buildDir, err := filepath.Abs(filepath.Join("..", "..", "build"))
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(buildDir, "docs-conflict-demo")
	rel, err := filepath.Rel(buildDir, dst)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		t.Fatalf("unsafe docs conflict capture path %q", dst)
	}
	if err := os.RemoveAll(dst); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dst) })
	copyTestDir(t, source, dst)

	runner := jj.NewExecRunner("jj")
	client := jj.NewClient(dst, runner)
	ctx := context.Background()
	run := func(args ...string) string {
		t.Helper()
		res := runner.Run(ctx, jj.RunRequest{Dir: dst, Args: args})
		if res.Err != nil || res.ExitCode != 0 {
			t.Fatalf("jj %v failed (exit %d): %v %s", args, res.ExitCode, res.Err, res.Stderr)
		}
		return strings.TrimSpace(res.Stdout)
	}
	write := func(name, content string) {
		t.Helper()
		full := filepath.Join(dst, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// 基线提交：提供公共上下文、Mod/Del 源文件和可冲突脚本。
	write("src/config.go", strings.Join([]string{
		"package config",
		"",
		"type Options struct {",
		"\tTimeout int",
		"\tRetries int",
		"\tMode    string",
		"}",
		"",
		"func Default() Options {",
		"\treturn Options{",
		"\t\tTimeout: 30,",
		"\t\tRetries: 2,",
		"\t\tMode:    \"auto\",",
		"\t}",
		"}",
		"",
	}, "\n"))
	write("src/legacy.go", "package legacy\n\nfunc OldHelper() string { return \"v1\" }\n")
	write("scripts/deploy.sh", "#!/bin/sh\necho deploy v1\n")
	write("noeol.txt", "alpha")
	run("describe", "-m", "chore: conflict demo base")
	baseID := run("log", "-r", "@", "--no-graph", "-T", "commit_id")

	// 分支 1（feat/retry）：3-sided 改写、Mod/Del 保留修改、Add/Add 新增、+x 脚本、No EOL。
	run("new", baseID, "-m", "feat: retry and deploy hardening")
	write("src/config.go", strings.Join([]string{
		"package config",
		"",
		"type Options struct {",
		"\tTimeout int",
		"\tRetries int",
		"\tMode    string",
		"}",
		"",
		"func Default() Options {",
		"\treturn Options{",
		"\t\tTimeout: 45,",
		"\t\tRetries: 5,",
		"\t\tMode:    \"strict\",",
		"\t}",
		"}",
		"",
	}, "\n"))
	write("src/legacy.go", "package legacy\n\nfunc OldHelper() string { return \"v2-kept\" }\n")
	write("src/notes.md", "# Release Notes\n\nAdded adaptive retries.\n")
	write("scripts/deploy.sh", "#!/bin/sh\nset -e\necho deploy prod\n")
	if err := client.SetFileExecutable(ctx, "scripts/deploy.sh", true); err != nil {
		t.Fatal(err)
	}
	write("noeol.txt", "alpha-left")
	sideA := run("log", "-r", "@", "--no-graph", "-T", "commit_id")

	// 分支 2（cleanup/fast）：3-sided 改写、Mod/Del 删除文件、Add/Add 同名新增、No EOL。
	run("new", baseID, "-m", "refactor: fast timeout and cleanup")
	write("src/config.go", strings.Join([]string{
		"package config",
		"",
		"type Options struct {",
		"\tTimeout int",
		"\tRetries int",
		"\tMode    string",
		"}",
		"",
		"func Default() Options {",
		"\treturn Options{",
		"\t\tTimeout: 10,",
		"\t\tRetries: 1,",
		"\t\tMode:    \"fast\",",
		"\t}",
		"}",
		"",
	}, "\n"))
	if err := os.Remove(filepath.Join(dst, "src", "legacy.go")); err != nil {
		t.Fatal(err)
	}
	write("src/notes.md", "# Release Notes\n\nSimplified config defaults.\n")
	write("scripts/deploy.sh", "#!/bin/sh\necho deploy staging\n")
	write("noeol.txt", "alpha-right")
	sideB := run("log", "-r", "@", "--no-graph", "-T", "commit_id")

	// 分支 3（chore/balanced）：形成真实三侧冲突。
	run("new", baseID, "-m", "chore: balanced defaults")
	write("src/config.go", strings.Join([]string{
		"package config",
		"",
		"type Options struct {",
		"\tTimeout int",
		"\tRetries int",
		"\tMode    string",
		"}",
		"",
		"func Default() Options {",
		"\treturn Options{",
		"\t\tTimeout: 20,",
		"\t\tRetries: 3,",
		"\t\tMode:    \"balanced\",",
		"\t}",
		"}",
		"",
	}, "\n"))
	sideC := run("log", "-r", "@", "--no-graph", "-T", "commit_id")

	run("new", sideA, sideB, sideC, "-m", "merge: showcase multi-sided conflicts")
	return dst
}

func captureDocsConflictViewForVariant(t *testing.T, v docsVariant) {
	t.Helper()
	repo := prepareDocsConflictRepo(t)
	redactor := newDocsRedactor(repo, docsConflictDemoPath, "")
	app, tt, queue := newTestApp(t, v.locale)
	app.cfg.ThemeID = v.themeID
	app.syncThemeConfig()
	app.theme = theme.Resolve(v.themeID, v.dark)
	tt.SetDark(v.dark)
	app.OpenDirectory(repo)
	p := waitDocsLoaded(t, app, tt, queue)

	var conflictRev jj.Revision
	found := false
	for _, rev := range p.Revisions {
		if rev.Conflict {
			conflictRev = rev
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("docs conflict capture: no conflicted revision in %+v", p.Revisions)
	}

	app.openConflictView(p, conflictRev)
	waitUntil(t, tt, queue, "docs conflict view loaded", func() bool {
		return p.ActiveView == ViewConflict && p.ConflictUI.loaded && !p.ConflictUI.busy && len(p.ConflictUI.files) >= 4
	})

	// 优先选中 3-sided 的 src/config.go 以展示侧选择器、直接保留基线按钮与双飘带。
	targetIdx := 0
	for i, f := range p.ConflictUI.files {
		if f.Path == "src/config.go" {
			targetIdx = i
			break
		}
	}
	if p.ConflictUI.selected != targetIdx {
		app.loadConflictFile(p, targetIdx)
		waitUntil(t, tt, queue, "docs conflict file loaded", func() bool {
			return !p.ConflictUI.busy && !p.ConflictUI.fileLoading && p.ConflictUI.selected == targetIdx && p.ConflictUI.doc != nil
		})
	}
	withDocsSanitizedFrame(t, tt, p, docsConflictDemoPath, redactor, func(r *docsRedactor) {
		tt.Advance(250 * time.Millisecond)
		tt.Frame()
		if !tt.HasText(docsConflictDemoPath) {
			t.Fatalf("docs capture view-conflict.png missing sanitized status path %q", docsConflictDemoPath)
		}
		assertDocsTextsSanitized(t, tt, "view-conflict.png", r)
		docsSaveVariantPNG(t, v.name, "view-conflict.png", tt.Image())
	})
}
