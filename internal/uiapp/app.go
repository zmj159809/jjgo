package uiapp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/oneo-me/onevra/source/components"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/review"
	"jjgo/internal/theme"
	"jjgo/internal/workspace"
)

const defaultOpLogLimit = 100

// Options configures a new App instance.
type Options struct {
	ConfigPath     string
	ReviewsDir     string
	Config         config.Config
	Translator     *i18n.Translator
	Runner         *jj.ExecRunner
	WatcherFactory workspace.WatcherFactory
	PostUI         func(func())
	OpenDirDialog  func() (string, error)
	OnLocaleSync   func(locale string)
}

// App owns the application state, multi-project workspace manager, and native MyGo + Onevra UI.
type App struct {
	cfgPath       string
	reviewsDir    string
	cfg           config.Config
	tr            *i18n.Translator
	theme         theme.AppTheme
	runner        *jj.ExecRunner
	wsMgr         *workspace.Manager
	postUI        func(func())
	openDirDialog func() (string, error)
	onLocaleSync  func(locale string)

	projects        map[string]*ProjectUIState
	projectOrder    []string
	activeProjectID string

	consoleSplitRatio  float32
	consoleHeight      float32
	consoleOpen        bool
	commandLogs        []jj.CommandLogEntry
	consoleList        ui.ListState
	consoleSelectedRow int
	selectedLogID      uint64

	globalLoading bool
	globalBusyMsg string
	globalErr     string
	globalToast   string

	bgWG sync.WaitGroup

	bmSwitchOpen   bool
	bmSwitchSearch string

	confirmDlg  ConfirmDialogState
	describeDlg DescribeDialogState
	colocateDlg ColocateDialogState
	bookmarkDlg BookmarkDialogState
	squashDlg   SquashDialogState
	splitDlg    SplitDialogState
	rebaseDlg   RebaseDialogState
	pushDlg     PushDialogState
	settingsDlg SettingsDialogState
	mergeDlg    MergeDialogState
	guardDlg    MergeGuardDialogState
}

// NewApp constructs an App with sensible layout defaults.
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
	if reviewsDir == "" {
		if opts.ConfigPath != "" {
			reviewsDir = filepath.Join(filepath.Dir(opts.ConfigPath), "reviews")
		} else if paths, err := config.ResolvePortablePaths(); err == nil {
			reviewsDir = paths.ReviewsDir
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

	a := &App{
		cfgPath:            opts.ConfigPath,
		reviewsDir:         reviewsDir,
		cfg:                cfg,
		tr:                 tr,
		theme:              theme.Resolve(cfg.ThemeID, true),
		runner:             runner,
		wsMgr:              workspace.NewManager(opts.WatcherFactory),
		postUI:             postUI,
		openDirDialog:      openDlg,
		onLocaleSync:       opts.OnLocaleSync,
		projects:           make(map[string]*ProjectUIState),
		consoleSelectedRow: -1,
		consoleSplitRatio:  55,
		consoleHeight:      180,
	}
	a.runner.SetOnCommand(func(_ jj.CommandLogEntry) {
		logs := a.runner.Logs()
		a.postUI(func() {
			a.commandLogs = logs
		})
	})
	return a
}

// Close releases all background repository watchers.
func (a *App) Close() {
	if a.wsMgr != nil {
		a.wsMgr.CloseAll()
	}
}

// SetPostUI installs the main-thread UI callback dispatcher (typically win.Update).
func (a *App) SetPostUI(fn func(func())) {
	if fn != nil {
		a.postUI = fn
	}
}

// WaitIdle blocks until all background goroutines spawned by App have finished.
func (a *App) WaitIdle() {
	a.bgWG.Wait()
}

func (a *App) goBG(fn func()) {
	a.bgWG.Add(1)
	go func() {
		defer a.bgWG.Done()
		fn()
	}()
}

// ResolveFrameTheme resolves the active theme against the current frame's system dark appearance.
func (a *App) ResolveFrameTheme(c *ui.Context) *ui.Theme {
	systemDark := c.Theme().Dark
	a.theme = theme.Resolve(a.cfg.ThemeID, systemDark)
	return &a.theme.UI
}

// View renders the complete application interface for standalone or Tester hosts.
func (a *App) View(c *ui.Context) {
	c.SetTheme(a.ResolveFrameTheme(c))
	components.WithDialogWindowDrag(c, 0, func() {
		a.ViewContent(c)
	})
}

// ViewContent renders project tabs, toolbar, active view, console, status bar, and dialogs.
func (a *App) ViewContent(c *ui.Context) {
	a.installShortcuts(c)

	ui.Column(c).Fill().Background(c.Theme().Background).Children(func() {
		if len(a.projectOrder) > 0 {
			a.renderProjectTabs(c)
		}
		a.renderToolbar(c)

		body := func() {
			ui.Column(c).Fill().Padding(c.Theme().Space(1.5)).Children(func() {
				p := a.activeProject()
				if p == nil {
					a.renderWelcomeView(c)
					return
				}
				ui.Column(c.Key("project-" + p.ID)).Fill().Children(func() {
					switch p.ActiveView {
					case ViewWorkingCopy:
						a.renderWorkingCopyView(c, p)
					case ViewCompare:
						a.renderCompareView(c, p)
					case ViewOperations:
						a.renderOperationsView(c, p)
					default:
						a.renderLogView(c, p)
					}
				})
			})
		}

		if a.consoleOpen {
			ui.SplitVertical(c.Key("root-console-split"), &a.consoleHeight, body, func() {
				a.renderConsoleDrawer(c)
			}).SplitSecond().SplitReset(180).Fill()
		} else {
			ui.Column(c).Fill().Children(body)
		}

		a.renderStatusBar(c)
	})

	a.renderDialogs(c)
}

func (a *App) installShortcuts(c *ui.Context) {
	p := a.activeProject()
	if p == nil {
		return
	}
	c.OnShortcut(ui.Alt, ui.Key1, func() { a.setActiveView(p, ViewLog) })
	c.OnShortcut(ui.Alt, ui.Key2, func() { a.setActiveView(p, ViewWorkingCopy) })
	c.OnShortcut(ui.Alt, ui.Key3, func() { a.setActiveView(p, ViewCompare) })
	c.OnShortcut(ui.Alt, ui.Key4, func() { a.setActiveView(p, ViewOperations) })
	c.OnShortcut(ui.Ctrl, ui.KeyK, func() { a.setActiveView(p, ViewWorkingCopy) })
	c.OnShortcut(ui.Ctrl, ui.KeyM, func() {
		if !p.Loading {
			a.openMergeDialog(p, "", "")
		}
	})
	c.OnShortcut(ui.Ctrl, ui.KeyD, func() {
		if a, b, ok := p.selectedCompareRevisions(); ok {
			p.LogSelection.Clear()
			a2, b2 := a.CommitID, b.CommitID
			_ = a2
			_ = b2
		}
		if fromRev, toRev, ok := p.selectedCompareRevisions(); ok {
			a.openCompare(p, fromRev.CommitID, toRev.CommitID)
		} else if p.CompareBaseCommitID != "" && p.SelectedCommitID != "" && p.CompareBaseCommitID != p.SelectedCommitID {
			a.openCompare(p, p.CompareBaseCommitID, p.SelectedCommitID)
		}
	})
	c.OnShortcut(ui.Ctrl, ui.KeyT, func() {
		if !p.Loading {
			a.execFetch(p, "", true)
		}
	})
	c.OnShortcut(ui.Ctrl|ui.Shift, ui.KeyK, func() {
		if !p.Loading {
			a.openPushDialog(p, "")
		}
	})
	c.OnShortcut(ui.Ctrl, ui.KeyN, func() {
		if !p.Loading {
			a.execNew(p, p.SelectedCommitID)
		}
	})
	c.OnShortcut(ui.Ctrl, ui.KeyZ, func() {
		if !p.Loading {
			a.execUndo(p)
		}
	})
	c.OnShortcut(ui.Ctrl, ui.KeyY, func() {
		if !p.Loading {
			a.execRedo(p)
		}
	})
	c.OnShortcut(ui.Ctrl|ui.Shift, ui.KeyZ, func() {
		if !p.Loading {
			a.execRedo(p)
		}
	})
	c.OnShortcut(0, ui.KeyF5, func() {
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

// ReopenLastProject restores previously opened projects (kept for compatibility).
func (a *App) ReopenLastProject() {
	a.ReopenLastProjects()
}

// ReopenLastProjects restores open project tabs from config and activates the last active tab.
func (a *App) ReopenLastProjects() {
	ids := slices.Clone(a.cfg.OpenProjectIDs)
	if len(ids) == 0 && a.cfg.ActiveProjectID != "" {
		ids = []string{a.cfg.ActiveProjectID}
	}
	targetActive := a.cfg.ActiveProjectID
	for _, id := range ids {
		entry, ok := a.cfg.FindProject(id)
		if !ok || entry.Path == "" {
			continue
		}
		if info, err := os.Stat(entry.Path); err != nil || !info.IsDir() {
			continue
		}
		a.OpenDirectory(entry.Path)
	}
	if targetActive != "" {
		a.switchProject(targetActive)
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

// OpenDirectory inspects dir and opens it as a JJ repo (in a new or existing tab) or prompts for Git colocate init.
func (a *App) OpenDirectory(dir string) {
	clean := filepath.Clean(dir)
	a.globalLoading = true
	a.globalBusyMsg = a.tr.T("status.loading")
	a.globalErr = ""
	a.globalToast = ""

	a.goBG(func() {
		kind, root, err := jj.DetectRepo(context.Background(), a.runner, clean)
		a.postUI(func() {
			a.globalLoading = false
			a.globalBusyMsg = ""
			if err != nil {
				a.setError(a.tr.Tf("err.open_dir", err))
				return
			}
			switch kind {
			case jj.RepoKindJJ:
				a.activateRepo(root)
			case jj.RepoKindGit:
				a.bmSwitchOpen = false
				a.colocateDlg = ColocateDialogState{
					Open: true,
					Dir:  root,
				}
			default:
				a.setError(a.tr.T("err.not_a_repo"))
			}
		})
	})
}

func (a *App) activateRepo(root string) {
	entry := a.cfg.UpsertProject(root, time.Now())
	a.saveConfigQuietly()

	proj, added := a.wsMgr.Open(entry, a.runner, func(projectID, newOpID string) {
		a.postUI(func() {
			if p := a.projects[projectID]; p != nil {
				a.refreshProjectAtOp(p, newOpID)
			}
		})
	})

	if existing, ok := a.projects[entry.ID]; ok && !added {
		a.activeProjectID = existing.ID
		a.wsMgr.SetActive(existing.ID)
		a.RefreshProject(existing, true)
		return
	}

	store, storeErr := review.LoadStore(a.reviewsDir, root)
	if storeErr != nil {
		// Keep review features available with an in-memory store, but surface the failure
		// instead of silently disabling the review panel and merge guard.
		store = review.EmptyStore(root)
	}

	diffLayout := editor.DiffSplit
	if entry.DiffLayout == "unified" {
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
	}

	p := newProjectUIState(proj, store, diffLayout, activeView, entry.RevsetPreset)
	if storeErr != nil {
		p.ReviewStoreErr = storeErr.Error()
	}
	if store != nil {
		store.SetOnChange(func(recs []review.Record) {
			if !a.cfg.ReviewGitRefEnabled || p.GitRefBackend == nil || len(recs) == 0 {
				return
			}
			backend := p.GitRefBackend
			a.goBG(func() {
				if err := backend.UpsertRecords(context.Background(), recs); err != nil {
					a.postUI(func() {
						p.StatusErr = err.Error()
					})
				}
			})
		})
	}
	if !slices.Contains(a.projectOrder, p.ID) {
		a.projectOrder = append(a.projectOrder, p.ID)
	}
	a.projects[p.ID] = p
	a.activeProjectID = p.ID
	a.initGitRefBackend(p)
	a.RefreshProject(p, true)
}

func (a *App) initGitRefBackend(p *ProjectUIState) {
	if p == nil || p.Project == nil || p.Project.Client == nil {
		return
	}
	client := p.Project.Client
	timeout := time.Duration(a.cfg.RemoteTimeoutSec) * time.Second
	a.goBG(func() {
		gitDir, err := client.GitRoot(context.Background())
		if err != nil || gitDir == "" {
			return
		}
		backend := review.NewGitRefBackend(gitDir, timeout)
		var loaded []review.Record
		if a.cfg.ReviewGitRefEnabled {
			loaded, _ = backend.LoadAll(context.Background())
		}
		a.postUI(func() {
			p.GitRefBackend = backend
			if len(loaded) > 0 && p.ReviewStore != nil {
				_, _ = p.ReviewStore.MergeRecords(loaded)
				p.invalidateReviewCheckboxes()
			}
		})
	})
}

func (a *App) loadLocalGitRefReviews(p *ProjectUIState) {
	if p == nil || !a.cfg.ReviewGitRefEnabled || p.ReviewStore == nil {
		return
	}
	if p.GitRefBackend == nil {
		a.initGitRefBackend(p)
		return
	}
	backend := p.GitRefBackend
	a.goBG(func() {
		recs, err := backend.LoadAll(context.Background())
		if err != nil || len(recs) == 0 {
			return
		}
		a.postUI(func() {
			_, _ = p.ReviewStore.MergeRecords(recs)
			p.invalidateReviewCheckboxes()
		})
	})
}

func (a *App) execSyncReviews(p *ProjectUIState) {
	if p == nil || p.GitRefBackend == nil || p.Loading {
		return
	}
	remote := "origin"
	if len(p.Remotes) > 0 && strings.TrimSpace(p.Remotes[0].Name) != "" {
		remote = p.Remotes[0].Name
	}
	p.Loading = true
	p.BusyMsg = a.tr.T("status.loading")
	p.StatusErr = ""
	p.ToastMsg = ""
	backend := p.GitRefBackend

	a.goBG(func() {
		recs, err := backend.SyncRemote(context.Background(), remote)
		merged := err == nil && p.ReviewStore != nil && len(recs) > 0
		if merged {
			_, err = p.ReviewStore.MergeRecords(recs)
		}
		a.postUI(func() {
			p.Loading = false
			p.BusyMsg = ""
			if err != nil {
				p.StatusErr = a.tr.Tf("err.review_sync_failed", err)
				return
			}
			if merged {
				p.invalidateReviewCheckboxes()
			}
			p.ToastMsg = a.tr.T("toast.review_synced")
		})
	})
}

func (a *App) switchProject(id string) {
	if _, ok := a.projects[id]; !ok {
		return
	}
	a.activeProjectID = id
	a.wsMgr.SetActive(id)
	a.bmSwitchOpen = false
	a.cfg.ActiveProjectID = id
	a.saveConfigQuietly()
}

func (a *App) closeProject(id string) {
	if _, ok := a.projects[id]; !ok {
		return
	}
	nextID := a.wsMgr.Close(id)
	delete(a.projects, id)
	if idx := slices.Index(a.projectOrder, id); idx >= 0 {
		a.projectOrder = append(a.projectOrder[:idx], a.projectOrder[idx+1:]...)
	}
	a.activeProjectID = nextID
	a.bmSwitchOpen = false
	a.cfg.RemoveOpenProject(id)
	a.saveConfigQuietly()
}

// Refresh refreshes the active project (kept for convenience).
func (a *App) Refresh(snapshot bool) {
	if p := a.activeProject(); p != nil {
		a.RefreshProject(p, snapshot)
	}
}

// RefreshProject fetches an atomic --at-op snapshot for p and updates its state.
func (a *App) RefreshProject(p *ProjectUIState, snapshot bool) {
	if p == nil || p.Project == nil {
		return
	}
	p.RefreshGen++
	gen := p.RefreshGen
	revset := p.RevsetQuery
	limit := a.cfg.LogLimit

	p.Loading = true
	p.BusyMsg = a.tr.T("status.loading")
	p.StatusErr = ""

	a.goBG(func() {
		snap, err := p.Project.FetchSnapshot(context.Background(), revset, limit, defaultOpLogLimit, snapshot)
		a.postUI(func() {
			if gen != p.RefreshGen {
				return
			}
			p.Loading = false
			p.BusyMsg = ""
			if err != nil {
				p.StatusErr = err.Error()
				return
			}
			p.applySnapshot(snap, a)
		})
	})
}

func (a *App) refreshProjectAtOp(p *ProjectUIState, opID string) {
	if p == nil || p.Project == nil || opID == "" {
		return
	}
	p.RefreshGen++
	gen := p.RefreshGen
	revset := p.RevsetQuery
	limit := a.cfg.LogLimit

	p.StatusErr = ""

	a.goBG(func() {
		snap, err := p.Project.FetchSnapshotAtOp(context.Background(), opID, revset, limit, defaultOpLogLimit)
		a.postUI(func() {
			if gen != p.RefreshGen {
				return
			}
			if err != nil {
				p.StatusErr = err.Error()
				return
			}
			p.applySnapshot(snap, a)
		})
	})
}

func (a *App) onSelectLogRevision(p *ProjectUIState, row int, rev jj.Revision) {
	p.SelectedRow = row
	p.SelectedCommitID = rev.CommitID
	p.SelectedChangeID = rev.ChangeID
	p.SelectedFile = ""
	p.DiffResult = nil
	p.DiffErr = ""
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

	a.goBG(func() {
		files, err := client.RevisionFiles(context.Background(), opID, commitID)
		a.postUI(func() {
			if gen != p.RefreshGen || p.SelectedCommitID != commitID {
				return
			}
			if err != nil {
				p.StatusErr = err.Error()
				return
			}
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
				p.DiffResult = nil
				p.Preview.resetContent()
			}
		})
	})
}

func (a *App) ensureWorkingCopyDiffSelected(p *ProjectUIState, wcCommitID string) {
	if len(p.WCFiles) == 0 {
		p.WCSelectedFile = ""
		p.WCFileSelectedRow = -1
		p.DiffResult = nil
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
	a.loadRevisionPreview(p, wcCommitID, target, false)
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
	beforeRev := p.parentCommitOf(commitID)
	if p.Preview.Mode != PreviewDiff {
		a.loadPreviewContent(p, beforeRev, commitID, filePath, force)
	} else {
		p.Preview.BeforeRev = beforeRev
		p.Preview.AfterRev = commitID
		p.Preview.FilePath = filePath
	}
}

func (a *App) loadSingleFileDiff(p *ProjectUIState, commitID, filePath string, force bool) {
	if p == nil || p.Project == nil || p.OpID == "" || commitID == "" || filePath == "" {
		return
	}
	p.DiffGen++
	gen := p.DiffGen
	p.DiffLoading = true
	p.DiffErr = ""

	maxBytes := a.cfg.MaxPreviewBytes
	if force {
		maxBytes = 0
	}
	client := p.Project.Client
	opID := p.OpID

	a.goBG(func() {
		res, err := client.DiffSingleFileGit(context.Background(), opID, commitID, filePath, maxBytes)
		var parsed []editor.FilePatch
		var parseErr error
		if err == nil && !res.Binary && !res.Truncated && res.Patch != "" {
			parsed, parseErr = editor.ParsePatch(res.Patch)
		}
		a.postUI(func() {
			if gen != p.DiffGen {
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
			if len(parsed) > 0 {
				p.DiffState.SetPatch(parsed[0])
			}
		})
	})
}

func (a *App) loadRangeSingleFileDiff(p *ProjectUIState, fromRev, toRev, filePath string, force bool) {
	if p == nil || p.Project == nil || p.OpID == "" || fromRev == "" || toRev == "" || filePath == "" {
		return
	}
	p.DiffGen++
	gen := p.DiffGen
	p.DiffLoading = true
	p.DiffErr = ""

	maxBytes := a.cfg.MaxPreviewBytes
	if force {
		maxBytes = 0
	}
	client := p.Project.Client
	opID := p.OpID

	a.goBG(func() {
		res, err := client.DiffRangeSingleFileGit(context.Background(), opID, fromRev, toRev, filePath, maxBytes)
		var parsed []editor.FilePatch
		var parseErr error
		if err == nil && !res.Binary && !res.Truncated && res.Patch != "" {
			parsed, parseErr = editor.ParsePatch(res.Patch)
		}
		a.postUI(func() {
			if gen != p.DiffGen {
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
			if len(parsed) > 0 {
				p.DiffState.SetPatch(parsed[0])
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

	a.goBG(func() {
		out, err := client.OpShow(context.Background(), opID, targetOpID)
		a.postUI(func() {
			if gen != p.OpShowGen || p.SelectedOpID != targetOpID {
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
	if p == nil || p.Project == nil || p.Loading {
		return
	}
	p.Loading = true
	p.BusyMsg = a.tr.T("status.loading")
	p.StatusErr = ""
	p.ToastMsg = ""
	client := p.Project.Client

	a.goBG(func() {
		err := fn(context.Background(), client)
		a.postUI(func() {
			p.Loading = false
			p.BusyMsg = ""
			if err != nil {
				p.StatusErr = a.localizeRemoteError(err)
				return
			}
			if toastKey != "" {
				p.ToastMsg = a.tr.T(toastKey)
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
	p.WCDescDirty = false
	a.runWriteOp(p, "toast.described", func(ctx context.Context, client *jj.Client) error {
		return client.Describe(ctx, commitID, msg)
	})
}

func (a *App) execCommit(p *ProjectUIState, msg string) {
	p.WCDescDirty = false
	a.runWriteOp(p, "toast.committed", func(ctx context.Context, client *jj.Client) error {
		return client.Commit(ctx, msg)
	})
}

func (a *App) execNew(p *ProjectUIState, target string) {
	p.WCDescDirty = false
	a.runWriteOp(p, "toast.new_created", func(ctx context.Context, client *jj.Client) error {
		if target == "" {
			return client.New(ctx)
		}
		return client.New(ctx, target)
	})
}

func (a *App) execMerge(p *ProjectUIState, targetRev, sourceRev, description string) {
	p.WCDescDirty = false
	a.runWriteOp(p, "toast.merged", func(ctx context.Context, client *jj.Client) error {
		return client.Merge(ctx, targetRev, sourceRev, description)
	})
}

func (a *App) execEdit(p *ProjectUIState, commitID string) {
	if commitID == "" {
		return
	}
	p.WCDescDirty = false
	a.runWriteOp(p, "toast.edited", func(ctx context.Context, client *jj.Client) error {
		return client.Edit(ctx, commitID)
	})
}

func (a *App) execUndo(p *ProjectUIState) {
	p.WCDescDirty = false
	a.runWriteOp(p, "toast.undone", func(ctx context.Context, client *jj.Client) error {
		return client.Undo(ctx)
	})
}

func (a *App) execRedo(p *ProjectUIState) {
	p.WCDescDirty = false
	a.runWriteOp(p, "toast.redone", func(ctx context.Context, client *jj.Client) error {
		return client.Redo(ctx)
	})
}

func (a *App) execFetch(p *ProjectUIState, remote string, allRemotes bool) {
	a.runWriteOp(p, "toast.fetched", func(ctx context.Context, client *jj.Client) error {
		_, err := client.GitFetch(ctx, remote, allRemotes)
		return err
	})
}

func (a *App) execPush(p *ProjectUIState, opts jj.GitPushOptions, syncReviews bool) {
	opts.DryRun = false
	a.runWriteOp(p, "toast.pushed", func(ctx context.Context, client *jj.Client) error {
		if _, err := client.GitPush(ctx, opts); err != nil {
			return err
		}
		if syncReviews && p.GitRefBackend != nil {
			if err := p.GitRefBackend.PushRemote(ctx, opts.Remote); err != nil {
				return err
			}
		}
		return nil
	})
}

func (a *App) execSquash(p *ProjectUIState, opts jj.SquashOptions) {
	p.WCDescDirty = false
	a.runWriteOp(p, "toast.squashed", func(ctx context.Context, client *jj.Client) error {
		return client.Squash(ctx, opts)
	})
}

func (a *App) execSplit(p *ProjectUIState, opts jj.SplitOptions) {
	p.WCDescDirty = false
	a.runWriteOp(p, "toast.split", func(ctx context.Context, client *jj.Client) error {
		return client.Split(ctx, opts)
	})
}

func (a *App) execRebase(p *ProjectUIState, opts jj.RebaseOptions) {
	p.WCDescDirty = false
	a.runWriteOp(p, "toast.rebased", func(ctx context.Context, client *jj.Client) error {
		return client.Rebase(ctx, opts)
	})
}

func (a *App) execDuplicate(p *ProjectUIState, commitID string) {
	if commitID == "" {
		return
	}
	a.runWriteOp(p, "toast.duplicated", func(ctx context.Context, client *jj.Client) error {
		return client.Duplicate(ctx, commitID, "", "")
	})
}

func (a *App) execAbsorb(p *ProjectUIState, fromCommitID string, paths ...string) {
	if fromCommitID == "" {
		return
	}
	p.WCDescDirty = false
	a.runWriteOp(p, "toast.absorbed", func(ctx context.Context, client *jj.Client) error {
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
		p.ReviewFilter = "all"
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
		p.RevsetQuery = revsetFallback
		p.SelectedCommitID = commitID
		a.RefreshProject(p, false)
	}
}

func (a *App) openDescribeDialog(p *ProjectUIState, rev jj.Revision) {
	a.bmSwitchOpen = false
	a.describeDlg = DescribeDialogState{
		Open:      true,
		ProjectID: p.ID,
		CommitID:  rev.CommitID,
		ChangeID:  rev.DisplayChangeID(),
		Message:   strings.TrimRight(rev.Description, "\r\n"),
	}
}

func (a *App) promptAbandon(p *ProjectUIState, rev jj.Revision) {
	a.bmSwitchOpen = false
	summary := rev.Summary()
	if summary == "" {
		summary = a.tr.T("log.no_description")
	}
	target := fmt.Sprintf("%s (%s) — %s", rev.DisplayChangeID(), rev.ShortCommitID(), summary)
	a.confirmDlg = ConfirmDialogState{
		Open:           true,
		Title:          a.tr.T("dialog.danger.abandon_title"),
		Message:        a.tr.T("dialog.danger.abandon_msg"),
		Affected:       []string{target},
		CommandPreview: jj.FormatCommandPreview(jj.AbandonArgs(rev.CommitID)...),
		OnConfirm: func() {
			p.WCDescDirty = false
			a.runWriteOp(p, "toast.abandoned", func(ctx context.Context, client *jj.Client) error {
				return client.Abandon(ctx, rev.CommitID)
			})
		},
	}
}

func (a *App) promptRestore(p *ProjectUIState, rev jj.Revision, filePath string) {
	a.bmSwitchOpen = false
	title := a.tr.T("dialog.danger.restore_all_title")
	msg := a.tr.T("dialog.danger.restore_all_msg")
	affected := []string{fmt.Sprintf("%s (%s)", rev.DisplayChangeID(), rev.ShortCommitID())}
	var paths []string
	if filePath != "" {
		title = a.tr.T("dialog.danger.restore_file_title")
		msg = a.tr.T("dialog.danger.restore_file_msg")
		affected = []string{filePath}
		paths = []string{filePath}
	}
	a.confirmDlg = ConfirmDialogState{
		Open:           true,
		Title:          title,
		Message:        msg,
		Affected:       affected,
		CommandPreview: jj.FormatCommandPreview(jj.RestoreArgs(rev.CommitID, paths...)...),
		OnConfirm: func() {
			a.runWriteOp(p, "toast.restored", func(ctx context.Context, client *jj.Client) error {
				return client.Restore(ctx, rev.CommitID, paths...)
			})
		},
	}
}

func (a *App) promptBookmarkDelete(p *ProjectUIState, bm jj.Bookmark) {
	a.bmSwitchOpen = false
	a.confirmDlg = ConfirmDialogState{
		Open:           true,
		Title:          a.tr.T("dialog.danger.bookmark_delete_title"),
		Message:        a.tr.T("dialog.danger.bookmark_delete_msg"),
		Affected:       []string{bm.FullName()},
		CommandPreview: jj.FormatCommandPreview(jj.BookmarkDeleteArgs(bm.Name)...),
		OnConfirm: func() {
			a.runWriteOp(p, "toast.bookmark_deleted", func(ctx context.Context, client *jj.Client) error {
				return client.BookmarkDelete(ctx, bm.Name)
			})
		},
	}
}

func (a *App) promptBookmarkForget(p *ProjectUIState, bm jj.Bookmark) {
	a.bmSwitchOpen = false
	a.confirmDlg = ConfirmDialogState{
		Open:           true,
		Title:          a.tr.T("dialog.danger.bookmark_forget_title"),
		Message:        a.tr.T("dialog.danger.bookmark_forget_msg"),
		Affected:       []string{bm.FullName()},
		CommandPreview: jj.FormatCommandPreview(jj.BookmarkForgetArgs(bm.Name, false)...),
		OnConfirm: func() {
			a.runWriteOp(p, "toast.bookmark_forgotten", func(ctx context.Context, client *jj.Client) error {
				return client.BookmarkForget(ctx, bm.Name, false)
			})
		},
	}
}

func (a *App) promptOpRestore(p *ProjectUIState, op jj.Operation) {
	a.bmSwitchOpen = false
	a.confirmDlg = ConfirmDialogState{
		Open:           true,
		Title:          a.tr.T("dialog.danger.op_restore_title"),
		Message:        a.tr.T("dialog.danger.op_restore_msg"),
		Affected:       []string{fmt.Sprintf("%s — %s", op.ShortID(), op.Description)},
		CommandPreview: jj.FormatCommandPreview(jj.OpRestoreArgs(op.ID)...),
		OnConfirm: func() {
			p.WCDescDirty = false
			a.runWriteOp(p, "toast.op_restored", func(ctx context.Context, client *jj.Client) error {
				return client.OpRestore(ctx, op.ID)
			})
		},
	}
}

func (a *App) setActiveView(p *ProjectUIState, v ViewKind) {
	if p == nil {
		return
	}
	p.ActiveView = v
	switch v {
	case ViewWorkingCopy:
		if p.WorkingCopy != nil {
			a.ensureWorkingCopyDiffSelected(p, p.WorkingCopy.CommitID)
		}
	case ViewLog:
		if p.SelectedCommitID != "" && p.SelectedFile != "" {
			a.loadRevisionPreview(p, p.SelectedCommitID, p.SelectedFile, false)
		}
	case ViewCompare:
		if p.CompareFromRev == "" && p.CompareToRev == "" {
			if p.SelectedCommitID != "" {
				fromRev := p.parentCommitOf(p.SelectedCommitID)
				if fromRev != "" {
					a.openCompare(p, fromRev, p.SelectedCommitID)
				}
			} else if p.WorkingCopy != nil {
				if fromRev := p.parentCommitOf(p.WorkingCopy.CommitID); fromRev != "" {
					a.openCompare(p, fromRev, p.WorkingCopy.CommitID)
				}
			}
		} else if p.CompareSelectedFile != "" {
			a.loadRangeSingleFileDiff(p, p.CompareFromRev, p.CompareToRev, p.CompareSelectedFile, false)
			if p.Preview.Mode != PreviewDiff {
				a.loadPreviewContent(p, p.CompareFromRev, p.CompareToRev, p.CompareSelectedFile, false)
			}
		}
	case ViewOperations:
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
	}
	a.cfg.UpdateProject(p.ID, func(entry *config.ProjectEntry) {
		entry.ActiveView = viewName
	})
	a.saveConfigQuietly()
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
	a.saveConfigQuietly()
}

func (a *App) setTheme(id string) {
	a.cfg.ThemeID = id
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
	a.tr.SetLocale(locale)
	a.cfg.Locale = a.tr.Locale()
	if a.onLocaleSync != nil {
		a.onLocaleSync(a.cfg.Locale)
	}
	a.saveConfigQuietly()
}

func (a *App) saveConfigQuietly() {
	if a.cfgPath == "" {
		return
	}
	_ = config.Save(a.cfgPath, a.cfg)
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
