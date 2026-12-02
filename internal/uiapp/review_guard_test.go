package uiapp

import (
	"testing"

	"jjgo/internal/jj"
)

func TestRebaseAffectedRevset(t *testing.T) {
	cases := []struct {
		name   string
		mode   string
		target string
		dest   string
		want   string
	}{
		{name: "revision", mode: "revision", target: "abc", dest: "main", want: "(abc)::"},
		{name: "source", mode: "source", target: "abc", dest: "main", want: "(abc)::"},
		{name: "branch", mode: "branch", target: "abc", dest: "main", want: "((abc) ~ ::(main))::"},
		{name: "branch without dest", mode: "branch", target: "abc", want: "(abc)::"},
		{name: "empty target", mode: "revision", dest: "main", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := rebaseAffectedRevset(tc.mode, tc.target, tc.dest); got != tc.want {
				t.Fatalf("rebaseAffectedRevset(%q, %q, %q) = %q, want %q", tc.mode, tc.target, tc.dest, got, tc.want)
			}
		})
	}
}

func TestSquashAffectedRevset(t *testing.T) {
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
