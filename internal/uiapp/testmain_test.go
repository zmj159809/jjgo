package uiapp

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

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/jj"
	"jjgo/internal/workspace"
)

// revealSettingsRow 在设置页正文滚动容器内滚动，直到目标文本有可见区域。
// 设置对话框高度固定，不同平台字体度量不同，目标行可能落在滚动视口之外。
func revealSettingsRow(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	for i := 0; i < 10; i++ {
		if r, ok := tt.Find(label); ok && r.W > 0 && r.H > 0 && r.Y >= 60 && r.Y+r.H <= 600 {
			return
		}
		tt.Scroll(ui.Point{X: 600, Y: 400}, 0, 200)
		tt.Frame()
	}
	t.Fatalf("settings row %q never became visible", label)
}

// markSlowTest 标记耗时的真实 jj/git 集成测试，使 `go test -short`
// 跳过它们，并可由 `make test-slow` 单独运行带 `_Slow` 标记的测试。
func markSlowTest(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("slow integration test (run without -short or via `make test-slow`)")
	}
}

type noopTestRunner struct{}

func (noopTestRunner) Run(_ context.Context, _ jj.RunRequest) jj.RunResult { return jj.RunResult{} }

func newTestProject(id, name, path string) *ProjectUIState {
	return newProjectUIState(&workspace.Project{
		ID:     id,
		Name:   name,
		Path:   path,
		Client: jj.NewClient(path, noopTestRunner{}),
	}, nil, editor.DiffSplit, ViewLog, "default")
}

func attachTestProject(app *App, id, name, path string, revs []jj.Revision) *ProjectUIState {
	p := newTestProject(id, name, path)
	p.Revisions = revs
	p.GraphRows = jj.BuildGraph(revs)
	if len(revs) > 0 {
		for i := range revs {
			if revs[i].CurrentWorkingCopy {
				cp := revs[i]
				p.WorkingCopy = &cp
				break
			}
		}
		p.SelectedRow = 0
		p.SelectedCommitID = revs[0].CommitID
		p.SelectedChangeID = revs[0].ChangeID
	}
	p.syncLogSignals()
	app.projects[p.ID] = p
	app.setProjectOrder(append(app.projectOrder, p.ID))
	app.setActiveProjectID(p.ID)
	return p
}

type fixtureRepoTemplate struct {
	once       sync.Once
	dir        string
	configTOML string
	err        error
}

var (
	realRepoTmpl    fixtureRepoTemplate
	namedRepoTmpl   fixtureRepoTemplate
	shortM3RepoTmpl fixtureRepoTemplate
	repoConfigSeq   atomic.Uint64
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == jj.PartialEditorFlag {
		if err := jj.RunPartialEditor(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(runTestMain(m))
}

func runTestMain(m *testing.M) int {
	base, err := os.MkdirTemp("", "jjgo-uiapp-testmain-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create uiapp testmain dir: %v\n", err)
		return 1
	}
	defer removeAllWritable(base)
	defer func() {
		for _, tmpl := range []*fixtureRepoTemplate{&realRepoTmpl, &namedRepoTmpl, &shortM3RepoTmpl} {
			if tmpl.dir != "" {
				removeAllWritable(tmpl.dir)
			}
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

func assignIsolatedRepoConfig(t *testing.T, repoDir, configTOML string) {
	t.Helper()
	newID := fmt.Sprintf("b%019x", repoConfigSeq.Add(1))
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

func initRepoTemplate(prefix string, userName, userEmail string, populate func(dir string, runner *jj.ExecRunner, client *jj.Client) error) (string, string, error) {
	dir, err := os.MkdirTemp("", prefix)
	if err != nil {
		return "", "", err
	}
	runner := jj.NewExecRunner("jj")
	ctx := context.Background()
	if res := runner.Run(ctx, jj.RunRequest{Dir: dir, UseDirOnly: true, Args: []string{"git", "init"}}); res.Err != nil {
		removeAllWritable(dir)
		return "", "", fmt.Errorf("jj git init: %w (%s)", res.Err, res.Stderr)
	}
	for _, kv := range [][2]string{
		{"user.name", userName},
		{"user.email", userEmail},
	} {
		if res := runner.Run(ctx, jj.RunRequest{Dir: dir, Args: []string{"config", "set", "--repo", kv[0], kv[1]}}); res.Err != nil {
			removeAllWritable(dir)
			return "", "", fmt.Errorf("config set %s: %w (%s)", kv[0], res.Err, res.Stderr)
		}
	}
	client := jj.NewClient(dir, runner)
	if populate != nil {
		if err := populate(dir, runner, client); err != nil {
			removeAllWritable(dir)
			return "", "", err
		}
	}
	configTOML := fmt.Sprintf("[user]\nname = %q\nemail = %q\n", userName, userEmail)
	return dir, configTOML, nil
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

func cachedRealTestRepo(t *testing.T) string {
	t.Helper()
	realRepoTmpl.once.Do(func() {
		realRepoTmpl.dir, realRepoTmpl.configTOML, realRepoTmpl.err = initRepoTemplate("jjgo-uiapp-real-tmpl-", "UI Tester", "tester@example.com", func(dir string, _ *jj.ExecRunner, client *jj.Client) error {
			ctx := context.Background()
			target := filepath.Join(dir, "hello.txt")
			if err := os.WriteFile(target, []byte("line1\nline2\n"), 0o644); err != nil {
				return err
			}
			if err := client.Commit(ctx, "feat: initial file"); err != nil {
				return fmt.Errorf("Commit: %w", err)
			}
			if err := os.WriteFile(target, []byte("line1\nline2 modified\n"), 0o644); err != nil {
				return err
			}
			if err := client.Describe(ctx, "@", "wip: edit hello"); err != nil {
				return fmt.Errorf("Describe: %w", err)
			}
			return nil
		})
	})
	if realRepoTmpl.err != nil {
		t.Fatalf("build real test repo template: %v", realRepoTmpl.err)
	}
	dst := shortTempDir(t, "jjgo-r-")
	copyTestDir(t, realRepoTmpl.dir, dst)
	assignIsolatedRepoConfig(t, dst, realRepoTmpl.configTOML)
	return dst
}

func cachedNamedBaseRepo(t *testing.T, dst string) {
	t.Helper()
	namedRepoTmpl.once.Do(func() {
		namedRepoTmpl.dir, namedRepoTmpl.configTOML, namedRepoTmpl.err = initRepoTemplate("jjgo-uiapp-named-tmpl-", "M2 Tester", "m2@example.com", func(dir string, _ *jj.ExecRunner, _ *jj.Client) error {
			if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a1\n"), 0o644); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("b1\n"), 0o644); err != nil {
				return err
			}
			return nil
		})
	})
	if namedRepoTmpl.err != nil {
		t.Fatalf("build named test repo template: %v", namedRepoTmpl.err)
	}
	copyTestDir(t, namedRepoTmpl.dir, dst)
	assignIsolatedRepoConfig(t, dst, namedRepoTmpl.configTOML)
}

func cachedShortM3BaseRepo(t *testing.T, dst string) {
	t.Helper()
	shortM3RepoTmpl.once.Do(func() {
		shortM3RepoTmpl.dir, shortM3RepoTmpl.configTOML, shortM3RepoTmpl.err = initRepoTemplate("jjgo-uiapp-m3-tmpl-", "Self Tester", "self@example.com", nil)
	})
	if shortM3RepoTmpl.err != nil {
		t.Fatalf("build m3 test repo template: %v", shortM3RepoTmpl.err)
	}
	copyTestDir(t, shortM3RepoTmpl.dir, dst)
	assignIsolatedRepoConfig(t, dst, shortM3RepoTmpl.configTOML)
}
