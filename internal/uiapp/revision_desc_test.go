package uiapp

import (
	"image"
	stddraw "image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestIsLongRevisionDesc(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		desc string
		want bool
	}{
		{name: "short single line", desc: "fix(jj): preserve exit code", want: false},
		{name: "exact limit runes", desc: strings.Repeat("字", detailDescExpandRuneLimit), want: false},
		{name: "over limit runes", desc: strings.Repeat("字", detailDescExpandRuneLimit+1), want: true},
		{name: "multiline title and body", desc: "refactor: title\n\nbody line", want: true},
		{name: "crlf multiline", desc: "refactor: title\r\n\r\nbody line", want: true},
	}
	for _, tc := range cases {
		if got := isLongRevisionDesc(tc.desc); got != tc.want {
			t.Fatalf("%s: isLongRevisionDesc() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestLogDetailFollowsSameAuthorTableClicks(t *testing.T) {
	t.Parallel()
	app, tt, _ := newTestApp(t, i18n.LocaleEn)
	revs := []jj.Revision{
		{CommitID: "aaa111", ChangeID: "qqqqqqqq", Description: "first revision"},
		{CommitID: "bbb222", ChangeID: "rrrrrrrr", Description: "second revision"},
		{CommitID: "ccc333", ChangeID: "ssssssss", Description: "third revision"},
	}
	for i := range revs {
		revs[i].AuthorName = "Alice"
		revs[i].AuthorEmail = "alice@example.com"
		revs[i].Mine = true
	}
	p := attachTestProject(app, "log-detail", "demo", t.TempDir(), revs)
	tt.Frame()
	checkDetail := func(want jj.Revision) {
		t.Helper()
		texts := tt.Texts()
		// The table also shows the summary. Only match text after the detail header.
		header := app.tr.T("detail.change_id") + ": " + want.DisplayChangeID()
		idx := slices.Index(texts, header)
		if idx < 0 || !slices.Contains(texts[idx+1:], want.Description) {
			t.Fatalf("want detail %q and %q, got %q", header, want.Description, texts)
		}
	}
	checkDetail(revs[0])
	for _, rev := range revs[1:] {
		if err := tt.Click(rev.Description); err != nil {
			t.Fatal(err)
		}
		checkDetail(rev)
		tt.Frame()
		if p.SelectedCommitID != rev.CommitID || p.SelectedCommitIDSig.Peek() != rev.CommitID {
			t.Fatalf("want %s, got model %s and signal %s", rev.CommitID, p.SelectedCommitID, p.SelectedCommitIDSig.Peek())
		}
		checkDetail(rev)
	}
	p.Revisions[2].Description = "updated description"
	p.bumpData()
	tt.Frame()
	checkDetail(p.Revisions[2])
}

func TestLogSelectionIgnoresSupersededFrame(t *testing.T) {
	t.Parallel()
	app, _ := newTestModel(t, i18n.LocaleEn)
	p := attachTestProject(app, "log-race", "demo", t.TempDir(), []jj.Revision{
		{CommitID: "a", ChangeID: "qq", Description: "first"},
		{CommitID: "b", ChangeID: "rr", Description: "second"},
		{CommitID: "c", ChangeID: "ss", Description: "third"},
	})
	var previewCommit string
	tt := ui.NewTester(func() {
		ui.Watch(p.activePreviewTarget, func(target, _ previewTarget) {
			previewCommit = target.afterRev
		})
		// Simulate C arriving after the frame rendered B but before the table syncs B.
		ui.AfterFrame(func() {
			if p.SelectedCommitIDSig.Peek() == "b" {
				p.SelectedCommitIDSig.Set("c")
			}
		})
		app.renderLogView(p)
	}, 1280, 820)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.Frame()
	if err := tt.Click("second"); err != nil {
		t.Fatal(err)
	}
	if p.SelectedCommitIDSig.Peek() != "c" || p.SelectedCommitID == "b" {
		t.Fatalf("stale selection applied: model %q, signal %q", p.SelectedCommitID, p.SelectedCommitIDSig.Peek())
	}
	tt.Frame()
	if previewCommit != "c" || p.SelectedCommitID != "c" {
		t.Fatalf("want c, got preview %q and model %q", previewCommit, p.SelectedCommitID)
	}
}

func TestRevisionDetailDescriptionExpand(t *testing.T) {
	t.Parallel()
	longDesc := strings.Join([]string{
		"refactor: 重组包结构、拆解长函数并优化逃逸与拷贝 / reorganize packages, decompose long functions, and reduce escapes and copies",
		"",
		"整合从 lrtlqqkn 到当前工作区的重构与审查修复（122 个文件，+16,694 / -15,057）：",
		"",
		"1. 核心包整理与 i18n 合并（lrtlqqkn）",
		"- 合并 internal/i18n 分散文件为 en.go 与 zh_hans.go 双总表，清理冗余子文件",
		"- 整理 main.go、scripts/release/main.go 以及 config、github、preview、theme、updater 等小包函数顺序",
		"",
		"2. jj 客户端、review 与 workspace 整理",
		"- 按领域拆分 internal/jj 客户端文件，收敛旧文件",
		"- 引入 snapshotFetchData 收束 finalizeSnapshot 参数列表（减少 11 次堆分配）",
		"",
		"3. 审查修复与验证结果",
		"- 消除 split_diff.go、conflict_merge.go、workspace_dialog.go、preview_view.go、jj/graph.go 热路径逃逸",
		"- 消除 undoRedoPlan/undoRedoOutcome、RunRequest、OpsPageView、Revision、Config 等大结构体值拷贝",
		"- go test -short ./...：340 passed in 17 packages",
	}, "\n")
	otherLongDesc := "feat(ui): 另一个长提交标题\n\n第二条正文不应自动展开。"
	shortDesc := "fix(jj): 在命令报错中保留退出码和原始错误 / preserve exit code and cause in resultError"

	app, _ := newTestModel(t, i18n.LocaleZhHans)
	app.cfg.SelfEmailAliases = []string{"zmj@example.com"}
	revs := []jj.Revision{
		{
			CommitID:    "long111",
			ChangeID:    "lrtlqqkn111",
			AuthorName:  "zmj",
			AuthorEmail: "zmj@example.com",
			AuthorTime:  "2026-12-29T03:07:54+08:00",
			Description: longDesc,
		},
		{
			CommitID:    "long333",
			ChangeID:    "zuwuympt333",
			AuthorName:  "zmj",
			AuthorEmail: "zmj@example.com",
			AuthorTime:  "2026-12-29T03:00:48+08:00",
			Description: otherLongDesc,
		},
		{
			CommitID:    "short222",
			ChangeID:    "qkpkxopm222",
			AuthorName:  "zmj",
			AuthorEmail: "zmj@example.com",
			AuthorTime:  "2026-12-29T02:45:15+08:00",
			Description: shortDesc,
		},
	}
	p := attachTestProject(app, "proj-desc", "jjgo", t.TempDir(), revs)
	p.Files = []jj.ChangedFile{
		{Path: "ARCHITECTURE.md", Status: "M"},
		{Path: "internal/uiapp/log_view.go", Status: "M"},
		{Path: "internal/jj/graph.go", Status: "M"},
	}
	p.FileTreeData = buildFileTree(p.Files)
	p.syncLogSignals()
	selectRevision := func(id string) {
		p.SelectedCommitID = id
		p.SelectedCommitIDSig.Set(id)
	}
	selectRevision("long111")

	const width, height = 600, 560
	ui.TakeTurn(t)
	tt := ui.NewTester(func() {
		c := ui.Current()
		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background),
			s.Dynamic(func() s.Attr { return s.Padding(c.Theme().Space(2)) }),
		).Children(func() {
			ui.DynamicOn(p.SelectedCommitIDSig.Get, func(_ string) {
				if rev := p.selectedRevision(); rev != nil {
					app.renderRevisionDetailTop(p, *rev)
				}
			})
		})
	}, width, height)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.SetZoom(1.5)
	tt.Frame()

	// Default collapsed state on long description.
	if !tt.HasText("展开全文") || !tt.HasText("含正文（已折叠）") {
		t.Fatalf("expected collapsed controls, got texts: %v", tt.Texts())
	}
	if tt.HasText("1. 核心包整理与 i18n 合并（lrtlqqkn）") {
		t.Fatalf("expected body hidden while collapsed, got texts: %v", tt.Texts())
	}
	if !tt.HasText("变更文件 (3)") {
		t.Fatalf("expected changed files header visible, got texts: %v", tt.Texts())
	}

	previewDir := os.Getenv("JJGO_CAPTURE_DESC_PREVIEW")
	cloneImg := func() *image.RGBA {
		src := tt.Image()
		dst := image.NewRGBA(src.Bounds())
		stddraw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, stddraw.Src)
		return dst
	}
	var lightCollapsed, lightExpanded, lightShort *image.RGBA
	var darkCollapsed, darkExpanded *image.RGBA
	if previewDir != "" {
		tt.SetDark(false)
		tt.Frame()
		lightCollapsed = cloneImg()
		tt.SetDark(true)
		tt.Frame()
		darkCollapsed = cloneImg()
		tt.SetDark(false)
		tt.Frame()
	}

	// Expand in place.
	if err := tt.Click("展开全文"); err != nil {
		t.Fatalf("click expand: %v", err)
	}
	tt.Frame()
	if p.DescExpandedCommitID != "long111" {
		t.Fatalf("DescExpandedCommitID = %q, want long111", p.DescExpandedCommitID)
	}
	if !tt.HasText("收起") || !tt.HasText("复制说明") {
		t.Fatalf("expected expanded controls, got texts: %v", tt.Texts())
	}
	if !tt.HasText("1. 核心包整理与 i18n 合并（lrtlqqkn）") {
		t.Fatalf("expected body visible when expanded, got texts: %v", tt.Texts())
	}
	if !tt.HasText("变更文件 (3)") {
		t.Fatalf("expected changed files header still visible when expanded, got texts: %v", tt.Texts())
	}
	if previewDir != "" {
		tt.SetDark(false)
		tt.Frame()
		lightExpanded = cloneImg()
		tt.SetDark(true)
		tt.Frame()
		darkExpanded = cloneImg()
		tt.SetDark(false)
		tt.Frame()
	}

	// Copy description triggers clipboard toast.
	if err := tt.Click("复制说明"); err != nil {
		t.Fatalf("click copy description: %v", err)
	}
	tt.Frame()
	if len(app.pendingToasts) == 0 || app.pendingToasts[len(app.pendingToasts)-1].Title != app.tr.T("toast.copied") {
		t.Fatalf("expected copied toast, got %+v", app.pendingToasts)
	}

	// Switching to another long revision starts collapsed.
	selectRevision("long333")
	tt.Frame()
	if !tt.HasText("展开全文") || tt.HasText("第二条正文不应自动展开。") {
		t.Fatalf("expected other long revision collapsed, got texts: %v", tt.Texts())
	}

	// Switching to a short revision hides toggle controls.
	selectRevision("short222")
	tt.Frame()
	if tt.HasText("展开全文") || tt.HasText("收起") || tt.HasText("复制说明") {
		t.Fatalf("expected no expand/collapse controls for short desc, got texts: %v", tt.Texts())
	}
	if !tt.HasText(shortDesc) {
		t.Fatalf("expected short desc visible, got texts: %v", tt.Texts())
	}
	if previewDir != "" {
		tt.SetDark(false)
		tt.Frame()
		lightShort = cloneImg()
	}

	// Collapse manually on original revision.
	selectRevision("long111")
	tt.Frame()
	if err := tt.Click("收起"); err != nil {
		t.Fatalf("click collapse: %v", err)
	}
	tt.Frame()
	if p.DescExpandedCommitID != "" {
		t.Fatalf("DescExpandedCommitID = %q, want empty after collapse", p.DescExpandedCommitID)
	}
	if !tt.HasText("展开全文") {
		t.Fatalf("expected expand button after collapse, got texts: %v", tt.Texts())
	}

	if previewDir != "" {
		if err := os.MkdirAll(previewDir, 0o755); err != nil {
			t.Fatal(err)
		}
		// Light 3-state strip: collapsed | expanded | short
		w := lightCollapsed.Bounds().Dx()
		h := lightCollapsed.Bounds().Dy()
		strip := image.NewRGBA(image.Rect(0, 0, w*3, h))
		stddraw.Draw(strip, image.Rect(0, 0, w, h), lightCollapsed, lightCollapsed.Bounds().Min, stddraw.Src)
		stddraw.Draw(strip, image.Rect(w, 0, w*2, h), lightExpanded, lightExpanded.Bounds().Min, stddraw.Src)
		stddraw.Draw(strip, image.Rect(w*2, 0, w*3, h), lightShort, lightShort.Bounds().Min, stddraw.Src)
		saveTestPNG(t, filepath.Join(previewDir, "desc-expand-light.png"), strip)

		// Dark 2-state strip: collapsed | expanded
		darkStrip := image.NewRGBA(image.Rect(0, 0, w*2, h))
		stddraw.Draw(darkStrip, image.Rect(0, 0, w, h), darkCollapsed, darkCollapsed.Bounds().Min, stddraw.Src)
		stddraw.Draw(darkStrip, image.Rect(w, 0, w*2, h), darkExpanded, darkExpanded.Bounds().Min, stddraw.Src)
		saveTestPNG(t, filepath.Join(previewDir, "desc-expand-dark.png"), darkStrip)
	}
}

func saveTestPNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
