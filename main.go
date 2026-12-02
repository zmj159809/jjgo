package main

import (
	"bytes"
	"log"
	"os"
	"runtime"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/shells/plain"
	"jjgo/internal/branding"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/uiapp"
	"jjgo/internal/workspace"
)

func newMainWindow(app *uiapp.App) *mygo.Window {
	const (
		title               = "jjgo"
		width, height       = 1280, 820
		minWidth, minHeight = 960, 640
		stateKey            = "main"
	)
	if runtime.GOOS == "windows" {
		// Onevra plain replaces the Windows caption buttons. Use the native
		// frame instead, so Windows owns the title, icon and system controls.
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:         title,
			Width:         width,
			Height:        height,
			MinWidth:      minWidth,
			MinHeight:     minHeight,
			StateKey:      stateKey,
			TitleBarStyle: mygo.TitleBarDefault,
			Content:       ui.View(app.View),
		})
		var icon bytes.Buffer
		if err := branding.WritePNG(&icon, 256); err != nil {
			log.Printf("render jjgo window icon: %v", err)
		} else if err := win.SetIcon(icon.Bytes()); err != nil {
			log.Printf("set jjgo window icon: %v", err)
		}
		return win
	}
	return plain.NewShell(plain.ShellOptions{
		Title:     title,
		Width:     width,
		Height:    height,
		MinWidth:  minWidth,
		MinHeight: minHeight,
		StateKey:  stateKey,
		Theme:     app.ResolveFrameTheme,
		Content:   app.ViewContent,
	}).Window()
}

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

	mygo.App.WhenReady(func() {
		systemLocale := i18n.ResolveLocale("", mygo.App.PreferredLanguages())
		if cfg.Locale != "" {
			mygo.App.SetLocale(cfg.Locale)
		}
		app := uiapp.NewApp(uiapp.Options{
			ConfigPath:     cfgPath,
			Config:         cfg,
			SystemLocale:   systemLocale,
			WatcherFactory: workspace.MyGoWatcherFactory(),
			OnLocaleSync:   func(locale string) { mygo.App.SetLocale(locale) },
		})
		win := newMainWindow(app)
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
