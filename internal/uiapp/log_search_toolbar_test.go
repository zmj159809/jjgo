package uiapp

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestGraphChangeIDParts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		short        string
		divergent    bool
		prefix, rest string
	}{
		{"klm", false, "klm", "nopqr"},
		{"klmnopqrs", true, "klmnopqrs", "/2"},
		{"", true, "", "klmnopqr/2"},
		{"zzz", false, "", "klmnopqr"},
	} {
		rev := jj.Revision{ChangeID: "klmnopqrst", ChangeIDShort: tc.short, Divergent: tc.divergent, ChangeOffset: 2}
		if prefix, rest := graphChangeIDParts(rev); prefix != tc.prefix || rest != tc.rest {
			t.Errorf("short %q, divergent %v: got (%q, %q), want (%q, %q)", tc.short, tc.divergent, prefix, rest, tc.prefix, tc.rest)
		}
	}
}

func TestLogSearchToolbar_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createRealTestRepo(t)
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	a.OpenDirectory(dir)
	waitUntil(t, tt, q, "log", func() bool { return a.activeProject() != nil && !a.activeProject().Loading })
	p := a.activeProject()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	focusSearch := func() {
		t.Helper()
		r, ok := tt.Find(".*")
		if !ok {
			t.Fatalf("missing search controls: %q", tt.Texts())
		}
		tt.ClickAt(ui.Point{X: r.X-35, Y: r.Y+r.H/2})
	}
	focusSearch()
	tt.Type("INITIAL")
	tt.Frame()
	if p.RevsetQuery != "" || p.LogSearchText != "INITIAL" {
		t.Fatalf("unexpected draft %q / applied %q", p.LogSearchText, p.RevsetQuery)
	}
	tt.Key(0, ui.KeyEnter)
	waitUntil(t, tt, q, "text search", func() bool {
		return !p.Loading && len(p.Revisions) == 1 && p.Revisions[0].Summary() == "feat: initial file"
	})
	click("Aa")
	waitUntil(t, tt, q, "case sensitive", func() bool { return p.LogSearchCase && !p.Loading && len(p.Revisions) == 0 })
	click(".*")
	if !p.LogSearchRegex {
		t.Fatal("regex not enabled")
	}
	click("All")
	waitUntil(t, tt, q, "all preset", func() bool { return !p.Loading && p.LogSearchText == "all()" && !p.LogSearchRegex })
	click(a.tr.T("log.preset.ancestors"))
	waitUntil(t, tt, q, "ancestors preset", func() bool {
		return !p.Loading && p.RevsetPreset == "ancestors" && p.RevsetQuery == "::@" && p.LogSearchText == "::@"
	})
	click("Clear")
	focusSearch()
	tt.Type("root()")
	tt.Frame()
	r, ok := tt.Find("Revset")
	if !ok {
		t.Fatal("missing Revset action")
	}
	tt.MoveTo(ui.Point{X: r.X+r.W/2, Y: r.Y+r.H/2})
	tt.Frame()
	if p.RevsetQuery != "" {
		t.Fatalf("hovering Revset button unexpectedly applied query %q", p.RevsetQuery)
	}
	click("Revset")
	waitUntil(t, tt, q, "click applies revset", func() bool { return !p.Loading && p.RevsetQuery == "root()" && len(p.Revisions) == 1 })
	gen := p.RefreshGen
	tt.MoveTo(ui.Point{X: r.X+r.W/2, Y: r.Y+r.H/2})
	tt.Frame()
	tt.Frame()
	if p.RefreshGen != gen {
		t.Fatal("repeated hover reran query")
	}
}
