package uiapp

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/components/command"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/theme"
	"jjgo/internal/uiapp/oslaunch"
	"jjgo/internal/workspace"
	"jjgo/resources"
)

const (
	defaultOpLogLimit           = 100
	compactToolbarWidth float32 = 900
)

// UpdateMirrorProbe 描述单个国内镜像节点的测速结果（UI 解耦副本）。
type UpdateMirrorProbe struct {
	ID        string
	Name      string
	URL       string
	LatencyMS int64
	Error     string
}

// UpdateStatus 描述应用自更新插件与镜像测速的当前快照。
type UpdateStatus struct {
	Enabled            bool
	AvailableVersion   string
	LastCheck          time.Time
	AutomaticChecks    bool
	AutomaticDownloads bool
	ActiveMirror       string
	ProbeResults       []UpdateMirrorProbe
}

// Options 配置新的 App 实例。
type Options struct {
	ConfigPath           string
	ConfigLoadError      error
	ReviewsDir           string
	Config               config.Config
	Translator           *i18n.Translator
	Runner               *jj.ExecRunner
	WatcherFactory       workspace.WatcherFactory
	PostUI               func(func())
	OpenDirDialog        func() (string, error)
	LaunchTerminal       func(repoDir, configuredCmd string) error
	OnLocaleSync         func(locale string)
	OnThemeSync          func(dark, followSystem bool)
	OnBackdropSync       func(backdrop theme.WindowBackdrop)
	OnCheckForUpdates    func()
	OnUpdateMirrorSync   func(mirror string, fallbackDirect bool)
	OnUpdatePrefsSync    func(autoCheck, autoDownload bool)
	OnProbeUpdateMirrors func(ctx context.Context) (activeMirror string, results []UpdateMirrorProbe)
	OnExit               func()
	EmbeddedHeader       bool
	AppVersion           string
}

// App 持有应用状态、多项目工作区管理器以及原生 MyGo + Onevra UI。
type App struct {
	importUI             githubImportState
	cfgPath              string
	dataDir              string
	reviewsDir           string
	cfg                  config.Config
	tr                   *i18n.Translator
	theme                theme.AppTheme
	runner               *jj.ExecRunner
	wsMgr                *workspace.Manager
	postUI               func(func())
	openDirDialog        func() (string, error)
	launchPath           func(absolute string, directory, edit bool) error
	launchTerminal       func(repoDir, configuredCmd string) error
	onLocaleSync         func(locale string)
	onThemeSync          func(dark, followSystem bool)
	onBackdropSync       func(backdrop theme.WindowBackdrop)
	onCheckForUpdates    func()
	onUpdateMirrorSync   func(mirror string, fallbackDirect bool)
	onUpdatePrefsSync    func(autoCheck, autoDownload bool)
	onProbeUpdateMirrors func(ctx context.Context) (string, []UpdateMirrorProbe)
	onExit               func()
	updateStatus         UpdateStatus
	updateProbing        bool
	updateProbeGen       uint64
	updateProbeCancel    context.CancelFunc
	diffPopout           diffPopoutState
	inShell              bool
	appVersion           string
	appIcon              ui.ImageSource
	syncedThemeID        string
	syncedBackdrop       theme.WindowBackdrop
	setDesktopBlur       func(theme.WindowBackdrop) bool
	desktopBlurActive    bool
	backdropSynced       bool
	reduceTransparency   bool
	opLogLimit           int

	projects        map[string]*ProjectUIState
	projectOrder    []string
	activeProjectID string
	pendingOpens    int
	restoreOrder    []string
	restoreActive   string

	pushDryRunSeq    uint64
	pushDryRunCancel context.CancelFunc

	consoleSplitRatio  float32
	consoleHeight      float32
	consoleOpen        bool
	commandLogs        []jj.CommandLogEntry
	consoleList        ui.ListState
	consoleSelectedRow int
	selectedLogID      uint64

	globalLoading   bool
	globalBusyMsg   string
	globalErr       string
	configLoadError string
	globalToast     string
	pendingToasts   []ui.Toast

	logSearchHandle     ui.Handle
	compareFilterHandle ui.Handle

	cmdPaletteOpen  bool
	cmdPaletteState command.State

	bgWG sync.WaitGroup

	cfgSaveMu    sync.Mutex
	cfgWriteMu   sync.Mutex
	cfgSaveTimer *time.Timer
	cfgSaveSeq   uint64
	cfgSaveDirty bool

	confirmDlg        ConfirmDialogState
	describeDlg       DescribeDialogState
	colocateDlg       ColocateDialogState
	bookmarkDlg       BookmarkDialogState
	tagDlg            TagDialogState
	squashDlg         SquashDialogState
	splitDlg          SplitDialogState
	rebaseDlg         RebaseDialogState
	duplicateDlg      DuplicateDialogState
	pushDlg           PushDialogState
	remotesDlg        RemotesDialogState
	settingsDlg       SettingsDialogState
	revsetFavDlg      RevsetFavoriteDialogState
	mergeDlg          MergeDialogState
	dropDlg           DropActionDialogState
	lastDropAction    dropAction
	guardDlg          MergeGuardDialogState
	wsCreateDlg       WorkspaceCreateDialogState
	wsForgetNotice    WorkspaceForgetNoticeState
	historyDlg        historyDialogState
	pullDlg           githubPullDialog
	partialDlg        partialDialog
	partialSelections map[string]map[string]jj.PartialChange
}

// NewApp 创建具有合理默认布局的 App 实例。
func NewApp(opts Options) *App {
	cfg := opts.Config
	if cfg.ThemeID == "" {
		cfg = config.DefaultConfig()
	}
	tr := opts.Translator
	if tr == nil {
		tr = i18n.NewTranslator(cfg.Locale)
	}
	runner := opts.Runner
	if runner == nil {
		runner = jj.NewExecRunner(cfg.JJBinary)
	}
	runner.SetConfig(cfg.JJBinary, time.Duration(cfg.RemoteTimeoutSec)*time.Second)

	reviewsDir := strings.TrimSpace(opts.ReviewsDir)
	dataDir := ""
	if opts.ConfigPath != "" {
		dataDir = filepath.Dir(opts.ConfigPath)
	} else if reviewsDir != "" {
		dataDir = filepath.Dir(reviewsDir)
	}
	if reviewsDir == "" {
		if opts.ConfigPath != "" {
			reviewsDir = filepath.Join(filepath.Dir(opts.ConfigPath), "reviews")
		} else if paths, err := config.ResolvePortablePaths(); err == nil {
			reviewsDir = paths.ReviewsDir
			dataDir = paths.DataDir
		}
	}

	postUI := opts.PostUI
	if postUI == nil {
		postUI = func(fn func()) { fn() }
	}
	openDlg := opts.OpenDirDialog
	if openDlg == nil {
		openDlg = defaultOpenDirDialog
	}

	appVer := strings.TrimSpace(opts.AppVersion)
	if appVer == "" {
		appVer = "0.7.0"
	}
	var appIcon ui.ImageSource
	if img, err := ui.DecodeBitmapScaled(resources.AppIconPNG, 192); err == nil {
		appIcon = img
	}

	a := &App{
		cfgPath:              opts.ConfigPath,
		dataDir:              dataDir,
		reviewsDir:           reviewsDir,
		cfg:                  cfg,
		tr:                   tr,
		theme:                theme.ResolveWithOptions(cfg.ThemeID, true, theme.TypographyOptions{UIFontFamily: cfg.UIFontFamily, UIFontSize: cfg.UIFontSize, MonoFontFamily: cfg.MonoFontFamily, MonoFontSize: cfg.MonoFontSize}),
		runner:               runner,
		wsMgr:                workspace.NewManager(opts.WatcherFactory),
		postUI:               postUI,
		openDirDialog:        openDlg,
		launchTerminal:       opts.LaunchTerminal,
		onLocaleSync:         opts.OnLocaleSync,
		onThemeSync:          opts.OnThemeSync,
		onBackdropSync:       opts.OnBackdropSync,
		onCheckForUpdates:    opts.OnCheckForUpdates,
		onUpdateMirrorSync:   opts.OnUpdateMirrorSync,
		onUpdatePrefsSync:    opts.OnUpdatePrefsSync,
		onProbeUpdateMirrors: opts.OnProbeUpdateMirrors,
		onExit:               opts.OnExit,
		inShell:              opts.EmbeddedHeader,
		appVersion:           appVer,
		appIcon:              appIcon,
		projects:             make(map[string]*ProjectUIState),
		consoleSelectedRow:   -1,
		consoleSplitRatio:    55,
		consoleHeight:        180,
	}
	a.syncNativeTheme()
	a.syncWindowBackdrop()
	a.runner.SetOnCommand(func(entry jj.CommandLogEntry) {
		a.postUI(func() {
			a.appendCommandLog(entry)
		})
	})
	if opts.ConfigLoadError != nil {
		a.cfgPath = ""
		a.configLoadError = opts.ConfigLoadError.Error()
		a.pushToast(components.ToastError, a.tr.Tf("status.config_load_failed", a.configLoadError))
	}
	return a
}

// SetUpdateStatus 替换 UI 持有的自更新状态快照（需在 UI 线程调用）。
func (a *App) SetUpdateStatus(status UpdateStatus) {
	status.ProbeResults = slices.Clone(status.ProbeResults)
	a.updateStatus = status
	if a.settingsDlg.Open && !a.settingsDlg.UpdatePrefsDirty {
		a.settingsDlg.UpdateAutoCheck = status.AutomaticChecks
		a.settingsDlg.UpdateAutoDownload = status.AutomaticDownloads
	}
}

// Close 释放所有后台仓库监听器并取消在途项目任务。
func (a *App) Close() {
	a.flushPendingConfigSave()
	if a.updateProbeCancel != nil {
		a.updateProbeCancel()
		a.updateProbeCancel = nil
	}
	if a.runner != nil {
		a.runner.SetOnCommand(nil)
	}
	a.closeDiffPopout()
	a.cancelGitHubImport()
	a.cancelGitHubPullDialog()
	a.closeHistoryDialog()
	a.cancelPushDryRun()
	for _, p := range a.projects {
		p.resetDiffAnnotations()
		p.cancelJobs()
	}
	if a.wsMgr != nil {
		a.wsMgr.CloseAll()
	}
}

// SetPostUI 注册主线程 UI 回调调度器（通常为 win.Update）。
func (a *App) SetPostUI(fn func(func())) {
	if fn != nil {
		a.postUI = fn
	}
}

// WaitIdle 阻塞直到由 App 启动的所有后台协程完成。
func (a *App) WaitIdle() {
	a.bgWG.Wait()
}

// ResolveFrameTheme 结合当前帧的系统深色外观与辅助功能偏好解析活动主题。
func (a *App) ResolveFrameTheme(c *ui.Context) *ui.Theme {
	prefs := c.Preferences()
	if a.reduceTransparency != prefs.ReduceTransparency {
		a.reduceTransparency = prefs.ReduceTransparency
		a.syncWindowBackdrop()
	}
	systemDark := c.Theme().Dark
	a.theme = theme.ResolveWithOptions(a.cfg.ThemeID, systemDark, theme.TypographyOptions{
		UIFontFamily:   a.cfg.UIFontFamily,
		UIFontSize:     a.cfg.UIFontSize,
		MonoFontFamily: a.cfg.MonoFontFamily,
		MonoFontSize:   a.cfg.MonoFontSize,
	}).WithPreferences(prefs)
	a.theme.WindowBackdrop = a.theme.EffectiveBackdrop(backdropPreference(a.cfg.WindowBackdrop))
	if a.cfg.UIZoom > 0 {
		c.SetZoom(a.cfg.UIZoom)
	}
	return &a.theme.UI
}

// ViewToastInset 返回顶部 Toast 需要额外避开悬浮工具栏的高度偏移（不含窗口标题栏）。
func (a *App) ViewToastInset(c *ui.Context) float32 {
	if a.activeProject() == nil {
		return 12
	}
	_, inset := a.toolbarMetrics(c)
	return inset + 8
}

// View 为独立窗口或 Tester 宿主渲染完整的应用界面。
func (a *App) View(c *ui.Context) {
	c.SetTheme(a.ResolveFrameTheme(c))
	a.PaintWindowBackground(c)
	components.WithDialogWindowDrag(c, 0, func() {
		a.ViewContent(c)
	})
	toastInset := a.ViewToastInset(c)
	if !a.inShell {
		toastInset += 43
	}
	components.Toasts(c, components.ToastOptions{Placement: components.ToastTopEnd, Inset: toastInset})
}

// ViewContent 渲染项目标签栏、工具栏、当前视图、控制台、状态栏与对话框。
func (a *App) ViewContent(c *ui.Context) {
	for _, toast := range a.pendingToasts {
		c.AddToast(toast)
	}
	a.pendingToasts = nil

	a.installShortcuts(c)

	root := ui.Column(c).Fill()
	if !a.glassChrome(c) {
		root.Background(c.Theme().Background)
	}
	root.Children(func() {
		if !a.inShell {
			a.renderStandaloneHeader(c)
		}

		body := func() {
			ui.Column(c).Fill().Children(func() {
				p := a.activeProject()
				if p == nil {
					a.renderWelcomeView(c)
					return
				}
				compact, inset := a.toolbarMetrics(c)
				pad := c.Theme().Space(1.5)
				ui.Box(c.Key("workspace-stage")).Fill().Clip().Children(func() {
					ui.Column(c.Key("project-"+p.ID)).Fill().Padding(inset, pad, pad, pad).Children(func() {
						if p.ActiveView == ViewLog || p.ActiveView == ViewCompare {
							a.renderDivergentBanner(c, p)
						}
						ui.Column(c.Key("project-view-" + p.ID)).FillWidth().Grow(1).MinHeight(0).Children(func() {
							switch p.ActiveView {
							case ViewConflict:
								a.renderConflictView(c, p)
							case ViewWorkingCopy:
								a.renderWorkingCopyView(c, p)
							case ViewCompare:
								a.renderCompareView(c, p)
							case ViewOperations:
								a.renderOperationsView(c, p)
							case ViewFiles:
								a.renderWorkspaceFilesView(c, p)
							default:
								a.renderLogView(c, p)
							}
						})
						a.syncProjectSplitRatios(p)
					})
					if a.glassControls(c) && !a.UsesWindowBackdrop(c) {
						ui.Box(c.Key("glass-scroll-edge")).Absolute().Top(0).Left(0).Right(0).
							Height(inset).PassThrough().
							Material(glass.ScrollEdge{Background: c.Theme().Background})
					}
					a.renderToolbar(c, p, compact)
				})
			})
		}

		if a.consoleOpen {
			ui.SplitVertical(c.Key("root-console-split"), &a.consoleHeight, body, func() {
				a.renderConsoleDrawer(c)
			}).SplitSecond().SplitReset(180).FillWidth().Grow(1).MinHeight(0)
		} else {
			ui.Column(c).FillWidth().Grow(1).MinHeight(0).Children(body)
		}

		a.renderStatusBar(c)
	})

	a.renderDiffPopoutOverlay(c)
	a.renderDialogs(c)
	a.renderGitHubImportDialog(c)
	a.renderCommandPalette(c)
}

func (a *App) installShortcuts(c *ui.Context) {
	// 1. 注册全局设置与命令面板快捷键。
	a.installGlobalShortcuts(c)

	p := a.activeProject()
	if p == nil {
		return
	}
	// 2. 注册视图切换、检索与文件保存快捷键。
	a.installProjectNavShortcuts(c, p)
	// 3. 注册修订操作、撤回/重做（冲突视图除外）、Diff 块导航与刷新快捷键。
	a.installProjectActionShortcuts(c, p)
}

type desktopShortcuts struct {
	primary, alternate string
	mergeMods          ui.Modifiers
	mergeLabel         string
}

func shortcutsFor(primary ui.Modifiers) desktopShortcuts {
	if primary == ui.Super {
		// macOS reserves Cmd+M for minimizing the window.
		return desktopShortcuts{"Cmd", "Option", primary | ui.Shift, "Cmd+Shift+M"}
	}
	return desktopShortcuts{"Ctrl", "Alt", primary, "Ctrl+M"}
}

var shortcuts = shortcutsFor(ui.Cmd)

func (a *App) installGlobalShortcuts(c *ui.Context) {
	c.OnWindowShortcut(ui.Cmd, ui.KeyComma, func() {
		a.openSettingsDialog(SettingsTabAppearance)
	})
	c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyA, func() {
		a.openCommandPalette()
	})
	c.OnWindowShortcut(ui.Cmd, ui.KeyP, func() {
		a.openCommandPalette()
	})
}

func (a *App) installProjectNavShortcuts(c *ui.Context, p *ProjectUIState) {
	c.OnWindowShortcut(ui.Alt, ui.Key1, func() { a.setActiveView(p, ViewLog) })
	c.OnWindowShortcut(ui.Alt, ui.Key2, func() { a.setActiveView(p, ViewWorkingCopy) })
	c.OnWindowShortcut(ui.Alt, ui.Key3, func() { a.setActiveView(p, ViewCompare) })
	c.OnWindowShortcut(ui.Alt, ui.Key4, func() { a.setActiveView(p, ViewOperations) })
	c.OnWindowShortcut(ui.Alt, ui.Key5, func() { a.setActiveView(p, ViewFiles) })
	c.OnWindowShortcut(ui.Cmd, ui.KeyK, func() { a.setActiveView(p, ViewWorkingCopy) })
	c.OnWindowShortcut(ui.Cmd, ui.KeyF, func() {
		switch p.ActiveView {
		case ViewLog:
			a.logSearchHandle.Focus(c)
			a.logSearchHandle.SelectAll(c)
		case ViewCompare:
			a.compareFilterHandle.Focus(c)
			a.compareFilterHandle.SelectAll(c)
		}
	})
	c.OnWindowShortcut(ui.Cmd, ui.KeyS, func() {
		if p.ActiveView == ViewFiles && p.FileActivePath != "" && !p.FileEditorBusy {
			if doc := p.FileDocuments[p.FileActivePath]; doc != nil && !doc.Editor.ReadOnly && doc.Editor.Buffer.Modified() {
				a.saveWorkspaceFile(p, p.FileActivePath, func() {
					a.pushToast(components.ToastSuccess, a.tr.T("files.save"))
				})
			}
		}
	})
}

func (a *App) installProjectActionShortcuts(c *ui.Context, p *ProjectUIState) {
	c.OnWindowShortcut(shortcuts.mergeMods, ui.KeyM, func() {
		if p.ActiveView == ViewLog && !p.Loading {
			if chosen := p.selectedRevisionsOldestFirst(); len(chosen) >= 2 {
				ids := make([]string, len(chosen))
				for i, r := range chosen {
					ids[i] = r.CommitID
				}
				a.openMergeDialogParents(p, ids)
			}
		}
	})
	c.OnWindowShortcut(ui.Cmd, ui.KeyD, func() {
		if fromRev, toRev, ok := p.selectedCompareRevisions(); ok {
			p.LogSelection.Clear()
			a.openCompare(p, fromRev.CommitID, toRev.CommitID)
		} else if p.CompareBaseCommitID != "" && p.SelectedCommitID != "" && p.CompareBaseCommitID != p.SelectedCommitID {
			a.openCompare(p, p.CompareBaseCommitID, p.SelectedCommitID)
		}
	})
	c.OnWindowShortcut(ui.Cmd, ui.KeyT, func() {
		if !p.Loading {
			a.execFetch(p, "", true)
		}
	})
	c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyK, func() {
		if !p.Loading {
			a.openPushDialog(p, "")
		}
	})
	c.OnWindowShortcut(ui.Cmd, ui.KeyN, func() {
		if !p.Loading {
			a.execNew(p, p.SelectedCommitID)
		}
	})
	if p.ActiveView != ViewConflict {
		c.OnWindowShortcut(ui.Cmd, ui.KeyZ, func() {
			if !p.Loading {
				a.execUndo(p)
			}
		})
		c.OnWindowShortcut(ui.Cmd, ui.KeyY, func() {
			if !p.Loading {
				a.execRedo(p)
			}
		})
		c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() {
			if !p.Loading {
				a.execRedo(p)
			}
		})
	}
	c.OnWindowShortcut(ui.Alt, ui.KeyUp, func() {
		if p.activePreviewTarget().selectedFile != "" {
			a.stepDiffHunk(p, -1)
		}
	})
	c.OnWindowShortcut(ui.Alt, ui.KeyDown, func() {
		if p.activePreviewTarget().selectedFile != "" {
			a.stepDiffHunk(p, 1)
		}
	})
	c.OnWindowShortcut(0, ui.KeyF5, func() {
		if !p.Loading {
			a.RefreshProject(p, true)
		}
	})
}

func (a *App) appendCommandLog(entry jj.CommandLogEntry) {
	if n := len(a.commandLogs); n > 0 && entry.ID <= a.commandLogs[n-1].ID {
		a.commandLogs = a.runner.Logs()
		return
	}
	a.commandLogs = append(a.commandLogs, entry)
	if len(a.commandLogs) > jj.MaxLogHistory {
		copy(a.commandLogs, a.commandLogs[len(a.commandLogs)-jj.MaxLogHistory:])
		clear(a.commandLogs[jj.MaxLogHistory:])
		a.commandLogs = a.commandLogs[:jj.MaxLogHistory]
	}
}

func (a *App) checkForUpdates() {
	if a.onCheckForUpdates == nil {
		a.pushToast(components.ToastInfo, a.tr.T("settings.update.unavailable_toast"))
		return
	}
	a.onCheckForUpdates()
}

func (a *App) startUpdateMirrorProbe() {
	if a.onProbeUpdateMirrors == nil {
		return
	}
	if a.updateProbeCancel != nil {
		a.updateProbeCancel()
	}
	a.updateProbeGen++
	gen := a.updateProbeGen
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	a.updateProbeCancel = cancel
	a.updateProbing = true
	probeFn := a.onProbeUpdateMirrors
	a.goBG(func() {
		defer cancel()
		active, results := probeFn(ctx)
		canceled := ctx.Err() == context.Canceled
		a.postUI(func() {
			if a.updateProbeGen != gen {
				return
			}
			a.updateProbeCancel = nil
			a.updateProbing = false
			if canceled {
				return
			}
			a.updateStatus.ActiveMirror = active
			a.updateStatus.ProbeResults = slices.Clone(results)
		})
	})
}

func (a *App) cancelPushDryRun() {
	if a.pushDryRunCancel != nil {
		a.pushDryRunCancel()
		a.pushDryRunCancel = nil
	}
}

func (a *App) isProjectClosed(p *ProjectUIState) bool {
	if p == nil {
		return true
	}
	if p.bgContext().Err() != nil {
		return true
	}
	if p.ID != "" && a.projects[p.ID] != p {
		return true
	}
	return false
}

func (a *App) dialogProject(projectID string, open *bool) *ProjectUIState {
	if projectID != "" {
		p := a.projects[projectID]
		if p == nil && open != nil {
			*open = false
		}
		return p
	}
	return a.activeProject()
}

func (a *App) closeProjectDialogs(id string) {
	if id == "" {
		return
	}
	if p := a.projects[id]; p != nil {
		a.closeHistoryForProject(p)
	}
	if a.pullDlg.projectID == id {
		a.cancelGitHubPullDialog()
	}
	if a.partialDlg.projectID == id {
		a.partialDlg = partialDialog{}
	}
	delete(a.partialSelections, id)
	if a.confirmDlg.ProjectID == id {
		a.confirmDlg = ConfirmDialogState{}
	}
	if a.describeDlg.ProjectID == id {
		a.describeDlg.Open = false
	}
	if a.bookmarkDlg.ProjectID == id {
		a.bookmarkDlg.Open = false
	}
	if a.tagDlg.ProjectID == id {
		a.tagDlg.Open = false
	}
	if a.squashDlg.ProjectID == id {
		a.squashDlg.Open = false
	}
	if a.splitDlg.ProjectID == id {
		a.splitDlg.Open = false
	}
	if a.rebaseDlg.ProjectID == id {
		a.rebaseDlg.Open = false
	}
	if a.duplicateDlg.ProjectID == id {
		a.duplicateDlg.Open = false
	}
	if a.pushDlg.ProjectID == id {
		a.pushDlg.Open = false
		a.cancelPushDryRun()
	}
	if a.remotesDlg.ProjectID == id {
		a.remotesDlg.Open = false
	}
	if a.revsetFavDlg.ProjectID == id {
		a.revsetFavDlg.Open = false
	}
	if a.mergeDlg.ProjectID == id {
		a.mergeDlg.Open = false
	}
	if a.dropDlg.ProjectID == id {
		a.dropDlg.Open = false
	}
	if a.guardDlg.ProjectID == id {
		a.guardDlg.Open = false
	}
	if a.wsCreateDlg.ProjectID == id {
		a.wsCreateDlg.Open = false
	}
}

func (a *App) blockIfDirtyDraft(p *ProjectUIState) bool {
	if p == nil || !hasNodeActionDraft(p) {
		return false
	}
	p.StatusErr = a.tr.T("node.dirty")
	return true
}

func (a *App) execLaunchPath(absolute string, directory, edit bool) error {
	if a != nil && a.launchPath != nil {
		return a.launchPath(absolute, directory, edit)
	}
	return oslaunch.LaunchWorkspacePath(absolute, directory, edit)
}

func (a *App) openRepoTerminal(p *ProjectUIState) {
	if p == nil || strings.TrimSpace(p.Path) == "" {
		return
	}
	repoDir := p.Path
	configuredCmd := a.cfg.TerminalCommand
	launch := a.launchTerminal
	if launch == nil {
		launch = oslaunch.LaunchTerminalInDir
	}
	a.goBG(func() {
		if err := launch(repoDir, configuredCmd); err != nil {
			a.postUI(func() {
				a.pushToast(components.ToastError, a.tr.Tf("err.open_terminal_failed", err))
			})
		}
	})
}

func (a *App) goBG(fn func()) {
	a.bgWG.Add(1)
	go func() {
		defer a.bgWG.Done()
		fn()
	}()
}

func (a *App) pushToast(toastType, title string) {
	if strings.TrimSpace(title) == "" {
		return
	}
	a.pendingToasts = append(a.pendingToasts, ui.Toast{
		Type:  toastType,
		Title: title,
	})
}

func (a *App) toolbarMetrics(c *ui.Context) (compact bool, inset float32) {
	width, _ := c.Size()
	compact = width < compactToolbarWidth
	inset = 48
	if compact {
		inset = 86
	}
	return compact, inset
}

func (a *App) syncNativeTheme() {
	if a.onThemeSync == nil || a.syncedThemeID == a.cfg.ThemeID {
		return
	}
	a.syncedThemeID = a.cfg.ThemeID
	followSystem := theme.FollowsSystem(a.cfg.ThemeID)
	resolved := theme.Resolve(a.cfg.ThemeID, true)
	a.onThemeSync(resolved.Dark, followSystem)
}

func (a *App) setActiveView(p *ProjectUIState, v ViewKind) {
	if p == nil {
		return
	}
	if p.ActiveView == ViewOperations && v != ViewOperations {
		p.OpsAbandonBackup = nil
	}
	p.ActiveView = v
	if v != ViewLog && v != ViewWorkingCopy && v != ViewCompare {
		a.closeDiffPopout()
	}
	switch v {
	case ViewFiles:
		a.loadWorkspaceFileTree(p, false)
	case ViewWorkingCopy:
		if p.WorkingCopy != nil {
			a.ensureWorkingCopyDiffSelected(p, p.WorkingCopy.CommitID)
		} else {
			p.clearLoadedDiff()
			p.Preview.resetContent()
		}
	case ViewLog:
		if p.SelectedCommitID != "" && p.SelectedFile != "" {
			want := diffLoadKey{opID: p.OpID, afterRev: p.SelectedCommitID, filePath: p.SelectedFile, ignoreWhitespace: p.DiffIgnoreWhitespace}
			if p.diffLoadedKey != want || p.DiffResult == nil || p.DiffErr != "" {
				a.loadRevisionPreview(p, p.SelectedCommitID, p.SelectedFile, false)
			}
		} else {
			p.clearLoadedDiff()
			p.Preview.resetContent()
		}
	case ViewCompare:
		a.ensureCompareAllRevisions(p)
		if p.CompareFromRev == "" && p.CompareToRev == "" {
			fromRev, toRev := "", ""
			if p.SelectedCommitID != "" {
				fromRev, toRev = p.parentCommitOf(p.SelectedCommitID), p.SelectedCommitID
			} else if p.WorkingCopy != nil {
				fromRev, toRev = p.parentCommitOf(p.WorkingCopy.CommitID), p.WorkingCopy.CommitID
			}
			if fromRev != "" {
				a.openCompare(p, fromRev, toRev)
			} else {
				p.clearLoadedDiff()
				p.Preview.resetContent()
			}
		} else if p.CompareSelectedFile != "" {
			want := diffLoadKey{opID: p.OpID, beforeRev: p.CompareFromRev, afterRev: p.CompareToRev, filePath: p.CompareSelectedFile, ignoreWhitespace: p.DiffIgnoreWhitespace}
			if p.diffLoadedKey != want || p.DiffResult == nil || p.DiffErr != "" {
				a.loadCompareFile(p, p.CompareFromRev, p.CompareToRev, p.CompareSelectedFile, false)
			}
		} else {
			p.clearLoadedDiff()
			p.Preview.resetContent()
		}
	case ViewOperations:
		a.ensureRecentOperationsLoaded(p)
		if p.SelectedOpID != "" && p.OpShowText == "" && !p.OpShowLoading {
			a.loadOpShow(p, p.OpID, p.SelectedOpID)
		}
	}

	viewName := "log"
	switch v {
	case ViewWorkingCopy:
		viewName = "working"
	case ViewCompare:
		viewName = "compare"
	case ViewOperations:
		viewName = "ops"
	case ViewFiles:
		viewName = "files"
	}
	a.cfg.UpdateProject(p.ID, func(entry *config.ProjectEntry) {
		entry.ActiveView = viewName
	})
	a.scheduleConfigSave()
}

func (a *App) setDiffLayout(p *ProjectUIState, layout editor.DiffLayout) {
	if p == nil {
		return
	}
	p.DiffLayout = layout
	p.DiffState.Layout = layout
	val := "split"
	if layout == editor.DiffUnified {
		val = "unified"
	}
	a.cfg.UpdateProject(p.ID, func(entry *config.ProjectEntry) {
		entry.DiffLayout = val
	})
	a.scheduleConfigSave()
}

func (a *App) setTheme(id string) {
	a.cfg.ThemeID = id
	a.syncNativeTheme()
	a.syncWindowBackdrop()
	a.saveConfigQuietly()
}

func (a *App) cycleTheme() {
	presets := theme.Presets()
	for i, preset := range presets {
		if preset.ID == a.cfg.ThemeID {
			a.setTheme(presets[(i+1)%len(presets)].ID)
			return
		}
	}
	a.setTheme(theme.ThemeSystem)
}

func (a *App) setLocale(locale string) {
	if locale == "" {
		a.cfg.Locale = ""
		a.tr.SetLocale(i18n.ResolveLocale("", mygo.App.PreferredLanguages()))
	} else {
		a.tr.SetLocale(locale)
		a.cfg.Locale = a.tr.Locale()
	}
	if a.onLocaleSync != nil {
		a.onLocaleSync(a.cfg.Locale)
	}
}

func (a *App) saveConfigQuietly() {
	if a.cfgPath == "" {
		return
	}
	a.cfgSaveMu.Lock()
	if a.cfgSaveTimer != nil {
		a.cfgSaveTimer.Stop()
		a.cfgSaveTimer = nil
	}
	a.cfgSaveDirty = false
	a.cfgSaveSeq++
	a.cfgSaveMu.Unlock()

	data, err := config.Marshal(a.cfg)
	if err != nil {
		return
	}
	a.cfgWriteMu.Lock()
	defer a.cfgWriteMu.Unlock()
	_ = config.WriteAtomic(a.cfgPath, data)
}

func (a *App) setError(msg string) {
	if p := a.activeProject(); p != nil {
		p.StatusErr = msg
		return
	}
	a.globalErr = msg
}

func (a *App) statusColor(st jj.FileStatus) ui.Color {
	switch st {
	case jj.FileAdded:
		return a.theme.Added
	case jj.FileDeleted:
		return a.theme.Deleted
	case jj.FileRenamed, jj.FileCopied:
		return a.theme.Renamed
	default:
		return a.theme.Modified
	}
}

func (a *App) currentReviewerIdentity(p *ProjectUIState) string {
	if p != nil && p.WorkingCopy != nil && p.WorkingCopy.AuthorEmail != "" {
		return p.WorkingCopy.AuthorEmail
	}
	if len(a.cfg.SelfEmailAliases) > 0 {
		return a.cfg.SelfEmailAliases[0]
	}
	return "local-reviewer"
}

func defaultOpenDirDialog() (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Directory: true,
		Title:     "Open Repository",
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}
