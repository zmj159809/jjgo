package uikit

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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

func TestDialogClosePoliciesAndDragOffset(t *testing.T) {
	ui.TakeTurn(t)

	open := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		c := ui.Current()
		WithDialogWindowDrag(40, func() {
			if got := currentDialogDragHeight(c); got != 40 {
				t.Errorf("drag height = %v, want 40", got)
			}
			WithDialogWindowDrag(16, func() {
				if got := currentDialogDragHeight(c); got != 16 {
					t.Errorf("nested drag height = %v, want 16", got)
				}
			})
			if got := currentDialogDragHeight(c); got != 40 {
				t.Errorf("restored drag height = %v, want 40", got)
			}
			Dialog(open, DialogOptions{Label: "Confirm"}, func(_ ui.Element) {
				Text("Dialog body")
			})
		})
	}, 480, 320)
	defer tt.Close()

	if !tt.HasText("Dialog body") {
		t.Fatalf("dialog did not render: %v", tt.Texts())
	}
	// 点击顶部 40 DIP 拖拽条不应关闭对话框。
	tt.ClickAt(ui.Point{X: 20, Y: 10})
	tt.Frame()
	if !open.Peek() {
		t.Fatalf("clicking top drag strip closed dialog unexpectedly")
	}
	// 点击面板内静态文本不应关闭对话框。
	if err := tt.Click("Dialog body"); err != nil {
		t.Fatalf("click dialog body: %v", err)
	}
	tt.Frame()
	if !open.Peek() {
		t.Fatalf("clicking static panel text closed dialog unexpectedly")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if open.Peek() {
		t.Fatalf("expected Escape to close default dialog")
	}
	assertCleanReactivity(t, tt)

	// 验证同时禁用 Escape 与遮罩点击。
	lockedOpen := ui.NewSignal(true)
	ttLocked := ui.NewTester(func() {
		Dialog(lockedOpen, DialogOptions{
			Label:                "Locked",
			DisableEscapeClose:   true,
			DisableBackdropClose: true,
		}, func(_ ui.Element) {
			Text("Still open")
		})
	}, 480, 320)
	defer ttLocked.Close()

	ttLocked.Key(0, ui.KeyEscape)
	ttLocked.ClickAt(ui.Point{X: 4, Y: 4})
	ttLocked.Frame()
	if !lockedOpen.Peek() || !ttLocked.HasText("Still open") {
		t.Fatalf("expected locked dialog to stay open, open=%v texts=%v", lockedOpen.Peek(), ttLocked.Texts())
	}
	assertCleanReactivity(t, ttLocked)
}

func TestDialogSingleCloseFlags(t *testing.T) {
	ui.TakeTurn(t)

	noBackdrop := ui.NewSignal(true)
	ttNoBackdrop := ui.NewTester(func() {
		Dialog(noBackdrop, DialogOptions{
			Label:                "NoBackdrop",
			DisableBackdropClose: true,
		}, func(_ ui.Element) {
			Text("Escape allowed")
		})
	}, 480, 320)
	defer ttNoBackdrop.Close()

	ttNoBackdrop.ClickAt(ui.Point{X: 4, Y: 4})
	ttNoBackdrop.Frame()
	if !noBackdrop.Peek() {
		t.Errorf("DisableBackdropClose dialog closed on backdrop click")
	}
	ttNoBackdrop.Key(0, ui.KeyEscape)
	ttNoBackdrop.Frame()
	if noBackdrop.Peek() {
		t.Errorf("DisableBackdropClose dialog did not close on Escape")
	}
	assertCleanReactivity(t, ttNoBackdrop)

	noEscape := ui.NewSignal(true)
	ttNoEscape := ui.NewTester(func() {
		Dialog(noEscape, DialogOptions{
			Label:              "NoEscape",
			DisableEscapeClose: true,
		}, func(_ ui.Element) {
			Text("Backdrop allowed")
		})
	}, 480, 320)
	defer ttNoEscape.Close()

	ttNoEscape.Key(0, ui.KeyEscape)
	ttNoEscape.Frame()
	if !noEscape.Peek() {
		t.Errorf("DisableEscapeClose dialog closed on Escape")
	}
	ttNoEscape.ClickAt(ui.Point{X: 4, Y: 4})
	ttNoEscape.Frame()
	if noEscape.Peek() {
		t.Errorf("DisableEscapeClose dialog did not close on backdrop click")
	}
	assertCleanReactivity(t, ttNoEscape)
}

func TestWithDialogWindowDragIsolation(t *testing.T) {
	ui.TakeTurn(t)

	// 验证动态高度捕获在延迟打开对话框时仍然生效，且嵌套退出后恢复外层高度。
	for i := range 4 {
		height := ui.NewSignal(float32(24 + i*8))
		open := ui.NewSignal(false)
		var captured func() float32
		tt := ui.NewTester(func() {
			c := ui.Current()
			WithDialogWindowDragFunc(height.Get, func() {
				captured = currentDialogDragHeightFunc(c)
				Dialog(open, DialogOptions{Label: "Delayed"}, func(_ ui.Element) {
					Text("Delayed body")
				})
			})
			if got := currentDialogDragHeight(c); got != 0 {
				t.Errorf("drag height leaked outside scope: %v", got)
			}
		}, 320, 220)
		if captured == nil {
			t.Fatalf("captured height func is nil")
		}
		if got := captured(); got != float32(24+i*8) {
			t.Fatalf("captured height = %v, want %v", got, float32(24+i*8))
		}
		open.Set(true)
		tt.Frame()
		if !tt.HasText("Delayed body") {
			t.Fatalf("delayed dialog did not open: %v", tt.Texts())
		}
		assertCleanReactivity(t, tt)
		tt.Close()
	}
}

func TestSelectGenericAndTextInputAndBadgeAndToasts(t *testing.T) {
	ui.TakeTurn(t)

	searchSVG := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg>`))
	val := ui.NewSignal("alpha")
	query := ui.NewSignal("")
	note := ui.NewSignal("")
	checked := ui.NewSignal(false)
	inset := ui.NewSignal[float32](32)
	changed := false
	clicked := false
	submitted := false
	menuPicked := false

	var uiCtx *ui.Context
	tt := ui.NewTester(func() {
		uiCtx = ui.Current()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Gap(8)).Children(func() {
			Badge("default")
			Badge("accent", BadgeOptions{Tone: BadgeAccent, Icon: searchSVG})
			Button("Run", ButtonPrimary).OnClick(func() { clicked = true })
			Button("Subtle", ButtonSecondary)
			Button("Tool", ButtonToolbar)
			Checkbox(checked, "Enable")
			MenuButton(Button("More", ButtonOutline), func(m *Menu) {
				m.Group("Actions", func(m *Menu) {
					m.Item("Pick").OnClick(func() { menuPicked = true })
				})
			})
			TextInput(query, TextInputOptions{LeadingIcon: searchSVG}).
				Placeholder("Search").
				OnSubmit(func() { submitted = true })
			TextArea(note).Placeholder("Note")
			tr, sel := Select(val)
			tr.OnChange(func() { changed = true }).Style(s.Width(s.Fill)).Children(func() {
				Text(val)
			})
			sel.Popup(func(_ ui.Element) {
				sel.Item("alpha").Children(func() { Text("alpha") })
				sel.Item("beta").Children(func() { Text("beta") })
			})
			Toasts(ToastOptions{Placement: ToastTopEnd, InsetFunc: inset.Get})
		})
	}, 420, 420)
	defer tt.Close()

	uiCtx.AddToast(ui.Toast{Title: "Saved ok", Type: ToastSuccess})
	tt.Frame()

	if !tt.HasText("default") || !tt.HasText("accent") || !tt.HasText("Saved ok") {
		t.Fatalf("missing badge or toast text: %v", tt.Texts())
	}
	if err := tt.Click("Run"); err != nil {
		t.Fatalf("click Run: %v", err)
	}
	if !clicked {
		t.Fatalf("Button OnClick did not fire")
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
	if val.Peek() != "beta" || !changed {
		t.Fatalf("select did not update: val=%q changed=%v", val.Peek(), changed)
	}
	if err := tt.Click("More"); err != nil {
		t.Fatalf("click More: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Pick"); err != nil {
		t.Fatalf("click Pick: %v", err)
	}
	tt.Frame()
	if !menuPicked {
		t.Fatalf("MenuButton item OnClick did not fire")
	}
	// 切换主题与动态 Toast 避让，确保无 Untracked / OwnedWrites 问题。
	tt.SetDark(true)
	inset.Set(48)
	tt.Frame()
	_ = submitted
	assertCleanReactivity(t, tt)
}
