package uiapp

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/ai"
	"jjgo/internal/config"
	"jjgo/internal/jj"
	"jjgo/internal/secret"
	"jjgo/internal/uiapp/diffmodel"
	"jjgo/internal/uikit"
	"jjgo/internal/workspace"
)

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
	a.onProjectWriteStarted(p)
	client := p.Project.Client
	ctx := p.bgContext()

	a.goBG(func() {
		err := fn(ctx, client)
		a.postUI(func() {
			if a.isProjectClosed(p) {
				p.endWrite()
				return
			}
			if err != nil {
				p.endWrite()
				if onDone != nil {
					onDone(err)
				}
				p.StatusErr = a.localizeRemoteError(err)
				return
			}
			if onDone != nil {
				onDone(err)
			}
			if clearWCDesc {
				p.WCDescDirty = false
			}
			if toastKey != "" {
				msg := a.tr.T(toastKey)
				p.ToastMsg = msg
				a.pushToast(uikit.ToastSuccess, msg)
			}
			// 先发起刷新再结束写锁，避免 LoadingSig 在过渡间隙跌为 false 误清待选中状态。
			a.RefreshProject(p, true)
			p.endWrite()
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

type describeSource uint8

const (
	describeSourceUnknown describeSource = iota
	describeSourceWorkingCopy
	describeSourceDialog
)

type describeCommitGuard struct {
	source         describeSource
	expectedCommit string
	expectedText   string
	expectedVer    uint64
}

func (a *App) execDescribe(p *ProjectUIState, commitID, msg string) {
	if p == nil || commitID == "" {
		return
	}
	guard := describeCommitGuard{
		source:         describeSourceUnknown,
		expectedCommit: commitID,
		expectedText:   msg,
		expectedVer:    p.WCDescTextVersion,
	}
	a.execDescribeScoped(p, commitID, msg, guard)
}

func (a *App) execDescribeFromWorkingCopy(p *ProjectUIState, commitID, msg string) {
	if p == nil || commitID == "" {
		return
	}
	guard := describeCommitGuard{
		source:         describeSourceWorkingCopy,
		expectedCommit: commitID,
		expectedText:   msg,
		expectedVer:    p.WCDescTextVersion,
	}
	a.withReviewedDraft(p, msg, "ai.review.save", func() {
		a.execDescribeScoped(p, commitID, msg, guard)
	})
}

func (a *App) execDescribeFromDialog(p *ProjectUIState, commitID, msg string) {
	if p == nil || commitID == "" {
		return
	}
	a.execDescribeScoped(p, commitID, msg, describeCommitGuard{
		source:         describeSourceDialog,
		expectedCommit: commitID,
		expectedText:   msg,
		expectedVer:    a.describeDescVer,
	})
}

func (a *App) execDescribeFromEditor(p *ProjectUIState, commitID, msg string, fromWorkingCopy bool) {
	if fromWorkingCopy {
		a.execDescribeFromWorkingCopy(p, commitID, msg)
		return
	}
	a.execDescribeFromDialog(p, commitID, msg)
}

func (a *App) execDescribeScoped(p *ProjectUIState, commitID, msg string, guard describeCommitGuard) {
	if p == nil || commitID == "" {
		return
	}
	revision := p.changeTarget(commitID)
	a.runWriteOpPost(p, "toast.described", false, func(ctx context.Context, client *jj.Client) error {
		return client.Describe(ctx, revision, msg)
	}, func(err error) {
		if err != nil || a.isProjectClosed(p) {
			return
		}
		if guard.source == describeSourceDialog {
			// 保存历史或弹窗描述绝不清掉工作副本未保存草稿与还原记录。
			return
		}
		if p.matchesWCDescFrozen(guard.expectedCommit, guard.expectedText, guard.expectedVer) {
			p.WCDescDirty = false
			if p.WCAIDraft.Draft != nil && (p.WCAIDraft.Draft.CommitID == "" || p.WCAIDraft.Draft.CommitID == guard.expectedCommit) {
				p.WCAIDraft.clearDraft()
			}
			delete(p.WCAIDraftsByCommit, guard.expectedCommit)
		}
	})
}

// A confirmation applies only to the exact draft, snapshot and selection shown.
func (a *App) withReviewedDraft(p *ProjectUIState, msg, label string, write func()) {
	draft := p.WCAIDraft.Draft
	if draft == nil || draft.Text != msg || (!draft.Stale && !draft.ScopeChanged) {
		write()
		return
	}
	if p.WorkingCopy == nil || p.WCSelectionMode == WCSelectionInvalidated {
		p.StatusErr = a.tr.T("ai.review.invalid")
		p.bumpData()
		return
	}
	commit, op := p.WorkingCopy.CommitID, p.OpID
	selection, version := p.WCSelectionVersion, p.WCDescTextVersion
	summary, _, _ := strings.Cut(msg, "\n")
	scope, _, _, _ := a.formatWCAIScopeLabel(p)
	dlg := ConfirmDialogState{
		Open:         true,
		ProjectID:    p.ID,
		Title:        a.tr.T("ai.review.title") + " · " + scope,
		DraftSummary: summary,
		Message:      a.tr.T("ai.review.message"),
		ConfirmLabel: a.tr.T(label),
		OnConfirm: func() {
			if a.isProjectClosed(p) {
				return
			}
			if p.OpID != op || p.WCSelectionVersion != selection || p.WCAIDraft.Draft != draft || !p.matchesWCDescFrozen(commit, msg, version) || p.chunkRevert.active {
				p.StatusErr = a.tr.T("ai.review.changed")
				p.bumpData()
				return
			}
			write()
		},
	}
	if a.cfg.EffectiveAI().Enabled {
		dlg.OnRegenerate = func() {
			if !a.isProjectClosed(p) {
				a.startWCAIGenerate(p)
			}
		}
	}
	a.openConfirmDialog(dlg)
}

func (a *App) execCommit(p *ProjectUIState, msg string) {
	if p == nil {
		return
	}
	if p.deferAfterChunkRevert(a.tr.T("status.loading"), func() {
		a.execCommit(p, msg)
	}) {
		return
	}
	a.withReviewedDraft(p, msg, "ai.review.commit", func() { a.commitReviewedSelection(p, msg) })
}

func (a *App) commitReviewedSelection(p *ProjectUIState, msg string) {
	frozenCommit := ""
	if p.WorkingCopy != nil {
		frozenCommit = p.WorkingCopy.CommitID
	}
	frozenVer := p.WCDescTextVersion
	summary := a.wcSelectionSummary(p)
	if len(summary.partialChanges) == 0 {
		paths := summary.fullPaths
		a.runWriteOpPost(p, "toast.committed", false, func(ctx context.Context, client *jj.Client) error {
			return client.Commit(ctx, msg, paths...)
		}, func(err error) {
			if err != nil || a.isProjectClosed(p) {
				return
			}
			a.resetWCSelectionForNewCommit(p)
			if p.matchesWCDescFrozen(frozenCommit, msg, frozenVer) {
				p.WCDescDirty = false
				if p.WCAIDraft.Draft != nil && p.WCAIDraft.Draft.CommitID == frozenCommit {
					p.WCAIDraft.clearDraft()
				}
				delete(p.WCAIDraftsByCommit, frozenCommit)
			} else if p.WCAIDraft.Draft != nil {
				p.WCAIDraft.markDraftStale("target_changed")
			}
		})
		return
	}
	if p.WorkingCopy == nil || p.OpID == "" || !p.beginWrite(a.tr.T("status.loading")) {
		return
	}
	a.onProjectWriteStarted(p)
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
				if err == nil {
					a.resetWCSelectionForNewCommit(p)
				} else {
					a.clearPartialSelectionsForCommit(p.ID)
					a.invalidateWCSelection(p)
					if p.WCAIDraft.Draft != nil {
						p.WCAIDraft.markDraftStale("stale_draft")
						p.WCAIDraft.markDraftScopeChanged()
					}
					if a.aiPreview.Open && a.aiPreview.ProjectID == p.ID && a.aiPreview.TargetKind == aiTargetWorkingCopy {
						a.aiPreview.markStale("selection_invalidated")
					}
				}
			}
			if err != nil {
				if splitDone {
					summaryErr := a.tr.T("ai.commit.mixed_split_ok_squash_failed")
					detailErr := a.tr.Tf("ai.commit.mixed_split_ok_squash_failed_detail", a.localizeRemoteError(err))
					p.StatusErr = detailErr
					p.ToastMsg = summaryErr
					a.pushToast(uikit.ToastWarning, a.tr.T("ai.commit.mixed_split_ok_squash_failed_title")+": "+summaryErr)
					a.RefreshProject(p, true)
				} else {
					p.StatusErr = a.localizeRemoteError(err)
				}
				return
			}
			if p.matchesWCDescFrozen(frozenCommit, msg, frozenVer) {
				p.WCDescDirty = false
				if p.WCAIDraft.Draft != nil && p.WCAIDraft.Draft.CommitID == frozenCommit {
					p.WCAIDraft.clearDraft()
				}
				delete(p.WCAIDraftsByCommit, frozenCommit)
			} else if p.WCAIDraft.Draft != nil {
				p.WCAIDraft.markDraftStale("target_changed")
			}
			toastMsg := a.tr.T("toast.committed")
			p.ToastMsg = toastMsg
			a.pushToast(uikit.ToastSuccess, toastMsg)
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

func (a *App) execUndo(p *ProjectUIState) {
	a.execUndoRedo(p, false)
}

func (a *App) execRedo(p *ProjectUIState) {
	a.execUndoRedo(p, true)
}

type undoRedoPlan struct {
	isRedo         bool
	toastKey       string
	proj           *workspace.Project
	prevOpID       string
	prevWC         *jj.Revision
	prevFile       string
	inWC           bool
	preserveSplit  bool
	wantSplitModel bool
	maxBytes       int64
	ignoreWS       bool
	opsLimit       int
}

type undoRedoOutcome struct {
	err        error
	fastOK     bool
	syncRes    workspace.WorkingCopySyncResult
	targetFile string
	diffRes    jj.DiffResult
	parsed     []editor.FilePatch
	splitModel diffmodel.Model
	hasModel   bool
	diffErr    error
	parseErr   error
}

func (a *App) execUndoRedo(p *ProjectUIState, isRedo bool) {
	// 1. 校验脏草稿、排队单块还原与写入互斥锁，并采集执行前上下文。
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
	plan := a.captureUndoRedoPlan(p, isRedo)
	ctx := p.bgContext()

	// 2. 后台执行撤销/重做；若为工作副本视图的撤销则尝试轻量同步并预取双栏 Diff。
	a.goBG(func() {
		out := runUndoRedoBG(ctx, plan)
		// 3. 回到主线程结束写入锁，原子应用快速结果或回退到全量刷新。
		a.postUI(func() {
			a.applyUndoRedoOutcome(p, plan, out)
		})
	})
}

func (a *App) captureUndoRedoPlan(p *ProjectUIState, isRedo bool) *undoRedoPlan {
	toastKey := "toast.undone"
	if isRedo {
		toastKey = "toast.redone"
	}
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
		p.SplitDiff.ready() && p.SplitDiff.model.FilePath == prevFile &&
		p.DiffResult != nil && p.DiffResult.Path == prevFile && p.DiffErr == ""
	return &undoRedoPlan{
		isRedo:         isRedo,
		toastKey:       toastKey,
		proj:           p.Project,
		prevOpID:       p.OpID,
		prevWC:         prevWC,
		prevFile:       prevFile,
		inWC:           inWC,
		preserveSplit:  preserveSplit,
		wantSplitModel: inWC && wantDiff && p.DiffLayout == editor.DiffSplit,
		maxBytes:       a.cfg.MaxPreviewBytes,
		ignoreWS:       p.DiffIgnoreWhitespace,
		opsLimit:       a.chunkRevertOpsFetchLimit(p),
	}
}

func runUndoRedoBG(ctx context.Context, plan *undoRedoPlan) *undoRedoOutcome {
	client := plan.proj.Client
	out := &undoRedoOutcome{}
	if plan.isRedo {
		out.err = client.Redo(ctx)
	} else {
		out.err = client.Undo(ctx)
	}
	if out.err != nil || plan.isRedo || !plan.inWC || plan.prevWC == nil {
		return out
	}

	res, syncErr := plan.proj.SyncWorkingCopyHead(ctx, false, true, plan.opsLimit)
	if syncErr != nil ||
		res.WorkingCopy == nil ||
		len(res.Operations) < 2 ||
		!strings.HasPrefix(res.Operations[0].Description, "undo: ") ||
		res.Operations[1].ID != plan.prevOpID ||
		!isWCRestoreOpForCommit(res.Operations[1].Description, res.WorkingCopy.CommitID) ||
		!sameWCMetadata(plan.prevWC, res.WorkingCopy) {
		return out
	}

	out.fastOK = true
	out.syncRes = res
	if plan.prevFile != "" {
		for _, f := range res.WCFiles {
			if f.Path == plan.prevFile {
				out.targetFile = plan.prevFile
				break
			}
		}
	}
	if out.targetFile == "" && len(res.WCFiles) > 0 {
		out.targetFile = res.WCFiles[0].Path
	}
	if out.targetFile != "" && plan.wantSplitModel {
		out.diffRes, out.parsed, out.splitModel, out.hasModel, out.diffErr, out.parseErr = fetchSingleFileDiffModel(
			ctx, client, res.OpID, res.WorkingCopy.CommitID, out.targetFile,
			plan.maxBytes, plan.ignoreWS, true, res.WorkingCopy.Parents, true,
		)
	}
	return out
}

func (a *App) applyUndoRedoOutcome(p *ProjectUIState, plan *undoRedoPlan, out *undoRedoOutcome) {
	p.endWrite()
	if a.isProjectClosed(p) {
		return
	}
	if out.err != nil {
		p.StatusErr = a.localizeRemoteError(out.err)
		return
	}
	p.WCDescDirty = false
	msg := a.tr.T(plan.toastKey)
	p.ToastMsg = msg
	a.pushToast(uikit.ToastSuccess, msg)

	if !out.fastOK || p.ActiveView != ViewWorkingCopy {
		a.RefreshProject(p, false)
		return
	}
	a.applyWCRestoreUndoFast(p, plan, out)
}

// applyWCRestoreUndoFast 单帧原子应用 @ restore 撤销结果，避免全量 FetchSnapshot 与 DiffLoading 闪烁。
func (a *App) applyWCRestoreUndoFast(p *ProjectUIState, plan *undoRedoPlan, out *undoRedoOutcome) {
	p.RefreshGen++
	p.DiffGen++
	if out.syncRes.OpID != plan.prevOpID {
		a.clearPartialSelections(p.ID)
	}
	p.OpID = out.syncRes.OpID
	p.clearOpsAbandonBackupIfStale()
	p.WorkingCopy = out.syncRes.WorkingCopy
	for i := range p.Revisions {
		if p.Revisions[i].CurrentWorkingCopy || p.Revisions[i].CommitID == plan.prevWC.CommitID {
			p.Revisions[i] = *out.syncRes.WorkingCopy
			break
		}
	}
	p.GraphRows = jj.BuildGraph(p.Revisions)
	if p.SelectedCommitID != "" && p.SelectedCommitID == plan.prevWC.CommitID {
		p.SelectedCommitID = out.syncRes.WorkingCopy.CommitID
		p.FilesLoadedOpID = ""
	}
	a.mergeSyncedOperations(p, out.syncRes)
	p.WCFiles = out.syncRes.WCFiles
	p.WCFileTreeData = buildFileTree(out.syncRes.WCFiles)
	openAllTreeDirs(ensureSet(&p.WCFileTreeOpen), p.WCFileTreeData)
	p.syncWCCheckboxes(out.syncRes.WCFiles)
	p.syncWCAIDraftAfterSnapshot(a, plan.prevWC.CommitID, plan.prevWC.ChangeID, out.syncRes.OpID)

	if out.targetFile == "" {
		p.WCSelectedFile = ""
		if p.WCSelectedFileSig != nil {
			p.WCSelectedFileSig.Set("")
		}
		p.WCFileSelectedRow = -1
		p.clearLoadedDiff()
		p.Preview.resetContent()
		p.bumpData()
		return
	}
	p.WCSelectedFile = out.targetFile
	if p.WCSelectedFileSig != nil {
		p.WCSelectedFileSig.Set(out.targetFile)
	}
	p.bumpData()
	if !plan.wantSplitModel || p.Preview.Mode != PreviewDiff || p.DiffLayout != editor.DiffSplit {
		a.ensureWorkingCopyDiffSelected(p, out.syncRes.WorkingCopy.CommitID)
		return
	}
	a.applyWCRestoreUndoDiff(p, plan, out)
}

func (a *App) applyWCRestoreUndoDiff(p *ProjectUIState, plan *undoRedoPlan, out *undoRedoOutcome) {
	p.DiffLoading = false
	if out.diffErr != nil {
		p.DiffErr = out.diffErr.Error()
		p.DiffResult = nil
		return
	}
	if out.parseErr != nil {
		p.DiffErr = out.parseErr.Error()
		p.DiffResult = nil
		return
	}
	p.DiffErr = ""
	p.DiffResult = &out.diffRes
	p.diffLoadedKey = diffLoadKey{
		opID:             out.syncRes.OpID,
		afterRev:         out.syncRes.WorkingCopy.CommitID,
		filePath:         out.targetFile,
		ignoreWhitespace: plan.ignoreWS,
	}
	if len(out.parsed) == 0 {
		p.DiffState.SetPatch(editor.FilePatch{})
		p.SplitDiff.reset()
		p.resetDiffAnnotations()
		return
	}
	p.DiffState.SetPatch(out.parsed[0])
	p.DiffAnnotations.source = diffAnnotationSource{
		opID:     out.syncRes.OpID,
		afterRev: out.syncRes.WorkingCopy.CommitID,
		patch:    out.parsed[0],
	}
	keepView := plan.preserveSplit && out.targetFile == plan.prevFile
	if out.hasModel {
		if keepView {
			p.SplitDiff.updateModelPreservingView(out.splitModel, nil)
		} else {
			p.SplitDiff.setModel(out.splitModel)
		}
	} else {
		p.SplitDiff.reset()
	}
	if keepView && p.DiffAnnotations.shown {
		a.refreshDiffAnnotationsSilent(p)
	} else if !keepView {
		p.resetDiffAnnotations()
	}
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

func (a *App) execDuplicate(p *ProjectUIState, commitID, destMode, destRev string) {
	if commitID == "" {
		return
	}
	revision := p.changeTarget(commitID)
	a.runWriteOp(p, "toast.duplicated", func(ctx context.Context, client *jj.Client) error {
		return client.Duplicate(ctx, revision, destMode, destRev)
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

func (a *App) execParallelize(p *ProjectUIState, ids []string) {
	a.runWriteOpInternal(p, "toast.parallelized", false, func(ctx context.Context, client *jj.Client) error {
		return client.Parallelize(ctx, ids)
	})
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

func (a *App) execGitInitColocate(dir string) {
	a.globalLoading = true
	a.globalBusyMsg = a.tr.T("status.loading")
	a.globalErr = ""
	a.bumpStatus()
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
			a.bumpStatus()
			a.activateRepo(dir)
		})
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

// --- AI 描述草稿生命周期（供 T6/T7 直接对接） ---

func cloneAIConfig(cfg config.AIConfig) config.AIConfig {
	if cfg.CredentialRef != nil {
		ref := *cfg.CredentialRef
		cfg.CredentialRef = &ref
	}
	return cfg
}

func (a *App) onProjectWriteStarted(p *ProjectUIState) {
	if p == nil {
		return
	}
	p.pauseWCAIForWrite()
	if a.aiPreview.Open && a.aiPreview.ProjectID == p.ID && a.aiPreview.TargetKind == aiTargetWorkingCopy {
		a.aiPreview.markStale("stale_draft")
	}
}

func (a *App) onWCSelectionChanged(p *ProjectUIState) {
	if p == nil {
		return
	}
	if p.WCAIDraft.isBusy() {
		p.WCAIDraft.cancelActive()
	}
	if p.WCAIDraft.Draft != nil {
		if p.WCSelectionMode == WCSelectionInvalidated {
			p.WCAIDraft.markDraftStale("selection_invalidated")
		}
		p.WCAIDraft.markDraftScopeChanged()
	}
	if a.aiPreview.Open && a.aiPreview.ProjectID == p.ID && a.aiPreview.TargetKind == aiTargetWorkingCopy {
		if p.WCSelectionMode == WCSelectionInvalidated {
			a.aiPreview.markStale("selection_invalidated")
		} else {
			a.aiPreview.markStale("scope_changed")
		}
	}
}

func (a *App) startWCAIGenerate(p *ProjectUIState) {
	a.startAIGenerate(p, aiTargetWorkingCopy, false)
}

func (a *App) openWCAIPreview(p *ProjectUIState) {
	a.startAIGenerate(p, aiTargetWorkingCopy, true)
}

func (a *App) startDescribeAIGenerate(p *ProjectUIState) {
	a.startAIGenerate(p, aiTargetDescribeDialog, false)
}

func (a *App) openDescribeAIPreview(p *ProjectUIState) {
	a.startAIGenerate(p, aiTargetDescribeDialog, true)
}

func (a *App) openAIPreview(p *ProjectUIState, target aiTargetKind) {
	a.startAIGenerate(p, target, true)
}

func (a *App) cancelWCAIGenerate(p *ProjectUIState) {
	if p != nil {
		p.WCAIDraft.cancelActive()
	}
	if a.aiPreview.Open && a.aiPreview.TargetKind == aiTargetWorkingCopy && (p == nil || a.aiPreview.ProjectID == p.ID) {
		a.aiPreview.clear()
	}
	if p != nil {
		p.bumpData()
	}
}

func (a *App) cancelDescribeAIGenerate() {
	a.describeAIDraft.cancelActive()
	if a.aiPreview.Open && a.aiPreview.TargetKind == aiTargetDescribeDialog {
		a.aiPreview.clear()
	}
	bumpSignal(&a.describeDlg.revSig)
}

func (a *App) closeAIPreview() {
	target := a.aiPreview.TargetKind
	projID := a.aiPreview.ProjectID
	gen := a.aiPreview.Gen
	a.aiPreview.clear()
	if target == aiTargetDescribeDialog {
		if a.describeAIDraft.isCurrent(gen) && a.describeAIDraft.Phase == aiPhasePreview {
			a.describeAIDraft.cancelActive()
		}
		bumpSignal(&a.describeDlg.revSig)
		return
	}
	if p := a.projects[projID]; p != nil {
		if p.WCAIDraft.isCurrent(gen) && p.WCAIDraft.Phase == aiPhasePreview {
			p.WCAIDraft.cancelActive()
		}
		p.bumpData()
	}
}

func (a *App) revertWCAIDraft(p *ProjectUIState) bool {
	if p == nil {
		return false
	}
	prev, origDirty, ok := p.WCAIDraft.revertDraft()
	if !ok {
		return false
	}
	dirty := origDirty
	if p.WorkingCopy != nil && prev != strings.TrimRight(p.WorkingCopy.Description, "\r\n") {
		dirty = true
	}
	p.setWCDescText(prev, dirty)
	if p.WorkingCopy != nil {
		delete(p.WCAIDraftsByCommit, p.WorkingCopy.CommitID)
	}
	a.pushToast(uikit.ToastInfo, a.tr.T("ai.action.reverted"))
	p.bumpData()
	return true
}

func (a *App) revertDescribeAIDraft() bool {
	prev, _, ok := a.describeAIDraft.revertDraft()
	if !ok {
		return false
	}
	a.describeDlg.Message = prev
	if a.describeDlg.msgSig != nil {
		a.describeDlg.msgSig.Set(prev)
	}
	a.describeDescVer++
	a.pushToast(uikit.ToastInfo, a.tr.T("ai.action.reverted"))
	bumpSignal(&a.describeDlg.revSig)
	return true
}

type aiJobSnapshot struct {
	targetKind   aiTargetKind
	projectID    string
	opID         string
	commitID     string
	changeID     string
	wcSelVer     uint64
	scope        jj.ChangeScope
	scopeKey     string
	cfgAI        config.AIConfig
	cfgVer       uint64
	describeInst uint64
	sessionSnap  aiSessionCredential
	store        secret.Store
	collector    *jj.ChangeCollector
	lang         string
	httpClient   *http.Client
	parentCtx    context.Context
	previewOnly  bool
}

func (a *App) draftStateFor(p *ProjectUIState, target aiTargetKind) *aiDraftState {
	if target == aiTargetDescribeDialog {
		return &a.describeAIDraft
	}
	if p == nil {
		return nil
	}
	return &p.WCAIDraft
}

func (a *App) bumpDraftUI(p *ProjectUIState, target aiTargetKind) {
	if target == aiTargetDescribeDialog {
		bumpSignal(&a.describeDlg.revSig)
		return
	}
	if p != nil {
		p.bumpData()
	}
}

func (a *App) startAIGenerate(p *ProjectUIState, target aiTargetKind, previewOnly bool) {
	st := a.draftStateFor(p, target)
	if p == nil || p.Project == nil || st == nil {
		return
	}
	if a.isConfigUnknown() {
		st.ErrorText = a.tr.T("ai.err.config_unknown")
		a.bumpDraftUI(p, target)
		return
	}
	if !a.cfg.EffectiveAI().Enabled {
		st.ErrorText = a.tr.T("ai.err.disabled")
		a.bumpDraftUI(p, target)
		return
	}
	if p.Loading || p.writing || p.guardOps > 0 || p.chunkRevert.active {
		st.PausedBusy = true
		st.ErrorText = a.tr.T("ai.scope.paused_busy")
		a.bumpDraftUI(p, target)
		return
	}
	if p.OpID == "" {
		st.ErrorText = a.tr.T("ai.err.no_changes")
		a.bumpDraftUI(p, target)
		return
	}

	var (
		commitID     string
		changeID     string
		scope        jj.ChangeScope
		wcSelVer     uint64
		describeInst uint64
	)
	if target == aiTargetWorkingCopy {
		if p.WorkingCopy == nil || p.WorkingCopy.CommitID == "" {
			st.ErrorText = a.tr.T("ai.err.no_changes")
			a.bumpDraftUI(p, target)
			return
		}
		commitID = p.WorkingCopy.CommitID
		changeID = p.WorkingCopy.ChangeID
		wcSelVer = p.WCSelectionVersion
		frozenScope, _, err := a.wcAISelectionScope(p)
		if err != nil {
			st.ErrorText = aiErrorMessage(a.tr, err)
			st.ErrorKind = err
			a.bumpDraftUI(p, target)
			return
		}
		scope = frozenScope
	} else {
		if !a.describeDlg.Open || a.describeDlgCommitID == "" || a.describeDlgProjectID != p.ID {
			st.ErrorText = a.tr.T("ai.err.no_changes")
			a.bumpDraftUI(p, target)
			return
		}
		// Describe 弹窗严格按 All 范围采集，与工作副本勾选完全隔离。
		commitID = a.describeDlgCommitID
		changeID = a.describeDlgChangeID
		describeInst = a.describeDlgInstID
		scope = jj.ChangeScope{Mode: jj.ChangeScopeAll}
	}

	cfgVer := a.currentAIConfigVersion()
	if previewOnly {
		a.aiPreview.clear()
	}
	jobCtx, cancel := context.WithCancel(p.bgContext())
	gen := st.beginPrepare(cfgVer, time.Now(), cancel)
	a.bumpDraftUI(p, target)

	job := aiJobSnapshot{
		targetKind:   target,
		projectID:    p.ID,
		opID:         p.OpID,
		commitID:     commitID,
		changeID:     changeID,
		wcSelVer:     wcSelVer,
		scope:        scope,
		scopeKey:     aiScopeSummaryKey(scope),
		cfgAI:        cloneAIConfig(a.cfg.EffectiveAI()),
		cfgVer:       cfgVer,
		describeInst: describeInst,
		sessionSnap:  a.sessionForAIProfile(a.cfg.AIProfileID),
		store:        a.configStore(),
		collector:    p.Project.Client.NewChangeCollector(jj.ChangeCollectorOptions{}),
		lang:         a.tr.Locale(),
		httpClient:   a.aiHTTPClient,
		parentCtx:    jobCtx,
		previewOnly:  previewOnly,
	}

	a.goBG(func() {
		cred, err := resolveAICredential(job.parentCtx, job.cfgAI, &job.sessionSnap, job.store, aiCredentialResolveOptions{
			Policy: secret.InteractionAllow,
		})
		if err != nil {
			a.postUI(func() {
				a.finishAIGenerateError(p, job, gen, err)
			})
			return
		}
		prep, err := prepareAIDescription(job.parentCtx, job.collector, aiPrepareParams{
			OpID:          job.opID,
			CommitID:      job.commitID,
			Scope:         job.scope,
			Config:        job.cfgAI,
			Language:      job.lang,
			CurrentAPIKey: cred.APIKey,
		})
		if err != nil {
			a.postUI(func() {
				a.finishAIGenerateError(p, job, gen, err)
			})
			return
		}
		if job.previewOnly {
			cred.APIKey = ""
			job.sessionSnap.clear()
			a.postUI(func() {
				a.finishAIPreviewReady(p, job, gen, prep)
			})
			return
		}

		// 在 UI 线程校验目标与范围未漂移后再派发 HTTP 请求，避免阻塞等待 postUI 引起死锁。
		a.postUI(func() {
			if !a.enterAIGeneratePhase(p, job, gen) {
				cancel()
				return
			}
			a.goBG(func() {
				defer func() { cred.APIKey = "" }()
				client, err := newAIClientFromConfig(job.cfgAI, cred, job.httpClient)
				if err != nil {
					a.postUI(func() {
						a.finishAIGenerateError(p, job, gen, err)
					})
					return
				}
				reqCtx, reqCancel := withAIRequestTimeout(job.parentCtx, job.cfgAI.TimeoutSec)
				defer reqCancel()
				resp, err := client.GenerateDescription(reqCtx, prep.Request)
				if err != nil {
					a.postUI(func() {
						a.finishAIGenerateError(p, job, gen, err)
					})
					return
				}
				a.postUI(func() {
					a.finishAIGenerateSuccess(p, job, gen, prep, resp)
				})
			})
		})
	})
}

func (a *App) validateAIJobCurrent(p *ProjectUIState, job aiJobSnapshot, gen uint64) bool {
	if a.isProjectClosed(p) {
		return false
	}
	st := a.draftStateFor(p, job.targetKind)
	if st == nil || !st.isCurrent(gen) {
		return false
	}
	if a.currentAIConfigVersion() != job.cfgVer {
		st.cancelActive()
		a.bumpDraftUI(p, job.targetKind)
		return false
	}
	if p.Loading || p.writing || p.guardOps > 0 || p.chunkRevert.active {
		st.cancelActive()
		st.PausedBusy = true
		a.bumpDraftUI(p, job.targetKind)
		return false
	}
	if job.targetKind == aiTargetWorkingCopy {
		if p.WorkingCopy == nil || p.WorkingCopy.CommitID != job.commitID || p.OpID != job.opID {
			st.cancelActive()
			a.bumpDraftUI(p, job.targetKind)
			return false
		}
		if p.WCSelectionMode == WCSelectionInvalidated || p.WCSelectionVersion != job.wcSelVer {
			st.cancelActive()
			a.bumpDraftUI(p, job.targetKind)
			return false
		}
	} else {
		if !a.describeDlg.Open || a.describeDlgInstID != job.describeInst ||
			a.describeDlgProjectID != job.projectID || a.describeDlgCommitID != job.commitID {
			st.cancelActive()
			a.bumpDraftUI(p, job.targetKind)
			return false
		}
	}
	return true
}

func (a *App) enterAIGeneratePhase(p *ProjectUIState, job aiJobSnapshot, gen uint64) bool {
	if !a.validateAIJobCurrent(p, job, gen) {
		return false
	}
	st := a.draftStateFor(p, job.targetKind)
	// 传入 nil 复用原 cancelFunc，避免先取消自身 context 再开始 HTTP 请求。
	if !st.beginGenerate(gen, time.Now(), nil) {
		return false
	}
	a.bumpDraftUI(p, job.targetKind)
	return true
}

func (a *App) finishAIPreviewReady(p *ProjectUIState, job aiJobSnapshot, gen uint64, prep aiPrepareResult) {
	if !a.validateAIJobCurrent(p, job, gen) {
		return
	}
	st := a.draftStateFor(p, job.targetKind)
	if !st.enterPreview(gen) {
		return
	}
	a.aiPreview.openPreview(aiPreviewState{
		Gen:                gen,
		TargetKind:         job.targetKind,
		ProjectID:          job.projectID,
		OpID:               job.opID,
		CommitID:           job.commitID,
		ChangeID:           job.changeID,
		WCSelectionVersion: job.wcSelVer,
		ScopeMode:          prep.Scope,
		ScopeKey:           job.scopeKey,
		ConfigVersion:      job.cfgVer,
		Protocol:           prep.Target.Protocol,
		Endpoint:           prep.Target.CanonicalURL,
		EndpointHost:       prep.Target.EndpointHost,
		Model:              prep.Request.Model,
		TargetDigest:       prep.Target.TargetDigest,
		MaxDiffBytes:       job.cfgAI.MaxDiffBytes,
		Request:            prep.Request,
	})
	a.bumpDraftUI(p, job.targetKind)
}

func (a *App) confirmAIPreviewSend() {
	if a.isConfigUnknown() {
		a.aiPreview.markStale("config_changed")
		a.bumpStatus()
		return
	}
	if !a.aiPreview.canSend() {
		return
	}
	snap := a.aiPreview
	p := a.projects[snap.ProjectID]
	st := a.draftStateFor(p, snap.TargetKind)
	if a.isProjectClosed(p) || st == nil {
		a.aiPreview.clear()
		return
	}
	if a.currentAIConfigVersion() != snap.ConfigVersion {
		a.aiPreview.markStale("config_changed")
		a.bumpDraftUI(p, snap.TargetKind)
		return
	}
	if p.Loading || p.writing || p.guardOps > 0 || p.chunkRevert.active {
		a.aiPreview.markStale("stale_draft")
		st.PausedBusy = true
		a.bumpDraftUI(p, snap.TargetKind)
		return
	}

	var describeInst uint64
	if snap.TargetKind == aiTargetWorkingCopy {
		scope, _, err := a.wcAISelectionScope(p)
		if err != nil || p.WorkingCopy == nil || !snap.matchesTarget(p.ID, p.OpID, p.WorkingCopy.CommitID, p.WCSelectionVersion, aiScopeSummaryKey(scope), a.currentAIConfigVersion()) {
			a.aiPreview.markStale("selection_invalidated")
			a.bumpDraftUI(p, snap.TargetKind)
			return
		}
	} else {
		if !a.describeDlg.Open || a.describeDlgProjectID != snap.ProjectID || a.describeDlgCommitID != snap.CommitID {
			a.aiPreview.markStale("target_changed")
			a.bumpDraftUI(p, snap.TargetKind)
			return
		}
		describeInst = a.describeDlgInstID
	}

	req := snap.Request
	a.aiPreview.clear()

	cfgAI := cloneAIConfig(a.cfg.EffectiveAI())
	jobCtx, cancel := context.WithCancel(p.bgContext())
	gen := snap.Gen
	if !st.isCurrent(gen) || !st.beginGenerate(gen, time.Now(), cancel) {
		cancel()
		return
	}
	a.bumpDraftUI(p, snap.TargetKind)

	job := aiJobSnapshot{
		targetKind:   snap.TargetKind,
		projectID:    snap.ProjectID,
		opID:         snap.OpID,
		commitID:     snap.CommitID,
		changeID:     snap.ChangeID,
		wcSelVer:     snap.WCSelectionVersion,
		scopeKey:     snap.ScopeKey,
		cfgAI:        cfgAI,
		cfgVer:       snap.ConfigVersion,
		describeInst: describeInst,
		sessionSnap:  a.sessionForAIProfile(a.cfg.AIProfileID),
		store:        a.configStore(),
		httpClient:   a.aiHTTPClient,
		parentCtx:    jobCtx,
	}
	prep := aiPrepareResult{
		Request: req,
		Target: aiTargetInfo{
			Protocol:     snap.Protocol,
			CanonicalURL: snap.Endpoint,
			EndpointHost: snap.EndpointHost,
			TargetDigest: snap.TargetDigest,
		},
		OpID:   snap.OpID,
		Commit: snap.CommitID,
		Scope:  snap.ScopeMode,
	}

	a.goBG(func() {
		cred, err := resolveAICredential(job.parentCtx, job.cfgAI, &job.sessionSnap, job.store, aiCredentialResolveOptions{Policy: secret.InteractionAllow})
		if err != nil {
			a.postUI(func() { a.finishAIGenerateError(p, job, gen, err) })
			return
		}
		defer func() { cred.APIKey = "" }()
		client, err := newAIClientFromConfig(job.cfgAI, cred, job.httpClient)
		if err != nil {
			a.postUI(func() {
				a.finishAIGenerateError(p, job, gen, err)
			})
			return
		}
		reqCtx, reqCancel := withAIRequestTimeout(job.parentCtx, job.cfgAI.TimeoutSec)
		defer reqCancel()
		resp, err := client.GenerateDescription(reqCtx, req)
		if err != nil {
			a.postUI(func() {
				a.finishAIGenerateError(p, job, gen, err)
			})
			return
		}
		a.postUI(func() {
			a.finishAIGenerateSuccess(p, job, gen, prep, resp)
		})
	})
}

func (a *App) finishAIGenerateError(p *ProjectUIState, job aiJobSnapshot, gen uint64, err error) {
	if a.isProjectClosed(p) {
		return
	}
	st := a.draftStateFor(p, job.targetKind)
	if st == nil || !st.isCurrent(gen) {
		return
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, ai.ErrCanceled) || errors.Is(err, secret.ErrCanceled) {
		st.cancelActive()
		a.bumpDraftUI(p, job.targetKind)
		return
	}
	st.failJob(gen, err, ai.StatusCodeOf(err), aiErrorMessage(a.tr, err))
	a.bumpDraftUI(p, job.targetKind)
}

func (a *App) finishAIGenerateSuccess(p *ProjectUIState, job aiJobSnapshot, gen uint64, prep aiPrepareResult, resp ai.GenerateResponse) {
	if !a.validateAIJobCurrent(p, job, gen) {
		return
	}
	st := a.draftStateFor(p, job.targetKind)
	var prevText string
	var origDirty bool
	if job.targetKind == aiTargetWorkingCopy {
		prevText = p.currentWCDescText()
		origDirty = p.WCDescDirty
	} else {
		if a.describeDlg.msgSig != nil {
			prevText = a.describeDlg.msgSig.Peek()
		} else {
			prevText = a.describeDlg.Message
		}
	}
	now := time.Now()
	draft := aiStoredDraft{
		TargetKind:         job.targetKind,
		ProjectID:          job.projectID,
		ChangeID:           job.changeID,
		CommitID:           job.commitID,
		OpID:               job.opID,
		ScopeMode:          prep.Scope,
		WCSelectionVersion: job.wcSelVer,
		ScopeKey:           job.scopeKey,
		Text:               resp.Description,
		PreviousText:       prevText,
		HadPrevious:        prevText != "",
		OriginalDirty:      origDirty,
		Stats:              resp.Stats,
		SummaryOnly:        resp.Stats.SummaryOnly,
		Model:              resp.Model,
		EndpointHost:       prep.Target.EndpointHost,
		GeneratedAt:        now,
	}
	if !st.completeGenerate(gen, draft, now) {
		return
	}
	if job.targetKind == aiTargetWorkingCopy {
		p.setWCDescText(resp.Description, true)
		p.parkWCAIDraft(job.commitID)
	} else {
		a.describeDlg.Message = resp.Description
		if a.describeDlg.msgSig != nil {
			a.describeDlg.msgSig.Set(resp.Description)
		}
		a.describeDescVer++
	}
	a.bumpDraftUI(p, job.targetKind)
}
