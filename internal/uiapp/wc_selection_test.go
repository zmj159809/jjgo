package uiapp

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/jj"
)

func TestWCDirSelectionChecksEveryFileBelow(t *testing.T) {
	t.Parallel()
	files := []jj.ChangedFile{
		{Path: "src/a.txt"},
		{Path: "src/nested/b.txt"},
		{Path: "top.txt"},
	}
	p := &ProjectUIState{WCFiles: files}
	p.WCFileTreeData = buildFileTree(files)
	p.syncWCCheckboxes(files)

	below := p.WCFileTreeData.filesUnder("src")
	slices.Sort(below)
	if want := []string{"src/a.txt", "src/nested/b.txt"}; !slices.Equal(below, want) {
		t.Fatalf("filesUnder(src) = %v, want %v", below, want)
	}

	p.setWCDirChecked("src", true)
	got := p.checkedWCPaths()
	slices.Sort(got)
	if want := []string{"src/a.txt", "src/nested/b.txt"}; !slices.Equal(got, want) {
		t.Fatalf("checkedWCPaths after checking src = %v, want %v", got, want)
	}

	*p.wcCheckPtr("top.txt") = true
	p.setWCDirChecked("src", false)
	if got, want := p.checkedWCPaths(), []string{"top.txt"}; !slices.Equal(got, want) {
		t.Fatalf("checkedWCPaths after unchecking src = %v, want %v", got, want)
	}
}

func TestDirCheckStateMixesPartialSelection(t *testing.T) {
	t.Parallel()
	files := []jj.ChangedFile{
		{Path: "src/a.txt"},
		{Path: "src/nested/b.txt"},
		{Path: "top.txt"},
	}
	tree := buildFileTree(files)
	checked := map[string]ui.CheckState{}

	if got := tree.checkStateUnder("src", func(p string) ui.CheckState { return checked[p] }); got != ui.CheckOff {
		t.Fatalf("empty selection state = %v, want CheckOff", got)
	}
	checked["src/a.txt"] = ui.CheckMixed
	if got := tree.checkStateUnder("src", func(p string) ui.CheckState { return checked[p] }); got != ui.CheckMixed {
		t.Fatalf("mixed child state = %v, want CheckMixed", got)
	}
	checked["src/a.txt"] = ui.CheckOn
	if got := tree.checkStateUnder("src", func(p string) ui.CheckState { return checked[p] }); got != ui.CheckMixed {
		t.Fatalf("partial selection state = %v, want CheckMixed", got)
	}
	checked["src/nested/b.txt"] = ui.CheckOn
	if got := tree.checkStateUnder("src", func(p string) ui.CheckState { return checked[p] }); got != ui.CheckOn {
		t.Fatalf("full selection state = %v, want CheckOn", got)
	}
	checked["src/nested/b.txt"] = ui.CheckMixed
	if got := tree.checkStateUnder("src", func(p string) ui.CheckState { return checked[p] }); got != ui.CheckMixed {
		t.Fatalf("on + mixed child state = %v, want CheckMixed", got)
	}
	if got := tree.checkStateUnder("top.txt", func(p string) ui.CheckState { return checked[p] }); got != ui.CheckOff {
		t.Fatalf("file item state = %v, want CheckOff", got)
	}
}
