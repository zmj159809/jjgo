package uiapp

import (
	"github.com/egoist/mygo/ui"
	"fmt"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConflictRealThreePaneAndTools_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	root := createRealTestRepo(t)
	c := jj.NewClient(root, jj.NewExecRunner("jj"))
	ctx := t.Context()
	run := func(args ...string) string {
		t.Helper()
		r := c.Runner.Run(ctx, jj.RunRequest{Dir: root, Args: args})
		if r.Err != nil {
			t.Fatalf("jj %v: %v %s", args, r.Err, r.Stderr)
		}
		return strings.TrimSpace(r.Stdout)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	run("config", "set", "--repo", "ui.editor", fmt.Sprintf(`[%q,"-test.run=^TestConflictExternalHelper$","--","jjgo-conflict-helper"]`, exe))
	run("config", "set", "--repo", "ui.merge-editor", "jjgo-test-tool")
	run("config", "set", "--repo", "merge-tools.jjgo-test-tool.program", exe)
	run("config", "set", "--repo", "merge-tools.jjgo-test-tool.merge-args", `["-test.run=^TestConflictExternalHelper$","--","jjgo-conflict-helper","$output"]`)
	paths := []string{"1 left & right.txt", "2-ours.txt", "3-theirs.txt", "4-editor.txt", "5-tool.txt"}
	put := func(s string) {
		t.Helper()
		for _, p := range paths {
			if err := os.WriteFile(filepath.Join(root, p), []byte("header\n"+s+"1\ncommon\n"+s+"2\nend\n"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	put("base")
	run("new", "-m", "left")
	put("left")
	left := run("log", "--no-graph", "-r", "@", "-T", "commit_id")
	run("new", "@-", "-m", "right")
	put("right")
	run("new", left, "@")
	target, err := c.ConflictHead(ctx)
	if err != nil {
		t.Fatal(err)
	}
	run("bookmark", "create", "merge-under-test")
	run("new", left)
	other, _ := c.ConflictHead(ctx)
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	a.OpenDirectory(root)
	waitUntil(t, tt, q, "project ready", func() bool { p := a.activeProject(); return p != nil && p.WorkingCopy != nil && !p.Loading })
	p := a.activeProject()
	s := &p.ConflictUI
	tt.Frame()
	row, ok := tt.Find("conflict")
	if !ok {
		t.Fatal("missing conflict badge in log")
	}
	col, ok := tt.Find("Change")
	if !ok {
		t.Fatal("missing change column in log")
	}
	tt.RightClickAt(ui.Point{X: col.X+5, Y: row.Y+row.H/2})
	if err := tt.ChooseMenuItem(a.tr.T("merge.open")); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "historical revision prompt", func() bool { return s.loaded && !s.busy })
	if h, _ := c.ConflictHead(ctx); h != other || s.doc != nil {
		t.Fatal("opening historical revision changed @ or exposed writable merge")
	}
	click := func(label string) {
		t.Helper()
		tt.Frame()
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v (%s)", label, err, s.err)
		}
	}
	click("Switch working copy and edit")
	waitDoc := func() {
		t.Helper()
		waitUntil(t, tt, q, "conflict document", func() bool { return !s.busy && (s.doc != nil || s.err != "") })
		if s.err != "" {
			t.Fatal(s.err)
		}
	}
	waitDoc()
	if len(s.doc.blocks) != 2 {
		t.Fatalf("blocks: %d", len(s.doc.blocks))
	}
	if _, err := s.doc.resultText(); err == nil {
		t.Fatal("allowed unfinished result")
	}
	if _, err := verifyConflictResolved(ctx, c, target, paths[0]); err == nil {
		t.Fatal("JJ verification accepted unresolved conflict")
	}
	click("Accept left")
	click("Next block")
	click("Accept right")
	b := s.doc.blocks[1].result.Buffer
	b.Edit(editor.Edit{Start: 0, End: b.Len(), Text: "manual\n"})
	click("Previous block")
	staleDraft := *s
	click("Save and verify")
	waitUntil(t, tt, q, "manual result verified", func() bool { return !s.busy && len(s.files) == 4 && s.doc != nil })
	check := func(path, want string) {
		t.Helper()
		b, e := os.ReadFile(filepath.Join(root, path))
		if e != nil || string(b) != want {
			t.Fatalf("%s: %q %v, want %q", path, b, e, want)
		}
	}
	check(paths[0], "header\nleft1\ncommon\nmanual\nend\n")
	click("Whole file: ours")
	waitUntil(t, tt, q, "ours verified", func() bool { return !s.busy && len(s.files) == 3 && s.doc != nil })
	check(paths[1], "header\nleft1\ncommon\nleft2\nend\n")
	click("Whole file: theirs")
	waitUntil(t, tt, q, "theirs verified", func() bool { return !s.busy && len(s.files) == 2 && s.doc != nil })
	click("External editor")
	waitUntil(t, tt, q, "editor verified", func() bool { return !s.busy && (len(s.files) == 1 && s.doc != nil || s.err != "") })
	if s.err != "" {
		t.Fatal(s.err)
	}
	check(paths[3], "external result\n")
	click("Merge tool")
	waitUntil(t, tt, q, "all verified", func() bool { return !s.busy && s.loaded && (len(s.files) == 0 || s.err != "") })
	if s.err != "" {
		t.Fatal(s.err)
	}
	check(paths[4], "external result\n")
	check(paths[2], "header\nright1\ncommon\nright2\nend\n")
	if got := run("log", "-r", "@", "--no-graph", "-T", "conflict"); got != "false" {
		t.Fatalf("remaining: %s", got)
	}
	// 另一个进程重写了同一路径；即使保留了草稿也不能覆盖它。
	if err := os.WriteFile(filepath.Join(root, paths[0]), []byte("later edit\n"), 0600); err != nil {
		t.Fatal(err)
	}
	*s = staleDraft
	a.finishConflictFile(p, "manual")
	waitUntil(t, tt, q, "stale save rejected", func() bool { return !s.busy && s.err != "" })
	check(paths[0], "later edit\n")
	if !s.doc.dirty() {
		t.Fatal("lost stale draft")
	}
}

// 仅由 JJ 带临时合并输出路径调用。
func TestConflictExternalHelper(t *testing.T) {
	if len(os.Args) < 4 || os.Args[len(os.Args)-3] != "--" || os.Args[len(os.Args)-2] != "jjgo-conflict-helper" {
		t.Skip("subprocess helper")
	}
	if err := os.WriteFile(os.Args[len(os.Args)-1], []byte("external result\n"), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestConflictDocumentRejectsAmbiguousForms(t *testing.T) {
	t.Parallel()
	good := "prefix\r\n<<<<<<< conflict 1 of 1\r\n+++++++ left\r\nleft\r\n------- base\r\nbase\r\n+++++++ right\r\nright\r\n>>>>>>> conflict 1 of 1 ends\r\nsuffix"
	for _, bad := range []string{strings.Replace(good, "of 1", "of 2", 1), strings.Replace(good, "+++++++ right", "+++++++ extra\nfoo\n+++++++ right", 1), strings.Replace(good, "------- base", "||||||| base", 1), good + "\x00", strings.Replace(good, "prefix", "<<<<<<< conflict", 1)} {
		if _, err := parseConflictDocument(bad); err == nil {
			t.Fatalf("accepted ambiguous input %q", bad)
		}
	}
	noEOLInput := strings.Replace(good, "left\r\n", "left (no terminating newline)\r\n", 1)
	nd, err := parseConflictDocument(noEOLInput)
	if err != nil {
		t.Fatalf("rejected no-terminating-newline header: %v", err)
	}
	nd.blocks[0].acceptSide(0)
	if got, _ := nd.resultText(); got != "prefix\r\nleftsuffix" {
		t.Fatalf("no-EOL resultText=%q, want %q", got, "prefix\r\nleftsuffix")
	}
	d, err := parseConflictDocument(good)
	if err != nil {
		t.Fatal(err)
	}
	d.blocks[0].accept(&d.blocks[0].right)
	if got, _ := d.resultText(); got != "prefix\r\nright\r\nsuffix" {
		t.Fatalf("lost endings: %q", got)
	}
}
