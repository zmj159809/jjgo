package uiapp

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/oneo-me/onevra/source/components"
	"jjgo/internal/jj"
)

type partialDialog struct {
	open      bool
	projectID string
	change    jj.PartialChange
	canSquash bool
	excerpts  []string
}

func partialRevision(p *ProjectUIState, rev, path string) *jj.Revision {
	source := p.DiffAnnotations.source
	if p.Project == nil || p.OpID == "" || source.opID != p.OpID || source.beforeRev != "" ||
		source.afterRev != rev || !jj.SupportsPartialChange(path, source.patch) {
		return nil
	}
	r := p.findRevisionByCommitID(rev)
	if r == nil && p.WorkingCopy != nil && p.WorkingCopy.CommitID == rev {
		r = p.WorkingCopy
	}
	if r == nil || r.Root || r.Immutable || r.Conflict {
		return nil
	}
	return r
}

func (a *App) openPartialDialog(p *ProjectUIState, commitID, path string) {
	rev := partialRevision(p, commitID, path)
	if rev == nil || p.Loading || a.blockPartialDraft(p) {
		return
	}
	patch := p.DiffAnnotations.source.patch
	dlg := partialDialog{
		open:      true,
		projectID: p.ID,
		change:    jj.PartialChange{OpID: p.OpID, CommitID: commitID, Path: path, Patch: patch, Selected: make([]bool, len(patch.Hunks))},
		excerpts:  make([]string, len(patch.Hunks)),
	}
	if len(rev.Parents) == 1 && strings.Trim(rev.Parents[0], "0") != "" {
		parent := p.findRevisionByCommitID(rev.Parents[0])
		dlg.canSquash = parent == nil || !parent.Immutable
	}
	for i, hunk := range patch.Hunks {
		dlg.excerpts[i] = partialHunkExcerpt(hunk)
	}
	a.partialDlg = dlg
}

func (a *App) blockPartialDraft(p *ProjectUIState) bool {
	if p.WCDescDirty {
		p.StatusErr = a.tr.T("partial.draft")
		return true
	}
	return a.blockIfDirtyDraft(p)
}

func partialHunkExcerpt(hunk editor.PatchHunk) string {
	var lines []string
	for _, line := range hunk.Lines {
		if strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-") {
			if len(lines) == 8 {
				lines = append(lines, "…")
				break
			}
			lines = append(lines, truncateRunes(line, 180))
		}
	}
	return strings.Join(lines, "\n")
}

func (a *App) renderPartialDialog(c *ui.Context) {
	s := &a.partialDlg
	if !s.open {
		return
	}
	p := a.dialogProject(s.projectID, &s.open)
	if p == nil {
		return
	}
	t := c.Theme()
	components.Dialog(c.Key("partial-diff"), &s.open, components.DialogOptions{
		Label: a.tr.T("partial.title"),
	}, func(panel ui.Element) {
		panel.Width(710)
		components.Text(c, a.tr.T("partial.title")).Bold()
		components.Text(c, s.change.Path).Font(a.theme.MonoFont.Family).SingleLine().Ellipsis("…")
		ui.Scroll(c.Key("partial-hunks")).FillWidth().MaxHeight(285).Gap(t.Space(1)).Children(func() {
			for i, hunk := range s.change.Patch.Hunks {
				ui.Column(c.Key(fmt.Sprintf("partial-hunk-%d", i))).FillWidth().Padding(t.Space(1)).Border(1, t.Border).Children(func() {
					label := a.tr.Tf("partial.range", hunk.OldStart, hunk.NewStart)
					components.Checkbox(c, &s.change.Selected[i], label)
					components.Text(c, s.excerpts[i]).Font(a.theme.MonoFont.Family).FontSize(12)
				})
			}
		})
		components.TextBox(c.Key("partial-message"), &s.change.Message, components.TextBoxOptions{}).
			FillWidth().Placeholder(a.tr.T("partial.message"))
		stale := p.OpID != s.change.OpID
		if stale {
			components.Text(c, a.tr.T("partial.stale")).TextColor(t.Danger)
		}
		disabled := stale || p.Loading || !slices.Contains(s.change.Selected, true)
		ui.Row(c).FillWidth().Wrap().Justify(ui.End).Gap(t.Space(1)).Children(func() {
			components.Button(c.Key("partial-cancel"), a.tr.T("dialog.cancel"), components.ButtonSecondary).
				OnClick(func() { s.open = false })
			components.Button(c.Key("partial-restore"), a.tr.T("partial.restore"), components.ButtonOutline).
				Disabled(disabled).OnClick(func() { a.execPartialDialog(p, jj.PartialRestore) })
			components.Button(c.Key("partial-squash"), a.tr.T("partial.squash"), components.ButtonOutline).
				Disabled(disabled || !s.canSquash).OnClick(func() { a.execPartialDialog(p, jj.PartialSquash) })
			components.Button(c.Key("partial-split"), a.tr.T("partial.split"), components.ButtonPrimary).
				Disabled(disabled).OnClick(func() { a.execPartialDialog(p, jj.PartialSplit) })
		})
	})
}

func (a *App) execPartialDialog(p *ProjectUIState, action jj.PartialAction) {
	s := &a.partialDlg
	if !s.open || p.ID != s.projectID || p.Loading || p.OpID != s.change.OpID ||
		!slices.Contains(s.change.Selected, true) || a.blockPartialDraft(p) {
		return
	}
	if action == jj.PartialSquash && !s.canSquash {
		return
	}
	change := s.change
	change.Selected = slices.Clone(change.Selected)
	change.Action = action
	s.open = false
	toast := "toast.restored"
	switch action {
	case jj.PartialSplit:
		toast = "toast.split"
	case jj.PartialSquash:
		toast = "toast.squashed"
	}
	run := func() {
		if a.isProjectClosed(p) || a.blockPartialDraft(p) {
			return
		}
		if p.OpID != change.OpID {
			p.StatusErr = a.tr.T("partial.stale")
			return
		}
		a.runWriteOp(p, toast, func(ctx context.Context, client *jj.Client) error {
			return client.ApplyPartialChange(ctx, change)
		})
	}
	if action == jj.PartialSquash {
		a.guardNonSelfRewrite(p, squashAffectedRevset(p, change.CommitID, ""), run)
		return
	}
	run()
}
