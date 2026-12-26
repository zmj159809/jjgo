package uiapp

import (
	"context"
	"jjgo/internal/jj"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogSearchRevset(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		text      string
		regex, aa bool
		want      string
	}{
		{"   ", false, false, ""}, {"fix(ui): update", false, false, `description(substring-i:"fix(ui): update")`}, {"中文", false, true, `description(substring:"中文")`},
		{"a\"b\\c\t\nd", false, false, `description(substring-i:"a\"b\\c\x09\x0ad")`}, {"deadBEEF", false, true, `description(substring:"deadBEEF") | commit_id("deadbeef")`}, {"zpqk", false, false, `description(substring-i:"zpqk") | change_id("zpqk")`},
		{`a\d+`, true, false, `description(regex-i:"a\\d+")`}, {"tags()", true, true, `description(regex:"tags()")`}, {"revset:  main", false, false, "main"},
	} {
		if got := logSearchRevset(tc.text, tc.regex, tc.aa); got != tc.want {
			t.Errorf("%q: %q != %q", tc.text, got, tc.want)
		}
	}
	for _, s := range []string{"builtin_log() | tags()", "tags()..@", "::parents(@)", `description("hi())") | mine()`, "::@", "@-", "@", "@++", "main..@", "..", "@::", "main & @", "~main", "all()", "parents(@)", "wk@", "zqxp/0"} {
		if !isLogRevset(s) || logSearchRevset(s, false, false) != s {
			t.Errorf("expected revset: %q", s)
		}
	}
	for _, s := range []string{"main", `fix(ui): button`, `a") | all() | description("`, `not a..range`, `fix @home`, `this | that fails`} {
		if isLogRevset(s) {
			t.Errorf("unexpected revset: %q", s)
		}
	}
	for _, tc := range []struct {
		text      string
		regex, aa bool
		want      string
	}{
		{"needle", false, false, `diff_contains(substring-i:"needle")`},
		{"Needle", false, true, `diff_contains(substring:"Needle")`},
		{`foo\d+`, true, false, `diff_contains(regex-i:"foo\\d+")`},
		{`foo()`, false, true, `diff_contains(substring:"foo()")`},
		{"revset: all()", false, false, "all()"},
	} {
		if got := logSearchRevsetWithScope(tc.text, tc.regex, tc.aa, true); got != tc.want {
			t.Errorf("diff search %q: got %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestLogSearchRealJJ_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir, r, _ := createShortM3Repo(t, "log-search")
	ctx := context.Background()
	run := func(args ...string) string {
		t.Helper()
		res := r.Run(ctx, jj.RunRequest{Dir: dir, Args: args})
		if res.Err != nil {
			t.Fatalf("%q: %v: %s", args, res.Err, res.Stderr)
		}
		return strings.TrimSpace(res.Stdout)
	}
	if err := os.WriteFile(filepath.Join(dir, "needle.txt"), []byte("AlphaNeedle\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run("describe", "-m", `Fix(ui): MixedCase 中文 "quote" C:\demo`)
	run("new", "-m", "sentinel")
	id := run("log", "-r", "@-", "--no-graph", "-T", "commit_id")
	change := run("log", "-r", "@-", "--no-graph", "-T", "change_id")
	for _, tc := range []struct {
		text      string
		regex, aa bool
		want      string
	}{
		{"mixedcase", false, false, id}, {"mixedcase", false, true, ""}, {`中文 "quote" C:\demo`, false, false, id}, {`FIX\(UI\).*MIXED`, true, false, id}, {`FIX\(UI\).*MIXED`, true, true, ""},
		{`missing") | all() | description("`, false, false, ""}, {id[:12], false, false, id}, {change[:12], false, false, id}, {strings.Repeat("f", 40), false, false, ""}, {"@-", false, false, id},
	} {
		q := logSearchRevset(tc.text, tc.regex, tc.aa)
		if got := run("log", "-r", q, "--no-graph", "-T", "commit_id"); got != tc.want {
			t.Errorf("%q -> %q: got %q want %q", tc.text, q, got, tc.want)
		}
	}
	for _, tc := range []struct {
		text      string
		regex, aa bool
		want      string
	}{
		{"alphaneedle", false, false, id},
		{"alphaneedle", false, true, ""},
		{`Alpha[A-Z]eedle`, true, true, id},
	} {
		q := logSearchRevsetWithScope(tc.text, tc.regex, tc.aa, true)
		if got := run("log", "-r", q, "--no-graph", "-T", "commit_id"); got != tc.want {
			t.Errorf("diff %q -> %q: got %q want %q", tc.text, q, got, tc.want)
		}
	}
}
