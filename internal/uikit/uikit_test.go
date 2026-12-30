package uikit

import (
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDialogClosePoliciesAndDragOffset(t *testing.T) {
	open := true
	tt := ui.NewTester(func(c *ui.Context) {
		WithDialogWindowDrag(c, 40, func() {
			if got := currentDialogDragHeight(c); got != 40 {
				t.Errorf("drag height = %v, want 40", got)
			}
			WithDialogWindowDrag(c, 16, func() {
				if got := currentDialogDragHeight(c); got != 16 {
					t.Errorf("nested drag height = %v, want 16", got)
				}
			})
			if got := currentDialogDragHeight(c); got != 40 {
				t.Errorf("restored drag height = %v, want 40", got)
			}
			Dialog(c.Key("dlg"), &open, DialogOptions{Label: "Confirm"}, func(_ ui.Element) {
				Text(c, "Dialog body")
			})
		})
	}, 480, 320)

	if !tt.HasText("Dialog body") {
		t.Fatalf("dialog did not render: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if open {
		t.Fatalf("expected Escape to close default dialog")
	}

	// 验证同时禁用 Escape 与遮罩点击。
	lockedOpen := true
	ttLocked := ui.NewTester(func(c *ui.Context) {
		Dialog(c.Key("locked"), &lockedOpen, DialogOptions{
			Label:                "Locked",
			DisableEscapeClose:   true,
			DisableBackdropClose: true,
		}, func(_ ui.Element) {
			Text(c, "Still open")
		})
	}, 480, 320)
	ttLocked.Key(0, ui.KeyEscape)
	ttLocked.ClickAt(4, 4)
	ttLocked.Frame()
	if !lockedOpen || !ttLocked.HasText("Still open") {
		t.Fatalf("expected locked dialog to stay open, open=%v texts=%v", lockedOpen, ttLocked.Texts())
	}
}

func TestDialogSingleCloseFlags(t *testing.T) {
	noBackdrop := true
	ttNoBackdrop := ui.NewTester(func(c *ui.Context) {
		Dialog(c.Key("no-backdrop"), &noBackdrop, DialogOptions{
			Label:                "NoBackdrop",
			DisableBackdropClose: true,
		}, func(_ ui.Element) {
			Text(c, "Escape allowed")
		})
	}, 480, 320)
	ttNoBackdrop.ClickAt(4, 4)
	ttNoBackdrop.Frame()
	if !noBackdrop {
		t.Errorf("DisableBackdropClose dialog closed on backdrop click")
	}
	ttNoBackdrop.Key(0, ui.KeyEscape)
	ttNoBackdrop.Frame()
	if noBackdrop {
		t.Errorf("DisableBackdropClose dialog did not close on Escape")
	}

	noEscape := true
	ttNoEscape := ui.NewTester(func(c *ui.Context) {
		Dialog(c.Key("no-escape"), &noEscape, DialogOptions{
			Label:              "NoEscape",
			DisableEscapeClose: true,
		}, func(_ ui.Element) {
			Text(c, "Backdrop allowed")
		})
	}, 480, 320)
	ttNoEscape.Key(0, ui.KeyEscape)
	ttNoEscape.Frame()
	if !noEscape {
		t.Errorf("DisableEscapeClose dialog closed on Escape")
	}
	ttNoEscape.ClickAt(4, 4)
	ttNoEscape.Frame()
	if noEscape {
		t.Errorf("DisableEscapeClose dialog did not close on backdrop click")
	}
}

func TestWithDialogWindowDragConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			h := float32(20 + id)
			tt := ui.NewTester(func(c *ui.Context) {
				WithDialogWindowDrag(c, h, func() {
					if got := currentDialogDragHeight(c); got != h {
						t.Errorf("goroutine %d drag height = %v, want %v", id, got, h)
					}
					Text(c, "ok")
				})
			}, 200, 120)
			tt.Frame()
		}(i)
	}
	wg.Wait()
}

func TestSelectGenericAndTextBoxAndBadgeAndToasts(t *testing.T) {
	searchSVG := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg>`))
	val := "alpha"
	query := ""
	note := ""
	changed := false
	toastAdded := false
	tt := ui.NewTester(func(c *ui.Context) {
		if !toastAdded {
			toastAdded = true
			c.AddToast(ui.Toast{Title: "Saved ok", Type: ToastSuccess})
		}
		ui.Column(c).Fill().Padding(12).Gap(8).Children(func() {
			Badge(c, "default")
			Badge(c, "accent", BadgeOptions{Tone: BadgeAccent, Icon: searchSVG})
			TextBox(c.Key("tb-icon"), &query, TextBoxOptions{LeadingIcon: searchSVG}).Placeholder("Search")
			TextBox(c.Key("tb-multi"), &note, TextBoxOptions{Multiline: true}).Placeholder("Note")
			tr, sel := Select(c.Key("sel"), &val)
			tr.FillWidth().Children(func() { Text(c, val) })
			sel.Popup(func(_ ui.Element) {
				sel.Item("alpha").Children(func() { Text(c, "alpha") })
				sel.Item("beta").Children(func() { Text(c, "beta") })
			})
			if tr.Changed() {
				changed = true
			}
			Toasts(c, ToastOptions{Placement: ToastTopEnd, Inset: 32})
		})
	}, 420, 360)

	if !tt.HasText("default") || !tt.HasText("accent") || !tt.HasText("Saved ok") {
		t.Fatalf("missing badge or toast text: %v", tt.Texts())
	}
	if err := tt.Click("alpha"); err != nil {
		t.Fatalf("click alpha: %v", err)
	}
	tt.Frame()
	if !tt.HasText("beta") {
		t.Fatalf("select popup did not open: %v", tt.Texts())
	}
	if err := tt.Click("beta"); err != nil {
		t.Fatalf("click beta: %v", err)
	}
	tt.Frame()
	if val != "beta" || !changed {
		t.Fatalf("select did not update: val=%q changed=%v", val, changed)
	}
}
