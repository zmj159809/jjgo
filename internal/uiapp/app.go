package uiapp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/components/command"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/review"
	"jjgo/internal/theme"
	"jjgo/internal/workspace"
	"jjgo/resources"
)

const defaultOpLogLimit = 100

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
// TODO(refactor): 随相关功能演进，逐步将对话框字段、控制台状态和防抖配置持久化
// 拆分为职责清晰的子结构体（对齐 importUI / diffPopout），而非一次性大范围拆分 App。
type App struct {
	importUI       githubImportState
	cfgPath        string
	dataDir        string
	reviewsDir     string
	cfg            config.Config
	tr             *i18n.Translator
	theme          theme.AppTheme
	runner         *jj.ExecRunner
	wsMgr          *workspace.Manager
	postUI         func(func())
	openDirDialog  func() (string, error)
	launchPath     func(absolute string, directory, edit bool) error
	launchTerminal func(repoDir, configuredCmd string) error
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
	inShell        bool
	appVersion     string
	appIcon        ui.ImageSource
	syncedThemeID      string
	syncedBackdrop     theme.WindowBackdrop
	backdropSynced     bool
	reduceTransparency bool
	opLogLimit         int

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
		appVer = "0.6.1"
	}
	var appIcon ui.ImageSource
	if img, err := ui.DecodeBitmapScaled(resources.AppIconPNG, 192); err == nil {
		appIcon = img
	}

	a := &App{
		cfgPath:            opts.ConfigPath,
		dataDir:            dataDir,
		reviewsDir:         reviewsDir,
		cfg:                cfg,
		tr:                 tr,
		theme:              theme.ResolveWithOptions(cfg.ThemeID, true, theme.TypographyOptions{UIFontFamily: cfg.UIFontFamily, UIFontSize: cfg.UIFontSize, MonoFontFamily: cfg.MonoFontFamily, MonoFontSize: cfg.MonoFontSize}),
		runner:             runner,
		wsMgr:              workspace.NewManager(opts.WatcherFactory),
		postUI:             postUI,
		openDirDialog:      openDlg,
		launchTerminal:     opts.LaunchTerminal,
		onLocaleSync:         opts.OnLocaleSync,
		onThemeSync:          opts.OnThemeSync,
		onBackdropSync:       opts.OnBackdropSync,
		onCheckForUpdates:    opts.OnCheckForUpdates,
		onUpdateMirrorSync:   opts.OnUpdateMirrorSync,
		onUpdatePrefsSync:    opts.OnUpdatePrefsSync,
		onProbeUpdateMirrors: opts.OnProbeUpdateMirrors,
		onExit:               opts.OnExit,
		inShell:              opts.EmbeddedHeader,
		appVersion:         appVer,
		appIcon:            appIcon,
		projects:           make(map[string]*ProjectUIState),
		consoleSelectedRow: -1,
		consoleSplitRatio:  55,
		consoleHeight:      180,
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

// SetUpdateStatus 替换 UI 持有的自更新状态快照（需在 UI 线程调用）。
func (a *App) SetUpdateStatus(status UpdateStatus) {
	status.ProbeResults = slices.Clone(status.ProbeResults)
	a.updateStatus = status
	if a.settingsDlg.Open && !a.settingsDlg.UpdatePrefsDirty {
		a.settingsDlg.UpdateAutoCheck = status.AutomaticChecks
		a.settingsDlg.UpdateAutoDownload = status.AutomaticDownloads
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

func (a *App) execLaunchPath(absolute string, directory, edit bool) error {
	if a != nil && a.launchPath != nil {
		return a.launchPath(absolute, directory, edit)
	}
	return launchWorkspacePath(absolute, directory, edit)
}

func (a *App) openRepoTerminal(p *ProjectUIState) {
	if p == nil || strings.TrimSpace(p.Path) == "" {
		return
	}
	repoDir := p.Path
	configuredCmd := a.cfg.TerminalCommand
	launch := a.launchTerminal
	if launch == nil {
		launch = launchTerminalInDir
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
	if a.cfg.UIZoom > 0 {
		c.SetZoom(a.cfg.UIZoom)
	}
	return &a.theme.UI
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

func (a *App) pushToast(toastType, title string) {
	if strings.TrimSpace(title) == "" {
		return
	}
	a.pendingToasts = append(a.pendingToasts, ui.Toast{
		Type:  toastType,
		Title: title,
	})
}

const compactToolbarWidth float32 = 900

func (a *App) toolbarMetrics(c *ui.Context) (compact bool, inset float32) {
	width, _ := c.Size()
	compact = width < compactToolbarWidth
	inset = 48
	if compact {
		inset = 86
	}
	return compact, inset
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
	if a.UsesWindowBackdrop(c) {
		c.Root().Background(ui.Transparent)
	} else {
		c.Root().Background(c.Theme().Background.Alpha(1))
	}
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
	if !a.UsesWindowBackdrop(c) {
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
					if a.isLiquidGlass() && !a.UsesWindowBackdrop(c) {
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
	c.OnWindowShortcut(ui.Ctrl, ui.KeyComma, func() {
		a.openSettingsDialog(SettingsTabAppearance)
	})
	c.OnWindowShortcut(ui.Ctrl|ui.Shift, ui.KeyA, func() {
		a.openCommandPalette()
	})
	c.OnWindowShortcut(ui.Ctrl, ui.KeyP, func() {
		a.openCommandPalette()
	})

	p := a.activeProject()
	if p == nil {
		return
	}
	c.OnWindowShortcut(ui.Alt, ui.Key1, func() { a.setActiveView(p, ViewLog) })
	c.OnWindowShortcut(ui.Alt, ui.Key2, func() { a.setActiveView(p, ViewWorkingCopy) })
	c.OnWindowShortcut(ui.Alt, ui.Key3, func() { a.setActiveView(p, ViewCompare) })
	c.OnWindowShortcut(ui.Alt, ui.Key4, func() { a.setActiveView(p, ViewOperations) })
	c.OnWindowShortcut(ui.Alt, ui.Key5, func() { a.setActiveView(p, ViewFiles) })
	c.OnWindowShortcut(ui.Ctrl, ui.KeyK, func() { a.setActiveView(p, ViewWorkingCopy) })
	c.OnWindowShortcut(ui.Ctrl, ui.KeyF, func() {
		switch p.ActiveView {
		case ViewLog:
			a.logSearchHandle.Focus(c)
			a.logSearchHandle.SelectAll(c)
		case ViewCompare:
			a.compareFilterHandle.Focus(c)
			a.compareFilterHandle.SelectAll(c)
		}
	})
	c.OnWindowShortcut(ui.Ctrl, ui.KeyS, func() {
		if p.ActiveView == ViewFiles && p.FileActivePath != "" && !p.FileEditorBusy {
			if doc := p.FileDocuments[p.FileActivePath]; doc != nil && !doc.Editor.ReadOnly && doc.Editor.Buffer.Modified() {
				a.saveWorkspaceFile(p, p.FileActivePath, func() {
					a.pushToast(components.ToastSuccess, a.tr.T("files.save"))
				})
			}
		}
	})
	c.OnWindowShortcut(ui.Ctrl, ui.KeyM, func() {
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
	c.OnWindowShortcut(ui.Ctrl, ui.KeyD, func() {
		if fromRev, toRev, ok := p.selectedCompareRevisions(); ok {
			p.LogSelection.Clear()
			a.openCompare(p, fromRev.CommitID, toRev.CommitID)
		} else if p.CompareBaseCommitID != "" && p.SelectedCommitID != "" && p.CompareBaseCommitID != p.SelectedCommitID {
			a.openCompare(p, p.CompareBaseCommitID, p.SelectedCommitID)
		}
	})
	c.OnWindowShortcut(ui.Ctrl, ui.KeyT, func() {
		if !p.Loading {
			a.execFetch(p, "", true)
		}
	})
	c.OnWindowShortcut(ui.Ctrl|ui.Shift, ui.KeyK, func() {
		if !p.Loading {
			a.openPushDialog(p, "")
		}
	})
	c.OnWindowShortcut(ui.Ctrl, ui.KeyN, func() {
		if !p.Loading {
			a.execNew(p, p.SelectedCommitID)
		}
	})
	if p.ActiveView != ViewConflict {
		c.OnWindowShortcut(ui.Ctrl, ui.KeyZ, func() {
			if !p.Loading {
				a.execUndo(p)
			}
		})
		c.OnWindowShortcut(ui.Ctrl, ui.KeyY, func() {
			if !p.Loading {
				a.execRedo(p)
			}
		})
		c.OnWindowShortcut(ui.Ctrl|ui.Shift, ui.KeyZ, func() {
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

func (a *App) activeProject() *ProjectUIState {
	if a.activeProjectID == "" {
		return nil
	}
	return a.projects[a.activeProjectID]
}

// ReopenLastProject 恢复上次打开的项目（为保持兼容性保留）。
func (a *App) ReopenLastProject() {
	a.ReopenLastProjects()
}

// ReopenLastProjects 从配置恢复已打开的项目标签并激活上次选中的标签。
func (a *App) ReopenLastProjects() {
	ids := slices.Clone(a.cfg.OpenProjectIDs)
	if len(ids) == 0 && a.cfg.ActiveProjectID != "" {
		ids = []string{a.cfg.ActiveProjectID}
	}
	targetActive := a.cfg.ActiveProjectID
	var validIDs []string
	var validPaths []string
	for _, id := range ids {
		entry, ok := a.cfg.FindProject(id)
		if !ok || entry.Path == "" {
			continue
		}
		if info, err := os.Stat(entry.Path); err != nil || !info.IsDir() {
			continue
		}
		validIDs = append(validIDs, entry.ID)
		validPaths = append(validPaths, entry.Path)
	}
	if len(validPaths) == 0 {
		return
	}
	a.restoreOrder = validIDs
	a.restoreActive = targetActive
	for _, path := range validPaths {
		a.openDirectoryInternal(path, true)
	}
}

func (a *App) promptOpenDirectory() {
	a.goBG(func() {
		dir, err := a.openDirDialog()
		a.postUI(func() {
			if err != nil {
				a.setError(a.tr.Tf("err.open_dir", err))
				return
			}
			if strings.TrimSpace(dir) != "" {
				a.OpenDirectory(dir)
			}
		})
	})
}

// OpenDirectory 检查 dir 并将其作为 JJ 仓库打开（在新建或已有标签页中），或提示执行 Git colocate 初始化。
func (a *App) OpenDirectory(dir string) {
	a.openDirectoryInternal(dir, false)
}

func (a *App) openDirectoryInternal(dir string, restoring bool) {
	clean := filepath.Clean(dir)
	a.pendingOpens++
	a.globalLoading = true
	a.globalBusyMsg = a.tr.T("status.loading")
	if !restoring {
		a.globalErr = ""
		a.globalToast = ""
	}

	a.goBG(func() {
		kind, root, err := jj.DetectRepo(context.Background(), a.runner, clean)
		a.postUI(func() {
			if a.pendingOpens > 0 {
				a.pendingOpens--
			}
			if a.pendingOpens == 0 {
				a.globalLoading = false
				a.globalBusyMsg = ""
			}
			if err != nil {
				if !restoring {
					a.setError(a.tr.Tf("err.open_dir", err))
				}
			} else {
				switch kind {
				case jj.RepoKindJJ:
					a.activateRepoInternal(root, restoring)
				case jj.RepoKindGit:
					if !restoring && !a.colocateDlg.Open {
						a.colocateDlg = ColocateDialogState{
							Open: true,
							Dir:  root,
						}
					}
				default:
					if !restoring {
						a.setError(a.tr.T("err.not_a_repo"))
					}
				}
			}
			if restoring && a.pendingOpens == 0 {
				if a.restoreActive != "" && a.projects[a.restoreActive] != nil {
					a.activeProjectID = a.restoreActive
					a.wsMgr.SetActive(a.restoreActive)
				}
				a.restoreOrder = nil
				a.restoreActive = ""
			}
		})
	})
}

func (a *App) insertRestoredProjectOrder(id string) {
	if slices.Contains(a.projectOrder, id) {
		return
	}
	wantPos := slices.Index(a.restoreOrder, id)
	if wantPos < 0 {
		a.projectOrder = append(a.projectOrder, id)
		return
	}
	insertAt := len(a.projectOrder)
	for i, existingID := range a.projectOrder {
		existingPos := slices.Index(a.restoreOrder, existingID)
		if existingPos < 0 || existingPos > wantPos {
			insertAt = i
			break
		}
	}
	a.projectOrder = slices.Insert(a.projectOrder, insertAt, id)
}

func (a *App) activateRepo(root string) {
	a.activateRepoInternal(root, false)
}

func (a *App) activateRepoInternal(root string, restoring bool) {
	var entry config.ProjectEntry
	if restoring {
		savedOpen := slices.Clone(a.cfg.OpenProjectIDs)
		savedActive := a.cfg.ActiveProjectID
		entry = a.cfg.UpsertProject(root, time.Now())
		a.cfg.OpenProjectIDs = savedOpen
		if savedActive != "" {
			a.cfg.ActiveProjectID = savedActive
		}
	} else {
		entry = a.cfg.UpsertProject(root, time.Now())
		a.saveConfigQuietly()
	}

	proj, added := a.wsMgr.Open(entry, a.runner, func(observed *workspace.Project, newOpID string) {
		a.postUI(func() {
			if p := a.projects[observed.ID]; p != nil && p.Project == observed {
				a.refreshProjectAtOp(p, newOpID)
			}
		})
	})

	if existing, ok := a.projects[entry.ID]; ok && !added {
		if !restoring {
			a.activeProjectID = existing.ID
			a.wsMgr.SetActive(existing.ID)
		}
		existing.OpenErrorDialogOnFailure = true
		a.RefreshProject(existing, true)
		return
	}

	diffLayout := editor.DiffSplit
	if entry.DiffLayout == "unified" || (entry.DiffLayout == "" && a.cfg.DefaultDiffLayout == "unified") {
		diffLayout = editor.DiffUnified
	}
	activeView := ViewLog
	switch entry.ActiveView {
	case "working":
		activeView = ViewWorkingCopy
	case "compare":
		activeView = ViewCompare
	case "ops":
		activeView = ViewOperations
	case "files":
		activeView = ViewFiles
	}

	p := newProjectUIState(proj, review.EmptyStore(root), diffLayout, activeView, entry.RevsetPreset)
	p.applySavedSplitRatios(entry.SplitRatios)
	p.OpenErrorDialogOnFailure = true
	if restoring {
		a.insertRestoredProjectOrder(p.ID)
	} else if !slices.Contains(a.projectOrder, p.ID) {
		a.projectOrder = append(a.projectOrder, p.ID)
	}
	a.projects[p.ID] = p
	a.initGitRefBackend(p)
	a.checkDoctor(p)
	if restoring {
		if a.restoreActive == p.ID || a.activeProjectID == "" {
			a.activeProjectID = p.ID
			a.wsMgr.SetActive(p.ID)
		}
	} else {
		a.activeProjectID = p.ID
	}
	a.RefreshProject(p, true)
}

func (a *App) switchProject(id string) {
	if _, ok := a.projects[id]; !ok {
		return
	}
	a.activeProjectID = id
	a.wsMgr.SetActive(id)
	a.cfg.ActiveProjectID = id
	a.saveConfigQuietly()
}

func (a *App) closeProject(id string) bool {
	p := a.projects[id]
	if p == nil {
		return true
	}
	if p.ConflictUI.busy || p.ConflictUI.doc.dirty() {
		a.switchProject(id)
		p.ActiveView = ViewConflict
		if !p.ConflictUI.busy {
			p.ConflictUI.err = a.tr.T("conflict.draft")
		}
		return false
	}
	for _, path := range p.FileTabs {
		if doc := p.FileDocuments[path]; doc != nil && doc.Editor.Buffer != nil && doc.Editor.Buffer.Modified() {
			a.switchProject(id)
			a.setActiveView(p, ViewFiles)
			p.FileActivePath = path
			a.closeWorkspaceFileTab(p, path)
			return false
		}
	}
	p.cancelJobs()
	p.resetDiffAnnotations()
	a.closeProjectDialogs(id)
	nextID := a.wsMgr.Close(id)
	delete(a.projects, id)
	if idx := slices.Index(a.projectOrder, id); idx >= 0 {
		a.projectOrder = append(a.projectOrder[:idx], a.projectOrder[idx+1:]...)
	}
	a.activeProjectID = nextID
	if a.activeProject() == nil {
		a.closeDiffPopout()
	}
	a.cfg.RemoveOpenProject(id)
	a.saveConfigQuietly()
	return true
}

func (a *App) removeRecentProject(id string) bool {
	if id == "" || a.projects[id] != nil {
		return false
	}
	entry, ok := a.cfg.FindProject(id)
	if !ok {
		return false
	}
	name := strings.TrimSpace(entry.Name)
	if name == "" {
		name = filepath.Base(entry.Path)
	}

	next := a.cfg
	next.Projects = slices.Clone(a.cfg.Projects)
	next.OpenProjectIDs = slices.Clone(a.cfg.OpenProjectIDs)
	if !next.RemoveProject(id) {
		return false
	}
	if a.cfgPath != "" {
		if err := config.Save(a.cfgPath, next); err != nil {
			a.pushToast(components.ToastError, a.tr.Tf("toast.recent_remove_failed", err))
			return false
		}
	}
	a.cfg = next
	a.pushToast(components.ToastSuccess, a.tr.Tf("toast.recent_removed", name))
	return true
}

// Refresh 刷新当前活动项目（为方便调用保留）。
func (a *App) Refresh(snapshot bool) {
	if p := a.activeProject(); p != nil {
		a.RefreshProject(p, snapshot)
	}
}

// RefreshProject 为 p 获取原子的 --at-op 快照并更新其状态。
func (a *App) RefreshProject(p *ProjectUIState, snapshot bool) {
	if p == nil || p.Project == nil {
		return
	}
	if p.chunkRevert.active {
		p.chunkRevert.needFullRefresh = true
		return
	}
	p.RefreshGen++
	gen := p.RefreshGen
	revset, limit := p.graphQuery(a.cfg.LogLimit)
	confirmedByChange := p.confirmedFingerprintsByChange()
	cacheCopy := p.cloneFingerprintCache()
	aliases := slices.Clone(a.cfg.SelfEmailAliases)
	proj := p.Project

	p.beginRefresh(a.tr.T("status.loading"), true)
	p.StatusErr = ""
	ctx := p.bgContext()
	opLimit := a.initialOpLogLimitForView(p)

	a.goBG(func() {
		snap, err := proj.FetchSnapshot(ctx, revset, limit, opLimit, snapshot)
		var fetched map[string]string
		if err == nil {
			fetched = hydrateReviewFingerprints(ctx, proj.Client, snap.OpID, snap.Revisions, cacheCopy, confirmedByChange, aliases)
		}
		a.postUI(func() {
			if gen != p.RefreshGen {
				return
			}
			p.endRefresh()
			if a.isProjectClosed(p) {
				return
			}
			if err != nil {
				a.recordProjectOpenError(p, err)
				return
			}
			p.mergeFingerprintCache(fetched)
			p.applySnapshot(snap, a)
		})
	})
}

func (a *App) refreshProjectAtOp(p *ProjectUIState, opID string) {
	if p == nil || p.Project == nil || opID == "" {
		return
	}
	if p.chunkRevert.active {
		p.chunkRevert.needFullRefresh = true
		return
	}
	p.RefreshGen++
	gen := p.RefreshGen
	revset, limit := p.graphQuery(a.cfg.LogLimit)
	confirmedByChange := p.confirmedFingerprintsByChange()
	cacheCopy := p.cloneFingerprintCache()
	aliases := slices.Clone(a.cfg.SelfEmailAliases)
	proj := p.Project
	ctx := p.bgContext()
	p.beginRefresh(a.tr.T("status.loading"), true)

	if !p.writing {
		p.StatusErr = ""
	}
	opLimit := a.initialOpLogLimitForView(p)

	a.goBG(func() {
		snap, err := proj.FetchSnapshotAtOp(ctx, opID, revset, limit, opLimit)
		var fetched map[string]string
		if err == nil {
			fetched = hydrateReviewFingerprints(ctx, proj.Client, snap.OpID, snap.Revisions, cacheCopy, confirmedByChange, aliases)
		}
		a.postUI(func() {
			if gen != p.RefreshGen {
				return
			}
			p.endRefresh()
			if a.isProjectClosed(p) {
				return
			}
			if err != nil {
				a.recordProjectOpenError(p, err)
				return
			}
			p.mergeFingerprintCache(fetched)
			p.applySnapshot(snap, a)
		})
	})
}

func (a *App) recordProjectOpenError(p *ProjectUIState, err error) {
	p.StatusErr = err.Error()
	if !p.OpenErrorDialogOnFailure {
		return
	}
	kind := openRepoIssueError
	if errors.Is(err, jj.ErrStaleWorkingCopy) {
		kind = openRepoIssueStaleWorkspace
	}
	p.OpenIssue = openRepoIssue{Kind: kind, Message: err.Error(), Open: true}
}

// RefreshLogOnly 在缓存的 OpID 上仅刷新提交图修订，用于筛选或书签切换。
func (a *App) RefreshLogOnly(p *ProjectUIState) {
	if p == nil || p.Project == nil {
		return
	}
	if p.OpID == "" {
		a.RefreshProject(p, false)
		return
	}
	if latest := p.Project.LastOpID(); latest != "" && latest != p.OpID {
		a.refreshProjectAtOp(p, latest)
		return
	}
	p.RefreshGen++
	gen := p.RefreshGen
	opID := p.OpID
	revset, limit := p.graphQuery(a.cfg.LogLimit)
	confirmedByChange := p.confirmedFingerprintsByChange()
	cacheCopy := p.cloneFingerprintCache()
	aliases := slices.Clone(a.cfg.SelfEmailAliases)
	client := p.Project.Client
	ctx := p.bgContext()

	p.beginRefresh(a.tr.T("status.loading"), true)
	if !p.writing {
		p.StatusErr = ""
	}

	a.goBG(func() {
		queryLimit := limit
		if limit > 0 {
			queryLimit = limit + 1
		}
		revs, err := client.LogLite(ctx, opID, revset, queryLimit)
		hasMore := false
		if err == nil && limit > 0 && len(revs) > limit {
			revs = revs[:limit]
			hasMore = true
		}
		var fetched map[string]string
		var graphRows []jj.GraphRow
		if err == nil {
			fetched = hydrateReviewFingerprints(ctx, client, opID, revs, cacheCopy, confirmedByChange, aliases)
			graphRows = jj.BuildGraph(revs)
		}
		a.postUI(func() {
			if gen != p.RefreshGen {
				return
			}
			p.endRefresh()
			if a.isProjectClosed(p) {
				return
			}
			if err != nil {
				p.StatusErr = err.Error()
				return
			}
			p.mergeFingerprintCache(fetched)
			p.applyRevisionsAndSelection(opID, revs, graphRows, hasMore, a)
		})
	})
}

func (a *App) logLoadMoreStep() int {
	if a.cfg.LogLimit > 0 {
		return a.cfg.LogLimit
	}
	return config.DefaultLogLimit
}

func (a *App) loadMoreLogRevisions(p *ProjectUIState) {
	if p == nil || p.Loading {
		return
	}
	step := a.logLoadMoreStep()
	_, cur := p.graphQuery(step)
	if cur <= 0 {
		return
	}
	p.LogLimitOverride = max(cur, len(p.Revisions)) + step
	a.RefreshLogOnly(p)
}

func (a *App) loadAllLogRevisions(p *ProjectUIState) {
	if p == nil || p.Loading {
		return
	}
	p.LogLimitOverride = -1
	a.RefreshLogOnly(p)
}

func (a *App) onSelectLogRevision(p *ProjectUIState, row int, rev jj.Revision) {
	p.SelectedRow = row
	p.SelectedCommitID = rev.CommitID
	p.SelectedChangeID = rev.ChangeID
	p.SelectedFile = ""
	p.clearLoadedDiff()
	p.Preview.resetContent()
	p.syncReviewNoteFromStore(&rev)
	a.loadRevisionFiles(p, p.OpID, rev.CommitID)
}

func (a *App) loadRevisionFiles(p *ProjectUIState, opID, commitID string) {
	if p == nil || p.Project == nil || opID == "" || commitID == "" {
		return
	}
	client := p.Project.Client
	gen := p.RefreshGen
	ctx := p.bgContext()

	a.goBG(func() {
		files, err := client.RevisionFiles(ctx, opID, commitID)
		a.postUI(func() {
			if a.isProjectClosed(p) || gen != p.RefreshGen || p.SelectedCommitID != commitID {
				return
			}
			if err != nil {
				p.FilesLoadedOpID = ""
				p.FilesLoadedCommitID = ""
				p.StatusErr = err.Error()
				return
			}
			p.FilesLoadedOpID = opID
			p.FilesLoadedCommitID = commitID
			p.Files = files
			p.FileTreeData = buildFileTree(files)
			openAllTreeDirs(&p.FileTree, p.FileTreeData)
			p.FileSelectedRow = -1

			if len(files) > 0 {
				target := p.SelectedFile
				found := false
				for _, f := range files {
					if f.Path == target {
						found = true
						break
					}
				}
				if !found {
					target = files[0].Path
				}
				p.SelectedFile = target
				a.selectOutlinePath(&p.FileTree, &p.FileSelectedRow, target)
				if p.ActiveView == ViewLog {
					a.loadRevisionPreview(p, commitID, target, false)
				}
			} else {
				p.SelectedFile = ""
				if p.ActiveView == ViewLog {
					p.clearLoadedDiff()
					p.Preview.resetContent()
				}
			}
		})
	})
}

func (a *App) ensureWorkingCopyDiffSelected(p *ProjectUIState, wcCommitID string) {
	if len(p.WCFiles) == 0 {
		p.WCSelectedFile = ""
		p.WCFileSelectedRow = -1
		p.clearLoadedDiff()
		p.Preview.resetContent()
		return
	}
	target := p.WCSelectedFile
	found := false
	for _, f := range p.WCFiles {
		if f.Path == target {
			found = true
			break
		}
	}
	if !found {
		target = p.WCFiles[0].Path
	}
	p.WCSelectedFile = target
	a.selectOutlinePath(&p.WCFileTree, &p.WCFileSelectedRow, target)
	want := diffLoadKey{opID: p.OpID, afterRev: wcCommitID, filePath: target, ignoreWhitespace: p.DiffIgnoreWhitespace}
	if p.diffLoadedKey != want || p.DiffResult == nil || p.DiffErr != "" {
		a.loadRevisionPreview(p, wcCommitID, target, false)
	}
}

func (a *App) selectOutlinePath(state *ui.OutlineState[string], sel *int, target string) {
	for i := 0; i < state.Rows(); i++ {
		if state.Item(i) == target {
			*sel = i
			return
		}
	}
}

func (a *App) loadRevisionPreview(p *ProjectUIState, commitID, filePath string, force bool) {
	a.loadSingleFileDiff(p, commitID, filePath, force)
	a.updatePreviewTarget(p, p.parentCommitOf(commitID), commitID, filePath, force)
}

func fetchSplitDiffFullFiles(ctx context.Context, client *jj.Client, opID, beforeRev, afterRev string, patch editor.FilePatch, maxBytes int64, knownParents []string, hasKnownParents bool) (oldText, newText string, hasFull bool) {
	if patch.Binary || len(patch.Hunks) == 0 {
		return "", "", false
	}
	oldRev := beforeRev
	if patch.OldName != "" && oldRev == "" {
		if hasKnownParents {
			if len(knownParents) == 1 {
				oldRev = knownParents[0]
			} else {
				return "", "", false
			}
		} else {
			parents, err := client.LogLite(ctx, opID, "parents(("+afterRev+"))", 2)
			if err != nil || len(parents) != 1 {
				return "", "", false
			}
			oldRev = parents[0].CommitID
		}
	}

	var oldRes, newRes jj.FileContentResult
	var oldErr, newErr error
	var wg sync.WaitGroup
	if patch.OldName != "" && oldRev != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			oldRes, oldErr = client.FileShowBytes(ctx, opID, oldRev, patch.OldName, maxBytes)
		}()
	}
	if patch.NewName != "" && afterRev != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			newRes, newErr = client.FileShowBytes(ctx, opID, afterRev, patch.NewName, maxBytes)
		}()
	}
	wg.Wait()
	if oldErr != nil || newErr != nil || oldRes.Truncated || newRes.Truncated {
		return "", "", false
	}
	if patch.OldName != "" && oldRes.Missing {
		return "", "", false
	}
	if patch.NewName != "" && newRes.Missing {
		return "", "", false
	}
	return ownedBytesToString(oldRes.Data), ownedBytesToString(newRes.Data), true
}

// ownedBytesToString 将调用方独占且不再修改的新鲜字节切片无拷贝转为只读字符串。
func ownedBytesToString(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	return unsafe.String(unsafe.SliceData(b), len(b))
}

func fetchSingleFileDiffModel(ctx context.Context, client *jj.Client, opID, commitID, filePath string, maxBytes int64, ignoreWS, keepRaw bool, knownParents []string, hasKnownParents bool) (jj.DiffResult, []editor.FilePatch, splitDiffModel, bool, error, error) {
	res, err := client.DiffSingleFileGitWithOptions(ctx, opID, commitID, filePath, maxBytes, ignoreWS)
	var parsed []editor.FilePatch
	var parseErr error
	var splitModel splitDiffModel
	hasModel := false
	if err == nil && !res.Binary && !res.Truncated && res.Patch != "" {
		parsed, parseErr = editor.ParsePatch(res.Patch)
		if parseErr == nil && len(parsed) > 0 {
			var oldFull, newFull string
			var hasFull bool
			if !ignoreWS {
				oldFull, newFull, hasFull = fetchSplitDiffFullFiles(ctx, client, opID, "", commitID, parsed[0], maxBytes, knownParents, hasKnownParents)
			}
			splitModel = buildSplitDiffModel(filePath, parsed[0], oldFull, newFull, hasFull, ignoreWS)
			if !keepRaw {
				splitModel.clearRawText()
			}
			hasModel = true
		}
	}
	return res, parsed, splitModel, hasModel, err, parseErr
}

func (a *App) loadSingleFileDiff(p *ProjectUIState, commitID, filePath string, force bool) {
	if p == nil || p.Project == nil || p.OpID == "" || commitID == "" || filePath == "" {
		return
	}
	preserveView := !force && p.DiffLayout == editor.DiffSplit &&
		p.SplitDiff.ready() && p.SplitDiff.model.filePath == filePath &&
		p.DiffResult != nil && p.DiffResult.Path == filePath && p.DiffErr == ""
	if preserveView {
		p.DiffGen++
		p.DiffErr = ""
	} else {
		p.clearLoadedDiff()
		p.DiffLoading = true
		p.DiffErr = ""
	}
	gen := p.DiffGen

	maxBytes := a.cfg.MaxPreviewBytes
	if force {
		maxBytes = 0
	}
	client := p.Project.Client
	opID := p.OpID
	ignoreWS := p.DiffIgnoreWhitespace
	keepRaw := p.WorkingCopy != nil && p.WorkingCopy.CommitID == commitID
	var knownParents []string
	hasKnownParents := false
	if rev := p.findRevisionByCommitID(commitID); rev != nil {
		knownParents = append([]string(nil), rev.Parents...)
		hasKnownParents = true
	} else if p.WorkingCopy != nil && p.WorkingCopy.CommitID == commitID {
		knownParents = append([]string(nil), p.WorkingCopy.Parents...)
		hasKnownParents = true
	}
	ctx := p.bgContext()

	a.goBG(func() {
		res, parsed, splitModel, hasModel, err, parseErr := fetchSingleFileDiffModel(ctx, client, opID, commitID, filePath, maxBytes, ignoreWS, keepRaw, knownParents, hasKnownParents)
		a.postUI(func() {
			if a.isProjectClosed(p) || gen != p.DiffGen {
				return
			}
			p.DiffLoading = false
			if err != nil {
				p.DiffErr = err.Error()
				p.DiffResult = nil
				return
			}
			if parseErr != nil {
				p.DiffErr = parseErr.Error()
				p.DiffResult = nil
				return
			}
			p.DiffResult = &res
			p.diffLoadedKey = diffLoadKey{opID: opID, afterRev: commitID, filePath: filePath, ignoreWhitespace: ignoreWS}
			if len(parsed) > 0 {
				p.DiffState.SetPatch(parsed[0])
				p.DiffAnnotations.source = diffAnnotationSource{opID: opID, afterRev: commitID, patch: parsed[0]}
				if hasModel {
					if preserveView {
						p.SplitDiff.updateModelPreservingView(splitModel, nil)
					} else {
						p.SplitDiff.setModel(splitModel)
					}
				} else {
					p.SplitDiff.reset()
				}
				if preserveView && p.DiffAnnotations.shown {
					a.refreshDiffAnnotationsSilent(p)
				}
			} else if preserveView {
				p.DiffState.SetPatch(editor.FilePatch{})
				p.SplitDiff.reset()
				p.resetDiffAnnotations()
			}
		})
	})
}

func (a *App) loadRangeSingleFileDiff(p *ProjectUIState, fromRev, toRev, filePath string, force bool) {
	if p == nil || p.Project == nil || p.OpID == "" || fromRev == "" || toRev == "" || filePath == "" {
		return
	}
	p.clearLoadedDiff()
	gen := p.DiffGen
	p.DiffLoading = true
	p.DiffErr = ""

	maxBytes := a.cfg.MaxPreviewBytes
	if force {
		maxBytes = 0
	}
	client := p.Project.Client
	opID := p.OpID
	ignoreWS := p.DiffIgnoreWhitespace
	ctx := p.bgContext()

	a.goBG(func() {
		res, err := client.DiffRangeSingleFileGitWithOptions(ctx, opID, fromRev, toRev, filePath, maxBytes, ignoreWS)
		var parsed []editor.FilePatch
		var parseErr error
		var splitModel splitDiffModel
		hasModel := false
		if err == nil && !res.Binary && !res.Truncated && res.Patch != "" {
			parsed, parseErr = editor.ParsePatch(res.Patch)
			if parseErr == nil && len(parsed) > 0 {
				var oldFull, newFull string
				var hasFull bool
				if !ignoreWS {
					oldFull, newFull, hasFull = fetchSplitDiffFullFiles(ctx, client, opID, fromRev, toRev, parsed[0], maxBytes, nil, false)
				}
				splitModel = buildSplitDiffModel(filePath, parsed[0], oldFull, newFull, hasFull, ignoreWS)
				splitModel.clearRawText()
				hasModel = true
			}
		}
		a.postUI(func() {
			if a.isProjectClosed(p) || gen != p.DiffGen {
				return
			}
			p.DiffLoading = false
			if err != nil {
				p.DiffErr = err.Error()
				p.DiffResult = nil
				return
			}
			if parseErr != nil {
				p.DiffErr = parseErr.Error()
				p.DiffResult = nil
				return
			}
			p.DiffResult = &res
			p.diffLoadedKey = diffLoadKey{opID: opID, beforeRev: fromRev, afterRev: toRev, filePath: filePath, ignoreWhitespace: ignoreWS}
			if len(parsed) > 0 {
				p.DiffState.SetPatch(parsed[0])
				p.DiffAnnotations.source = diffAnnotationSource{opID: opID, beforeRev: fromRev, afterRev: toRev, patch: parsed[0]}
				if hasModel {
					p.SplitDiff.setModel(splitModel)
				}
			}
		})
	})
}

func (a *App) initialOpLogLimitForView(p *ProjectUIState) int {
	if a.opLogLimit > 0 {
		return a.opLogLimit
	}
	if p != nil && p.ActiveView == ViewOperations {
		return defaultOpLogLimit
	}
	return -1
}

func (a *App) initialOpLogLimit() int {
	if a.opLogLimit > 0 {
		return a.opLogLimit
	}
	return defaultOpLogLimit
}

func (a *App) ensureRecentOperationsLoaded(p *ProjectUIState) {
	if p == nil || p.OpsPagination.LoadErr != "" {
		return
	}
	if len(p.Operations) > 0 || !p.OpsPagination.HasMore {
		return
	}
	a.loadRecentOperations(p)
}

func (a *App) loadRecentOperations(p *ProjectUIState) {
	if p == nil || p.Project == nil || p.OpID == "" {
		return
	}
	if p.OpsPagination.LoadingAll {
		return
	}
	limit := a.initialOpLogLimit()
	if limit <= 0 {
		limit = defaultOpLogLimit
	}
	p.OpsPagination.LoadGen++
	gen := p.OpsPagination.LoadGen
	opID := p.OpID
	client := p.Project.Client
	ctx := p.bgContext()
	p.OpsPagination.LoadingAll = true
	p.OpsPagination.LoadingKind = opsLoadRecent
	p.OpsPagination.FailedKind = opsLoadNone
	p.OpsPagination.FailedIntent = opsLoadIntentNone
	p.OpsPagination.LoadErr = ""

	a.goBG(func() {
		ops, err := client.OpLog(ctx, opID, limit+1)
		a.postUI(func() {
			if a.isProjectClosed(p) || gen != p.OpsPagination.LoadGen || p.OpID != opID {
				return
			}
			p.OpsPagination.LoadingAll = false
			p.OpsPagination.LoadingKind = opsLoadNone
			if err != nil {
				p.OpsPagination.LoadErr = err.Error()
				p.OpsPagination.FailedKind = opsLoadRecent
				p.OpsPagination.FailedIntent = opsLoadIntentNone
				return
			}
			hasMore := len(ops) > limit
			if hasMore {
				ops = ops[:limit]
			}
			p.Operations = ops
			p.OpsPagination.HasMore = hasMore
			if !hasMore {
				p.OpsPagination.LoadedOpID = opID
			} else {
				p.OpsPagination.LoadedOpID = ""
			}
			p.OpsPagination.LoadErr = ""
			p.OpsPagination.FailedKind = opsLoadNone
			p.OpsPagination.FailedIntent = opsLoadIntentNone

			prevSelected := p.SelectedOpID
			opIdx := p.resolveOpSelectionRow(p.Operations)
			if opIdx >= 0 && opIdx < len(p.Operations) {
				op := p.Operations[opIdx]
				p.SelectedOpID = op.ID
				if p.ActiveView == ViewOperations && (op.ID != prevSelected || (p.OpShowText == "" && !p.OpShowLoading)) {
					a.loadOpShow(p, opID, op.ID)
				}
			} else {
				p.SelectedOpID = ""
				p.OpSelectedRow = -1
				p.OpShowText = ""
			}
		})
	})
}

func (a *App) loadMoreOperations(p *ProjectUIState, intent opsLoadIntent) {
	if p == nil || p.Project == nil || p.OpID == "" {
		return
	}
	if p.OpsPagination.LoadingAll || !p.OpsPagination.HasMore {
		return
	}
	step := a.initialOpLogLimit()
	if step <= 0 {
		step = defaultOpLogLimit
	}
	limit := len(p.Operations) + step
	prevView := a.cachedOpsPageView(p)
	prevPage := prevView.Page
	prevTotalPages := prevView.TotalPages
	prevBucketKey := prevView.ActiveBucket.Key
	prevTimeUnit := p.OpsPagination.TimeUnit

	p.OpsPagination.LoadGen++
	gen := p.OpsPagination.LoadGen
	opID := p.OpID
	client := p.Project.Client
	ctx := p.bgContext()
	p.OpsPagination.LoadingAll = true
	p.OpsPagination.LoadingKind = opsLoadMore
	p.OpsPagination.FailedKind = opsLoadNone
	p.OpsPagination.FailedIntent = opsLoadIntentNone
	p.OpsPagination.LoadErr = ""

	a.goBG(func() {
		ops, err := client.OpLog(ctx, opID, limit+1)
		a.postUI(func() {
			if a.isProjectClosed(p) || gen != p.OpsPagination.LoadGen || p.OpID != opID {
				return
			}
			p.OpsPagination.LoadingAll = false
			p.OpsPagination.LoadingKind = opsLoadNone
			if err != nil {
				p.OpsPagination.LoadErr = err.Error()
				p.OpsPagination.FailedKind = opsLoadMore
				p.OpsPagination.FailedIntent = intent
				return
			}
			hasMore := len(ops) > limit
			if hasMore {
				ops = ops[:limit]
			}
			p.Operations = ops
			p.OpsPagination.HasMore = hasMore
			if !hasMore {
				p.OpsPagination.LoadedOpID = opID
			} else {
				p.OpsPagination.LoadedOpID = ""
			}
			p.OpsPagination.LoadErr = ""
			p.OpsPagination.FailedKind = opsLoadNone
			p.OpsPagination.FailedIntent = opsLoadIntentNone

			newView := a.cachedOpsPageView(p)
			switch intent {
			case opsLoadIntentNextPage:
				if p.OpsPagination.TimeUnit == prevTimeUnit && newView.ActiveBucket.Key == prevBucketKey && newView.TotalPages > prevTotalPages {
					p.OpsPagination.Page = prevPage + 1
					p.OpList.ScrollTo(0, ui.Start)
				}
			case opsLoadIntentNextPeriod:
				if p.OpsPagination.TimeUnit == prevTimeUnit && prevTimeUnit != opsTimeAll && p.OpsPagination.SelectedBucket == prevBucketKey {
					for i, b := range newView.Buckets {
						if b.Key == prevBucketKey && i+1 < len(newView.Buckets) {
							p.OpsPagination.SelectedBucket = newView.Buckets[i+1].Key
							p.OpsPagination.Page = 1
							p.OpList.ScrollTo(0, ui.Start)
							break
						}
					}
				}
			}

			prevSelected := p.SelectedOpID
			opIdx := p.resolveOpSelectionRow(p.Operations)
			if opIdx >= 0 && opIdx < len(p.Operations) {
				op := p.Operations[opIdx]
				p.SelectedOpID = op.ID
				if p.ActiveView == ViewOperations && (op.ID != prevSelected || (p.OpShowText == "" && !p.OpShowLoading)) {
					a.loadOpShow(p, opID, op.ID)
				}
			} else {
				p.SelectedOpID = ""
				p.OpSelectedRow = -1
				p.OpShowText = ""
			}
		})
	})
}

func (a *App) loadAllOperations(p *ProjectUIState) {
	if p == nil || p.Project == nil || p.OpID == "" {
		return
	}
	if p.OpsPagination.LoadingAll {
		return
	}
	if p.OpsPagination.LoadErr == "" && (!p.OpsPagination.HasMore || p.OpsPagination.LoadedOpID == p.OpID) {
		return
	}
	p.OpsPagination.LoadGen++
	gen := p.OpsPagination.LoadGen
	opID := p.OpID
	client := p.Project.Client
	ctx := p.bgContext()
	p.OpsPagination.LoadingAll = true
	p.OpsPagination.LoadingKind = opsLoadAll
	p.OpsPagination.FailedKind = opsLoadNone
	p.OpsPagination.FailedIntent = opsLoadIntentNone
	p.OpsPagination.LoadErr = ""

	a.goBG(func() {
		ops, err := client.OpLog(ctx, opID, 0)
		a.postUI(func() {
			if a.isProjectClosed(p) || gen != p.OpsPagination.LoadGen || p.OpID != opID {
				return
			}
			p.OpsPagination.LoadingAll = false
			p.OpsPagination.LoadingKind = opsLoadNone
			if err != nil {
				p.OpsPagination.LoadErr = err.Error()
				p.OpsPagination.FailedKind = opsLoadAll
				p.OpsPagination.FailedIntent = opsLoadIntentNone
				return
			}
			p.Operations = ops
			p.OpsPagination.HasMore = false
			p.OpsPagination.LoadedOpID = opID
			p.OpsPagination.LoadErr = ""
			p.OpsPagination.FailedKind = opsLoadNone
			p.OpsPagination.FailedIntent = opsLoadIntentNone

			prevSelected := p.SelectedOpID
			opIdx := p.resolveOpSelectionRow(p.Operations)
			if opIdx >= 0 && opIdx < len(p.Operations) {
				op := p.Operations[opIdx]
				p.SelectedOpID = op.ID
				if p.ActiveView == ViewOperations && (op.ID != prevSelected || (p.OpShowText == "" && !p.OpShowLoading)) {
					a.loadOpShow(p, opID, op.ID)
				}
			} else {
				p.SelectedOpID = ""
				p.OpSelectedRow = -1
				p.OpShowText = ""
			}
		})
	})
}

func (a *App) loadOpShow(p *ProjectUIState, opID, targetOpID string) {
	if p == nil || p.Project == nil || opID == "" || targetOpID == "" {
		return
	}
	p.OpShowGen++
	gen := p.OpShowGen
	p.OpShowLoading = true
	p.OpShowErr = ""
	client := p.Project.Client
	ctx := p.bgContext()

	a.goBG(func() {
		out, err := client.OpShow(ctx, opID, targetOpID)
		a.postUI(func() {
			if a.isProjectClosed(p) || gen != p.OpShowGen || p.SelectedOpID != targetOpID {
				return
			}
			p.OpShowLoading = false
			if err != nil {
				p.OpShowErr = err.Error()
				p.OpShowText = ""
				return
			}
			p.OpShowText = out
		})
	})
}

func (a *App) runWriteOp(p *ProjectUIState, toastKey string, fn func(context.Context, *jj.Client) error) {
	a.runWriteOpInternal(p, toastKey, false, fn)
}

func (a *App) runWriteOpInternal(p *ProjectUIState, toastKey string, clearWCDesc bool, fn func(context.Context, *jj.Client) error) {
	a.runWriteOpPost(p, toastKey, clearWCDesc, fn, nil)
}

func (a *App) runWriteOpPost(p *ProjectUIState, toastKey string, clearWCDesc bool, fn func(context.Context, *jj.Client) error, onDone func(error)) {
	if p.deferAfterChunkRevert(a.tr.T("status.loading"), func() {
		a.runWriteOpPost(p, toastKey, clearWCDesc, fn, onDone)
	}) {
		return
	}
	if !p.beginWrite(a.tr.T("status.loading")) {
		return
	}
	client := p.Project.Client
	ctx := p.bgContext()

	a.goBG(func() {
		err := fn(ctx, client)
		a.postUI(func() {
			p.endWrite()
			if a.isProjectClosed(p) {
				return
			}
			if onDone != nil {
				onDone(err)
			}
			if err != nil {
				p.StatusErr = a.localizeRemoteError(err)
				return
			}
			if clearWCDesc {
				p.WCDescDirty = false
			}
			if toastKey != "" {
				msg := a.tr.T(toastKey)
				p.ToastMsg = msg
				a.pushToast(components.ToastSuccess, msg)
			}
			a.RefreshProject(p, true)
		})
	})
}

func (a *App) localizeRemoteError(err error) string {
	msg := err.Error()
	if strings.Contains(msg, "[remote-auth]") {
		return msg + "\n" + a.tr.T("err.remote_auth_hint")
	}
	if strings.Contains(msg, "[remote-timeout]") {
		return msg + "\n" + a.tr.T("err.remote_timeout_hint")
	}
	return msg
}

func (a *App) execDescribe(p *ProjectUIState, commitID, msg string) {
	if commitID == "" {
		return
	}
	revision := p.changeTarget(commitID)
	a.runWriteOpInternal(p, "toast.described", true, func(ctx context.Context, client *jj.Client) error {
		return client.Describe(ctx, revision, msg)
	})
}

func (a *App) execCommit(p *ProjectUIState, msg string) {
	if p.deferAfterChunkRevert(a.tr.T("status.loading"), func() {
		a.execCommit(p, msg)
	}) {
		return
	}
	summary := a.wcSelectionSummary(p)
	if len(summary.partialChanges) == 0 {
		paths := summary.fullPaths
		a.runWriteOpInternal(p, "toast.committed", true, func(ctx context.Context, client *jj.Client) error {
			return client.Commit(ctx, msg, paths...)
		})
		return
	}
	if p.WorkingCopy == nil || p.OpID == "" || !p.beginWrite(a.tr.T("status.loading")) {
		return
	}
	partialChanges := make([]jj.PartialChange, len(summary.partialChanges))
	for i, ch := range summary.partialChanges {
		ch = clonePartialChange(ch)
		ch.Action = jj.PartialSplit
		ch.Message = msg
		partialChanges[i] = ch
	}
	fullPaths := append([]string(nil), summary.fullPaths...)
	client := p.Project.Client
	ctx := p.bgContext()
	a.goBG(func() {
		splitDone := false
		err := client.ApplyPartialChanges(ctx, partialChanges)
		if err == nil {
			splitDone = true
			if len(fullPaths) > 0 {
				err = client.Squash(ctx, jj.SquashOptions{
					FromCommitID:   "@",
					IntoCommitID:   "@-",
					UseDestMessage: true,
					Paths:          fullPaths,
				})
			}
		}
		a.postUI(func() {
			p.endWrite()
			if a.isProjectClosed(p) {
				return
			}
			if splitDone {
				a.clearPartialSelections(p.ID)
			}
			if err != nil {
				p.StatusErr = a.localizeRemoteError(err)
				if splitDone {
					a.RefreshProject(p, true)
				}
				return
			}
			p.WCDescDirty = false
			toastMsg := a.tr.T("toast.committed")
			p.ToastMsg = toastMsg
			a.pushToast(components.ToastSuccess, toastMsg)
			a.RefreshProject(p, true)
		})
	})
}

func (a *App) execNew(p *ProjectUIState, target string) {
	if a.blockIfDirtyDraft(p) {
		return
	}
	target = p.changeTarget(target)
	a.runWriteOpInternal(p, "toast.new_created", true, func(ctx context.Context, client *jj.Client) error {
		if target == "" {
			return client.New(ctx)
		}
		return client.New(ctx, target)
	})
}

func (a *App) execMerge(p *ProjectUIState, parents []string, description string) {
	if a.blockIfDirtyDraft(p) {
		return
	}
	a.runWriteOpInternal(p, "toast.merged", true, func(ctx context.Context, client *jj.Client) error {
		return client.MergeParents(ctx, parents, description)
	})
}

func (a *App) execEdit(p *ProjectUIState, commitID string) {
	if commitID == "" || a.blockIfDirtyDraft(p) {
		return
	}
	revision := p.changeTarget(commitID)
	a.runWriteOpInternal(p, "toast.edited", true, func(ctx context.Context, client *jj.Client) error {
		return client.Edit(ctx, revision)
	})
}

func isWCRestoreOpForCommit(desc, commitID string) bool {
	return commitID != "" && strings.HasPrefix(desc, "restore into commit "+commitID)
}

func sameWCMetadata(a, b *jj.Revision) bool {
	if a == nil || b == nil {
		return false
	}
	return a.ChangeID == b.ChangeID &&
		slices.Equal(a.Parents, b.Parents) &&
		a.Description == b.Description &&
		a.Conflict == b.Conflict &&
		a.Immutable == b.Immutable &&
		a.Divergent == b.Divergent &&
		a.Root == b.Root
}

func (a *App) execUndo(p *ProjectUIState) {
	a.execUndoRedo(p, false)
}

func (a *App) execRedo(p *ProjectUIState) {
	a.execUndoRedo(p, true)
}

func (a *App) execUndoRedo(p *ProjectUIState, isRedo bool) {
	if a.blockIfDirtyDraft(p) {
		return
	}
	if p.deferAfterChunkRevert(a.tr.T("status.loading"), func() {
		a.execUndoRedo(p, isRedo)
	}) {
		return
	}
	if !p.beginWrite(a.tr.T("status.loading")) {
		return
	}

	toastKey := "toast.undone"
	if isRedo {
		toastKey = "toast.redone"
	}
	proj := p.Project
	client := proj.Client
	ctx := p.bgContext()
	prevOpID := p.OpID
	var prevWC *jj.Revision
	if p.WorkingCopy != nil {
		cp := *p.WorkingCopy
		cp.Parents = slices.Clone(p.WorkingCopy.Parents)
		prevWC = &cp
	}
	prevFile := p.WCSelectedFile
	inWC := p.ActiveView == ViewWorkingCopy
	wantDiff := p.Preview.Mode == PreviewDiff
	preserveSplit := inWC && p.DiffLayout == editor.DiffSplit &&
		p.SplitDiff.ready() && p.SplitDiff.model.filePath == prevFile &&
		p.DiffResult != nil && p.DiffResult.Path == prevFile && p.DiffErr == ""
	wantSplitModel := inWC && wantDiff && p.DiffLayout == editor.DiffSplit
	maxBytes := a.cfg.MaxPreviewBytes
	ignoreWS := p.DiffIgnoreWhitespace
	opsLimit := a.chunkRevertOpsFetchLimit(p)

	a.goBG(func() {
		var err error
		if isRedo {
			err = client.Redo(ctx)
		} else {
			err = client.Undo(ctx)
		}

		var (
			fastOK     bool
			syncRes    workspace.WorkingCopySyncResult
			targetFile string
			diffRes    jj.DiffResult
			parsed     []editor.FilePatch
			splitModel splitDiffModel
			hasModel   bool
			diffErr    error
			parseErr   error
		)
		if err == nil && !isRedo && inWC && prevWC != nil {
			res, syncErr := proj.SyncWorkingCopyHead(ctx, false, true, opsLimit)
			if syncErr == nil &&
				res.WorkingCopy != nil &&
				len(res.Operations) >= 2 &&
				strings.HasPrefix(res.Operations[0].Description, "undo: ") &&
				res.Operations[1].ID == prevOpID &&
				isWCRestoreOpForCommit(res.Operations[1].Description, res.WorkingCopy.CommitID) &&
				sameWCMetadata(prevWC, res.WorkingCopy) {
				fastOK = true
				syncRes = res
				if prevFile != "" {
					for _, f := range res.WCFiles {
						if f.Path == prevFile {
							targetFile = prevFile
							break
						}
					}
				}
				if targetFile == "" && len(res.WCFiles) > 0 {
					targetFile = res.WCFiles[0].Path
				}
				if targetFile != "" && wantSplitModel {
					diffRes, parsed, splitModel, hasModel, diffErr, parseErr = fetchSingleFileDiffModel(
						ctx, client, res.OpID, res.WorkingCopy.CommitID, targetFile,
						maxBytes, ignoreWS, true, res.WorkingCopy.Parents, true,
					)
				}
			}
		}

		a.postUI(func() {
			p.endWrite()
			if a.isProjectClosed(p) {
				return
			}
			if err != nil {
				p.StatusErr = a.localizeRemoteError(err)
				return
			}
			p.WCDescDirty = false
			msg := a.tr.T(toastKey)
			p.ToastMsg = msg
			a.pushToast(components.ToastSuccess, msg)

			if !fastOK || p.ActiveView != ViewWorkingCopy {
				a.RefreshProject(p, false)
				return
			}

			// 单帧原子应用 @ restore 撤销结果，避免全量 FetchSnapshot 与 DiffLoading 闪烁。
			p.RefreshGen++
			p.DiffGen++
			if syncRes.OpID != prevOpID {
				a.clearPartialSelections(p.ID)
			}
			p.OpID = syncRes.OpID
			p.clearOpsAbandonBackupIfStale()
			p.WorkingCopy = syncRes.WorkingCopy
			for i := range p.Revisions {
				if p.Revisions[i].CurrentWorkingCopy || p.Revisions[i].CommitID == prevWC.CommitID {
					p.Revisions[i] = *syncRes.WorkingCopy
					break
				}
			}
			p.GraphRows = jj.BuildGraph(p.Revisions)
			if p.SelectedCommitID != "" && p.SelectedCommitID == prevWC.CommitID {
				p.SelectedCommitID = syncRes.WorkingCopy.CommitID
				p.FilesLoadedOpID = ""
			}
			a.mergeSyncedOperations(p, syncRes)
			p.WCFiles = syncRes.WCFiles
			p.WCFileTreeData = buildFileTree(syncRes.WCFiles)
			openAllTreeDirs(&p.WCFileTree, p.WCFileTreeData)
			p.syncWCCheckboxes(syncRes.WCFiles)

			if targetFile == "" {
				p.WCSelectedFile = ""
				p.WCFileSelectedRow = -1
				p.clearLoadedDiff()
				p.Preview.resetContent()
				return
			}
			p.WCSelectedFile = targetFile
			a.selectOutlinePath(&p.WCFileTree, &p.WCFileSelectedRow, targetFile)
			if !wantSplitModel || p.Preview.Mode != PreviewDiff || p.DiffLayout != editor.DiffSplit {
				a.ensureWorkingCopyDiffSelected(p, syncRes.WorkingCopy.CommitID)
				return
			}
			p.DiffLoading = false
			if diffErr != nil {
				p.DiffErr = diffErr.Error()
				p.DiffResult = nil
				return
			}
			if parseErr != nil {
				p.DiffErr = parseErr.Error()
				p.DiffResult = nil
				return
			}
			p.DiffErr = ""
			p.DiffResult = &diffRes
			p.diffLoadedKey = diffLoadKey{
				opID:             syncRes.OpID,
				afterRev:         syncRes.WorkingCopy.CommitID,
				filePath:         targetFile,
				ignoreWhitespace: ignoreWS,
			}
			if len(parsed) > 0 {
				p.DiffState.SetPatch(parsed[0])
				p.DiffAnnotations.source = diffAnnotationSource{
					opID:     syncRes.OpID,
					afterRev: syncRes.WorkingCopy.CommitID,
					patch:    parsed[0],
				}
				keepView := preserveSplit && targetFile == prevFile
				if hasModel {
					if keepView {
						p.SplitDiff.updateModelPreservingView(splitModel, nil)
					} else {
						p.SplitDiff.setModel(splitModel)
					}
				} else {
					p.SplitDiff.reset()
				}
				if keepView && p.DiffAnnotations.shown {
					a.refreshDiffAnnotationsSilent(p)
				} else if !keepView {
					p.resetDiffAnnotations()
				}
			} else {
				p.DiffState.SetPatch(editor.FilePatch{})
				p.SplitDiff.reset()
				p.resetDiffAnnotations()
			}
		})
	})
}

func (a *App) execFetch(p *ProjectUIState, remote string, allRemotes bool) {
	a.runWriteOp(p, "toast.fetched", func(ctx context.Context, client *jj.Client) error {
		_, err := client.GitFetch(ctx, remote, allRemotes)
		return err
	})
}

func (a *App) execSquash(p *ProjectUIState, opts jj.SquashOptions) {
	if a.blockIfDirtyDraft(p) {
		return
	}
	a.runWriteOpInternal(p, "toast.squashed", true, func(ctx context.Context, client *jj.Client) error {
		return client.Squash(ctx, opts)
	})
}

func (a *App) execSplit(p *ProjectUIState, opts jj.SplitOptions) {
	if a.blockIfDirtyDraft(p) {
		return
	}
	a.runWriteOpInternal(p, "toast.split", true, func(ctx context.Context, client *jj.Client) error {
		return client.Split(ctx, opts)
	})
}

func (a *App) execRebase(p *ProjectUIState, opts jj.RebaseOptions) {
	if a.blockIfDirtyDraft(p) {
		return
	}
	a.runWriteOpInternal(p, "toast.rebased", true, func(ctx context.Context, client *jj.Client) error {
		return client.Rebase(ctx, opts)
	})
}

func (a *App) execSimplifyParents(p *ProjectUIState, commitID string) {
	if commitID == "" || a.blockIfDirtyDraft(p) {
		return
	}
	a.runWriteOp(p, "toast.parents_simplified", func(ctx context.Context, client *jj.Client) error {
		return client.SimplifyParents(ctx, commitID)
	})
}

func (a *App) execDuplicate(p *ProjectUIState, commitID string) {
	if commitID == "" {
		return
	}
	revision := p.changeTarget(commitID)
	a.runWriteOp(p, "toast.duplicated", func(ctx context.Context, client *jj.Client) error {
		return client.Duplicate(ctx, revision, "", "")
	})
}

func (a *App) execAbsorb(p *ProjectUIState, fromCommitID string, paths ...string) {
	if fromCommitID == "" || a.blockIfDirtyDraft(p) {
		return
	}
	a.runWriteOpInternal(p, "toast.absorbed", true, func(ctx context.Context, client *jj.Client) error {
		return client.Absorb(ctx, fromCommitID, paths...)
	})
}

func (a *App) execBookmarkSwitch(p *ProjectUIState, bm jj.Bookmark) {
	if p == nil || bm.Name == "" {
		return
	}
	if a.cfg.BookmarkSwitchMode == "edit" && !bm.IsRemote() && bm.TargetCommitID != "" {
		a.execEdit(p, bm.TargetCommitID)
		return
	}
	a.execNew(p, bm.FullName())
}

func (a *App) execBookmarkAdvance(p *ProjectUIState, names []string, toCommitID string) {
	a.runWriteOp(p, "toast.bookmark_advanced", func(ctx context.Context, client *jj.Client) error {
		return client.BookmarkAdvance(ctx, names, toCommitID)
	})
}

func (a *App) execBookmarkTrack(p *ProjectUIState, name, remote string) {
	a.runWriteOp(p, "toast.bookmark_tracked", func(ctx context.Context, client *jj.Client) error {
		return client.BookmarkTrack(ctx, name, remote)
	})
}

func (a *App) execBookmarkUntrack(p *ProjectUIState, name, remote string) {
	a.runWriteOp(p, "toast.bookmark_untracked", func(ctx context.Context, client *jj.Client) error {
		return client.BookmarkUntrack(ctx, name, remote)
	})
}

func (a *App) execTagTrack(p *ProjectUIState, name, remote string) {
	a.runWriteOp(p, "toast.tag_tracked", func(ctx context.Context, client *jj.Client) error {
		return client.TagTrack(ctx, name, remote)
	})
}

func (a *App) execTagUntrack(p *ProjectUIState, name, remote string) {
	a.runWriteOp(p, "toast.tag_untracked", func(ctx context.Context, client *jj.Client) error {
		return client.TagUntrack(ctx, name, remote)
	})
}

func (a *App) execGitInitColocate(dir string) {
	a.globalLoading = true
	a.globalBusyMsg = a.tr.T("status.loading")
	a.globalErr = ""
	a.goBG(func() {
		err := jj.GitInitColocate(context.Background(), a.runner, dir)
		a.postUI(func() {
			a.globalLoading = false
			a.globalBusyMsg = ""
			if err != nil {
				a.setError(err.Error())
				return
			}
			a.globalToast = a.tr.T("toast.colocated")
			a.activateRepo(dir)
		})
	})
}

func (a *App) jumpToCommit(p *ProjectUIState, commitID, revsetFallback string) {
	if p == nil {
		return
	}
	if commitID != "" {
		p.ActiveView = ViewLog
		p.ReviewFilter = ""
		for i, r := range p.Revisions {
			if r.CommitID == commitID {
				a.onSelectLogRevision(p, i, r)
				return
			}
		}
	}
	if revsetFallback != "" {
		p.ActiveView = ViewLog
		p.RevsetPreset = ""
		p.TrackedGraphBookmarks = nil
		p.RevsetQuery = revsetFallback
		p.LogSearchText, p.LogSearchRegex = revsetFallback, false
		p.SelectedCommitID = commitID
		a.RefreshLogOnly(p)
	}
}

func (a *App) openDescribeDialog(p *ProjectUIState, rev jj.Revision) {
	a.describeDlg = DescribeDialogState{
		Open:      true,
		ProjectID: p.ID,
		CommitID:  rev.CommitID,
		ChangeID:  rev.DisplayChangeID(),
		Message:   strings.TrimRight(rev.Description, "\r\n"),
	}
}

func (a *App) promptAbandon(p *ProjectUIState, rev jj.Revision) {
	if p == nil || a.blockIfDirtyDraft(p) {
		return
	}
	summary := rev.Summary()
	if summary == "" {
		summary = a.tr.T("log.no_description")
	}
	target := fmt.Sprintf("%s — %s", rev.DisplayChangeID(), summary)
	a.confirmDlg = ConfirmDialogState{
		Open:           true,
		ProjectID:      p.ID,
		Title:          a.tr.T("dialog.danger.abandon_title"),
		Message:        a.tr.T("dialog.danger.abandon_msg"),
		Affected:       []string{target},
		CommandPreview: jj.FormatCommandPreview(jj.AbandonArgs(rev.CommitID)...),
		OnConfirm: func() {
			if a.projects[p.ID] != p || a.blockIfDirtyDraft(p) {
				return
			}
			a.runWriteOpInternal(p, "toast.abandoned", true, func(ctx context.Context, client *jj.Client) error {
				return client.Abandon(ctx, rev.CommitID)
			})
		},
	}
}

func (a *App) promptRestore(p *ProjectUIState, rev jj.Revision, filePath string) {
	if p == nil || a.blockIfDirtyDraft(p) {
		return
	}
	title := a.tr.T("dialog.danger.restore_all_title")
	msg := a.tr.T("dialog.danger.restore_all_msg")
	affected := []string{rev.DisplayChangeID()}
	var paths []string
	if filePath != "" {
		title = a.tr.T("dialog.danger.restore_file_title")
		msg = a.tr.T("dialog.danger.restore_file_msg")
		affected = []string{filePath}
		paths = []string{filePath}
	}
	a.confirmDlg = ConfirmDialogState{
		Open:           true,
		ProjectID:      p.ID,
		Title:          title,
		Message:        msg,
		Affected:       affected,
		CommandPreview: jj.FormatCommandPreview(jj.RestoreArgs(rev.CommitID, paths...)...),
		OnConfirm: func() {
			if a.projects[p.ID] != p || a.blockIfDirtyDraft(p) {
				return
			}
			a.runWriteOp(p, "toast.restored", func(ctx context.Context, client *jj.Client) error {
				return client.Restore(ctx, rev.CommitID, paths...)
			})
		},
	}
}

func (a *App) promptBookmarkDelete(p *ProjectUIState, bm jj.Bookmark) {
	if p == nil {
		return
	}
	a.confirmDlg = ConfirmDialogState{
		Open:           true,
		ProjectID:      p.ID,
		Title:          a.tr.T("dialog.danger.bookmark_delete_title"),
		Message:        a.tr.T("dialog.danger.bookmark_delete_msg"),
		Affected:       []string{bm.FullName()},
		CommandPreview: jj.FormatCommandPreview(jj.BookmarkDeleteArgs(bm.Name)...),
		OnConfirm: func() {
			if a.projects[p.ID] != p {
				return
			}
			a.runWriteOp(p, "toast.bookmark_deleted", func(ctx context.Context, client *jj.Client) error {
				return client.BookmarkDelete(ctx, bm.Name)
			})
		},
	}
}

func (a *App) promptBookmarkForget(p *ProjectUIState, bm jj.Bookmark) {
	if p == nil {
		return
	}
	a.confirmDlg = ConfirmDialogState{
		Open:           true,
		ProjectID:      p.ID,
		Title:          a.tr.T("dialog.danger.bookmark_forget_title"),
		Message:        a.tr.T("dialog.danger.bookmark_forget_msg"),
		Affected:       []string{bm.FullName()},
		CommandPreview: jj.FormatCommandPreview(jj.BookmarkForgetArgs(bm.Name, false)...),
		OnConfirm: func() {
			if a.projects[p.ID] != p {
				return
			}
			a.runWriteOp(p, "toast.bookmark_forgotten", func(ctx context.Context, client *jj.Client) error {
				return client.BookmarkForget(ctx, bm.Name, false)
			})
		},
	}
}

func (a *App) promptParallelize(p *ProjectUIState) {
	chosen := p.selectedRevisionsOldestFirst()
	if len(chosen) < 2 {
		p.StatusErr = a.tr.T("parallelize.invalid")
		return
	}
	ids := make([]string, len(chosen))
	for i, rev := range chosen {
		if rev.Root || rev.Immutable {
			p.StatusErr = a.tr.T("parallelize.invalid")
			return
		}
		ids[i] = rev.CommitID
	}
	args, err := jj.ParallelizeArgs(ids)
	if err != nil {
		p.StatusErr = err.Error()
		return
	}
	labels := make([]string, len(ids))
	for i, id := range ids {
		labels[i] = p.revisionLabel(id)
	}
	a.confirmDlg = ConfirmDialogState{
		Open:           true,
		ProjectID:      p.ID,
		Title:          a.tr.T("dialog.parallelize.title"),
		Message:        a.tr.Tf("dialog.parallelize.message", len(chosen)),
		Affected:       labels,
		CommandPreview: jj.FormatCommandPreview(args...),
		OnConfirm: func() {
			p.LogSelection.Clear()
			a.execParallelize(p, ids)
		},
	}
}

func (a *App) execParallelize(p *ProjectUIState, ids []string) {
	a.runWriteOpInternal(p, "toast.parallelized", false, func(ctx context.Context, client *jj.Client) error {
		return client.Parallelize(ctx, ids)
	})
}

func (a *App) promptOpAction(p *ProjectUIState, op jj.Operation, revert bool) {
	if p == nil || p.Project == nil || p.Loading || p.OpID == "" || op.ID == "" || (revert && op.Root) || (!revert && op.Current) {
		return
	}
	if p.WCDescDirty || hasNodeActionDraft(p) {
		p.StatusErr = a.tr.T("ops.dirty")
		return
	}
	title, message, toast := "dialog.danger.op_restore_title", "dialog.danger.op_restore_msg", "toast.op_restored"
	args, apply := jj.OpRestoreArgs(op.ID), (*jj.Client).OpRestore
	if revert {
		title, message, toast = "ops.revert_title", "ops.revert_msg", "ops.reverted"
		args, apply = jj.OpRevertArgs(op.ID), (*jj.Client).OpRevert
	}
	expected := p.OpID
	stale := a.tr.T("ops.stale")
	a.confirmDlg = ConfirmDialogState{
		Open: true, Title: a.tr.T(title), Message: a.tr.T(message),
		Affected:       []string{fmt.Sprintf("%s — %s", op.ShortID(), op.Description)},
		CommandPreview: jj.FormatCommandPreview(args...),
		OnConfirm: func() {
			if a.activeProject() != p || p.OpID != expected || p.Loading {
				a.setError(stale)
				return
			}
			if p.WCDescDirty || hasNodeActionDraft(p) {
				p.StatusErr = a.tr.T("ops.dirty")
				return
			}
			a.runWriteOp(p, toast, func(ctx context.Context, client *jj.Client) error {
				current, err := client.CurrentOpID(ctx, true)
				if err != nil {
					return err
				}
				if current != expected {
					return fmt.Errorf("%s", stale)
				}
				return apply(client, ctx, op.ID)
			})
		},
	}
}

func (a *App) promptOpAbandon(p *ProjectUIState, op jj.Operation) {
	if p == nil || p.Project == nil || p.Loading || p.OpID == "" || op.ID == "" || op.Current || op.Root {
		return
	}
	targetID := op.ID
	affected := []string{fmt.Sprintf("%s — %s", op.ShortID(), strings.TrimSpace(op.Description))}
	a.promptOpAbandonTarget(
		p,
		jj.OpAbandonArgs(targetID),
		"ops.abandon_title",
		"ops.abandon_msg",
		affected,
		"ops.abandoned",
		"ops.abandoned_gc",
		op.ShortID(),
		false,
		func(ctx context.Context, client *jj.Client) error {
			return client.OpAbandon(ctx, targetID)
		},
	)
}

func (a *App) promptOpAbandonBefore(p *ProjectUIState, op jj.Operation) {
	if p == nil || p.Project == nil || p.Loading || p.OpID == "" || op.ID == "" || op.Current || op.Root {
		return
	}
	target := ".." + op.ID
	affected := []string{a.tr.Tf("ops.abandon_before_affected", op.ShortID(), strings.TrimSpace(op.Description))}
	a.promptOpAbandonTarget(
		p,
		jj.OpAbandonArgs(target),
		"ops.abandon_before_title",
		"ops.abandon_before_msg",
		affected,
		"ops.abandoned_before",
		"ops.abandoned_before_gc",
		".."+op.ShortID(),
		false,
		func(ctx context.Context, client *jj.Client) error {
			return client.OpAbandon(ctx, target)
		},
	)
}

func (a *App) promptOpAbandonAll(p *ProjectUIState) {
	if !hasAbandonableOperations(p) || p.Project == nil || p.Loading {
		return
	}
	a.promptOpAbandonTarget(
		p,
		jj.OpAbandonArgs("..@-"),
		"ops.abandon_all_title",
		"ops.abandon_all_msg",
		[]string{a.tr.T("ops.abandon_all_affected")},
		"ops.abandoned_all",
		"ops.abandoned_all_gc",
		"",
		true,
		func(ctx context.Context, client *jj.Client) error {
			return client.OpAbandonAll(ctx)
		},
	)
}

func (a *App) promptOpAbandonTarget(
	p *ProjectUIState,
	previewArgs []string,
	titleKey, msgKey string,
	affected []string,
	toastKey, toastGCKey string,
	backupLabel string,
	isAll bool,
	apply func(context.Context, *jj.Client) error,
) {
	if p == nil || p.Project == nil || p.Loading || p.OpID == "" || apply == nil {
		return
	}
	if p.WCDescDirty || hasNodeActionDraft(p) {
		p.StatusErr = a.tr.T("ops.dirty")
		return
	}
	expected := p.OpID
	stale := a.tr.T("ops.stale")
	a.confirmDlg = ConfirmDialogState{
		Open:           true,
		ProjectID:      p.ID,
		Title:          a.tr.T(titleKey),
		Message:        a.tr.T(msgKey),
		DangerWarning:  a.tr.T("ops.abandon.warning"),
		Affected:       affected,
		CommandPreview: jj.FormatCommandPreview(previewArgs...),
		OptionLabel:    a.tr.T("ops.abandon.gc_option"),
		OptionNote:     a.tr.T("ops.abandon.gc_note"),
		OptionChecked:  false,
		OptionCommand:  jj.FormatCommandPreview(jj.UtilGCArgs(true)...),
		OnConfirmOpt: func(runGC bool) {
			if a.activeProject() != p || p.OpID != expected || p.Loading {
				a.setError(stale)
				return
			}
			if p.WCDescDirty || hasNodeActionDraft(p) {
				p.StatusErr = a.tr.T("ops.dirty")
				return
			}
			toast := toastKey
			if runGC {
				toast = toastGCKey
			}
			var abandoned bool
			var afterOpID string
			a.runWriteOpPost(p, toast, false, func(ctx context.Context, client *jj.Client) error {
				current, err := client.CurrentOpID(ctx, true)
				if err != nil {
					return err
				}
				if current != expected {
					return fmt.Errorf("%s", stale)
				}
				if err := apply(ctx, client); err != nil {
					return err
				}
				abandoned = true
				if runGC {
					if err := client.UtilGC(ctx, true); err != nil {
						return errors.New(a.tr.Tf("ops.abandon_gc_err", err.Error()))
					}
					return nil
				}
				afterOpID, _ = client.CurrentOpID(ctx, true)
				return nil
			}, func(err error) {
				if !abandoned {
					return
				}
				if runGC || err != nil || p.ActiveView != ViewOperations || afterOpID == "" {
					p.OpsAbandonBackup = nil
					return
				}
				p.OpsAbandonBackup = &opsAbandonBackup{
					OldOpID:         expected,
					AfterOpID:       afterOpID,
					Label:           backupLabel,
					IsAll:           isAll,
					AwaitingRefresh: true,
				}
			})
		},
	}
}

func (a *App) execOpRollback(p *ProjectUIState) {
	if p == nil || p.Project == nil || p.Loading {
		return
	}
	p.clearOpsAbandonBackupIfStale()
	backup := p.OpsAbandonBackup
	if backup == nil {
		p.StatusErr = a.tr.T("ops.abandon.rollback_stale")
		return
	}
	if p.WCDescDirty || hasNodeActionDraft(p) {
		p.StatusErr = a.tr.T("ops.dirty")
		return
	}
	expected := backup.AfterOpID
	oldOpID := backup.OldOpID
	staleMsg := a.tr.T("ops.abandon.rollback_stale")
	a.runWriteOpPost(p, "ops.abandon.rolled_back", false, func(ctx context.Context, client *jj.Client) error {
		current, err := client.CurrentOpID(ctx, true)
		if err != nil {
			return err
		}
		if current != expected {
			return errors.New(staleMsg)
		}
		return client.OpIntegrate(ctx, oldOpID)
	}, func(err error) {
		if err == nil {
			p.OpsAbandonBackup = nil
			p.opsForceReplace = true
			return
		}
		if strings.Contains(err.Error(), staleMsg) ||
			strings.Contains(err.Error(), "No operation ID matching") {
			p.OpsAbandonBackup = nil
		}
	})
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

func (a *App) initRepoInDirectory() {
	a.goBG(func() {
		dir, err := a.openDirDialog()
		a.postUI(func() {
			if err != nil {
				a.setError(a.tr.Tf("err.open_dir", err))
				return
			}
			clean := filepath.Clean(strings.TrimSpace(dir))
			if clean == "" || clean == "." {
				return
			}
			a.globalLoading = true
			a.globalBusyMsg = a.tr.T("status.loading")
			a.globalErr = ""
			a.goBG(func() {
				err := jj.InitGitRepo(context.Background(), a.runner, clean)
				a.postUI(func() {
					a.globalLoading = false
					a.globalBusyMsg = ""
					if err != nil {
						a.setError(err.Error())
						return
					}
					msg := a.tr.T("toast.repo_initialized")
					a.globalToast = msg
					a.pushToast(components.ToastSuccess, msg)
					a.activateRepo(clean)
				})
			})
		})
	})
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
