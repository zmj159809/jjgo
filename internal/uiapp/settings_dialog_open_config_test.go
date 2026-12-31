package uiapp

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/i18n"
	"jjgo/internal/uikit"
)

func TestSettingsOpenJJConfigStatesAndFallback(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "jj", "config.toml")

	a, _ := newTestModel(t, i18n.LocaleEn)
	a.settingsDlg.ensureSignals()

	type launchCall struct {
		path      string
		directory bool
		edit      bool
	}
	var calls []launchCall
	a.launchPath = func(absolute string, directory, edit bool) error {
		calls = append(calls, launchCall{path: absolute, directory: directory, edit: edit})
		return nil
	}

	ui.TakeTurn(t)
	tt := ui.NewTester(func() {
		a.renderSettingsJJConfigCard()
	}, 960, 480)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)

	// 状态 A1：路径为空时应显示“打开配置文件”且禁用，不应误显示“创建配置文件”。
	a.settingsDlg.JJConfigPath = ""
	a.settingsDlg.JJConfigExists = false
	a.settingsDlg.JJLoading = false
	bumpSignal(&a.settingsDlg.revSig)
	tt.Frame()
	if tt.HasText(a.tr.T("settings.jj.create_config")) {
		t.Fatalf("did not expect create label when JJConfigPath is empty")
	}
	if !tt.HasText(a.tr.T("settings.jj.open_config")) {
		t.Fatalf("expected open label when JJConfigPath is empty")
	}
	_ = tt.Click(a.tr.T("settings.jj.open_config"))
	tt.Frame()
	if a.confirmDlg.Open || len(calls) != 0 {
		t.Fatalf("disabled empty-path button should not act, confirm=%v calls=%+v", a.confirmDlg.Open, calls)
	}

	// 状态 A2：加载中即使已知路径且不存在，也应显示“打开配置文件”且禁用（避免切作用域闪烁）。
	a.settingsDlg.JJConfigPath = cfgPath
	a.settingsDlg.JJConfigExists = false
	a.settingsDlg.JJLoading = true
	bumpSignal(&a.settingsDlg.revSig)
	tt.Frame()
	if tt.HasText(a.tr.T("settings.jj.create_config")) {
		t.Fatalf("did not expect create label while JJLoading is true")
	}
	_ = tt.Click(a.tr.T("settings.jj.open_config"))
	tt.Frame()
	if a.confirmDlg.Open || len(calls) != 0 {
		t.Fatalf("disabled loading button should not act, confirm=%v calls=%+v", a.confirmDlg.Open, calls)
	}

	// 状态 B：路径已知且文件不存在时，应显示“创建配置文件”，点击弹确认框，确认后创建并置 Exists=true。
	a.settingsDlg.JJLoading = false
	a.settingsDlg.JJConfigExists = false
	bumpSignal(&a.settingsDlg.revSig)
	tt.Frame()
	if err := tt.Click(a.tr.T("settings.jj.create_config")); err != nil {
		t.Fatalf("click create config: %v", err)
	}
	tt.Frame()
	if !a.confirmDlg.Open || a.confirmDlg.OnConfirm == nil {
		t.Fatalf("expected create confirmation dialog when %q does not exist", cfgPath)
	}
	if len(calls) != 0 {
		t.Fatalf("launcher should not be called before confirming creation, got %+v", calls)
	}

	a.confirmDlg.OnConfirm()
	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatalf("expected config file to be created at %q: %v", cfgPath, err)
	}
	if !a.settingsDlg.JJConfigExists {
		t.Fatalf("expected JJConfigExists to become true after creating config file")
	}
	if len(calls) != 1 || calls[0] != (launchCall{path: cfgPath, directory: false, edit: true}) {
		t.Fatalf("launcher calls after create = %+v, want [{path:%q directory:false edit:true}]", calls, cfgPath)
	}

	// 状态 C：路径已知且文件已存在时，应显示“打开配置文件”并直接以编辑模式打开。
	a.confirmDlg = ConfirmDialogState{}
	calls = nil
	tt.Frame()
	if err := tt.Click(a.tr.T("settings.jj.open_config")); err != nil {
		t.Fatalf("click open config (exists): %v", err)
	}
	if a.confirmDlg.Open {
		t.Fatalf("did not expect confirm dialog when config file already exists")
	}
	if len(calls) != 1 || calls[0] != (launchCall{path: cfgPath, directory: false, edit: true}) {
		t.Fatalf("launcher calls for existing file = %+v, want [{path:%q directory:false edit:true}]", calls, cfgPath)
	}

	// 外部删除兜底：缓存为 true 但文件已被删除时，点击应将缓存置为 false 并弹创建确认框。
	if err := os.Remove(cfgPath); err != nil {
		t.Fatalf("remove config file: %v", err)
	}
	a.confirmDlg = ConfirmDialogState{}
	calls = nil
	tt.Frame()
	if err := tt.Click(a.tr.T("settings.jj.open_config")); err != nil {
		t.Fatalf("click open config (externally deleted): %v", err)
	}
	tt.Frame()
	if a.settingsDlg.JJConfigExists {
		t.Fatalf("expected JJConfigExists to reset to false after detecting missing file")
	}
	if !a.confirmDlg.Open || len(calls) != 0 {
		t.Fatalf("expected confirm dialog without launch after external deletion, confirm=%v calls=%+v", a.confirmDlg.Open, calls)
	}
}

func TestSettingsAboutOpenDataDirUsesLauncherAndReportsError(t *testing.T) {
	t.Parallel()
	dataDir := t.TempDir()
	a, _ := newTestModel(t, i18n.LocaleEn)
	a.settingsDlg.ensureSignals()
	a.dataDir = dataDir

	type launchCall struct {
		path      string
		directory bool
		edit      bool
	}
	var calls []launchCall
	var launchErr error
	a.launchPath = func(absolute string, directory, edit bool) error {
		calls = append(calls, launchCall{path: absolute, directory: directory, edit: edit})
		return launchErr
	}

	ui.TakeTurn(t)
	tt := ui.NewTester(a.renderSettingsAboutInfoCards, 960, 640)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)

	if err := tt.Click(a.tr.T("settings.about.open_data")); err != nil {
		t.Fatalf("click open data dir: %v", err)
	}
	if len(calls) != 1 || calls[0] != (launchCall{path: dataDir, directory: true, edit: false}) {
		t.Fatalf("launcher calls = %+v, want [{path:%q directory:true edit:false}]", calls, dataDir)
	}
	if len(a.pendingToasts) != 0 {
		t.Fatalf("did not expect toast on success, got %+v", a.pendingToasts)
	}

	launchErr = errors.New("boom open failed")
	if err := tt.Click(a.tr.T("settings.about.open_data")); err != nil {
		t.Fatalf("click open data dir (error): %v", err)
	}
	if len(a.pendingToasts) != 1 || a.pendingToasts[0].Type != uikit.ToastError || a.pendingToasts[0].Title != launchErr.Error() {
		t.Fatalf("pendingToasts = %+v, want single ToastError %q", a.pendingToasts, launchErr.Error())
	}
}
