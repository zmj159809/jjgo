package jj

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestWorkspaceTrackingDirectories(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	for _, kind := range []string{"git", "jj"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			run := func(binary string, args ...string) {
				t.Helper()
				cmd := exec.CommandContext(t.Context(), binary, args...)
				cmd.Dir = root
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%s %v: %v: %s", binary, args, err, out)
				}
			}
			write := func(name, text string) {
				t.Helper()
				file := filepath.Join(root, name)
				if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte(text), 0644); err != nil {
					t.Fatal(err)
				}
			}
			write("src/nested/keep.txt", "tracked")
			if kind == "jj" {
				requireJJ(t)
				run("jj", "git", "init", "--no-colocate")
				run("jj", "status")
			} else {
				run("git", "init", "-q")
				run("git", "add", "-f", "--", "src/nested/keep.txt")
			}
			write(".gitignore", "/downloads/\n*.txt\n!draft 1.txt\n")
			write("downloads/archive.zip", "")
			write("drafts/draft 1.txt", "")
			write("src/local.txt", "")
			index := NewExecRunner("jj").WorkspaceTracking(t.Context(), root)
			entries := []string{
				"downloads", "downloads/archive.zip", "drafts", "drafts/draft 1.txt",
				"src", "src/nested", "src/nested/keep.txt", "src/local.txt",
			}
			want := map[string]WorkspacePathStatus{
				"downloads": WorkspaceIgnored, "downloads/archive.zip": WorkspaceIgnored,
				"drafts": WorkspaceUntracked, "drafts/draft 1.txt": WorkspaceUntracked,
				"src/local.txt": WorkspaceIgnored,
			}
			if got := index.Statuses(t.Context(), entries); !maps.Equal(got, want) {
				t.Fatalf("statuses = %v, want %v", got, want)
			}
		})
	}
}

func TestWorkspaceTrackingPrefixBoundaries(t *testing.T) {
	t.Parallel()
	index := &WorkspaceTracking{
		tracked: []string{"a-b/file.txt", "a.txt", "a/b.txt", "a0/file.txt"},
	}
	for _, wantTrue := range []string{"a", "a-b", "a-b/file.txt", "a.txt", "a/b.txt", "a0", "a0/file.txt"} {
		if !index.Tracked(wantTrue) {
			t.Fatalf("expected Tracked(%q) = true", wantTrue)
		}
	}
	for _, wantFalse := range []string{"", ".", "a/", "a-b/other.txt", "ab", "a/c.txt", "src"} {
		if index.Tracked(wantFalse) {
			t.Fatalf("expected Tracked(%q) = false", wantFalse)
		}
	}
}
