package workspace

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	"jjgo/internal/jj"
)

type workspaceFixtureTemplate struct {
	once       sync.Once
	dir        string
	configTOML string
	err        error
}

var (
	baseWorkspaceRepoTmpl workspaceFixtureTemplate
	workspaceRepoCfgSeq   atomic.Uint64
)

func TestMain(m *testing.M) {
	os.Exit(runWorkspaceTestMain(m))
}

func runWorkspaceTestMain(m *testing.M) int {
	base, err := os.MkdirTemp("", "jjgo-workspace-testmain-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create workspace testmain dir: %v\n", err)
		return 1
	}
	defer removeAllWritable(base)
	defer func() {
		if baseWorkspaceRepoTmpl.dir != "" {
			removeAllWritable(baseWorkspaceRepoTmpl.dir)
		}
	}()

	appData := filepath.Join(base, "appdata")
	xdgCfg := filepath.Join(base, "xdg-config")
	_ = os.MkdirAll(appData, 0o755)
	_ = os.MkdirAll(xdgCfg, 0o755)
	_ = os.Setenv("APPDATA", appData)
	_ = os.Setenv("XDG_CONFIG_HOME", xdgCfg)
	_ = os.Setenv("JJ_CONFIG", filepath.Join(base, "jj-config.toml"))

	return m.Run()
}

func removeAllWritable(root string) {
	if root == "" {
		return
	}
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			_ = os.Chmod(path, 0o755)
		} else {
			_ = os.Chmod(path, 0o644)
		}
		return nil
	})
	_ = os.RemoveAll(root)
}

func copyTestDir(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := dst
		if rel != "." {
			target = filepath.Join(dst, rel)
		}
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			linkTarget, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(linkTarget, target)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatalf("copyTestDir(%q -> %q): %v", src, dst, err)
	}
}

func assignIsolatedWorkspaceRepoConfig(t *testing.T, repoDir, configTOML string) {
	t.Helper()
	newID := fmt.Sprintf("d%019x", workspaceRepoCfgSeq.Add(1))
	configIDPath := filepath.Join(repoDir, ".jj", "repo", "config-id")
	if err := os.WriteFile(configIDPath, []byte(newID), 0o644); err != nil {
		t.Fatalf("write isolated config-id: %v", err)
	}
	// jj 在 macOS 和 Linux 都遵循 XDG_CONFIG_HOME，Go 的 macOS 默认目录不同。
	cfgRoot := os.Getenv("XDG_CONFIG_HOME")
	if runtime.GOOS == "windows" {
		cfgRoot = os.Getenv("APPDATA")
	}
	repoCfgDir := filepath.Join(cfgRoot, "jj", "repos", newID)
	if err := os.MkdirAll(repoCfgDir, 0o755); err != nil {
		t.Fatalf("mkdir isolated repo config dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoCfgDir, "config.toml"), []byte(configTOML), 0o644); err != nil {
		t.Fatalf("write isolated repo config.toml: %v", err)
	}
}

func cachedWorkspaceBaseRepo(t *testing.T, dst string) {
	t.Helper()
	baseWorkspaceRepoTmpl.once.Do(func() {
		dir, err := os.MkdirTemp("", "jjgo-workspace-base-tmpl-")
		if err != nil {
			baseWorkspaceRepoTmpl.err = err
			return
		}
		runner := jj.NewExecRunner("jj")
		ctx := context.Background()
		if res := runner.Run(ctx, jj.RunRequest{Dir: dir, UseDirOnly: true, Args: []string{"git", "init"}}); res.Err != nil {
			removeAllWritable(dir)
			baseWorkspaceRepoTmpl.err = fmt.Errorf("jj git init: %w (%s)", res.Err, res.Stderr)
			return
		}
		baseWorkspaceRepoTmpl.dir = dir
		baseWorkspaceRepoTmpl.configTOML = "[user]\nname = \"WS Tester\"\nemail = \"ws@example.com\"\n"
	})
	if baseWorkspaceRepoTmpl.err != nil {
		t.Fatalf("build base workspace repo template: %v", baseWorkspaceRepoTmpl.err)
	}
	copyTestDir(t, baseWorkspaceRepoTmpl.dir, dst)
	assignIsolatedWorkspaceRepoConfig(t, dst, baseWorkspaceRepoTmpl.configTOML)
}
