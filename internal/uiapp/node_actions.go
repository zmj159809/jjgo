package uiapp

import (
	"context"
	"fmt"
	"jjgo/internal/jj"
)

func (a *App) promptRebaseHere(p *ProjectUIState, rev jj.Revision) {
	a.promptNodeAction(p, rev, jj.RebaseHere, "node.rebase")
}

func hasNodeActionDraft(p *ProjectUIState) bool {
	for _, doc := range p.FileDocuments {
		if doc != nil && doc.Editor.Buffer != nil && doc.Editor.Buffer.Modified() {
			return true
		}
	}
	return p.ConflictUI.busy || p.ConflictUI.doc.dirty()
}
func (a *App) promptNodeAction(p *ProjectUIState, rev jj.Revision, action jj.NodeAction, key string) {
	if p == nil || p.Project == nil || p.Loading || p.WorkingCopy == nil || p.WorkingCopy.Immutable || p.WorkingCopy.Root {
		return
	}
	wc, target := p.WorkingCopy.CommitID, rev.CommitID
	args, err := action.Args(wc, target)
	if err != nil {
		return
	}
	if hasNodeActionDraft(p) {
		p.StatusErr = a.tr.T("node.dirty")
		return
	}
	stale := a.tr.T("node.changed")
	a.confirmDlg = ConfirmDialogState{Open: true, Title: a.tr.T(key), Message: a.tr.T(key + ".warn"), Affected: []string{a.tr.Tf("node.wc", wc), a.tr.Tf("node.selected", target)}, CommandPreview: jj.FormatCommandPreview(args...), OnConfirm: func() {
		if a.activeProject() != p || p.WorkingCopy == nil || p.WorkingCopy.CommitID != wc || p.WorkingCopy.Immutable || p.Loading {
			a.setError(stale)
			return
		}
		if hasNodeActionDraft(p) {
			p.StatusErr = a.tr.T("node.dirty")
			return
		}
		a.runWriteOp(p, "", func(ctx context.Context, c *jj.Client) error {
			if err := c.ApplyNodeAction(ctx, action, wc, target); err != nil {
				return fmt.Errorf("%s: %w", stale, err)
			}
			return nil
		})
	}}
}
