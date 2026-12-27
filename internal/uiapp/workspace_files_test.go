package uiapp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func TestWorkspaceFilesTreeAndMetadataExclusion(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, dir := range []string{"src/nested", ".jj", ".git"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"src/nested/main.go", ".hidden"} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte("text"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, ".jj", "repo.db"), []byte("internal"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "config"), []byte("internal"), 0o644); err != nil {
		t.Fatal(err)
	}

	tree, err := listWorkspaceFiles(root, ".")
	if err != nil {
		t.Fatal(err)
	}
	if !tree.isDir("src") || len(tree.childrenOf("src")) != 0 {
		t.Fatalf("expected an unopened directory: %+v", tree)
	}
	nested, err := listWorkspaceFiles(root, "src/nested")
	if err != nil || nested.byPath["src/nested/main.go"].Path == "" {
		t.Fatalf("expected nested file: %+v, %v", nested, err)
	}
	for _, path := range []string{".hidden"} {
		if _, ok := tree.byPath[path]; !ok {
			t.Errorf("tree is missing %q", path)
		}
	}
	for _, path := range []string{".jj", ".git"} {
		if tree.isDir(path) {
			t.Errorf("tree unexpectedly includes metadata path %q", path)
		}
	}
}

func TestWorkspaceFileReadWriteAndSafety(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "sub", "note.txt")
	if err := os.WriteFile(file, []byte("before\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	text, reason, err := readWorkspaceTextFile(root, "sub/note.txt")
	if err != nil || reason != "" || text != "before\n" {
		t.Fatalf("read = (%q, %q, %v)", text, reason, err)
	}
	if err := writeWorkspaceTextFile(root, "sub/note.txt", "after\n", text); err != nil {
		t.Fatal(err)
	}
	if err := writeWorkspaceTextFile(root, "sub/note.txt", "stale", text); err == nil {
		t.Fatal("overwrote externally modified file")
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "after\n" {
		t.Fatalf("saved bytes = %q, err=%v", data, err)
	}

	if err := os.WriteFile(filepath.Join(root, "binary.bin"), []byte{0, 1, 2}, 0o644); err != nil {
		t.Fatal(err)
	}
	_, reason, err = readWorkspaceTextFile(root, "binary.bin")
	if err != nil || !strings.Contains(reason, "read-only") {
		t.Fatalf("binary read = reason %q, err %v", reason, err)
	}
	if _, _, err := readWorkspaceTextFile(root, "../outside"); err == nil {
		t.Fatal("path traversal was accepted")
	}
	if err := writeWorkspaceTextFile(root, "binary.bin", "replacement", string([]byte{0, 1, 2})); err == nil {
		t.Fatal("binary file write was accepted")
	}
	data, err = os.ReadFile(filepath.Join(root, "binary.bin"))
	if err != nil || string(data) != string([]byte{0, 1, 2}) {
		t.Fatalf("binary file changed after rejected write: %v, %v", data, err)
	}
}

func TestWorkspaceFileLargeAndSymlinkAreReadOnly(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	large := strings.Repeat("x", int(maxEditableFileBytes)+1)
	if err := os.WriteFile(filepath.Join(root, "large.txt"), []byte(large), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, reason, err := readWorkspaceTextFile(root, "large.txt"); err != nil || !strings.Contains(reason, "read-only") {
		t.Fatalf("large file read = reason %q, err %v", reason, err)
	}
	if err := os.WriteFile(filepath.Join(root, "target.txt"), []byte("safe"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link.txt")
	if err := os.Symlink(filepath.Join(root, "target.txt"), link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, _, err := readWorkspaceTextFile(root, "link.txt"); err == nil {
		t.Fatal("symlink was accepted")
	}
	if err := writeWorkspaceTextFile(root, "link.txt", "unsafe", "safe"); err == nil {
		t.Fatal("symlink write was accepted")
	}
	data, err := os.ReadFile(filepath.Join(root, "target.txt"))
	if err != nil || string(data) != "safe" {
		t.Fatalf("symlink target changed: %q, %v", data, err)
	}
}

func TestWorkspaceBufferEquals(t *testing.T) {
	t.Parallel()
	empty := editor.NewBuffer("")
	if !workspaceBufferEquals(empty, "") || workspaceBufferEquals(empty, "a") {
		t.Fatal("empty buffer equality mismatch")
	}
	large := strings.Repeat("0123456789abcdef", 1024) // spans multiple 4 KiB rope chunks
	buf := editor.NewBuffer(large)
	if !workspaceBufferEquals(buf, large) {
		t.Fatal("expected large buffer to equal its source text")
	}
	if workspaceBufferEquals(buf, large[:len(large)-1]) {
		t.Fatal("length mismatch should return false")
	}
	changed := large[:5000] + "X" + large[5001:]
	if workspaceBufferEquals(buf, changed) {
		t.Fatal("content mismatch across rope chunks should return false")
	}
}
