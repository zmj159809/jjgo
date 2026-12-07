package uiapp

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/oneo-me/onevra/source/components"
	"jjgo/internal/jj"
)

type partialDialog struct {
	open      bool
	batch     bool
	projectID string
	change    jj.PartialChange
	changes   []jj.PartialChange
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
	if saved := a.partialSelections[p.ID][path]; saved.OpID == p.OpID && saved.CommitID == commitID {
		dlg.change = clonePartialChange(saved)
	} else if selected, ok := p.DiffState.SelectedLines(); ok {
		dlg.change.SelectedLines = partialLinesForDiffRange(patch, selected)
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

func clonePartialChange(change jj.PartialChange) jj.PartialChange {
	change.Selected = slices.Clone(change.Selected)
	change.SelectedLines = make([][]bool, len(change.SelectedLines))
	for i := range change.SelectedLines {
		change.SelectedLines[i] = slices.Clone(change.SelectedLines[i])
	}
	return change
}

func partialLinesForDiffRange(patch editor.FilePatch, selected editor.DiffLineRange) [][]bool {
	lines := make([][]bool, len(patch.Hunks))
	oldLine, newLine := 0, 0
	for i, hunk := range patch.Hunks {
		lines[i] = make([]bool, len(hunk.Lines))
		for j, line := range hunk.Lines {
			switch {
			case strings.HasPrefix(line, "-"):
				if selected.Side == editor.DiffOld && oldLine >= selected.Start && oldLine <= selected.End {
					lines[i][j] = true
				}
				oldLine++
			case strings.HasPrefix(line, "+"):
				if selected.Side == editor.DiffNew && newLine >= selected.Start && newLine <= selected.End {
					lines[i][j] = true
				}
				newLine++
			case strings.HasPrefix(line, " "):
				oldLine++
				newLine++
			}
		}
	}
	selectedHunks := 0
	for _, hunkLines := range lines {
		if slices.Contains(hunkLines, true) {
			selectedHunks++
		}
	}
	if selectedHunks != 1 {
		for i := range lines {
			clear(lines[i])
		}
	}
	return lines
}

func (a *App) openPartialBatchDialog(p *ProjectUIState) {
	if p == nil || p.Loading || a.blockPartialDraft(p) {
		return
	}
	changes := make([]jj.PartialChange, 0, len(a.partialSelections[p.ID]))
	for _, change := range a.partialSelections[p.ID] {
		if change.OpID == p.OpID && change.CommitID == p.SelectedCommitID {
			changes = append(changes, clonePartialChange(change))
		}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Path < changes[j].Path })
	if len(changes) == 0 {
		return
	}
	canSquash := false
	if rev := p.findRevisionByCommitID(changes[0].CommitID); rev != nil && len(rev.Parents) == 1 {
		parent := p.findRevisionByCommitID(rev.Parents[0])
		canSquash = parent == nil || !parent.Immutable
	}
	a.partialDlg = partialDialog{open: true, batch: true, projectID: p.ID, changes: changes, canSquash: canSquash}
}

func (a *App) rememberPartialChange(p *ProjectUIState, change jj.PartialChange) {
	if a.partialSelections == nil {
		a.partialSelections = make(map[string]map[string]jj.PartialChange)
	}
	if a.partialSelections[p.ID] == nil {
		a.partialSelections[p.ID] = make(map[string]jj.PartialChange)
	}
	a.partialSelections[p.ID][change.Path] = clonePartialChange(change)
}

func (a *App) partialSelectionCount(projectID string) int {
	count := 0
	p := a.projects[projectID]
	for _, change := range a.partialSelections[projectID] {
		if p != nil && change.OpID == p.OpID && change.CommitID == p.SelectedCommitID {
			count++
		}
	}
	return count
}

func (a *App) clearPartialSelections(projectID string) {
	delete(a.partialSelections, projectID)
	if a.partialDlg.projectID == projectID {
		a.partialDlg = partialDialog{}
	}
}

func partialFileHasSelection(change jj.PartialChange) bool {
	if slices.Contains(change.Selected, true) {
		return true
	}
	for _, selected := range change.SelectedLines {
		if slices.Contains(selected, true) {
			return true
		}
	}
	return false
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
		if s.batch {
			ui.Scroll(c.Key("partial-batch-list")).FillWidth().MaxHeight(285).Gap(t.Space(1)).Children(func() {
				for i, change := range s.changes {
					components.Text(c.Key(fmt.Sprintf("partial-batch-%d", i)), change.Path).Font(a.theme.MonoFont.Family).SingleLine().Ellipsis("…")
				}
			})
		} else {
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
			if selectedLines := partialSelectedLineCount(s.change); selectedLines > 0 {
				components.Text(c, a.tr.Tf("partial.line_count", selectedLines)).TextColor(t.TextMuted)
			}
			components.TextBox(c.Key("partial-message"), &s.change.Message, components.TextBoxOptions{}).
				FillWidth().Placeholder(a.tr.T("partial.message"))
		}
		stale := false
		if s.batch {
			for _, change := range s.changes {
				stale = stale || p.OpID != change.OpID
			}
		} else {
			stale = p.OpID != s.change.OpID
		}
		if stale {
			components.Text(c, a.tr.T("partial.stale")).TextColor(t.Danger)
		}
		disabled := stale || p.Loading || (!s.batch && !partialFileHasSelection(s.change)) || (s.batch && len(s.changes) == 0)
		ui.Row(c).FillWidth().Wrap().Justify(ui.End).Gap(t.Space(1)).Children(func() {
			components.Button(c.Key("partial-cancel"), a.tr.T("dialog.cancel"), components.ButtonSecondary).
				OnClick(func() { s.open = false })
			if !s.batch {
				components.Button(c.Key("partial-add"), a.tr.T("partial.add_to_selection"), components.ButtonSecondary).
					Disabled(p.Loading || !partialFileHasSelection(s.change)).OnClick(func() {
					a.rememberPartialChange(p, s.change)
					s.open = false
				})
			}
			components.Button(c.Key("partial-restore"), a.tr.T("partial.restore"), components.ButtonOutline).
				Disabled(disabled).OnClick(func() { a.execPartialDialog(p, jj.PartialRestore) })
			components.Button(c.Key("partial-squash"), a.tr.T("partial.squash"), components.ButtonOutline).
				Disabled(disabled || !s.canSquash).OnClick(func() { a.execPartialDialog(p, jj.PartialSquash) })
			components.Button(c.Key("partial-split"), a.tr.T("partial.split"), components.ButtonPrimary).
				Disabled(disabled).OnClick(func() { a.execPartialDialog(p, jj.PartialSplit) })
		})
	})
}

func partialSelectedLineCount(change jj.PartialChange) int {
	count := 0
	for _, selected := range change.SelectedLines {
		for _, line := range selected {
			if line {
				count++
			}
		}
	}
	return count
}

func (a *App) execPartialDialog(p *ProjectUIState, action jj.PartialAction) {
	s := &a.partialDlg
	if !s.open || p.ID != s.projectID || p.Loading || a.blockPartialDraft(p) {
		return
	}
	if action == jj.PartialSquash && !s.canSquash {
		return
	}
	changes := make([]jj.PartialChange, 0, len(s.changes)+1)
	if s.batch {
		for _, change := range s.changes {
			changes = append(changes, clonePartialChange(change))
		}
	} else {
		for _, change := range a.partialSelections[p.ID] {
			if change.Path != s.change.Path && change.OpID == s.change.OpID && change.CommitID == s.change.CommitID {
				changes = append(changes, clonePartialChange(change))
			}
		}
		if partialFileHasSelection(s.change) {
			changes = append(changes, clonePartialChange(s.change))
		}
	}
	if len(changes) == 0 {
		return
	}
	for i := range changes {
		if p.OpID != changes[i].OpID {
			p.StatusErr = a.tr.T("partial.stale")
			return
		}
		changes[i].Action = action
		if !s.batch {
			changes[i].Message = s.change.Message
		}
	}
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
		a.runWriteOp(p, toast, func(ctx context.Context, client *jj.Client) error {
			return client.ApplyPartialChanges(ctx, changes)
		})
	}
	if action == jj.PartialSquash {
		a.guardNonSelfRewrite(p, squashAffectedRevset(p, changes[0].CommitID, ""), run)
		return
	}
	run()
}
