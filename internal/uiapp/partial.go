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
	if saved, ok := a.partialSelections[p.ID][path]; ok && saved.OpID == p.OpID && saved.CommitID == commitID {
		dlg.change = clonePartialChange(saved)
	} else if selected, ok := p.DiffState.SelectedLines(); ok {
		dlg.change.SelectedLines = partialLinesForDiffRange(patch, selected)
	}
	ensureSelectedLines(&dlg.change)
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
	srcLines := change.SelectedLines
	change.SelectedLines = make([][]bool, len(srcLines))
	for i := range srcLines {
		change.SelectedLines[i] = slices.Clone(srcLines[i])
	}
	return change
}

func ensureSelectedLines(change *jj.PartialChange) {
	if len(change.Selected) != len(change.Patch.Hunks) {
		next := make([]bool, len(change.Patch.Hunks))
		copy(next, change.Selected)
		change.Selected = next
	}
	if len(change.SelectedLines) != len(change.Patch.Hunks) {
		next := make([][]bool, len(change.Patch.Hunks))
		copy(next, change.SelectedLines)
		change.SelectedLines = next
	}
	for i, hunk := range change.Patch.Hunks {
		if len(change.SelectedLines[i]) != len(hunk.Lines) {
			next := make([]bool, len(hunk.Lines))
			copy(next, change.SelectedLines[i])
			change.SelectedLines[i] = next
		}
	}
}

func isChangedPatchLine(line string) bool {
	return strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-")
}

// togglePartialLine 独立翻转 hunkIdx 中 lineIdx 对应的 +/- 变更行；
// 若该 hunk 此前为整块选中状态，则先展开为逐行选中再翻转目标行。
func togglePartialLine(change *jj.PartialChange, hunkIdx, lineIdx int) bool {
	if hunkIdx < 0 || hunkIdx >= len(change.Patch.Hunks) {
		return false
	}
	hunk := change.Patch.Hunks[hunkIdx]
	if lineIdx < 0 || lineIdx >= len(hunk.Lines) || !isChangedPatchLine(hunk.Lines[lineIdx]) {
		return false
	}
	ensureSelectedLines(change)
	if change.Selected[hunkIdx] {
		for j, line := range hunk.Lines {
			change.SelectedLines[hunkIdx][j] = isChangedPatchLine(line)
		}
		change.Selected[hunkIdx] = false
	}
	change.SelectedLines[hunkIdx][lineIdx] = !change.SelectedLines[hunkIdx][lineIdx]
	return true
}

func setPartialHunkSelected(change *jj.PartialChange, hunkIdx int, on bool) bool {
	if hunkIdx < 0 || hunkIdx >= len(change.Patch.Hunks) {
		return false
	}
	ensureSelectedLines(change)
	change.Selected[hunkIdx] = on
	clear(change.SelectedLines[hunkIdx])
	return true
}

func partialHunkCheckState(change jj.PartialChange, hunkIdx int) ui.CheckState {
	if hunkIdx < 0 || hunkIdx >= len(change.Patch.Hunks) {
		return ui.CheckOff
	}
	if hunkIdx < len(change.Selected) && change.Selected[hunkIdx] {
		return ui.CheckOn
	}
	hunk := change.Patch.Hunks[hunkIdx]
	if hunkIdx >= len(change.SelectedLines) || len(change.SelectedLines[hunkIdx]) != len(hunk.Lines) {
		return ui.CheckOff
	}
	changed, picked := 0, 0
	for j, line := range hunk.Lines {
		if !isChangedPatchLine(line) {
			continue
		}
		changed++
		if change.SelectedLines[hunkIdx][j] {
			picked++
		}
	}
	switch {
	case changed > 0 && picked == changed:
		return ui.CheckOn
	case picked > 0:
		return ui.CheckMixed
	default:
		return ui.CheckOff
	}
}

func partialLinesForDiffRange(patch editor.FilePatch, selected editor.DiffLineRange) [][]bool {
	return mergePartialDiffRange(nil, patch, selected)
}

// mergePartialDiffRange 将 selected 对应的变更行合并入现有 base（保留另一侧和跨 hunk 的已选行）。
func mergePartialDiffRange(base [][]bool, patch editor.FilePatch, selected editor.DiffLineRange) [][]bool {
	lines := make([][]bool, len(patch.Hunks))
	oldLine, newLine := 0, 0
	for i, hunk := range patch.Hunks {
		lines[i] = make([]bool, len(hunk.Lines))
		if i < len(base) && len(base[i]) == len(hunk.Lines) {
			copy(lines[i], base[i])
		}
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
	return lines
}

func (a *App) wcPartialCommitID(p *ProjectUIState) string {
	if p == nil || p.WorkingCopy == nil {
		return ""
	}
	return p.WorkingCopy.CommitID
}

func (a *App) wcPartialChange(p *ProjectUIState, path string) (jj.PartialChange, bool) {
	wcCommit := a.wcPartialCommitID(p)
	if wcCommit == "" || p.OpID == "" {
		return jj.PartialChange{}, false
	}
	change, ok := a.partialSelections[p.ID][path]
	if !ok || change.OpID != p.OpID || change.CommitID != wcCommit || !partialFileHasSelection(change) {
		return jj.PartialChange{}, false
	}
	return change, true
}

func (a *App) deletePartialSelection(projectID, path string) {
	if byPath := a.partialSelections[projectID]; byPath != nil {
		delete(byPath, path)
		if len(byPath) == 0 {
			delete(a.partialSelections, projectID)
		}
	}
}

type wcSelection struct {
	fullPaths      []string
	partialChanges []jj.PartialChange
}

func (s wcSelection) allPaths() []string {
	if len(s.partialChanges) == 0 {
		return s.fullPaths
	}
	out := make([]string, 0, len(s.fullPaths)+len(s.partialChanges))
	out = append(out, s.fullPaths...)
	for _, ch := range s.partialChanges {
		out = append(out, ch.Path)
	}
	sort.Strings(out)
	return out
}

func (a *App) wcFileCheckState(p *ProjectUIState, path string) fileTreeCheckState {
	if ch, ok := a.wcPartialChange(p, path); ok {
		sel, total := jj.PartialChangeChunkCounts(ch)
		if total > 0 && sel == total {
			return fileTreeCheckState{state: ui.CheckOn, partial: false, sel: sel, total: total}
		}
		if sel > 0 {
			return fileTreeCheckState{state: ui.CheckMixed, partial: true, sel: sel, total: total}
		}
	}
	if p != nil && *p.wcCheckPtr(path) {
		return fileTreeCheckState{state: ui.CheckOn}
	}
	return fileTreeCheckState{state: ui.CheckOff}
}

func (a *App) wcSelectionSummary(p *ProjectUIState) wcSelection {
	var out wcSelection
	if p == nil {
		return out
	}
	for _, f := range p.WCFiles {
		st := a.wcFileCheckState(p, f.Path)
		switch st.state {
		case ui.CheckOn:
			out.fullPaths = append(out.fullPaths, f.Path)
		case ui.CheckMixed:
			if ch, ok := a.wcPartialChange(p, f.Path); ok {
				out.partialChanges = append(out.partialChanges, ch)
			}
		}
	}
	return out
}

func (a *App) setWCFileChecked(p *ProjectUIState, path string, checked bool) {
	if p == nil {
		return
	}
	a.deletePartialSelection(p.ID, path)
	*p.wcCheckPtr(path) = checked
}

func (a *App) setWCDirChecked(p *ProjectUIState, dir string, checked bool) {
	if p == nil {
		return
	}
	for _, path := range p.WCFileTreeData.filesUnder(dir) {
		a.deletePartialSelection(p.ID, path)
	}
	p.setWCDirChecked(dir, checked)
}

func (a *App) setAllWCChecked(p *ProjectUIState, checked bool) {
	if p == nil {
		return
	}
	for _, f := range p.WCFiles {
		a.deletePartialSelection(p.ID, f.Path)
	}
	p.setAllWCChecked(checked)
}

func (a *App) openPartialBatchDialog(p *ProjectUIState) {
	if p == nil || p.Loading || a.blockPartialDraft(p) {
		return
	}
	wcCommit := a.wcPartialCommitID(p)
	if wcCommit == "" {
		return
	}
	changes := make([]jj.PartialChange, 0, len(a.partialSelections[p.ID]))
	for _, change := range a.partialSelections[p.ID] {
		if change.OpID == p.OpID && change.CommitID == wcCommit && partialFileHasSelection(change) {
			changes = append(changes, clonePartialChange(change))
		}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Path < changes[j].Path })
	if len(changes) == 0 {
		return
	}
	canSquash := false
	rev := p.findRevisionByCommitID(changes[0].CommitID)
	if rev == nil && p.WorkingCopy != nil && p.WorkingCopy.CommitID == changes[0].CommitID {
		rev = p.WorkingCopy
	}
	if rev != nil && len(rev.Parents) == 1 {
		parent := p.findRevisionByCommitID(rev.Parents[0])
		canSquash = parent == nil || !parent.Immutable
	}
	a.partialDlg = partialDialog{open: true, batch: true, projectID: p.ID, changes: changes, canSquash: canSquash}
}

func (a *App) rememberPartialChange(p *ProjectUIState, change jj.PartialChange) {
	if !partialFileHasSelection(change) {
		a.deletePartialSelection(p.ID, change.Path)
		return
	}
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
	wcCommit := a.wcPartialCommitID(p)
	if wcCommit == "" {
		return 0
	}
	for _, change := range a.partialSelections[projectID] {
		if change.OpID == p.OpID && change.CommitID == wcCommit && partialFileHasSelection(change) {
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
	return jj.PartialFileHasSelection(change)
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
					ui.Column(c.Key(fmt.Sprintf("partial-hunk-%d", i))).FillWidth().Padding(t.Space(1)).Gap(2).Border(1, t.Border).Children(func() {
						label := a.tr.Tf("partial.range", hunk.OldStart, hunk.NewStart)
						hunkState := partialHunkCheckState(s.change, i)
						ui.CheckboxState(c.Key(fmt.Sprintf("partial-hunk-chk-%d", i)), &hunkState, label).
							OnChange(func() { setPartialHunkSelected(&s.change, i, hunkState == ui.CheckOn) })
						hunkAll := i < len(s.change.Selected) && s.change.Selected[i]
						for j, line := range hunk.Lines {
							if !isChangedPatchLine(line) {
								continue
							}
							lineOn := hunkAll || (i < len(s.change.SelectedLines) && j < len(s.change.SelectedLines[i]) && s.change.SelectedLines[i][j])
							clr := a.theme.Added
							if strings.HasPrefix(line, "-") {
								clr = a.theme.Deleted
							}
							ui.Row(c.Key(fmt.Sprintf("partial-line-row-%d-%d", i, j))).FillWidth().Gap(t.Space(1)).PaddingStart(t.Space(2)).AlignItems(ui.Center).Children(func() {
								components.Checkbox(c.Key(fmt.Sprintf("partial-line-%d-%d", i, j)), &lineOn, "").
									OnChange(func() { togglePartialLine(&s.change, i, j) })
								components.Text(c, truncateRunes(line, 180)).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(clr).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
							})
						}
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
	for i, hunk := range change.Patch.Hunks {
		hunkAll := i < len(change.Selected) && change.Selected[i]
		for j, line := range hunk.Lines {
			if !isChangedPatchLine(line) {
				continue
			}
			if hunkAll || (i < len(change.SelectedLines) && j < len(change.SelectedLines[i]) && change.SelectedLines[i][j]) {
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
