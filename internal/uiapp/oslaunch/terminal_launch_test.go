package oslaunch

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestTerminalCommandParsingAndValidation(t *testing.T) {
	t.Parallel()

	args, err := splitCommandArgs(`'/opt/my term/bin' --title "repo shell" two\ words ''`)
	want := []string{"/opt/my term/bin", "--title", "repo shell", "two words", ""}
	if err != nil || !slices.Equal(args, want) {
		t.Fatalf("splitCommandArgs = %q, %v, want %q", args, err, want)
	}
	winArgs, err := splitCommandArgs(`"C:\Program Files\WezTerm\wezterm.exe" start --cwd D:\repo\sub`)
	wantWin := []string{`C:\Program Files\WezTerm\wezterm.exe`, "start", "--cwd", `D:\repo\sub`}
	if err != nil || !slices.Equal(winArgs, wantWin) {
		t.Fatalf("splitCommandArgs(windows) = %q, %v, want %q", winArgs, err, wantWin)
	}
	for _, invalid := range []string{"", "   ", `kitty 'unclosed`, `kitty trailing\`, `"" --flag`} {
		if _, err := splitCommandArgs(invalid); err == nil {
			t.Errorf("expected error for invalid command %q", invalid)
		}
	}

	repoDir := t.TempDir()
	exe, builtArgs, err := buildConfiguredTerminalArgs(repoDir, `"/usr/bin/myterm" --cwd={dir} --dir {dir}`)
	if err != nil {
		t.Fatalf("buildConfiguredTerminalArgs: %v", err)
	}
	if exe != "/usr/bin/myterm" {
		t.Fatalf("exe = %q, want /usr/bin/myterm", exe)
	}
	wantBuilt := []string{"--cwd=" + repoDir, "--dir", repoDir}
	if !slices.Equal(builtArgs, wantBuilt) {
		t.Fatalf("builtArgs = %q, want %q", builtArgs, wantBuilt)
	}

	if err := LaunchTerminalInDir("", ""); err == nil {
		t.Fatal("expected error for empty repoDir")
	}
	missing := filepath.Join(repoDir, "does-not-exist")
	if err := LaunchTerminalInDir(missing, ""); err == nil {
		t.Fatal("expected error for non-existent repoDir")
	}
	filePath := filepath.Join(repoDir, "file.txt")
	if err := os.WriteFile(filePath, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := LaunchTerminalInDir(filePath, ""); err == nil {
		t.Fatal("expected error when repoDir is a file")
	}
}
