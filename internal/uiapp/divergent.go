package uiapp

import (
	"context"
	"errors"
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"jjgo/internal/jj"
)

// The banner chooses exact commit IDs, not the ambiguous change ID. Cycle
// candidates independently when more than two versions of a change exist.
func (a *App) renderDivergentBanner(c *ui.Context, p *ProjectUIState) {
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
	ui.Row(c.Key("divergent-banner")).FillWidth().AlignItems(ui.Center).Wrap().Gap(t.Space(1)).Padding(t.Space(1)).Children(func() {
		components.Badge(c, a.tr.T("badge.divergent"), components.BadgeOptions{Tone: components.BadgeWarning})
		components.Button(c.Key("div-keep-choice"), a.tr.Tf("div.keep", keep.DisplayChangeID(), keep.ShortCommitID()), components.ButtonOutline).OnClick(func() { p.DivergentIndex = (p.DivergentIndex + 1) % len(p.Divergent); p.DivergentPeer = 0 })
		components.Button(c.Key("div-drop-choice"), a.tr.Tf("div.peer", drop.DisplayChangeID(), drop.ShortCommitID()), components.ButtonOutline).Disabled(len(peers) == 1).OnClick(func() { p.DivergentPeer = (p.DivergentPeer + 1) % len(peers) })
		components.Button(c.Key("div-compare"), a.tr.T("div.compare"), components.ButtonOutline).OnClick(func() { a.openCompare(p, keep.CommitID, drop.CommitID) })
		components.Button(c.Key("div-abandon"), a.tr.T("div.drop"), components.ButtonOutline).Disabled(p.Loading || drop.Immutable || drop.Root).OnClick(func() { a.confirmDiscardFork(p, keep, drop) })
	})
}

func (a *App) confirmDiscardFork(p *ProjectUIState, keep, drop jj.Revision) {
	if keep.CommitID == drop.CommitID || keep.ChangeID != drop.ChangeID || !keep.Divergent || !drop.Divergent || drop.Immutable || drop.Root {
		return
	}
	target := fmt.Sprintf("exactly(commit_id(%s) & change_id(%s) & divergent() & visible(), 1)", drop.CommitID, keep.ChangeID)
	op := p.OpID
	stale := a.tr.T("div.stale")
	a.confirmDlg = ConfirmDialogState{Open: true, ProjectID: p.ID, Title: a.tr.T("div.drop"), Message: a.tr.T("dialog.danger.abandon_msg"), Affected: []string{a.tr.Tf("div.keep", keep.DisplayChangeID(), keep.ShortCommitID()) + " — " + keep.Summary(), a.tr.Tf("div.peer", drop.DisplayChangeID(), drop.ShortCommitID()) + " — " + drop.Summary()}, CommandPreview: jj.FormatCommandPreview(jj.AbandonArgs(target)...), OnConfirm: func() {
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
