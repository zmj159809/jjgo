package uiapp

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/jj"
	"jjgo/internal/review"
	"jjgo/internal/uiapp/query"
	"jjgo/internal/uikit/command"
	"jjgo/internal/workspace"
)

// ViewKind 标识当前活动的主工作区视图。
type ViewKind uint8

const (
	ViewLog ViewKind = iota
	ViewWorkingCopy
	ViewCompare
	ViewOperations
	ViewFiles
	ViewConflict
)

type openRepoIssueKind uint8

const (
	openRepoIssueNone openRepoIssueKind = iota
	openRepoIssueError
	openRepoIssueStaleWorkspace
)

type openRepoIssue struct {
	Kind    openRepoIssueKind
	Message string
	Open    bool
}

// ProjectUIState 保存按仓库隔离的 UI、选中项、diff、预览、审核与布局状态。
// TODO(refactor): 随各视图修改，逐步将视图作用域字段（Log、Working Copy、Compare、Operations、Files）
// 拆分为对齐 ConflictUI、DoctorUI、OpsPagination、DiffAnnotations 与 Preview 的独立子结构体，
// 若涉及包边界变更，同步更新 ARCHITECTURE.md。
type ProjectUIState struct {
	ConflictUI                    conflictUIState
	Divergent                     []jj.Revision
	DivergentIndex, DivergentPeer int
	DoctorUI                      doctorUIState
	ID                            string
	Name                          string
	Path                          string
	Project                       *workspace.Project
	OpenIssue                     openRepoIssue
	OpenIssueSig                  *ui.Signal[openRepoIssue]
	OpenIssueOpenSig              *ui.Signal[bool]
	OpenErrorDialogOnFailure      bool

	ReviewStore    *review.Store
	ReviewStoreErr string
	GitRefBackend  *review.GitRefBackend
	ReviewBusy     bool

	OpID             string
	Revisions        []jj.Revision
	GraphRows        []jj.GraphRow
	LogLimitOverride int  // 0 = config default, >0 = expanded limit, <0 = load all
	LogHasMore       bool // true when last log query had additional revisions beyond limit
	WorkingCopy      *jj.Revision
	Bookmarks        []jj.Bookmark
	Tags             []jj.Tag
	Remotes          []jj.Remote
	Operations       []jj.Operation
	Workspaces       []jj.Workspace

	ActiveView                                   ViewKind
	ActiveViewSig                                *ui.Signal[ViewKind]
	RevsetQuery                                  string // applied JJ expression; never the unsubmitted draft
	LogSearchText                                string
	LogSearchRegex, LogSearchCase, LogSearchDiff bool
	RevsetPreset                                 string
	ReviewFilter                                 string // "", "others", "unreviewed", "pending", "confirmed"
	reviewGraph                                  reviewGraphCache
	reviewCount                                  reviewCountCache
	TrackedGraphBookmarks                        map[string]string // bookmark full name → exact JJ revset term
	CollapsedBookmarkFolders                     map[string]bool

	DataRevSig              *ui.Signal[uint64]
	logTableEl              *ui.TableElement[jj.Revision, string]
	LogSelection            *ui.Set[string]
	SelectedCommitIDSig     *ui.Signal[string]
	LogSearchTextSig        *ui.Signal[string]
	LogSearchRegexSig       *ui.Signal[bool]
	LogSearchCaseSig        *ui.Signal[bool]
	LogSearchDiffSig        *ui.Signal[bool]
	logDropHover            string
	logDropHoverSig         *ui.Signal[string]
	SelectedRow             int
	SelectedCommitID        string
	SelectedChangeID        string
	DescExpandedCommitID    string
	DescExpandedCommitIDSig *ui.Signal[string]
	ReviewFilterSig         *ui.Signal[string]

	CompareBaseCommitID    string
	CompareBaseCommitIDSig *ui.Signal[string]
	CompareBaseLabel       string

	ReviewNoteText     string
	ReviewNoteChangeID string
	ReviewNoteDirty    bool
	reviewNoteTextSig  *ui.Signal[string]
	reviewNoteDirtySig *ui.Signal[bool]
	reviewCheckPtrs    map[string]*bool

	Files               []jj.ChangedFile
	FileTreeOpen        *ui.Set[string]
	FileTreeData        fileTreeData
	FileSelectedRow     int
	SelectedFile        string
	SelectedFileSig     *ui.Signal[string]
	FilesLoadedOpID     string
	FilesLoadedCommitID string
	FingerprintCache    map[string]string

	WCFiles           []jj.ChangedFile
	WCFileTreeOpen    *ui.Set[string]
	WCFileTreeData    fileTreeData
	WCFileSelectedRow int
	WCSelectedFile    string
	WCSelectedFileSig *ui.Signal[string]
	WCDescText          string
	WCDescTextSig       *ui.Signal[string]
	WCDescDirty         bool
	WCDescTextVersion   uint64
	wcCheckPtrs         map[string]*bool
	WCSelectionMode     WCSelectionMode
	WCSelectionVersion  uint64
	wcPartialUnverified map[string]bool
	WCAIDraft           aiDraftState
	WCAIDraftsByCommit  map[string]*aiStoredDraft
	wcAICurrentCommitID string
	wcAICurrentChangeID string

	BrowserTreeOpen        *ui.Set[string]
	BrowserTreeData        fileTreeData
	BrowserSelectedRow     int
	BrowserSelectedPathSig *ui.Signal[string]
	FileTreeLoading        bool
	FileTreeFolderLoading  bool
	FileTreeErr            string
	FileTreeGen            uint64
	FileActions            workspaceFileActions
	FileSplitRatio         float32
	FileDocuments          map[string]*workspaceFileDocument
	FileTabs               []string
	FileActivePath         string
	FileEditorErr          string
	FileEditorBusy         bool
	FileEditorGen          uint64
	FilePromptOpen         bool
	FilePromptOpenSig      *ui.Signal[bool]
	FilePromptTarget       string
	FilePendingPath        string
	FileCloseAfterPrompt   bool

	CompareFromInput       string
	CompareFromInputSig    *ui.Signal[string]
	CompareToInput         string
	CompareToInputSig      *ui.Signal[string]
	CompareFromRev         string
	CompareToRev           string
	CompareFromMeta        *jj.Revision
	CompareToMeta          *jj.Revision
	CompareAllRevs         []jj.Revision
	CompareAllRevsOpID     string
	CompareAllRevsLoading  bool
	CompareAllRevsErr      string
	CompareAllRevsGen      uint64
	CompareFromPickerOpen  bool
	CompareFromPickerSig   *ui.Signal[bool]
	CompareToPickerOpen    bool
	CompareToPickerSig     *ui.Signal[bool]
	CompareFromPickerState *command.State
	CompareToPickerState   *command.State
	CompareFiles           []jj.ChangedFile
	CompareFileTreeOpen    *ui.Set[string]
	CompareFileTreeData    fileTreeData
	CompareFileFilter      string
	CompareFileFilterSig   *ui.Signal[string]
	CompareFileStatus      string
	CompareFileStatusSig   *ui.Signal[string]
	CompareFilteredTree    fileTreeData
	compareFilterKey       compareFilterCacheKey
	CompareFileSelectedRow int
	CompareSelectedFile    string
	CompareSelectedFileSig *ui.Signal[string]
	CompareSplitRatio      float32
	CompareLoading         bool
	CompareErr             string
	CompareGen             uint64
	comparePickerKey       comparePickerCacheKey
	comparePickerItems     []command.Item
	comparePickerLookup    map[string]string

	opTableEl        *ui.TableElement[jj.Operation, string]
	OpSelectedRow    int
	SelectedOpID     string
	SelectedOpIDSig  *ui.Signal[string]
	OpShowText       string
	OpShowLoading    bool
	OpShowErr        string
	OpsShowSnapshots bool
	OpsPagination    query.OpsPaginationState
	opsPageCache     opsPageViewCache
	OpsAbandonBackup *opsAbandonBackup
	opsForceReplace  bool

	DiffAnnotations      diffAnnotationState
	DiffState            editor.DiffState
	SplitDiff            splitDiffState
	DiffLayout           editor.DiffLayout
	DiffIgnoreWhitespace bool
	DiffResult           *jj.DiffResult
	diffLoadedKey        diffLoadKey
	DiffLoading          bool
	DiffErr              string
	Preview              PreviewState

	RefsSplitRatio     float32
	LogSplitRatio      float32
	DetailSplitRatio   float32
	WCSplitRatio       float32
	OpsSplitRatio      float32
	ConflictSplitRatio float32
	SplitSignals       splitRatioSignals
	savedSplitRatios   [9]float32

	RefsSearch            string
	RefsSearchSig         *ui.Signal[string]
	RefsRevSig            *ui.Signal[uint64]
	refsCache             refsSidebarCache
	WorkspacesExpanded    bool
	WorkspacesExpandedSig *ui.Signal[bool]
	LocalExpanded         bool
	LocalExpandedSig      *ui.Signal[bool]
	RemotesExpanded       bool
	RemotesExpandedSig    *ui.Signal[bool]
	TagsExpanded          bool
	TagsExpandedSig       *ui.Signal[bool]

	Loading     bool
	LoadingSig  *ui.Signal[bool]
	writing     bool
	refreshing  bool
	guardOps    int
	chunkRevert chunkRevertQueue
	BusyMsg     string
	StatusErr   string
	ToastMsg    string
	RefreshGen  uint64
	DiffGen     uint64
	OpShowGen   uint64
	ctx         context.Context
	cancel      context.CancelFunc
}

type comparePickerCacheKey struct {
	opID     string
	revs     int
	allRevs  int
	bms      int
	tags     int
	hideGit  bool
	locale   string
	wcCommit string
}

func (p *ProjectUIState) bgContext() context.Context {
	if p != nil && p.ctx != nil {
		return p.ctx
	}
	return context.Background()
}

func (p *ProjectUIState) cancelJobs() {
	if p == nil {
		return
	}
	p.WCAIDraft.cancelActive()
	if p.cancel != nil {
		p.cancel()
	}
}

func (p *ProjectUIState) markWCDescEdited() {
	if p == nil {
		return
	}
	p.WCDescDirty = true
	p.WCDescTextVersion++
}

func (p *ProjectUIState) setWCDescText(text string, dirty bool) {
	if p == nil {
		return
	}
	p.WCDescText = text
	if p.WCDescTextSig != nil {
		p.WCDescTextSig.Set(text)
	}
	p.WCDescDirty = dirty
	p.WCDescTextVersion++
}

func (p *ProjectUIState) currentWCDescText() string {
	if p == nil {
		return ""
	}
	if p.WCDescTextSig != nil {
		return p.WCDescTextSig.Peek()
	}
	return p.WCDescText
}

func (p *ProjectUIState) matchesWCDescFrozen(commitID, text string, version uint64) bool {
	if p == nil || commitID == "" {
		return false
	}
	curCommit := ""
	if p.WorkingCopy != nil {
		curCommit = p.WorkingCopy.CommitID
	}
	return curCommit == commitID && p.WCDescTextVersion == version && p.currentWCDescText() == text
}

func (p *ProjectUIState) parkWCAIDraft(commitID string) {
	if p == nil || commitID == "" || p.WCAIDraft.Draft == nil {
		return
	}
	if p.WCAIDraftsByCommit == nil {
		p.WCAIDraftsByCommit = make(map[string]*aiStoredDraft)
	}
	cp := *p.WCAIDraft.Draft
	p.WCAIDraftsByCommit[commitID] = &cp
}

func (p *ProjectUIState) releaseWCAIDrafts() {
	if p == nil {
		return
	}
	p.WCAIDraft.cancelActive()
	p.WCAIDraft.clearDraft()
	p.WCAIDraft.clearError()
	p.WCAIDraftsByCommit = nil
	p.wcAICurrentCommitID = ""
	p.wcAICurrentChangeID = ""
}

func (p *ProjectUIState) pauseWCAIForWrite() {
	if p == nil {
		return
	}
	if p.WCAIDraft.isBusy() {
		p.WCAIDraft.cancelActive()
		p.WCAIDraft.PausedBusy = true
	}
}

func (p *ProjectUIState) syncWCAIDraftAfterSnapshot(a *App, prevCommitID, prevChangeID, newOpID string) {
	if p == nil {
		return
	}
	newCommitID := ""
	newChangeID := ""
	if p.WorkingCopy != nil {
		newCommitID = p.WorkingCopy.CommitID
		newChangeID = p.WorkingCopy.ChangeID
	}

	sameChangeNewCommit := prevCommitID != "" && newCommitID != "" && prevCommitID != newCommitID &&
		prevChangeID != "" && newChangeID != "" && prevChangeID == newChangeID
	switchedCommit := prevCommitID != "" && newCommitID != "" && prevCommitID != newCommitID && !sameChangeNewCommit

	scopeKey := ""
	if a != nil && p.WCSelectionMode != WCSelectionInvalidated {
		if scope, _, err := a.wcAISelectionScope(p); err == nil {
			scopeKey = aiScopeSummaryKey(scope)
		}
	}

	switch {
	case switchedCommit:
		p.WCAIDraft.cancelActive()
		p.WCAIDraft.clearError()
		if p.WCAIDraft.Draft != nil {
			draftCommit := p.WCAIDraft.Draft.CommitID
			if draftCommit == "" {
				draftCommit = prevCommitID
			}
			p.parkWCAIDraft(draftCommit)
		}
		if saved := p.WCAIDraftsByCommit[newCommitID]; saved != nil {
			cp := *saved
			p.WCAIDraft.Draft = &cp
			p.WCAIDraft.syncDraftWithSnapshot(newOpID, newCommitID, newChangeID, p.WCSelectionVersion, scopeKey)
		} else {
			p.WCAIDraft.Draft = nil
			p.WCAIDraft.Elapsed = 0
		}
		if a != nil && a.aiPreview.Open && a.aiPreview.ProjectID == p.ID && a.aiPreview.TargetKind == aiTargetWorkingCopy {
			a.aiPreview.markStale("target_changed")
		}

	case sameChangeNewCommit:
		p.WCAIDraft.cancelActive()
		if p.WCAIDraft.Draft != nil {
			p.parkWCAIDraft(prevCommitID)
			p.WCAIDraft.markDraftStale("target_changed")
			if p.WCSelectionMode == WCSelectionInvalidated {
				p.WCAIDraft.markDraftScopeChanged()
			}
		}
		if a != nil && a.aiPreview.Open && a.aiPreview.ProjectID == p.ID && a.aiPreview.TargetKind == aiTargetWorkingCopy {
			a.aiPreview.markStale("target_changed")
		}

	default:
		p.WCAIDraft.syncDraftWithSnapshot(newOpID, newCommitID, newChangeID, p.WCSelectionVersion, scopeKey)
		if p.WCSelectionMode == WCSelectionInvalidated {
			p.WCAIDraft.cancelActive()
			p.WCAIDraft.markDraftStale("selection_invalidated")
			p.WCAIDraft.markDraftScopeChanged()
		} else if a != nil && p.WCAIDraft.isBusy() && p.WCAIDraft.ConfigVersion != a.currentAIConfigVersion() {
			p.WCAIDraft.cancelActive()
		}
		if a != nil && a.aiPreview.Open && a.aiPreview.ProjectID == p.ID && a.aiPreview.TargetKind == aiTargetWorkingCopy {
			if p.WCSelectionMode == WCSelectionInvalidated {
				a.aiPreview.markStale("selection_invalidated")
			} else if !a.aiPreview.matchesTarget(p.ID, newOpID, newCommitID, p.WCSelectionVersion, scopeKey, a.currentAIConfigVersion()) {
				a.aiPreview.markStale("stale_draft")
			}
		}
	}

	p.wcAICurrentCommitID = newCommitID
	p.wcAICurrentChangeID = newChangeID
}

type chunkRevertTask struct {
	change       jj.PartialChange
	expectedDisk string
	targetDisk   string
}

type chunkRevertQueue struct {
	active          bool
	syncing         bool
	waitingWrite    bool
	needFullRefresh bool
	seq             uint64
	nextOpID        string
	nextCommitID    string
	pending         []chunkRevertTask
	afterSync       []func()
}

func (p *ProjectUIState) syncLoading(busyMsg string) {
	p.Loading = p.writing || p.refreshing || p.guardOps > 0 || p.chunkRevert.waitingWrite
	if p.LoadingSig != nil {
		p.LoadingSig.Set(p.Loading)
	}
	if !p.Loading {
		p.BusyMsg = ""
	} else if p.BusyMsg == "" && busyMsg != "" {
		p.BusyMsg = busyMsg
	}
}

func (p *ProjectUIState) deferAfterChunkRevert(busyMsg string, fn func()) bool {
	if p == nil || !p.chunkRevert.active {
		return false
	}
	if p.chunkRevert.waitingWrite {
		return true
	}
	p.chunkRevert.waitingWrite = true
	p.chunkRevert.afterSync = append(p.chunkRevert.afterSync, fn)
	p.syncLoading(busyMsg)
	return true
}

func (p *ProjectUIState) beginWrite(busyMsg string) bool {
	if p == nil || p.Project == nil || p.writing || p.guardOps > 0 || p.Loading {
		return false
	}
	p.writing = true
	p.StatusErr = ""
	p.ToastMsg = ""
	p.pauseWCAIForWrite()
	p.syncLoading(busyMsg)
	return true
}

func (p *ProjectUIState) beginConflictWrite(busyMsg string) bool {
	if p == nil || p.Project == nil || p.writing || p.guardOps > 0 {
		return false
	}
	p.writing = true
	p.pauseWCAIForWrite()
	p.syncLoading(busyMsg)
	return true
}

func (p *ProjectUIState) endWrite() {
	if p == nil {
		return
	}
	p.writing = false
	p.syncLoading("")
}

func (p *ProjectUIState) beginRefresh(busyMsg string, showLoading bool) {
	if p == nil {
		return
	}
	if showLoading && p.guardOps == 0 {
		p.refreshing = true
		p.syncLoading(busyMsg)
	}
}

func (p *ProjectUIState) endRefresh() {
	if p == nil {
		return
	}
	p.refreshing = false
	p.syncLoading("")
}

func (p *ProjectUIState) beginGuard(busyMsg string) bool {
	if p == nil || p.Project == nil || p.writing || p.guardOps > 0 || p.Loading {
		return false
	}
	p.guardOps++
	p.syncLoading(busyMsg)
	return true
}

func (p *ProjectUIState) endGuard() {
	if p == nil {
		return
	}
	if p.guardOps > 0 {
		p.guardOps--
	}
	p.syncLoading("")
}

func newProjectUIState(proj *workspace.Project, store *review.Store, diffLayout editor.DiffLayout, activeView ViewKind, revsetPreset string) *ProjectUIState {
	if revsetPreset == "" {
		revsetPreset = "default"
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &ProjectUIState{
		ID:                     proj.ID,
		Name:                   proj.Name,
		Path:                   proj.Path,
		Project:                proj,
		ctx:                    ctx,
		cancel:                 cancel,
		ReviewStore:            store,
		DataRevSig:              ui.NewSignal[uint64](0),
		LogSelection:            ui.NewSet[string](),
		SelectedCommitIDSig:     ui.NewSignal(""),
		LogSearchTextSig:        ui.NewSignal(revsetForPreset(revsetPreset)),
		LogSearchRegexSig:       ui.NewSignal(false),
		LogSearchCaseSig:        ui.NewSignal(false),
		LogSearchDiffSig:        ui.NewSignal(false),
		logDropHoverSig:         ui.NewSignal(""),
		DescExpandedCommitIDSig: ui.NewSignal(""),
		ReviewFilterSig:         ui.NewSignal(""),
		CompareBaseCommitIDSig:  ui.NewSignal(""),
		FileTreeOpen:           ui.NewSet[string](),
		SelectedFileSig:        ui.NewSignal(""),
		WCFileTreeOpen:         ui.NewSet[string](),
		WCSelectedFileSig:      ui.NewSignal(""),
		WCDescTextSig:          ui.NewSignal(""),
		BrowserTreeOpen:        ui.NewSet[string](),
		BrowserSelectedPathSig: ui.NewSignal(""),
		FilePromptOpenSig:      ui.NewSignal(false),
		CompareFromInputSig:    ui.NewSignal(""),
		CompareToInputSig:      ui.NewSignal(""),
		CompareFromPickerSig:   ui.NewSignal(false),
		CompareToPickerSig:     ui.NewSignal(false),
		CompareFromPickerState: command.NewState(),
		CompareToPickerState:   command.NewState(),
		CompareFileTreeOpen:    ui.NewSet[string](),
		CompareFileFilterSig:   ui.NewSignal(""),
		CompareFileStatusSig:   ui.NewSignal(""),
		CompareSelectedFileSig: ui.NewSignal(""),
		SelectedOpIDSig:        ui.NewSignal(""),
		RefsSearchSig:          ui.NewSignal(""),
		RefsRevSig:             ui.NewSignal[uint64](0),
		WorkspacesExpandedSig:  ui.NewSignal(true),
		LocalExpandedSig:       ui.NewSignal(true),
		RemotesExpandedSig:     ui.NewSignal(true),
		TagsExpandedSig:        ui.NewSignal(true),
		LoadingSig:             ui.NewSignal(false),
		ActiveView:             activeView,
		ActiveViewSig:          ui.NewSignal(activeView),
		OpenIssueSig:           ui.NewSignal(openRepoIssue{}),
		OpenIssueOpenSig:       ui.NewSignal(false),
		RevsetPreset:           revsetPreset,
		RevsetQuery:            revsetForPreset(revsetPreset),
		LogSearchText:          revsetForPreset(revsetPreset),
		ReviewFilter:           "",
		SelectedRow:            -1,
		FileSelectedRow:        -1,
		WCFileSelectedRow:      -1,
		BrowserSelectedRow:     -1,
		FileDocuments:          make(map[string]*workspaceFileDocument),
		FingerprintCache:       make(map[string]string),
		FileSplitRatio:         30,
		CompareFileSelectedRow: -1,
		OpSelectedRow:          -1,
		OpsPagination:          query.OpsPaginationState{TimeUnit: query.OpsTimeDay, Page: 1, PageSize: query.DefaultOpsPageSize},
		wcCheckPtrs:            make(map[string]*bool),
		reviewCheckPtrs:        make(map[string]*bool),
		DiffLayout:             diffLayout,
		Preview:                PreviewState{SideSplitRatio: 50},
		RefsSplitRatio:         17,
		LogSplitRatio:          51,
		DetailSplitRatio:       48,
		WCSplitRatio:           38,
		CompareSplitRatio:      34,
		OpsSplitRatio:          48,
		ConflictSplitRatio:     20,
		LocalExpanded:          true,
		RemotesExpanded:        true,
		TagsExpanded:           true,
		WorkspacesExpanded:     true,
	}
	p.SplitSignals = newSplitRatioSignals(p)
	p.savedSplitRatios = p.splitRatioSnapshot()
	return p
}

func (p *ProjectUIState) bumpData() {
	if p == nil {
		return
	}
	bumpSignal(&p.DataRevSig)
	bumpSignal(&p.RefsRevSig)
}

func (p *ProjectUIState) ensureLogSignals() {
	ensureSet(&p.LogSelection)
	ensureSignal(&p.DataRevSig, 0)
	ensureSignal(&p.SelectedCommitIDSig, p.SelectedCommitID)
	ensureSignal(&p.LogSearchTextSig, p.LogSearchText)
	ensureSignal(&p.LogSearchRegexSig, p.LogSearchRegex)
	ensureSignal(&p.LogSearchCaseSig, p.LogSearchCase)
	ensureSignal(&p.LogSearchDiffSig, p.LogSearchDiff)
	ensureSignal(&p.logDropHoverSig, p.logDropHover)
	ensureSignal(&p.DescExpandedCommitIDSig, p.DescExpandedCommitID)
	ensureSignal(&p.ReviewFilterSig, p.ReviewFilter)
	ensureSignal(&p.CompareBaseCommitIDSig, p.CompareBaseCommitID)
	ensureSignal(&p.SelectedFileSig, p.SelectedFile)
	ensureSet(&p.FileTreeOpen)
}

func (p *ProjectUIState) syncLogSignals() {
	p.ensureLogSignals()
	p.SelectedCommitIDSig.Set(p.SelectedCommitID)
	p.LogSearchTextSig.Set(p.LogSearchText)
	p.LogSearchRegexSig.Set(p.LogSearchRegex)
	p.LogSearchCaseSig.Set(p.LogSearchCase)
	p.LogSearchDiffSig.Set(p.LogSearchDiff)
	p.DescExpandedCommitIDSig.Set(p.DescExpandedCommitID)
	p.ReviewFilterSig.Set(p.ReviewFilter)
	p.CompareBaseCommitIDSig.Set(p.CompareBaseCommitID)
	p.SelectedFileSig.Set(p.SelectedFile)
}

func ensureSet[K comparable](set **ui.Set[K]) *ui.Set[K] {
	if *set == nil {
		*set = ui.NewSet[K]()
	}
	return *set
}

func (p *ProjectUIState) activeViewValue() ViewKind {
	if p == nil {
		return ViewLog
	}
	if p.ActiveViewSig != nil {
		return p.ActiveViewSig.Get()
	}
	return p.ActiveView
}

func (p *ProjectUIState) setActiveViewValue(v ViewKind) {
	if p == nil {
		return
	}
	p.ActiveView = v
	if p.ActiveViewSig != nil {
		p.ActiveViewSig.Set(v)
	}
}

func (p *ProjectUIState) setOpenIssue(issue openRepoIssue) {
	if p == nil {
		return
	}
	p.OpenIssue = issue
	if p.OpenIssueSig != nil {
		p.OpenIssueSig.Set(issue)
	}
	if p.OpenIssueOpenSig != nil {
		p.OpenIssueOpenSig.Set(issue.Open)
	}
}

func (p *ProjectUIState) isLoadingValue() bool {
	if p == nil {
		return false
	}
	if p.LoadingSig != nil {
		return p.LoadingSig.Get()
	}
	return p.Loading
}

// graphQuery 在选中书签时临时替换普通日志搜索。
func (p *ProjectUIState) graphQuery(normalLimit int) (string, int) {
	if len(p.TrackedGraphBookmarks) == 0 {
		switch {
		case p.LogLimitOverride < 0:
			return p.RevsetQuery, 0
		case p.LogLimitOverride > normalLimit:
			return p.RevsetQuery, p.LogLimitOverride
		default:
			return p.RevsetQuery, normalLimit
		}
	}
	terms := make([]string, 0, len(p.TrackedGraphBookmarks))
	for _, term := range p.TrackedGraphBookmarks {
		terms = append(terms, term)
	}
	slices.Sort(terms)
	// 不要按普通日志上限截断祖先路径；需包含根提交。
	return "ancestors(" + strings.Join(terms, " | ") + ")", 0
}

func revsetForPreset(preset string) string {
	switch preset {
	case "all":
		return "all()"
	case "mine":
		return "mine()"
	case "ancestors":
		return "::@"
	case "conflicts":
		return "conflicts()"
	default:
		return ""
	}
}

// The table updates the signal before onSelectLogRevision runs after the frame.
func (p *ProjectUIState) selectedCommitIDValue() string {
	if p.SelectedCommitIDSig != nil {
		if id := p.SelectedCommitIDSig.Get(); id != "" {
			return id
		}
	}
	return p.SelectedCommitID
}

func (p *ProjectUIState) selectedRevision() *jj.Revision {
	if rev := p.findRevisionByCommitID(p.SelectedCommitID); rev != nil {
		return rev
	}
	if p.SelectedRow >= 0 && p.SelectedRow < len(p.Revisions) {
		return &p.Revisions[p.SelectedRow]
	}
	return nil
}

type reviewGraphCache struct {
	filter  string
	aliases []string
	store   *review.Store
	source  []jj.Revision
	revs    []jj.Revision
	rows    []jj.GraphRow
}

func (p *ProjectUIState) visibleLogRevisions(aliases []string) ([]jj.Revision, []jj.GraphRow) {
	if p.ReviewFilter == "" || p.ReviewFilter == "all" {
		return p.Revisions, p.GraphRows
	}
	if len(p.Revisions) == 0 {
		return nil, nil
	}
	cached := &p.reviewGraph
	if cached.filter == p.ReviewFilter && cached.store == p.ReviewStore && len(cached.source) == len(p.Revisions) &&
		&cached.source[0] == &p.Revisions[0] && slices.Equal(cached.aliases, aliases) {
		return cached.revs, cached.rows
	}
	var filtered []jj.Revision
	for _, r := range p.Revisions {
		isOther, eff := p.evaluateReview(r, aliases)
		if !isOther {
			continue
		}
		switch p.ReviewFilter {
		case "others":
			filtered = append(filtered, r)
		case "unreviewed":
			if eff == review.EffectiveUnreviewed {
				filtered = append(filtered, r)
			}
		case "pending":
			if eff == review.EffectivePending {
				filtered = append(filtered, r)
			}
		case "confirmed":
			if eff == review.EffectiveConfirmed {
				filtered = append(filtered, r)
			}
		}
	}
	*cached = reviewGraphCache{filter: p.ReviewFilter, aliases: slices.Clone(aliases), store: p.ReviewStore,
		source: p.Revisions, revs: filtered, rows: jj.BuildGraph(filtered)}
	return cached.revs, cached.rows
}

func (p *ProjectUIState) evaluateReview(rev jj.Revision, aliases []string) (bool, review.EffectiveStatus) {
	var recPtr *review.Record
	if p.ReviewStore != nil {
		if rec, ok := p.ReviewStore.Get(rev.ChangeID); ok {
			recPtr = &rec
		}
	}
	return review.Evaluate(rev, recPtr, aliases)
}

type diffLoadKey struct {
	opID             string
	beforeRev        string
	afterRev         string
	filePath         string
	ignoreWhitespace bool
}

type compareFilterCacheKey struct {
	valid   bool
	source  []jj.ChangedFile
	query   string
	status  string
	matches int
}

type reviewCountCache struct {
	valid   bool
	store   *review.Store
	aliases []string
	source  []jj.Revision
	count   int
}

func (p *ProjectUIState) unreviewedCount(aliases []string) int {
	if len(p.Revisions) == 0 {
		return 0
	}
	c := &p.reviewCount
	if c.valid && c.store == p.ReviewStore && len(c.source) == len(p.Revisions) &&
		&c.source[0] == &p.Revisions[0] && slices.Equal(c.aliases, aliases) {
		return c.count
	}
	n := 0
	for _, r := range p.Revisions {
		isOther, eff := p.evaluateReview(r, aliases)
		if isOther && eff != review.EffectiveConfirmed {
			n++
		}
	}
	*c = reviewCountCache{
		valid:   true,
		store:   p.ReviewStore,
		aliases: slices.Clone(aliases),
		source:  p.Revisions,
		count:   n,
	}
	return n
}

func (p *ProjectUIState) selectedCompareRevisions() (*jj.Revision, *jj.Revision, bool) {
	if p.LogSelection.Len() != 2 {
		return nil, nil, false
	}
	var chosen []*jj.Revision
	for i := range p.Revisions {
		if p.LogSelection.Has(p.Revisions[i].CommitID) {
			cp := p.Revisions[i]
			chosen = append(chosen, &cp)
		}
	}
	if len(chosen) != 2 {
		return nil, nil, false
	}
	// p.Revisions 在 jj log 中为最新优先；较旧的是 chosen[1]（From），较新的是 chosen[0]（To）。
	return chosen[1], chosen[0], true
}

func (p *ProjectUIState) selectedRevisionsOldestFirst() []jj.Revision {
	if p.LogSelection.Len() == 0 {
		return nil
	}
	var chosen []jj.Revision
	for i := range p.Revisions {
		if p.LogSelection.Has(p.Revisions[i].CommitID) {
			chosen = append(chosen, p.Revisions[i])
		}
	}
	slices.Reverse(chosen)
	return chosen
}

func (p *ProjectUIState) selectedOperation() *jj.Operation {
	if p.SelectedOpID == "" {
		return nil
	}
	for i := range p.Operations {
		if p.Operations[i].ID == p.SelectedOpID {
			return &p.Operations[i]
		}
	}
	return nil
}

func (p *ProjectUIState) conflictCount() int {
	n := 0
	for _, r := range p.Revisions {
		if r.Conflict {
			n++
		}
	}
	return n
}

func (p *ProjectUIState) wcCheckPtr(path string) *bool {
	if p.wcCheckPtrs == nil {
		p.wcCheckPtrs = make(map[string]*bool)
	}
	if ptr, ok := p.wcCheckPtrs[path]; ok {
		return ptr
	}
	v := false
	p.wcCheckPtrs[path] = &v
	return &v
}

func (p *ProjectUIState) reviewFileCheckPtr(changeID, filePath string) *bool {
	if p.reviewCheckPtrs == nil {
		p.reviewCheckPtrs = make(map[string]*bool)
	}
	key := changeID + "\x00" + filePath
	if ptr, ok := p.reviewCheckPtrs[key]; ok {
		return ptr
	}
	checked := false
	if p.ReviewStore != nil {
		if rec, ok := p.ReviewStore.Get(changeID); ok {
			checked = rec.ReviewedFiles[filePath]
		}
	}
	p.reviewCheckPtrs[key] = &checked
	return &checked
}

// invalidateReviewCheckboxes 丢弃缓存的单文件审核复选框，使后续重渲染
// 在同步合并远端记录后从存储重新派生它们。
func (p *ProjectUIState) invalidateReviewCheckboxes() {
	p.reviewCheckPtrs = make(map[string]*bool)
}

func (p *ProjectUIState) syncReviewNoteFromStore(rev *jj.Revision) {
	if rev == nil {
		p.ReviewNoteChangeID = ""
		p.ReviewNoteText = ""
		p.ReviewNoteDirty = false
		if p.reviewNoteTextSig != nil {
			p.reviewNoteTextSig.Set("")
		}
		if p.reviewNoteDirtySig != nil {
			p.reviewNoteDirtySig.Set(false)
		}
		return
	}
	if p.ReviewNoteChangeID == rev.ChangeID && p.ReviewNoteDirty {
		return
	}
	p.ReviewNoteChangeID = rev.ChangeID
	p.ReviewNoteDirty = false
	note := ""
	if p.ReviewStore != nil {
		if rec, ok := p.ReviewStore.Get(rev.ChangeID); ok {
			note = rec.Note
		}
	}
	p.ReviewNoteText = note
	if p.reviewNoteTextSig != nil {
		p.reviewNoteTextSig.Set(note)
	}
	if p.reviewNoteDirtySig != nil {
		p.reviewNoteDirtySig.Set(false)
	}
}

func (p *ProjectUIState) syncWCCheckboxes(files []jj.ChangedFile) {
	if p.wcCheckPtrs == nil {
		p.wcCheckPtrs = make(map[string]*bool)
	}
	valid := make(map[string]bool, len(files))
	for _, f := range files {
		valid[f.Path] = true
		if _, ok := p.wcCheckPtrs[f.Path]; !ok {
			v := false
			p.wcCheckPtrs[f.Path] = &v
		}
	}
	lostChecked := false
	for k, ptr := range p.wcCheckPtrs {
		if !valid[k] {
			if ptr != nil && *ptr {
				lostChecked = true
			}
			delete(p.wcCheckPtrs, k)
			delete(p.wcPartialUnverified, k)
		}
	}
	if len(p.wcPartialUnverified) == 0 {
		p.wcPartialUnverified = nil
	}
	if lostChecked {
		p.invalidateWCSelection()
		p.WCAIDraft.cancelActive()
		p.WCAIDraft.markDraftStale("selection_invalidated")
		p.WCAIDraft.markDraftScopeChanged()
	}
}

func (p *ProjectUIState) setAllWCChecked(checked bool) {
	for _, f := range p.WCFiles {
		*p.wcCheckPtr(f.Path) = checked
	}
}

// setWCDirChecked 勾选或取消勾选 dir 下方的所有变更文件。
func (p *ProjectUIState) setWCDirChecked(dir string, checked bool) {
	for _, path := range p.WCFileTreeData.filesUnder(dir) {
		*p.wcCheckPtr(path) = checked
	}
}

func (p *ProjectUIState) checkedWCPaths() []string {
	var paths []string
	for _, f := range p.WCFiles {
		if *p.wcCheckPtr(f.Path) {
			paths = append(paths, f.Path)
		}
	}
	return paths
}

func (p *ProjectUIState) resolveSelectionRow(revs []jj.Revision) int {
	if len(revs) == 0 {
		return -1
	}
	if p.SelectedCommitID != "" {
		for i, r := range revs {
			if r.CommitID == p.SelectedCommitID {
				return i
			}
		}
	}
	if p.SelectedChangeID != "" {
		for i, r := range revs {
			if r.ChangeID == p.SelectedChangeID {
				return i
			}
		}
	}
	for i, r := range revs {
		if r.CurrentWorkingCopy {
			return i
		}
	}
	return 0
}

func (p *ProjectUIState) resolveOpSelectionRow(ops []jj.Operation) int {
	if len(ops) == 0 {
		return -1
	}
	if p.SelectedOpID != "" {
		for i, op := range ops {
			if op.ID == p.SelectedOpID {
				return i
			}
		}
	}
	if !p.OpsShowSnapshots {
		for i, op := range ops {
			if !op.Snapshot {
				return i
			}
		}
	}
	return 0
}

func (p *ProjectUIState) currentWorkspace() *jj.Workspace {
	for i := range p.Workspaces {
		if p.Workspaces[i].Current {
			return &p.Workspaces[i]
		}
	}
	return nil
}

func (p *ProjectUIState) workspacesForCommit(commitID string) []jj.Workspace {
	if commitID == "" {
		return nil
	}
	var out []jj.Workspace
	for _, ws := range p.Workspaces {
		if ws.TargetCommitID == commitID {
			out = append(out, ws)
		}
	}
	return out
}

func (p *ProjectUIState) localBookmarks() []jj.Bookmark {
	var out []jj.Bookmark
	for _, bm := range p.Bookmarks {
		if !bm.IsRemote() {
			out = append(out, bm)
		}
	}
	return out
}

func (p *ProjectUIState) remoteBookmarks() []jj.Bookmark {
	return p.visibleRemoteBookmarks(false)
}

func isGitTrackingRef(ref string) bool {
	return strings.HasSuffix(strings.TrimRight(ref, "*?"), "@git")
}

func (p *ProjectUIState) visibleRemoteBookmarks(hideGit bool) []jj.Bookmark {
	var out []jj.Bookmark
	for _, bm := range p.Bookmarks {
		if bm.IsRemote() && (!hideGit || bm.Remote != "git") {
			out = append(out, bm)
		}
	}
	return out
}

func (p *ProjectUIState) localTags() []jj.Tag {
	var out []jj.Tag
	for _, tg := range p.Tags {
		if !tg.IsRemote() {
			out = append(out, tg)
		}
	}
	return out
}

func (p *ProjectUIState) visibleTags(hideGit bool) []jj.Tag {
	var out []jj.Tag
	for _, tg := range p.Tags {
		if hideGit && tg.Remote == "git" {
			continue
		}
		out = append(out, tg)
	}
	return out
}

func (p *ProjectUIState) localTagsForCommit(commitID string) []jj.Tag {
	if commitID == "" {
		return nil
	}
	var out []jj.Tag
	for _, tg := range p.Tags {
		if tg.Remote == "" && tg.Present && tg.TargetCommitID == commitID {
			out = append(out, tg)
		}
	}
	return out
}

func (p *ProjectUIState) hasLocalTag(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	for _, tg := range p.Tags {
		if tg.Remote == "" && tg.Present && tg.Name == name {
			return true
		}
	}
	return false
}

func (p *ProjectUIState) findRevisionByCommitID(commitID string) *jj.Revision {
	if commitID == "" {
		return nil
	}
	for i := range p.Revisions {
		if p.Revisions[i].CommitID == commitID {
			return &p.Revisions[i]
		}
	}
	return nil
}

// changeTarget 在常规操作中优先使用稳定的 change 身份。
// 不合并分叉版本；exactly() 还会拒绝在上次刷新与执行之间新出现的分叉，
// 而非同时作用于多个提交。
func (p *ProjectUIState) changeTarget(commitID string) string {
	rev := p.findRevisionByCommitID(commitID)
	if rev == nil && p.WorkingCopy != nil && p.WorkingCopy.CommitID == commitID {
		rev = p.WorkingCopy
	}
	if rev == nil || rev.Divergent || rev.Root || rev.ChangeID == "" {
		return commitID
	}
	return "exactly(change_id(" + rev.ChangeID + "), 1)"
}

func (p *ProjectUIState) revisionLabel(commitID string) string {
	if rev := p.findRevisionByCommitID(commitID); rev != nil {
		summary := rev.Summary()
		if summary == "" {
			return rev.DisplayChangeID()
		}
		return fmt.Sprintf("%s — %s", rev.DisplayChangeID(), summary)
	}
	if p.WorkingCopy != nil && p.WorkingCopy.CommitID == commitID {
		return p.WorkingCopy.DisplayChangeID()
	}
	return ""
}

func (p *ProjectUIState) mutableDestCandidates(excludeCommitID string) []jj.Revision {
	var out []jj.Revision
	for _, r := range p.Revisions {
		if r.Immutable || r.Root || r.CommitID == excludeCommitID {
			continue
		}
		out = append(out, r)
	}
	return out
}

func (p *ProjectUIState) parentCommitOf(commitID string) string {
	if rev := p.findRevisionByCommitID(commitID); rev != nil && len(rev.Parents) > 0 {
		return rev.Parents[0]
	}
	return ""
}

func (p *ProjectUIState) confirmedFingerprintsByChange() map[string]string {
	if p.ReviewStore == nil {
		return nil
	}
	recs := p.ReviewStore.Records()
	if len(recs) == 0 {
		return nil
	}
	var out map[string]string
	for _, rec := range recs {
		if rec.Status == review.StatusConfirmed && rec.ContentFingerprint != "" {
			if out == nil {
				out = make(map[string]string)
			}
			out[rec.ChangeID] = rec.ReviewedCommitID
		}
	}
	return out
}

func (p *ProjectUIState) cloneFingerprintCache() map[string]string {
	if len(p.FingerprintCache) == 0 {
		return nil
	}
	out := make(map[string]string, len(p.FingerprintCache))
	for k, v := range p.FingerprintCache {
		out[k] = v
	}
	return out
}

func (p *ProjectUIState) mergeFingerprintCache(fetched map[string]string) {
	if len(fetched) == 0 {
		return
	}
	if p.FingerprintCache == nil {
		p.FingerprintCache = make(map[string]string, len(fetched))
	}
	for commitID, fp := range fetched {
		if commitID != "" && fp != "" {
			p.FingerprintCache[commitID] = fp
		}
	}
	for i := range p.Revisions {
		if p.Revisions[i].ContentFingerprint == "" {
			if fp := p.FingerprintCache[p.Revisions[i].CommitID]; fp != "" {
				p.Revisions[i].ContentFingerprint = fp
				p.reviewGraph = reviewGraphCache{}
			}
		}
	}
}

func (p *ProjectUIState) applyRevisionsAndSelection(opID string, revs []jj.Revision, graphRows []jj.GraphRow, hasMore bool, a *App) {
	p.Revisions = revs
	p.LogHasMore = hasMore
	p.reviewGraph = reviewGraphCache{}
	p.reviewCount = reviewCountCache{}
	p.GraphRows = graphRows
	a.hydrateProjectReviewFingerprints(p)

	visRevs, _ := p.visibleLogRevisions(a.cfg.SelfEmailAliases)
	rowIdx := p.resolveSelectionRow(visRevs)
	p.SelectedRow = rowIdx
	if rowIdx >= 0 && rowIdx < len(visRevs) {
		rev := visRevs[rowIdx]
		p.SelectedCommitID = rev.CommitID
		p.SelectedChangeID = rev.ChangeID
		if p.SelectedCommitIDSig != nil {
			p.SelectedCommitIDSig.Set(rev.CommitID)
		}
		p.syncReviewNoteFromStore(&rev)
		if p.FilesLoadedOpID != opID || p.FilesLoadedCommitID != rev.CommitID {
			a.loadRevisionFiles(p, opID, rev.CommitID)
		}
	} else {
		p.SelectedCommitID = ""
		p.SelectedChangeID = ""
		if p.SelectedCommitIDSig != nil {
			p.SelectedCommitIDSig.Set("")
		}
		p.syncReviewNoteFromStore(nil)
		p.Files = nil
		p.FileTreeData = buildFileTree(nil)
		p.SelectedFile = ""
		if p.SelectedFileSig != nil {
			p.SelectedFileSig.Set("")
		}
		p.FilesLoadedOpID = ""
		p.FilesLoadedCommitID = ""
		if p.ActiveView == ViewLog {
			p.clearLoadedDiff()
			p.Preview.resetContent()
		}
	}
	p.bumpData()
}

func (p *ProjectUIState) tryPrependFullOperations(opID string, incoming []jj.Operation) bool {
	if p == nil || len(incoming) == 0 || len(p.Operations) == 0 {
		return false
	}
	isFull := !p.OpsPagination.HasMore && p.OpsPagination.LoadedOpID != ""
	if !isFull && len(p.Operations) <= len(incoming) {
		return false
	}
	prevHead := p.Operations[0].ID
	idx := slices.IndexFunc(incoming, func(op jj.Operation) bool { return op.ID == prevHead })
	if idx < 0 || len(incoming) > idx+len(p.Operations) {
		return false
	}
	if idx > 0 {
		merged := make([]jj.Operation, 0, idx+len(p.Operations))
		merged = append(merged, incoming[:idx]...)
		merged = append(merged, p.Operations...)
		for i := idx; i < len(merged); i++ {
			merged[i].Current = false
		}
		p.Operations = merged
	}
	p.OpsPagination.LoadGen++
	p.OpsPagination.LoadingAll = false
	p.OpsPagination.LoadingKind = query.OpsLoadNone
	p.OpsPagination.FailedKind = query.OpsLoadNone
	p.OpsPagination.FailedIntent = query.OpsLoadIntentNone
	p.OpsPagination.LoadErr = ""
	if isFull {
		p.OpsPagination.HasMore = false
		p.OpsPagination.LoadedOpID = opID
	}
	return true
}

type opsAbandonBackup struct {
	OldOpID         string
	AfterOpID       string
	Label           string
	IsAll           bool
	AwaitingRefresh bool
}

func (p *ProjectUIState) clearOpsAbandonBackupIfStale() {
	if p == nil || p.OpsAbandonBackup == nil {
		return
	}
	if p.OpsAbandonBackup.AwaitingRefresh {
		return
	}
	if p.OpID == "" || p.OpID != p.OpsAbandonBackup.AfterOpID {
		p.OpsAbandonBackup = nil
	}
}

func (p *ProjectUIState) applySnapshot(snap workspace.Snapshot, a *App) {
	prevOpID := p.OpID
	prevCommitID := p.wcAICurrentCommitID
	prevChangeID := p.wcAICurrentChangeID
	if prevCommitID == "" && p.WorkingCopy != nil {
		prevCommitID = p.WorkingCopy.CommitID
		prevChangeID = p.WorkingCopy.ChangeID
	}
	var prev wcSelectionSnapshot
	if a != nil {
		prev = a.captureWCSelectionSnapshot(p)
	} else {
		prev = wcSelectionSnapshot{
			opID: p.OpID,
			mode: p.WCSelectionMode,
		}
		if p.WorkingCopy != nil {
			prev.commitID = p.WorkingCopy.CommitID
		}
		for path, ptr := range p.wcCheckPtrs {
			if ptr != nil && *ptr {
				prev.checkedPaths = append(prev.checkedPaths, path)
			}
		}
	}

	newWCSet := make(map[string]bool, len(snap.WCFiles))
	for _, f := range snap.WCFiles {
		newWCSet[f.Path] = true
	}
	newCommitID := ""
	if snap.WorkingCopy != nil {
		newCommitID = snap.WorkingCopy.CommitID
	}

	lostChecked := false
	for _, path := range prev.checkedPaths {
		if !newWCSet[path] {
			lostChecked = true
			break
		}
	}
	lostPartial := false
	if len(prev.partialPaths) > 0 {
		if prev.commitID == "" || prev.commitID != newCommitID || snap.OpID == "" {
			lostPartial = true
		} else {
			for _, path := range prev.partialPaths {
				if !newWCSet[path] {
					lostPartial = true
					break
				}
			}
		}
	}
	lostCommitWithSelection := prev.commitID != "" && newCommitID != "" && prev.commitID != newCommitID &&
		(prev.mode == WCSelectionSubset || len(prev.checkedPaths) > 0 || len(prev.partialPaths) > 0)

	if p.OpID != "" && p.OpID != snap.OpID {
		if a != nil && !lostPartial && len(prev.partialPaths) > 0 {
			// A JJ commit identifies an immutable tree and parents. Keep the
			// original patch and bitmap only for the exact same commit and path.
			a.rebindPartialSelectionsFrom(p, prev.opID, prev.commitID, snap.OpID, newCommitID, snap.WCFiles, true, nil)
		} else if a != nil {
			a.clearPartialSelectionsForProject(p)
		} else {
			p.wcPartialUnverified = nil
		}
	} else if a != nil && lostPartial {
		for _, path := range prev.partialPaths {
			if !newWCSet[path] || (prev.commitID != "" && newCommitID != "" && prev.commitID != newCommitID) {
				a.deletePartialSelection(p.ID, path)
				a.clearWCUnverified(p, path)
			}
		}
	}
	p.OpID = snap.OpID
	if p.OpsAbandonBackup != nil {
		p.OpsAbandonBackup.AwaitingRefresh = false
	}
	p.clearOpsAbandonBackupIfStale()
	p.OpenIssue = openRepoIssue{}
	p.OpenErrorDialogOnFailure = false
	p.Divergent = snap.Divergent
	p.WorkingCopy = snap.WorkingCopy
	p.WCFiles = snap.WCFiles
	p.WCFileTreeData = buildFileTree(snap.WCFiles)
	openAllTreeDirs(ensureSet(&p.WCFileTreeOpen), p.WCFileTreeData)
	p.syncWCCheckboxes(snap.WCFiles)
	if lostChecked || lostPartial || lostCommitWithSelection {
		p.invalidateWCSelection()
	} else if p.WCSelectionMode != WCSelectionInvalidated {
		p.recomputeWCSelectionCoverage(a)
	}
	p.syncWCAIDraftAfterSnapshot(a, prevCommitID, prevChangeID, snap.OpID)
	p.Bookmarks = snap.Bookmarks
	p.Tags = snap.Tags
	p.Remotes = snap.Remotes

	forceReplace := p.opsForceReplace
	p.opsForceReplace = false
	preserveLoadedOps := !forceReplace && prevOpID == snap.OpID &&
		len(p.Operations) > 0 &&
		((!p.OpsPagination.HasMore && p.OpsPagination.LoadedOpID == snap.OpID && len(p.Operations) >= len(snap.Operations)) ||
			(p.OpsPagination.HasMore && len(p.Operations) > len(snap.Operations)))
	if forceReplace || (!preserveLoadedOps && !p.tryPrependFullOperations(snap.OpID, snap.Operations)) {
		p.Operations = snap.Operations
		p.OpsPagination.LoadGen++
		p.OpsPagination.LoadingAll = false
		p.OpsPagination.LoadingKind = query.OpsLoadNone
		p.OpsPagination.FailedKind = query.OpsLoadNone
		p.OpsPagination.FailedIntent = query.OpsLoadIntentNone
		p.OpsPagination.LoadErr = ""
		p.OpsPagination.HasMore = snap.OpsHasMore
		if !snap.OpsHasMore {
			p.OpsPagination.LoadedOpID = snap.OpID
		} else {
			p.OpsPagination.LoadedOpID = ""
		}
	}
	p.Workspaces = snap.Workspaces

	if snap.WorkingCopy != nil && !p.WCDescDirty {
		p.WCDescText = strings.TrimRight(snap.WorkingCopy.Description, "\r\n")
		if p.WCDescTextSig != nil {
			p.WCDescTextSig.Set(p.WCDescText)
		}
	}

	p.applyRevisionsAndSelection(snap.OpID, snap.Revisions, snap.GraphRows, snap.LogHasMore, a)

	if p.ActiveView == ViewWorkingCopy && snap.WorkingCopy != nil {
		a.ensureWorkingCopyDiffSelected(p, snap.WorkingCopy.CommitID)
	}

	if p.ActiveView == ViewCompare {
		a.ensureCompareAllRevisions(p)
		if p.CompareFromRev != "" && p.CompareToRev != "" {
			a.runCompare(p, p.CompareFromRev, p.CompareToRev)
		}
	}

	opIdx := p.resolveOpSelectionRow(p.Operations)
	if opIdx >= 0 && opIdx < len(p.Operations) {
		op := p.Operations[opIdx]
		p.SelectedOpID = op.ID
		if p.SelectedOpIDSig != nil {
			p.SelectedOpIDSig.Set(op.ID)
		}
		if p.ActiveView == ViewOperations {
			a.loadOpShow(p, snap.OpID, op.ID)
		}
	} else {
		p.OpSelectedRow = -1
		p.SelectedOpID = ""
		if p.SelectedOpIDSig != nil {
			p.SelectedOpIDSig.Set("")
		}
		p.OpShowText = ""
	}

	if p.ActiveView == ViewOperations && len(p.Operations) == 0 && p.OpsPagination.HasMore {
		a.ensureRecentOperationsLoaded(p)
	}
	p.bumpData()
}
