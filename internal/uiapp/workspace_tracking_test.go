package uiapp

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestWorkspaceTrackingMenu(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"git", "jj", "jj-standalone"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			binary := "jj"
			if kind == "git" {
				binary = "git"
			}
			if _, err := exec.LookPath(binary); err != nil {
				t.Skipf("%s not installed", binary)
			}
			root := t.TempDir()
			run := func(args ...string) {
				t.Helper()
				cmd := exec.CommandContext(t.Context(), binary, args...)
				cmd.Dir = root
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%s %v: %v: %s", kind, args, err, output)
				}
			}
			switch kind {
			case "jj":
				run("git", "init", "--colocate")
			case "jj-standalone":
				run("git", "init", "--no-colocate")
			case "git":
				run("init", "-q")
			}
			if err := os.Mkdir(filepath.Join(root, "bin [1]"), 0755); err != nil {
				t.Fatal(err)
			}
			files := []string{"bin [1]/app.txt", "local.txt", "keep.txt"}
			for _, name := range files {
				if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0644); err != nil {
					t.Fatal(err)
				}
			}
			if binary == "jj" {
				run("new", "-m", "working")
			} else {
				run("add", "-f", "--", ".")
			}
			app, queue := newTestModel(t, i18n.LocaleEn)
			project := newTestProject("", "tracking", root)
			ui.TakeTurn(t)
			tester := ui.NewTester(func() { app.renderWorkspaceFilesView(project) }, 1060, 620)
			defer tester.Close()
			defer assertCleanReactivity(t, tester)
			drain := func() {
				for {
					app.WaitIdle()
					if !queue.drain(tester) {
						break
					}
				}
				if problem := project.FileActions.problem; problem != "" {
					t.Fatal(problem)
				}
			}
			choose := func(name, action string) {
				t.Helper()
				if err := tester.RightClick(name); err != nil {
					t.Fatal(err)
				}
				if err := tester.ChooseMenuItem(action); err != nil {
					t.Fatal(err)
				}
				drain()
			}
			drain()
			choose("local.txt", "Add to .gitignore")
			if !tester.HasText(".gitignore") || !project.BrowserTreeData.tracking.Tracked("local.txt") {
				t.Fatal("adding a rule should show .gitignore without untracking the file")
			}
			choose("local.txt", "Add to .gitignore")
			choose("local.txt", "Untrack")
			if project.BrowserTreeData.statuses["local.txt"] != jj.WorkspaceIgnored {
				t.Fatal("untracked file did not switch to ignored")
			}
			if kind == "git" {
				choose("bin [1]", "Add to .gitignore")
			}
			choose("bin [1]", "Untrack")
			if project.BrowserTreeData.statuses["bin [1]"] != jj.WorkspaceIgnored || !project.BrowserTreeData.tracking.Tracked("keep.txt") {
				t.Fatalf("unexpected tree after untracking folder: %v", project.BrowserTreeData.statuses)
			}
			if rules, err := os.ReadFile(filepath.Join(root, ".gitignore")); err != nil || string(rules) != "/local.txt\n/bin \\[1\\]/\n" {
				t.Fatalf("unexpected ignore rules: %q, %v", rules, err)
			}
			for _, name := range files {
				if data, err := os.ReadFile(filepath.Join(root, name)); err != nil || string(data) != name {
					t.Fatalf("local file changed: %q, %v", name, err)
				}
			}
			app.requestWorkspaceFile(project, ".gitignore")
			drain()
			doc := project.FileDocuments[".gitignore"]
			doc.Editor.Insert("# draft\n")
			app.changeWorkspaceTracking(project, "keep.txt", false)
			if project.FileActions.problem == "" || !doc.Editor.Buffer.Modified() {
				t.Fatal("expected unsaved ignore edits to block the operation")
			}
		})
	}
}

func TestWorkspaceTreeTrackingRefresh(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git("init", "-q")
	if err := os.Mkdir(filepath.Join(root, "src"), 0755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{".gitignore": "*.log\n", "build.log": "", "src/draft 1.txt": "draft"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	git("add", "-f", "--", ".gitignore")
	app, queue := newTestModel(t, i18n.LocaleEn)
	project := newTestProject("", "tracking", root)
	ensureSet(&project.BrowserTreeOpen).Add("src")
	ui.TakeTurn(t)
	tester := ui.NewTester(func() { app.renderWorkspaceFilesView(project) }, 1060, 304)
	defer tester.Close()
	defer assertCleanReactivity(t, tester)
	drain := func() {
		app.WaitIdle()
		queue.drain(tester)
		app.WaitIdle()
		queue.drain(tester)
	}
	drain()
	if !tester.HasText("draft 1.txt") || !tester.HasText("Untracked") || !tester.HasText("Ignored") {
		t.Fatalf("missing tracking labels: %v", tester.Texts())
	}
	git("add", "-f", "--", "src/draft 1.txt")
	if err := tester.Click("Refresh Tree"); err != nil {
		t.Fatal(err)
	}
	drain()
	if !tester.HasText("draft 1.txt") || tester.HasText("Untracked") || !tester.HasText("Ignored") {
		t.Fatalf("refresh should clear only the untracked labels: %v", tester.Texts())
	}
	if err := tester.Click("build.log"); err != nil {
		t.Fatal(err)
	}
	drain()
	if project.FileActivePath != "build.log" {
		t.Fatal("could not open ignored file")
	}
}
