package uiapp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"jjgo/internal/jj"
)

func (a *App) jumpToCommit(p *ProjectUIState, commitID, revsetFallback string) {
	if p == nil {
		return
	}
	if commitID != "" {
		p.setActiveViewValue(ViewLog)
		p.ReviewFilter = ""
		if p.ReviewFilterSig != nil {
			p.ReviewFilterSig.Set("")
		}
		for i, r := range p.Revisions {
			if r.CommitID == commitID {
				a.onSelectLogRevision(p, i, r)
				return
			}
		}
	}
	if revsetFallback != "" {
		p.setActiveViewValue(ViewLog)
		p.RevsetPreset = ""
		p.TrackedGraphBookmarks = nil
		p.RevsetQuery = revsetFallback
		p.LogSearchText, p.LogSearchRegex = revsetFallback, false
		p.SelectedCommitID = commitID
		p.syncLogSignals()
		p.bumpData()
		a.RefreshLogOnly(p)
	}
}

func (a *App) openDescribeDialog(p *ProjectUIState, rev jj.Revision) {
	if p == nil {
		return
	}
	a.beginDescribeDialogInstance(p.ID, rev.CommitID, rev.DisplayChangeID())
	a.setDescribeDialog(DescribeDialogState{
		Open:      true,
		ProjectID: p.ID,
		CommitID:  rev.CommitID,
		ChangeID:  rev.DisplayChangeID(),
		Message:   strings.TrimRight(rev.Description, "\r\n"),
	})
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
	a.openConfirmDialog(ConfirmDialogState{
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
	})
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
	a.openConfirmDialog(ConfirmDialogState{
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
	})
}

func (a *App) promptBookmarkDelete(p *ProjectUIState, bm jj.Bookmark) {
	if p == nil {
		return
	}
	a.openConfirmDialog(ConfirmDialogState{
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
	})
}

func (a *App) promptBookmarkForget(p *ProjectUIState, bm jj.Bookmark) {
	if p == nil {
		return
	}
	a.openConfirmDialog(ConfirmDialogState{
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
	})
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
	a.openConfirmDialog(ConfirmDialogState{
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
	a.openConfirmDialog(ConfirmDialogState{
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
	})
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
	a.openConfirmDialog(ConfirmDialogState{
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
	})
}
