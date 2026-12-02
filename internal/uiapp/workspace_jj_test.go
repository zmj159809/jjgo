package uiapp

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestWorkspaceEditorSaveVisibleInJJDiff(t *testing.T) {
	root := createRealTestRepo(t)
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	a.OpenDirectory(root)
	waitUntil(t, tt, q, "working copy loaded", func() bool { p := a.activeProject(); return p != nil && p.WorkingCopy != nil && !p.Loading })
	if err := tt.Click("Files"); err != nil {
		t.Fatal(err)
	}
	p := a.activeProject()
	waitUntil(t, tt, q, "file tree ready", func() bool { return p.ActiveView == ViewFiles && tt.HasText("hello.txt") })
	if err := tt.Click("hello.txt"); err != nil {
		t.Fatal(err)
	}
	d := p.FileDocuments["hello.txt"]
	if d == nil {
		t.Fatalf("open: %s", p.FileEditorErr)
	}
	d.Editor.Buffer.Edit(editor.Edit{Start: 0, End: d.Editor.Buffer.Len(), Text: "written in jjgo\n"})
	tt.Frame()
	if err := tt.Click("Save File"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "file saved and refreshed", func() bool { return !d.Editor.Buffer.Modified() && !p.Loading })
	r := jj.NewExecRunner("jj").Run(t.Context(), jj.RunRequest{Dir: root, Args: []string{"diff", "--git", "-r", "@", "hello.txt"}})
	if r.Err != nil || !strings.Contains(r.Stdout, "+written in jjgo") {
		t.Fatalf("saved edit not visible in JJ: %v\n%s\n%s", r.Err, r.Stdout, r.Stderr)
	}
}
