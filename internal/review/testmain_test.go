package review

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

type reviewFixtureTemplate struct {
	once       sync.Once
	dir        string
	configTOML string
	err        error
}

var (
	baseReviewRepoTmpl reviewFixtureTemplate
	reviewRepoCfgSeq   atomic.Uint64
)

func TestMain(m *testing.M) {
	os.Exit(runReviewTestMain(m))
}

// markSlowTest 标记较重的真实 jj/git 集成测试，使 `go test -short` 跳过它们，
// 并允许 `make test-slow` 单独运行带 `_Slow` 后缀的测试。
func markSlowTest(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("slow integration test (run without -short or via `make test-slow`)")
	}
}

func shortTempDir(t *testing.T, prefix string) string {
	t.Helper()
	dir, err := os.MkdirTemp("", prefix)
	if err != nil {
		t.Fatalf("MkdirTemp(%q): %v", prefix, err)
	}
	t.Cleanup(func() { removeAllWritable(dir) })
	return dir
}

func runReviewTestMain(m *testing.M) int {
	base, err := os.MkdirTemp("", "jjgo-review-testmain-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create review testmain dir: %v\n", err)
		return 1
	}
	defer removeAllWritable(base)
	defer func() {
		if baseReviewRepoTmpl.dir != "" {
			removeAllWritable(baseReviewRepoTmpl.dir)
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

func assignIsolatedReviewRepoConfig(t *testing.T, repoDir, configTOML string) {
	t.Helper()
	newID := fmt.Sprintf("c%019x", reviewRepoCfgSeq.Add(1))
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

func cachedReviewBaseRepo(t *testing.T, dst string) {
	t.Helper()
	baseReviewRepoTmpl.once.Do(func() {
		dir, err := os.MkdirTemp("", "jjgo-review-base-tmpl-")
		if err != nil {
			baseReviewRepoTmpl.err = err
			return
		}
		runner := jj.NewExecRunner("jj")
		ctx := context.Background()
		if res := runner.Run(ctx, jj.RunRequest{Dir: dir, UseDirOnly: true, Args: []string{"git", "init"}}); res.Err != nil {
			removeAllWritable(dir)
			baseReviewRepoTmpl.err = fmt.Errorf("jj git init: %w (%s)", res.Err, res.Stderr)
			return
		}
		baseReviewRepoTmpl.dir = dir
		baseReviewRepoTmpl.configTOML = "[user]\nname = \"Self User\"\nemail = \"self@example.com\"\n"
	})
	if baseReviewRepoTmpl.err != nil {
		t.Fatalf("build base review repo template: %v", baseReviewRepoTmpl.err)
	}
	copyTestDir(t, baseReviewRepoTmpl.dir, dst)
	assignIsolatedReviewRepoConfig(t, dst, baseReviewRepoTmpl.configTOML)
}
