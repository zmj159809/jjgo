package uiapp

import (
	"testing"

	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/workspace"
)

func TestOpsAndRefsCachesInvalidateOnChanges(t *testing.T) {
	t.Parallel()
	app, _, _ := newTestApp(t, i18n.LocaleEn)
	p := newProjectUIState(&workspace.Project{ID: "p-cache", Name: "cache", Path: t.TempDir(), Client: jj.NewClient(t.TempDir(), noopTestRunner{})}, nil, editor.DiffSplit, ViewOperations, "default")
	p.OpID = "op-1"
	p.Operations = []jj.Operation{
		{ID: "op-2", Description: "commit", Time: "2026-12-26 10:00", Current: true},
		{ID: "op-1", Description: "init", Time: "2026-12-26 09:00", Root: true},
	}

	v1 := app.cachedOpsPageView(p)
	v2 := app.cachedOpsPageView(p)
	if len(v1.PageOps) != 2 || len(v2.PageOps) != 2 || !p.opsPageCache.valid {
		t.Fatalf("unexpected ops cache result: %+v", v1)
	}
	p.Operations[0].ID = "op-3"
	v3 := app.cachedOpsPageView(p)
	if v3.PageOps[0].ID != "op-3" {
		t.Fatalf("ops cache did not invalidate on ID change: %q", v3.PageOps[0].ID)
	}

	p.Bookmarks = []jj.Bookmark{{Name: "feat/a", Present: true, TargetCommitID: "aaa"}}
	r1 := app.cachedRefsSidebar(p, "")
	tree1 := r1.localTree
	r2 := app.cachedRefsSidebar(p, "")
	if r2.localTree != tree1 {
		t.Fatal("expected refs cache hit to reuse bookmark tree pointer")
	}
	p.Bookmarks[0].Name = "feat/b"
	r3 := app.cachedRefsSidebar(p, "")
	if r3.localTree == tree1 || len(r3.local) != 1 || r3.local[0].Name != "feat/b" {
		t.Fatal("expected refs cache to rebuild when bookmark changed in place")
	}
}

func TestInitialOpLogLimitSkipsOutsideOperationsView(t *testing.T) {
	t.Parallel()
	app, _, _ := newTestApp(t, i18n.LocaleEn)
	p := newProjectUIState(&workspace.Project{ID: "p-op", Name: "op", Path: t.TempDir()}, nil, editor.DiffSplit, ViewLog, "default")
	if got := app.initialOpLogLimitForView(p); got != -1 {
		t.Fatalf("ViewLog opLimit = %d, want -1", got)
	}
	p.setActiveViewValue(ViewOperations)
	if got := app.initialOpLogLimitForView(p); got != defaultOpLogLimit {
		t.Fatalf("ViewOperations opLimit = %d, want %d", got, defaultOpLogLimit)
	}
	app.opLogLimit = 3
	p.setActiveViewValue(ViewLog)
	if got := app.initialOpLogLimitForView(p); got != 3 {
		t.Fatalf("explicit opLogLimit = %d, want 3", got)
	}
}
