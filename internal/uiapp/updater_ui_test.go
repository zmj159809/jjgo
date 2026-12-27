package uiapp

import (
	"context"
	"image"
	stddraw "image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
)

const captureUpdateUIEnv = "JJGO_CAPTURE_UPDATE_UI"

func newUpdateTestApp(t *testing.T, locale string, optsMut func(*Options)) (*App, *ui.Tester, *uiQueue) {
	t.Helper()
	q := &uiQueue{notify: make(chan struct{}, 1)}
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.DefaultConfig()
	cfg.Locale = locale
	opts := Options{
		ConfigPath: cfgPath,
		Config:     cfg,
		Translator: i18n.NewTranslator(locale),
		PostUI:     q.post,
	}
	if optsMut != nil {
		optsMut(&opts)
	}
	app := NewApp(opts)
	tt := ui.NewTester(app.View, 1280, 820)
	t.Cleanup(func() {
		app.Close()
		app.WaitIdle()
		q.drain(tt)
	})
	return app, tt, q
}

func TestUpdateCardStatesProbeValidationAndCallbacks(t *testing.T) {
	t.Parallel()
	var checkCalls atomic.Int32
	var syncedMirror string
	var syncedFallback bool
	var syncedAutoCheck, syncedAutoDownload bool
	var prefsSyncCalls atomic.Int32

	app, tt, q := newUpdateTestApp(t, i18n.LocaleZhHans, func(o *Options) {
		o.OnCheckForUpdates = func() {
			checkCalls.Add(1)
		}
		o.OnUpdateMirrorSync = func(mirror string, fallbackDirect bool) {
			syncedMirror = mirror
			syncedFallback = fallbackDirect
		}
		o.OnUpdatePrefsSync = func(autoCheck, autoDownload bool) {
			prefsSyncCalls.Add(1)
			syncedAutoCheck = autoCheck
			syncedAutoDownload = autoDownload
		}
		o.OnProbeUpdateMirrors = func(ctx context.Context) (string, []UpdateMirrorProbe) {
			return "https://ghfast.top/", []UpdateMirrorProbe{
				{ID: "ghfast", Name: "ghfast.top", URL: "https://ghfast.top/", LatencyMS: 42},
				{ID: "gh-proxy", Name: "gh-proxy.com", URL: "https://gh-proxy.com/", LatencyMS: 118},
				{ID: "ghproxy", Name: "ghproxy.net", URL: "https://ghproxy.net/", Error: "502 Bad Gateway"},
			}
		}
	})

	app.SetUpdateStatus(UpdateStatus{
		Enabled:            true,
		AvailableVersion:   "0.5.2",
		LastCheck:          time.Date(2026, 12, 27, 10, 0, 0, 0, time.Local),
		AutomaticChecks:    true,
		AutomaticDownloads: false,
	})
	app.openSettingsDialog(SettingsTabAbout)
	tt.Frame()

	if !tt.HasText("应用更新") || !tt.HasText("发现新版本 v0.5.2") {
		t.Fatalf("expected available update badge, texts=%q", tt.Texts())
	}

	// 触发「检查更新…」按钮回调。
	if err := tt.Click("检查更新…"); err != nil {
		t.Fatalf("click check now: %v", err)
	}
	if checkCalls.Load() != 1 {
		t.Fatalf("checkCalls = %d, want 1", checkCalls.Load())
	}

	// 触发并发测速并校验延迟与失败节点展示。
	if err := tt.Click("重新测速"); err != nil {
		t.Fatalf("click re-probe: %v", err)
	}
	waitUntil(t, tt, q, "probe results rendered", func() bool {
		return tt.HasText("42 ms") && tt.HasText("118 ms") && tt.HasText("不可用")
	})

	// 校验非法 URL 拦截保存。
	app.settingsDlg.UpdateCustomMirror = "http://insecure.example.com/"
	app.settingsDlg.UpdateMirror = "http://insecure.example.com/"
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("click save invalid URL: %v", err)
	}
	if !app.settingsDlg.Open || !tt.HasText("镜像地址必须使用 HTTPS 协议（例如 https://ghfast.top/）。") {
		t.Fatalf("expected invalid URL to block save and show inline error, open=%v texts=%q", app.settingsDlg.Open, tt.Texts())
	}

	// 切回合法自定义 URL 后保存，并校验回调热同步。
	app.settingsDlg.UpdateCustomMirror = "https://mirror.example.com/gh"
	app.settingsDlg.UpdateMirror = "https://mirror.example.com/gh"
	app.settingsDlg.UpdateFallbackDirect = false
	app.settingsDlg.UpdateAutoDownload = true
	app.settingsDlg.UpdatePrefsDirty = true
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("click save valid URL: %v", err)
	}
	if app.settingsDlg.Open {
		t.Fatalf("expected settings dialog to close on valid save, err=%q", app.settingsDlg.UpdateMirrorErr)
	}
	if syncedMirror != "https://mirror.example.com/gh/" || syncedFallback {
		t.Fatalf("unexpected mirror sync: (%q, %v)", syncedMirror, syncedFallback)
	}
	if prefsSyncCalls.Load() != 1 || !syncedAutoCheck || !syncedAutoDownload {
		t.Fatalf("unexpected prefs sync: calls=%d check=%v dl=%v", prefsSyncCalls.Load(), syncedAutoCheck, syncedAutoDownload)
	}

	// 重新打开设置，清空自定义输入框应显式存为 "direct"。
	app.openSettingsDialog(SettingsTabAbout)
	tt.Frame()
	if app.settingsDlg.UpdateCustomMirror != "https://mirror.example.com/gh/" {
		t.Fatalf("expected reopened custom mirror, got %q", app.settingsDlg.UpdateCustomMirror)
	}
	app.settingsDlg.UpdateCustomMirror = ""
	app.settingsDlg.UpdateMirror = config.UpdateMirrorDirect
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("click save direct: %v", err)
	}
	if app.cfg.UpdateMirror != config.UpdateMirrorDirect || syncedMirror != config.UpdateMirrorDirect {
		t.Fatalf("expected direct persisted and synced, cfg=%q synced=%q", app.cfg.UpdateMirror, syncedMirror)
	}

	// 验证开发构建禁用态与英文渲染。
	app.setLocale(i18n.LocaleEn)
	app.SetUpdateStatus(UpdateStatus{Enabled: false})
	app.openSettingsDialog(SettingsTabAbout)
	tt.Frame()
	if !tt.HasText("Updates disabled in dev build") || !tt.HasText("App Updates") {
		t.Fatalf("expected English dev-disabled state, texts=%q", tt.Texts())
	}

	// 验证命令面板包含检查更新项。
	app.settingsDlg.Open = false
	app.openCommandPalette()
	tt.Frame()
	if !tt.HasText("Check for Updates…") {
		t.Fatalf("expected command palette update entry, texts=%q", tt.Texts())
	}
}

func TestUpdateCardDevBuildAndMenuEntry(t *testing.T) {
	t.Parallel()
	var checked atomic.Int32
	app, tt, _ := newUpdateTestApp(t, i18n.LocaleZhHans, func(o *Options) {
		o.OnCheckForUpdates = func() { checked.Add(1) }
	})
	app.SetUpdateStatus(UpdateStatus{
		Enabled:          true,
		AvailableVersion: "0.5.3",
	})
	tt.Frame()
	if err := tt.Click("jjgo"); err != nil {
		t.Fatalf("open app menu: %v", err)
	}
	if !tt.HasText("检查更新…（v0.5.3）") {
		t.Fatalf("expected available version in app menu, texts=%q", tt.Texts())
	}
	if err := tt.Click("检查更新…（v0.5.3）"); err != nil {
		t.Fatalf("click update menu item: %v", err)
	}
	if checked.Load() != 1 {
		t.Fatalf("expected menu item to invoke OnCheckForUpdates, got %d", checked.Load())
	}
}

func TestCaptureUpdateUIPreviews(t *testing.T) {
	if os.Getenv(captureUpdateUIEnv) != "1" {
		t.Skip("set JJGO_CAPTURE_UPDATE_UI=1 to export real rendered update UI PNGs")
	}
	outDir := strings.TrimSpace(os.Getenv("JJGO_UPDATE_UI_OUT"))
	if outDir == "" {
		outDir = t.TempDir()
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	savePNG := func(name string, img image.Image) {
		t.Helper()
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}

	capturePair := func(name string, status UpdateStatus, mirrorErr string, customMirror string) {
		t.Helper()
		app, tt, _ := newUpdateTestApp(t, i18n.LocaleZhHans, func(o *Options) {
			o.OnCheckForUpdates = func() {}
			o.OnProbeUpdateMirrors = func(ctx context.Context) (string, []UpdateMirrorProbe) {
				return status.ActiveMirror, status.ProbeResults
			}
		})
		app.SetUpdateStatus(status)
		app.openSettingsDialog(SettingsTabAbout)
		app.settingsDlg.UpdateCustomMirror = customMirror
		app.settingsDlg.UpdateMirrorErr = mirrorErr
		tt.SetDark(false)
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
		if !tt.HasText("应用更新") {
			t.Fatalf("settings dialog did not render for %s, texts=%q", name, tt.Texts())
		}
		light := cloneRGBA(tt.Image())
		tt.SetDark(true)
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
		dark := cloneRGBA(tt.Image())

		b := light.Bounds()
		combo := image.NewRGBA(image.Rect(0, 0, b.Dx()*2, b.Dy()))
		stddraw.Draw(combo, image.Rect(0, 0, b.Dx(), b.Dy()), light, b.Min, stddraw.Src)
		stddraw.Draw(combo, image.Rect(b.Dx(), 0, b.Dx()*2, b.Dy()), dark, b.Min, stddraw.Src)
		savePNG(name, combo)
	}

	probes := []UpdateMirrorProbe{
		{ID: "ghfast", Name: "ghfast.top", URL: "https://ghfast.top/", LatencyMS: 42},
		{ID: "gh-proxy", Name: "gh-proxy.com", URL: "https://gh-proxy.com/", LatencyMS: 118},
		{ID: "ghproxy", Name: "ghproxy.net", URL: "https://ghproxy.net/", Error: "502 Bad Gateway"},
	}

	capturePair("about-update-available.png", UpdateStatus{
		Enabled:            true,
		AvailableVersion:   "0.5.2",
		LastCheck:          time.Date(2026, 12, 27, 10, 30, 0, 0, time.Local),
		AutomaticChecks:    true,
		AutomaticDownloads: false,
		ActiveMirror:       "https://ghfast.top/",
		ProbeResults:       probes,
	}, "", "")

	capturePair("about-update-dev-invalid.png", UpdateStatus{
		Enabled:      false,
		ActiveMirror: "https://ghfast.top/",
		ProbeResults: probes,
	}, "镜像地址必须使用 HTTPS 协议（例如 https://ghfast.top/）。", "http://bad.example.com/")

	// 导出左上角应用菜单入口（含新版本提示）。
	appMenu, ttMenu, _ := newUpdateTestApp(t, i18n.LocaleZhHans, func(o *Options) {
		o.OnCheckForUpdates = func() {}
	})
	appMenu.SetUpdateStatus(UpdateStatus{Enabled: true, AvailableVersion: "0.5.2"})
	ttMenu.SetDark(true)
	ttMenu.Frame()
	if err := ttMenu.Click("jjgo"); err != nil {
		t.Fatalf("open app menu: %v", err)
	}
	ttMenu.Advance(250 * time.Millisecond)
	ttMenu.Frame()
	if !ttMenu.HasText("检查更新…（v0.5.2）") {
		t.Fatalf("app menu did not render update item, texts=%q", ttMenu.Texts())
	}
	savePNG("app-menu-update.png", cloneRGBA(ttMenu.Image()))
}

func cloneRGBA(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Bounds())
	stddraw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, stddraw.Src)
	return dst
}
