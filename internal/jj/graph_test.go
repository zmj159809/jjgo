package jj

import "testing"

func TestBuildGraphElidedLanesDoNotPassThrough(t *testing.T) {
	rows := BuildGraph([]Revision{
		{CommitID: "merge", Parents: []string{"missing-one", "missing-two"}},
		{CommitID: "unrelated"},
	})
	if len(rows[0].OutEdges) != 2 || rows[0].MaxCols != 2 || len(rows[1].PassLanes) != 0 || rows[1].MaxCols != 1 {
		t.Fatalf("elided lanes were not confined to their row: %+v", rows)
	}
}

func TestBuildGraphLinear(t *testing.T) {
	t.Parallel()
	revs := []Revision{
		{CommitID: "c3", Parents: []string{"c2"}, CurrentWorkingCopy: true},
		{CommitID: "c2", Parents: []string{"c1"}},
		{CommitID: "c1", Parents: nil, Root: true},
	}
	rows := BuildGraph(revs)
	if len(rows) != 3 {
		t.Fatalf("rows len = %d, want 3", len(rows))
	}
	for i, r := range rows {
		if r.Column != 0 {
			t.Errorf("row %d Column = %d, want 0", i, r.Column)
		}
		if r.MaxCols != 1 {
			t.Errorf("row %d MaxCols = %d, want 1", i, r.MaxCols)
		}
	}
	if rows[0].Style != NodeWorkingCopy || rows[2].Style != NodeRoot {
		t.Fatalf("unexpected styles: %v, %v", rows[0].Style, rows[2].Style)
	}
}

func TestBuildGraphBranchAndMerge(t *testing.T) {
	t.Parallel()
	revs := []Revision{
		{CommitID: "merge", Parents: []string{"left", "right"}},
		{CommitID: "right", Parents: []string{"base"}},
		{CommitID: "left", Parents: []string{"base"}},
		{CommitID: "base", Parents: nil, Root: true},
	}
	rows := BuildGraph(revs)
	if len(rows) != 4 {
		t.Fatalf("rows len = %d", len(rows))
	}
	if len(rows[0].OutEdges) != 2 {
		t.Fatalf("merge row should have 2 OutEdges, got %+v", rows[0].OutEdges)
	}
	if !rows[0].OutEdges[1].IsMerge || rows[0].OutEdges[1].ToCol == rows[0].Column {
		t.Fatalf("expected second parent edge to branch to a different lane: %+v", rows[0].OutEdges)
	}
	if len(rows[2].OutEdges) != 1 || rows[2].OutEdges[0].ToCol != rows[3].Column {
		t.Fatalf("expected left row to merge into base's lane %d, got %+v", rows[3].Column, rows[2].OutEdges)
	}
	if len(rows[3].InEdges) != 1 || rows[3].InEdges[0].ToCol != rows[3].Column {
		t.Fatalf("base row should inherit active parent lane, got %+v", rows[3].InEdges)
	}
}

func TestBuildGraphElidedParents(t *testing.T) {
	t.Parallel()
	revs := []Revision{
		{CommitID: "headA", Parents: []string{"missing1"}},
		{CommitID: "headB", Parents: []string{"missing2"}},
	}
	rows := BuildGraph(revs)
	if len(rows) != 2 {
		t.Fatalf("rows len = %d", len(rows))
	}
	if !rows[0].OutEdges[0].Elided || !rows[1].OutEdges[0].Elided {
		t.Fatalf("expected elided outgoing edges: %+v", rows)
	}
	if len(rows[1].PassLanes) != 0 {
		t.Fatalf("the omitted parent of headA passed through headB: %+v", rows[1])
	}
}
