package jj

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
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
	os.Exit(runJJTestMain(m))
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
	cfgRoot, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("os.UserConfigDir: %v", err)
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
