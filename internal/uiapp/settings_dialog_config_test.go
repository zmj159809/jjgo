package uiapp

import (
	"testing"

	"jjgo/internal/jj"
)

func TestJJConfigRowsAndFilters(t *testing.T) {
	t.Parallel()

	snapshot := jj.JJConfigSnapshot{
		UserName: "JJ User",
		Notes: map[string]string{
			`revset-aliases."mine()"`: "Review scope",
			"aliases.mine":            "Shortcut",
		},
		Entries: []jj.JJConfigEntry{
			{Name: "user.name", Value: `"JJ User"`, Source: "repo"},
			{Name: `revset-aliases."mine()"`, Value: `"mine()"`, Source: "repo"},
			{Name: "aliases.mine", Value: `["log"]`, Source: "user"},
			{Name: "ui.log-page-size", Value: "100", Source: "default"},
		},
	}
	rows := jjConfigRowsFromSnapshot(snapshot)
	if len(rows) != 3 {
		t.Fatalf("row count = %d, want 3", len(rows))
	}
	if rows[0].Name != `revset-aliases."mine()"` || rows[0].Note != "Review scope" {
		t.Fatalf("unexpected revset row: %+v", rows[0])
	}

	revsets := filteredJJConfigRows(rows, jjConfigFilterRevsets, "")
	if len(revsets) != 1 || rows[revsets[0]].Name != `revset-aliases."mine()"` {
		t.Fatalf("revset filter = %v", revsets)
	}
	aliases := filteredJJConfigRows(rows, jjConfigFilterAliases, "")
	if len(aliases) != 1 || rows[aliases[0]].Name != "aliases.mine" {
		t.Fatalf("alias filter = %v", aliases)
	}
	if got := filteredJJConfigRows(rows, jjConfigFilterAll, "Shortcut"); len(got) != 1 || rows[got[0]].Name != "aliases.mine" {
		t.Fatalf("search filter = %v", got)
	}

	rows[2].EditValue = "50"
	modified := filteredJJConfigRows(rows, jjConfigFilterModified, "")
	if len(modified) != 1 || rows[modified[0]].Name != "ui.log-page-size" {
		t.Fatalf("modified filter = %v", modified)
	}

	rows[0].Note = "Updated review scope"
	modified = filteredJJConfigRows(rows, jjConfigFilterModified, "")
	if len(modified) != 2 || rows[modified[0]].Name != `revset-aliases."mine()"` {
		t.Fatalf("note modification filter = %v", modified)
	}
}
