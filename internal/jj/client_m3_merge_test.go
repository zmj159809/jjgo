package jj

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestMergeParentsArgs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		parents []string
		desc    string
		want    []string
	}{
		{
			name:    "two parents",
			parents: []string{"main", "feat/a"},
			want:    []string{"new", "--", "main", "feat/a"},
		},
		{
			name:    "three parents with description",
			parents: []string{"main", "feat/a", "feat/b"},
			desc:    "  merge all  ",
			want:    []string{"new", "-m", "merge all", "--", "main", "feat/a", "feat/b"},
		},
		{
			name:    "skips blank entries and trims",
			parents: []string{" a ", "", "   ", "b", " c"},
			want:    []string{"new", "--", "a", "b", "c"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := MergeParentsArgs(tc.parents, tc.desc)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("MergeParentsArgs(%v, %q) = %v, want %v", tc.parents, tc.desc, got, tc.want)
			}
		})
	}
}

func TestMergeParentsValidationAndThreeWayWithRealJJ_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir, _, client := initShortTestJJRepo(t)
	ctx := context.Background()

	if err := client.MergeParents(ctx, []string{"only-one"}, ""); err == nil {
		t.Fatal("expected error for fewer than 2 parents")
	}

	op0, _ := client.CurrentOpID(ctx, false)
	revs0, _ := client.Log(ctx, op0, "@-", 1)
	if len(revs0) == 0 {
		t.Fatal("missing @-")
	}
	baseCommit := revs0[0].CommitID

	mkBranch := func(file, msg string) string {
		if err := client.New(ctx, baseCommit); err != nil {
			t.Fatalf("New: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte(file+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := client.Describe(ctx, "@", msg); err != nil {
			t.Fatalf("Describe: %v", err)
		}
		op, _ := client.CurrentOpID(ctx, false)
		revs, _ := client.Log(ctx, op, "@", 1)
		return revs[0].CommitID
	}

	c1 := mkBranch("b1.txt", "branch 1")
	c2 := mkBranch("b2.txt", "branch 2")
	c3 := mkBranch("b3.txt", "branch 3")

	if err := client.MergeParents(ctx, []string{c1, c2, c3}, "octopus merge"); err != nil {
		t.Fatalf("MergeParents: %v", err)
	}
	opEnd, _ := client.CurrentOpID(ctx, false)
	merged, _ := client.Log(ctx, opEnd, "@", 1)
	if len(merged) != 1 || len(merged[0].Parents) != 3 {
		t.Fatalf("expected 3-parent merge commit, got %+v", merged)
	}
}
