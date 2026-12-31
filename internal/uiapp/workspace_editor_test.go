package uiapp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/i18n"
)

func TestWorkspaceFilePromptNavigation(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	put := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, path), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("first.txt", "initial\r\n")
	put("next.txt", "next")
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	p := newTestProject("", "editor", dir)
	p.FileTreeGen = 1
	drain := func() {
		t.Helper()
		a.WaitIdle()
		q.drain(tt)
	}
	a.requestWorkspaceFile(p, "first.txt")
	drain()
	doc := p.FileDocuments["first.txt"]
	if doc == nil {
		t.Fatalf("file failed to open: %s", p.FileEditorErr)
	}
	doc.Editor.Insert("draft")
	a.requestWorkspaceFile(p, "next.txt")
	a.resolveWorkspaceFilePrompt(p, "cancel")
	if p.FileActivePath != "first.txt" || !doc.Editor.Buffer.Modified() || len(p.FileTabs) != 1 {
		t.Fatal("cancel lost original document or opened the requested tab")
	}
	a.requestWorkspaceFile(p, "next.txt")
	a.resolveWorkspaceFilePrompt(p, "save")
	drain()
	drain()
	if p.FileActivePath != "next.txt" || p.FileDocuments["next.txt"] == nil || len(p.FileTabs) != 2 {
		t.Fatalf("didn't open requested file after save: %+v %s", p.FileTabs, p.FileEditorErr)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "first.txt")); err != nil || string(b) != "draftinitial\r\n" || string(b) != doc.Original {
		t.Fatalf("saved content and baseline should retain CRLF: %q %q %v", b, doc.Original, err)
	}
	a.requestWorkspaceFile(p, "first.txt")
	doc.Editor.Insert("more")
	filesTT := ui.NewTester(func() { a.renderWorkspaceFilesView(p) }, 1280, 820)
	defer filesTT.Close()
	defer assertCleanReactivity(t, filesTT)
	if err := filesTT.Click("next.txt"); err != nil {
		t.Fatal(err)
	}
	if !p.FilePromptOpen || p.FileActivePath != "first.txt" {
		t.Fatal("tab button bypassed dirty prompt")
	}
	put("first.txt", "external\n")
	a.resolveWorkspaceFilePrompt(p, "save")
	drain()
	if !p.FilePromptOpen || p.FileEditorErr == "" || !doc.Editor.Buffer.Modified() {
		t.Fatal("stale save did not retain prompt and changes")
	}
	a.resolveWorkspaceFilePrompt(p, "discard")
	drain()
	drain()
	if p.FileActivePath != "next.txt" || doc.Original != "external\n" || doc.Editor.Buffer.Modified() {
		t.Fatal("discard did not reload baseline and continue")
	}
	a.requestWorkspaceFile(p, "first.txt")
	doc.Editor.Insert("change")
	a.closeWorkspaceFileTab(p, "first.txt")
	a.resolveWorkspaceFilePrompt(p, "save")
	drain()
	if p.FileActivePath != "next.txt" || len(p.FileTabs) != 1 {
		t.Fatalf("save-and-close failed: %s", p.FileEditorErr)
	}
}

func TestWorkspaceTreeErrorWaitsForRetry(t *testing.T) {
	t.Parallel()
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	p := &ProjectUIState{Path: filepath.Join(t.TempDir(), "missing")}
	a.loadWorkspaceFileTree(p, false)
	a.WaitIdle()
	q.drain(tt)
	if p.FileTreeErr == "" {
		t.Fatal("expected a filesystem error")
	}
	gen := p.FileTreeGen
	a.loadWorkspaceFileTree(p, false)
	if p.FileTreeGen != gen {
		t.Fatal("redraw retried failed load")
	}
	if err := os.Mkdir(p.Path, 0700); err != nil {
		t.Fatal(err)
	}
	a.loadWorkspaceFileTree(p, true)
	a.WaitIdle()
	q.drain(tt)
	if p.FileTreeErr != "" || p.FileTreeGen != gen+1 {
		t.Fatalf("explicit retry failed: %s", p.FileTreeErr)
	}
}

func TestWorkspaceEditorUsesAbsoluteLineNumbers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sample.txt"), []byte("one\ntwo\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	p := newTestProject("", "editor", dir)
	p.FileTreeGen = 1
	a.openWorkspaceFile(p, "sample.txt")
	a.WaitIdle()
	q.drain(tt)

	doc := p.FileDocuments["sample.txt"]
	if doc == nil {
		t.Fatalf("expected sample.txt opened, err=%q", p.FileEditorErr)
	}
	if doc.Editor.LineNumbers != editor.LineNumbersOn {
		t.Fatalf("LineNumbers = %v, want %v (LineNumbersOn)", doc.Editor.LineNumbers, editor.LineNumbersOn)
	}

	filesTT := ui.NewTester(func() { a.renderWorkspaceFilesView(p) }, 1280, 820)
	defer filesTT.Close()
	defer assertCleanReactivity(t, filesTT)
	filesTT.Frame()
}
