package uiapp

import (
	"context"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/secret"
	"jjgo/internal/theme"
	"jjgo/internal/uiapp/oslaunch"
	"jjgo/internal/uikit"
	"jjgo/internal/uikit/command"
	"jjgo/internal/workspace"
	"jjgo/resources"
)

const (
	defaultOpLogLimit           = 100
	compactToolbarWidth float32 = 900
)

type appThemeKey struct {
	themeID        string
	windowBackdrop string
	uiFontFamily   string
	uiFontSize     float32
	monoFontFamily string
	monoFontSize   float32
	uiZoom         float32
}

func themeKeyFromConfig(cfg config.Config) appThemeKey {
	return appThemeKey{
		themeID:        cfg.ThemeID,
		windowBackdrop: cfg.WindowBackdrop,
		uiFontFamily:   cfg.UIFontFamily,
		uiFontSize:     cfg.UIFontSize,
		monoFontFamily: cfg.MonoFontFamily,
		monoFontSize:   cfg.MonoFontSize,
		uiZoom:         cfg.UIZoom,
	}
}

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
	ConfigCoordinator    *config.Coordinator
	SecretStore          secret.Store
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

// App 持有应用状态、多项目工作区管理器以及原生 MyGo UI。
type App struct {
	importUI              githubImportState
	cfgPath               string
	dataDir               string
	reviewsDir            string
	cfg                   config.Config
	tr                    *i18n.Translator
	localeSig             *ui.Signal[string]
	theme                 theme.AppTheme
	themeConfigSig        *ui.Signal[appThemeKey]
	appThemeSig           *ui.Signal[theme.AppTheme]
	rowDensitySig         *ui.Signal[string]
	annotateFieldsSig     *ui.Signal[diffAnnotationFields]
	runner                *jj.ExecRunner
	wsMgr                 *workspace.Manager
	postUI                func(func())
	openDirDialog         func() (string, error)
	launchPath            func(absolute string, directory, edit bool) error
	launchTerminal        func(repoDir, configuredCmd string) error
	onLocaleSync          func(locale string)
	onThemeSync           func(dark, followSystem bool)
	onBackdropSync        func(backdrop theme.WindowBackdrop)
	onCheckForUpdates     func()
	onUpdateMirrorSync    func(mirror string, fallbackDirect bool)
	onUpdatePrefsSync     func(autoCheck, autoDownload bool)
	onProbeUpdateMirrors  func(ctx context.Context) (string, []UpdateMirrorProbe)
	onExit                func()
	updateStatus          UpdateStatus
	updateProbing         bool
	updateProbeGen        uint64
	updateProbeCancel     context.CancelFunc
	diffPopout            diffPopoutState
	inShell               bool
	appVersion            string
	appIcon               ui.ImageSource
	syncedThemeID         string
	syncedBackdrop        theme.WindowBackdrop
	setDesktopBlur        func(theme.WindowBackdrop) bool
	desktopBlurActive     bool
	desktopBlurActiveSig  *ui.Signal[bool]
	backdropSynced        bool
	reduceTransparency    bool
	reduceTransparencySig *ui.Signal[bool]
	opLogLimit            int

	projects           map[string]*ProjectUIState
	projectOrder       []string
	projectOrderSig    *ui.Signal[[]string]
	activeProjectID    string
	activeProjectIDSig *ui.Signal[string]
	pendingOpens       int
	restoreOrder       []string
	restoreActive      string

	pushDryRunSeq    uint64
	pushDryRunCancel context.CancelFunc

	consoleSplitRatio    float32
	consoleSplitRatioSig *ui.Signal[float32]
	consoleHeight        float32
	consoleHeightSig     *ui.Signal[float32]
	consoleOpen          bool
	consoleOpenSig       *ui.Signal[bool]
	commandLogs          []jj.CommandLogEntry
	commandLogsSig       *ui.Signal[[]jj.CommandLogEntry]
	selectedLogID        uint64
	selectedLogIDSig     *ui.Signal[uint64]

	globalLoading   bool
	globalBusyMsg   string
	globalErr       string
	configLoadError string
	globalToast     string
	statusRevSig    *ui.Signal[uint64]
	pendingToasts   []ui.Toast
	toastSeqSig     *ui.Signal[uint64]

	logSearchEl     *ui.TextInputElement
	compareFilterEl *ui.TextInputElement

	cmdPaletteOpen    bool
	cmdPaletteOpenSig *ui.Signal[bool]
	cmdPaletteState   *command.State

	bgWG sync.WaitGroup

	cfgSaveMu        sync.Mutex
	cfgInFlightWG    sync.WaitGroup
	cfgSaveTimer     *time.Timer
	cfgSaveSeq       uint64
	cfgSaveDirty     bool
	cfgPendingLayout map[string]layoutDelta

	cfgStateMu        sync.Mutex
	cfgCoord          *config.Coordinator
	secretStore       secret.Store
	cfgUnknown        bool
	cfgUnknownErr     string
	aiConfigVersion    uint64
	secretWorkersWG    sync.WaitGroup
	cfgPostCommitHook  func(config.CommitKind, config.PublishResult) config.PublishResult
	settingsDiagCancel context.CancelFunc

	aiSession            aiSessionCredential
	aiPreview            aiPreviewState
	describeAIDraft      aiDraftState
	describeDlgSeq       uint64
	describeDlgInstID    uint64
	describeDlgProjectID string
	describeDlgCommitID  string
	describeDlgChangeID  string
	describeDescVer      uint64
	aiHTTPClient         *http.Client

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
	aiProfileDlg      aiProfileDialog
	aiProfileSessions map[string]aiSessionCredential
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

	initialTheme := theme.ResolveWithOptions(cfg.ThemeID, true, theme.TypographyOptions{
		UIFontFamily:   cfg.UIFontFamily,
		UIFontSize:     cfg.UIFontSize,
		MonoFontFamily: cfg.MonoFontFamily,
		MonoFontSize:   cfg.MonoFontSize,
	})

	a := &App{
		cfgPath:               opts.ConfigPath,
		cfgCoord:              opts.ConfigCoordinator,
		secretStore:           opts.SecretStore,
		dataDir:               dataDir,
		reviewsDir:            reviewsDir,
		cfg:                   cfg,
		tr:                    tr,
		localeSig:             ui.NewSignal(tr.Locale()),
		theme:                 initialTheme,
		themeConfigSig:        ui.NewSignal(themeKeyFromConfig(cfg)),
		appThemeSig:           ui.NewSignalFunc(initialTheme, nil),
		rowDensitySig:         ui.NewSignal(cfg.RowDensity),
		annotateFieldsSig:     ui.NewSignal(diffAnnotationFields{ShowChangeID: cfg.AnnotateShowChangeID, ShowAuthor: cfg.AnnotateShowAuthor, ShowTime: cfg.AnnotateShowTime}),
		runner:                runner,
		wsMgr:                 workspace.NewManager(opts.WatcherFactory),
		postUI:                postUI,
		openDirDialog:         openDlg,
		launchTerminal:        opts.LaunchTerminal,
		onLocaleSync:          opts.OnLocaleSync,
		onThemeSync:           opts.OnThemeSync,
		onBackdropSync:        opts.OnBackdropSync,
		onCheckForUpdates:     opts.OnCheckForUpdates,
		onUpdateMirrorSync:    opts.OnUpdateMirrorSync,
		onUpdatePrefsSync:     opts.OnUpdatePrefsSync,
		onProbeUpdateMirrors:  opts.OnProbeUpdateMirrors,
		onExit:                opts.OnExit,
		inShell:               opts.EmbeddedHeader,
		appVersion:            appVer,
		appIcon:               appIcon,
		desktopBlurActiveSig:  ui.NewSignal(false),
		reduceTransparencySig: ui.NewSignal(false),
		projects:              make(map[string]*ProjectUIState),
		projectOrderSig:       ui.NewSignalFunc([]string(nil), slices.Equal),
		activeProjectIDSig:    ui.NewSignal(""),
		consoleSplitRatio:     55,
		consoleSplitRatioSig:  ui.NewSignal[float32](55),
		consoleHeight:         180,
		consoleHeightSig:      ui.NewSignal[float32](180),
		consoleOpenSig:        ui.NewSignal(false),
		commandLogsSig:        ui.NewSignalFunc([]jj.CommandLogEntry(nil), nil),
		selectedLogIDSig:      ui.NewSignal[uint64](0),
		toastSeqSig:           ui.NewSignal[uint64](0),
		statusRevSig:          ui.NewSignal[uint64](0),
		cmdPaletteOpenSig:     ui.NewSignal(false),
		cmdPaletteState:       command.NewState(),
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
		a.cfgCoord = nil
		a.configLoadError = opts.ConfigLoadError.Error()
		a.pushToast(uikit.ToastError, a.tr.Tf("status.config_load_failed", a.configLoadError))
	} else if a.cfgPath != "" && a.cfgCoord == nil {
		a.cfgCoord = config.CoordinatorForPath(a.cfgPath)
	}
	if a.secretStore == nil {
		a.secretStore = secret.NewPlatformStore()
	}
	return a
}

func (a *App) currentTheme() theme.AppTheme {
	c := ui.Current()
	if c != nil {
		if appT, ok := theme.FromUI(c.Theme()); ok && appT != nil {
			return *appT
		}
	}
	if a.appThemeSig != nil {
		return a.appThemeSig.Get()
	}
	return a.theme
}

func (a *App) isReduceTransparency() bool {
	if a.reduceTransparencySig != nil {
		return a.reduceTransparencySig.Get()
	}
	return a.reduceTransparency
}

func (a *App) setReduceTransparency(v bool) {
	a.reduceTransparency = v
	if a.reduceTransparencySig != nil {
		a.reduceTransparencySig.Set(v)
	}
}

func (a *App) isDesktopBlurActive() bool {
	if a.desktopBlurActiveSig != nil {
		return a.desktopBlurActiveSig.Get()
	}
	return a.desktopBlurActive
}

func (a *App) setDesktopBlurActive(v bool) {
	a.desktopBlurActive = v
	if a.desktopBlurActiveSig != nil {
		a.desktopBlurActiveSig.Set(v)
	}
}

func (a *App) setConsoleOpen(open bool) {
	a.consoleOpen = open
	if a.consoleOpenSig != nil {
		a.consoleOpenSig.Set(open)
	}
}

func (a *App) setCommandLogs(logs []jj.CommandLogEntry) {
	a.commandLogs = logs
	if a.commandLogsSig != nil {
		a.commandLogsSig.Set(slices.Clone(logs))
	}
}

func (a *App) setActiveProjectID(id string) {
	a.activeProjectID = id
	if a.activeProjectIDSig != nil {
		a.activeProjectIDSig.Set(id)
	}
}

func (a *App) setProjectOrder(order []string) {
	a.projectOrder = order
	if a.projectOrderSig != nil {
		a.projectOrderSig.Set(slices.Clone(order))
	}
}

func (a *App) syncThemeConfig() {
	if a.themeConfigSig != nil {
		a.themeConfigSig.Set(themeKeyFromConfig(a.cfg))
	}
}

func (a *App) rowDensityValue() string {
	if a.rowDensitySig != nil {
		return a.rowDensitySig.Get()
	}
	return a.cfg.RowDensity
}

func (a *App) syncRowDensity() {
	if a.rowDensitySig != nil {
		a.rowDensitySig.Set(a.cfg.RowDensity)
	}
}

func (a *App) annotateFieldsValue() diffAnnotationFields {
	if a.annotateFieldsSig != nil {
		f := a.annotateFieldsSig.Get()
		if f.enabledCount() == 0 {
			f.ShowChangeID = true
		}
		return f
	}
	return a.annotateFields()
}

func (a *App) syncAnnotateFields() {
	if a.annotateFieldsSig != nil {
		a.annotateFieldsSig.Set(a.annotateFields())
	}
}

func (a *App) resolveThemeFor(k appThemeKey, systemDark bool, prefs ui.Preferences) theme.AppTheme {
	t := theme.ResolveWithOptions(k.themeID, systemDark, theme.TypographyOptions{
		UIFontFamily:   k.uiFontFamily,
		UIFontSize:     k.uiFontSize,
		MonoFontFamily: k.monoFontFamily,
		MonoFontSize:   k.monoFontSize,
	}).WithPreferences(prefs)
	t.WindowBackdrop = t.EffectiveBackdrop(backdropPreference(k.windowBackdrop))
	cp := t
	t.UI = *theme.AppKey.With(&t.UI, &cp)
	return t
}

// SetUpdateStatus 替换 UI 持有的自更新状态快照（需在 UI 线程调用）。
func (a *App) SetUpdateStatus(status UpdateStatus) {
	status.ProbeResults = slices.Clone(status.ProbeResults)
	a.updateStatus = status
	if a.settingsDlg.Open && !a.settingsDlg.UpdatePrefsDirty {
		a.settingsDlg.UpdateAutoCheck = status.AutomaticChecks
		a.settingsDlg.UpdateAutoDownload = status.AutomaticDownloads
		if a.settingsDlg.updateAutoCheckSig != nil {
			a.settingsDlg.updateAutoCheckSig.Set(status.AutomaticChecks)
		}
		if a.settingsDlg.updateAutoDownloadSig != nil {
			a.settingsDlg.updateAutoDownloadSig.Set(status.AutomaticDownloads)
		}
	}
	bumpSignal(&a.settingsDlg.revSig)
}

// Close 释放所有后台仓库监听器并取消在途项目任务。
func (a *App) Close() {
	a.closeAIProfileDialog()
	a.settingsDlg.modelList.reset()
	clear(a.settingsDlg.aiRememberedGuard)
	a.settingsDlg.clearAIProfileKeyGuards()
	a.flushPendingConfigSave()
	if a.updateProbeCancel != nil {
		a.updateProbeCancel()
		a.updateProbeCancel = nil
	}
	if a.settingsDiagCancel != nil {
		a.settingsDiagCancel()
		a.settingsDiagCancel = nil
	}
	if a.runner != nil {
		a.runner.SetOnCommand(nil)
	}
	a.closeDiffPopout()
	a.cancelGitHubImport()
	a.cancelGitHubPullDialog()
	a.closeHistoryDialog()
	a.cancelAllAI()
	a.cancelPushDryRun()
	for _, p := range a.projects {
		p.releaseWCAIDrafts()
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

// BindFrameTheme 在窗口挂载时注册主题配置与系统外观/辅助功能偏好的响应式同步。
func (a *App) BindFrameTheme() {
	c := ui.Current()
	type themeWatchInput struct {
		key   appThemeKey
		prefs ui.Preferences
	}
	ui.Watch(func() themeWatchInput {
		return themeWatchInput{
			key:   a.themeConfigSig.Get(),
			prefs: c.Preferences(),
		}
	}, func(v, _ themeWatchInput) {
		if a.reduceTransparency != v.prefs.ReduceTransparency {
			a.setReduceTransparency(v.prefs.ReduceTransparency)
			a.syncWindowBackdrop()
		}
		if theme.FollowsSystem(v.key.themeID) {
			light := a.resolveThemeFor(v.key, false, v.prefs)
			dark := a.resolveThemeFor(v.key, true, v.prefs)
			c.SetThemes(&light.UI, &dark.UI)
		} else {
			resolved := a.resolveThemeFor(v.key, true, v.prefs)
			c.SetTheme(&resolved.UI)
		}
		if v.key.uiZoom > 0 {
			c.SetZoom(v.key.uiZoom)
		}
		if appT, ok := theme.FromUI(c.Theme()); ok && appT != nil {
			a.theme = *appT
			a.appThemeSig.Set(*appT)
		}
	})
	ui.Watch(func() bool {
		return c.Theme().Dark
	}, func(_, _ bool) {
		if appT, ok := theme.FromUI(c.Theme()); ok && appT != nil {
			a.theme = *appT
			a.appThemeSig.Set(*appT)
		}
	})
}

// ResolveFrameTheme 保留给 WindowShellOptions.Theme，内部安装响应式主题绑定并返回 nil
// 以避免外层单次调用 c.SetTheme 覆盖 c.SetThemes 的系统外观自动跟随能力。
func (a *App) ResolveFrameTheme() *ui.Theme {
	a.BindFrameTheme()
	return nil
}

// ViewToastInset 返回顶部 Toast 需要额外避开悬浮工具栏的高度偏移（不含窗口标题栏）。
func (a *App) ViewToastInset() float32 {
	if a.activeProjectReactive() == nil {
		return 12
	}
	_, inset := a.toolbarMetrics()
	return inset + 8
}

// View 为独立窗口或 Tester 宿主渲染完整的应用界面。
func (a *App) View() {
	a.BindFrameTheme()
	a.PaintWindowBackground()
	uikit.WithDialogWindowDrag(0, func() {
		a.ViewContent()
	})
	uikit.Toasts(uikit.ToastOptions{
		Placement: uikit.ToastTopEnd,
		InsetFunc: func() float32 {
			toastInset := a.ViewToastInset()
			if !a.inShell {
				toastInset += 43
			}
			return toastInset
		},
		CloseLabelFunc: func() string {
			if a.localeSig != nil {
				_ = a.localeSig.Get()
			}
			return a.tr.T("dialog.close")
		},
	})
}

type viewContentKey struct {
	locale    string
	projectID string
	view      ViewKind
}

// ViewContent 渲染项目标签栏、工具栏、当前视图、控制台、状态栏与对话框。
func (a *App) ViewContent() {
	c := ui.Current()
	ui.Watch(func() uint64 {
		return a.toastSeqSig.Get()
	}, func(_, _ uint64) {
		if len(a.pendingToasts) == 0 {
			return
		}
		toasts := a.pendingToasts
		a.pendingToasts = nil
		for _, toast := range toasts {
			c.AddToast(toast)
		}
	})

	a.installGlobalShortcuts()

	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Dynamic(func() s.Attr {
			if !a.glassChrome() {
				return s.Background(s.Palette.Background)
			}
			return s.Background(s.Transparent)
		}),
	).Children(func() {
		ui.DynamicOn(a.localeSig.Get, func(_ string) {
			if !a.inShell {
				a.renderStandaloneHeader()
			}

			body := func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					ui.DynamicOn(func() viewContentKey {
						p := a.activeProjectReactive()
						if p == nil {
							return viewContentKey{locale: a.localeSig.Get()}
						}
						return viewContentKey{
							locale:    a.localeSig.Get(),
							projectID: p.ID,
							view:      p.activeViewValue(),
						}
					}, func(k viewContentKey) {
						p := a.projects[k.projectID]
						if p == nil {
							a.renderWelcomeView()
							return
						}
						a.installProjectNavShortcuts(p)
						a.installProjectActionShortcuts(p, k.view)
						ui.Watch(func() [9]float32 {
							return p.watchSplitRatios()
						}, func(cur, _ [9]float32) {
							a.persistSplitRatios(p, cur)
						})

						compact := func() bool {
							comp, _ := a.toolbarMetrics()
							return comp
						}
						inset := func() float32 {
							_, ins := a.toolbarMetrics()
							return ins
						}
						ui.Box().Key("workspace-stage").Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
							ui.Column().Key("project-"+p.ID).Style(
								s.Width(s.Fill),
								s.Height(s.Fill),
								s.Dynamic(func() s.Attr {
									pad := c.Theme().Space(1.5)
									return s.Padding(inset(), pad, pad, pad)
								}),
							).Children(func() {
								if k.view == ViewLog || k.view == ViewCompare {
									a.renderDivergentBanner(p)
								}
								ui.Column().Key("project-view-"+p.ID).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
									switch k.view {
									case ViewConflict:
										a.renderConflictView(p)
									case ViewWorkingCopy:
										a.renderWorkingCopyView(p)
									case ViewCompare:
										a.renderCompareView(p)
									case ViewOperations:
										a.renderOperationsView(p)
									case ViewFiles:
										a.renderWorkspaceFilesView(p)
									default:
										a.renderLogView(p)
									}
								})
							})
							ui.Show(func() bool {
								return a.glassControls() && !a.UsesWindowBackdrop()
							}, func() {
								ui.Box().Key("glass-scroll-edge").Style(
									s.Position(s.Absolute),
									s.Top(0),
									s.Left(0),
									s.Right(0),
									s.Height(inset),
								).PassThrough(true).Material(glass.ScrollEdge{})
							})
							a.renderToolbar(p, compact)
						})
					})
				})
			}

			ui.Show(a.consoleOpenSig, func() {
				ui.SplitVertical(a.consoleHeightSig, body, func() {
					a.renderConsoleDrawer()
				}).Second().Reset(180).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Key("root-console-split")
			}, func() {
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(body)
			})

			a.renderStatusBar()
		})
	})

	ui.DynamicOn(a.localeSig.Get, func(_ string) {
		a.renderDiffPopoutOverlay()
		a.renderDialogs()
		a.renderGitHubImportDialog()
		a.renderCommandPalette()
	})
}

func (a *App) installShortcuts() {
	a.installGlobalShortcuts()
	p := a.activeProject()
	if p == nil {
		return
	}
	a.installProjectNavShortcuts(p)
	a.installProjectActionShortcuts(p, p.ActiveView)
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

func (a *App) installGlobalShortcuts() {
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() {
		a.openSettingsDialog(SettingsTabAppearance)
	})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyA, func() {
		a.openCommandPalette()
	})
	ui.Shortcut(ui.Cmd, ui.KeyP, func() {
		a.openCommandPalette()
	})
}

func (a *App) installProjectNavShortcuts(p *ProjectUIState) {
	ui.Shortcut(ui.Alt, ui.Key1, func() { a.setActiveView(p, ViewLog) })
	ui.Shortcut(ui.Alt, ui.Key2, func() { a.setActiveView(p, ViewWorkingCopy) })
	ui.Shortcut(ui.Alt, ui.Key3, func() { a.setActiveView(p, ViewCompare) })
	ui.Shortcut(ui.Alt, ui.Key4, func() { a.setActiveView(p, ViewOperations) })
	ui.Shortcut(ui.Alt, ui.Key5, func() { a.setActiveView(p, ViewFiles) })
	ui.Shortcut(ui.Cmd, ui.KeyK, func() { a.setActiveView(p, ViewWorkingCopy) })
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		switch p.ActiveView {
		case ViewLog:
			if a.logSearchEl != nil {
				text := ""
				if p.LogSearchTextSig != nil {
					text = p.LogSearchTextSig.Peek()
				}
				a.logSearchEl.SetTextSelection(0, utf8.RuneCountInString(text))
				a.logSearchEl.Focus()
			}
		case ViewCompare:
			if a.compareFilterEl != nil {
				text := ""
				if p.CompareFileFilterSig != nil {
					text = p.CompareFileFilterSig.Peek()
				}
				a.compareFilterEl.SetTextSelection(0, utf8.RuneCountInString(text))
				a.compareFilterEl.Focus()
			}
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyS, func() {
		if p.ActiveView == ViewFiles && p.FileActivePath != "" && !p.FileEditorBusy {
			if doc := p.FileDocuments[p.FileActivePath]; doc != nil && !doc.Editor.ReadOnly && doc.Editor.Buffer.Modified() {
				a.saveWorkspaceFile(p, p.FileActivePath, func() {
					a.pushToast(uikit.ToastSuccess, a.tr.T("files.save"))
				})
			}
		}
	})
}

func (a *App) installProjectActionShortcuts(p *ProjectUIState, view ViewKind) {
	ui.Shortcut(shortcuts.mergeMods, ui.KeyM, func() {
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
	ui.Shortcut(ui.Cmd, ui.KeyD, func() {
		if fromRev, toRev, ok := p.selectedCompareRevisions(); ok {
			p.LogSelection.Clear()
			a.openCompare(p, fromRev.CommitID, toRev.CommitID)
		} else if p.CompareBaseCommitID != "" && p.SelectedCommitID != "" && p.CompareBaseCommitID != p.SelectedCommitID {
			a.openCompare(p, p.CompareBaseCommitID, p.SelectedCommitID)
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyT, func() {
		if !p.Loading {
			a.execFetch(p, "", true)
		}
	})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyK, func() {
		if !p.Loading {
			a.openPushDialog(p, "")
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyN, func() {
		if !p.Loading {
			a.execNew(p, p.SelectedCommitID)
		}
	})
	if view != ViewConflict {
		ui.Shortcut(ui.Cmd, ui.KeyZ, func() {
			if !p.Loading {
				a.execUndo(p)
			}
		})
		ui.Shortcut(ui.Cmd, ui.KeyY, func() {
			if !p.Loading {
				a.execRedo(p)
			}
		})
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() {
			if !p.Loading {
				a.execRedo(p)
			}
		})
	}
	ui.Shortcut(ui.Alt, ui.KeyUp, func() {
		if p.activePreviewTarget().selectedFile != "" {
			a.stepDiffHunk(p, -1)
		}
	})
	ui.Shortcut(ui.Alt, ui.KeyDown, func() {
		if p.activePreviewTarget().selectedFile != "" {
			a.stepDiffHunk(p, 1)
		}
	})
	ui.Shortcut(0, ui.KeyF5, func() {
		if !p.Loading {
			a.RefreshProject(p, true)
		}
	})
}

func (a *App) appendCommandLog(entry jj.CommandLogEntry) {
	if n := len(a.commandLogs); n > 0 && entry.ID <= a.commandLogs[n-1].ID {
		a.setCommandLogs(a.runner.Logs())
		return
	}
	logs := append(slices.Clone(a.commandLogs), entry)
	if len(logs) > jj.MaxLogHistory {
		copy(logs, logs[len(logs)-jj.MaxLogHistory:])
		clear(logs[jj.MaxLogHistory:])
		logs = logs[:jj.MaxLogHistory]
	}
	a.setCommandLogs(logs)
}

func (a *App) checkForUpdates() {
	if a.onCheckForUpdates == nil {
		a.pushToast(uikit.ToastInfo, a.tr.T("settings.update.unavailable_toast"))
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
	bumpSignal(&a.settingsDlg.revSig)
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
				bumpSignal(&a.settingsDlg.revSig)
				return
			}
			a.updateStatus.ActiveMirror = active
			a.updateStatus.ProbeResults = slices.Clone(results)
			bumpSignal(&a.settingsDlg.revSig)
		})
	})
}

func (a *App) cancelAllAI() {
	a.describeAIDraft.cancelActive()
	a.describeAIDraft.clearDraft()
	a.describeAIDraft.clearError()
	a.describeDlgInstID = 0
	a.describeDlgProjectID = ""
	a.describeDlgCommitID = ""
	a.describeDlgChangeID = ""
	a.describeDescVer = 0
	a.aiPreview.clear()
	a.aiSession.clear()
	clear(a.aiProfileSessions)
	for _, p := range a.projects {
		p.releaseWCAIDrafts()
	}
}

func (a *App) beginDescribeDialogInstance(projectID, commitID, changeID string) uint64 {
	a.describeAIDraft.cancelActive()
	a.describeAIDraft.clearDraft()
	a.describeAIDraft.clearError()
	if a.aiPreview.Open && a.aiPreview.TargetKind == aiTargetDescribeDialog {
		a.aiPreview.clear()
	}
	a.describeDlgSeq++
	a.describeDlgInstID = a.describeDlgSeq
	a.describeDlgProjectID = projectID
	a.describeDlgCommitID = commitID
	a.describeDlgChangeID = changeID
	a.describeDescVer = 0
	return a.describeDlgInstID
}

func (a *App) clearDescribeDialogAI() {
	a.describeAIDraft.cancelActive()
	a.describeAIDraft.clearDraft()
	a.describeAIDraft.clearError()
	if a.aiPreview.Open && a.aiPreview.TargetKind == aiTargetDescribeDialog {
		a.aiPreview.clear()
	}
	a.describeDlgInstID = 0
	a.describeDlgProjectID = ""
	a.describeDlgCommitID = ""
	a.describeDlgChangeID = ""
	a.describeDescVer = 0
}

func (a *App) markDescribeTextEdited() {
	a.describeDescVer++
}

func (a *App) setAISessionKey(protocol, rawURL, apiKey string) error {
	return a.aiSession.set(protocol, rawURL, apiKey)
}

func (a *App) clearAISessionKey() {
	a.aiSession.clear()
}

func (a *App) hasAISessionKeyFor(protocol, rawURL string) bool {
	_, err := a.aiSession.match(protocol, rawURL)
	return err == nil
}

func (a *App) onAIConfigChanged() {
	ver := a.currentAIConfigVersion()
	if a.aiSession.APIKey != "" {
		if _, err := a.aiSession.match(a.cfg.AI.Protocol, a.cfg.AI.BaseURL); err != nil {
			a.aiSession.clear()
		}
	}
	if a.describeAIDraft.isBusy() && a.describeAIDraft.ConfigVersion != ver {
		a.describeAIDraft.cancelActive()
	}
	for _, p := range a.projects {
		if p.WCAIDraft.isBusy() && p.WCAIDraft.ConfigVersion != ver {
			p.WCAIDraft.cancelActive()
		}
	}
	if a.aiPreview.Open && a.aiPreview.ConfigVersion != ver {
		a.aiPreview.markStale("config_changed")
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
		p.releaseWCAIDrafts()
		a.closeHistoryForProject(p)
	}
	if a.aiPreview.Open && a.aiPreview.ProjectID == id {
		a.aiPreview.clear()
	}
	if a.pullDlg.projectID == id {
		a.cancelGitHubPullDialog()
	}
	if a.partialDlg.projectID == id {
		a.partialDlg = partialDialog{}
	}
	delete(a.partialSelections, id)
	if a.confirmDlg.ProjectID == id {
		a.closeConfirmDialog()
	}
	if a.describeDlg.ProjectID == id || a.describeDlgProjectID == id {
		a.clearDescribeDialogAI()
		a.closeDescribeDialog()
	}
	if a.bookmarkDlg.ProjectID == id {
		a.closeBookmarkDialog()
	}
	if a.tagDlg.ProjectID == id {
		a.closeTagDialog()
	}
	if a.squashDlg.ProjectID == id {
		a.closeSquashDialog()
	}
	if a.splitDlg.ProjectID == id {
		a.closeSplitDialog()
	}
	if a.rebaseDlg.ProjectID == id {
		a.closeRebaseDialog()
	}
	if a.duplicateDlg.ProjectID == id {
		a.closeDuplicateDialog()
	}
	if a.pushDlg.ProjectID == id {
		a.closePushDialog()
	}
	if a.remotesDlg.ProjectID == id {
		a.closeRemotesDialog()
	}
	if a.revsetFavDlg.ProjectID == id {
		a.closeRevsetFavoriteDialog()
	}
	if a.mergeDlg.ProjectID == id {
		a.closeMergeDialog()
	}
	if a.dropDlg.ProjectID == id {
		a.closeDropActionDialog()
	}
	if a.guardDlg.ProjectID == id {
		a.closeMergeGuardDialog()
	}
	if a.wsCreateDlg.ProjectID == id {
		a.closeWorkspaceCreateDialog()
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
				a.pushToast(uikit.ToastError, a.tr.Tf("err.open_terminal_failed", err))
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
	if a.toastSeqSig != nil {
		a.toastSeqSig.Set(a.toastSeqSig.Peek() + 1)
	}
}

func (a *App) toolbarMetrics() (compact bool, inset float32) {
	c := ui.Current()
	width := c.Size().Get().Width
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
	p.setActiveViewValue(v)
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
	a.recordLayoutDelta(p.ID, func(d *layoutDelta) {
		d.hasActiveView = true
		d.activeView = viewName
	})
}

func (a *App) setDiffLayout(p *ProjectUIState, layout editor.DiffLayout) {
	if p == nil {
		return
	}
	p.DiffLayout = layout
	p.DiffState.Layout = layout
	p.bumpData()
	val := "split"
	if layout == editor.DiffUnified {
		val = "unified"
	}
	a.cfg.UpdateProject(p.ID, func(entry *config.ProjectEntry) {
		entry.DiffLayout = val
	})
	a.recordLayoutDelta(p.ID, func(d *layoutDelta) {
		d.hasDiffLayout = true
		d.diffLayout = val
	})
}

func (a *App) setTheme(id string) {
	a.cfg.ThemeID = id
	a.syncNativeTheme()
	a.syncWindowBackdrop()
	a.syncThemeConfig()
	a.commitGeneralPref(func(latest *config.Config) bool {
		if latest.ThemeID == id {
			return false
		}
		latest.ThemeID = id
		return true
	})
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
	if a.localeSig != nil {
		a.localeSig.Set(a.tr.Locale())
	}
	if a.onLocaleSync != nil {
		a.onLocaleSync(a.cfg.Locale)
	}
}

func (a *App) bumpStatus() {
	bumpSignal(&a.statusRevSig)
}

func (a *App) setError(msg string) {
	if p := a.activeProject(); p != nil {
		p.StatusErr = msg
		a.bumpStatus()
		return
	}
	a.globalErr = msg
	a.bumpStatus()
}

func (a *App) statusColor(st jj.FileStatus) s.Color {
	t := a.currentTheme()
	switch st {
	case jj.FileAdded:
		return t.Added
	case jj.FileDeleted:
		return t.Deleted
	case jj.FileRenamed, jj.FileCopied:
		return t.Renamed
	default:
		return t.Modified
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
