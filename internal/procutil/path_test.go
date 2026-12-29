package procutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestEnsureDesktopPath(t *testing.T) {
	root := t.TempDir()
	configured := filepath.Join(root, "configured")
	cargo := filepath.Join(root, "cargo home")
	bin := filepath.Join(cargo, "bin")
	for _, dir := range []string{configured, bin} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	exe := "jj"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	for _, dir := range []string{configured, bin} {
		if err := os.WriteFile(filepath.Join(dir, exe), nil, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CARGO_HOME", cargo)
	t.Setenv("PATH", configured)
	EnsureDesktopPath()
	if got, err := exec.LookPath("jj"); err != nil || got != filepath.Join(configured, exe) {
		t.Fatalf("configured path lost precedence: %q, %v", got, err)
	}
	t.Setenv("PATH", "")
	EnsureDesktopPath()
	if got, err := exec.LookPath("jj"); err != nil || got != filepath.Join(bin, exe) {
		t.Fatalf("missing Cargo fallback: %q, %v", got, err)
	}
	path := os.Getenv("PATH")
	EnsureDesktopPath()
	if os.Getenv("PATH") != path || strings.HasPrefix(path, string(os.PathListSeparator)) {
		t.Fatalf("unexpected PATH after repeated setup: %q", os.Getenv("PATH"))
	}
}
