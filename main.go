package main

import (
	"context"
	"log"
	"os"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	mygoUpdater "github.com/egoist/mygo/plugins/updater"
	updaternative "github.com/egoist/mygo/plugins/updater/native"
	"github.com/oneo-me/onevra/source/components"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/theme"
	"jjgo/internal/uiapp"
	updaterpkg "jjgo/internal/updater"
	"jjgo/internal/workspace"
	"jjgo/resources"
)

func mapWindowBackdrop(b theme.WindowBackdrop) mygo.Vibrancy {
	switch b {
	case theme.BackdropTabbed:
		if runtime.GOOS == "darwin" {
			return mygo.VibrancySidebar
		}
		return mygo.VibrancyTabbed
	case theme.BackdropMica:
		if runtime.GOOS == "darwin" {
			return mygo.VibrancyUnderWindow
		}
		return mygo.VibrancyMica
	case theme.BackdropAcrylic:
		if runtime.GOOS == "darwin" {
			return mygo.VibrancyHUD
		}
		return mygo.VibrancyAcrylic
	default:
		return mygo.VibrancyNone
	}
}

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

	builtInMirrors := config.BuiltInUpdateMirrors()
	mirrorPresets := make([]updaterpkg.MirrorPreset, 0, len(builtInMirrors))
	for _, p := range builtInMirrors {
		mirrorPresets = append(mirrorPresets, updaterpkg.MirrorPreset{
			ID:   p.ID,
			Name: p.Label,
			URL:  p.URL,
		})
	}
	updateSource := updaterpkg.NewMirrorSource(updaterpkg.Options{
		Repo:           updaterpkg.DefaultRepo,
		Mirrors:        mirrorPresets,
		Mirror:         cfg.UpdateMirror,
		FallbackDirect: cfg.UpdateFallbackDirect,
	})
	mygo.Updater.SetSource(updateSource)
	mygo.Use(updaternative.New(mygoUpdater.Options{
		Icon: resources.AppIconPNG,
	}))

	buildUpdateStatus := func() uiapp.UpdateStatus {
		probes := updateSource.LastProbeResults()
		uiProbes := make([]uiapp.UpdateMirrorProbe, 0, len(probes))
		for _, r := range probes {
			errText := ""
			if r.Err != nil {
				errText = r.Err.Error()
			}
			uiProbes = append(uiProbes, uiapp.UpdateMirrorProbe{
				ID:        r.ID,
				Name:      r.Name,
				URL:       r.URL,
				LatencyMS: r.Latency.Milliseconds(),
				Error:     errText,
			})
		}
		return uiapp.UpdateStatus{
			Enabled:            mygo.Updater.Enabled(),
			AvailableVersion:   mygoUpdater.AvailableVersion(),
			LastCheck:          mygoUpdater.LastCheck(),
			AutomaticChecks:    mygoUpdater.AutomaticChecks(),
			AutomaticDownloads: mygoUpdater.AutomaticDownloads(),
			ActiveMirror:       updateSource.ActiveMirror(),
			ProbeResults:       uiProbes,
		}
	}

	var winRef *mygo.Window
	var app *uiapp.App
	app = uiapp.NewApp(uiapp.Options{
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
		OnBackdropSync: func(b theme.WindowBackdrop) {
			if winRef != nil {
				winRef.SetVibrancy(mapWindowBackdrop(b))
			}
		},
		OnCheckForUpdates: func() {
			mygoUpdater.CheckForUpdates()
		},
		OnUpdateMirrorSync: func(mirror string, fallbackDirect bool) {
			updateSource.SetMirror(mirror, fallbackDirect)
			if app != nil {
				app.SetUpdateStatus(buildUpdateStatus())
			}
		},
		OnUpdatePrefsSync: func(autoCheck, autoDownload bool) {
			mygoUpdater.SetAutomaticChecks(autoCheck)
			mygoUpdater.SetAutomaticDownloads(autoDownload)
			if app != nil {
				app.SetUpdateStatus(buildUpdateStatus())
			}
		},
		OnProbeUpdateMirrors: func(ctx context.Context) (string, []uiapp.UpdateMirrorProbe) {
			results := updateSource.ProbeMirrors(ctx)
			uiProbes := make([]uiapp.UpdateMirrorProbe, 0, len(results))
			for _, r := range results {
				errText := ""
				if r.Err != nil {
					errText = r.Err.Error()
				}
				uiProbes = append(uiProbes, uiapp.UpdateMirrorProbe{
					ID:        r.ID,
					Name:      r.Name,
					URL:       r.URL,
					LatencyMS: r.Latency.Milliseconds(),
					Error:     errText,
				})
			}
			return updateSource.ActiveMirror(), uiProbes
		},
		OnExit: func() {
			if winRef != nil {
				winRef.Close()
			} else {
				mygo.App.Quit()
			}
		},
	})

	mygo.App.WhenReady(func() {
		shell := uiapp.NewWindowShell(uiapp.WindowShellOptions{
			Title:         "jjgo",
			Width:         1280,
			Height:        820,
			MinWidth:      960,
			MinHeight:     640,
			StateKey:      "main",
			Translator:    tr,
			Theme:         app.ResolveFrameTheme,
			UseBackdrop:   app.UsesWindowBackdrop,
			HeaderLeading: app.ViewHeaderLeading,
			HeaderActions: app.ViewHeaderActions,
			Content:       app.ViewContent,
			Toasts:        components.ToastOptions{Placement: components.ToastTopEnd},
			ToastInset:    app.ViewToastInset,
		})
		win := shell.Window()
		winRef = win
		app.SyncWindowBackdrop()
		_ = win.SetIcon(resources.AppIconPNG)
		app.SetPostUI(func(fn func()) {
			win.Update(fn)
		})
		app.SetUpdateStatus(buildUpdateStatus())
		offUpdateChange := mygoUpdater.OnChange(func() {
			status := buildUpdateStatus()
			win.Update(func() {
				app.SetUpdateStatus(status)
			})
		})
		win.OnClosed(func() {
			offUpdateChange()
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
