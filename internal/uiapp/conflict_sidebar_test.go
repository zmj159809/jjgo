package uiapp

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/theme"
	"jjgo/internal/workspace"
)

func newTestConflictSidebarApp(t *testing.T, locale string, themeID string, dark bool) (*App, *ProjectUIState, *conflictDocument) {
	t.Helper()
	d, err := parseConflictDocument(buildSampleConflictSnapshot())
	if err != nil {
		t.Fatalf("parseConflictDocument: %v", err)
	}
	d.filePath = "src/server.go"

	cfg := config.DefaultConfig()
	cfg.Locale = locale
	cfg.ThemeID = themeID
	a := NewApp(Options{Config: cfg, Translator: i18n.NewTranslator(locale)})
	t.Cleanup(a.Close)

	entry := config.ProjectEntry{ID: "cs-" + t.Name(), Name: "cs", Path: t.TempDir()}
	p := newProjectUIState(workspace.NewProject(entry, nil), nil, editor.DiffSplit, ViewConflict, themeID)
	a.projects[p.ID] = p
	a.setProjectOrder([]string{p.ID})
	a.setActiveProjectID(p.ID)

	const commit = "0123456789abcdef0123456789abcdef01234567"
	p.ConflictUI = conflictUIState{
		rev:  jj.Revision{CommitID: commit, ChangeID: "wqwwtmlppkwl"},
		head: jj.ConflictHead{Commit: commit, Change: "wqwwtmlppkwl"},
		files: []jj.ConflictEntry{
			{Path: "src/server.go", Manual: true},
			{Path: "src/auth/jwt.go", Manual: true},
			{Path: "assets/logo.bin", Manual: false},
			{Path: "README.md", Manual: true},
		},
		selected:         0,
		block:            0,
		doc:              d,
		loaded:           true,
		resolvedFiles:    []string{"src/handler.go", "docs/guide.md"},
		resolvedChangeID: "wqwwtmlppkwl",
		fileTreeRow:      -1,
		fileFlatRow:      -1,
	}
	resolved := theme.Resolve(themeID, dark)
	a.theme = resolved
	return a, p, d
}

func TestConflictSidebarTreeFlatFilterStatusAndCollapse(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	a, p, d := newTestConflictSidebarApp(t, i18n.LocaleEn, theme.ThemeJetBrainsLight, false)
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(&a.theme.UI)
		a.renderConflictView(p)
	}, 1280, 760)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.Frame()
	tt.Frame()

	// 默认展开文件树模式，显示全部 6 个文件及目录未解决计数。
	if !tt.HasText("Conflicts (6)") {
		t.Fatalf("expected Conflicts (6) header, texts=%q", tt.Texts())
	}
	for _, want := range []string{"src", "auth", "assets", "docs", "server.go", "jwt.go", "logo.bin", "README.md", "handler.go", "guide.md"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in tree sidebar, texts=%q", want, tt.Texts())
		}
	}
	cache := p.ConflictUI.ensureConflictSidebarCache()
	if got := cache.dirCounts["src"]; got != [2]int{2, 1} {
		t.Fatalf("src dirCounts = %v, want [2 1]", got)
	}
	if got := cache.dirCounts["docs"]; got != [2]int{0, 1} {
		t.Fatalf("docs dirCounts = %v, want [0 1]", got)
	}
	if p.ConflictUI.fileTreeRow < 0 || p.ConflictUI.selectedPathSig.Peek() != "src/server.go" {
		t.Fatalf("expected active tree selection on src/server.go, row=%d", p.ConflictUI.fileTreeRow)
	}

	// 切换到平铺模式，展示文件名与弱化目录路径。
	if err := tt.Click(a.tr.T("conflict.viewFlat")); err != nil {
		t.Fatalf("click viewFlat: %v", err)
	}
	tt.Frame()
	if p.ConflictUI.fileViewMode != conflictFileViewFlat {
		t.Fatalf("fileViewMode = %v, want flat", p.ConflictUI.fileViewMode)
	}
	if !tt.HasText("src/auth/") || !tt.HasText("assets/") || !tt.HasText("docs/") {
		t.Fatalf("expected parent dir hints in flat mode, texts=%q", tt.Texts())
	}

	// 关键词过滤 + 清空恢复。
	p.ConflictUI.fileFilterSig.Set("server")
	tt.Frame()
	if !tt.HasText("Conflicts (1/6)") {
		t.Fatalf("expected filtered header Conflicts (1/6), texts=%q", tt.Texts())
	}
	if tt.HasText("jwt.go") || tt.HasText("guide.md") {
		t.Fatalf("unexpected unfiltered items while searching 'server', texts=%q", tt.Texts())
	}
	if err := tt.Click(a.tr.T("conflict.clearFilter")); err != nil {
		t.Fatalf("click clearFilter: %v", err)
	}
	tt.Frame()
	if p.ConflictUI.fileFilter != "" || !tt.HasText("Conflicts (6)") {
		t.Fatalf("expected filter cleared and header restored, filter=%q texts=%q", p.ConflictUI.fileFilter, tt.Texts())
	}

	// 状态筛选：待解决 4 / 已解决 2 / 全部 6。
	if err := tt.Click("Unresolved 4"); err != nil {
		t.Fatalf("click Unresolved 4: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Conflicts (4/6)") || tt.HasText("handler.go") || tt.HasText("guide.md") {
		t.Fatalf("unexpected unresolved filter view, texts=%q", tt.Texts())
	}

	if err := tt.Click("Resolved 2"); err != nil {
		t.Fatalf("click Resolved 2: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Conflicts (2/6)") || !tt.HasText("handler.go") || tt.HasText("jwt.go") {
		t.Fatalf("unexpected resolved filter view, texts=%q", tt.Texts())
	}
	// 点击已解决文件只提示，不切换当前正在合并的文件。
	if err := tt.Click("handler.go"); err != nil {
		t.Fatalf("click resolved handler.go: %v", err)
	}
	tt.Frame()
	if p.ConflictUI.selected != 0 {
		t.Fatalf("clicking resolved file switched selected=%d, want 0", p.ConflictUI.selected)
	}
	if !strings.Contains(p.ConflictUI.notice, "src/handler.go") {
		t.Fatalf("expected resolved notice mentioning src/handler.go, got %q", p.ConflictUI.notice)
	}

	if err := tt.Click("All 6"); err != nil {
		t.Fatalf("click All 6: %v", err)
	}
	tt.Frame()

	// 当前打开文件全部块确认但未保存时，显示 Unsaved 且仍归类于待解决。
	for i := range d.blocks {
		d.blocks[i].done = true
	}
	p.ConflictUI.bump()
	tt.Frame()
	if !tt.HasText(a.tr.T("conflict.pendingSave")) {
		t.Fatalf("expected %q marker when all blocks done before save, texts=%q", a.tr.T("conflict.pendingSave"), tt.Texts())
	}

	// 有未保存草稿（所有块已确认）时点击其他冲突文件，保持当前选中并提示 conflict.draft。
	if err := tt.Click("README.md"); err != nil {
		t.Fatalf("click README.md: %v", err)
	}
	tt.Frame()
	if p.ConflictUI.selected != 0 {
		t.Fatalf("expected dirty guard to keep selected=0, got %d", p.ConflictUI.selected)
	}
	if p.ConflictUI.err != a.tr.T("conflict.draft") {
		t.Fatalf("expected draft error %q, got %q", a.tr.T("conflict.draft"), p.ConflictUI.err)
	}

	// 外部 undo 让已解决文件重新冲突时，应自动移回待解决。
	p.ConflictUI.files = append(p.ConflictUI.files, jj.ConflictEntry{Path: "src/handler.go", Manual: true})
	p.ConflictUI.pruneResolvedConflicts()
	tt.Frame()
	cache = p.ConflictUI.ensureConflictSidebarCache()
	if cache.counts.unresolved != 5 || cache.counts.resolved != 1 {
		t.Fatalf("after prune counts=%+v, want unresolved=5 resolved=1", cache.counts)
	}

	// 收起并重新展开侧栏。
	if err := tt.Click(a.tr.T("conflict.collapseSidebar")); err != nil {
		t.Fatalf("click collapseSidebar: %v", err)
	}
	tt.Frame()
	if !p.ConflictUI.sidebarCollapsed || tt.HasText("Conflicts (6)") {
		t.Fatalf("expected sidebar collapsed, collapsed=%v texts=%q", p.ConflictUI.sidebarCollapsed, tt.Texts())
	}
	if err := tt.Click(a.tr.T("conflict.expandSidebar")); err != nil {
		t.Fatalf("click expandSidebar: %v", err)
	}
	tt.Frame()
	if p.ConflictUI.sidebarCollapsed || !tt.HasText("Conflicts (6)") {
		t.Fatalf("expected sidebar expanded again, collapsed=%v texts=%q", p.ConflictUI.sidebarCollapsed, tt.Texts())
	}
}

func TestConflictSidebarSessionStatePreservedOnlyWithinSameChange(t *testing.T) {
	t.Parallel()
	s := &conflictUIState{
		rev:              jj.Revision{CommitID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", ChangeID: "chg-one"},
		head:             jj.ConflictHead{Commit: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Change: "chg-one"},
		sidebarCollapsed: true,
		fileViewMode:     conflictFileViewFlat,
		fileFilter:       "server",
		fileStatusFilter: conflictFilterResolved,
	}
	s.recordResolvedConflict("chg-one", "src/handler.go")

	// 同一 change_id 刷新保留已解决文件与筛选状态。
	prev := *s
	next := conflictUIState{
		rev:              jj.Revision{CommitID: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", ChangeID: "chg-one"},
		sidebarCollapsed: prev.sidebarCollapsed,
		fileViewMode:     prev.fileViewMode,
	}
	sameChange := (next.rev.ChangeID != "" && prev.resolvedChangeID == next.rev.ChangeID) ||
		(prev.head.Change != "" && next.rev.CommitID != "" && next.rev.CommitID == prev.head.Commit)
	if !sameChange {
		t.Fatal("expected sameChange=true for matching ChangeID")
	}

	// 验证 prune 与 record 去重。
	s.recordResolvedConflict("chg-one", "src/handler.go")
	if len(s.resolvedFiles) != 1 {
		t.Fatalf("expected deduplicated resolvedFiles, got %v", s.resolvedFiles)
	}
	s.files = []jj.ConflictEntry{{Path: "src/handler.go", Manual: true}}
	s.pruneResolvedConflicts()
	if len(s.resolvedFiles) != 0 {
		t.Fatalf("expected src/handler.go pruned when conflicted again, got %v", s.resolvedFiles)
	}

	// 切换不同 change_id 不应沿用旧的已解决列表。
	otherRev := jj.Revision{CommitID: "cccccccccccccccccccccccccccccccccccccccc", ChangeID: "chg-two"}
	sameOther := (otherRev.ChangeID != "" && prev.resolvedChangeID == otherRev.ChangeID) ||
		(prev.head.Change != "" && otherRev.CommitID != "" && otherRev.CommitID == prev.head.Commit)
	if sameOther {
		t.Fatal("expected sameChange=false for different ChangeID")
	}
}

func TestConflictSidebarTreeSelectionFollowsFileSwitchOnFirstFrame(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	a, p, _ := newTestConflictSidebarApp(t, i18n.LocaleZhHans, theme.ThemeJetBrainsDark, true)
	p.ConflictUI.files = []jj.ConflictEntry{
		{Path: "README.md", Manual: true},
		{Path: "config.toml", Manual: true},
		{Path: "src/server.go", Manual: true},
	}
	p.ConflictUI.resolvedFiles = nil
	p.ConflictUI.selected = 0
	p.ConflictUI.sidebarSyncPending = true
	p.ConflictUI.sidebarCache.valid = false

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(&a.theme.UI)
		a.renderConflictView(p)
	}, 1280, 760)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.Frame()

	// 树顺序为: 0 src, 1 src/server.go, 2 README.md, 3 config.toml
	sampleRowBg := func(name string) style.Color {
		t.Helper()
		el, ok := tt.Find(name)
		if !ok {
			t.Fatalf("missing row text %q, texts=%q", name, tt.Texts())
		}
		img := tt.Image()
		// 采样行右侧空白区域（避开文字），直接检测 ui.Outline 渲染的选中背景色。
		c := img.RGBAAt(int(el.X+el.W+12), int(el.Y+el.H/2))
		return style.RGBA(c.R, c.G, c.B, float32(c.A)/255)
	}
	blendOver := func(fg, bg style.Color) style.Color {
		a := float64(fg.A) / 255.0
		return style.RGB(
			uint8(float64(fg.R)*a + float64(bg.R)*(1-a) + 0.5),
			uint8(float64(fg.G)*a + float64(bg.G)*(1-a) + 0.5),
			uint8(float64(fg.B)*a + float64(bg.B)*(1-a) + 0.5),
		)
	}
	wantSel := blendOver(a.theme.UI.Selection, a.theme.UI.Surface)
	colorDist := func(x, y style.Color) int {
		dr := int(x.R) - int(y.R)
		dg := int(x.G) - int(y.G)
		db := int(x.B) - int(y.B)
		if dr < 0 {
			dr = -dr
		}
		if dg < 0 {
			dg = -dg
		}
		if db < 0 {
			db = -db
		}
		return dr + dg + db
	}

	unselectedBg := a.theme.UI.Surface
	isHighlighted := func(bg style.Color) bool {
		return colorDist(bg, unselectedBg) > 20 || colorDist(bg, wantSel) <= 20
	}

	// 初始打开 README.md（index 0 → row 2），首帧高亮必须在 README.md。
	if p.ConflictUI.fileTreeRow != 2 {
		t.Fatalf("initial fileTreeRow=%d, want 2 (README.md)", p.ConflictUI.fileTreeRow)
	}
	if bg := sampleRowBg("README.md"); !isHighlighted(bg) {
		t.Fatalf("initial README.md bg=%v, want highlighted (distinct from surface=%v)", bg, unselectedBg)
	}
	if bg := sampleRowBg("server.go"); isHighlighted(bg) {
		t.Fatalf("initial server.go unexpectedly highlighted: bg=%v surface=%v", bg, unselectedBg)
	}

	// 模拟切换到 src/server.go（index 2 → row 1），仅跑 1 帧必须立即高亮 server.go。
	p.ConflictUI.selected = 2
	p.ConflictUI.sidebarSyncPending = true
	p.ConflictUI.bump()
	tt.Frame()
	if p.ConflictUI.fileTreeRow != 1 {
		t.Fatalf("after switch to server.go: fileTreeRow=%d, want 1", p.ConflictUI.fileTreeRow)
	}
	if bg := sampleRowBg("server.go"); !isHighlighted(bg) {
		t.Fatalf("after switch server.go bg=%v, want highlighted (distinct from surface=%v)", bg, unselectedBg)
	}
	if bg := sampleRowBg("README.md"); isHighlighted(bg) {
		t.Fatalf("after switch README.md stayed highlighted: bg=%v surface=%v", bg, unselectedBg)
	}

	// 模拟从 server.go 切回 README.md（即截图场景），仅跑 1 帧必须立即回到 README.md。
	p.ConflictUI.selected = 0
	p.ConflictUI.sidebarSyncPending = true
	p.ConflictUI.bump()
	tt.Frame()
	if p.ConflictUI.fileTreeRow != 2 {
		t.Fatalf("after switch back to README.md: fileTreeRow=%d, want 2", p.ConflictUI.fileTreeRow)
	}
	if bg := sampleRowBg("README.md"); !isHighlighted(bg) {
		t.Fatalf("after switch back README.md bg=%v, want highlighted (distinct from surface=%v)", bg, unselectedBg)
	}
	if bg := sampleRowBg("server.go"); isHighlighted(bg) {
		t.Fatalf("after switch back server.go stayed highlighted: bg=%v surface=%v", bg, unselectedBg)
	}

	// 模拟切换文件读取中（busy=true, fileLoading=true, loadingPath="config.toml"）：
	// 侧栏与三栏编辑器必须保持挂载且不出现整页等待提示，同时高亮立即跟随目标文件。
	p.ConflictUI.busy = true
	p.ConflictUI.fileLoading = true
	p.ConflictUI.loadingPath = "config.toml"
	p.ConflictUI.sidebarSyncPending = true
	p.ConflictUI.bump()
	tt.Frame()
	if p.ConflictUI.fileTreeRow != 3 {
		t.Fatalf("while loading config.toml: fileTreeRow=%d, want 3", p.ConflictUI.fileTreeRow)
	}
	if bg := sampleRowBg("config.toml"); !isHighlighted(bg) {
		t.Fatalf("while loading config.toml bg=%v, want highlighted (distinct from surface=%v)", bg, unselectedBg)
	}
	if tt.HasText(a.tr.T("conflict.busy")) {
		t.Fatal("unexpected full-page busy placeholder during file switch")
	}
	if !tt.HasText(a.tr.T("conflict.loadingFile")) {
		t.Fatalf("expected inline loading hint %q while switching files, texts=%q", a.tr.T("conflict.loadingFile"), tt.Texts())
	}
}

type conflictParallelTestRunner struct {
	head     jj.ConflictHead
	snapshot string
	inFlight atomic.Int32
	maxSeen  atomic.Int32
	headHits atomic.Int32
	snapHits atomic.Int32
	delay    time.Duration
}

func (r *conflictParallelTestRunner) Run(ctx context.Context, req jj.RunRequest) jj.RunResult {
	cur := r.inFlight.Add(1)
	defer r.inFlight.Add(-1)
	for {
		prev := r.maxSeen.Load()
		if cur <= prev || r.maxSeen.CompareAndSwap(prev, cur) {
			break
		}
	}
	if r.delay > 0 {
		select {
		case <-time.After(r.delay):
		case <-ctx.Done():
			return jj.RunResult{Err: ctx.Err()}
		}
	}
	if len(req.Args) > 0 && req.Args[0] == "log" {
		r.headHits.Add(1)
		return jj.RunResult{Stdout: r.head.Commit + " " + r.head.Change + "\n"}
	}
	for _, arg := range req.Args {
		if arg == "show" {
			r.snapHits.Add(1)
			return jj.RunResult{Stdout: r.snapshot}
		}
	}
	return jj.RunResult{Stdout: ""}
}

func TestConflictLoadParallelAndSnapshotCache(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	const (
		commitA = "0123456789abcdef0123456789abcdef01234567"
		commitB = "fedcba9876543210fedcba9876543210fedcba98"
		change  = "wqwwtmlppkwl"
	)
	root := t.TempDir()
	filePath := filepath.Join(root, "server.go")
	if err := os.WriteFile(filePath, []byte("disk-v1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	snap := buildSampleConflictSnapshot()
	runner := &conflictParallelTestRunner{
		head:     jj.ConflictHead{Commit: commitA, Change: change},
		snapshot: snap,
		delay:    30 * time.Millisecond,
	}
	client := jj.NewClient(root, runner)

	// 1. 验证 sameConflictHead 与 ConflictSnapshot 并行执行。
	d, raw, err := loadConflictDocumentWithSnapshot(context.Background(), client, root, runner.head, "server.go")
	if err != nil {
		t.Fatalf("loadConflictDocumentWithSnapshot: %v", err)
	}
	if d == nil || raw != snap || d.original != "disk-v1\n" {
		t.Fatalf("unexpected doc/raw/original: nil=%v rawMatch=%v orig=%q", d == nil, raw == snap, d.original)
	}
	if runner.maxSeen.Load() < 2 {
		t.Fatalf("expected parallel JJ calls (max concurrent >= 2), got %d", runner.maxSeen.Load())
	}

	// 2. 验证命中缓存跳过 ConflictSnapshot、重新读取磁盘 original、且返回全新文档不共享脏状态。
	if err := os.WriteFile(filePath, []byte("disk-v2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	entry := config.ProjectEntry{ID: "cache-test", Name: "cache-test", Path: root}
	p := newProjectUIState(workspace.NewProject(entry, runner), nil, editor.DiffSplit, ViewConflict, "default")
	a.projects[p.ID] = p
	p.ConflictUI.head = runner.head
	p.ConflictUI.rev = jj.Revision{CommitID: commitA, ChangeID: change}
	p.ConflictUI.files = []jj.ConflictEntry{{Path: "server.go", Manual: true}}
	p.ConflictUI.selected = 0
	p.ConflictUI.doc = d
	p.ConflictUI.syncSnapshotCacheCommit(commitA)
	p.ConflictUI.snapshotCache["server.go"] = snap

	beforeSnap := runner.snapHits.Load()

	// 使用非 discard 切换应命中缓存且不重新调用 ConflictSnapshot。
	a.loadConflictFileMode(p, 0, false)
	waitUntil(t, tt, q, "cache hit load", func() bool { return !p.ConflictUI.busy })
	if got := runner.snapHits.Load(); got != beforeSnap {
		t.Fatalf("cache hit called ConflictSnapshot again: before=%d after=%d", beforeSnap, got)
	}
	if p.ConflictUI.doc == nil || p.ConflictUI.doc.original != "disk-v2\n" || p.ConflictUI.doc.blocks[0].done {
		t.Fatalf("unexpected doc after cache hit: nil=%v orig=%q", p.ConflictUI.doc == nil, p.ConflictUI.doc.original)
	}

	// 3. 验证 discard 会失效缓存并重新调用 ConflictSnapshot。
	a.loadConflictFileMode(p, 0, true)
	waitUntil(t, tt, q, "discard reload", func() bool { return !p.ConflictUI.busy })
	if got := runner.snapHits.Load(); got != beforeSnap+1 {
		t.Fatalf("discard did not refresh ConflictSnapshot: before=%d after=%d", beforeSnap, got)
	}

	// 4. 验证 commit 变化会清空快照缓存。
	p.ConflictUI.syncSnapshotCacheCommit(commitB)
	if len(p.ConflictUI.snapshotCache) != 0 || p.ConflictUI.snapshotCommit != commitB {
		t.Fatalf("commit change did not reset snapshot cache: commit=%q len=%d", p.ConflictUI.snapshotCommit, len(p.ConflictUI.snapshotCache))
	}
	// 等待后台静默 head 校验结束再退出测试，避免触发竞态或泄漏。
	a.WaitIdle()
}

func TestCaptureConflictSidebarPreviews(t *testing.T) {
	outDir := strings.TrimSpace(os.Getenv("JJGO_CAPTURE_CONFLICT_PREVIEWS"))
	if outDir == "" {
		t.Skip("set JJGO_CAPTURE_CONFLICT_PREVIEWS to export PNG renders")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	save := func(name string, tt *ui.Tester) {
		t.Helper()
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}

	makeCase := func(name, themeID string, dark bool, setup func(*ProjectUIState, *conflictDocument)) {
		t.Helper()
		a, p, d := newTestConflictSidebarApp(t, i18n.LocaleZhHans, themeID, dark)
		setup(p, d)
		tt := ui.NewTester(func() {
			c := ui.Current()
			resolved := theme.Resolve(themeID, dark)
			a.theme = resolved
			c.SetTheme(&resolved.UI)
			a.renderConflictView(p)
		}, 1280, 760)
		defer tt.Close()
		defer assertCleanReactivity(t, tt)
		tt.Frame()
		tt.Frame()
		tt.Frame()
		save(name, tt)
	}

	makeCase("conflict-sidebar-tree-light.png", theme.ThemeJetBrainsLight, false, func(p *ProjectUIState, d *conflictDocument) {
		d.blocks[0].toggleLine(false, 2)
		d.blocks[0].toggleLine(true, 3)
		d.mergeState.highlightsDirty = true
	})
	makeCase("conflict-sidebar-flat-light.png", theme.ThemeJetBrainsLight, false, func(p *ProjectUIState, d *conflictDocument) {
		p.ConflictUI.fileViewMode = conflictFileViewFlat
	})
	makeCase("conflict-sidebar-filter-light.png", theme.ThemeJetBrainsLight, false, func(p *ProjectUIState, d *conflictDocument) {
		p.ConflictUI.fileFilter = "src"
		p.ConflictUI.fileStatusFilter = conflictFilterUnresolved
	})
	makeCase("conflict-sidebar-dark-pending.png", theme.ThemeJetBrainsDark, true, func(p *ProjectUIState, d *conflictDocument) {
		for i := range d.blocks {
			d.blocks[i].done = true
		}
		d.mergeState.highlightsDirty = true
	})
	makeCase("conflict-sidebar-collapsed-light.png", theme.ThemeJetBrainsLight, false, func(p *ProjectUIState, d *conflictDocument) {
		p.ConflictUI.sidebarCollapsed = true
	})
	makeCase("conflict-sidebar-all-resolved-light.png", theme.ThemeJetBrainsLight, false, func(p *ProjectUIState, d *conflictDocument) {
		p.ConflictUI.files = nil
		p.ConflictUI.selected = -1
		p.ConflictUI.doc = nil
		p.ConflictUI.resolvedFiles = []string{"src/server.go", "src/auth/jwt.go", "src/handler.go", "docs/guide.md"}
		p.ConflictUI.fileStatusFilter = conflictFilterResolved
	})
}
