package command

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/uikit"
)

func assertCleanReactivity(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal/theme reads: %v", u)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("owned writes outside handlers: %v", w)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Errorf("static effects: %v", se)
	}
	if sw := tt.StoreWrites(); len(sw) > 0 {
		t.Errorf("store writes outside handlers: %v", sw)
	}
	if dm := tt.DisposedMemos(); len(dm) > 0 {
		t.Errorf("disposed memos: %v", dm)
	}
}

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
	ui.TakeTurn(t)

	open := ui.NewSignal(true)
	activated := ""
	state := NewState()
	state.Focus()
	items := []Item{
		{ID: "disabled", Title: "Disabled Item", Group: "G1", Disabled: true},
		{ID: "first", Title: "First Action", Group: "G1", Shortcut: "Ctrl+1"},
		{ID: "second", Title: "Second Action", Group: "G2", Description: "Desc"},
	}
	tt := ui.NewTester(func() {
		CommandDialog(open, state, items, Options{
			SearchLabel: "Palette",
			Placeholder: "Search…",
			OnActivate: func(id string) {
				activated = id
				open.Set(false)
			},
		}, uikit.DialogOptions{Label: "Palette"})
	}, 640, 480)
	defer tt.Close()

	if !tt.HasText("First Action") || !tt.HasText("G1") || !tt.HasText("G2") {
		t.Fatalf("command dialog did not render items/groups: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if activated != "second" || open.Peek() {
		t.Fatalf("keyboard activate got %q open=%v, want second / false", activated, open.Peek())
	}
	assertCleanReactivity(t, tt)

	// 验证响应式过滤与 Loading / Error / Empty 切换。
	loading := ui.NewSignal(true)
	errMsg := ui.NewSignal("")
	dynItems := ui.NewSignalFunc([]Item{
		{ID: "one", Title: "Alpha Task", Group: "Work"},
		{ID: "two", Title: "Beta Task", Group: "Work"},
	}, nil)
	cvState := NewState()
	var clickedID string
	ttView := ui.NewTester(func() {
		CommandView(cvState, dynItems, Options{
			LoadingFunc: loading.Get,
			LoadingText: "Loading revs",
			ErrorFunc:   errMsg.Get,
			EmptyText:   "Nothing matched",
			OnActivate:  func(id string) { clickedID = id },
		})
	}, 400, 300)
	defer ttView.Close()

	if !ttView.HasText("Loading revs") {
		t.Fatalf("missing loading text: %v", ttView.Texts())
	}
	errMsg.Set("boom")
	ttView.Frame()
	if !ttView.HasText("boom") {
		t.Fatalf("missing error text: %v", ttView.Texts())
	}
	errMsg.Set("")
	loading.Set(false)
	ttView.Frame()
	if !ttView.HasText("Alpha Task") || !ttView.HasText("Beta Task") {
		t.Fatalf("missing items after loading: %v", ttView.Texts())
	}
	cvState.Query.Set("beta")
	ttView.Frame()
	if ttView.HasText("Alpha Task") || !ttView.HasText("Beta Task") {
		t.Fatalf("reactive filtering failed: %v", ttView.Texts())
	}
	if err := ttView.Click("Beta Task"); err != nil {
		t.Fatalf("click Beta Task: %v", err)
	}
	if clickedID != "two" {
		t.Fatalf("click activate got %q, want two", clickedID)
	}
	cvState.Query.Set("zzzz-nomatch")
	ttView.Frame()
	if !ttView.HasText("Nothing matched") {
		t.Fatalf("missing empty text: %v", ttView.Texts())
	}
	assertCleanReactivity(t, ttView)
}
