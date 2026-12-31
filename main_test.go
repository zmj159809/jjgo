package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/uiapp"
)

func TestStartupRepoPath(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "no path"},
		{name: "path", args: []string{`D:\repos\demo`}, want: `D:\repos\demo`},
		{name: "path after separator", args: []string{"--", `D:\repos\demo`}, want: `D:\repos\demo`},
		{name: "separator without path", args: []string{"--"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := startupRepoPath(tt.args); got != tt.want {
				t.Fatalf("startupRepoPath(%q) = %q, want %q", tt.args, got, tt.want)
			}
		})
	}
}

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

func TestAppSmokeWelcome(t *testing.T) {
	ui.TakeTurn(t)
	cfg := config.DefaultConfig()
	cfg.Locale = i18n.LocaleEn
	app := uiapp.NewApp(uiapp.Options{
		Config:     cfg,
		Translator: i18n.NewTranslator(i18n.LocaleEn),
	})
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	if !tt.HasText("Open a Jujutsu Repository") {
		t.Fatalf("expected welcome heading, got texts %q", tt.Texts())
	}
}
