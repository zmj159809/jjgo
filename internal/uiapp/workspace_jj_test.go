package uiapp

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestWorkspaceEditorSaveVisibleInJJDiff_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	root := createRealTestRepo(t)
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	a.OpenDirectory(root)
	waitUntil(t, tt, q, "working copy loaded", func() bool { p := a.activeProject(); return p != nil && p.WorkingCopy != nil && !p.Loading })
	if tt.HasText("Bookmark: none") {
		t.Fatal("right-side bookmark quick switch should be removed")
	}
	if err := tt.Click("Files"); err != nil {
		t.Fatal(err)
	}
	p := a.activeProject()
	waitUntil(t, tt, q, "file tree ready", func() bool { return p.ActiveView == ViewFiles && tt.HasText("hello.txt") })
	if err := tt.Click("hello.txt"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "hello.txt opened", func() bool { return p.FileDocuments["hello.txt"] != nil })
	d := p.FileDocuments["hello.txt"]
	d.Editor.Buffer.Edit(editor.Edit{Start: 0, End: d.Editor.Buffer.Len(), Text: "written in jjgo\n"})
	tt.Frame()
	if err := tt.Click("Log"); err != nil {
		t.Fatal(err)
	}
	if p.ActiveView != ViewLog || !d.Editor.Buffer.Modified() {
		t.Fatal("switching to Log must preserve the editor draft")
	}
	if err := tt.Click("Files"); err != nil {
		t.Fatal(err)
	}
	if p.FileDocuments["hello.txt"] != d || !d.Editor.Buffer.Modified() {
		t.Fatal("switching back must restore the same draft")
	}
	if err := tt.Click("Save File"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "file saved and refreshed", func() bool { return !d.Editor.Buffer.Modified() && !p.Loading })
	r := jj.NewExecRunner("jj").Run(t.Context(), jj.RunRequest{Dir: root, Args: []string{"diff", "--git", "-r", "@", "hello.txt"}})
	if r.Err != nil || !strings.Contains(r.Stdout, "+written in jjgo") {
		t.Fatalf("saved edit not visible in JJ: %v\n%s\n%s", r.Err, r.Stdout, r.Stderr)
	}
}

func TestBookmarkAncestors_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	root := createRealTestRepo(t)
	runner := jj.NewExecRunner("jj")
	run := func(args ...string) {
		t.Helper()
		if r := runner.Run(t.Context(), jj.RunRequest{Dir: root, Args: args}); r.Err != nil {
			t.Fatalf("jj %v: %v (%s)", args, r.Err, r.Stderr)
		}
	}
	run("new", "root()", "-m", "First route")
	run("bookmark", "create", "route-a", "-r", "@")
	run("new", "root()", "-m", "Second route")
	run("bookmark", "create", "route-b", "-r", "@")
	run("new", "root()", "-m", "Other route")
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	a.cfg.LogLimit = 1
	a.OpenDirectory(root)
	waitUntil(t, tt, q, "initial graph", func() bool { p := a.activeProject(); return p != nil && !p.Loading && len(p.Bookmarks) >= 2 })
	p := a.activeProject()
	for _, want := range []string{"Workspaces (1)", "Bookmarks (2)", "Tags (0)"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in the Log references panel, texts=%q", want, tt.Texts())
		}
	}
	p.RevsetQuery = `description(substring:"Other route")`
	p.LogSearchText = "unsubmitted draft"
	expect := func(click string, n int, first, second, hasRoot bool) {
		t.Helper()
		if err := tt.Click(click); err != nil {
			t.Fatal(err)
		}
		waitUntil(t, tt, q, "bookmark graph refresh", func() bool { return !p.Loading && len(p.TrackedGraphBookmarks) == n })
		var a, b, root bool
		for _, r := range p.Revisions {
			a = a || r.Summary() == "First route"
			b = b || r.Summary() == "Second route"
			root = root || r.Root
			if n != 0 && r.Summary() == "Other route" {
				t.Fatal("unselected branch leaked into filtered graph")
			}
		}
		if a != first || b != second || root != hasRoot || p.LogSearchText != "unsubmitted draft" {
			t.Fatalf("routes A=%v B=%v root=%v, draft=%q", a, b, root, p.LogSearchText)
		}
	}
	expect("route-a", 1, true, false, true)
	expect("route-b", 2, true, true, true)
	expect("route-a", 1, false, true, true)
	expect("route-b", 0, false, false, false)
	if len(p.Revisions) != 1 || p.Revisions[0].Summary() != "Other route" {
		t.Fatal("clearing the last bookmark must restore the applied search")
	}
	selected := p.Revisions[0]
	a.runner.ClearLogs()
	if err := tt.Click("New"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "created new change", func() bool { return !p.Loading && len(a.runner.Logs()) != 0 })
	entries := a.runner.Logs()
	if len(p.Revisions) != 1 || p.Revisions[0].ChangeID != selected.ChangeID || p.WorkingCopy == nil || len(p.WorkingCopy.Parents) != 1 || p.WorkingCopy.Parents[0] != selected.CommitID {
		t.Fatal("new change did not use the selected parent")
	}
	if len(entries) != 1 || entries[0].ExitCode != 0 || !strings.Contains(entries[0].Command, "change_id("+p.Revisions[0].ChangeIDShort+")") || entries[0].TargetChanges != "" {
		t.Fatalf("expected the exact Change ID selector in the New command: %+v", entries)
	}
}

type recordingRunner struct {
	base jj.Runner
	mu   sync.Mutex
	reqs []jj.RunRequest
}

func (r *recordingRunner) Run(ctx context.Context, req jj.RunRequest) jj.RunResult {
	r.mu.Lock()
	r.reqs = append(r.reqs, req)
	r.mu.Unlock()
	return r.base.Run(ctx, req)
}

func (r *recordingRunner) snapshot() []jj.RunRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.reqs)
}

func TestBookmarkToggleUsesLogOnlyRefresh_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	root := createRealTestRepo(t)
	runner := jj.NewExecRunner("jj")
	if r := runner.Run(t.Context(), jj.RunRequest{Dir: root, Args: []string{"bookmark", "create", "fast-bm", "-r", "@-"}}); r.Err != nil {
		t.Fatalf("bookmark create: %v (%s)", r.Err, r.Stderr)
	}

	a, tt, q := newTestApp(t, i18n.LocaleEn)
	a.OpenDirectory(root)
	waitUntil(t, tt, q, "repo and bookmarks loaded", func() bool {
		p := a.activeProject()
		return p != nil && !p.Loading && !p.DiffLoading && len(p.localBookmarks()) == 1
	})
	p := a.activeProject()

	rec := &recordingRunner{base: p.Project.Client.Runner}
	p.Project.Client.Runner = rec

	if err := tt.Click("fast-bm"); err != nil {
		t.Fatalf("click fast-bm: %v", err)
	}
	waitUntil(t, tt, q, "bookmark graph refreshed", func() bool {
		return !p.Loading && len(p.TrackedGraphBookmarks) == 1
	})

	reqs := rec.snapshot()
	if len(reqs) == 0 {
		t.Fatal("expected at least one jj call on bookmark toggle")
	}
	for _, req := range reqs {
		if len(req.Args) == 0 {
			continue
		}
		switch req.Args[0] {
		case "log":
			for _, arg := range req.Args {
				if strings.Contains(arg, "self.diff().git()") {
					t.Fatalf("unexpected diff fingerprint calculation in bookmark toggle log query: %v", req.Args)
				}
			}
		case "diff":
			// Only acceptable if selection changed to a different commit; metadata queries must never run.
		default:
			t.Fatalf("unexpected non-log jj command during bookmark toggle: %v", req.Args)
		}
	}
}
