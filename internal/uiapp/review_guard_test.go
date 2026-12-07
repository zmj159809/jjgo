package uiapp

import (
	"testing"

	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestRebaseAffectedRevset(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		mode     string
		destMode string
		target   string
		dest     string
		want     string
	}{
		{name: "revision", mode: "revision", destMode: "onto", target: "abc", dest: "main", want: "(abc)::"},
		{name: "source", mode: "source", destMode: "onto", target: "abc", dest: "main", want: "(abc)::"},
		{name: "branch", mode: "branch", destMode: "onto", target: "abc", dest: "main", want: "((abc) ~ ::(main))::"},
		{name: "branch without dest", mode: "branch", destMode: "onto", target: "abc", want: "(abc)::"},
		{name: "insert before", mode: "revision", destMode: "before", target: "abc", dest: "main", want: "(abc):: | (main)::"},
		{name: "insert after", mode: "revision", destMode: "after", target: "abc", dest: "main", want: "(abc):: | ((main):: ~ (main))"},
		{name: "branch insert before", mode: "branch", destMode: "before", target: "abc", dest: "main", want: "((abc) ~ ::(main)):: | (main)::"},
		{name: "before without dest", mode: "revision", destMode: "before", target: "abc", want: "(abc)::"},
		{name: "empty target", mode: "revision", destMode: "before", dest: "main", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := rebaseAffectedRevset(tc.mode, tc.destMode, tc.target, tc.dest); got != tc.want {
				t.Fatalf("rebaseAffectedRevset(%q, %q, %q, %q) = %q, want %q", tc.mode, tc.destMode, tc.target, tc.dest, got, tc.want)
			}
		})
	}
}

func TestSquashAffectedRevset(t *testing.T) {
	t.Parallel()
	parent := "parent-commit"
	p := &ProjectUIState{Revisions: []jj.Revision{{CommitID: "from-commit", Parents: []string{parent}}}}
	if got := squashAffectedRevset(p, "from-commit", ""); got != "(from-commit | parent-commit)" {
		t.Fatalf("squash into parent = %q", got)
	}
	if got := squashAffectedRevset(p, "from-commit", "into-commit"); got != "(from-commit | into-commit)" {
		t.Fatalf("squash with explicit into = %q", got)
	}
	if got := squashAffectedRevset(nil, "from-commit", ""); got != "from-commit" {
		t.Fatalf("squash without project state = %q", got)
	}
	if got := squashAffectedRevset(nil, "", ""); got != "" {
		t.Fatalf("empty squash = %q", got)
	}
}

func TestReviewFilterAndPresetRepeatClickToggle_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createRealTestRepo(t)
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	a.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := a.activeProject()
		return p != nil && !p.Loading
	})
	p := a.activeProject()

	// Left preset: click "Mine" to select, click "Mine" again to toggle back to default.
	if err := tt.Click(a.tr.T("log.preset.mine")); err != nil {
		t.Fatalf("click Mine: %v", err)
	}
	waitUntil(t, tt, q, "mine preset applied", func() bool {
		return !p.Loading && p.RevsetPreset == "mine"
	})
	if err := tt.Click(a.tr.T("log.preset.mine")); err != nil {
		t.Fatalf("click Mine again: %v", err)
	}
	waitUntil(t, tt, q, "mine preset toggled off", func() bool {
		return !p.Loading && p.RevsetPreset == "default" && p.RevsetQuery == ""
	})

	// Right review filter dropdown: verify no duplicate "All" or "Stale" items, select "Pending", then click again to clear.
	countText := func(target string) int {
		n := 0
		for _, txt := range tt.Texts() {
			if txt == target {
				n++
			}
		}
		return n
	}
	allCountBefore := countText(a.tr.T("log.preset.all"))
	if err := tt.Click(a.tr.T("review.filter_placeholder")); err != nil {
		t.Fatalf("open review filter menu: %v", err)
	}
	for _, item := range []string{
		a.tr.T("review.filter.others"),
		a.tr.T("review.filter.unreviewed"),
		a.tr.T("review.filter.pending"),
		a.tr.T("review.filter.confirmed"),
	} {
		if !tt.HasText(item) {
			t.Fatalf("expected review filter item %q in popover, texts=%q", item, tt.Texts())
		}
	}
	if tt.HasText("Stale") {
		t.Fatalf("unexpected Stale item in review filter menu, texts=%q", tt.Texts())
	}
	if got := countText(a.tr.T("log.preset.all")); got != allCountBefore {
		t.Fatalf("expected no duplicate All item in review filter menu: before=%d after=%d", allCountBefore, got)
	}
	if err := tt.Click(a.tr.T("review.filter.pending")); err != nil {
		t.Fatalf("choose Pending: %v", err)
	}
	if p.ReviewFilter != "pending" {
		t.Fatalf("ReviewFilter = %q, want pending", p.ReviewFilter)
	}

	if err := tt.Click(a.tr.T("review.filter_prefix") + ": " + a.tr.T("review.filter.pending")); err != nil {
		t.Fatalf("reopen active review filter menu: %v", err)
	}
	if err := tt.Click("✓ " + a.tr.T("review.filter.pending")); err != nil {
		t.Fatalf("toggle off Pending: %v (texts=%q)", err, tt.Texts())
	}
	if p.ReviewFilter != "" {
		t.Fatalf("ReviewFilter after repeat click = %q, want empty", p.ReviewFilter)
	}
}
