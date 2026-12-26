package uiapp

import (
	"context"
	"fmt"

	"jjgo/internal/jj"
)

func (a *App) promptFix(p *ProjectUIState, rev jj.Revision) {
	if p == nil || rev.CommitID == "" || rev.Immutable || rev.Root || a.blockIfDirtyDraft(p) {
		return
	}
	args, err := jj.FixArgs(rev.CommitID)
	if err != nil {
		p.StatusErr = err.Error()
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
		Title:          a.tr.T("dialog.fix.title"),
		Message:        a.tr.T("dialog.fix.msg"),
		Affected:       []string{target},
		CommandPreview: jj.FormatCommandPreview(args...),
		OnConfirm: func() {
			if a.projects[p.ID] != p || a.blockIfDirtyDraft(p) {
				return
			}
			a.runWriteOpInternal(p, "toast.fixed", true, func(ctx context.Context, client *jj.Client) error {
				return client.Fix(ctx, rev.CommitID)
			})
		},
	}
}

func (a *App) promptRevert(p *ProjectUIState, rev jj.Revision) {
	if p == nil || rev.CommitID == "" || rev.Root || a.blockIfDirtyDraft(p) {
		return
	}
	args, err := jj.RevertArgs(rev.CommitID, "@")
	if err != nil {
		p.StatusErr = err.Error()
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
		Title:          a.tr.T("dialog.revert.title"),
		Message:        a.tr.T("dialog.revert.msg"),
		Affected:       []string{target},
		CommandPreview: jj.FormatCommandPreview(args...),
		OnConfirm: func() {
			if a.projects[p.ID] != p || a.blockIfDirtyDraft(p) {
				return
			}
			a.runWriteOpInternal(p, "toast.reverted", true, func(ctx context.Context, client *jj.Client) error {
				return client.Revert(ctx, rev.CommitID, "@")
			})
		},
	}
}
