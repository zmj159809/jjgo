package uiapp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"jjgo/internal/jj"
	"jjgo/internal/uiapp/query"
)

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
		q := query.LogSearchRevsetWithScope(tc.text, tc.regex, tc.aa, false)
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
		q := query.LogSearchRevsetWithScope(tc.text, tc.regex, tc.aa, true)
		if got := run("log", "-r", q, "--no-graph", "-T", "commit_id"); got != tc.want {
			t.Errorf("diff %q -> %q: got %q want %q", tc.text, q, got, tc.want)
		}
	}
}
