package command

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/uikit"
)

func TestFilterAndRank(t *testing.T) {
	items := []Item{
		{ID: "a", Title: "Open Folder", Keywords: []string{"repo"}},
		{ID: "b", Title: "Refresh", Keywords: []string{"reload"}},
		{ID: "c", Title: "Format JSON", Keywords: []string{"pretty"}},
	}
	got := filterAndRank(items, "ref")
	if len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("filterAndRank(ref) = %+v, want [b]", got)
	}
	gotKW := filterAndRank(items, "repo")
	if len(gotKW) != 1 || gotKW[0].ID != "a" {
		t.Fatalf("filterAndRank(repo) = %+v, want [a]", gotKW)
	}
	gotSub := filterAndRank(items, "ofld")
	if len(gotSub) != 1 || gotSub[0].ID != "a" {
		t.Fatalf("filterAndRank(ofld) = %+v, want [a]", gotSub)
	}
}

func TestCommandDialogKeyboardAndStates(t *testing.T) {
	open := true
	activated := ""
	state := State{}
	state.Focus()
	items := []Item{
		{ID: "disabled", Title: "Disabled Item", Group: "G1", Disabled: true},
		{ID: "first", Title: "First Action", Group: "G1"},
		{ID: "second", Title: "Second Action", Group: "G2"},
	}
	tt := ui.NewTester(func(c *ui.Context) {
		CommandDialog(c.Key("cmd"), &open, &state, items, Options{
			SearchLabel: "Palette",
			Placeholder: "Search…",
			OnActivate: func(id string) {
				activated = id
				open = false
			},
		}, uikit.DialogOptions{Label: "Palette"})
	}, 640, 480)

	if !tt.HasText("First Action") || !tt.HasText("G1") || !tt.HasText("G2") {
		t.Fatalf("command dialog did not render items/groups: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if activated != "second" || open {
		t.Fatalf("keyboard activate got %q open=%v, want second / false", activated, open)
	}

	// 验证 Loading 与 Error 状态。
	loadingState := State{}
	ttLoading := ui.NewTester(func(c *ui.Context) {
		CommandView(c.Key("cv"), &loadingState, nil, Options{Loading: true, LoadingText: "Loading revs"})
	}, 400, 300)
	if !ttLoading.HasText("Loading revs") {
		t.Fatalf("missing loading text: %v", ttLoading.Texts())
	}

	errState := State{}
	ttErr := ui.NewTester(func(c *ui.Context) {
		CommandView(c.Key("cv-err"), &errState, nil, Options{Error: "boom"})
	}, 400, 300)
	if !ttErr.HasText("boom") {
		t.Fatalf("missing error text: %v", ttErr.Texts())
	}
}
