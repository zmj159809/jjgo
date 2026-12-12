package uiapp

import (
	"strings"
	"testing"

	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestSimplifyParentsFromLog_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir, runner, _ := createShortM3Repo(t, "simplify")
	run := func(args ...string) string {
		t.Helper()
		res := runner.Run(t.Context(), jj.RunRequest{Dir: dir, Args: args})
		if res.Err != nil {
			t.Fatalf("%v: %v %s", args, res.Err, res.Stderr)
		}
		return strings.TrimSpace(res.Stdout)
	}
	run("new", "-m", "direct parent")
	parent := run("log", "-r", "@", "--no-graph", "-T", "commit_id")
	run("new", "@", "@-", "-m", "redundant merge")
	change := run("log", "-r", "@", "--no-graph", "-T", "change_id")
	run("new", "-m", "unrelated working copy")

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "merge loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && tt.HasText("redundant merge")
	})
	if err := tt.RightClick("redundant merge"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Rewrite Change", "Simplify Parents"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "redundant edge removed", func() bool {
		p := app.activeProject()
		for _, r := range p.Revisions {
			if r.ChangeID == change {
				return !p.Loading && len(r.Parents) == 1 && r.Parents[0] == parent
			}
		}
		return false
	})
}
