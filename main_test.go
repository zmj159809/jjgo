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

func TestAppSmokeWelcome(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Locale = i18n.LocaleEn
	app := uiapp.NewApp(uiapp.Options{
		Config:     cfg,
		Translator: i18n.NewTranslator(i18n.LocaleEn),
	})
	tt := ui.NewTester(app.View, 1280, 820)
	if !tt.HasText("Open a Jujutsu Repository") {
		t.Fatalf("expected welcome heading, got texts %q", tt.Texts())
	}
}
