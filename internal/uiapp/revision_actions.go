package uiapp

import (
	"context"
	"errors"
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/jj"
	"jjgo/internal/uikit"
)

// 横幅选择精确的 commit ID，而非存在歧义的 change ID。当同一个 change
// 存在超过两个版本时，独立循环切换候选。
func (a *App) renderDivergentBanner(p *ProjectUIState) {
	c := ui.Current()
	if len(p.Divergent) < 2 {
		return
	}
	keep := p.Divergent[p.DivergentIndex%len(p.Divergent)]
	var peers []jj.Revision
	for _, r := range p.Divergent {
		if r.ChangeID == keep.ChangeID && r.CommitID != keep.CommitID {
			peers = append(peers, r)
		}
	}
	if len(peers) == 0 {
		return
	}
	drop := peers[p.DivergentPeer%len(peers)]
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("divergent-banner").Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(t.Space(1)), s.Padding(t.Space(1))).Children(func() {
		uikit.Badge(a.tr.T("badge.divergent"), uikit.BadgeOptions{Tone: uikit.BadgeWarning})
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		uikit.Button(c.Key("div-keep-choice"), a.tr.Tf("div.keep", keep.DisplayChangeID()), uikit.ButtonOutline).OnClick(func() { p.DivergentIndex = (p.DivergentIndex + 1) % len(p.Divergent); p.DivergentPeer = 0 })
		uikit.Button(c.Key("div-drop-choice"), a.tr.Tf("div.peer", drop.DisplayChangeID()), uikit.ButtonOutline).Disabled(len(peers) == 1).OnClick(func() { p.DivergentPeer = (p.DivergentPeer + 1) % len(peers) })
		uikit.Button(c.Key("div-compare"), a.tr.T("div.compare"), uikit.ButtonOutline).OnClick(func() { a.openCompare(p, keep.CommitID, drop.CommitID) })
		uikit.Button(c.Key("div-abandon"), a.tr.T("div.drop"), uikit.ButtonOutline).Disabled(p.Loading || drop.Immutable || drop.Root).OnClick(func() { a.confirmDiscardFork(p, keep, drop) })
	})
}

func (a *App) confirmDiscardFork(p *ProjectUIState, keep, drop jj.Revision) {
	if keep.CommitID == drop.CommitID || keep.ChangeID != drop.ChangeID || !keep.Divergent || !drop.Divergent || drop.Immutable || drop.Root {
		return
	}
	target := fmt.Sprintf("exactly(commit_id(%s) & change_id(%s) & divergent() & visible(), 1)", drop.CommitID, keep.ChangeID)
	op := p.OpID
	stale := a.tr.T("div.stale")
	a.confirmDlg = ConfirmDialogState{Open: true, ProjectID: p.ID, Title: a.tr.T("div.drop"), Message: a.tr.T("dialog.danger.abandon_msg"), Affected: []string{a.tr.Tf("div.keep", keep.DisplayChangeID()) + " — " + keep.Summary(), a.tr.Tf("div.peer", drop.DisplayChangeID()) + " — " + drop.Summary()}, CommandPreview: jj.FormatCommandPreview(jj.AbandonArgs(target)...), OnConfirm: func() {
		if a.projects[p.ID] != p {
			return
		}
		a.runWriteOp(p, "toast.abandoned", func(ctx context.Context, cl *jj.Client) error {
			current, err := cl.CurrentOpID(ctx, true)
			if err != nil {
				return err
			}
			if op != current {
				return errors.New(stale)
			}
			return cl.Abandon(ctx, target)
		})
	}}
}

func (a *App) promptRebaseHere(p *ProjectUIState, rev jj.Revision) {
	a.promptNodeAction(p, rev, jj.RebaseHere, "node.rebase")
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

func hasNodeActionDraft(p *ProjectUIState) bool {
	for _, doc := range p.FileDocuments {
		if doc != nil && doc.Editor.Buffer != nil && doc.Editor.Buffer.Modified() {
			return true
		}
	}
	return p.ConflictUI.busy || p.ConflictUI.doc.dirty()
}
