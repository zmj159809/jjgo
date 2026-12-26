package main

import (
	"log"
	"os"
	"time"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/shells/plain"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/uiapp"
	"jjgo/internal/workspace"
	"jjgo/resources"
)

// syncMyGoThemeSource 将应用主题设置同步到 MyGo 全局主题源。
func syncMyGoThemeSource(dark, followSystem bool) {
	if followSystem {
		mygo.Theme.SetSource(mygo.ThemeSystem)
		return
	}
	if dark {
		mygo.Theme.SetSource(mygo.ThemeDark)
		return
	}
	mygo.Theme.SetSource(mygo.ThemeLight)
}

// startupRepoPath 从启动参数中提取可选的初始仓库路径（兼容 `-- <path>` 形式）。
func startupRepoPath(args []string) string {
	if len(args) == 0 {
		return ""
	}
	if args[0] == "--" {
		if len(args) < 2 {
			return ""
		}
		return args[1]
	}
	return args[0]
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == jj.PartialEditorFlag {
		if err := jj.RunPartialEditor(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	startupPath := startupRepoPath(os.Args[1:])

	var cfgPath string
	if paths, err := config.EnsurePortablePaths(); err == nil {
		mygo.App.SetPath(mygo.PathUserData, paths.DataDir)
		mygo.App.SetPath(mygo.PathCache, paths.CacheDir)
		mygo.App.SetPath(mygo.PathLogs, paths.LogsDir)
		cfgPath = paths.ConfigPath
	} else {
		log.Printf("jjgo: initialize storage paths: %v", err)
		if fallbackPath, pathErr := config.DefaultPath(); pathErr == nil {
			cfgPath = fallbackPath
		}
	}

	mygo.App.SetLanguages("en", "zh-Hans")

	cfg := config.DefaultConfig()
	var cfgErr error
	if cfgPath != "" {
		if loaded, err := config.Load(cfgPath); err == nil {
			cfg = loaded
		} else {
			cfgErr = err
			log.Printf("jjgo: %v", err)
		}
	}

	resolvedLocale := i18n.ResolveLocale(cfg.Locale, mygo.App.PreferredLanguages())
	tr := i18n.NewTranslator(resolvedLocale)
	mygo.App.SetLocale(cfg.Locale)

	runner := jj.NewExecRunner(cfg.JJBinary)
	runner.SetConfig(cfg.JJBinary, time.Duration(cfg.RemoteTimeoutSec)*time.Second)
	var winRef *mygo.Window
	app := uiapp.NewApp(uiapp.Options{
		AppVersion:      mygo.App.Version(),
		ConfigPath:      cfgPath,
		ConfigLoadError: cfgErr,
		Config:          cfg,
		Translator:      tr,
		Runner:          runner,
		WatcherFactory:  workspace.MyGoWatcherFactory(),
		EmbeddedHeader:  true,
		OnLocaleSync:    func(locale string) { mygo.App.SetLocale(locale) },
		OnThemeSync:     syncMyGoThemeSource,
		OnExit: func() {
			if winRef != nil {
				winRef.Close()
			} else {
				mygo.App.Quit()
			}
		},
	})

	mygo.App.WhenReady(func() {
		shell := plain.NewShell(plain.ShellOptions{
			Title:         "jjgo",
			Width:         1280,
			Height:        820,
			MinWidth:      960,
			MinHeight:     640,
			StateKey:      "main",
			Theme:         app.ResolveFrameTheme,
			HeaderLeading: app.ViewHeaderLeading,
			HeaderActions: app.ViewHeaderActions,
			Content:       app.ViewContent,
			Toasts:        components.ToastOptions{Placement: components.ToastTopEnd, Inset: 44},
		})
		win := shell.Window()
		winRef = win
		_ = win.SetIcon(resources.AppIconPNG)
		app.SetPostUI(func(fn func()) {
			win.Update(fn)
		})
		win.OnClosed(func() {
			app.Close()
			mygo.App.Quit()
		})
		if startupPath != "" {
			app.OpenDirectory(startupPath)
		} else {
			app.ReopenLastProjects()
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
