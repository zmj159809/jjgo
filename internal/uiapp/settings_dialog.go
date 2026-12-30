package uiapp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/config"
	gh "jjgo/internal/github"
	"jjgo/internal/i18n"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/theme"
	"jjgo/internal/uikit"
)

// SettingsTab 选择 6 标签偏好设置对话框中的当前分区。
type SettingsTab uint8

const (
	SettingsTabAppearance SettingsTab = iota
	SettingsTabFonts
	SettingsTabJujutsu
	SettingsTabIntegrations
	SettingsTabShortcuts
	SettingsTabAbout
)

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// SettingsDialogState 保存可编辑偏好设置、实时预览回滚快照与异步 JJ 诊断信息。
type SettingsDialogState struct {
	Open    bool
	WasOpen bool
	Saved   bool
	Tab     SettingsTab
	Scroll  ui.ScrollState

	ThemeID           string
	WindowBackdrop    string
	Locale            string
	UIFontFamily      string
	UIFontSize        float32
	MonoFontFamily    string
	MonoFontSize      float32
	UIZoom            float32
	RowDensity        string
	DefaultDiffLayout string

	BookmarkMode         string
	HideGitTrackingRefs  bool
	ConfirmChunkRevert   bool
	AnnotateShowChangeID bool
	AnnotateShowAuthor   bool
	AnnotateShowTime     bool
	JJBinary             string
	TerminalCommand      string
	DefaultCloneDir      string
	LogLimitText         string
	RemoteTimeoutTxt     string
	MaxPreviewMBText     string

	ReviewGuardEnabled bool
	SelfAliasesText    string

	UpdateMirror         string
	UpdateCustomMirror   string
	UpdateFallbackDirect bool
	UpdateMirrorErr      string
	UpdateAutoCheck      bool
	UpdateAutoDownload   bool
	UpdatePrefsDirty     bool

	ShortcutQuery string

	// 打开设置时拍摄的回滚快照，用于 Cancel/Escape 还原。
	OrigThemeID              string
	OrigWindowBackdrop       string
	OrigUIFontFamily         string
	OrigUIFontSize           float32
	OrigMonoFontFamily       string
	OrigMonoFontSize         float32
	OrigUIZoom               float32
	OrigRowDensity           string
	OrigHideGitTrackingRefs  bool
	OrigConfirmChunkRevert   bool
	OrigAnnotateShowChangeID bool
	OrigAnnotateShowAuthor   bool
	OrigAnnotateShowTime     bool

	// 异步 JJ / GitHub 环境诊断。
	LoadGen        uint64
	JJVersion      string
	JJConfigScope  string // "user" 或 "repo"
	JJUserName     string
	JJUserEmail    string
	JJDiffEditor   string
	JJMergeEditor  string
	JJLoaded       jj.JJConfigSnapshot
	JJConfigPath   string
	JJConfigExists bool
	JJLoading      bool
	JJStatusMsg    string
	JJErr          string

	GHChecking bool
	GHLogin    string
	GHErr      string
	ClearPAT   bool
}

func (a *App) openSettingsDialog(tabs ...SettingsTab) {
	tab := SettingsTabAppearance
	if len(tabs) > 0 {
		tab = tabs[0]
	}
	loc := a.cfg.Locale
	if loc != i18n.LocaleZhHans && loc != i18n.LocaleEn {
		loc = ""
	}
	maxMB := float64(a.cfg.MaxPreviewBytes) / (1024 * 1024)
	if maxMB <= 0 {
		maxMB = 2
	}
	scope := "user"
	if a.activeProject() != nil {
		scope = "repo"
	}
	curMirror := config.NormalizeUpdateMirror(a.cfg.UpdateMirror)
	customMirror := ""
	if curMirror != config.UpdateMirrorAuto && curMirror != config.UpdateMirrorDirect {
		customMirror = curMirror
	}
	nextGen := a.settingsDlg.LoadGen + 1
	a.settingsDlg = SettingsDialogState{
		Open:                     true,
		WasOpen:                  true,
		Saved:                    false,
		Tab:                      tab,
		ThemeID:                  a.cfg.ThemeID,
		WindowBackdrop:           a.cfg.WindowBackdrop,
		Locale:                   loc,
		UIFontFamily:             a.cfg.UIFontFamily,
		UIFontSize:               a.cfg.UIFontSize,
		MonoFontFamily:           a.cfg.MonoFontFamily,
		MonoFontSize:             a.cfg.MonoFontSize,
		UIZoom:                   a.cfg.UIZoom,
		RowDensity:               a.cfg.RowDensity,
		DefaultDiffLayout:        a.cfg.DefaultDiffLayout,
		BookmarkMode:             a.cfg.BookmarkSwitchMode,
		HideGitTrackingRefs:      a.cfg.HideGitTrackingRefs,
		ConfirmChunkRevert:       !a.cfg.SkipChunkRevertConfirm,
		AnnotateShowChangeID:     a.cfg.AnnotateShowChangeID,
		AnnotateShowAuthor:       a.cfg.AnnotateShowAuthor,
		AnnotateShowTime:         a.cfg.AnnotateShowTime,
		JJBinary:                 a.cfg.JJBinary,
		TerminalCommand:          a.cfg.TerminalCommand,
		DefaultCloneDir:          a.cfg.DefaultCloneDir,
		LogLimitText:             strconv.Itoa(a.cfg.LogLimit),
		RemoteTimeoutTxt:         strconv.Itoa(a.cfg.RemoteTimeoutSec),
		MaxPreviewMBText:         strconv.FormatFloat(maxMB, 'f', 1, 64),
		ReviewGuardEnabled:       a.cfg.ReviewGuardEnabled,
		SelfAliasesText:          formatAliasesCSV(a.cfg.SelfEmailAliases),
		UpdateMirror:             curMirror,
		UpdateCustomMirror:       customMirror,
		UpdateFallbackDirect:     a.cfg.UpdateFallbackDirect,
		UpdateAutoCheck:          a.updateStatus.AutomaticChecks,
		UpdateAutoDownload:       a.updateStatus.AutomaticDownloads,
		OrigThemeID:              a.cfg.ThemeID,
		OrigWindowBackdrop:       a.cfg.WindowBackdrop,
		OrigUIFontFamily:         a.cfg.UIFontFamily,
		OrigUIFontSize:           a.cfg.UIFontSize,
		OrigMonoFontFamily:       a.cfg.MonoFontFamily,
		OrigMonoFontSize:         a.cfg.MonoFontSize,
		OrigUIZoom:               a.cfg.UIZoom,
		OrigRowDensity:           a.cfg.RowDensity,
		OrigHideGitTrackingRefs:  a.cfg.HideGitTrackingRefs,
		OrigConfirmChunkRevert:   !a.cfg.SkipChunkRevertConfirm,
		OrigAnnotateShowChangeID: a.cfg.AnnotateShowChangeID,
		OrigAnnotateShowAuthor:   a.cfg.AnnotateShowAuthor,
		OrigAnnotateShowTime:     a.cfg.AnnotateShowTime,
		LoadGen:                  nextGen,
		JJConfigScope:            scope,
	}
	a.loadSettingsDiagnostics()
}

func (a *App) loadSettingsDiagnostics() {
	gen := a.settingsDlg.LoadGen
	bin := strings.TrimSpace(a.settingsDlg.JJBinary)
	if bin == "" {
		bin = a.cfg.JJBinary
	}
	repoDir := ""
	if p := a.activeProject(); p != nil {
		repoDir = p.Path
	}
	a.settingsDlg.JJLoading = true
	a.settingsDlg.JJErr = ""
	a.settingsDlg.GHChecking = true
	a.settingsDlg.GHLogin = ""
	a.settingsDlg.GHErr = ""

	scope := a.settingsDlg.JJConfigScope
	runner := jj.NewExecRunner(bin)
	a.goBG(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		ver, verErr := jj.Version(ctx, runner)
		snap, cfgErr := jj.ReadJJConfig(ctx, runner, repoDir, scope)
		cfgExists := false
		if cfgErr == nil {
			cfgExists = jjConfigFileExists(snap.ConfigPath)
		}
		a.postUI(func() {
			if a.settingsDlg.LoadGen != gen {
				return
			}
			a.settingsDlg.JJLoading = false
			if verErr != nil {
				a.settingsDlg.JJErr = verErr.Error()
			} else {
				a.settingsDlg.JJVersion = ver
			}
			if cfgErr == nil {
				a.settingsDlg.JJLoaded = snap
				a.settingsDlg.JJUserName = snap.UserName
				a.settingsDlg.JJUserEmail = snap.UserEmail
				a.settingsDlg.JJDiffEditor = snap.DiffEditor
				a.settingsDlg.JJMergeEditor = snap.MergeEditor
				a.settingsDlg.JJConfigPath = snap.ConfigPath
				a.settingsDlg.JJConfigExists = cfgExists
			} else if verErr == nil {
				a.settingsDlg.JJErr = cfgErr.Error()
			}
		})
	})

	sealed := a.cfg.EncryptedGitHubPAT
	a.goBG(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		auth, err := gh.Service{JJ: bin}.Authenticate(ctx, "", sealed, true)
		a.postUI(func() {
			if a.settingsDlg.LoadGen != gen {
				return
			}
			a.settingsDlg.GHChecking = false
			if err != nil {
				a.settingsDlg.GHErr = err.Error()
				return
			}
			a.settingsDlg.GHLogin = auth.Login()
		})
	})
}

func (a *App) previewSettings() {
	if a.settingsDlg.ThemeID != "" {
		a.cfg.ThemeID = a.settingsDlg.ThemeID
	}
	a.cfg.WindowBackdrop = a.settingsDlg.WindowBackdrop
	a.cfg.UIFontFamily = strings.TrimSpace(a.settingsDlg.UIFontFamily)
	if a.settingsDlg.UIFontSize > 0 {
		a.cfg.UIFontSize = a.settingsDlg.UIFontSize
	}
	a.cfg.MonoFontFamily = strings.TrimSpace(a.settingsDlg.MonoFontFamily)
	if a.settingsDlg.MonoFontSize > 0 {
		a.cfg.MonoFontSize = a.settingsDlg.MonoFontSize
	}
	if a.settingsDlg.UIZoom > 0 {
		a.cfg.UIZoom = a.settingsDlg.UIZoom
	}
	if a.settingsDlg.RowDensity != "" {
		a.cfg.RowDensity = a.settingsDlg.RowDensity
	}
	a.cfg.HideGitTrackingRefs = a.settingsDlg.HideGitTrackingRefs
	a.cfg.SkipChunkRevertConfirm = !a.settingsDlg.ConfirmChunkRevert
	if a.settingsDlg.AnnotateShowChangeID || a.settingsDlg.AnnotateShowAuthor || a.settingsDlg.AnnotateShowTime {
		a.cfg.AnnotateShowChangeID = a.settingsDlg.AnnotateShowChangeID
		a.cfg.AnnotateShowAuthor = a.settingsDlg.AnnotateShowAuthor
		a.cfg.AnnotateShowTime = a.settingsDlg.AnnotateShowTime
	}
	a.syncNativeTheme()
	a.syncWindowBackdrop()
}

func (a *App) revertSettingsPreview() {
	a.cfg.ThemeID = a.settingsDlg.OrigThemeID
	a.cfg.WindowBackdrop = a.settingsDlg.OrigWindowBackdrop
	a.cfg.UIFontFamily = a.settingsDlg.OrigUIFontFamily
	a.cfg.UIFontSize = a.settingsDlg.OrigUIFontSize
	a.cfg.MonoFontFamily = a.settingsDlg.OrigMonoFontFamily
	a.cfg.MonoFontSize = a.settingsDlg.OrigMonoFontSize
	a.cfg.UIZoom = a.settingsDlg.OrigUIZoom
	a.cfg.RowDensity = a.settingsDlg.OrigRowDensity
	a.cfg.HideGitTrackingRefs = a.settingsDlg.OrigHideGitTrackingRefs
	a.cfg.SkipChunkRevertConfirm = !a.settingsDlg.OrigConfirmChunkRevert
	a.cfg.AnnotateShowChangeID = a.settingsDlg.OrigAnnotateShowChangeID
	a.cfg.AnnotateShowAuthor = a.settingsDlg.OrigAnnotateShowAuthor
	a.cfg.AnnotateShowTime = a.settingsDlg.OrigAnnotateShowTime
	a.syncNativeTheme()
	a.syncWindowBackdrop()
}

func (a *App) applySettings() bool {
	// 1. 若配置加载失败则处于只读模式，直接回滚预览并提示错误。
	if a.configLoadError != "" {
		a.revertSettingsPreview()
		a.pushToast(uikit.ToastError, a.tr.Tf("status.config_load_failed", a.configLoadError))
		return false
	}

	// 2. 收集表单字段并校验自更新镜像地址。
	prevLogLimit := a.cfg.LogLimit
	next, ok := a.buildNextSettingsConfig()
	if !ok {
		return false
	}

	// 3. 原子写入配置文件；失败时回滚实时预览。
	if a.cfgPath != "" {
		if err := config.Save(a.cfgPath, next); err != nil {
			a.revertSettingsPreview()
			a.pushToast(uikit.ToastError, err.Error())
			return false
		}
	}

	// 4. 提交生效配置、同步主题/语言/执行器与更新偏好，并按需刷新日志。
	a.commitAppliedSettings(&next, prevLogLimit)
	return true
}

func (a *App) buildNextSettingsConfig() (config.Config, bool) {
	next := a.cfg
	next.ThemeID = a.settingsDlg.ThemeID
	next.WindowBackdrop = a.settingsDlg.WindowBackdrop
	next.UIFontFamily = strings.TrimSpace(a.settingsDlg.UIFontFamily)
	next.UIFontSize = a.settingsDlg.UIFontSize
	next.MonoFontFamily = strings.TrimSpace(a.settingsDlg.MonoFontFamily)
	next.MonoFontSize = a.settingsDlg.MonoFontSize
	next.UIZoom = a.settingsDlg.UIZoom
	next.RowDensity = a.settingsDlg.RowDensity
	next.HideGitTrackingRefs = a.settingsDlg.HideGitTrackingRefs
	next.SkipChunkRevertConfirm = !a.settingsDlg.ConfirmChunkRevert
	next.AnnotateShowChangeID = a.settingsDlg.AnnotateShowChangeID
	next.AnnotateShowAuthor = a.settingsDlg.AnnotateShowAuthor
	next.AnnotateShowTime = a.settingsDlg.AnnotateShowTime

	if a.settingsDlg.DefaultDiffLayout == "unified" {
		next.DefaultDiffLayout = "unified"
	} else {
		next.DefaultDiffLayout = "split"
	}
	if a.settingsDlg.BookmarkMode == "edit" {
		next.BookmarkSwitchMode = "edit"
	} else {
		next.BookmarkSwitchMode = "new"
	}
	if bin := strings.TrimSpace(a.settingsDlg.JJBinary); bin != "" {
		next.JJBinary = bin
	}
	next.TerminalCommand = strings.TrimSpace(a.settingsDlg.TerminalCommand)
	next.DefaultCloneDir = strings.TrimSpace(a.settingsDlg.DefaultCloneDir)
	if n, err := strconv.Atoi(strings.TrimSpace(a.settingsDlg.LogLimitText)); err == nil && n > 0 {
		next.LogLimit = min(n, config.MaxAllowedLogLimit)
	}
	if sec, err := strconv.Atoi(strings.TrimSpace(a.settingsDlg.RemoteTimeoutTxt)); err == nil && sec > 0 {
		next.RemoteTimeoutSec = sec
	}
	if mb, err := strconv.ParseFloat(strings.TrimSpace(a.settingsDlg.MaxPreviewMBText), 64); err == nil && mb > 0 {
		next.MaxPreviewBytes = int64(mb * 1024 * 1024)
	}
	next.ReviewGuardEnabled = a.settingsDlg.ReviewGuardEnabled
	next.SelfEmailAliases = parseAliasesCSV(a.settingsDlg.SelfAliasesText)

	rawMirror := strings.TrimSpace(a.settingsDlg.UpdateMirror)
	if rawMirror == "" {
		rawMirror = config.UpdateMirrorAuto
	}
	normMirror, mirrorErr := config.ValidateUpdateMirror(rawMirror)
	if mirrorErr != nil {
		a.settingsDlg.UpdateMirrorErr = a.localizeUpdateMirrorError(mirrorErr)
		a.settingsDlg.Tab = SettingsTabAbout
		return next, false
	}
	a.settingsDlg.UpdateMirrorErr = ""
	a.settingsDlg.UpdateMirror = normMirror
	if normMirror != config.UpdateMirrorAuto && normMirror != config.UpdateMirrorDirect {
		a.settingsDlg.UpdateCustomMirror = normMirror
	} else {
		a.settingsDlg.UpdateCustomMirror = ""
	}
	next.UpdateMirror = normMirror
	next.UpdateFallbackDirect = a.settingsDlg.UpdateFallbackDirect
	next.Locale = a.settingsDlg.Locale
	if a.settingsDlg.ClearPAT {
		next.EncryptedGitHubPAT = ""
	}
	return next, true
}

func (a *App) commitAppliedSettings(next *config.Config, prevLogLimit int) {
	a.settingsDlg.Saved = true
	prefsDirty := a.settingsDlg.UpdatePrefsDirty
	a.settingsDlg.UpdatePrefsDirty = false
	a.cfg = *next
	a.previewSettings()
	a.setLocale(a.settingsDlg.Locale)
	a.runner.SetConfig(a.cfg.JJBinary, time.Duration(a.cfg.RemoteTimeoutSec)*time.Second)
	if a.onUpdateMirrorSync != nil {
		a.onUpdateMirrorSync(a.cfg.UpdateMirror, a.cfg.UpdateFallbackDirect)
	}
	if prefsDirty && a.onUpdatePrefsSync != nil {
		a.onUpdatePrefsSync(a.settingsDlg.UpdateAutoCheck, a.settingsDlg.UpdateAutoDownload)
	}

	if a.cfg.LogLimit != prevLogLimit {
		for _, proj := range a.projects {
			proj.LogLimitOverride = 0
		}
		if p := a.activeProject(); p != nil && p.Project != nil {
			a.RefreshLogOnly(p)
		}
	}

	msg := a.tr.T("toast.settings_saved")
	if p := a.activeProject(); p != nil {
		p.ToastMsg = msg
	} else {
		a.globalToast = msg
	}
	a.pushToast(uikit.ToastSuccess, msg)
}

func jjConfigFileExists(path string) bool {
	p := strings.TrimSpace(path)
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return !errors.Is(err, os.ErrNotExist)
}

func (a *App) createJJConfigFile() error {
	path := strings.TrimSpace(a.settingsDlg.JJConfigPath)
	if path == "" {
		return fmt.Errorf("jj config path is unavailable")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		return err
	}
	a.settingsDlg.JJConfigPath = path
	a.settingsDlg.JJConfigExists = true
	return nil
}

func (a *App) applyJJConfigFromSettings() {
	gen := a.settingsDlg.LoadGen
	scope := a.settingsDlg.JJConfigScope
	if scope != "repo" {
		scope = "user"
	}
	repoDir := ""
	if p := a.activeProject(); p != nil {
		repoDir = p.Path
	}
	if scope == "repo" && repoDir == "" {
		scope = "user"
	}
	bin := strings.TrimSpace(a.settingsDlg.JJBinary)
	if bin == "" {
		bin = a.cfg.JJBinary
	}
	loaded := a.settingsDlg.JJLoaded
	values := [][3]string{
		{"user.name", a.settingsDlg.JJUserName, loaded.UserName},
		{"user.email", a.settingsDlg.JJUserEmail, loaded.UserEmail},
		{"ui.diff-editor", a.settingsDlg.JJDiffEditor, loaded.DiffEditor},
		{"ui.merge-editor", a.settingsDlg.JJMergeEditor, loaded.MergeEditor},
	}
	a.settingsDlg.JJLoading = true
	a.settingsDlg.JJErr = ""
	a.settingsDlg.JJStatusMsg = ""
	runner := jj.NewExecRunner(bin)
	a.goBG(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		var err error
		wroteAny := false
		for _, kv := range values {
			if kv[1] == kv[2] {
				continue
			}
			if e := jj.SetJJConfig(ctx, runner, repoDir, scope, kv[0], kv[1]); e != nil {
				err = e
				break
			}
			wroteAny = true
		}
		snap := loaded
		if wroteAny {
			refreshed, refreshErr := jj.ReadJJConfig(ctx, runner, repoDir, scope)
			if refreshErr != nil {
				if err != nil {
					err = fmt.Errorf("%v; refresh: %w", err, refreshErr)
				} else {
					err = refreshErr
				}
			} else {
				snap = refreshed
			}
		}
		cfgExists := false
		if wroteAny {
			cfgExists = jjConfigFileExists(snap.ConfigPath)
		}
		a.postUI(func() {
			if a.settingsDlg.LoadGen != gen {
				return
			}
			a.settingsDlg.JJLoading = false
			if wroteAny {
				a.settingsDlg.JJLoaded = snap
				a.settingsDlg.JJUserName = snap.UserName
				a.settingsDlg.JJUserEmail = snap.UserEmail
				a.settingsDlg.JJDiffEditor = snap.DiffEditor
				a.settingsDlg.JJMergeEditor = snap.MergeEditor
				a.settingsDlg.JJConfigPath = snap.ConfigPath
				a.settingsDlg.JJConfigExists = cfgExists
			}
			if err != nil {
				a.settingsDlg.JJErr = err.Error()
				return
			}
			msg := a.tr.T("toast.jj_config_saved")
			a.settingsDlg.JJStatusMsg = msg
			a.pushToast(uikit.ToastSuccess, msg)
			if p := a.activeProject(); p != nil {
				a.checkDoctor(p)
			}
		})
	})
}

func (a *App) renderSettingsDialog() {
	c := ui.Current()
	title := a.tr.T("dialog.settings.title")
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	uikit.Dialog(c.Key("settings-dialog"), &a.settingsDlg.Open, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Width(820).Height(560).Padding(0).Gap(0).Radius(panelRadius + 2).Clip()

		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			// 1. 渲染左侧导航栏。
			a.renderSettingsNavRail(title)
			// TODO(mygo 1.0): .Background(a.theme.PanelDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(a.theme.PanelDivider))
			// 2. 渲染右侧内容列（页头、滚动标签内容与底部取消/保存栏）。
			a.renderSettingsBodyColumn()
		})
	})

	// 3. 若弹窗未保存即关闭（如 Escape），必须在此处回滚实时预览快照。
	if a.settingsDlg.WasOpen && !a.settingsDlg.Open && !a.settingsDlg.Saved {
		a.revertSettingsPreview()
	}
	a.settingsDlg.WasOpen = a.settingsDlg.Open
}

func (a *App) renderSettingsNavRail(title string) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Background(a.theme.SidebarBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("settings-nav-rail").Style(s.Width(198), s.Height(s.Fill), s.Background(a.theme.SidebarBg), s.Padding(t.Space(3), t.Space(2)), s.Gap(t.Space(2))).Children(func() {
		// TODO(mygo 1.0): .Padding(t.Space(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Padding(t.Space(0.5), t.Space(1.5)), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			a.renderAppLogo(22)
			ui.Column().Style(s.Gap(0)).Children(func() {
				uikit.Text(title).Bold().FontSize(14).SingleLine()
				uikit.Text("jjgo v" + a.appVersion).FontSize(11).TextColor(s.Palette.TextMuted).SingleLine()
			})
		})
		// TODO(mygo 1.0): .Background(a.theme.PanelDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.theme.PanelDivider))

		navItem := func(tab SettingsTab, key string, icon *ui.SVG) {
			active := a.settingsDlg.Tab == tab
			variant := uikit.ButtonGhost
			if active {
				variant = uikit.ButtonToolbar
			}
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			btn := uikit.Button(c.Key("settings-nav-"+key), "", variant).
				FillWidth().Height(34).Padding(0, t.Space(2)).Radius(t.Radius).
				Label(a.tr.T("settings.tab." + key)).
				Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
						clr := s.Palette.TextMuted
						if active {
							clr = s.Palette.Accent
						}
						uikit.Icon(icon).Size(15, 15).TextColor(clr)
						el := uikit.Text(a.tr.T("settings.tab." + key)).FontSize(13).SingleLine()
						if active {
							el.Bold()
						} else {
							el.TextColor(s.Palette.TextMuted)
						}
						if tab == SettingsTabAbout && a.updateStatus.AvailableVersion != "" {
							ui.Spacer()
							ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(s.Palette.Accent))
						}
					})
				})
			btn.OnClick(func() {
				a.settingsDlg.Tab = tab
				a.settingsDlg.Scroll.Y = 0
			})
		}

		// TODO(mygo 1.0): .Gap(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(0.75))).Children(func() {
			navItem(SettingsTabAppearance, "appearance", icons.Palette())
			navItem(SettingsTabFonts, "fonts", icons.Type())
			navItem(SettingsTabJujutsu, "jujutsu", icons.GitBranch())
			navItem(SettingsTabIntegrations, "integrations", icons.ShieldCheck())
			navItem(SettingsTabShortcuts, "shortcuts", icons.Keyboard())
			navItem(SettingsTabAbout, "about", icons.Info())
		})
	})
}

func (a *App) renderSettingsBodyColumn() {
	c := ui.Current()
	t := c.Theme()
	ui.Column().Key("settings-body-col").Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		a.renderSettingsTabHeader()
		// TODO(mygo 1.0): .Background(a.theme.PanelDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.theme.PanelDivider))

		// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(2.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.ScrollView().Key("settings-scroll-body").TrackScroll(&a.settingsDlg.Scroll).Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Width(s.Fill), s.Padding(t.Space(3)), s.Gap(t.Space(2.5))).Children(func() {
			switch a.settingsDlg.Tab {
			case SettingsTabFonts:
				a.renderSettingsFontsTab()
			case SettingsTabJujutsu:
				a.renderSettingsJujutsuTab()
			case SettingsTabIntegrations:
				a.renderSettingsIntegrationsTab()
			case SettingsTabShortcuts:
				a.renderSettingsShortcutsTab()
			case SettingsTabAbout:
				a.renderSettingsAboutTab()
			default:
				a.renderSettingsAppearanceTab()
			}
		})

		// TODO(mygo 1.0): .Background(a.theme.PanelDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.theme.PanelDivider))
		// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("settings-footer").Style(s.Width(s.Fill), s.Padding(t.Space(2), t.Space(3)), s.Gap(t.Space(2)), s.Align(s.Center), s.Background(s.Palette.Surface)).Children(func() {
			ui.Spacer()
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			if uikit.Button(c.Key("settings-cancel-btn"), a.tr.T("dialog.cancel"), uikit.ButtonSecondary).Clicked() {
				a.revertSettingsPreview()
				a.settingsDlg.Open = false
			}
			if uikit.Button(c.Key("settings-save-btn"), a.tr.T("dialog.save"), uikit.ButtonPrimary).Clicked() {
				if a.applySettings() {
					a.settingsDlg.Open = false
				}
			}
		})
	})
}

func (a *App) renderSettingsTabHeader() {
	c := ui.Current()
	t := c.Theme()
	key := "appearance"
	icon := icons.Palette()
	switch a.settingsDlg.Tab {
	case SettingsTabFonts:
		key, icon = "fonts", icons.Type()
	case SettingsTabJujutsu:
		key, icon = "jujutsu", icons.GitBranch()
	case SettingsTabIntegrations:
		key, icon = "integrations", icons.ShieldCheck()
	case SettingsTabShortcuts:
		key, icon = "shortcuts", icons.Keyboard()
	case SettingsTabAbout:
		key, icon = "about", icons.Info()
	}
	// TODO(mygo 1.0): .Padding(t.Space(2.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(2.5), t.Space(3)), s.Gap(t.Space(2)), s.Align(s.Center), s.Background(s.Palette.Surface)).Children(func() {
		uikit.Icon(icon).Size(17, 17).TextColor(a.theme.SelectedAccent)
		// TODO(mygo 1.0): .Gap(t.Space(0.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(0.25))).Children(func() {
			uikit.Text(a.tr.T("settings.tab." + key)).Bold().FontSize(15).SingleLine()
			uikit.Text(a.tr.T("settings.tab." + key + "_desc")).FontSize(12).TextColor(s.Palette.TextMuted).SingleLine().Ellipsis("…")
		})
	})
}

func (a *App) settingsSectionCard(key, title string, body func()) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Padding(t.Space(2.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key(key).Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(t.Space(2.5)), s.Gap(t.Space(2)), s.Background(s.Palette.
		Surface), s.BorderWidth(1), s.BorderColor(a.theme.SubtleBorder), s.Radius(t.Radius)).Children(func() {
		if title != "" {
			uikit.Text(title).Bold().FontSize(13)
		}
		body()
	})
}

func (a *App) renderSettingsAppearanceTab() {
	// 1. 渲染主题预设卡片与 Liquid Glass 窗口材质选项。
	a.renderSettingsThemeCard()
	// 2. 渲染语言、界面缩放、行密度与默认 Diff 布局选项。
	a.renderSettingsLocaleScaleCard()
}

func (a *App) renderSettingsThemeCard() {
	c := ui.Current()
	t := c.Theme()
	a.settingsSectionCard("sec-theme", a.tr.T("dialog.settings.theme"), func() {
		presets := theme.Presets()
		for row := 0; row < len(presets); row += 3 {
			// TODO(mygo 1.0): .Gap(t.Space(1.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1.25))).Children(func() {
				for col := 0; col < 3; col++ {
					idx := row + col
					if idx >= len(presets) {
						ui.Box().Style(s.Grow(1), s.Basis(0))
						continue
					}
					a.renderSettingsThemePresetCard(presets[idx])
				}
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if theme.IsLiquidGlass(a.settingsDlg.ThemeID) {
			backdropOptions := []struct{ id, key string }{
				{"", "settings.appearance.backdrop_auto"},
				{string(theme.BackdropMica), "settings.appearance.backdrop_mica"},
				{string(theme.BackdropAcrylic), "settings.appearance.backdrop_acrylic"},
				{string(theme.BackdropInWindow), "settings.appearance.backdrop_in_window"},
				{"none", "settings.appearance.backdrop_opaque"},
			}
			backdropHint := "settings.appearance.backdrop_hint"
			if runtime.GOOS == "darwin" {
				backdropOptions = []struct{ id, key string }{
					{string(theme.BackdropTabbed), "settings.appearance.backdrop_tabbed"},
					{string(theme.BackdropAcrylic), "settings.appearance.backdrop_acrylic_mac"},
					{string(theme.BackdropMica), "settings.appearance.backdrop_mica_mac"},
					{"none", "settings.appearance.backdrop_none"},
				}
				backdropHint = "settings.appearance.backdrop_hint_mac"
			}
			selected := backdropPreference(a.settingsDlg.WindowBackdrop)
			// TODO(mygo 1.0): .Background(a.theme.PanelDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.theme.PanelDivider))
			uikit.Text(a.tr.T("settings.appearance.backdrop")).FontSize(12).TextColor(s.Palette.TextMuted)
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("settings-backdrop-row").Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Wrap(true)).Children(func() {
				for _, opt := range backdropOptions {
					variant := uikit.ButtonOutline
					if opt.id == selected {
						variant = uikit.ButtonPrimary
					}
					// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
					if uikit.Button(c.Key("backdrop-"+opt.id), a.tr.T(opt.key), variant).Padding(t.Space(0.75), t.Space(1.75)).Clicked() {
						a.settingsDlg.WindowBackdrop = opt.id
						a.previewSettings()
					}
				}
			})
			uikit.Text(a.tr.T(backdropHint)).FontSize(11.5).TextColor(s.Palette.TextMuted)
		}
	})
}

func (a *App) renderSettingsThemePresetCard(pr theme.PresetInfo) {
	c := ui.Current()
	t := c.Theme()
	selected := a.settingsDlg.ThemeID == pr.ID
	cardBorder := a.theme.SubtleBorder
	if selected {
		cardBorder = s.Palette.Accent
	}
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	btn := uikit.Button(c.Key("theme-card-"+pr.ID), "", uikit.ButtonGhost).
		Grow(1).Basis(0).Padding(t.Space(1.25), t.Space(1.5)).Radius(t.Radius).
		Background(s.Palette.Background).Border(1, cardBorder).
		Children(func() {
			// TODO(mygo 1.0): .Gap(t.Space(1.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1.25)), s.Align(s.Center)).Children(func() {
				// 迷你色板预览：跟随系统的主题采用左浅右深双色块，避免与固定浅色/深色混淆
				if theme.FollowsSystem(pr.ID) {
					lightBg, lightSurf, lightAcc, _ := theme.PresetPreview(pr.ID, false)
					darkBg, darkSurf, darkAcc, _ := theme.PresetPreview(pr.ID, true)
					// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(33), s.Height(20), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(a.theme.SubtleBorder), s.Radius(4), s.Overflow(s.Clip)).Children(func() {
						// TODO(mygo 1.0): .Background(lightBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Grow(1), s.Basis(0), s.Height(s.Fill), s.Background(lightBg), s.Padding(2.5, 2), s.Gap(1.5), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							// TODO(mygo 1.0): .Background(lightSurf) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(s.Width(6), s.Height(13), s.Radius(2), s.Background(lightSurf))
							// TODO(mygo 1.0): .Background(lightAcc) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(s.Width(4), s.Height(13), s.Radius(2), s.Background(lightAcc))
						})
						// TODO(mygo 1.0): .Background(darkBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Grow(1), s.Basis(0), s.Height(s.Fill), s.Background(darkBg), s.Padding(2.5, 2), s.Gap(1.5), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							// TODO(mygo 1.0): .Background(darkSurf) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(s.Width(6), s.Height(13), s.Radius(2), s.Background(darkSurf))
							// TODO(mygo 1.0): .Background(darkAcc) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(s.Width(4), s.Height(13), s.Radius(2), s.Background(darkAcc))
						})
					})
				} else {
					bg, surf, acc, txt := theme.PresetPreview(pr.ID, false)
					// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(33), s.Height(20), s.NoShrink(true), s.Padding(2.5), s.Gap(2), s.Background(bg), s.BorderWidth(1), s.BorderColor(a.theme.SubtleBorder), s.Radius(4), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						// TODO(mygo 1.0): .Background(surf) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(9), s.Height(13), s.Radius(2), s.Background(surf))
						// TODO(mygo 1.0): .Background(acc) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(9), s.Height(13), s.Radius(2), s.Background(acc))
						// TODO(mygo 1.0): .Background(txt) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(4), s.Height(13), s.Radius(2), s.Background(txt))
					})
				}
				el := uikit.Text(a.tr.T(pr.LabelKey)).FontSize(12).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
				if selected {
					el.Bold()
					uikit.Icon(icons.Check()).Size(13, 13).TextColor(a.theme.SelectedAccent)
				}
			})
		})
	if btn.Clicked() {
		a.settingsDlg.ThemeID = pr.ID
		a.previewSettings()
	}
}

func (a *App) renderSettingsLocaleScaleCard() {
	c := ui.Current()
	t := c.Theme()
	a.settingsSectionCard("sec-locale-scale", a.tr.T("dialog.settings.locale"), func() {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		locSelTrigger, locSel := uikit.Select(c.Key("settings-locale-select"), &a.settingsDlg.Locale)
		locLabel := func(v string) string {
			switch v {
			case i18n.LocaleZhHans:
				return a.tr.T("lang.zh-Hans")
			case i18n.LocaleEn:
				return a.tr.T("lang.en")
			default:
				return a.tr.T("dialog.settings.locale_system")
			}
		}
		locSelTrigger.FillWidth().Children(func() {
			uikit.Text(locLabel(a.settingsDlg.Locale)).SingleLine()
		})
		locSel.Popup(func(_ ui.Element) {
			for _, v := range []string{"", i18n.LocaleZhHans, i18n.LocaleEn} {
				item := locSel.Item(v)
				item.Children(func() { uikit.Text(locLabel(v)).SingleLine() })
			}
		})

		// TODO(mygo 1.0): .Background(a.theme.PanelDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.theme.PanelDivider))

		// 界面缩放
		uikit.Text(a.tr.T("settings.appearance.zoom")).FontSize(12).TextColor(s.Palette.TextMuted)
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Wrap(true)).Children(func() {
			for _, z := range []float32{0.85, 0.90, 1.00, 1.10, 1.25} {
				zoom := z
				active := a.settingsDlg.UIZoom >= zoom-0.02 && a.settingsDlg.UIZoom <= zoom+0.02
				variant := uikit.ButtonOutline
				if active {
					variant = uikit.ButtonPrimary
				}
				label := fmt.Sprintf("%d%%", int(zoom*100+0.5))
				if uikit.Button(c.Key("zoom-"+label), label, variant).Padding(t.Space(0.75), t.Space(1.75)).Clicked() {
					a.settingsDlg.UIZoom = zoom
					a.previewSettings()
				}
			}
		})

		// 行密度
		uikit.Text(a.tr.T("settings.appearance.density")).FontSize(12).TextColor(s.Palette.TextMuted)
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
			for _, d := range []struct{ id, key string }{
				{"compact", "settings.appearance.density_compact"},
				{"comfortable", "settings.appearance.density_comfortable"},
				{"spacious", "settings.appearance.density_spacious"},
			} {
				variant := uikit.ButtonOutline
				if a.settingsDlg.RowDensity == d.id {
					variant = uikit.ButtonPrimary
				}
				if uikit.Button(c.Key("density-"+d.id), a.tr.T(d.key), variant).Padding(t.Space(0.75), t.Space(1.75)).Clicked() {
					a.settingsDlg.RowDensity = d.id
					a.previewSettings()
				}
			}
		})

		// 默认 Diff 布局
		uikit.Text(a.tr.T("settings.appearance.diff_layout")).FontSize(12).TextColor(s.Palette.TextMuted)
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
			for _, l := range []struct{ id, key string }{
				{"split", "diff.layout.split"},
				{"unified", "diff.layout.unified"},
			} {
				variant := uikit.ButtonOutline
				if a.settingsDlg.DefaultDiffLayout == l.id {
					variant = uikit.ButtonPrimary
				}
				if uikit.Button(c.Key("diff-def-"+l.id), a.tr.T(l.key), variant).Padding(t.Space(0.75), t.Space(1.75)).Clicked() {
					a.settingsDlg.DefaultDiffLayout = l.id
				}
			}
		})
	})
}

type settingsFontCardSpec struct {
	cardKey     string
	titleKey    string
	presetKey   string
	inputKey    string
	decKey      string
	incKey      string
	defaultFont string
	family      *string
	size        *float32
	minSize     float32
	maxSize     float32
	presets     []struct{ label, val string }
}

func (a *App) renderSettingsFontsTab() {
	baseTheme := theme.Resolve(a.settingsDlg.ThemeID, a.theme.Dark)
	defaultUIFont := baseTheme.UI.Font
	defaultMonoFont := baseTheme.MonoFont.Family

	// 1. 渲染界面字体配置卡片。
	a.renderSettingsFontCard(&settingsFontCardSpec{
		cardKey:     "sec-ui-font",
		titleKey:    "settings.fonts.ui_section",
		presetKey:   "uifont-",
		inputKey:    "ui-font-input",
		decKey:      "ui-font-dec",
		incKey:      "ui-font-inc",
		defaultFont: defaultUIFont,
		family:      &a.settingsDlg.UIFontFamily,
		size:        &a.settingsDlg.UIFontSize,
		minSize:     11,
		maxSize:     18,
		presets: []struct{ label, val string }{
			{"Default Stack", ""},
			{"Segoe UI", "Segoe UI"},
			{"Microsoft YaHei UI", "Microsoft YaHei UI"},
		},
	})
	// 2. 渲染等宽字体配置卡片。
	a.renderSettingsFontCard(&settingsFontCardSpec{
		cardKey:     "sec-mono-font",
		titleKey:    "settings.fonts.mono_section",
		presetKey:   "monofont-",
		inputKey:    "mono-font-input",
		decKey:      "mono-font-dec",
		incKey:      "mono-font-inc",
		defaultFont: defaultMonoFont,
		family:      &a.settingsDlg.MonoFontFamily,
		size:        &a.settingsDlg.MonoFontSize,
		minSize:     10,
		maxSize:     20,
		presets: []struct{ label, val string }{
			{"Default Stack", ""},
			{"JetBrains Mono", "JetBrains Mono, Microsoft YaHei UI"},
			{"Cascadia Mono", "Cascadia Mono, Microsoft YaHei UI"},
			{"Consolas", "Consolas, Microsoft YaHei UI"},
		},
	})
	// 3. 渲染实时预览与恢复默认按钮。
	a.renderSettingsFontPreviewCard(defaultUIFont, defaultMonoFont)
}

func (a *App) renderSettingsFontCard(spec *settingsFontCardSpec) {
	c := ui.Current()
	t := c.Theme()
	a.settingsSectionCard(spec.cardKey, a.tr.T(spec.titleKey), func() {
		uikit.Text(a.tr.T("settings.fonts.family")).FontSize(12).TextColor(s.Palette.TextMuted)
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Wrap(true)).Children(func() {
			for _, preset := range spec.presets {
				current := strings.TrimSpace(*spec.family)
				variant := uikit.ButtonOutline
				if current == preset.val {
					variant = uikit.ButtonPrimary
				}
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				if uikit.Button(c.Key(spec.presetKey+preset.label), preset.label, variant).Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
					*spec.family = preset.val
					a.previewSettings()
				}
			}
		})
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				inp := uikit.TextBox(c.Key(spec.inputKey), spec.family, uikit.TextBoxOptions{}).
					Placeholder(spec.defaultFont).FillWidth()
				if inp.Changed() {
					a.previewSettings()
				}
			})
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Gap(t.Space(1)), s.Align(s.Center)).Children(func() {
				uikit.Text(a.tr.T("settings.fonts.size")).FontSize(12).TextColor(s.Palette.TextMuted)
				if uikit.Button(c.Key(spec.decKey), "-", uikit.ButtonOutline).Size(26, 26).Padding(0).Center().
					Disabled(*spec.size <= spec.minSize).Clicked() {
					*spec.size = max(spec.minSize, *spec.size-0.5)
					a.previewSettings()
				}
				uikit.Text(fmt.Sprintf("%.1f", *spec.size)).Font(a.theme.MonoFont.Family).Width(36)
				if uikit.Button(c.Key(spec.incKey), "+", uikit.ButtonOutline).Size(26, 26).Padding(0).Center().
					Disabled(*spec.size >= spec.maxSize).Clicked() {
					*spec.size = min(spec.maxSize, *spec.size+0.5)
					a.previewSettings()
				}
			})
		})
	})
}

func (a *App) renderSettingsFontPreviewCard(defaultUIFont, defaultMonoFont string) {
	c := ui.Current()
	t := c.Theme()
	a.settingsSectionCard("sec-font-preview", a.tr.T("settings.fonts.preview_title"), func() {
		uiFamily := strings.TrimSpace(a.settingsDlg.UIFontFamily)
		if uiFamily == "" {
			uiFamily = defaultUIFont
		}
		monoFamily := strings.TrimSpace(a.settingsDlg.MonoFontFamily)
		if monoFamily == "" {
			monoFamily = defaultMonoFont
		}
		uikit.Text(a.tr.T("settings.fonts.preview_ui")).Font(uiFamily).FontSize(a.settingsDlg.UIFontSize)
		// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(a.theme.ConsoleBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(2)), s.Gap(t.Space(0.75)), s.Background(a.theme.ConsoleBg), s.BorderWidth(1), s.BorderColor(a.theme.SubtleBorder), s.Radius(t.Radius)).Children(func() {
			uikit.Text("qpvuntsm  @  feat: refine desktop typography & layout").Font(monoFamily).FontSize(a.settingsDlg.MonoFontSize).Bold().TextColor(a.theme.SelectedAccent)
			uikit.Text("- base.FontSize = 13").Font(monoFamily).FontSize(a.settingsDlg.MonoFontSize).TextColor(a.theme.Deleted)
			uikit.Text("+ base.FontSize = cfg.UIFontSize // 0123456789").Font(monoFamily).FontSize(a.settingsDlg.MonoFontSize).TextColor(a.theme.Added)
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			if uikit.Button(c.Key("fonts-reset-btn"), a.tr.T("settings.fonts.reset"), uikit.ButtonOutline).Clicked() {
				a.settingsDlg.UIFontFamily = ""
				a.settingsDlg.UIFontSize = config.DefaultUIFontSize
				a.settingsDlg.MonoFontFamily = ""
				a.settingsDlg.MonoFontSize = config.DefaultMonoFontSize
				a.previewSettings()
			}
		})
	})
}

func (a *App) renderSettingsJujutsuTab() {
	// 1. 渲染 JJ 可执行文件路径与版本检测卡片。
	a.renderSettingsJJEnvCard()
	// 2. 渲染 JJ 用户/仓库级配置读写卡片。
	a.renderSettingsJJConfigCard()
	// 3. 渲染行为偏好、归属字段、默认克隆目录与性能上限卡片。
	a.renderSettingsJJBehaviorCard()
}

func (a *App) renderSettingsJJEnvCard() {
	c := ui.Current()
	t := c.Theme()
	a.settingsSectionCard("sec-jj-env", a.tr.T("settings.jj.env_section"), func() {
		uikit.Text(a.tr.T("dialog.settings.jj_binary")).FontSize(12).TextColor(s.Palette.TextMuted)
		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1.5)), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				uikit.TextBox(c.Key("settings-jj-bin"), &a.settingsDlg.JJBinary, uikit.TextBoxOptions{}).FillWidth()
			})
			if uikit.Button(c.Key("settings-jj-detect"), a.tr.T("settings.jj.detect"), uikit.ButtonSecondary).
				Disabled(a.settingsDlg.JJLoading).Clicked() {
				a.settingsDlg.LoadGen++
				a.loadSettingsDiagnostics()
			}
		})
		if a.settingsDlg.JJVersion != "" {
			uikit.Badge(a.settingsDlg.JJVersion, uikit.BadgeOptions{Tone: uikit.BadgeSuccess})
		} else if a.settingsDlg.JJErr != "" {
			uikit.Text(a.settingsDlg.JJErr).FontSize(12).TextColor(s.Palette.Danger)
		} else {
			uikit.Text(a.tr.T("settings.jj.version_unknown")).FontSize(12).TextColor(s.Palette.TextMuted)
		}
	})
}

func (a *App) renderSettingsJJConfigCard() {
	c := ui.Current()
	t := c.Theme()
	a.settingsSectionCard("sec-jj-cfg", a.tr.T("settings.jj.config_section"), func() {
		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1.5)), s.Align(s.Center)).Children(func() {
			uikit.Text(a.tr.T("settings.jj.scope")).FontSize(12).TextColor(s.Palette.TextMuted)
			for _, sc := range []struct {
				id, key string
				dis     bool
			}{
				{"user", "settings.jj.scope_user", false},
				{"repo", "settings.jj.scope_repo", a.activeProject() == nil},
			} {
				variant := uikit.ButtonOutline
				if a.settingsDlg.JJConfigScope == sc.id {
					variant = uikit.ButtonPrimary
				}
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				if uikit.Button(c.Key("jj-scope-"+sc.id), a.tr.T(sc.key), variant).
					Disabled(sc.dis).Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
					if a.settingsDlg.JJConfigScope != sc.id {
						a.settingsDlg.JJConfigScope = sc.id
						a.settingsDlg.LoadGen++
						a.loadSettingsDiagnostics()
					}
				}
			}
		})

		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
				uikit.Text(a.tr.T("settings.jj.user_name")).FontSize(12).TextColor(s.Palette.TextMuted)
				uikit.TextBox(c.Key("jj-cfg-name"), &a.settingsDlg.JJUserName, uikit.TextBoxOptions{}).FillWidth()
			})
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
				uikit.Text(a.tr.T("settings.jj.user_email")).FontSize(12).TextColor(s.Palette.TextMuted)
				uikit.TextBox(c.Key("jj-cfg-email"), &a.settingsDlg.JJUserEmail, uikit.TextBoxOptions{}).FillWidth()
			})
		})

		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
				uikit.Text(a.tr.T("settings.jj.diff_editor")).FontSize(12).TextColor(s.Palette.TextMuted)
				uikit.TextBox(c.Key("jj-cfg-diff-ed"), &a.settingsDlg.JJDiffEditor, uikit.TextBoxOptions{}).FillWidth()
			})
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
				uikit.Text(a.tr.T("settings.jj.merge_editor")).FontSize(12).TextColor(s.Palette.TextMuted)
				uikit.TextBox(c.Key("jj-cfg-merge-ed"), &a.settingsDlg.JJMergeEditor, uikit.TextBoxOptions{}).FillWidth()
			})
		})

		if a.settingsDlg.JJStatusMsg != "" {
			uikit.Text(a.settingsDlg.JJStatusMsg).FontSize(12).TextColor(s.Palette.Success)
		}

		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1.5)), s.Wrap(true)).Children(func() {
			if uikit.Button(c.Key("jj-cfg-apply"), a.tr.T("settings.jj.apply_config"), uikit.ButtonPrimary).
				Disabled(a.settingsDlg.JJLoading).Clicked() {
				a.applyJJConfigFromSettings()
			}
			cfgPath := strings.TrimSpace(a.settingsDlg.JJConfigPath)
			openDisabled := a.settingsDlg.JJLoading || cfgPath == ""
			openLabel := a.tr.T("settings.jj.open_config")
			if !openDisabled && !a.settingsDlg.JJConfigExists {
				openLabel = a.tr.T("settings.jj.create_config")
			}
			if uikit.Button(c.Key("jj-cfg-open"), openLabel, uikit.ButtonOutline).
				Disabled(openDisabled).Clicked() {
				if cfgPath == "" {
					a.pushToast(uikit.ToastError, "jj config path is unavailable")
					return
				}
				if _, err := os.Stat(cfgPath); errors.Is(err, os.ErrNotExist) {
					a.settingsDlg.JJConfigExists = false
					a.confirmDlg = ConfirmDialogState{Open: true, Title: a.tr.T("settings.jj.create_config_title"), Message: a.tr.T("settings.jj.create_config_msg"), OnConfirm: func() {
						if err := a.createJJConfigFile(); err != nil {
							a.pushToast(uikit.ToastError, err.Error())
							return
						}
						if err := a.execLaunchPath(cfgPath, false, true); err != nil {
							a.pushToast(uikit.ToastError, err.Error())
						}
					}}
					return
				}
				if err := a.execLaunchPath(cfgPath, false, true); err != nil {
					a.pushToast(uikit.ToastError, err.Error())
				}
			}
			if p := a.activeProject(); p != nil {
				if uikit.Button(c.Key("jj-cfg-doctor"), a.tr.T("settings.jj.open_doctor"), uikit.ButtonOutline).Clicked() {
					a.settingsDlg.Open = false
					p.DoctorUI.Open = true
					a.checkDoctor(p)
				}
			}
		})
	})
}

func (a *App) renderSettingsJJBehaviorCard() {
	c := ui.Current()
	t := c.Theme()
	a.settingsSectionCard("sec-jj-behavior", a.tr.T("settings.jj.behavior_section"), func() {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		chk := uikit.Checkbox(c.Key("settings-hide-git-refs"), &a.settingsDlg.HideGitTrackingRefs, a.tr.T("settings.jj.hide_git_refs"))
		if chk.Changed() {
			a.previewSettings()
		}
		revertChk := uikit.Checkbox(c.Key("settings-confirm-chunk-revert"), &a.settingsDlg.ConfirmChunkRevert, a.tr.T("settings.jj.confirm_chunk_revert"))
		if revertChk.Changed() {
			a.previewSettings()
		}

		uikit.Text(a.tr.T("settings.jj.annotate_fields")).FontSize(12).TextColor(s.Palette.TextMuted)
		annEnabled := 0
		for _, on := range []bool{a.settingsDlg.AnnotateShowChangeID, a.settingsDlg.AnnotateShowAuthor, a.settingsDlg.AnnotateShowTime} {
			if on {
				annEnabled++
			}
		}
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
			annCheck := func(key, labelKey string, val *bool) {
				cb := uikit.Checkbox(c.Key(key), val, a.tr.T(labelKey)).Disabled(*val && annEnabled <= 1)
				if cb.Changed() {
					a.previewSettings()
				}
			}
			annCheck("settings-ann-change-id", "diff.annotate.field_change_id", &a.settingsDlg.AnnotateShowChangeID)
			annCheck("settings-ann-author", "diff.annotate.field_author", &a.settingsDlg.AnnotateShowAuthor)
			annCheck("settings-ann-time", "diff.annotate.field_time", &a.settingsDlg.AnnotateShowTime)
		})

		uikit.Text(a.tr.T("dialog.settings.bm_mode")).FontSize(12).TextColor(s.Palette.TextMuted)
		bmSelTrigger, bmSel := uikit.Select(c.Key("settings-bm-mode-select"), &a.settingsDlg.BookmarkMode)
		bmLabel := func(v string) string {
			if v == "edit" {
				return a.tr.T("dialog.settings.bm_mode_edit")
			}
			return a.tr.T("dialog.settings.bm_mode_new")
		}
		bmSelTrigger.FillWidth().Children(func() {
			uikit.Text(bmLabel(a.settingsDlg.BookmarkMode)).SingleLine()
		})
		bmSel.Popup(func(_ ui.Element) {
			for _, v := range []string{"new", "edit"} {
				item := bmSel.Item(v)
				item.Children(func() { uikit.Text(bmLabel(v)).SingleLine() })
			}
		})

		uikit.Text(a.tr.T("settings.jj.clone_dir")).FontSize(12).TextColor(s.Palette.TextMuted)
		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1.5))).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				uikit.TextBox(c.Key("settings-clone-dir"), &a.settingsDlg.DefaultCloneDir, uikit.TextBoxOptions{}).FillWidth()
			})
			if uikit.Button(c.Key("settings-clone-browse"), a.tr.T("settings.jj.browse"), uikit.ButtonOutline).Clicked() {
				a.goBG(func() {
					dir, err := a.openDirDialog()
					a.postUI(func() {
						if err == nil && strings.TrimSpace(dir) != "" {
							a.settingsDlg.DefaultCloneDir = filepath.Clean(dir)
						}
					})
				})
			}
		})

		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
				uikit.Text(a.tr.T("dialog.settings.log_limit")).FontSize(12).TextColor(s.Palette.TextMuted)
				uikit.TextBox(c.Key("settings-log-limit"), &a.settingsDlg.LogLimitText, uikit.TextBoxOptions{}).FillWidth()
			})
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
				uikit.Text(a.tr.T("dialog.settings.remote_timeout")).FontSize(12).TextColor(s.Palette.TextMuted)
				uikit.TextBox(c.Key("settings-remote-timeout"), &a.settingsDlg.RemoteTimeoutTxt, uikit.TextBoxOptions{}).FillWidth()
			})
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
				uikit.Text(a.tr.T("settings.jj.max_preview_mb")).FontSize(12).TextColor(s.Palette.TextMuted)
				uikit.TextBox(c.Key("settings-max-preview"), &a.settingsDlg.MaxPreviewMBText, uikit.TextBoxOptions{}).FillWidth()
			})
		})
	})
}

func (a *App) renderSettingsIntegrationsTab() {
	c := ui.Current()
	t := c.Theme()

	a.settingsSectionCard("sec-int-gh", a.tr.T("settings.int.github_title"), func() {
		if a.settingsDlg.GHChecking {
			uikit.Text(a.tr.T("settings.int.gh_checking")).FontSize(12).TextColor(s.Palette.TextMuted)
		} else if a.settingsDlg.GHLogin != "" {
			uikit.Badge(a.tr.Tf("settings.int.gh_connected", a.settingsDlg.GHLogin), uikit.BadgeOptions{Tone: uikit.BadgeSuccess})
		} else {
			uikit.Text(a.tr.T("settings.int.gh_unavailable")).FontSize(12).TextColor(s.Palette.TextMuted)
		}
		if a.cfg.EncryptedGitHubPAT != "" && !a.settingsDlg.ClearPAT {
			uikit.Text(a.tr.T("settings.int.pat_saved")).FontSize(12).TextColor(s.Palette.Success)
		} else {
			uikit.Text(a.tr.T("settings.int.pat_empty")).FontSize(12).TextColor(s.Palette.TextMuted)
		}
		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1.5))).Children(func() {
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			if uikit.Button(c.Key("settings-open-gh"), a.tr.T("settings.int.open_import"), uikit.ButtonOutline).Clicked() {
				a.settingsDlg.Open = false
				a.importUI.open = true
			}
			if a.cfg.EncryptedGitHubPAT != "" && !a.settingsDlg.ClearPAT {
				if uikit.Button(c.Key("settings-clear-pat"), a.tr.T("settings.int.clear_pat"), uikit.ButtonOutline).TextColor(s.Palette.Danger).Clicked() {
					a.settingsDlg.ClearPAT = true
				}
			}
		})
	})

	a.settingsSectionCard("sec-int-safety", a.tr.T("settings.int.safety_title"), func() {
		uikit.Checkbox(c.Key("settings-review-guard"), &a.settingsDlg.ReviewGuardEnabled, a.tr.T("dialog.settings.review_guard"))
		uikit.Text(a.tr.T("review.git_store_help")).FontSize(12).TextColor(s.Palette.TextMuted).FillWidth()
		uikit.Text(a.tr.T("dialog.settings.self_aliases")).FontSize(12).TextColor(s.Palette.TextMuted)
		uikit.TextBox(c.Key("settings-self-aliases"), &a.settingsDlg.SelfAliasesText, uikit.TextBoxOptions{}).
			Placeholder(a.tr.T("dialog.settings.self_aliases_placeholder")).FillWidth()
		uikit.Text(a.tr.T("settings.int.safety_hint")).FontSize(12).TextColor(s.Palette.TextMuted)
	})

	a.settingsSectionCard("sec-int-terminal", a.tr.T("settings.int.terminal_title"), func() {
		uikit.Text(a.tr.T("settings.int.terminal_cmd")).FontSize(12).TextColor(s.Palette.TextMuted)
		uikit.TextBox(c.Key("settings-terminal-cmd"), &a.settingsDlg.TerminalCommand, uikit.TextBoxOptions{}).
			Placeholder(a.tr.T("settings.int.terminal_placeholder")).FillWidth()
		uikit.Text(a.tr.T("settings.int.terminal_hint")).FontSize(12).TextColor(s.Palette.TextMuted).FillWidth()
	})
}

func (a *App) renderSettingsShortcutsTab() {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("sec-shortcuts-wrap").Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(t.Space(2))).Children(func() {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		uikit.TextBox(c.Key("settings-shortcut-search"), &a.settingsDlg.ShortcutQuery, uikit.TextBoxOptions{
			LeadingIcon: icons.Search(),
		}).Placeholder(a.tr.T("settings.shortcuts.search")).FillWidth()

		type scGroup struct {
			titleKey string
			items    [][2]string
		}
		groups := []scGroup{
			{"settings.shortcuts.grp.nav", [][2]string{
				{"sc.view_log", shortcuts.alternate + " + 1"},
				{"sc.view_wc", shortcuts.alternate + " + 2"},
				{"sc.view_cmp", shortcuts.alternate + " + 3"},
				{"sc.view_ops", shortcuts.alternate + " + 4"},
				{"sc.view_files", shortcuts.alternate + " + 5"},
				{"sc.palette", shortcuts.primary + " + Shift + A / " + shortcuts.primary + " + P"},
				{"sc.settings", shortcuts.primary + " + ,"},
			}},
			{"settings.shortcuts.grp.log", [][2]string{
				{"sc.log_search", shortcuts.primary + " + F"},
				{"sc.prev_hunk", shortcuts.alternate + " + Up"},
				{"sc.next_hunk", shortcuts.alternate + " + Down"},
				{"sc.compare_sel", shortcuts.primary + " + D"},
				{"sc.merge_sel", strings.ReplaceAll(shortcuts.mergeLabel, "+", " + ")},
			}},
			{"settings.shortcuts.grp.jj", [][2]string{
				{"sc.focus_wc", shortcuts.primary + " + K"},
				{"sc.new_change", shortcuts.primary + " + N"},
				{"sc.undo", shortcuts.primary + " + Z"},
				{"sc.redo", shortcuts.primary + " + Y / " + shortcuts.primary + " + Shift + Z"},
			}},
			{"settings.shortcuts.grp.remote", [][2]string{
				{"sc.fetch", shortcuts.primary + " + T"},
				{"sc.push", shortcuts.primary + " + Shift + K"},
			}},
			{"settings.shortcuts.grp.files", [][2]string{
				{"sc.save_file", shortcuts.primary + " + S"},
				{"sc.refresh", "F5"},
			}},
		}

		query := strings.ToLower(strings.TrimSpace(a.settingsDlg.ShortcutQuery))
		keyQuery := strings.ReplaceAll(query, " ", "")
		matchedAny := false
		for _, grp := range groups {
			var filtered [][2]string
			for _, it := range grp.items {
				label := a.tr.T(it[0])
				if query == "" || strings.Contains(strings.ToLower(label), query) || strings.Contains(strings.ReplaceAll(strings.ToLower(it[1]), " ", ""), keyQuery) {
					filtered = append(filtered, it)
				}
			}
			if len(filtered) == 0 {
				continue
			}
			matchedAny = true
			a.settingsSectionCard("sc-grp-"+grp.titleKey, a.tr.T(grp.titleKey), func() {
				for _, it := range filtered {
					// TODO(mygo 1.0): .Padding(t.Space(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(0.5), 0), s.Align(s.Center)).Children(func() {
						uikit.Text(a.tr.T(it[0])).FontSize(12.5).Grow(1).MinWidth(0)
						// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Padding(2, 8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(a.theme.SubtleBorder), s.Radius(5)).Children(func() {
							uikit.Text(it[1]).Font(a.theme.MonoFont.Family).FontSize(11.5).TextColor(a.theme.SelectedAccent).SingleLine()
						})
					})
				}
			})
		}
		if !matchedAny {
			uikit.Text(a.tr.T("settings.shortcuts.empty")).TextColor(s.Palette.TextMuted)
		}
	})
}

func (a *App) localizeUpdateMirrorError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "must use HTTPS"):
		return a.tr.T("settings.update.mirror_err_https")
	case strings.Contains(msg, "credentials"):
		return a.tr.T("settings.update.mirror_err_userinfo")
	case strings.Contains(msg, "query parameters"):
		return a.tr.T("settings.update.mirror_err_query")
	default:
		return a.tr.T("settings.update.mirror_err_invalid")
	}
}

func (a *App) renderSettingsAboutTab() {
	c := ui.Current()
	// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	services := c.Services()
	// 1. 渲染自更新状态、自动检查偏好与镜像测速卡片。
	a.renderSettingsAboutUpdatesCard()
	// 2. 渲染应用简介、诊断信息与致谢卡片。
	a.renderSettingsAboutInfoCards(services)
}

func (a *App) renderSettingsAboutUpdatesCard() {
	c := ui.Current()
	t := c.Theme()
	a.settingsSectionCard("sec-about-updates", a.tr.T("settings.update.title"), func() {
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
			switch {
			case a.updateStatus.AvailableVersion != "":
				uikit.Badge(a.tr.Tf("settings.update.status_available", a.updateStatus.AvailableVersion), uikit.BadgeOptions{Tone: uikit.BadgeAccent})
			case !a.updateStatus.Enabled:
				uikit.Badge(a.tr.T("settings.update.status_dev"), uikit.BadgeOptions{Tone: uikit.BadgeNeutral})
			default:
				uikit.Badge(a.tr.T("settings.update.status_uptodate"), uikit.BadgeOptions{Tone: uikit.BadgeSuccess})
			}
			ui.Spacer()
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			if uikit.Button(c.Key("update-check-now"), a.tr.T("settings.update.check_now"), uikit.ButtonPrimary).
				Padding(t.Space(0.75), t.Space(2)).Clicked() {
				a.checkForUpdates()
			}
		})

		lastCheckText := a.tr.T("settings.update.last_check_never")
		if !a.updateStatus.LastCheck.IsZero() {
			lastCheckText = a.tr.Tf("settings.update.last_check", a.updateStatus.LastCheck.Local().Format("2006-01-02 15:04"))
		}
		uikit.Text(lastCheckText).FontSize(12).TextColor(s.Palette.TextMuted)
		if !a.updateStatus.Enabled {
			uikit.Text(a.tr.T("settings.update.dev_hint")).FontSize(11.5).TextColor(s.Palette.TextMuted)
		}

		// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true)).Children(func() {
			cbCheck := uikit.Checkbox(c.Key("update-auto-check"), &a.settingsDlg.UpdateAutoCheck, a.tr.T("settings.update.auto_check")).
				Disabled(!a.updateStatus.Enabled)
			if cbCheck.Changed() {
				a.settingsDlg.UpdatePrefsDirty = true
			}
			cbDownload := uikit.Checkbox(c.Key("update-auto-download"), &a.settingsDlg.UpdateAutoDownload, a.tr.T("settings.update.auto_download")).
				Disabled(!a.updateStatus.Enabled)
			if cbDownload.Changed() {
				a.settingsDlg.UpdatePrefsDirty = true
			}
		})

		// TODO(mygo 1.0): .Background(a.theme.PanelDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.theme.PanelDivider))
		a.renderSettingsUpdateMirrorsSection()
	})
}

func (a *App) renderSettingsUpdateMirrorsSection() {
	c := ui.Current()
	t := c.Theme()
	presets := config.BuiltInUpdateMirrors()
	activeLabel := func(raw string) string {
		if raw == "" {
			return ""
		}
		if strings.EqualFold(raw, config.UpdateMirrorDirect) {
			return a.tr.T("settings.update.mirror_preset_direct")
		}
		for _, p := range presets {
			if strings.EqualFold(raw, p.URL) {
				return p.Label
			}
		}
		return raw
	}

	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
		uikit.Text(a.tr.T("settings.update.mirror_title")).Bold().FontSize(12.5)
		if lbl := activeLabel(a.updateStatus.ActiveMirror); lbl != "" {
			uikit.Text(a.tr.Tf("settings.update.mirror_active", lbl)).FontSize(11.5).TextColor(s.Palette.TextMuted)
		}
		ui.Spacer()
		probeLabel := a.tr.T("settings.update.mirror_probe_btn")
		if a.updateProbing {
			probeLabel = a.tr.T("settings.update.mirror_probing")
		}
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		if uikit.Button(c.Key("update-probe-mirrors"), probeLabel, uikit.ButtonOutline).
			Padding(t.Space(0.5), t.Space(1.5)).
			Disabled(a.updateProbing || a.onProbeUpdateMirrors == nil).Clicked() {
			a.startUpdateMirrorProbe()
		}
	})

	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("update-mirror-presets").Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Wrap(true)).Children(func() {
		presetBtn := func(key, label, targetVal, customVal string, active bool) {
			variant := uikit.ButtonOutline
			if active {
				variant = uikit.ButtonPrimary
			}
			if uikit.Button(c.Key("update-preset-"+key), label, variant).
				Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
				a.settingsDlg.UpdateMirror = targetVal
				a.settingsDlg.UpdateCustomMirror = customVal
				a.settingsDlg.UpdateMirrorErr = ""
			}
		}
		presetBtn("auto", a.tr.T("settings.update.mirror_preset_auto"), config.UpdateMirrorAuto, "", a.settingsDlg.UpdateMirror == config.UpdateMirrorAuto)
		for _, pr := range presets {
			presetBtn(pr.ID, pr.Label, pr.URL, pr.URL, strings.EqualFold(a.settingsDlg.UpdateMirror, pr.URL))
		}
		presetBtn("direct", a.tr.T("settings.update.mirror_preset_direct"), config.UpdateMirrorDirect, "", a.settingsDlg.UpdateMirror == config.UpdateMirrorDirect)
	})

	probeByURL := make(map[string]UpdateMirrorProbe, len(a.updateStatus.ProbeResults))
	for _, r := range a.updateStatus.ProbeResults {
		probeByURL[strings.ToLower(r.URL)] = r
	}
	// TODO(mygo 1.0): .Gap(t.Space(1.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("update-probe-cards").Style(s.Width(s.Fill), s.Gap(t.Space(1.25))).Children(func() {
		for _, pr := range presets {
			r, hasProbe := probeByURL[strings.ToLower(pr.URL)]
			isSelected := strings.EqualFold(a.updateStatus.ActiveMirror, pr.URL)
			border := a.theme.SubtleBorder
			if isSelected {
				border = s.Palette.Accent
			}
			statusText := a.tr.T("settings.update.mirror_probe_pending")
			statusColor := s.Palette.TextMuted
			if hasProbe {
				if r.Error != "" {
					statusText = a.tr.T("settings.update.mirror_probe_failed")
					statusColor = s.Palette.Danger
				} else {
					statusText = a.tr.Tf("settings.update.mirror_probe_ms", r.LatencyMS)
					statusColor = s.Palette.Success
				}
			}
			// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(0.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Key("update-probe-card-"+pr.ID).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(t.Space(1), t.Space(1.5)), s.Gap(t.Space(0.25)), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(border), s.Radius(t.Radius)).Children(func() {
				nameEl := uikit.Text(pr.Label).FontSize(11.5).SingleLine().Ellipsis("…")
				if isSelected {
					nameEl.Bold()
				}
				uikit.Text(statusText).Font(a.theme.MonoFont.Family).FontSize(11).TextColor(statusColor).SingleLine()
			})
		}
	})

	uikit.Text(a.tr.T("settings.update.mirror_custom_label")).FontSize(12).TextColor(s.Palette.TextMuted)
	// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1.5)), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			inp := uikit.TextBox(c.Key("update-mirror-custom"), &a.settingsDlg.UpdateCustomMirror, uikit.TextBoxOptions{}).
				Placeholder(a.tr.T("settings.update.mirror_custom_placeholder")).FillWidth()
			if inp.Changed() {
				trimmed := strings.TrimSpace(a.settingsDlg.UpdateCustomMirror)
				if trimmed == "" {
					a.settingsDlg.UpdateMirror = config.UpdateMirrorDirect
				} else {
					a.settingsDlg.UpdateMirror = trimmed
				}
				a.settingsDlg.UpdateMirrorErr = ""
			}
		})
		if uikit.Button(c.Key("update-mirror-reset"), a.tr.T("settings.update.mirror_reset"), uikit.ButtonOutline).
			Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
			a.settingsDlg.UpdateMirror = config.UpdateMirrorAuto
			a.settingsDlg.UpdateCustomMirror = ""
			a.settingsDlg.UpdateFallbackDirect = true
			a.settingsDlg.UpdateMirrorErr = ""
		}
	})
	if a.settingsDlg.UpdateMirrorErr != "" {
		uikit.Text(a.settingsDlg.UpdateMirrorErr).FontSize(12).TextColor(s.Palette.Danger)
	}

	uikit.Checkbox(c.Key("update-fallback-direct"), &a.settingsDlg.UpdateFallbackDirect, a.tr.T("settings.update.mirror_fallback"))
	uikit.Text(a.tr.T("settings.update.security_note")).FontSize(11.5).TextColor(s.Palette.TextMuted)
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
func (a *App) renderSettingsAboutInfoCards(services ui.Services) {
	c := ui.Current()
	t := c.Theme()
	a.settingsSectionCard("sec-about-hero", "", func() {
		// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.Center)).Children(func() {
			a.renderAppLogo(56)
			// TODO(mygo 1.0): .Gap(t.Space(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(0.5))).Children(func() {
				uikit.Text("jjgo").Bold().FontSize(18)
				uikit.Text(a.tr.T("app.tagline")).TextColor(s.Palette.TextMuted).FontSize(12.5)
				uikit.Badge("v"+a.appVersion, uikit.BadgeOptions{Tone: uikit.BadgeAccent})
			})
		})
	})

	dataDir := a.dataDir
	jjVer := a.settingsDlg.JJVersion
	if jjVer == "" {
		jjVer = a.cfg.JJBinary
	}

	a.settingsSectionCard("sec-about-diag", a.tr.T("settings.about.diag_title"), func() {
		row := func(label, val string) {
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
				uikit.Text(label).FontSize(12).TextColor(s.Palette.TextMuted).Width(150)
				uikit.Text(val).Font(a.theme.MonoFont.Family).FontSize(12).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
			})
		}
		row(a.tr.T("settings.about.app_version"), a.appVersion)
		row(a.tr.T("settings.about.go_version"), runtime.Version())
		row(a.tr.T("settings.about.jj_version"), jjVer)
		if dataDir != "" {
			row(a.tr.T("settings.about.data_dir"), dataDir)
		}

		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1.5))).Children(func() {
			if dataDir != "" {
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				if uikit.Button(c.Key("about-open-data"), a.tr.T("settings.about.open_data"), uikit.ButtonOutline).Clicked() {
					if err := a.execLaunchPath(dataDir, true, false); err != nil {
						a.pushToast(uikit.ToastError, err.Error())
					}
				}
			}
			if uikit.Button(c.Key("about-copy-diag"), a.tr.T("settings.about.copy_diag"), uikit.ButtonSecondary).Clicked() {
				diag := fmt.Sprintf("jjgo: %s\nGo: %s\nOS/Arch: %s/%s\njj: %s\nDataDir: %s",
					a.appVersion, runtime.Version(), runtime.GOOS, runtime.GOARCH, jjVer, dataDir)
				services.WriteClipboard(diag)
				a.pushToast(uikit.ToastSuccess, a.tr.T("toast.copied"))
			}
		})
	})

	a.settingsSectionCard("sec-about-credits", a.tr.T("settings.about.credits_title"), func() {
		uikit.Text(a.tr.T("settings.about.credits_body")).FontSize(12.5).TextColor(s.Palette.TextMuted)
	})
}
