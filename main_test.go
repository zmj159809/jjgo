package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/uiapp"
)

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
