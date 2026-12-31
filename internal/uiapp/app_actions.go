package uiapp

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/uikit"
	"jjgo/internal/jj"
	"jjgo/internal/uiapp/diffmodel"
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
				a.pushToast(uikit.ToastSuccess, msg)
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
		a.runWriteOpPost(p, "toast.committed", true, func(ctx context.Context, client *jj.Client) error {
			return client.Commit(ctx, msg, paths...)
		}, func(err error) {
			if err == nil && !a.isProjectClosed(p) {
				a.resetWCSelectionForNewCommit(p)
			}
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
				if err == nil {
					a.resetWCSelectionForNewCommit(p)
				} else {
					a.clearPartialSelectionsForCommit(p.ID)
					a.invalidateWCSelection(p)
				}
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
