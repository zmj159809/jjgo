package uiapp

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/workspace"
)

func TestGlobalShortcutsWorkInsideNestedShellLayout(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	tr := i18n.NewTranslator(i18n.LocaleEn)
	q := &uiQueue{notify: make(chan struct{}, 1)}
	a := NewApp(Options{
		Config:         config.DefaultConfig(),
		Translator:     tr,
		EmbeddedHeader: true,
		PostUI:         q.post,
	})
	t.Cleanup(func() {
		a.Close()
		appWait := a.WaitIdle
		appWait()
	})

	entry := config.ProjectEntry{ID: "proj-1", Name: "demo-repo", Path: t.TempDir()}
	proj := workspace.NewProject(entry, nil)
	p := newProjectUIState(proj, nil, editor.DiffSplit, ViewLog, "default")
	a.projects[p.ID] = p
	a.setProjectOrder([]string{p.ID})
	a.setActiveProjectID(p.ID)

	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Row().Key("header").Style(s.Height(48)).Children(func() {
				a.ViewHeaderLeading()
				a.ViewHeaderActions()
			})
			ui.Column().Key("content").Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				a.ViewContent()
			})
		})
	}, 1280, 800)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	defer q.drain(tt)
	tt.Frame()

	tt.Key(ui.Cmd, ui.KeyComma)
	if !a.settingsDlg.Open {
		t.Fatalf("Ctrl+, did not open settings when focus is empty inside nested shell layout")
	}
	a.closeSettingsDialog()
	tt.Frame()

	tt.Key(ui.Alt, ui.Key2)
	if p.ActiveView != ViewWorkingCopy {
		t.Fatalf("Alt+2 ActiveView = %v, want ViewWorkingCopy when focus is empty", p.ActiveView)
	}

	if err := tt.Click("demo-repo"); err != nil {
		t.Fatalf("click header project tab: %v", err)
	}
	tt.Key(ui.Alt, ui.Key3)
	if p.ActiveView != ViewCompare {
		t.Fatalf("Alt+3 ActiveView = %v, want ViewCompare when focus is on header tab", p.ActiveView)
	}

	tt.Key(ui.Cmd, ui.KeyP)
	if !a.cmdPaletteOpen {
		t.Fatalf("Ctrl+P did not open command palette when focus is on header tab")
	}

	tt.Key(ui.Alt, ui.Key1)
	if p.ActiveView != ViewCompare {
		t.Fatalf("Alt+1 fired behind open command palette modal: ActiveView = %v, want ViewCompare", p.ActiveView)
	}
}

func TestHeaderShortcutAccountsForWindowControlsAndScale(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	app, _ := newTestModel(t, i18n.LocaleEn)
	tt := ui.NewTester(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { app.ViewHeaderActions() })
	}, 1024, 80)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	hint := "Ctrl+Shift+A"
	if ui.Cmd == ui.Super {
		hint = "Cmd+Shift+A"
	}
	for _, scale := range []float32{1, 1.25, 2} {
		tt.SetScale(scale)
		tt.SetTitleBar(ui.TitleBar{Height: 36, Left: 80, Right: 100})
		if tt.HasText(hint) {
			t.Fatalf("scale %v: hint crowds window controls", scale)
		}
		tt.SetTitleBar(ui.TitleBar{})
		if !tt.HasText(hint) {
			t.Fatalf("scale %v: missing shortcut %q after returning to full width", scale, hint)
		}
	}
}
