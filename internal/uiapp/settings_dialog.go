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

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/config"
	gh "jjgo/internal/github"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/theme"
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
	LoadGen       uint64
	JJVersion     string
	JJConfigScope string // "user" 或 "repo"
	JJUserName    string
	JJUserEmail   string
	JJDiffEditor  string
	JJMergeEditor string
	JJLoaded       jj.JJConfigSnapshot
	JJConfigPath   string
	JJConfigExists bool
	JJLoading      bool
	JJStatusMsg   string
	JJErr         string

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
		a.pushToast(components.ToastError, a.tr.Tf("status.config_load_failed", a.configLoadError))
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
			a.pushToast(components.ToastError, err.Error())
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
	a.pushToast(components.ToastSuccess, msg)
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
			a.pushToast(components.ToastSuccess, msg)
			if p := a.activeProject(); p != nil {
				a.checkDoctor(p)
			}
		})
	})
}

func (a *App) renderSettingsDialog(c *ui.Context) {
	title := a.tr.T("dialog.settings.title")
	components.Dialog(c.Key("settings-dialog"), &a.settingsDlg.Open, components.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Width(820).Height(560).Padding(0).Gap(0).Radius(panelRadius + 2).Clip()

		ui.Row(c).Fill().Children(func() {
			// 1. 渲染左侧导航栏。
			a.renderSettingsNavRail(c, title)
			ui.Box(c).Width(1).FillHeight().Background(a.theme.PanelDivider)
			// 2. 渲染右侧内容列（页头、滚动标签内容与底部取消/保存栏）。
			a.renderSettingsBodyColumn(c)
		})
	})

	// 3. 若弹窗未保存即关闭（如 Escape），必须在此处回滚实时预览快照。
	if a.settingsDlg.WasOpen && !a.settingsDlg.Open && !a.settingsDlg.Saved {
		a.revertSettingsPreview()
	}
	a.settingsDlg.WasOpen = a.settingsDlg.Open
}

func (a *App) renderSettingsNavRail(c *ui.Context, title string) {
	t := c.Theme()
	ui.Column(c.Key("settings-nav-rail")).Width(198).FillHeight().Background(a.theme.SidebarBg).Padding(t.Space(3), t.Space(2)).Gap(t.Space(2)).Children(func() {
		ui.Row(c).Padding(t.Space(0.5), t.Space(1.5)).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			a.renderAppLogo(c, 22)
			ui.Column(c).Gap(0).Children(func() {
				components.Text(c, title).Bold().FontSize(14).SingleLine()
				components.Text(c, "jjgo v"+a.appVersion).FontSize(11).TextColor(t.TextMuted).SingleLine()
			})
		})
		ui.Box(c).FillWidth().Height(1).Background(a.theme.PanelDivider)

		navItem := func(tab SettingsTab, key string, icon *ui.SVG) {
			active := a.settingsDlg.Tab == tab
			variant := components.ButtonGhost
			if active {
				variant = components.ButtonToolbar
			}
			btn := components.Button(c.Key("settings-nav-"+key), "", variant).
				FillWidth().Height(34).Padding(0, t.Space(2)).Radius(t.Radius).
				Label(a.tr.T("settings.tab." + key)).
				Children(func() {
					ui.Row(c).FillWidth().Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
						clr := t.TextMuted
						if active {
							clr = t.Accent
						}
						components.Icon(c, icon).Size(15, 15).TextColor(clr)
						el := components.Text(c, a.tr.T("settings.tab."+key)).FontSize(13).SingleLine()
						if active {
							el.Bold()
						} else {
							el.TextColor(t.TextMuted)
						}
						if tab == SettingsTabAbout && a.updateStatus.AvailableVersion != "" {
							ui.Spacer(c)
							ui.Box(c).Size(7, 7).Radius(4).Background(t.Accent)
						}
					})
				})
			btn.OnClick(func() {
				a.settingsDlg.Tab = tab
				a.settingsDlg.Scroll.Y = 0
			})
		}

		ui.Column(c).FillWidth().Gap(t.Space(0.75)).Children(func() {
			navItem(SettingsTabAppearance, "appearance", lucide.Palette())
			navItem(SettingsTabFonts, "fonts", lucide.Type())
			navItem(SettingsTabJujutsu, "jujutsu", lucide.GitBranch())
			navItem(SettingsTabIntegrations, "integrations", lucide.ShieldCheck())
			navItem(SettingsTabShortcuts, "shortcuts", lucide.Keyboard())
			navItem(SettingsTabAbout, "about", lucide.Info())
		})
	})
}

func (a *App) renderSettingsBodyColumn(c *ui.Context) {
	t := c.Theme()
	ui.Column(c.Key("settings-body-col")).Grow(1).MinWidth(0).FillHeight().Background(t.Background).Children(func() {
		a.renderSettingsTabHeader(c)
		ui.Box(c).FillWidth().Height(1).Background(a.theme.PanelDivider)

		ui.Scroll(c.Key("settings-scroll-body")).TrackScroll(&a.settingsDlg.Scroll).Grow(1).Basis(0).MinHeight(0).FillWidth().Padding(t.Space(3)).Gap(t.Space(2.5)).Children(func() {
			switch a.settingsDlg.Tab {
			case SettingsTabFonts:
				a.renderSettingsFontsTab(c)
			case SettingsTabJujutsu:
				a.renderSettingsJujutsuTab(c)
			case SettingsTabIntegrations:
				a.renderSettingsIntegrationsTab(c)
			case SettingsTabShortcuts:
				a.renderSettingsShortcutsTab(c)
			case SettingsTabAbout:
				a.renderSettingsAboutTab(c)
			default:
				a.renderSettingsAppearanceTab(c)
			}
		})

		ui.Box(c).FillWidth().Height(1).Background(a.theme.PanelDivider)
		ui.Row(c.Key("settings-footer")).FillWidth().Padding(t.Space(2), t.Space(3)).Gap(t.Space(2)).AlignItems(ui.Center).Background(t.Surface).Children(func() {
			ui.Spacer(c)
			if components.Button(c.Key("settings-cancel-btn"), a.tr.T("dialog.cancel"), components.ButtonSecondary).Clicked() {
				a.revertSettingsPreview()
				a.settingsDlg.Open = false
			}
			if components.Button(c.Key("settings-save-btn"), a.tr.T("dialog.save"), components.ButtonPrimary).Clicked() {
				if a.applySettings() {
					a.settingsDlg.Open = false
				}
			}
		})
	})
}

func (a *App) renderSettingsTabHeader(c *ui.Context) {
	t := c.Theme()
	key := "appearance"
	icon := lucide.Palette()
	switch a.settingsDlg.Tab {
	case SettingsTabFonts:
		key, icon = "fonts", lucide.Type()
	case SettingsTabJujutsu:
		key, icon = "jujutsu", lucide.GitBranch()
	case SettingsTabIntegrations:
		key, icon = "integrations", lucide.ShieldCheck()
	case SettingsTabShortcuts:
		key, icon = "shortcuts", lucide.Keyboard()
	case SettingsTabAbout:
		key, icon = "about", lucide.Info()
	}
	ui.Row(c).FillWidth().Padding(t.Space(2.5), t.Space(3)).Gap(t.Space(2)).AlignItems(ui.Center).Background(t.Surface).Children(func() {
		components.Icon(c, icon).Size(17, 17).TextColor(a.theme.SelectedAccent)
		ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(0.25)).Children(func() {
			components.Text(c, a.tr.T("settings.tab."+key)).Bold().FontSize(15).SingleLine()
			components.Text(c, a.tr.T("settings.tab."+key+"_desc")).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
		})
	})
}

func (a *App) settingsSectionCard(c *ui.Context, key, title string, body func()) {
	t := c.Theme()
	ui.Column(c.Key(key)).FillWidth().Shrink(0).Padding(t.Space(2.5)).Gap(t.Space(2)).
		Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(t.Radius).Children(func() {
		if title != "" {
			components.Text(c, title).Bold().FontSize(13)
		}
		body()
	})
}

func (a *App) renderSettingsAppearanceTab(c *ui.Context) {
	// 1. 渲染主题预设卡片与 Liquid Glass 窗口材质选项。
	a.renderSettingsThemeCard(c)
	// 2. 渲染语言、界面缩放、行密度与默认 Diff 布局选项。
	a.renderSettingsLocaleScaleCard(c)
}

func (a *App) renderSettingsThemeCard(c *ui.Context) {
	t := c.Theme()
	a.settingsSectionCard(c, "sec-theme", a.tr.T("dialog.settings.theme"), func() {
		presets := theme.Presets()
		for row := 0; row < len(presets); row += 3 {
			ui.Row(c).FillWidth().Gap(t.Space(1.25)).Children(func() {
				for col := 0; col < 3; col++ {
					idx := row + col
					if idx >= len(presets) {
						ui.Box(c).Grow(1).Basis(0)
						continue
					}
					a.renderSettingsThemePresetCard(c, presets[idx])
				}
			})
		}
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
			ui.Box(c).FillWidth().Height(1).Background(a.theme.PanelDivider)
			components.Text(c, a.tr.T("settings.appearance.backdrop")).FontSize(12).TextColor(t.TextMuted)
			ui.Row(c.Key("settings-backdrop-row")).FillWidth().Gap(t.Space(1)).Wrap().Children(func() {
				for _, opt := range backdropOptions {
					variant := components.ButtonOutline
					if opt.id == selected {
						variant = components.ButtonPrimary
					}
					if components.Button(c.Key("backdrop-"+opt.id), a.tr.T(opt.key), variant).Padding(t.Space(0.75), t.Space(1.75)).Clicked() {
						a.settingsDlg.WindowBackdrop = opt.id
						a.previewSettings()
					}
				}
			})
			components.Text(c, a.tr.T(backdropHint)).FontSize(11.5).TextColor(t.TextMuted)
		}
	})
}

func (a *App) renderSettingsThemePresetCard(c *ui.Context, pr theme.PresetInfo) {
	t := c.Theme()
	selected := a.settingsDlg.ThemeID == pr.ID
	cardBorder := a.theme.SubtleBorder
	if selected {
		cardBorder = t.Accent
	}
	btn := components.Button(c.Key("theme-card-"+pr.ID), "", components.ButtonGhost).
		Grow(1).Basis(0).Padding(t.Space(1.25), t.Space(1.5)).Radius(t.Radius).
		Background(t.Background).Border(1, cardBorder).
		Children(func() {
			ui.Row(c).FillWidth().Gap(t.Space(1.25)).AlignItems(ui.Center).Children(func() {
				// 迷你色板预览：跟随系统的主题采用左浅右深双色块，避免与固定浅色/深色混淆
				if theme.FollowsSystem(pr.ID) {
					lightBg, lightSurf, lightAcc, _ := theme.PresetPreview(pr.ID, false)
					darkBg, darkSurf, darkAcc, _ := theme.PresetPreview(pr.ID, true)
					ui.Row(c).Size(33, 20).Shrink(0).Border(1, a.theme.SubtleBorder).Radius(4).Clip().Children(func() {
						ui.Row(c).Grow(1).Basis(0).FillHeight().Background(lightBg).Padding(2.5, 2).Gap(1.5).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							ui.Box(c).Size(6, 13).Radius(2).Background(lightSurf)
							ui.Box(c).Size(4, 13).Radius(2).Background(lightAcc)
						})
						ui.Row(c).Grow(1).Basis(0).FillHeight().Background(darkBg).Padding(2.5, 2).Gap(1.5).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							ui.Box(c).Size(6, 13).Radius(2).Background(darkSurf)
							ui.Box(c).Size(4, 13).Radius(2).Background(darkAcc)
						})
					})
				} else {
					bg, surf, acc, txt := theme.PresetPreview(pr.ID, false)
					ui.Row(c).Size(33, 20).Shrink(0).Padding(2.5).Gap(2).Background(bg).Border(1, a.theme.SubtleBorder).Radius(4).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Box(c).Size(9, 13).Radius(2).Background(surf)
						ui.Box(c).Size(9, 13).Radius(2).Background(acc)
						ui.Box(c).Size(4, 13).Radius(2).Background(txt)
					})
				}
				el := components.Text(c, a.tr.T(pr.LabelKey)).FontSize(12).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
				if selected {
					el.Bold()
					components.Icon(c, lucide.Check()).Size(13, 13).TextColor(a.theme.SelectedAccent)
				}
			})
		})
	if btn.Clicked() {
		a.settingsDlg.ThemeID = pr.ID
		a.previewSettings()
	}
}

func (a *App) renderSettingsLocaleScaleCard(c *ui.Context) {
	t := c.Theme()
	a.settingsSectionCard(c, "sec-locale-scale", a.tr.T("dialog.settings.locale"), func() {
		locSel := components.Select(c.Key("settings-locale-select"), &a.settingsDlg.Locale)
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
		locSel.Trigger.FillWidth().Children(func() {
			components.Text(c, locLabel(a.settingsDlg.Locale)).SingleLine()
		})
		locSel.Popup(func(_ ui.Element) {
			for _, v := range []string{"", i18n.LocaleZhHans, i18n.LocaleEn} {
				item := locSel.Item(v)
				item.Children(func() { components.Text(c, locLabel(v)).SingleLine() })
			}
		})

		ui.Box(c).FillWidth().Height(1).Background(a.theme.PanelDivider)

		// 界面缩放
		components.Text(c, a.tr.T("settings.appearance.zoom")).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().Gap(t.Space(1)).Wrap().Children(func() {
			for _, z := range []float32{0.85, 0.90, 1.00, 1.10, 1.25} {
				zoom := z
				active := a.settingsDlg.UIZoom >= zoom-0.02 && a.settingsDlg.UIZoom <= zoom+0.02
				variant := components.ButtonOutline
				if active {
					variant = components.ButtonPrimary
				}
				label := fmt.Sprintf("%d%%", int(zoom*100+0.5))
				if components.Button(c.Key("zoom-"+label), label, variant).Padding(t.Space(0.75), t.Space(1.75)).Clicked() {
					a.settingsDlg.UIZoom = zoom
					a.previewSettings()
				}
			}
		})

		// 行密度
		components.Text(c, a.tr.T("settings.appearance.density")).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().Gap(t.Space(1)).Children(func() {
			for _, d := range []struct{ id, key string }{
				{"compact", "settings.appearance.density_compact"},
				{"comfortable", "settings.appearance.density_comfortable"},
				{"spacious", "settings.appearance.density_spacious"},
			} {
				variant := components.ButtonOutline
				if a.settingsDlg.RowDensity == d.id {
					variant = components.ButtonPrimary
				}
				if components.Button(c.Key("density-"+d.id), a.tr.T(d.key), variant).Padding(t.Space(0.75), t.Space(1.75)).Clicked() {
					a.settingsDlg.RowDensity = d.id
					a.previewSettings()
				}
			}
		})

		// 默认 Diff 布局
		components.Text(c, a.tr.T("settings.appearance.diff_layout")).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().Gap(t.Space(1)).Children(func() {
			for _, l := range []struct{ id, key string }{
				{"split", "diff.layout.split"},
				{"unified", "diff.layout.unified"},
			} {
				variant := components.ButtonOutline
				if a.settingsDlg.DefaultDiffLayout == l.id {
					variant = components.ButtonPrimary
				}
				if components.Button(c.Key("diff-def-"+l.id), a.tr.T(l.key), variant).Padding(t.Space(0.75), t.Space(1.75)).Clicked() {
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

func (a *App) renderSettingsFontsTab(c *ui.Context) {
	baseTheme := theme.Resolve(a.settingsDlg.ThemeID, a.theme.Dark)
	defaultUIFont := baseTheme.UI.Font
	defaultMonoFont := baseTheme.MonoFont.Family

	// 1. 渲染界面字体配置卡片。
	a.renderSettingsFontCard(c, &settingsFontCardSpec{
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
	a.renderSettingsFontCard(c, &settingsFontCardSpec{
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
	a.renderSettingsFontPreviewCard(c, defaultUIFont, defaultMonoFont)
}

func (a *App) renderSettingsFontCard(c *ui.Context, spec *settingsFontCardSpec) {
	t := c.Theme()
	a.settingsSectionCard(c, spec.cardKey, a.tr.T(spec.titleKey), func() {
		components.Text(c, a.tr.T("settings.fonts.family")).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().Gap(t.Space(1)).Wrap().Children(func() {
			for _, preset := range spec.presets {
				current := strings.TrimSpace(*spec.family)
				variant := components.ButtonOutline
				if current == preset.val {
					variant = components.ButtonPrimary
				}
				if components.Button(c.Key(spec.presetKey+preset.label), preset.label, variant).Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
					*spec.family = preset.val
					a.previewSettings()
				}
			}
		})
		ui.Row(c).FillWidth().Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				inp := components.TextBox(c.Key(spec.inputKey), spec.family, components.TextBoxOptions{}).
					Placeholder(spec.defaultFont).FillWidth()
				if inp.Changed() {
					a.previewSettings()
				}
			})
			ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
				components.Text(c, a.tr.T("settings.fonts.size")).FontSize(12).TextColor(t.TextMuted)
				if components.Button(c.Key(spec.decKey), "-", components.ButtonOutline).Size(26, 26).Padding(0).Center().
					Disabled(*spec.size <= spec.minSize).Clicked() {
					*spec.size = max(spec.minSize, *spec.size-0.5)
					a.previewSettings()
				}
				components.Text(c, fmt.Sprintf("%.1f", *spec.size)).Font(a.theme.MonoFont.Family).Width(36)
				if components.Button(c.Key(spec.incKey), "+", components.ButtonOutline).Size(26, 26).Padding(0).Center().
					Disabled(*spec.size >= spec.maxSize).Clicked() {
					*spec.size = min(spec.maxSize, *spec.size+0.5)
					a.previewSettings()
				}
			})
		})
	})
}

func (a *App) renderSettingsFontPreviewCard(c *ui.Context, defaultUIFont, defaultMonoFont string) {
	t := c.Theme()
	a.settingsSectionCard(c, "sec-font-preview", a.tr.T("settings.fonts.preview_title"), func() {
		uiFamily := strings.TrimSpace(a.settingsDlg.UIFontFamily)
		if uiFamily == "" {
			uiFamily = defaultUIFont
		}
		monoFamily := strings.TrimSpace(a.settingsDlg.MonoFontFamily)
		if monoFamily == "" {
			monoFamily = defaultMonoFont
		}
		components.Text(c, a.tr.T("settings.fonts.preview_ui")).Font(uiFamily).FontSize(a.settingsDlg.UIFontSize)
		ui.Column(c).FillWidth().Padding(t.Space(2)).Gap(t.Space(0.75)).Background(a.theme.ConsoleBg).Border(1, a.theme.SubtleBorder).Radius(t.Radius).Children(func() {
			components.Text(c, "qpvuntsm  @  feat: refine desktop typography & layout").Font(monoFamily).FontSize(a.settingsDlg.MonoFontSize).Bold().TextColor(a.theme.SelectedAccent)
			components.Text(c, "- base.FontSize = 13").Font(monoFamily).FontSize(a.settingsDlg.MonoFontSize).TextColor(a.theme.Deleted)
			components.Text(c, "+ base.FontSize = cfg.UIFontSize // 0123456789").Font(monoFamily).FontSize(a.settingsDlg.MonoFontSize).TextColor(a.theme.Added)
		})
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			if components.Button(c.Key("fonts-reset-btn"), a.tr.T("settings.fonts.reset"), components.ButtonOutline).Clicked() {
				a.settingsDlg.UIFontFamily = ""
				a.settingsDlg.UIFontSize = config.DefaultUIFontSize
				a.settingsDlg.MonoFontFamily = ""
				a.settingsDlg.MonoFontSize = config.DefaultMonoFontSize
				a.previewSettings()
			}
		})
	})
}

func (a *App) renderSettingsJujutsuTab(c *ui.Context) {
	// 1. 渲染 JJ 可执行文件路径与版本检测卡片。
	a.renderSettingsJJEnvCard(c)
	// 2. 渲染 JJ 用户/仓库级配置读写卡片。
	a.renderSettingsJJConfigCard(c)
	// 3. 渲染行为偏好、归属字段、默认克隆目录与性能上限卡片。
	a.renderSettingsJJBehaviorCard(c)
}

func (a *App) renderSettingsJJEnvCard(c *ui.Context) {
	t := c.Theme()
	a.settingsSectionCard(c, "sec-jj-env", a.tr.T("settings.jj.env_section"), func() {
		components.Text(c, a.tr.T("dialog.settings.jj_binary")).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				components.TextBox(c.Key("settings-jj-bin"), &a.settingsDlg.JJBinary, components.TextBoxOptions{}).FillWidth()
			})
			if components.Button(c.Key("settings-jj-detect"), a.tr.T("settings.jj.detect"), components.ButtonSecondary).
				Disabled(a.settingsDlg.JJLoading).Clicked() {
				a.settingsDlg.LoadGen++
				a.loadSettingsDiagnostics()
			}
		})
		if a.settingsDlg.JJVersion != "" {
			components.Badge(c, a.settingsDlg.JJVersion, components.BadgeOptions{Tone: components.BadgeSuccess})
		} else if a.settingsDlg.JJErr != "" {
			components.Text(c, a.settingsDlg.JJErr).FontSize(12).TextColor(t.Danger)
		} else {
			components.Text(c, a.tr.T("settings.jj.version_unknown")).FontSize(12).TextColor(t.TextMuted)
		}
	})
}

func (a *App) renderSettingsJJConfigCard(c *ui.Context) {
	t := c.Theme()
	a.settingsSectionCard(c, "sec-jj-cfg", a.tr.T("settings.jj.config_section"), func() {
		ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
			components.Text(c, a.tr.T("settings.jj.scope")).FontSize(12).TextColor(t.TextMuted)
			for _, sc := range []struct {
				id, key string
				dis     bool
			}{
				{"user", "settings.jj.scope_user", false},
				{"repo", "settings.jj.scope_repo", a.activeProject() == nil},
			} {
				variant := components.ButtonOutline
				if a.settingsDlg.JJConfigScope == sc.id {
					variant = components.ButtonPrimary
				}
				if components.Button(c.Key("jj-scope-"+sc.id), a.tr.T(sc.key), variant).
					Disabled(sc.dis).Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
					if a.settingsDlg.JJConfigScope != sc.id {
						a.settingsDlg.JJConfigScope = sc.id
						a.settingsDlg.LoadGen++
						a.loadSettingsDiagnostics()
					}
				}
			}
		})

		ui.Row(c).FillWidth().Gap(t.Space(2)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, a.tr.T("settings.jj.user_name")).FontSize(12).TextColor(t.TextMuted)
				components.TextBox(c.Key("jj-cfg-name"), &a.settingsDlg.JJUserName, components.TextBoxOptions{}).FillWidth()
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, a.tr.T("settings.jj.user_email")).FontSize(12).TextColor(t.TextMuted)
				components.TextBox(c.Key("jj-cfg-email"), &a.settingsDlg.JJUserEmail, components.TextBoxOptions{}).FillWidth()
			})
		})

		ui.Row(c).FillWidth().Gap(t.Space(2)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, a.tr.T("settings.jj.diff_editor")).FontSize(12).TextColor(t.TextMuted)
				components.TextBox(c.Key("jj-cfg-diff-ed"), &a.settingsDlg.JJDiffEditor, components.TextBoxOptions{}).FillWidth()
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, a.tr.T("settings.jj.merge_editor")).FontSize(12).TextColor(t.TextMuted)
				components.TextBox(c.Key("jj-cfg-merge-ed"), &a.settingsDlg.JJMergeEditor, components.TextBoxOptions{}).FillWidth()
			})
		})

		if a.settingsDlg.JJStatusMsg != "" {
			components.Text(c, a.settingsDlg.JJStatusMsg).FontSize(12).TextColor(t.Success)
		}

		ui.Row(c).FillWidth().Gap(t.Space(1.5)).Wrap().Children(func() {
			if components.Button(c.Key("jj-cfg-apply"), a.tr.T("settings.jj.apply_config"), components.ButtonPrimary).
				Disabled(a.settingsDlg.JJLoading).Clicked() {
				a.applyJJConfigFromSettings()
			}
			cfgPath := strings.TrimSpace(a.settingsDlg.JJConfigPath)
			openDisabled := a.settingsDlg.JJLoading || cfgPath == ""
			openLabel := a.tr.T("settings.jj.open_config")
			if !openDisabled && !a.settingsDlg.JJConfigExists {
				openLabel = a.tr.T("settings.jj.create_config")
			}
			if components.Button(c.Key("jj-cfg-open"), openLabel, components.ButtonOutline).
				Disabled(openDisabled).Clicked() {
				if cfgPath == "" {
					a.pushToast(components.ToastError, "jj config path is unavailable")
					return
				}
				if _, err := os.Stat(cfgPath); errors.Is(err, os.ErrNotExist) {
					a.settingsDlg.JJConfigExists = false
					a.confirmDlg = ConfirmDialogState{Open: true, Title: a.tr.T("settings.jj.create_config_title"), Message: a.tr.T("settings.jj.create_config_msg"), OnConfirm: func() {
						if err := a.createJJConfigFile(); err != nil {
							a.pushToast(components.ToastError, err.Error())
							return
						}
						if err := a.execLaunchPath(cfgPath, false, true); err != nil {
							a.pushToast(components.ToastError, err.Error())
						}
					}}
					return
				}
				if err := a.execLaunchPath(cfgPath, false, true); err != nil {
					a.pushToast(components.ToastError, err.Error())
				}
			}
			if p := a.activeProject(); p != nil {
				if components.Button(c.Key("jj-cfg-doctor"), a.tr.T("settings.jj.open_doctor"), components.ButtonOutline).Clicked() {
					a.settingsDlg.Open = false
					p.DoctorUI.Open = true
					a.checkDoctor(p)
				}
			}
		})
	})
}

func (a *App) renderSettingsJJBehaviorCard(c *ui.Context) {
	t := c.Theme()
	a.settingsSectionCard(c, "sec-jj-behavior", a.tr.T("settings.jj.behavior_section"), func() {
		chk := components.Checkbox(c.Key("settings-hide-git-refs"), &a.settingsDlg.HideGitTrackingRefs, a.tr.T("settings.jj.hide_git_refs"))
		if chk.Changed() {
			a.previewSettings()
		}
		revertChk := components.Checkbox(c.Key("settings-confirm-chunk-revert"), &a.settingsDlg.ConfirmChunkRevert, a.tr.T("settings.jj.confirm_chunk_revert"))
		if revertChk.Changed() {
			a.previewSettings()
		}

		components.Text(c, a.tr.T("settings.jj.annotate_fields")).FontSize(12).TextColor(t.TextMuted)
		annEnabled := 0
		for _, on := range []bool{a.settingsDlg.AnnotateShowChangeID, a.settingsDlg.AnnotateShowAuthor, a.settingsDlg.AnnotateShowTime} {
			if on {
				annEnabled++
			}
		}
		ui.Row(c).FillWidth().Gap(t.Space(2)).Wrap().Children(func() {
			annCheck := func(key, labelKey string, val *bool) {
				cb := components.Checkbox(c.Key(key), val, a.tr.T(labelKey)).Disabled(*val && annEnabled <= 1)
				if cb.Changed() {
					a.previewSettings()
				}
			}
			annCheck("settings-ann-change-id", "diff.annotate.field_change_id", &a.settingsDlg.AnnotateShowChangeID)
			annCheck("settings-ann-author", "diff.annotate.field_author", &a.settingsDlg.AnnotateShowAuthor)
			annCheck("settings-ann-time", "diff.annotate.field_time", &a.settingsDlg.AnnotateShowTime)
		})

		components.Text(c, a.tr.T("dialog.settings.bm_mode")).FontSize(12).TextColor(t.TextMuted)
		bmSel := components.Select(c.Key("settings-bm-mode-select"), &a.settingsDlg.BookmarkMode)
		bmLabel := func(v string) string {
			if v == "edit" {
				return a.tr.T("dialog.settings.bm_mode_edit")
			}
			return a.tr.T("dialog.settings.bm_mode_new")
		}
		bmSel.Trigger.FillWidth().Children(func() {
			components.Text(c, bmLabel(a.settingsDlg.BookmarkMode)).SingleLine()
		})
		bmSel.Popup(func(_ ui.Element) {
			for _, v := range []string{"new", "edit"} {
				item := bmSel.Item(v)
				item.Children(func() { components.Text(c, bmLabel(v)).SingleLine() })
			}
		})

		components.Text(c, a.tr.T("settings.jj.clone_dir")).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().Gap(t.Space(1.5)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				components.TextBox(c.Key("settings-clone-dir"), &a.settingsDlg.DefaultCloneDir, components.TextBoxOptions{}).FillWidth()
			})
			if components.Button(c.Key("settings-clone-browse"), a.tr.T("settings.jj.browse"), components.ButtonOutline).Clicked() {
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

		ui.Row(c).FillWidth().Gap(t.Space(2)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, a.tr.T("dialog.settings.log_limit")).FontSize(12).TextColor(t.TextMuted)
				components.TextBox(c.Key("settings-log-limit"), &a.settingsDlg.LogLimitText, components.TextBoxOptions{}).FillWidth()
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, a.tr.T("dialog.settings.remote_timeout")).FontSize(12).TextColor(t.TextMuted)
				components.TextBox(c.Key("settings-remote-timeout"), &a.settingsDlg.RemoteTimeoutTxt, components.TextBoxOptions{}).FillWidth()
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, a.tr.T("settings.jj.max_preview_mb")).FontSize(12).TextColor(t.TextMuted)
				components.TextBox(c.Key("settings-max-preview"), &a.settingsDlg.MaxPreviewMBText, components.TextBoxOptions{}).FillWidth()
			})
		})
	})
}

func (a *App) renderSettingsIntegrationsTab(c *ui.Context) {
	t := c.Theme()

	a.settingsSectionCard(c, "sec-int-gh", a.tr.T("settings.int.github_title"), func() {
		if a.settingsDlg.GHChecking {
			components.Text(c, a.tr.T("settings.int.gh_checking")).FontSize(12).TextColor(t.TextMuted)
		} else if a.settingsDlg.GHLogin != "" {
			components.Badge(c, a.tr.Tf("settings.int.gh_connected", a.settingsDlg.GHLogin), components.BadgeOptions{Tone: components.BadgeSuccess})
		} else {
			components.Text(c, a.tr.T("settings.int.gh_unavailable")).FontSize(12).TextColor(t.TextMuted)
		}
		if a.cfg.EncryptedGitHubPAT != "" && !a.settingsDlg.ClearPAT {
			components.Text(c, a.tr.T("settings.int.pat_saved")).FontSize(12).TextColor(t.Success)
		} else {
			components.Text(c, a.tr.T("settings.int.pat_empty")).FontSize(12).TextColor(t.TextMuted)
		}
		ui.Row(c).FillWidth().Gap(t.Space(1.5)).Children(func() {
			if components.Button(c.Key("settings-open-gh"), a.tr.T("settings.int.open_import"), components.ButtonOutline).Clicked() {
				a.settingsDlg.Open = false
				a.importUI.open = true
			}
			if a.cfg.EncryptedGitHubPAT != "" && !a.settingsDlg.ClearPAT {
				if components.Button(c.Key("settings-clear-pat"), a.tr.T("settings.int.clear_pat"), components.ButtonOutline).TextColor(t.Danger).Clicked() {
					a.settingsDlg.ClearPAT = true
				}
			}
		})
	})

	a.settingsSectionCard(c, "sec-int-safety", a.tr.T("settings.int.safety_title"), func() {
		components.Checkbox(c.Key("settings-review-guard"), &a.settingsDlg.ReviewGuardEnabled, a.tr.T("dialog.settings.review_guard"))
		components.Text(c, a.tr.T("review.git_store_help")).FontSize(12).TextColor(t.TextMuted).FillWidth()
		components.Text(c, a.tr.T("dialog.settings.self_aliases")).FontSize(12).TextColor(t.TextMuted)
		components.TextBox(c.Key("settings-self-aliases"), &a.settingsDlg.SelfAliasesText, components.TextBoxOptions{}).
			Placeholder(a.tr.T("dialog.settings.self_aliases_placeholder")).FillWidth()
		components.Text(c, a.tr.T("settings.int.safety_hint")).FontSize(12).TextColor(t.TextMuted)
	})

	a.settingsSectionCard(c, "sec-int-terminal", a.tr.T("settings.int.terminal_title"), func() {
		components.Text(c, a.tr.T("settings.int.terminal_cmd")).FontSize(12).TextColor(t.TextMuted)
		components.TextBox(c.Key("settings-terminal-cmd"), &a.settingsDlg.TerminalCommand, components.TextBoxOptions{}).
			Placeholder(a.tr.T("settings.int.terminal_placeholder")).FillWidth()
		components.Text(c, a.tr.T("settings.int.terminal_hint")).FontSize(12).TextColor(t.TextMuted).FillWidth()
	})
}

func (a *App) renderSettingsShortcutsTab(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Key("sec-shortcuts-wrap").FillWidth().Shrink(0).Gap(t.Space(2)).Children(func() {
		components.TextBox(c.Key("settings-shortcut-search"), &a.settingsDlg.ShortcutQuery, components.TextBoxOptions{
			LeadingIcon: lucide.Search(),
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
			a.settingsSectionCard(c, "sc-grp-"+grp.titleKey, a.tr.T(grp.titleKey), func() {
				for _, it := range filtered {
					ui.Row(c).FillWidth().Padding(t.Space(0.5), 0).AlignItems(ui.Center).Children(func() {
						components.Text(c, a.tr.T(it[0])).FontSize(12.5).Grow(1).MinWidth(0)
						ui.Row(c).Padding(2, 8).Background(t.Background).Border(1, a.theme.SubtleBorder).Radius(5).Children(func() {
							components.Text(c, it[1]).Font(a.theme.MonoFont.Family).FontSize(11.5).TextColor(a.theme.SelectedAccent).SingleLine()
						})
					})
				}
			})
		}
		if !matchedAny {
			components.Text(c, a.tr.T("settings.shortcuts.empty")).TextColor(t.TextMuted)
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

func (a *App) renderSettingsAboutTab(c *ui.Context) {
	services := c.Services()
	// 1. 渲染自更新状态、自动检查偏好与镜像测速卡片。
	a.renderSettingsAboutUpdatesCard(c)
	// 2. 渲染应用简介、诊断信息与致谢卡片。
	a.renderSettingsAboutInfoCards(c, services)
}

func (a *App) renderSettingsAboutUpdatesCard(c *ui.Context) {
	t := c.Theme()
	a.settingsSectionCard(c, "sec-about-updates", a.tr.T("settings.update.title"), func() {
		ui.Row(c).FillWidth().Gap(t.Space(2)).AlignItems(ui.Center).Wrap().Children(func() {
			switch {
			case a.updateStatus.AvailableVersion != "":
				components.Badge(c, a.tr.Tf("settings.update.status_available", a.updateStatus.AvailableVersion), components.BadgeOptions{Tone: components.BadgeAccent})
			case !a.updateStatus.Enabled:
				components.Badge(c, a.tr.T("settings.update.status_dev"), components.BadgeOptions{Tone: components.BadgeNeutral})
			default:
				components.Badge(c, a.tr.T("settings.update.status_uptodate"), components.BadgeOptions{Tone: components.BadgeSuccess})
			}
			ui.Spacer(c)
			if components.Button(c.Key("update-check-now"), a.tr.T("settings.update.check_now"), components.ButtonPrimary).
				Padding(t.Space(0.75), t.Space(2)).Clicked() {
				a.checkForUpdates()
			}
		})

		lastCheckText := a.tr.T("settings.update.last_check_never")
		if !a.updateStatus.LastCheck.IsZero() {
			lastCheckText = a.tr.Tf("settings.update.last_check", a.updateStatus.LastCheck.Local().Format("2006-01-02 15:04"))
		}
		components.Text(c, lastCheckText).FontSize(12).TextColor(t.TextMuted)
		if !a.updateStatus.Enabled {
			components.Text(c, a.tr.T("settings.update.dev_hint")).FontSize(11.5).TextColor(t.TextMuted)
		}

		ui.Row(c).FillWidth().Gap(t.Space(3)).Wrap().Children(func() {
			cbCheck := components.Checkbox(c.Key("update-auto-check"), &a.settingsDlg.UpdateAutoCheck, a.tr.T("settings.update.auto_check")).
				Disabled(!a.updateStatus.Enabled)
			if cbCheck.Changed() {
				a.settingsDlg.UpdatePrefsDirty = true
			}
			cbDownload := components.Checkbox(c.Key("update-auto-download"), &a.settingsDlg.UpdateAutoDownload, a.tr.T("settings.update.auto_download")).
				Disabled(!a.updateStatus.Enabled)
			if cbDownload.Changed() {
				a.settingsDlg.UpdatePrefsDirty = true
			}
		})

		ui.Box(c).FillWidth().Height(1).Background(a.theme.PanelDivider)
		a.renderSettingsUpdateMirrorsSection(c)
	})
}

func (a *App) renderSettingsUpdateMirrorsSection(c *ui.Context) {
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

	ui.Row(c).FillWidth().Gap(t.Space(2)).AlignItems(ui.Center).Wrap().Children(func() {
		components.Text(c, a.tr.T("settings.update.mirror_title")).Bold().FontSize(12.5)
		if lbl := activeLabel(a.updateStatus.ActiveMirror); lbl != "" {
			components.Text(c, a.tr.Tf("settings.update.mirror_active", lbl)).FontSize(11.5).TextColor(t.TextMuted)
		}
		ui.Spacer(c)
		probeLabel := a.tr.T("settings.update.mirror_probe_btn")
		if a.updateProbing {
			probeLabel = a.tr.T("settings.update.mirror_probing")
		}
		if components.Button(c.Key("update-probe-mirrors"), probeLabel, components.ButtonOutline).
			Padding(t.Space(0.5), t.Space(1.5)).
			Disabled(a.updateProbing || a.onProbeUpdateMirrors == nil).Clicked() {
			a.startUpdateMirrorProbe()
		}
	})

	ui.Row(c.Key("update-mirror-presets")).FillWidth().Gap(t.Space(1)).Wrap().Children(func() {
		presetBtn := func(key, label, targetVal, customVal string, active bool) {
			variant := components.ButtonOutline
			if active {
				variant = components.ButtonPrimary
			}
			if components.Button(c.Key("update-preset-"+key), label, variant).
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
	ui.Row(c.Key("update-probe-cards")).FillWidth().Gap(t.Space(1.25)).Children(func() {
		for _, pr := range presets {
			r, hasProbe := probeByURL[strings.ToLower(pr.URL)]
			isSelected := strings.EqualFold(a.updateStatus.ActiveMirror, pr.URL)
			border := a.theme.SubtleBorder
			if isSelected {
				border = t.Accent
			}
			statusText := a.tr.T("settings.update.mirror_probe_pending")
			statusColor := t.TextMuted
			if hasProbe {
				if r.Error != "" {
					statusText = a.tr.T("settings.update.mirror_probe_failed")
					statusColor = t.Danger
				} else {
					statusText = a.tr.Tf("settings.update.mirror_probe_ms", r.LatencyMS)
					statusColor = t.Success
				}
			}
			ui.Column(c.Key("update-probe-card-"+pr.ID)).Grow(1).Basis(0).MinWidth(0).
				Padding(t.Space(1), t.Space(1.5)).Gap(t.Space(0.25)).
				Background(t.Background).Border(1, border).Radius(t.Radius).Children(func() {
				nameEl := components.Text(c, pr.Label).FontSize(11.5).SingleLine().Ellipsis("…")
				if isSelected {
					nameEl.Bold()
				}
				components.Text(c, statusText).Font(a.theme.MonoFont.Family).FontSize(11).TextColor(statusColor).SingleLine()
			})
		}
	})

	components.Text(c, a.tr.T("settings.update.mirror_custom_label")).FontSize(12).TextColor(t.TextMuted)
	ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			inp := components.TextBox(c.Key("update-mirror-custom"), &a.settingsDlg.UpdateCustomMirror, components.TextBoxOptions{}).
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
		if components.Button(c.Key("update-mirror-reset"), a.tr.T("settings.update.mirror_reset"), components.ButtonOutline).
			Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
			a.settingsDlg.UpdateMirror = config.UpdateMirrorAuto
			a.settingsDlg.UpdateCustomMirror = ""
			a.settingsDlg.UpdateFallbackDirect = true
			a.settingsDlg.UpdateMirrorErr = ""
		}
	})
	if a.settingsDlg.UpdateMirrorErr != "" {
		components.Text(c, a.settingsDlg.UpdateMirrorErr).FontSize(12).TextColor(t.Danger)
	}

	components.Checkbox(c.Key("update-fallback-direct"), &a.settingsDlg.UpdateFallbackDirect, a.tr.T("settings.update.mirror_fallback"))
	components.Text(c, a.tr.T("settings.update.security_note")).FontSize(11.5).TextColor(t.TextMuted)
}

func (a *App) renderSettingsAboutInfoCards(c *ui.Context, services ui.Services) {
	t := c.Theme()
	a.settingsSectionCard(c, "sec-about-hero", "", func() {
		ui.Row(c).FillWidth().Gap(t.Space(3)).AlignItems(ui.Center).Children(func() {
			a.renderAppLogo(c, 56)
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(0.5)).Children(func() {
				components.Text(c, "jjgo").Bold().FontSize(18)
				components.Text(c, a.tr.T("app.tagline")).TextColor(t.TextMuted).FontSize(12.5)
				components.Badge(c, "v"+a.appVersion, components.BadgeOptions{Tone: components.BadgeAccent})
			})
		})
	})

	dataDir := a.dataDir
	jjVer := a.settingsDlg.JJVersion
	if jjVer == "" {
		jjVer = a.cfg.JJBinary
	}

	a.settingsSectionCard(c, "sec-about-diag", a.tr.T("settings.about.diag_title"), func() {
		row := func(label, val string) {
			ui.Row(c).FillWidth().Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
				components.Text(c, label).FontSize(12).TextColor(t.TextMuted).Width(150)
				components.Text(c, val).Font(a.theme.MonoFont.Family).FontSize(12).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
			})
		}
		row(a.tr.T("settings.about.app_version"), a.appVersion)
		row(a.tr.T("settings.about.go_version"), runtime.Version())
		row(a.tr.T("settings.about.jj_version"), jjVer)
		if dataDir != "" {
			row(a.tr.T("settings.about.data_dir"), dataDir)
		}

		ui.Row(c).FillWidth().Gap(t.Space(1.5)).Children(func() {
			if dataDir != "" {
				if components.Button(c.Key("about-open-data"), a.tr.T("settings.about.open_data"), components.ButtonOutline).Clicked() {
					if err := a.execLaunchPath(dataDir, true, false); err != nil {
						a.pushToast(components.ToastError, err.Error())
					}
				}
			}
			if components.Button(c.Key("about-copy-diag"), a.tr.T("settings.about.copy_diag"), components.ButtonSecondary).Clicked() {
				diag := fmt.Sprintf("jjgo: %s\nGo: %s\nOS/Arch: %s/%s\njj: %s\nDataDir: %s",
					a.appVersion, runtime.Version(), runtime.GOOS, runtime.GOARCH, jjVer, dataDir)
				services.WriteClipboard(diag)
				a.pushToast(components.ToastSuccess, a.tr.T("toast.copied"))
			}
		})
	})

	a.settingsSectionCard(c, "sec-about-credits", a.tr.T("settings.about.credits_title"), func() {
		components.Text(c, a.tr.T("settings.about.credits_body")).FontSize(12.5).TextColor(t.TextMuted)
	})
}
