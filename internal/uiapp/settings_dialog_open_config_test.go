package uiapp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/i18n"
)

func TestSettingsOpenJJConfigUsesEditLauncherAndHandlesMissingFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "jj", "config.toml")

	a, _, _ := newTestApp(t, i18n.LocaleEn)
	a.settingsDlg.JJConfigPath = cfgPath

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

	tt := ui.NewTester(func(c *ui.Context) {
		a.renderSettingsJJConfigCard(c)
	}, 960, 480)

	// 文件尚不存在时，应弹出创建确认对话框，确认后创建并调用编辑模式打开。
	if err := tt.Click(a.tr.T("settings.jj.open_config")); err != nil {
		t.Fatalf("click open config (missing): %v", err)
	}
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
	if len(calls) != 1 || calls[0] != (launchCall{path: cfgPath, directory: false, edit: true}) {
		t.Fatalf("launcher calls after create = %+v, want [{path:%q directory:false edit:true}]", calls, cfgPath)
	}

	// 文件已存在时，应直接调用编辑模式打开（macOS 上为 /usr/bin/open -t）。
	a.confirmDlg = ConfirmDialogState{}
	calls = nil
	if err := tt.Click(a.tr.T("settings.jj.open_config")); err != nil {
		t.Fatalf("click open config (exists): %v", err)
	}
	if a.confirmDlg.Open {
		t.Fatalf("did not expect confirm dialog when config file already exists")
	}
	if len(calls) != 1 || calls[0] != (launchCall{path: cfgPath, directory: false, edit: true}) {
		t.Fatalf("launcher calls for existing file = %+v, want [{path:%q directory:false edit:true}]", calls, cfgPath)
	}
}
