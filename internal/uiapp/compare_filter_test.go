package uiapp

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/jj"
	"jjgo/internal/workspace"
)

func TestCompareFileTreeFilter(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	p := newProjectUIState(&workspace.Project{ID: "p-cmp", Name: "cmp", Path: t.TempDir()}, nil, editor.DiffSplit, ViewCompare, "default")
	p.CompareFiles = []jj.ChangedFile{
		{Path: "src/main.go", Status: jj.FileModified},
		{Path: "src/new.go", Status: jj.FileAdded},
		{Path: "docs/old.md", Status: jj.FileDeleted},
		{Path: "pkg/moved.go", OldPath: "pkg/legacy.go", Status: jj.FileRenamed},
	}
	p.CompareFileTreeData = buildFileTree(p.CompareFiles)

	tree, n := p.filteredCompareFileTree()
	if n != 4 || len(tree.byPath) != 4 {
		t.Fatalf("unfiltered = %d / %d, want 4", n, len(tree.byPath))
	}
	p.CompareFileStatus = "R"
	tree, n = p.filteredCompareFileTree()
	if n != 1 || tree.byPath["pkg/moved.go"].OldPath != "pkg/legacy.go" {
		t.Fatalf("status R filter = %d / %+v", n, tree.byPath)
	}
	p.CompareFileStatus = ""
	p.CompareFileFilter = "legacy"
	tree, n = p.filteredCompareFileTree()
	if n != 1 || tree.byPath["pkg/moved.go"].Path != "pkg/moved.go" {
		t.Fatalf("old path query filter = %d / %+v", n, tree.byPath)
	}
}
