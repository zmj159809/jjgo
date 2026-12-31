package uiapp

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/i18n"
)

func TestWorkspaceCreateAndCopy(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, name := range []string{"src", "dst"} {
		if err := createWorkspaceEntry(root, ".", name, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := createWorkspaceEntry(root, "src", "empty", true); err != nil {
		t.Fatal(err)
	}
	if err := createWorkspaceEntry(root, "src", "data.bin", false); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(root, "src", "data.bin")
	data := []byte{0, 1, 234, 0}
	if err := os.WriteFile(original, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := createWorkspaceEntry(root, "src", "data.bin", false); err == nil {
		t.Fatal("recreation did not reject existing file")
	}
	if err := os.Mkdir(filepath.Join(root, "src", ".jj"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := copyWorkspaceEntry(root, "src", "src/empty"); err == nil {
		t.Fatal("copied into own subtree")
	}
	if err := copyWorkspaceEntry(root, "src", "dst"); err != nil {
		t.Fatal(err)
	}
	if err := copyWorkspaceEntry(root, "src", "dst"); err == nil {
		t.Fatal("copy overwrote existing directory")
	}
	dst := filepath.Join(root, "dst", "src", "data.bin")
	if b, err := os.ReadFile(dst); err != nil || !bytes.Equal(b, data) {
		t.Fatalf("copied bytes %v, %v", b, err)
	}
	if b, err := os.ReadFile(original); err != nil || !bytes.Equal(b, data) {
		t.Fatalf("original changed: %v, %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(root, "dst", "src", ".jj")); !os.IsNotExist(err) {
		t.Fatalf("copied metadata: %v", err)
	}
	tree, err := listWorkspaceFiles(root, "dst/src")
	if err != nil {
		t.Fatal(err)
	}
	if !tree.isDir("dst/src/empty") || len(tree.childrenOf("dst/src/empty")) != 0 {
		t.Fatal("empty directory is missing from copied tree")
	}
	if absolute, dir, err := workspaceActionPath(root, "dst/src/data.bin"); absolute != dst || dir || err != nil {
		t.Fatalf("workspace path = %q, directory=%v, error=%v", absolute, dir, err)
	}
}

func TestWorkspaceRejectsUnsafeActionPaths(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, name := range []string{"", "..", "../escape", `dir\file`, "/absolute", "stream.txt:ads", ".JJ", ".Git", "alias. ", "CON.txt", "NUL", "COM¹.foo"} {
		if err := createWorkspaceEntry(root, ".", name, false); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	for _, parent := range []string{"", "../outside", "child/..", "/absolute", ".jj", ".git"} {
		if err := createWorkspaceEntry(root, parent, "file", false); err == nil {
			t.Errorf("accepted parent %q", parent)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("safe"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := copyWorkspaceEntry(root, "file", "."); err == nil {
		t.Fatal("same file copy should not overwrite")
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := createWorkspaceEntry(root, "escape", "file", false); err == nil {
		t.Fatal("created outside root")
	}
	if err := copyWorkspaceEntry(root, "file", "escape"); err == nil {
		t.Fatal("copied outside root")
	}
	if _, _, err := workspaceActionPath(root, "escape"); err == nil {
		t.Fatal("accepted symlink for launch")
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Fatalf("outside changed: %v, %v", entries, err)
	}
}

func TestWorkspaceFileMenuActions(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	file := filepath.Join(root, "source.txt")
	if err := os.WriteFile(file, []byte("copy me"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, q := newTestModel(t, i18n.LocaleEn)
	tree, err := listWorkspaceFiles(root, ".")
	if err != nil {
		t.Fatal(err)
	}
	p := newTestProject("", "actions", root)
	p.BrowserTreeData = tree
	p.FileTreeGen = 1
	p.SplitSignals.Files.Set(25)
	ui.TakeTurn(t)
	tt := ui.NewTester(func() { a.renderWorkspaceFilesView(p) }, 1280, 800)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	right := func(label string) {
		t.Helper()
		if err := tt.RightClick(label); err != nil {
			t.Fatal(err)
		}
	}
	choose := func(label string) {
		t.Helper()
		if err := tt.ChooseMenuItem(label); err != nil {
			t.Fatal(err)
		}
	}
	drain := func() { t.Helper(); a.WaitIdle(); q.drain(tt); a.WaitIdle(); q.drain(tt) }
	click("Add…")
	click("New Folder…")
	tt.Type("new folder")
	click("Create")
	drain()
	if !p.BrowserTreeData.isDir("new folder") {
		t.Fatalf("new folder missing: %s", p.FileActions.problem)
	}
	right("new folder")
	choose("New File…")
	tt.Type("new file.txt")
	click("Create")
	drain()
	if _, err := os.Stat(filepath.Join(root, "new folder", "new file.txt")); err != nil {
		t.Fatal(err)
	}
	right("source.txt")
	choose("Copy Absolute Path")
	drain()
	if got := tt.Clipboard(); got != file {
		t.Fatalf("clipboard = %q; want %q", got, file)
	}
	right("source.txt")
	choose("Copy")
	right("new folder")
	choose("Paste into This Folder")
	drain()
	if b, err := os.ReadFile(filepath.Join(root, "new folder", "source.txt")); err != nil || string(b) != "copy me" {
		t.Fatalf("pasted = %q, %v", b, err)
	}
}
