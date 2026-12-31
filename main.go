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
	"jjgo/internal/uikit"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/procutil"
	"jjgo/internal/theme"
	"jjgo/internal/uiapp"
	updaterpkg "jjgo/internal/updater"
	"jjgo/internal/workspace"
	"jjgo/resources"
)

// runtimeRefs 在回调闭包与窗口就绪流程间共享主窗口和应用实例引用。
type runtimeRefs struct {
	win *mygo.Window
	app *uiapp.App
}

func main() {
	// 1. 若以内部部分差异编辑器协议启动，直接执行并退出。
	if len(os.Args) > 1 && os.Args[1] == jj.PartialEditorFlag {
		if err := jj.RunPartialEditor(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}

	// 2. 解析启动仓库路径，初始化存储目录、用户配置与多语言翻译器。
	procutil.EnsureDesktopPath()
	startupPath := startupRepoPath(os.Args[1:])
	cfgPath, cfg, cfgErr, tr := initAppConfig()

	// 3. 初始化 jj 命令执行器与自更新镜像源。
	runner := jj.NewExecRunner(cfg.JJBinary)
	runner.SetConfig(cfg.JJBinary, time.Duration(cfg.RemoteTimeoutSec)*time.Second)
	updateSource := initUpdateSource(cfg)

	// 4. 构建 uiapp.App 并绑定窗口、主题、语言与自更新回调。
	refs := &runtimeRefs{}
	refs.app = uiapp.NewApp(buildAppOptions(cfgPath, cfg, cfgErr, tr, runner, updateSource, refs))

	// 5. 注册应用就绪回调以创建主窗口并启动事件循环。
	mountMainWindow(refs, tr, updateSource, startupPath)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// initAppConfig 初始化便携/安装存储路径、语言环境、用户配置与翻译器。
func initAppConfig() (string, config.Config, error, *i18n.Translator) {
	var cfgPath string
	var cfgErr error
	paths, err := config.EnsurePortablePaths()
	if paths.ConfigPath != "" {
		mygo.App.SetPath(mygo.PathUserData, paths.DataDir)
		mygo.App.SetPath(mygo.PathCache, paths.CacheDir)
		mygo.App.SetPath(mygo.PathLogs, paths.LogsDir)
		cfgPath = paths.ConfigPath
		// 旧安装数据迁移失败时仍可读取已迁移的配置，本次会话禁止覆盖。
		cfgErr = err
	} else {
		if fallbackPath, pathErr := config.DefaultPath(); pathErr == nil {
			cfgPath = fallbackPath
		}
	}

	if err != nil {
		log.Printf("jjgo: initialize storage paths: %v", err)
	}

	mygo.App.SetLanguages("en", "zh-Hans")

	cfg := config.DefaultConfig()
	if cfgPath != "" {
		if loaded, err := config.Load(cfgPath); err == nil {
			cfg = loaded
			if cfgErr == nil {
				cfg, cfgErr = config.MigrateSavedAIProfiles(cfgPath, cfg)
			}
		} else {
			cfgErr = err
			log.Printf("jjgo: %v", err)
		}
	}

	resolvedLocale := i18n.ResolveLocale(cfg.Locale, mygo.App.PreferredLanguages())
	tr := i18n.NewTranslator(resolvedLocale)
	mygo.App.SetLocale(cfg.Locale)
	return cfgPath, cfg, cfgErr, tr
}

// initUpdateSource 创建内置镜像测速更新源并注册 MyGo 原生更新插件。
func initUpdateSource(cfg config.Config) *updaterpkg.MirrorSource {
	builtInMirrors := config.BuiltInUpdateMirrors()
	mirrorPresets := make([]updaterpkg.MirrorPreset, 0, len(builtInMirrors))
	for _, p := range builtInMirrors {
		mirrorPresets = append(mirrorPresets, updaterpkg.MirrorPreset{
			ID:   p.ID,
			Name: p.Label,
			URL:  p.URL,
		})
	}
	version := mygo.App.Version()
	updateSource := updaterpkg.NewMirrorSource(updaterpkg.Options{
		CurrentVersion: version,
		Repo:           updaterpkg.DefaultRepo,
		Mirrors:        mirrorPresets,
		Mirror:         cfg.UpdateMirror,
		FallbackDirect: cfg.UpdateFallbackDirect,
	})
	mygo.Updater.SetPrereleases(updaterpkg.IsPrerelease(version))
	mygo.Updater.SetSource(updateSource)
	mygo.Use(mygoUpdater.New(mygoUpdater.Options{
		Icon: resources.AppIconPNG,
	}))
	return updateSource
}

// buildAppOptions 组装 uiapp.App 启动参数与平台宿主回调。
func buildAppOptions(
	cfgPath string,
	cfg config.Config,
	cfgErr error,
	tr *i18n.Translator,
	runner *jj.ExecRunner,
	updateSource *updaterpkg.MirrorSource,
	refs *runtimeRefs,
) uiapp.Options {
	return uiapp.Options{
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
			if refs.win != nil {
				refs.win.SetVibrancy(mapWindowBackdrop(b))
				refs.win.Invalidate()
			}
		},
		OnCheckForUpdates: func() {
			mygoUpdater.CheckForUpdates()
		},
		OnUpdateMirrorSync: func(mirror string, fallbackDirect bool) {
			updateSource.SetMirror(mirror, fallbackDirect)
			if refs.app != nil {
				refs.app.SetUpdateStatus(buildUpdateStatus(updateSource))
			}
		},
		OnUpdatePrefsSync: func(autoCheck, autoDownload bool) {
			mygoUpdater.SetAutomaticChecks(autoCheck)
			mygoUpdater.SetAutomaticDownloads(autoDownload)
			if refs.app != nil {
				refs.app.SetUpdateStatus(buildUpdateStatus(updateSource))
			}
		},
		OnProbeUpdateMirrors: func(ctx context.Context) (string, []uiapp.UpdateMirrorProbe) {
			results := updateSource.ProbeMirrors(ctx)
			return updateSource.ActiveMirror(), toUIUpdateProbes(results)
		},
		OnExit: func() {
			if refs.win != nil {
				refs.win.Close()
			} else {
				mygo.App.Quit()
			}
		},
	}
}

// mountMainWindow 在 MyGo 就绪后创建主窗口外壳、订阅更新事件并打开初始项目。
func mountMainWindow(refs *runtimeRefs, tr *i18n.Translator, updateSource *updaterpkg.MirrorSource, startupPath string) {
	mygo.App.WhenReady(func() {
		app := refs.app
		shell := uiapp.NewWindowShell(uiapp.WindowShellOptions{
			Title:           "jjgo",
			Width:           1280,
			Height:          820,
			MinWidth:        960,
			MinHeight:       640,
			StateKey:        "main",
			Translator:      tr,
			Theme:           app.ResolveFrameTheme,
			PaintBackground: app.PaintWindowBackground,
			HeaderLeading:   app.ViewHeaderLeading,
			HeaderActions:   app.ViewHeaderActions,
			Content:         app.ViewContent,
			Toasts:          uikit.ToastOptions{Placement: uikit.ToastTopEnd},
			ToastInset:      app.ViewToastInset,
		})
		win := shell.Window()
		refs.win = win
		app.BindDesktopBlur(win)
		app.SyncWindowBackdrop()
		_ = win.SetIcon(resources.AppIconPNG)
		app.SetPostUI(func(fn func()) {
			win.Update(fn)
		})
		app.SetUpdateStatus(buildUpdateStatus(updateSource))
		offUpdateChange := mygoUpdater.OnChange(func() {
			status := buildUpdateStatus(updateSource)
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
}

func buildUpdateStatus(updateSource *updaterpkg.MirrorSource) uiapp.UpdateStatus {
	return uiapp.UpdateStatus{
		Enabled:            mygo.Updater.Enabled(),
		AvailableVersion:   mygoUpdater.AvailableVersion(),
		LastCheck:          mygoUpdater.LastCheck(),
		AutomaticChecks:    mygoUpdater.AutomaticChecks(),
		AutomaticDownloads: mygoUpdater.AutomaticDownloads(),
		ActiveMirror:       updateSource.ActiveMirror(),
		ProbeResults:       toUIUpdateProbes(updateSource.LastProbeResults()),
	}
}

func toUIUpdateProbes(probes []updaterpkg.MirrorProbeResult) []uiapp.UpdateMirrorProbe {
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
	return uiProbes
}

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
