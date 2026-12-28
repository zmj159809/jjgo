package uiapp

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
)

func TestHeaderTerminalButton(t *testing.T) {
	t.Parallel()

	var (
		mu     sync.Mutex
		calls  [][2]string
		retErr error
	)

	q := &uiQueue{notify: make(chan struct{}, 1)}
	cfg := config.DefaultConfig()
	cfg.Locale = i18n.LocaleEn
	cfg.TerminalCommand = "alacritty --working-directory {dir}"

	app := NewApp(Options{
		ConfigPath: filepath.Join(t.TempDir(), "config.json"),
		Config:     cfg,
		Translator: i18n.NewTranslator(i18n.LocaleEn),
		PostUI:     q.post,
		LaunchTerminal: func(repoDir, configuredCmd string) error {
			mu.Lock()
			defer mu.Unlock()
			calls = append(calls, [2]string{repoDir, configuredCmd})
			return retErr
		},
	})
	tt := ui.NewTester(app.View, 1280, 820)
	t.Cleanup(func() {
		app.Close()
		app.WaitIdle()
		q.drain(tt)
	})

	// 无活动项目：按钮被禁用，点击不会启动终端。
	_ = tt.Click("Open Terminal in Repository")
	app.WaitIdle()
	q.drain(tt)
	mu.Lock()
	if len(calls) != 0 {
		t.Fatalf("expected 0 launch calls with no active project, got %d", len(calls))
	}
	mu.Unlock()

	// 添加一个活动项目后再次点击。
	repoDir := t.TempDir()
	proj := &ProjectUIState{
		ID:   "proj-term-1",
		Name: "repo",
		Path: repoDir,
	}
	app.projects[proj.ID] = proj
	app.projectOrder = []string{proj.ID}
	app.activeProjectID = proj.ID
	tt.Frame()

	if err := tt.Click("Open Terminal in Repository"); err != nil {
		t.Fatalf("click Open Terminal in Repository: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(calls)
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	app.WaitIdle()
	q.drain(tt)

	mu.Lock()
	if len(calls) != 1 || calls[0] != [2]string{repoDir, "alacritty --working-directory {dir}"} {
		t.Fatalf("unexpected launch calls: %#v", calls)
	}
	retErr = errors.New("boom")
	mu.Unlock()

	// 触发错误路径并验证显示了错误提示 toast。
	if err := tt.Click("Open Terminal in Repository"); err != nil {
		t.Fatalf("click Open Terminal in Repository (error case): %v", err)
	}
	app.WaitIdle()
	q.drain(tt)
	tt.Frame()
	if !tt.HasText("Could not open terminal: boom") {
		t.Fatalf("expected error toast, got texts: %q", tt.Texts())
	}
}

func TestSettingsTerminalCommand(t *testing.T) {
	t.Parallel()

	app, tt, _ := newTestApp(t, i18n.LocaleEn)
	app.openSettingsDialog(SettingsTabIntegrations)
	tt.Frame()

	if !tt.HasText("Terminal") {
		t.Fatalf("expected Terminal section in Integrations tab, got %q", tt.Texts())
	}

	app.settingsDlg.TerminalCommand = "  kitty --single-instance  "
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("click Save: %v", err)
	}

	if app.cfg.TerminalCommand != "kitty --single-instance" {
		t.Fatalf("app.cfg.TerminalCommand = %q, want %q", app.cfg.TerminalCommand, "kitty --single-instance")
	}
	loaded, err := config.Load(app.cfgPath)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if loaded.TerminalCommand != "kitty --single-instance" {
		t.Fatalf("persisted TerminalCommand = %q, want %q", loaded.TerminalCommand, "kitty --single-instance")
	}
}
