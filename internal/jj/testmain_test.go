package jj

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type jjFixtureTemplate struct {
	once       sync.Once
	dir        string
	configTOML string
	err        error
}

var (
	baseJJRepoTmpl jjFixtureTemplate
	jjRepoCfgSeq   atomic.Uint64
)

func TestMain(m *testing.M) {
	if code, handled := maybeRunTestHelper(os.Args[1:]); handled {
		os.Exit(code)
	}
	os.Exit(runJJTestMain(m))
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

func maybeRunTestHelper(args []string) (int, bool) {
	if len(args) > 0 && args[0] == PartialEditorFlag {
		if err := RunPartialEditor(args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1, true
		}
		return 0, true
	}
	for i, arg := range args {
		switch arg {
		case "__jjgo_test_helper_sleep_child__":
			time.Sleep(60 * time.Second)
			return 0, true
		case "__jjgo_test_helper_sleep_tree__":
			if i+1 >= len(args) {
				return 2, true
			}
			pidFile := args[i+1]
			exe, err := os.Executable()
			if err != nil {
				return 3, true
			}
			child := exec.Command(exe, "__jjgo_test_helper_sleep_child__")
			child.Stdout = os.Stdout
			child.Stderr = os.Stderr
			if err := child.Start(); err != nil {
				return 4, true
			}
			tmp := pidFile + ".tmp"
			if err := os.WriteFile(tmp, []byte(strconv.Itoa(child.Process.Pid)), 0o644); err != nil {
				_ = child.Process.Kill()
				return 5, true
			}
			if err := os.Rename(tmp, pidFile); err != nil {
				_ = child.Process.Kill()
				return 6, true
			}
			_, _ = fmt.Fprintln(os.Stdout, "READY")
			time.Sleep(60 * time.Second)
			_ = child.Wait()
			return 0, true
		case "__jjgo_test_helper_emit_stdout__":
			if i+1 >= len(args) {
				return 2, true
			}
			total, err := strconv.Atoi(args[i+1])
			if err != nil || total < 0 {
				return 3, true
			}
			chunk := bytes.Repeat([]byte("x"), 32*1024)
			for rem := total; rem > 0; {
				n := min(rem, len(chunk))
				if _, werr := os.Stdout.Write(chunk[:n]); werr != nil {
					return 4, true
				}
				rem -= n
			}
			return 0, true
		}
	}
	return 0, false
}

func runJJTestMain(m *testing.M) int {
	base, err := os.MkdirTemp("", "jjgo-jj-testmain-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create jj testmain dir: %v\n", err)
		return 1
	}
	defer removeAllWritable(base)
	defer func() {
		if baseJJRepoTmpl.dir != "" {
			removeAllWritable(baseJJRepoTmpl.dir)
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

func assignIsolatedJJRepoConfig(t *testing.T, repoDir, configTOML string) {
	t.Helper()
	newID := fmt.Sprintf("a%019x", jjRepoCfgSeq.Add(1))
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

func cachedJJBaseRepo(t *testing.T, dst string) {
	t.Helper()
	baseJJRepoTmpl.once.Do(func() {
		dir, err := os.MkdirTemp("", "jjgo-jj-base-tmpl-")
		if err != nil {
			baseJJRepoTmpl.err = err
			return
		}
		runner := NewExecRunner("jj")
		ctx := context.Background()
		if res := runner.Run(ctx, RunRequest{Dir: dir, UseDirOnly: true, Args: []string{"git", "init"}}); res.Err != nil {
			removeAllWritable(dir)
			baseJJRepoTmpl.err = fmt.Errorf("jj git init: %w (%s)", res.Err, res.Stderr)
			return
		}
		baseJJRepoTmpl.dir = dir
		baseJJRepoTmpl.configTOML = "[user]\nname = \"Test User\"\nemail = \"test@example.com\"\n"
	})
	if baseJJRepoTmpl.err != nil {
		t.Fatalf("build base jj repo template: %v", baseJJRepoTmpl.err)
	}
	copyTestDir(t, baseJJRepoTmpl.dir, dst)
	assignIsolatedJJRepoConfig(t, dst, baseJJRepoTmpl.configTOML)
}
