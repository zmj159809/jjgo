package query

import "testing"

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
		if !IsLogRevset(s) || logSearchRevset(s, false, false) != s {
			t.Errorf("expected revset: %q", s)
		}
	}
	for _, s := range []string{"main", `fix(ui): button`, `a") | all() | description("`, `not a..range`, `fix @home`, `this | that fails`} {
		if IsLogRevset(s) {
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
		if got := LogSearchRevsetWithScope(tc.text, tc.regex, tc.aa, true); got != tc.want {
			t.Errorf("diff search %q: got %q, want %q", tc.text, got, tc.want)
		}
	}
}
