package uiapp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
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
	"jjgo/internal/secret"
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

// SettingsDialogState 保存可编辑偏好设置、实时预览回滚快照与异步 JJ 诊断信息。
type SettingsDialogState struct {
	Open    bool
	WasOpen bool
	Saved   bool
	Tab     SettingsTab
	Scroll  *ui.ScrollState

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
	OrigConfig               config.Config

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

	openSig               *ui.Signal[bool]
	tabSig                *ui.Signal[SettingsTab]
	revSig                *ui.Signal[uint64]
	localeSig             *ui.Signal[string]
	uiFontFamilySig       *ui.Signal[string]
	monoFontFamilySig     *ui.Signal[string]
	bookmarkModeSig       *ui.Signal[string]
	hideGitRefsSig        *ui.Signal[bool]
	confirmChunkRevertSig *ui.Signal[bool]
	annotateChangeIDSig   *ui.Signal[bool]
	annotateAuthorSig     *ui.Signal[bool]
	annotateTimeSig       *ui.Signal[bool]
	jjBinarySig           *ui.Signal[string]
	jjUserNameSig         *ui.Signal[string]
	jjUserEmailSig        *ui.Signal[string]
	jjDiffEditorSig       *ui.Signal[string]
	jjMergeEditorSig      *ui.Signal[string]
	cloneDirSig           *ui.Signal[string]
	logLimitSig           *ui.Signal[string]
	remoteTimeoutSig      *ui.Signal[string]
	maxPreviewMBSig       *ui.Signal[string]
	reviewGuardSig        *ui.Signal[bool]
	selfAliasesSig        *ui.Signal[string]
	terminalCmdSig        *ui.Signal[string]
	shortcutQuerySig      *ui.Signal[string]
	updateCustomMirrorSig *ui.Signal[string]
	updateFallbackSig     *ui.Signal[bool]
	updateAutoCheckSig    *ui.Signal[bool]
	updateAutoDownloadSig *ui.Signal[bool]
}

func (d *SettingsDialogState) ensureSignals() {
	if d.Scroll == nil {
		d.Scroll = ui.NewScrollState()
	}
	ensureSignal(&d.openSig, d.Open)
	ensureSignal(&d.tabSig, d.Tab)
	ensureSignal(&d.revSig, 0)
	ensureSignal(&d.localeSig, d.Locale)
	ensureSignal(&d.uiFontFamilySig, d.UIFontFamily)
	ensureSignal(&d.monoFontFamilySig, d.MonoFontFamily)
	ensureSignal(&d.bookmarkModeSig, d.BookmarkMode)
	ensureSignal(&d.hideGitRefsSig, d.HideGitTrackingRefs)
	ensureSignal(&d.confirmChunkRevertSig, d.ConfirmChunkRevert)
	ensureSignal(&d.annotateChangeIDSig, d.AnnotateShowChangeID)
	ensureSignal(&d.annotateAuthorSig, d.AnnotateShowAuthor)
	ensureSignal(&d.annotateTimeSig, d.AnnotateShowTime)
	ensureSignal(&d.jjBinarySig, d.JJBinary)
	ensureSignal(&d.jjUserNameSig, d.JJUserName)
	ensureSignal(&d.jjUserEmailSig, d.JJUserEmail)
	ensureSignal(&d.jjDiffEditorSig, d.JJDiffEditor)
	ensureSignal(&d.jjMergeEditorSig, d.JJMergeEditor)
	ensureSignal(&d.cloneDirSig, d.DefaultCloneDir)
	ensureSignal(&d.logLimitSig, d.LogLimitText)
	ensureSignal(&d.remoteTimeoutSig, d.RemoteTimeoutTxt)
	ensureSignal(&d.maxPreviewMBSig, d.MaxPreviewMBText)
	ensureSignal(&d.reviewGuardSig, d.ReviewGuardEnabled)
	ensureSignal(&d.selfAliasesSig, d.SelfAliasesText)
	ensureSignal(&d.terminalCmdSig, d.TerminalCommand)
	ensureSignal(&d.shortcutQuerySig, d.ShortcutQuery)
	ensureSignal(&d.updateCustomMirrorSig, d.UpdateCustomMirror)
	ensureSignal(&d.updateFallbackSig, d.UpdateFallbackDirect)
	ensureSignal(&d.updateAutoCheckSig, d.UpdateAutoCheck)
	ensureSignal(&d.updateAutoDownloadSig, d.UpdateAutoDownload)
}

func (d *SettingsDialogState) syncSignalsFromFields() {
	d.ensureSignals()
	d.tabSig.Set(d.Tab)
	d.localeSig.Set(d.Locale)
	d.uiFontFamilySig.Set(d.UIFontFamily)
	d.monoFontFamilySig.Set(d.MonoFontFamily)
	d.bookmarkModeSig.Set(d.BookmarkMode)
	d.hideGitRefsSig.Set(d.HideGitTrackingRefs)
	d.confirmChunkRevertSig.Set(d.ConfirmChunkRevert)
	d.annotateChangeIDSig.Set(d.AnnotateShowChangeID)
	d.annotateAuthorSig.Set(d.AnnotateShowAuthor)
	d.annotateTimeSig.Set(d.AnnotateShowTime)
	d.jjBinarySig.Set(d.JJBinary)
	d.jjUserNameSig.Set(d.JJUserName)
	d.jjUserEmailSig.Set(d.JJUserEmail)
	d.jjDiffEditorSig.Set(d.JJDiffEditor)
	d.jjMergeEditorSig.Set(d.JJMergeEditor)
	d.cloneDirSig.Set(d.DefaultCloneDir)
	d.logLimitSig.Set(d.LogLimitText)
	d.remoteTimeoutSig.Set(d.RemoteTimeoutTxt)
	d.maxPreviewMBSig.Set(d.MaxPreviewMBText)
	d.reviewGuardSig.Set(d.ReviewGuardEnabled)
	d.selfAliasesSig.Set(d.SelfAliasesText)
	d.terminalCmdSig.Set(d.TerminalCommand)
	d.shortcutQuerySig.Set(d.ShortcutQuery)
	d.updateCustomMirrorSig.Set(d.UpdateCustomMirror)
	d.updateFallbackSig.Set(d.UpdateFallbackDirect)
	d.updateAutoCheckSig.Set(d.UpdateAutoCheck)
	d.updateAutoDownloadSig.Set(d.UpdateAutoDownload)
	d.revSig.Set(d.revSig.Peek() + 1)
}

func (a *App) closeSettingsDialog() {
	if a.settingsDiagCancel != nil {
		a.settingsDiagCancel()
		a.settingsDiagCancel = nil
	}
	a.settingsDlg.ensureSignals()
	a.settingsDlg.Open = false
	a.settingsDlg.WasOpen = false
	a.settingsDlg.openSig.Set(false)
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
	d := &a.settingsDlg
	d.ensureSignals()
	prev := *d
	nextGen := prev.LoadGen + 1
	a.settingsDlg = SettingsDialogState{
		Open:                     true,
		WasOpen:                  true,
		Saved:                    false,
		Tab:                      tab,
		Scroll:                   prev.Scroll,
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
		OrigConfig:               a.cfg.Clone(),
		LoadGen:                  nextGen,
		JJConfigScope:            scope,
		openSig:                  prev.openSig,
		tabSig:                   prev.tabSig,
		revSig:                   prev.revSig,
		localeSig:                prev.localeSig,
		uiFontFamilySig:          prev.uiFontFamilySig,
		monoFontFamilySig:        prev.monoFontFamilySig,
		bookmarkModeSig:          prev.bookmarkModeSig,
		hideGitRefsSig:           prev.hideGitRefsSig,
		confirmChunkRevertSig:    prev.confirmChunkRevertSig,
		annotateChangeIDSig:      prev.annotateChangeIDSig,
		annotateAuthorSig:        prev.annotateAuthorSig,
		annotateTimeSig:          prev.annotateTimeSig,
		jjBinarySig:              prev.jjBinarySig,
		jjUserNameSig:            prev.jjUserNameSig,
		jjUserEmailSig:           prev.jjUserEmailSig,
		jjDiffEditorSig:          prev.jjDiffEditorSig,
		jjMergeEditorSig:         prev.jjMergeEditorSig,
		cloneDirSig:              prev.cloneDirSig,
		logLimitSig:              prev.logLimitSig,
		remoteTimeoutSig:         prev.remoteTimeoutSig,
		maxPreviewMBSig:          prev.maxPreviewMBSig,
		reviewGuardSig:           prev.reviewGuardSig,
		selfAliasesSig:           prev.selfAliasesSig,
		terminalCmdSig:           prev.terminalCmdSig,
		shortcutQuerySig:         prev.shortcutQuerySig,
		updateCustomMirrorSig:    prev.updateCustomMirrorSig,
		updateFallbackSig:        prev.updateFallbackSig,
		updateAutoCheckSig:       prev.updateAutoCheckSig,
		updateAutoDownloadSig:    prev.updateAutoDownloadSig,
	}
	a.settingsDlg.Scroll.ScrollTo(0, 0)
	a.settingsDlg.syncSignalsFromFields()
	a.settingsDlg.openSig.Set(true)
	a.loadSettingsDiagnostics()
}

func (a *App) loadSettingsDiagnostics() {
	d := &a.settingsDlg
	d.ensureSignals()
	gen := d.LoadGen
	bin := strings.TrimSpace(d.jjBinarySig.Peek())
	if bin == "" {
		bin = a.cfg.JJBinary
	}
	repoDir := ""
	if p := a.activeProject(); p != nil {
		repoDir = p.Path
	}
	d.JJLoading = true
	d.JJErr = ""
	d.GHChecking = true
	d.GHLogin = ""
	d.GHErr = ""
	bumpSignal(&d.revSig)

	if a.settingsDiagCancel != nil {
		a.settingsDiagCancel()
	}
	diagCtx, diagCancel := context.WithCancel(context.Background())
	a.settingsDiagCancel = diagCancel

	scope := d.JJConfigScope
	runner := jj.NewExecRunner(bin)
	a.goBG(func() {
		ctx, cancel := context.WithTimeout(diagCtx, 6*time.Second)
		defer cancel()
		ver, verErr := jj.Version(ctx, runner)
		snap, cfgErr := jj.ReadJJConfig(ctx, runner, repoDir, scope)
		cfgExists := false
		if cfgErr == nil {
			cfgExists = jjConfigFileExists(snap.ConfigPath)
		}
		if diagCtx.Err() != nil {
			return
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
				a.settingsDlg.jjUserNameSig.Set(snap.UserName)
				a.settingsDlg.jjUserEmailSig.Set(snap.UserEmail)
				a.settingsDlg.jjDiffEditorSig.Set(snap.DiffEditor)
				a.settingsDlg.jjMergeEditorSig.Set(snap.MergeEditor)
			} else if verErr == nil {
				a.settingsDlg.JJErr = cfgErr.Error()
			}
			bumpSignal(&a.settingsDlg.revSig)
		})
	})

	saved := savedGitHubPAT(a.cfg, secret.InteractionNone)
	store := a.configStore()
	a.goBG(func() {
		ctx, cancel := context.WithTimeout(diagCtx, 5*time.Second)
		defer cancel()
		auth, err := gh.Service{JJ: bin, Store: store}.Authenticate(ctx, "", saved, true)
		if diagCtx.Err() != nil {
			return
		}
		a.postUI(func() {
			if a.settingsDlg.LoadGen != gen {
				return
			}
			a.settingsDlg.GHChecking = false
			if err != nil {
				a.settingsDlg.GHErr = err.Error()
			} else {
				a.settingsDlg.GHLogin = auth.Login()
			}
			bumpSignal(&a.settingsDlg.revSig)
		})
	})
}

func (a *App) previewSettings() {
	d := &a.settingsDlg
	if d.ThemeID != "" {
		a.cfg.ThemeID = d.ThemeID
	}
	a.cfg.WindowBackdrop = d.WindowBackdrop
	a.cfg.UIFontFamily = strings.TrimSpace(d.UIFontFamily)
	if d.UIFontSize > 0 {
		a.cfg.UIFontSize = d.UIFontSize
	}
	a.cfg.MonoFontFamily = strings.TrimSpace(d.MonoFontFamily)
	if d.MonoFontSize > 0 {
		a.cfg.MonoFontSize = d.MonoFontSize
	}
	if d.UIZoom > 0 {
		a.cfg.UIZoom = d.UIZoom
	}
	if d.RowDensity != "" {
		a.cfg.RowDensity = d.RowDensity
	}
	a.cfg.HideGitTrackingRefs = d.HideGitTrackingRefs
	a.cfg.SkipChunkRevertConfirm = !d.ConfirmChunkRevert
	if d.AnnotateShowChangeID || d.AnnotateShowAuthor || d.AnnotateShowTime {
		a.cfg.AnnotateShowChangeID = d.AnnotateShowChangeID
		a.cfg.AnnotateShowAuthor = d.AnnotateShowAuthor
		a.cfg.AnnotateShowTime = d.AnnotateShowTime
	}
	a.syncNativeTheme()
	a.syncWindowBackdrop()
	a.syncThemeConfig()
	a.syncRowDensity()
	a.syncAnnotateFields()
	for _, p := range a.projects {
		p.bumpData()
	}
	bumpSignal(&d.revSig)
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
	a.syncThemeConfig()
	a.syncRowDensity()
	a.syncAnnotateFields()
	for _, p := range a.projects {
		p.bumpData()
	}
}

func (a *App) applySettings() bool {
	if a.configLoadError != "" {
		a.revertSettingsPreview()
		a.pushToast(uikit.ToastError, a.tr.Tf("status.config_load_failed", a.configLoadError))
		return false
	}

	prevLogLimit := a.cfg.LogLimit
	next, ok := a.buildNextSettingsConfig()
	if !ok {
		return false
	}

	if a.cfgPath != "" {
		orig := a.settingsDlg.OrigConfig
		clearPAT := a.settingsDlg.ClearPAT
		var oldRefPending *config.PendingSecretCleanup
		res := a.commitConfig(context.Background(), config.CommitRequest{
			Kind: config.CommitSettings,
			CheckConflict: func(latest config.Config, existed bool) error {
				if existed && settingsFieldsConflict(latest, orig, clearPAT) {
					return config.ErrConfigConflict
				}
				return nil
			},
			Apply: func(latest *config.Config) (bool, error) {
				applySettingsFields(latest, next)
				if clearPAT {
					if latest.GitHubPATRef != nil {
						old := config.PendingSecretCleanup{
							Backend: latest.GitHubPATRef.Backend,
							Purpose: config.SecretPurposeGitHub,
							Target:  config.SecretGitHubTarget,
							ID:      latest.GitHubPATRef.ID,
						}
						oldRefPending = &old
						latest.AddPendingCleanup(old)
					}
					latest.EncryptedGitHubPAT = ""
					latest.GitHubPATRef = nil
				}
				return true, nil
			},
		})
		if res.Status != config.PublishPublished {
			a.revertSettingsPreview()
			a.pushToast(uikit.ToastError, res.Err.Error())
			return false
		}
		next = res.Config
		if clearPAT {
			a.invalidateGitHubAuth()
			a.settingsDlg.GHLogin = ""
			a.settingsDlg.GHErr = ""
			a.settingsDlg.GHChecking = false
			a.settingsDlg.ClearPAT = false
			a.settingsDlg.LoadGen++
			bumpSignal(&a.settingsDlg.revSig)
		}
		if oldRefPending != nil {
			entry := *oldRefPending
			coord := a.ensureConfigCoord()
			store := a.configStore()
			a.goBG(func() {
				if coord == nil {
					return
				}
				avail := store.Available(context.Background(), secret.InteractionNone)
				if !avail.UsesRef || entry.Backend != string(avail.Backend) || avail.Status == secret.StatusUnavailable {
					return
				}
				lock, lockErr := coord.AcquireEntryLock(context.Background(), entry, secretEntryLockTimeout)
				if lockErr != nil {
					return
				}
				defer lock.Unlock()
				_, _ = a.cleanupPendingEntryLocked(context.Background(), coord, store, entry, secret.InteractionAllow)
			})
		}
	}

	a.commitAppliedSettings(&next, prevLogLimit)
	return true
}

func settingsFieldsConflict(latest, orig config.Config, clearPAT bool) bool {
	if latest.ThemeID != orig.ThemeID ||
		latest.WindowBackdrop != orig.WindowBackdrop ||
		latest.Locale != orig.Locale ||
		latest.UIFontFamily != orig.UIFontFamily ||
		latest.UIFontSize != orig.UIFontSize ||
		latest.MonoFontFamily != orig.MonoFontFamily ||
		latest.MonoFontSize != orig.MonoFontSize ||
		latest.UIZoom != orig.UIZoom ||
		latest.RowDensity != orig.RowDensity ||
		latest.DefaultDiffLayout != orig.DefaultDiffLayout ||
		latest.JJBinary != orig.JJBinary ||
		latest.TerminalCommand != orig.TerminalCommand ||
		latest.DefaultCloneDir != orig.DefaultCloneDir ||
		latest.BookmarkSwitchMode != orig.BookmarkSwitchMode ||
		latest.HideGitTrackingRefs != orig.HideGitTrackingRefs ||
		latest.AnnotateShowChangeID != orig.AnnotateShowChangeID ||
		latest.AnnotateShowAuthor != orig.AnnotateShowAuthor ||
		latest.AnnotateShowTime != orig.AnnotateShowTime ||
		latest.SkipChunkRevertConfirm != orig.SkipChunkRevertConfirm ||
		latest.LogLimit != orig.LogLimit ||
		latest.ReviewGuardEnabled != orig.ReviewGuardEnabled ||
		!slices.Equal(latest.SelfEmailAliases, orig.SelfEmailAliases) ||
		latest.MaxPreviewBytes != orig.MaxPreviewBytes ||
		latest.RemoteTimeoutSec != orig.RemoteTimeoutSec ||
		latest.UpdateMirror != orig.UpdateMirror ||
		latest.UpdateFallbackDirect != orig.UpdateFallbackDirect {
		return true
	}
	if clearPAT && (latest.EncryptedGitHubPAT != orig.EncryptedGitHubPAT || !latest.GitHubPATRef.Equal(orig.GitHubPATRef)) {
		return true
	}
	return false
}

func applySettingsFields(dst *config.Config, src config.Config) {
	dst.ThemeID = src.ThemeID
	dst.WindowBackdrop = src.WindowBackdrop
	dst.Locale = src.Locale
	dst.UIFontFamily = src.UIFontFamily
	dst.UIFontSize = src.UIFontSize
	dst.MonoFontFamily = src.MonoFontFamily
	dst.MonoFontSize = src.MonoFontSize
	dst.UIZoom = src.UIZoom
	dst.RowDensity = src.RowDensity
	dst.DefaultDiffLayout = src.DefaultDiffLayout
	dst.JJBinary = src.JJBinary
	dst.TerminalCommand = src.TerminalCommand
	dst.DefaultCloneDir = src.DefaultCloneDir
	dst.BookmarkSwitchMode = src.BookmarkSwitchMode
	dst.HideGitTrackingRefs = src.HideGitTrackingRefs
	dst.AnnotateShowChangeID = src.AnnotateShowChangeID
	dst.AnnotateShowAuthor = src.AnnotateShowAuthor
	dst.AnnotateShowTime = src.AnnotateShowTime
	dst.SkipChunkRevertConfirm = src.SkipChunkRevertConfirm
	dst.LogLimit = src.LogLimit
	dst.ReviewGuardEnabled = src.ReviewGuardEnabled
	dst.SelfEmailAliases = slices.Clone(src.SelfEmailAliases)
	dst.MaxPreviewBytes = src.MaxPreviewBytes
	dst.RemoteTimeoutSec = src.RemoteTimeoutSec
	dst.UpdateMirror = src.UpdateMirror
	dst.UpdateFallbackDirect = src.UpdateFallbackDirect
}

func (a *App) buildNextSettingsConfig() (config.Config, bool) {
	d := &a.settingsDlg
	next := a.cfg
	next.ThemeID = d.ThemeID
	next.WindowBackdrop = d.WindowBackdrop
	next.UIFontFamily = strings.TrimSpace(d.UIFontFamily)
	next.UIFontSize = d.UIFontSize
	next.MonoFontFamily = strings.TrimSpace(d.MonoFontFamily)
	next.MonoFontSize = d.MonoFontSize
	next.UIZoom = d.UIZoom
	next.RowDensity = d.RowDensity
	next.HideGitTrackingRefs = d.HideGitTrackingRefs
	next.SkipChunkRevertConfirm = !d.ConfirmChunkRevert
	next.AnnotateShowChangeID = d.AnnotateShowChangeID
	next.AnnotateShowAuthor = d.AnnotateShowAuthor
	next.AnnotateShowTime = d.AnnotateShowTime

	if d.DefaultDiffLayout == "unified" {
		next.DefaultDiffLayout = "unified"
	} else {
		next.DefaultDiffLayout = "split"
	}
	if d.BookmarkMode == "edit" {
		next.BookmarkSwitchMode = "edit"
	} else {
		next.BookmarkSwitchMode = "new"
	}
	if bin := strings.TrimSpace(d.JJBinary); bin != "" {
		next.JJBinary = bin
	}
	next.TerminalCommand = strings.TrimSpace(d.TerminalCommand)
	next.DefaultCloneDir = strings.TrimSpace(d.DefaultCloneDir)
	if n, err := strconv.Atoi(strings.TrimSpace(d.LogLimitText)); err == nil && n > 0 {
		next.LogLimit = min(n, config.MaxAllowedLogLimit)
	}
	if sec, err := strconv.Atoi(strings.TrimSpace(d.RemoteTimeoutTxt)); err == nil && sec > 0 {
		next.RemoteTimeoutSec = sec
	}
	if mb, err := strconv.ParseFloat(strings.TrimSpace(d.MaxPreviewMBText), 64); err == nil && mb > 0 {
		next.MaxPreviewBytes = int64(mb * 1024 * 1024)
	}
	next.ReviewGuardEnabled = d.ReviewGuardEnabled
	next.SelfEmailAliases = parseAliasesCSV(d.SelfAliasesText)

	rawMirror := strings.TrimSpace(d.UpdateMirror)
	if rawMirror == "" {
		rawMirror = config.UpdateMirrorAuto
	}
	normMirror, mirrorErr := config.ValidateUpdateMirror(rawMirror)
	if mirrorErr != nil {
		d.UpdateMirrorErr = a.localizeUpdateMirrorError(mirrorErr)
		d.Tab = SettingsTabAbout
		d.tabSig.Set(SettingsTabAbout)
		bumpSignal(&d.revSig)
		return next, false
	}
	d.UpdateMirrorErr = ""
	d.UpdateMirror = normMirror
	if normMirror != config.UpdateMirrorAuto && normMirror != config.UpdateMirrorDirect {
		d.UpdateCustomMirror = normMirror
	} else {
		d.UpdateCustomMirror = ""
	}
	d.updateCustomMirrorSig.Set(d.UpdateCustomMirror)
	next.UpdateMirror = normMirror
	next.UpdateFallbackDirect = d.UpdateFallbackDirect
	next.Locale = d.Locale
	if d.ClearPAT {
		next.EncryptedGitHubPAT = ""
		next.GitHubPATRef = nil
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
	a.bumpStatus()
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
	bumpSignal(&a.settingsDlg.revSig)
	return nil
}

func (a *App) applyJJConfigFromSettings() {
	d := &a.settingsDlg
	gen := d.LoadGen
	scope := d.JJConfigScope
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
	bin := strings.TrimSpace(d.jjBinarySig.Peek())
	if bin == "" {
		bin = a.cfg.JJBinary
	}
	loaded := d.JJLoaded
	values := [][3]string{
		{"user.name", d.jjUserNameSig.Peek(), loaded.UserName},
		{"user.email", d.jjUserEmailSig.Peek(), loaded.UserEmail},
		{"ui.diff-editor", d.jjDiffEditorSig.Peek(), loaded.DiffEditor},
		{"ui.merge-editor", d.jjMergeEditorSig.Peek(), loaded.MergeEditor},
	}
	d.JJLoading = true
	d.JJErr = ""
	d.JJStatusMsg = ""
	bumpSignal(&d.revSig)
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
				a.settingsDlg.jjUserNameSig.Set(snap.UserName)
				a.settingsDlg.jjUserEmailSig.Set(snap.UserEmail)
				a.settingsDlg.jjDiffEditorSig.Set(snap.DiffEditor)
				a.settingsDlg.jjMergeEditorSig.Set(snap.MergeEditor)
			}
			if err != nil {
				a.settingsDlg.JJErr = err.Error()
				bumpSignal(&a.settingsDlg.revSig)
				return
			}
			msg := a.tr.T("toast.jj_config_saved")
			a.settingsDlg.JJStatusMsg = msg
			bumpSignal(&a.settingsDlg.revSig)
			a.pushToast(uikit.ToastSuccess, msg)
			if p := a.activeProject(); p != nil {
				a.checkDoctor(p)
			}
		})
	})
}

func (a *App) watchSettingsFieldSignals() {
	d := &a.settingsDlg
	ui.Watch(d.openSig.Get, func(open, prev bool) {
		d.Open = open
		if prev && !open && !d.Saved {
			a.revertSettingsPreview()
		}
		d.WasOpen = open
	})
	ui.Watch(d.tabSig.Get, func(v, _ SettingsTab) { d.Tab = v })
	ui.Watch(d.localeSig.Get, func(v, _ string) { d.Locale = v })
	ui.Watch(d.uiFontFamilySig.Get, func(v, _ string) { d.UIFontFamily = v })
	ui.Watch(d.monoFontFamilySig.Get, func(v, _ string) { d.MonoFontFamily = v })
	ui.Watch(d.bookmarkModeSig.Get, func(v, _ string) { d.BookmarkMode = v })
	ui.Watch(d.hideGitRefsSig.Get, func(v, _ bool) { d.HideGitTrackingRefs = v })
	ui.Watch(d.confirmChunkRevertSig.Get, func(v, _ bool) { d.ConfirmChunkRevert = v })
	ui.Watch(d.annotateChangeIDSig.Get, func(v, _ bool) { d.AnnotateShowChangeID = v })
	ui.Watch(d.annotateAuthorSig.Get, func(v, _ bool) { d.AnnotateShowAuthor = v })
	ui.Watch(d.annotateTimeSig.Get, func(v, _ bool) { d.AnnotateShowTime = v })
	ui.Watch(d.jjBinarySig.Get, func(v, _ string) { d.JJBinary = v })
	ui.Watch(d.jjUserNameSig.Get, func(v, _ string) { d.JJUserName = v })
	ui.Watch(d.jjUserEmailSig.Get, func(v, _ string) { d.JJUserEmail = v })
	ui.Watch(d.jjDiffEditorSig.Get, func(v, _ string) { d.JJDiffEditor = v })
	ui.Watch(d.jjMergeEditorSig.Get, func(v, _ string) { d.JJMergeEditor = v })
	ui.Watch(d.cloneDirSig.Get, func(v, _ string) { d.DefaultCloneDir = v })
	ui.Watch(d.logLimitSig.Get, func(v, _ string) { d.LogLimitText = v })
	ui.Watch(d.remoteTimeoutSig.Get, func(v, _ string) { d.RemoteTimeoutTxt = v })
	ui.Watch(d.maxPreviewMBSig.Get, func(v, _ string) { d.MaxPreviewMBText = v })
	ui.Watch(d.reviewGuardSig.Get, func(v, _ bool) { d.ReviewGuardEnabled = v })
	ui.Watch(d.selfAliasesSig.Get, func(v, _ string) { d.SelfAliasesText = v })
	ui.Watch(d.terminalCmdSig.Get, func(v, _ string) { d.TerminalCommand = v })
	ui.Watch(d.shortcutQuerySig.Get, func(v, _ string) { d.ShortcutQuery = v })
	ui.Watch(d.updateCustomMirrorSig.Get, func(v, _ string) { d.UpdateCustomMirror = v })
	ui.Watch(d.updateFallbackSig.Get, func(v, _ bool) { d.UpdateFallbackDirect = v })
	ui.Watch(d.updateAutoCheckSig.Get, func(v, _ bool) { d.UpdateAutoCheck = v })
	ui.Watch(d.updateAutoDownloadSig.Get, func(v, _ bool) { d.UpdateAutoDownload = v })
}

func (a *App) renderSettingsDialog() {
	d := &a.settingsDlg
	d.ensureSignals()
	a.watchSettingsFieldSignals()

	title := a.tr.T("dialog.settings.title")
	uikit.Dialog(d.openSig, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Key("settings-dialog").Style(
			s.Width(820),
			s.Height(560),
			s.Padding(0),
			s.Gap(0),
			s.Radius(panelRadius+2),
			s.Overflow(s.Clip),
		)

		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			a.renderSettingsNavRail(title)
			ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(func() s.Color { return a.currentTheme().PanelDivider }))
			a.renderSettingsBodyColumn()
		})
	})
}

func (a *App) renderSettingsNavRail(title string) {
	c := ui.Current()
	d := &a.settingsDlg
	ui.Column().Key("settings-nav-rail").Style(
		s.Width(198),
		s.Height(s.Fill),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(
				s.Background(a.currentTheme().SidebarBg),
				s.Padding(t.Space(3), t.Space(2)),
				s.Gap(t.Space(2)),
			)
		}),
	).Children(func() {
		ui.Row().Style(
			s.Align(s.Center),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Of(s.Padding(t.Space(0.5), t.Space(1.5)), s.Gap(t.Space(2)))
			}),
		).Children(func() {
			a.renderAppLogo(22)
			ui.Column().Style(s.Gap(0)).Children(func() {
				uikit.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(14), s.SingleLine(true))
				uikit.Text("jjgo v"+a.appVersion).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(func() s.Color { return a.currentTheme().PanelDivider }))

		navItem := func(tab SettingsTab, key string, icon *ui.SVG) {
			ui.DynamicOn(func() bool {
				_ = d.revSig.Get()
				return d.tabSig.Get() == tab
			}, func(active bool) {
				variant := uikit.ButtonGhost
				if active {
					variant = uikit.ButtonToolbar
				}
				uikit.Button("", variant).
					Key("settings-nav-"+key).
					Style(
						s.Width(s.Fill),
						s.Height(34),
						s.Dynamic(func() s.Attr {
							t := c.Theme()
							return s.Of(s.Padding(0, t.Space(2)), s.Radius(t.Radius))
						}),
					).
					Label(a.tr.T("settings.tab." + key)).
					Children(func() {
						ui.Row().Style(
							s.Width(s.Fill),
							s.Align(s.Center),
							s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
						).Children(func() {
							clr := s.Palette.TextMuted
							if active {
								clr = s.Palette.Accent
							}
							uikit.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(clr))
							attrs := []s.Attr{s.FontSize(13), s.SingleLine(true)}
							if active {
								attrs = append(attrs, s.FontWeight(s.Bold))
							} else {
								attrs = append(attrs, s.TextColor(s.Palette.TextMuted))
							}
							uikit.Text(a.tr.T("settings.tab." + key)).Style(attrs...)
							if tab == SettingsTabAbout {
								ui.Show(func() bool {
									_ = d.revSig.Get()
									return a.updateStatus.AvailableVersion != ""
								}, func() {
									ui.Spacer()
									ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(s.Palette.Accent))
								})
							}
						})
					}).
					OnClick(func() {
						d.Tab = tab
						d.tabSig.Set(tab)
						d.Scroll.ScrollTo(0, 0)
					})
			})
		}

		ui.Column().Style(
			s.Width(s.Fill),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(0.75)) }),
		).Children(func() {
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
	d := &a.settingsDlg
	ui.Column().Key("settings-body-col").Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		ui.DynamicOn(d.tabSig.Get, func(tab SettingsTab) {
			a.renderSettingsTabHeader(tab)
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(func() s.Color { return a.currentTheme().PanelDivider }))

		ui.ScrollView().Key("settings-scroll-body").TrackScroll(d.Scroll).Style(
			s.Grow(1),
			s.Basis(0),
			s.MinHeight(0),
			s.Width(s.Fill),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Of(s.Padding(t.Space(3)), s.Gap(t.Space(2.5)))
			}),
		).Children(func() {
			ui.DynamicOn(d.tabSig.Get, func(tab SettingsTab) {
				switch tab {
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
		})

		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(func() s.Color { return a.currentTheme().PanelDivider }))
		ui.Row().Key("settings-footer").Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Background(s.Palette.Surface),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Of(s.Padding(t.Space(2), t.Space(3)), s.Gap(t.Space(2)))
			}),
		).Children(func() {
			ui.Spacer()
			uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).Key("settings-cancel-btn").OnClick(func() {
				a.revertSettingsPreview()
				a.closeSettingsDialog()
			})
			uikit.Button(a.tr.T("dialog.save"), uikit.ButtonPrimary).Key("settings-save-btn").OnClick(func() {
				if a.applySettings() {
					a.closeSettingsDialog()
				}
			})
		})
	})
}

func (a *App) renderSettingsTabHeader(tab SettingsTab) {
	c := ui.Current()
	key := "appearance"
	icon := icons.Palette()
	switch tab {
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
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Background(s.Palette.Surface),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(s.Padding(t.Space(2.5), t.Space(3)), s.Gap(t.Space(2)))
		}),
	).Children(func() {
		uikit.Icon(icon).Style(s.Width(17), s.Height(17), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }))
		ui.Column().Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(0.25)) }),
		).Children(func() {
			uikit.Text(a.tr.T("settings.tab." + key)).Style(s.FontWeight(s.Bold), s.FontSize(15), s.SingleLine(true))
			uikit.Text(a.tr.T("settings.tab." + key + "_desc")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
		})
	})
}

func (a *App) settingsSectionCard(key, title string, body func()) {
	c := ui.Current()
	ui.Column().Key(key).Style(
		s.Width(s.Fill),
		s.NoShrink(true),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(
				s.Padding(t.Space(2.5)),
				s.Gap(t.Space(2)),
				s.BorderColor(a.currentTheme().SubtleBorder),
				s.Radius(t.Radius),
			)
		}),
	).Children(func() {
		if title != "" {
			uikit.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(13))
		}
		body()
	})
}

func (a *App) renderSettingsAppearanceTab() {
	a.renderSettingsThemeCard()
	a.renderSettingsLocaleScaleCard()
}

func (a *App) renderSettingsThemeCard() {
	c := ui.Current()
	d := &a.settingsDlg
	a.settingsSectionCard("sec-theme", a.tr.T("dialog.settings.theme"), func() {
		presets := theme.Presets()
		for row := 0; row < len(presets); row += 3 {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.25)) }),
			).Children(func() {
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
		ui.Show(func() bool {
			_ = d.revSig.Get()
			return theme.IsLiquidGlass(d.ThemeID)
		}, func() {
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
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(func() s.Color { return a.currentTheme().PanelDivider }))
			uikit.Text(a.tr.T("settings.appearance.backdrop")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Row().Key("settings-backdrop-row").Style(
				s.Width(s.Fill),
				s.Wrap(true),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) }),
			).Children(func() {
				for _, opt := range backdropOptions {
					opt := opt
					ui.DynamicOn(func() bool {
						_ = d.revSig.Get()
						return opt.id == backdropPreference(d.WindowBackdrop)
					}, func(active bool) {
						variant := uikit.ButtonOutline
						if active {
							variant = uikit.ButtonPrimary
						}
						uikit.Button(a.tr.T(opt.key), variant).
							Key("backdrop-" + opt.id).
							Style(s.Dynamic(func() s.Attr {
								t := c.Theme()
								return s.Padding(t.Space(0.75), t.Space(1.75))
							})).
							OnClick(func() {
								d.WindowBackdrop = opt.id
								a.previewSettings()
							})
					})
				}
			})
			uikit.Text(a.tr.T(backdropHint)).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
		})
	})
}

func (a *App) renderSettingsThemePresetCard(pr theme.PresetInfo) {
	c := ui.Current()
	d := &a.settingsDlg
	selected := func() bool {
		_ = d.revSig.Get()
		return d.ThemeID == pr.ID
	}
	uikit.Button("", uikit.ButtonGhost).
		Key("theme-card-"+pr.ID).
		Style(
			s.Grow(1),
			s.Basis(0),
			s.Background(s.Palette.Background),
			s.BorderWidth(1),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				border := a.currentTheme().SubtleBorder
				if selected() {
					border = t.Accent
				}
				return s.Of(
					s.Padding(t.Space(1.25), t.Space(1.5)),
					s.Radius(t.Radius),
					s.BorderColor(border),
				)
			}),
		).
		Children(func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.25)) }),
			).Children(func() {
				if theme.FollowsSystem(pr.ID) {
					lightBg, lightSurf, lightAcc, _ := theme.PresetPreview(pr.ID, false)
					darkBg, darkSurf, darkAcc, _ := theme.PresetPreview(pr.ID, true)
					ui.Row().Style(
						s.Width(33), s.Height(20), s.NoShrink(true),
						s.BorderWidth(1), s.Radius(4), s.Overflow(s.Clip),
						s.BorderColor(func() s.Color { return a.currentTheme().SubtleBorder }),
					).Children(func() {
						ui.Row().Style(s.Grow(1), s.Basis(0), s.Height(s.Fill), s.Background(lightBg), s.Padding(2.5, 2), s.Gap(1.5), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Box().Style(s.Width(6), s.Height(13), s.Radius(2), s.Background(lightSurf))
							ui.Box().Style(s.Width(4), s.Height(13), s.Radius(2), s.Background(lightAcc))
						})
						ui.Row().Style(s.Grow(1), s.Basis(0), s.Height(s.Fill), s.Background(darkBg), s.Padding(2.5, 2), s.Gap(1.5), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Box().Style(s.Width(6), s.Height(13), s.Radius(2), s.Background(darkSurf))
							ui.Box().Style(s.Width(4), s.Height(13), s.Radius(2), s.Background(darkAcc))
						})
					})
				} else {
					bg, surf, acc, txt := theme.PresetPreview(pr.ID, false)
					ui.Row().Style(
						s.Width(33), s.Height(20), s.NoShrink(true),
						s.Padding(2.5), s.Gap(2), s.Background(bg),
						s.BorderWidth(1), s.Radius(4),
						s.Align(s.Center), s.Justify(s.Center),
						s.BorderColor(func() s.Color { return a.currentTheme().SubtleBorder }),
					).Children(func() {
						ui.Box().Style(s.Width(9), s.Height(13), s.Radius(2), s.Background(surf))
						ui.Box().Style(s.Width(9), s.Height(13), s.Radius(2), s.Background(acc))
						ui.Box().Style(s.Width(4), s.Height(13), s.Radius(2), s.Background(txt))
					})
				}
				uikit.Text(a.tr.T(pr.LabelKey)).Style(
					s.FontSize(12), s.Grow(1), s.MinWidth(0),
					s.SingleLine(true), s.Ellipsis("…"),
					s.Dynamic(func() s.Attr {
						if selected() {
							return s.FontWeight(s.Bold)
						}
						return s.FontWeight(s.Regular)
					}),
				)
				ui.Show(selected, func() {
					uikit.Icon(icons.Check()).Style(s.Width(13), s.Height(13), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }))
				})
			})
		}).
		OnClick(func() {
			d.ThemeID = pr.ID
			a.previewSettings()
		})
}

func (a *App) renderSettingsLocaleScaleCard() {
	c := ui.Current()
	d := &a.settingsDlg
	btnPad := s.Dynamic(func() s.Attr {
		t := c.Theme()
		return s.Padding(t.Space(0.75), t.Space(1.75))
	})
	a.settingsSectionCard("sec-locale-scale", a.tr.T("dialog.settings.locale"), func() {
		locSelTrigger, locSel := uikit.Select(d.localeSig)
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
		locSelTrigger.Key("settings-locale-select").Style(s.Width(s.Fill)).Children(func() {
			uikit.Text(func() string { return locLabel(d.localeSig.Get()) }).Style(s.SingleLine(true))
		})
		locSel.Popup(func(_ ui.Element) {
			for _, v := range []string{"", i18n.LocaleZhHans, i18n.LocaleEn} {
				v := v
				locSel.Item(v).Children(func() { uikit.Text(locLabel(v)).Style(s.SingleLine(true)) })
			}
		})

		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(func() s.Color { return a.currentTheme().PanelDivider }))

		uikit.Text(a.tr.T("settings.appearance.zoom")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) }),
		).Children(func() {
			for _, z := range []float32{0.85, 0.90, 1.00, 1.10, 1.25} {
				zoom := z
				label := fmt.Sprintf("%d%%", int(zoom*100+0.5))
				ui.DynamicOn(func() bool {
					_ = d.revSig.Get()
					return d.UIZoom >= zoom-0.02 && d.UIZoom <= zoom+0.02
				}, func(active bool) {
					variant := uikit.ButtonOutline
					if active {
						variant = uikit.ButtonPrimary
					}
					uikit.Button(label, variant).Key("zoom-" + label).Style(btnPad).OnClick(func() {
						d.UIZoom = zoom
						a.previewSettings()
					})
				})
			}
		})

		uikit.Text(a.tr.T("settings.appearance.density")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Width(s.Fill), s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) })).Children(func() {
			for _, item := range []struct{ id, key string }{
				{"compact", "settings.appearance.density_compact"},
				{"comfortable", "settings.appearance.density_comfortable"},
				{"spacious", "settings.appearance.density_spacious"},
			} {
				item := item
				ui.DynamicOn(func() bool {
					_ = d.revSig.Get()
					return d.RowDensity == item.id
				}, func(active bool) {
					variant := uikit.ButtonOutline
					if active {
						variant = uikit.ButtonPrimary
					}
					uikit.Button(a.tr.T(item.key), variant).Key("density-" + item.id).Style(btnPad).OnClick(func() {
						d.RowDensity = item.id
						a.previewSettings()
					})
				})
			}
		})

		uikit.Text(a.tr.T("settings.appearance.diff_layout")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Width(s.Fill), s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) })).Children(func() {
			for _, item := range []struct{ id, key string }{
				{"split", "diff.layout.split"},
				{"unified", "diff.layout.unified"},
			} {
				item := item
				ui.DynamicOn(func() bool {
					_ = d.revSig.Get()
					return d.DefaultDiffLayout == item.id
				}, func(active bool) {
					variant := uikit.ButtonOutline
					if active {
						variant = uikit.ButtonPrimary
					}
					uikit.Button(a.tr.T(item.key), variant).Key("diff-def-" + item.id).Style(btnPad).OnClick(func() {
						d.DefaultDiffLayout = item.id
						bumpSignal(&d.revSig)
					})
				})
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
	familySig   *ui.Signal[string]
	size        *float32
	minSize     float32
	maxSize     float32
	presets     []struct{ label, val string }
}

func (a *App) renderSettingsFontsTab() {
	d := &a.settingsDlg
	baseTheme := theme.Resolve(d.ThemeID, ui.Untrack(a.currentTheme).Dark)
	defaultUIFont := baseTheme.UI.Font
	defaultMonoFont := baseTheme.MonoFont.Family

	a.renderSettingsFontCard(&settingsFontCardSpec{
		cardKey:     "sec-ui-font",
		titleKey:    "settings.fonts.ui_section",
		presetKey:   "uifont-",
		inputKey:    "ui-font-input",
		decKey:      "ui-font-dec",
		incKey:      "ui-font-inc",
		defaultFont: defaultUIFont,
		family:      &d.UIFontFamily,
		familySig:   d.uiFontFamilySig,
		size:        &d.UIFontSize,
		minSize:     11,
		maxSize:     18,
		presets: []struct{ label, val string }{
			{"Default Stack", ""},
			{"Segoe UI", "Segoe UI"},
			{"Microsoft YaHei UI", "Microsoft YaHei UI"},
		},
	})
	a.renderSettingsFontCard(&settingsFontCardSpec{
		cardKey:     "sec-mono-font",
		titleKey:    "settings.fonts.mono_section",
		presetKey:   "monofont-",
		inputKey:    "mono-font-input",
		decKey:      "mono-font-dec",
		incKey:      "mono-font-inc",
		defaultFont: defaultMonoFont,
		family:      &d.MonoFontFamily,
		familySig:   d.monoFontFamilySig,
		size:        &d.MonoFontSize,
		minSize:     10,
		maxSize:     20,
		presets: []struct{ label, val string }{
			{"Default Stack", ""},
			{"JetBrains Mono", "JetBrains Mono, Microsoft YaHei UI"},
			{"Cascadia Mono", "Cascadia Mono, Microsoft YaHei UI"},
			{"Consolas", "Consolas, Microsoft YaHei UI"},
		},
	})
	a.renderSettingsFontPreviewCard(defaultUIFont, defaultMonoFont)
}

func (a *App) renderSettingsFontCard(spec *settingsFontCardSpec) {
	c := ui.Current()
	d := &a.settingsDlg
	mono := func() string { return a.currentTheme().MonoFont.Family }
	a.settingsSectionCard(spec.cardKey, a.tr.T(spec.titleKey), func() {
		uikit.Text(a.tr.T("settings.fonts.family")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) }),
		).Children(func() {
			for _, preset := range spec.presets {
				preset := preset
				ui.DynamicOn(func() bool {
					return strings.TrimSpace(spec.familySig.Get()) == preset.val
				}, func(active bool) {
					variant := uikit.ButtonOutline
					if active {
						variant = uikit.ButtonPrimary
					}
					uikit.Button(preset.label, variant).
						Key(spec.presetKey + preset.label).
						Style(s.Dynamic(func() s.Attr {
							t := c.Theme()
							return s.Padding(t.Space(0.5), t.Space(1.5))
						})).
						OnClick(func() {
							*spec.family = preset.val
							spec.familySig.Set(preset.val)
							a.previewSettings()
						})
				})
			}
		})
		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
		).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				uikit.TextInput(spec.familySig).Key(spec.inputKey).
					Placeholder(spec.defaultFont).
					Style(s.Width(s.Fill)).
					OnChange(func() {
						*spec.family = spec.familySig.Peek()
						a.previewSettings()
					})
			})
			ui.Row().Style(s.Align(s.Center), s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) })).Children(func() {
				uikit.Text(a.tr.T("settings.fonts.size")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				stepBtnStyle := s.Of(s.Width(26), s.Height(26), s.Padding(0), s.Align(s.Center), s.Justify(s.Center))
				uikit.Button("-", uikit.ButtonOutline).Key(spec.decKey).Style(stepBtnStyle).
					Disabled(func() bool { _ = d.revSig.Get(); return *spec.size <= spec.minSize }).
					OnClick(func() {
						*spec.size = max(spec.minSize, *spec.size-0.5)
						a.previewSettings()
					})
				uikit.Text(func() string { _ = d.revSig.Get(); return fmt.Sprintf("%.1f", *spec.size) }).
					Style(s.Font(mono), s.Width(36))
				uikit.Button("+", uikit.ButtonOutline).Key(spec.incKey).Style(stepBtnStyle).
					Disabled(func() bool { _ = d.revSig.Get(); return *spec.size >= spec.maxSize }).
					OnClick(func() {
						*spec.size = min(spec.maxSize, *spec.size+0.5)
						a.previewSettings()
					})
			})
		})
	})
}

func (a *App) renderSettingsFontPreviewCard(defaultUIFont, defaultMonoFont string) {
	c := ui.Current()
	d := &a.settingsDlg
	uiFam := func() string {
		if v := strings.TrimSpace(d.uiFontFamilySig.Get()); v != "" {
			return v
		}
		return defaultUIFont
	}
	monoFam := func() string {
		if v := strings.TrimSpace(d.monoFontFamilySig.Get()); v != "" {
			return v
		}
		return defaultMonoFont
	}
	uiSz := func() float32 { _ = d.revSig.Get(); return d.UIFontSize }
	monoSz := func() float32 { _ = d.revSig.Get(); return d.MonoFontSize }

	a.settingsSectionCard("sec-font-preview", a.tr.T("settings.fonts.preview_title"), func() {
		uikit.Text(a.tr.T("settings.fonts.preview_ui")).Style(s.Font(uiFam), s.FontSize(uiSz))
		ui.Column().Style(
			s.Width(s.Fill),
			s.BorderWidth(1),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Of(
					s.Padding(t.Space(2)),
					s.Gap(t.Space(0.75)),
					s.Background(a.currentTheme().ConsoleBg),
					s.BorderColor(a.currentTheme().SubtleBorder),
					s.Radius(t.Radius),
				)
			}),
		).Children(func() {
			uikit.Text("qpvuntsm  @  feat: refine desktop typography & layout").Style(
				s.Font(monoFam), s.FontSize(monoSz), s.FontWeight(s.Bold),
				s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }),
			)
			uikit.Text("- base.FontSize = 13").Style(
				s.Font(monoFam), s.FontSize(monoSz),
				s.TextColor(func() s.Color { return a.currentTheme().Deleted }),
			)
			uikit.Text("+ base.FontSize = cfg.UIFontSize // 0123456789").Style(
				s.Font(monoFam), s.FontSize(monoSz),
				s.TextColor(func() s.Color { return a.currentTheme().Added }),
			)
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			uikit.Button(a.tr.T("settings.fonts.reset"), uikit.ButtonOutline).Key("fonts-reset-btn").OnClick(func() {
				d.UIFontFamily = ""
				d.UIFontSize = config.DefaultUIFontSize
				d.MonoFontFamily = ""
				d.MonoFontSize = config.DefaultMonoFontSize
				d.uiFontFamilySig.Set("")
				d.monoFontFamilySig.Set("")
				a.previewSettings()
			})
		})
	})
}

func (a *App) renderSettingsJujutsuTab() {
	a.renderSettingsJJEnvCard()
	a.renderSettingsJJConfigCard()
	a.renderSettingsJJBehaviorCard()
}

func (a *App) renderSettingsJJEnvCard() {
	c := ui.Current()
	d := &a.settingsDlg
	a.settingsSectionCard("sec-jj-env", a.tr.T("settings.jj.env_section"), func() {
		uikit.Text(a.tr.T("dialog.settings.jj_binary")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) }),
		).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				uikit.TextInput(d.jjBinarySig).Key("settings-jj-bin").Style(s.Width(s.Fill))
			})
			uikit.Button(a.tr.T("settings.jj.detect"), uikit.ButtonSecondary).Key("settings-jj-detect").
				Disabled(func() bool { _ = d.revSig.Get(); return d.JJLoading }).
				OnClick(func() {
					d.LoadGen++
					a.loadSettingsDiagnostics()
				})
		})
		ui.DynamicOn(d.revSig.Get, func(_ uint64) {
			if d.JJVersion != "" {
				uikit.Badge(d.JJVersion, uikit.BadgeOptions{Tone: uikit.BadgeSuccess})
			} else if d.JJErr != "" {
				uikit.Text(d.JJErr).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
			} else {
				uikit.Text(a.tr.T("settings.jj.version_unknown")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			}
		})
	})
}

func (a *App) renderSettingsJJConfigCard() {
	c := ui.Current()
	d := &a.settingsDlg
	a.settingsSectionCard("sec-jj-cfg", a.tr.T("settings.jj.config_section"), func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) }),
		).Children(func() {
			uikit.Text(a.tr.T("settings.jj.scope")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			for _, sc := range []struct {
				id, key string
				dis     bool
			}{
				{"user", "settings.jj.scope_user", false},
				{"repo", "settings.jj.scope_repo", a.activeProject() == nil},
			} {
				sc := sc
				ui.DynamicOn(func() bool {
					_ = d.revSig.Get()
					return d.JJConfigScope == sc.id
				}, func(active bool) {
					variant := uikit.ButtonOutline
					if active {
						variant = uikit.ButtonPrimary
					}
					uikit.Button(a.tr.T(sc.key), variant).
						Key("jj-scope-" + sc.id).
						Disabled(sc.dis).
						Style(s.Dynamic(func() s.Attr {
							t := c.Theme()
							return s.Padding(t.Space(0.5), t.Space(1.5))
						})).
						OnClick(func() {
							if d.JJConfigScope != sc.id {
								d.JJConfigScope = sc.id
								d.LoadGen++
								a.loadSettingsDiagnostics()
							}
						})
				})
			}
		})

		fieldPair := func(k1, l1 string, s1 *ui.Signal[string], k2, l2 string, s2 *ui.Signal[string]) {
			ui.Row().Style(s.Width(s.Fill), s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) })).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) })).Children(func() {
					uikit.Text(a.tr.T(l1)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					uikit.TextInput(s1).Key(k1).Style(s.Width(s.Fill))
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) })).Children(func() {
					uikit.Text(a.tr.T(l2)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					uikit.TextInput(s2).Key(k2).Style(s.Width(s.Fill))
				})
			})
		}
		fieldPair("jj-cfg-name", "settings.jj.user_name", d.jjUserNameSig, "jj-cfg-email", "settings.jj.user_email", d.jjUserEmailSig)
		fieldPair("jj-cfg-diff-ed", "settings.jj.diff_editor", d.jjDiffEditorSig, "jj-cfg-merge-ed", "settings.jj.merge_editor", d.jjMergeEditorSig)

		ui.Show(func() bool { _ = d.revSig.Get(); return d.JJStatusMsg != "" }, func() {
			uikit.Text(func() string { _ = d.revSig.Get(); return d.JJStatusMsg }).Style(s.FontSize(12), s.TextColor(s.Palette.Success))
		})

		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) }),
		).Children(func() {
			uikit.Button(a.tr.T("settings.jj.apply_config"), uikit.ButtonPrimary).Key("jj-cfg-apply").
				Disabled(func() bool { _ = d.revSig.Get(); return d.JJLoading }).
				OnClick(a.applyJJConfigFromSettings)
			openDisabled := func() bool {
				_ = d.revSig.Get()
				return d.JJLoading || strings.TrimSpace(d.JJConfigPath) == ""
			}
			openLabel := func() string {
				_ = d.revSig.Get()
				if !openDisabled() && !d.JJConfigExists {
					return a.tr.T("settings.jj.create_config")
				}
				return a.tr.T("settings.jj.open_config")
			}
			uikit.Button(openLabel, uikit.ButtonOutline).Key("jj-cfg-open").
				Disabled(openDisabled).
				OnClick(func() {
					cfgPath := strings.TrimSpace(d.JJConfigPath)
					if cfgPath == "" {
						a.pushToast(uikit.ToastError, "jj config path is unavailable")
						return
					}
					if _, err := os.Stat(cfgPath); errors.Is(err, os.ErrNotExist) {
						d.JJConfigExists = false
						bumpSignal(&d.revSig)
						a.openConfirmDialog(ConfirmDialogState{
							Open:    true,
							Title:   a.tr.T("settings.jj.create_config_title"),
							Message: a.tr.T("settings.jj.create_config_msg"),
							OnConfirm: func() {
								if err := a.createJJConfigFile(); err != nil {
									a.pushToast(uikit.ToastError, err.Error())
									return
								}
								if err := a.execLaunchPath(cfgPath, false, true); err != nil {
									a.pushToast(uikit.ToastError, err.Error())
								}
							},
						})
						return
					}
					if err := a.execLaunchPath(cfgPath, false, true); err != nil {
						a.pushToast(uikit.ToastError, err.Error())
					}
				})
			if p := a.activeProject(); p != nil {
				uikit.Button(a.tr.T("settings.jj.open_doctor"), uikit.ButtonOutline).Key("jj-cfg-doctor").OnClick(func() {
					a.closeSettingsDialog()
					a.openDoctorDialog(p)
				})
			}
		})
	})
}

func (a *App) renderSettingsJJBehaviorCard() {
	c := ui.Current()
	d := &a.settingsDlg
	a.settingsSectionCard("sec-jj-behavior", a.tr.T("settings.jj.behavior_section"), func() {
		uikit.Checkbox(d.hideGitRefsSig, a.tr.T("settings.jj.hide_git_refs")).Key("settings-hide-git-refs")
		ui.Watch(d.hideGitRefsSig.Get, func(v, _ bool) {
			d.HideGitTrackingRefs = v
			a.previewSettings()
		})
		uikit.Checkbox(d.confirmChunkRevertSig, a.tr.T("settings.jj.confirm_chunk_revert")).Key("settings-confirm-chunk-revert")
		ui.Watch(d.confirmChunkRevertSig.Get, func(v, _ bool) {
			d.ConfirmChunkRevert = v
			a.previewSettings()
		})

		uikit.Text(a.tr.T("settings.jj.annotate_fields")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		annCount := func() int {
			n := 0
			if d.annotateChangeIDSig.Get() {
				n++
			}
			if d.annotateAuthorSig.Get() {
				n++
			}
			if d.annotateTimeSig.Get() {
				n++
			}
			return n
		}
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
		).Children(func() {
			annCheck := func(key, labelKey string, sig *ui.Signal[bool], target *bool) {
				uikit.Checkbox(sig, a.tr.T(labelKey)).Key(key).Disabled(func() bool {
					return sig.Get() && annCount() <= 1
				})
				ui.Watch(sig.Get, func(v, _ bool) {
					*target = v
					a.previewSettings()
				})
			}
			annCheck("settings-ann-change-id", "diff.annotate.field_change_id", d.annotateChangeIDSig, &d.AnnotateShowChangeID)
			annCheck("settings-ann-author", "diff.annotate.field_author", d.annotateAuthorSig, &d.AnnotateShowAuthor)
			annCheck("settings-ann-time", "diff.annotate.field_time", d.annotateTimeSig, &d.AnnotateShowTime)
		})

		uikit.Text(a.tr.T("dialog.settings.bm_mode")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		bmSelTrigger, bmSel := uikit.Select(d.bookmarkModeSig)
		bmLabel := func(v string) string {
			if v == "edit" {
				return a.tr.T("dialog.settings.bm_mode_edit")
			}
			return a.tr.T("dialog.settings.bm_mode_new")
		}
		bmSelTrigger.Key("settings-bm-mode-select").Style(s.Width(s.Fill)).Children(func() {
			uikit.Text(func() string { return bmLabel(d.bookmarkModeSig.Get()) }).Style(s.SingleLine(true))
		})
		bmSel.Popup(func(_ ui.Element) {
			for _, v := range []string{"new", "edit"} {
				v := v
				bmSel.Item(v).Children(func() { uikit.Text(bmLabel(v)).Style(s.SingleLine(true)) })
			}
		})

		uikit.Text(a.tr.T("settings.jj.clone_dir")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Width(s.Fill), s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) })).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				uikit.TextInput(d.cloneDirSig).Key("settings-clone-dir").Style(s.Width(s.Fill))
			})
			uikit.Button(a.tr.T("settings.jj.browse"), uikit.ButtonOutline).Key("settings-clone-browse").OnClick(func() {
				a.goBG(func() {
					dir, err := a.openDirDialog()
					a.postUI(func() {
						if err == nil && strings.TrimSpace(dir) != "" {
							clean := filepath.Clean(dir)
							d.DefaultCloneDir = clean
							d.cloneDirSig.Set(clean)
						}
					})
				})
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) })).Children(func() {
			numCol := func(key, labelKey string, sig *ui.Signal[string]) {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) })).Children(func() {
					uikit.Text(a.tr.T(labelKey)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					uikit.TextInput(sig).Key(key).Style(s.Width(s.Fill))
				})
			}
			numCol("settings-log-limit", "dialog.settings.log_limit", d.logLimitSig)
			numCol("settings-remote-timeout", "dialog.settings.remote_timeout", d.remoteTimeoutSig)
			numCol("settings-max-preview", "settings.jj.max_preview_mb", d.maxPreviewMBSig)
		})
	})
}

func (a *App) renderSettingsIntegrationsTab() {
	c := ui.Current()
	d := &a.settingsDlg

	a.settingsSectionCard("sec-int-gh", a.tr.T("settings.int.github_title"), func() {
		ui.DynamicOn(d.revSig.Get, func(_ uint64) {
			if d.GHChecking {
				uikit.Text(a.tr.T("settings.int.gh_checking")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			} else if d.GHLogin != "" {
				uikit.Badge(a.tr.Tf("settings.int.gh_connected", d.GHLogin), uikit.BadgeOptions{Tone: uikit.BadgeSuccess})
			} else {
				uikit.Text(a.tr.T("settings.int.gh_unavailable")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			}
			hasPAT := (a.cfg.EncryptedGitHubPAT != "" || a.cfg.GitHubPATRef != nil) && !d.ClearPAT
			if hasPAT {
				uikit.Text(a.tr.T("settings.int.pat_saved")).Style(s.FontSize(12), s.TextColor(s.Palette.Success))
			} else {
				uikit.Text(a.tr.T("settings.int.pat_empty")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			}
			ui.Row().Style(s.Width(s.Fill), s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) })).Children(func() {
				uikit.Button(a.tr.T("settings.int.open_import"), uikit.ButtonOutline).Key("settings-open-gh").OnClick(func() {
					a.closeSettingsDialog()
					a.openGitHubImportDialog()
				})
				if hasPAT {
					uikit.Button(a.tr.T("settings.int.clear_pat"), uikit.ButtonOutline).
						Key("settings-clear-pat").
						Style(s.TextColor(s.Palette.Danger)).
						OnClick(func() {
							d.ClearPAT = true
							bumpSignal(&d.revSig)
						})
				}
			})
		})
	})

	a.settingsSectionCard("sec-int-safety", a.tr.T("settings.int.safety_title"), func() {
		uikit.Checkbox(d.reviewGuardSig, a.tr.T("dialog.settings.review_guard")).Key("settings-review-guard")
		uikit.Text(a.tr.T("review.git_store_help")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill))
		uikit.Text(a.tr.T("dialog.settings.self_aliases")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		uikit.TextInput(d.selfAliasesSig).Key("settings-self-aliases").
			Placeholder(a.tr.T("dialog.settings.self_aliases_placeholder")).Style(s.Width(s.Fill))
		uikit.Text(a.tr.T("settings.int.safety_hint")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})

	a.settingsSectionCard("sec-int-terminal", a.tr.T("settings.int.terminal_title"), func() {
		uikit.Text(a.tr.T("settings.int.terminal_cmd")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		uikit.TextInput(d.terminalCmdSig).Key("settings-terminal-cmd").
			Placeholder(a.tr.T("settings.int.terminal_placeholder")).Style(s.Width(s.Fill))
		uikit.Text(a.tr.T("settings.int.terminal_hint")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill))
	})
}

func (a *App) renderSettingsShortcutsTab() {
	c := ui.Current()
	d := &a.settingsDlg
	mono := func() string { return a.currentTheme().MonoFont.Family }

	ui.Column().Key("sec-shortcuts-wrap").Style(
		s.Width(s.Fill),
		s.NoShrink(true),
		s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
	).Children(func() {
		uikit.TextInput(d.shortcutQuerySig, uikit.TextInputOptions{
			LeadingIcon: icons.Search(),
		}).Key("settings-shortcut-search").
			Placeholder(a.tr.T("settings.shortcuts.search")).Style(s.Width(s.Fill))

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

		ui.DynamicOn(d.shortcutQuerySig.Get, func(raw string) {
			query := strings.ToLower(strings.TrimSpace(raw))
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
						ui.Row().Style(
							s.Width(s.Fill),
							s.Align(s.Center),
							s.Dynamic(func() s.Attr { return s.Padding(c.Theme().Space(0.5), 0) }),
						).Children(func() {
							uikit.Text(a.tr.T(it[0])).Style(s.FontSize(12.5), s.Grow(1), s.MinWidth(0))
							ui.Row().Style(
								s.Padding(2, 8),
								s.Background(s.Palette.Background),
								s.BorderWidth(1),
								s.Radius(5),
								s.BorderColor(func() s.Color { return a.currentTheme().SubtleBorder }),
							).Children(func() {
								uikit.Text(it[1]).Style(s.Font(mono), s.FontSize(11.5), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }), s.SingleLine(true))
							})
						})
					}
				})
			}
			if !matchedAny {
				uikit.Text(a.tr.T("settings.shortcuts.empty")).Style(s.TextColor(s.Palette.TextMuted))
			}
		})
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
	a.renderSettingsAboutUpdatesCard()
	a.renderSettingsAboutInfoCards()
}

func (a *App) renderSettingsAboutUpdatesCard() {
	c := ui.Current()
	d := &a.settingsDlg
	a.settingsSectionCard("sec-about-updates", a.tr.T("settings.update.title"), func() {
		ui.DynamicOn(d.revSig.Get, func(_ uint64) {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Wrap(true),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
			).Children(func() {
				switch {
				case a.updateStatus.AvailableVersion != "":
					uikit.Badge(a.tr.Tf("settings.update.status_available", a.updateStatus.AvailableVersion), uikit.BadgeOptions{Tone: uikit.BadgeAccent})
				case !a.updateStatus.Enabled:
					uikit.Badge(a.tr.T("settings.update.status_dev"), uikit.BadgeOptions{Tone: uikit.BadgeNeutral})
				default:
					uikit.Badge(a.tr.T("settings.update.status_uptodate"), uikit.BadgeOptions{Tone: uikit.BadgeSuccess})
				}
				ui.Spacer()
				uikit.Button(a.tr.T("settings.update.check_now"), uikit.ButtonPrimary).
					Key("update-check-now").
					Style(s.Dynamic(func() s.Attr {
						t := c.Theme()
						return s.Padding(t.Space(0.75), t.Space(2))
					})).
					OnClick(a.checkForUpdates)
			})

			lastCheckText := a.tr.T("settings.update.last_check_never")
			if !a.updateStatus.LastCheck.IsZero() {
				lastCheckText = a.tr.Tf("settings.update.last_check", a.updateStatus.LastCheck.Local().Format("2006-01-02 15:04"))
			}
			uikit.Text(lastCheckText).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			if !a.updateStatus.Enabled {
				uikit.Text(a.tr.T("settings.update.dev_hint")).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
			}
		})

		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(3)) }),
		).Children(func() {
			disabled := func() bool { _ = d.revSig.Get(); return !a.updateStatus.Enabled }
			uikit.Checkbox(d.updateAutoCheckSig, a.tr.T("settings.update.auto_check")).Key("update-auto-check").Disabled(disabled)
			ui.Watch(d.updateAutoCheckSig.Get, func(_, _ bool) { d.UpdatePrefsDirty = true })
			uikit.Checkbox(d.updateAutoDownloadSig, a.tr.T("settings.update.auto_download")).Key("update-auto-download").Disabled(disabled)
			ui.Watch(d.updateAutoDownloadSig.Get, func(_, _ bool) { d.UpdatePrefsDirty = true })
		})

		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(func() s.Color { return a.currentTheme().PanelDivider }))
		a.renderSettingsUpdateMirrorsSection()
	})
}

func (a *App) renderSettingsUpdateMirrorsSection() {
	c := ui.Current()
	d := &a.settingsDlg
	mono := func() string { return a.currentTheme().MonoFont.Family }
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

	ui.DynamicOn(d.revSig.Get, func(_ uint64) {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Wrap(true),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
		).Children(func() {
			uikit.Text(a.tr.T("settings.update.mirror_title")).Style(s.FontWeight(s.Bold), s.FontSize(12.5))
			if lbl := activeLabel(a.updateStatus.ActiveMirror); lbl != "" {
				uikit.Text(a.tr.Tf("settings.update.mirror_active", lbl)).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
			}
			ui.Spacer()
			probeLabel := a.tr.T("settings.update.mirror_probe_btn")
			if a.updateProbing {
				probeLabel = a.tr.T("settings.update.mirror_probing")
			}
			uikit.Button(probeLabel, uikit.ButtonOutline).
				Key("update-probe-mirrors").
				Style(s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Padding(t.Space(0.5), t.Space(1.5))
				})).
				Disabled(a.updateProbing || a.onProbeUpdateMirrors == nil).
				OnClick(a.startUpdateMirrorProbe)
		})

		ui.Row().Key("update-mirror-presets").Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) }),
		).Children(func() {
			presetBtn := func(key, label, targetVal, customVal string, active bool) {
				variant := uikit.ButtonOutline
				if active {
					variant = uikit.ButtonPrimary
				}
				uikit.Button(label, variant).
					Key("update-preset-"+key).
					Style(s.Dynamic(func() s.Attr {
						t := c.Theme()
						return s.Padding(t.Space(0.5), t.Space(1.5))
					})).
					OnClick(func() {
						d.UpdateMirror = targetVal
						d.UpdateCustomMirror = customVal
						d.UpdateMirrorErr = ""
						d.updateCustomMirrorSig.Set(customVal)
						bumpSignal(&d.revSig)
					})
			}
			presetBtn("auto", a.tr.T("settings.update.mirror_preset_auto"), config.UpdateMirrorAuto, "", d.UpdateMirror == config.UpdateMirrorAuto)
			for _, pr := range presets {
				presetBtn(pr.ID, pr.Label, pr.URL, pr.URL, strings.EqualFold(d.UpdateMirror, pr.URL))
			}
			presetBtn("direct", a.tr.T("settings.update.mirror_preset_direct"), config.UpdateMirrorDirect, "", d.UpdateMirror == config.UpdateMirrorDirect)
		})

		probeByURL := make(map[string]UpdateMirrorProbe, len(a.updateStatus.ProbeResults))
		for _, r := range a.updateStatus.ProbeResults {
			probeByURL[strings.ToLower(r.URL)] = r
		}
		ui.Row().Key("update-probe-cards").Style(
			s.Width(s.Fill),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.25)) }),
		).Children(func() {
			for _, pr := range presets {
				r, hasProbe := probeByURL[strings.ToLower(pr.URL)]
				isSelected := strings.EqualFold(a.updateStatus.ActiveMirror, pr.URL)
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
				ui.Column().Key("update-probe-card-"+pr.ID).Style(
					s.Grow(1),
					s.Basis(0),
					s.MinWidth(0),
					s.Background(s.Palette.Background),
					s.BorderWidth(1),
					s.Dynamic(func() s.Attr {
						t := c.Theme()
						border := a.currentTheme().SubtleBorder
						if isSelected {
							border = t.Accent
						}
						return s.Of(
							s.Padding(t.Space(1), t.Space(1.5)),
							s.Gap(t.Space(0.25)),
							s.BorderColor(border),
							s.Radius(t.Radius),
						)
					}),
				).Children(func() {
					attrs := []s.Attr{s.FontSize(11.5), s.SingleLine(true), s.Ellipsis("…")}
					if isSelected {
						attrs = append(attrs, s.FontWeight(s.Bold))
					}
					uikit.Text(pr.Label).Style(attrs...)
					uikit.Text(statusText).Style(s.Font(mono), s.FontSize(11), s.TextColor(statusColor), s.SingleLine(true))
				})
			}
		})
	})

	uikit.Text(a.tr.T("settings.update.mirror_custom_label")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) }),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			uikit.TextInput(d.updateCustomMirrorSig).Key("update-mirror-custom").
				Placeholder(a.tr.T("settings.update.mirror_custom_placeholder")).
				Style(s.Width(s.Fill)).
				OnChange(func() {
					trimmed := strings.TrimSpace(d.updateCustomMirrorSig.Peek())
					if trimmed == "" {
						d.UpdateMirror = config.UpdateMirrorDirect
					} else {
						d.UpdateMirror = trimmed
					}
					d.UpdateMirrorErr = ""
					bumpSignal(&d.revSig)
				})
		})
		uikit.Button(a.tr.T("settings.update.mirror_reset"), uikit.ButtonOutline).
			Key("update-mirror-reset").
			Style(s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Padding(t.Space(0.5), t.Space(1.5))
			})).
			OnClick(func() {
				d.UpdateMirror = config.UpdateMirrorAuto
				d.UpdateCustomMirror = ""
				d.UpdateFallbackDirect = true
				d.UpdateMirrorErr = ""
				d.updateCustomMirrorSig.Set("")
				d.updateFallbackSig.Set(true)
				bumpSignal(&d.revSig)
			})
	})
	ui.Show(func() bool { _ = d.revSig.Get(); return d.UpdateMirrorErr != "" }, func() {
		uikit.Text(func() string { _ = d.revSig.Get(); return d.UpdateMirrorErr }).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
	})

	uikit.Checkbox(d.updateFallbackSig, a.tr.T("settings.update.mirror_fallback")).Key("update-fallback-direct")
	uikit.Text(a.tr.T("settings.update.security_note")).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
}

func (a *App) renderSettingsAboutInfoCards() {
	c := ui.Current()
	d := &a.settingsDlg
	mono := func() string { return a.currentTheme().MonoFont.Family }

	a.settingsSectionCard("sec-about-hero", "", func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(3)) }),
		).Children(func() {
			a.renderAppLogo(56)
			ui.Column().Style(
				s.Grow(1),
				s.MinWidth(0),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(0.5)) }),
			).Children(func() {
				uikit.Text("jjgo").Style(s.FontWeight(s.Bold), s.FontSize(18))
				uikit.Text(a.tr.T("app.tagline")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12.5))
				uikit.Badge("v"+a.appVersion, uikit.BadgeOptions{Tone: uikit.BadgeAccent})
			})
		})
	})

	dataDir := a.dataDir
	jjVer := func() string {
		_ = d.revSig.Get()
		if d.JJVersion != "" {
			return d.JJVersion
		}
		return a.cfg.JJBinary
	}

	a.settingsSectionCard("sec-about-diag", a.tr.T("settings.about.diag_title"), func() {
		row := func(label string, val any) {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
			).Children(func() {
				uikit.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(150))
				switch v := val.(type) {
				case func() string:
					uikit.Text(v).Style(s.Font(mono), s.FontSize(12), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
				case string:
					uikit.Text(v).Style(s.Font(mono), s.FontSize(12), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
				}
			})
		}
		row(a.tr.T("settings.about.app_version"), a.appVersion)
		row(a.tr.T("settings.about.go_version"), runtime.Version())
		row(a.tr.T("settings.about.jj_version"), jjVer)
		if dataDir != "" {
			row(a.tr.T("settings.about.data_dir"), dataDir)
		}

		ui.Row().Style(s.Width(s.Fill), s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) })).Children(func() {
			if dataDir != "" {
				uikit.Button(a.tr.T("settings.about.open_data"), uikit.ButtonOutline).Key("about-open-data").OnClick(func() {
					if err := a.execLaunchPath(dataDir, true, false); err != nil {
						a.pushToast(uikit.ToastError, err.Error())
					}
				})
			}
			uikit.Button(a.tr.T("settings.about.copy_diag"), uikit.ButtonSecondary).Key("about-copy-diag").OnClick(func() {
				ver := d.JJVersion
				if ver == "" {
					ver = a.cfg.JJBinary
				}
				diag := fmt.Sprintf("jjgo: %s\nGo: %s\nOS/Arch: %s/%s\njj: %s\nDataDir: %s",
					a.appVersion, runtime.Version(), runtime.GOOS, runtime.GOARCH, ver, dataDir)
				c.WriteClipboard(diag)
				a.pushToast(uikit.ToastSuccess, a.tr.T("toast.copied"))
			})
		})
	})

	a.settingsSectionCard("sec-about-credits", a.tr.T("settings.about.credits_title"), func() {
		uikit.Text(a.tr.T("settings.about.credits_body")).Style(s.FontSize(12.5), s.TextColor(s.Palette.TextMuted))
	})
}
