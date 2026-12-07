package uiapp

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestLogTableScrollsToRootWithinWindow(t *testing.T) {
	t.Parallel()
	q := &uiQueue{notify: make(chan struct{}, 1)}
	cfg := config.DefaultConfig()
	cfg.Locale = i18n.LocaleEn
	app := NewApp(Options{
		ConfigPath: filepath.Join(t.TempDir(), "config.json"),
		Config:     cfg,
		Translator: i18n.NewTranslator(i18n.LocaleEn),
		PostUI:     q.post,
	})
	const winW, winH = 1280, 600
	tt := ui.NewTester(app.View, winW, winH)
	t.Cleanup(func() { app.Close() })

	const total = 35
	revs := make([]jj.Revision, total)
	for i := 0; i < total; i++ {
		id := fmt.Sprintf("%040x", total-i)
		var parents []string
		if i < total-1 {
			parents = []string{fmt.Sprintf("%040x", total-i-1)}
		}
		rev := jj.Revision{
			ChangeID:           fmt.Sprintf("ch%06dxxxxxxxxxxxxxxxxxxxxxxxx", i),
			ChangeIDShort:      fmt.Sprintf("ch%02d", i),
			CommitID:           id,
			CommitIDShort:      id[:8],
			Parents:            parents,
			Description:        fmt.Sprintf("feat: revision %02d", i),
			AuthorName:         "Tester",
			AuthorTime:         "2026-12-08 00:00:00 +0800",
			CurrentWorkingCopy: i == 0,
		}
		if i == total-1 {
			rev.ChangeID = "zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"
			rev.ChangeIDShort = "zz"
			rev.CommitID = "0000000000000000000000000000000000000000"
			rev.CommitIDShort = "00"
			rev.Parents = nil
			rev.Description = ""
			rev.Immutable = true
			rev.Empty = true
			rev.Root = true
		}
		revs[i] = rev
	}

	p := attachTestProject(app, "p-scroll", "scroll-repo", "/tmp/scroll-repo-status-marker", revs)
	p.RevsetPreset = "all"
	p.RevsetQuery = "all()"
	p.LogSearchText = "all()"

	tt.Frame()
	tt.Frame()

	statusRect, ok := tt.Find(p.Path)
	if !ok {
		t.Fatalf("status bar path missing from frame: %q", tt.Texts())
	}
	if statusRect.H <= 0 || statusRect.Y+statusRect.H > winH {
		t.Fatalf("status bar overflowed window height %d: rect=%+v", winH, statusRect)
	}

	firstRect, ok := tt.Find("feat: revision 00")
	if !ok {
		t.Fatalf("first revision row missing: %q", tt.Texts())
	}
	for i := 0; i < 40; i++ {
		tt.Scroll(firstRect.X+20, firstRect.Y+20, 0, 200)
		tt.Frame()
	}

	rootRect, ok := tt.Find("(root)")
	if !ok {
		t.Fatalf("root revision not visible after scrolling to bottom: %q", tt.Texts())
	}
	if rootRect.H <= 0 || rootRect.Y < 0 || rootRect.Y+rootRect.H > statusRect.Y {
		t.Fatalf("root revision clipped outside visible table viewport (statusY=%.1f): rootRect=%+v", statusRect.Y, rootRect)
	}

	// Verify console drawer + divergent banner also keep the status bar inside the window.
	app.consoleOpen = true
	p.Divergent = []jj.Revision{
		{ChangeID: "divchange1", CommitID: "1111111111111111111111111111111111111111", Divergent: true, ChangeOffset: 0},
		{ChangeID: "divchange1", CommitID: "2222222222222222222222222222222222222222", Divergent: true, ChangeOffset: 1},
	}
	tt.Frame()
	tt.Frame()
	statusRect, ok = tt.Find(p.Path)
	if !ok || statusRect.H <= 0 || statusRect.Y+statusRect.H > winH {
		t.Fatalf("status bar overflowed with console+divergent banner: ok=%v rect=%+v", ok, statusRect)
	}
}

func TestLogLoadMoreAndLoadAll_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createRealTestRepo(t)
	runner := jj.NewExecRunner("jj")
	for i := 1; i <= 2; i++ {
		if r := runner.Run(t.Context(), jj.RunRequest{
			Dir:  dir,
			Args: []string{"new", "-m", fmt.Sprintf("feat: step %d", i)},
		}); r.Err != nil {
			t.Fatalf("jj new step %d: %v (%s)", i, r.Err, r.Stderr)
		}
	}

	a, tt, q := newTestApp(t, i18n.LocaleEn)
	a.cfg.LogLimit = 2
	a.OpenDirectory(dir)
	waitUntil(t, tt, q, "initial load", func() bool {
		p := a.activeProject()
		return p != nil && !p.Loading && len(p.Revisions) == 2
	})
	p := a.activeProject()

	if err := tt.Click("All"); err != nil {
		t.Fatalf("click All preset: %v", err)
	}
	waitUntil(t, tt, q, "all() capped at 2", func() bool {
		return !p.Loading && p.RevsetQuery == "all()" && len(p.Revisions) == 2 && p.LogHasMore
	})
	if !tt.HasText("Load +2") || !tt.HasText("Load All") {
		t.Fatalf("expected pagination buttons when truncated, texts=%q", tt.Texts())
	}

	if err := tt.Click("Load +2"); err != nil {
		t.Fatalf("click Load +2: %v", err)
	}
	waitUntil(t, tt, q, "loaded 4 revisions", func() bool {
		return !p.Loading && len(p.Revisions) == 4 && p.LogHasMore
	})

	if err := tt.Click("Load All"); err != nil {
		t.Fatalf("click Load All: %v", err)
	}
	waitUntil(t, tt, q, "loaded all revisions including root", func() bool {
		return !p.Loading && !p.LogHasMore && len(p.Revisions) == 5 && p.Revisions[len(p.Revisions)-1].Root
	})
	if tt.HasText("Load All") {
		t.Fatalf("pagination bar should hide after loading all revisions, texts=%q", tt.Texts())
	}

	// Exact limit matching total count must not show Load More / Load All.
	exact := len(p.Revisions)
	a.cfg.LogLimit = exact
	p.LogLimitOverride = 0
	a.RefreshLogOnly(p)
	waitUntil(t, tt, q, "exact limit refresh", func() bool {
		return !p.Loading && len(p.Revisions) == exact
	})
	if p.LogHasMore || tt.HasText("Load All") {
		t.Fatalf("exact limit (%d) must not report LogHasMore: hasMore=%v texts=%q", exact, p.LogHasMore, tt.Texts())
	}

	// Switching preset resets the per-query limit override.
	a.cfg.LogLimit = 2
	if err := tt.Click("Default"); err != nil {
		t.Fatalf("click Default preset: %v", err)
	}
	waitUntil(t, tt, q, "reset to default limit", func() bool {
		return !p.Loading && p.RevsetPreset == "default" && p.LogLimitOverride == 0 && len(p.Revisions) == 2 && p.LogHasMore
	})
}
