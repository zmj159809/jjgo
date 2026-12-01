package main

import (
	"log"
	"os"
	"time"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/oneo-me/onevra/source/shells/plain"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/uiapp"
	"jjgo/internal/workspace"
)

func main() {
	var cfgPath string
	if paths, err := config.EnsurePortablePaths(); err == nil {
		mygo.App.SetPath(mygo.PathUserData, paths.DataDir)
		mygo.App.SetPath(mygo.PathCache, paths.CacheDir)
		mygo.App.SetPath(mygo.PathLogs, paths.LogsDir)
		cfgPath = paths.ConfigPath
	}

	mygo.App.SetLanguages("en", "zh-Hans")

	var cfg config.Config
	var err error
	if cfgPath != "" {
		cfg, err = config.Load(cfgPath)
	} else {
		err = os.ErrNotExist
	}
	if err != nil {
		cfg = config.DefaultConfig()
	}

	resolvedLocale := i18n.ResolveLocale(cfg.Locale, mygo.App.PreferredLanguages())
	tr := i18n.NewTranslator(resolvedLocale)
	if cfg.Locale != "" {
		mygo.App.SetLocale(cfg.Locale)
	}

	runner := jj.NewExecRunner(cfg.JJBinary)
	runner.SetConfig(cfg.JJBinary, time.Duration(cfg.RemoteTimeoutSec)*time.Second)
	app := uiapp.NewApp(uiapp.Options{
		ConfigPath:     cfgPath,
		Config:         cfg,
		Translator:     tr,
		Runner:         runner,
		WatcherFactory: workspace.MyGoWatcherFactory(),
		OnLocaleSync:   func(locale string) { mygo.App.SetLocale(locale) },
	})

	mygo.App.WhenReady(func() {
		shell := plain.NewShell(plain.ShellOptions{
			Title:     "jjgo",
			Width:     1280,
			Height:    820,
			MinWidth:  960,
			MinHeight: 640,
			StateKey:  "main",
			Theme:     app.ResolveFrameTheme,
			Content:   app.ViewContent,
		})
		win := shell.Window()
		app.SetPostUI(func(fn func()) {
			win.Update(fn)
		})
		win.OnClosed(func() {
			app.Close()
			mygo.App.Quit()
		})
		app.ReopenLastProjects()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
