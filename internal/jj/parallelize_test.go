package jj

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestParallelizeArgs(t *testing.T) {
	t.Parallel()
	idA := strings.Repeat("a", 40)
	idB := strings.Repeat("b", 40)
	cases := []struct {
		name    string
		ids     []string
		want    []string
		wantErr string
	}{
		{name: "empty", ids: nil, wantErr: "at least two commit ids are required"},
		{name: "single", ids: []string{idA}, wantErr: "at least two commit ids are required"},
		{name: "invalid", ids: []string{idA, "abc123"}, wantErr: "each commit id must be a full 40 or 64 character hex id"},
		{name: "duplicate", ids: []string{idA, idA}, wantErr: "commit ids must be distinct"},
		{
			name: "two valid",
			ids:  []string{" " + idA + " ", idB},
			want: []string{"parallelize", "exactly((commit_id(" + idA + ") | commit_id(" + idB + ")) & visible(), 2)"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParallelizeArgs(tc.ids)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("ParallelizeArgs(%v) error = %v, want %q", tc.ids, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParallelizeArgs(%v): %v", tc.ids, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ParallelizeArgs(%v) = %v, want %v", tc.ids, got, tc.want)
			}
		})
	}
}

func TestParallelizeMakesSiblings_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir, runner, client := initTestJJRepo(t)
	ctx := context.Background()
	run := func(args ...string) string {
		t.Helper()
		res := runner.Run(ctx, RunRequest{Dir: dir, Args: args})
		if res.Err != nil {
			t.Fatalf("%v: %v %s", args, res.Err, res.Stderr)
		}
		return strings.TrimSpace(res.Stdout)
	}
	rev := func(revset, template string) string {
		t.Helper()
		return strings.TrimSpace(run("log", "-r", revset, "--no-graph", "-T", template))
	}

	run("describe", "-m", "base", "-r", "@")
	baseID := rev("@", "commit_id")
	run("new", "-m", "one")
	firstID, firstChange := rev("@", "commit_id"), rev("@", "change_id")
	run("new", "-m", "two")
	secondID, secondChange := rev("@", "commit_id"), rev("@", "change_id")
	if got := rev("change_id("+firstChange+") & ::change_id("+secondChange+")", "commit_id"); got != firstID {
		t.Fatalf("setup: expected %s to be an ancestor of %s, got %q", firstID, secondID, got)
	}

	if err := client.Parallelize(ctx, []string{firstID, secondID}); err != nil {
		t.Fatalf("Parallelize: %v", err)
	}

	parents := func(changeID string) string {
		t.Helper()
		return rev("change_id("+changeID+")", `parents.map(|p| p.commit_id()).join(" ")`)
	}
	if got := parents(firstChange); got != baseID {
		t.Fatalf("first parents = %q, want %q", got, baseID)
	}
	if got := parents(secondChange); got != baseID {
		t.Fatalf("second parents = %q, want %q", got, baseID)
	}
	if got := rev("change_id("+firstChange+") & ::change_id("+secondChange+")", "commit_id"); got != "" {
		t.Fatalf("first is still an ancestor of second: %q", got)
	}
}
