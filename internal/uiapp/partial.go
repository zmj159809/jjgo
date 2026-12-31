package uiapp

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/config"
	"jjgo/internal/jj"
	"jjgo/internal/uiapp/diffmodel"
	"jjgo/internal/uikit"
	"jjgo/internal/workspace"
)

type partialDialog struct {
	open      bool
	batch     bool
	projectID string
	change    jj.PartialChange
	changes   []jj.PartialChange
	canSquash bool
	excerpts  []string
	openSig   *ui.Signal[bool]
	revSig    *ui.Signal[uint64]
	msgSig    *ui.Signal[string]
}

func (a *App) ensurePartialDialogSignals() {
	d := &a.partialDlg
	ensureSignal(&d.openSig, d.open)
	ensureSignal(&d.revSig, 0)
	ensureSignal(&d.msgSig, d.change.Message)
}

func (a *App) closePartialDialog() {
	a.ensurePartialDialogSignals()
	a.partialDlg.open = false
	a.partialDlg.openSig.Set(false)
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
	a.ensurePartialDialogSignals()
	openSig, revSig, msgSig := a.partialDlg.openSig, a.partialDlg.revSig, a.partialDlg.msgSig
	dlg.openSig, dlg.revSig, dlg.msgSig = openSig, revSig, msgSig
	a.partialDlg = dlg
	msgSig.Set(dlg.change.Message)
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(true)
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
	_, hadPartial := a.wcPartialChange(p, path)
	ptr := p.wcCheckPtr(path)
	changed := hadPartial || *ptr != checked
	a.deletePartialSelection(p.ID, path)
	a.clearWCUnverified(p, path)
	*ptr = checked
	if checked || changed {
		a.recomputeWCSelectionAfterUserChange(p, checked)
		a.onWCSelectionChanged(p)
	}
	p.bumpData()
}

func (a *App) setWCDirChecked(p *ProjectUIState, dir string, checked bool) {
	if p == nil {
		return
	}
	files := p.WCFileTreeData.filesUnder(dir)
	changed := false
	for _, path := range files {
		if _, hadPartial := a.wcPartialChange(p, path); hadPartial {
			changed = true
		}
		if *p.wcCheckPtr(path) != checked {
			changed = true
		}
		a.deletePartialSelection(p.ID, path)
		a.clearWCUnverified(p, path)
	}
	p.setWCDirChecked(dir, checked)
	if (checked && len(files) > 0) || changed {
		a.recomputeWCSelectionAfterUserChange(p, checked && len(files) > 0)
		a.onWCSelectionChanged(p)
	}
	p.bumpData()
}

func (a *App) setAllWCChecked(p *ProjectUIState, checked bool) {
	if p == nil {
		return
	}
	changed := false
	for _, f := range p.WCFiles {
		if _, hadPartial := a.wcPartialChange(p, f.Path); hadPartial {
			changed = true
		}
		if *p.wcCheckPtr(f.Path) != checked {
			changed = true
		}
		a.deletePartialSelection(p.ID, f.Path)
		a.clearWCUnverified(p, f.Path)
	}
	p.setAllWCChecked(checked)
	if checked && len(p.WCFiles) > 0 {
		a.recomputeWCSelectionAfterUserChange(p, true)
		a.onWCSelectionChanged(p)
	} else if !checked && changed {
		a.recomputeWCSelectionAfterUserChange(p, false)
		a.onWCSelectionChanged(p)
	}
	p.bumpData()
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
	a.ensurePartialDialogSignals()
	openSig, revSig, msgSig := a.partialDlg.openSig, a.partialDlg.revSig, a.partialDlg.msgSig
	a.partialDlg = partialDialog{open: true, batch: true, projectID: p.ID, changes: changes, canSquash: canSquash, openSig: openSig, revSig: revSig, msgSig: msgSig}
	msgSig.Set("")
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(true)
}

func (a *App) rememberPartialChange(p *ProjectUIState, change jj.PartialChange) {
	isWC := a.isCurrentWCPartialChange(p, change)
	hadSelection := false
	if isWC {
		_, hadSelection = a.wcPartialChange(p, change.Path)
		if !hadSelection {
			if ptr := p.wcCheckPtrs[change.Path]; ptr != nil && *ptr {
				hadSelection = true
			}
		}
	}
	if !partialFileHasSelection(change) {
		a.deletePartialSelection(p.ID, change.Path)
		if isWC {
			a.clearWCUnverified(p, change.Path)
			if hadSelection {
				a.recomputeWCSelectionAfterUserChange(p, false)
				a.onWCSelectionChanged(p)
			}
		}
		p.bumpData()
		return
	}
	if a.partialSelections == nil {
		a.partialSelections = make(map[string]map[string]jj.PartialChange)
	}
	if a.partialSelections[p.ID] == nil {
		a.partialSelections[p.ID] = make(map[string]jj.PartialChange)
	}
	a.partialSelections[p.ID][change.Path] = clonePartialChangeDeep(change)
	if isWC {
		if ptr := p.wcCheckPtrs[change.Path]; ptr != nil {
			*ptr = false
		}
		a.clearWCUnverified(p, change.Path)
		a.recomputeWCSelectionAfterUserChange(p, true)
		a.onWCSelectionChanged(p)
	}
	p.bumpData()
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
	if p := a.projects[projectID]; p != nil {
		a.clearPartialSelectionsForProject(p)
		return
	}
	a.clearPartialSelectionsRaw(projectID)
}

// rebindPartialSelections 在轻量工作副本同步后将有效文件的部分勾选迁移至新的 opID 与 commitID，
// 仅裁剪已恢复干净（不再出现在 wcFiles）的文件，避免单块还原清空其他文件或同文件其他块的已选行。
// 当 commitID 变化且未提供补丁校验结果时，保留路径迁移但标记为待核验，防止 AI 直接信任旧补丁。
func (a *App) rebindPartialSelections(p *ProjectUIState, newOpID, newCommitID string, wcFiles []jj.ChangedFile, pruneMissing bool) {
	if p == nil {
		return
	}
	a.rebindPartialSelectionsFrom(p, p.OpID, a.wcPartialCommitID(p), newOpID, newCommitID, wcFiles, pruneMissing, nil)
}

func (a *App) rebindPartialSelectionsFrom(
	p *ProjectUIState,
	oldOpID, oldCommitID string,
	newOpID, newCommitID string,
	wcFiles []jj.ChangedFile,
	pruneMissing bool,
	verifiedPatches map[string]editor.FilePatch,
) {
	if p == nil || newOpID == "" || newCommitID == "" {
		return
	}
	byPath := a.partialSelections[p.ID]
	if len(byPath) == 0 {
		return
	}
	var present map[string]struct{}
	if pruneMissing {
		present = make(map[string]struct{}, len(wcFiles))
		for _, f := range wcFiles {
			present[f.Path] = struct{}{}
		}
	}
	lostWC := false
	commitChanged := oldCommitID != "" && oldCommitID != newCommitID
	for path, ch := range byPath {
		isOldWC := oldOpID != "" && oldCommitID != "" && ch.OpID == oldOpID && ch.CommitID == oldCommitID
		if !isOldWC {
			continue
		}
		wasActive := partialFileHasSelection(ch)
		if pruneMissing {
			if _, ok := present[path]; !ok {
				delete(byPath, path)
				a.clearWCUnverified(p, path)
				if wasActive {
					lostWC = true
				}
				continue
			}
		}
		ch.OpID = newOpID
		ch.CommitID = newCommitID
		byPath[path] = ch
		if commitChanged && wasActive {
			if verifiedPatches != nil {
				if patch, ok := verifiedPatches[path]; ok && wcFilePatchesEqual(ch.Patch, patch) {
					a.clearWCUnverified(p, path)
				} else {
					a.markWCUnverified(p, path)
				}
			} else {
				a.markWCUnverified(p, path)
			}
		}
	}
	if len(byPath) == 0 {
		delete(a.partialSelections, p.ID)
	}
	if a.partialDlg.open && a.partialDlg.projectID == p.ID {
		if oldOpID != "" && oldCommitID != "" && a.partialDlg.change.OpID == oldOpID && a.partialDlg.change.CommitID == oldCommitID {
			a.partialDlg.change.OpID = newOpID
			a.partialDlg.change.CommitID = newCommitID
		}
		for i := range a.partialDlg.changes {
			if oldOpID != "" && oldCommitID != "" && a.partialDlg.changes[i].OpID == oldOpID && a.partialDlg.changes[i].CommitID == oldCommitID {
				a.partialDlg.changes[i].OpID = newOpID
				a.partialDlg.changes[i].CommitID = newCommitID
			}
		}
	}
	if lostWC {
		a.invalidateWCSelection(p)
	}
}

// remapPartialSelectionAfterRevert 将原文件的逐行勾选状态保序映射到单块还原后的剩余补丁上。
func remapPartialSelectionAfterRevert(saved, revertChange jj.PartialChange, remainingPatch editor.FilePatch) (jj.PartialChange, bool) {
	if len(remainingPatch.Hunks) == 0 {
		return jj.PartialChange{}, false
	}
	var survivingSelected []bool
	for hi, h := range revertChange.Patch.Hunks {
		for li, line := range h.Lines {
			if !isChangedPatchLine(line) {
				continue
			}
			if partialLineSelected(revertChange, hi, li) {
				if partialLineSelected(saved, hi, li) {
					// Losing even one selected line invalidates the original scope.
					return jj.PartialChange{}, false
				}
				continue
			}
			survivingSelected = append(survivingSelected, partialLineSelected(saved, hi, li))
		}
	}

	mapped := jj.PartialChange{
		OpID:          saved.OpID,
		CommitID:      saved.CommitID,
		Path:          saved.Path,
		Patch:         remainingPatch,
		Selected:      make([]bool, len(remainingPatch.Hunks)),
		SelectedLines: make([][]bool, len(remainingPatch.Hunks)),
	}
	cursor := 0
	for hi, h := range remainingPatch.Hunks {
		row := make([]bool, len(h.Lines))
		for li, line := range h.Lines {
			if !isChangedPatchLine(line) {
				continue
			}
			if cursor < len(survivingSelected) {
				row[li] = survivingSelected[cursor]
				cursor++
			}
		}
		mapped.SelectedLines[hi] = row
	}
	if cursor != len(survivingSelected) {
		return jj.PartialChange{}, false
	}
	return mapped, true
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

func (a *App) renderPartialDialog() {
	a.ensurePartialDialogSignals()
	s := &a.partialDlg
	c := ui.Current()
	ui.Watch(s.openSig.Get, func(open, _ bool) {
		a.partialDlg.open = open
	})
	ui.Watch(s.msgSig.Get, func(msg, _ string) {
		a.partialDlg.change.Message = msg
	})

	uikit.Dialog(s.openSig, uikit.DialogOptions{
		Label: a.tr.T("partial.title"),
	}, func(panel ui.Element) {
		panel.Key("partial-diff").Style(style.Width(710))
		uikit.Text(a.tr.T("partial.title")).Style(style.FontWeight(style.Bold))

		ui.DynamicOn(func() [2]uint64 {
			key := [2]uint64{s.revSig.Get()}
			if p := a.projects[s.projectID]; p != nil {
				key[1] = p.DataRevSig.Get()
			}
			return key
		}, func(_ [2]uint64) {
			p := a.dialogProjectForOpen(s.projectID, s.openSig)
			if p == nil {
				return
			}
			if s.batch {
				ui.ScrollView().Key("partial-batch-list").Style(
					style.Width(style.Fill),
					style.MaxHeight(285),
					style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
				).Children(func() {
					for i, change := range s.changes {
						uikit.Text(change.Path).
							Key(fmt.Sprintf("partial-batch-%d", i)).
							Style(style.Font(func() string { return a.currentTheme().MonoFont.Family }), style.SingleLine(true), style.Ellipsis("…"))
					}
				})
			} else {
				uikit.Text(s.change.Path).Style(
					style.Font(func() string { return a.currentTheme().MonoFont.Family }),
					style.SingleLine(true),
					style.Ellipsis("…"),
				)
				ui.ScrollView().Key("partial-hunks").Style(
					style.Width(style.Fill),
					style.MaxHeight(285),
					style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
				).Children(func() {
					for i, hunk := range s.change.Patch.Hunks {
						hunkIdx := i
						h := hunk
						ui.Column().Key(fmt.Sprintf("partial-hunk-%d", hunkIdx)).Style(
							style.Width(style.Fill),
							style.Gap(2),
							style.BorderWidth(1),
							style.BorderColor(style.Palette.Border),
							style.Dynamic(func() style.Attr { return style.Padding(c.Theme().Space(1)) }),
						).Children(func() {
							label := a.tr.Tf("partial.range", h.OldStart, h.NewStart)
							hunkSig := ui.NewSignal(partialHunkCheckState(s.change, hunkIdx))
							first := true
							ui.Watch(hunkSig.Get, func(val, _ ui.CheckState) {
								if first {
									first = false
									return
								}
								setPartialHunkSelected(&s.change, hunkIdx, val == ui.CheckOn)
								s.revSig.Set(s.revSig.Peek() + 1)
							})
							ui.CheckboxState(hunkSig, label).Key(fmt.Sprintf("partial-hunk-chk-%d", hunkIdx))

							hunkAll := hunkIdx < len(s.change.Selected) && s.change.Selected[hunkIdx]
							for j, line := range h.Lines {
								if !isChangedPatchLine(line) {
									continue
								}
								lineIdx := j
								ln := line
								lineOn := hunkAll || (hunkIdx < len(s.change.SelectedLines) && lineIdx < len(s.change.SelectedLines[hunkIdx]) && s.change.SelectedLines[hunkIdx][lineIdx])
								isDel := strings.HasPrefix(ln, "-")
								ui.Row().Key(fmt.Sprintf("partial-line-row-%d-%d", hunkIdx, lineIdx)).Style(
									style.Width(style.Fill),
									style.Align(style.Center),
									style.Dynamic(func() style.Attr {
										t := c.Theme()
										return style.Of(style.Gap(t.Space(1)), style.PaddingStart(t.Space(2)))
									}),
								).Children(func() {
									lineSig := ui.NewSignal(lineOn)
									firstLine := true
									ui.Watch(lineSig.Get, func(_, _ bool) {
										if firstLine {
											firstLine = false
											return
										}
										togglePartialLine(&s.change, hunkIdx, lineIdx)
										s.revSig.Set(s.revSig.Peek() + 1)
									})
									uikit.Checkbox(lineSig, "").Key(fmt.Sprintf("partial-line-%d-%d", hunkIdx, lineIdx))
									uikit.Text(truncateRunes(ln, 180)).Style(
										style.Font(func() string { return a.currentTheme().MonoFont.Family }),
										style.FontSize(12),
										style.SingleLine(true),
										style.Ellipsis("…"),
										style.Grow(1),
										style.MinWidth(0),
										style.TextColor(func() style.Color {
											if isDel {
												return a.currentTheme().Deleted
											}
											return a.currentTheme().Added
										}),
									)
								})
							}
						})
					}
				})
				if selectedLines := partialSelectedLineCount(s.change); selectedLines > 0 {
					uikit.Text(a.tr.TfCount("partial.line_count", selectedLines)).Style(style.TextColor(style.Palette.TextMuted))
				}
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
				uikit.Text(a.tr.T("partial.stale")).Style(style.TextColor(style.Palette.Danger))
			}
			disabled := stale || p.Loading || (!s.batch && !partialFileHasSelection(s.change)) || (s.batch && len(s.changes) == 0)
			if !s.batch {
				uikit.TextInput(s.msgSig).Key("partial-message").
					Placeholder(a.tr.T("partial.message")).
					Style(style.Width(style.Fill))
			}
			ui.Row().Style(
				style.Width(style.Fill),
				style.Wrap(true),
				style.Justify(style.End),
				style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
			).Children(func() {
				uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).
					Key("partial-cancel").
					OnClick(func() { a.closePartialDialog() })
				if !s.batch {
					uikit.Button(a.tr.T("partial.add_to_selection"), uikit.ButtonSecondary).
						Key("partial-add").
						Disabled(p.Loading || !partialFileHasSelection(s.change)).
						OnClick(func() {
							a.rememberPartialChange(p, s.change)
							a.closePartialDialog()
						})
				}
				uikit.Button(a.tr.T("partial.restore"), uikit.ButtonOutline).
					Key("partial-restore").
					Disabled(disabled).
					OnClick(func() { a.execPartialDialog(p, jj.PartialRestore) })
				uikit.Button(a.tr.T("partial.squash"), uikit.ButtonOutline).
					Key("partial-squash").
					Disabled(disabled || !s.canSquash).
					OnClick(func() { a.execPartialDialog(p, jj.PartialSquash) })
				uikit.Button(a.tr.T("partial.split"), uikit.ButtonPrimary).
					Key("partial-split").
					Disabled(disabled).
					OnClick(func() { a.execPartialDialog(p, jj.PartialSplit) })
			})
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
	if p.deferAfterChunkRevert(a.tr.T("status.loading"), func() { a.execPartialDialog(p, action) }) {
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
	a.closePartialDialog()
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

func partialLineSelected(change jj.PartialChange, hunkIdx, lineIdx int) bool {
	if hunkIdx < 0 || hunkIdx >= len(change.Patch.Hunks) {
		return false
	}
	if hunkIdx < len(change.Selected) && change.Selected[hunkIdx] {
		return true
	}
	if hunkIdx < len(change.SelectedLines) && lineIdx >= 0 && lineIdx < len(change.SelectedLines[hunkIdx]) {
		return change.SelectedLines[hunkIdx][lineIdx]
	}
	return false
}

// isSplitLineSelected 返回双栏 Diff 中某变更行当前是否被选中用于提交。
func (a *App) isSplitLineSelected(p *ProjectUIState, path string, hunkIdx, lineIdx int) bool {
	if p == nil || path == "" {
		return false
	}
	if ch, ok := a.wcPartialChange(p, path); ok {
		return partialLineSelected(ch, hunkIdx, lineIdx)
	}
	return *p.wcCheckPtr(path)
}

// toggleSplitDiffLine 切换双栏 Diff 中单个变更行的勾选状态，并与左侧三态文件树双向同步。
func (a *App) toggleSplitDiffLine(p *ProjectUIState, rev, path string, hunkIdx, lineIdx int) {
	if p == nil || p.writing || p.guardOps > 0 || path == "" {
		return
	}
	wcCommit := a.wcPartialCommitID(p)
	if wcCommit == "" || rev != wcCommit || p.OpID == "" {
		return
	}
	patch := p.SplitDiff.model.Patch
	if !jj.SupportsPartialChange(path, patch) {
		return
	}
	ch, ok := a.wcPartialChange(p, path)
	if !ok {
		ch = jj.PartialChange{
			OpID:     p.OpID,
			CommitID: wcCommit,
			Path:     path,
			Patch:    patch,
			Selected: make([]bool, len(patch.Hunks)),
		}
		if *p.wcCheckPtr(path) {
			*p.wcCheckPtr(path) = false
			for i := range ch.Selected {
				ch.Selected[i] = true
			}
		}
	}
	togglePartialLine(&ch, hunkIdx, lineIdx)
	sel, total := jj.PartialChangeChunkCounts(ch)
	switch {
	case sel == 0:
		a.deletePartialSelection(p.ID, path)
		a.clearWCUnverified(p, path)
		*p.wcCheckPtr(path) = false
		a.recomputeWCSelectionAfterUserChange(p, false)
		a.onWCSelectionChanged(p)
	case total > 0 && sel == total:
		a.deletePartialSelection(p.ID, path)
		a.clearWCUnverified(p, path)
		*p.wcCheckPtr(path) = true
		a.recomputeWCSelectionAfterUserChange(p, true)
		a.onWCSelectionChanged(p)
	default:
		*p.wcCheckPtr(path) = false
		a.rememberPartialChange(p, ch)
	}
	p.bumpData()
}

// requestRevertSplitChunk 响应双栏 Diff 中 >> 单块还原按钮。
// 默认弹出确认框（允许勾选不再询问）；若已关闭确认则直接执行还原。
func (a *App) requestRevertSplitChunk(p *ProjectUIState, rev, path string, ch diffmodel.Chunk) {
	if p == nil || p.writing || p.guardOps > 0 || path == "" || p.OpID == "" {
		return
	}
	if a.blockPartialDraft(p) {
		return
	}
	wcCommit := a.wcPartialCommitID(p)
	if wcCommit == "" || rev != wcCommit {
		return
	}
	patch := p.SplitDiff.model.Patch
	if !jj.SupportsPartialChange(path, patch) {
		return
	}
	change := chunkRevertChange(p.OpID, wcCommit, path, patch, ch)
	if !jj.PartialFileHasSelection(change) {
		return
	}
	oldRange := [2]int{ch.OldStart, ch.OldEnd}
	if a.cfg.SkipChunkRevertConfirm {
		a.execRevertSplitChunk(p, change, oldRange)
		return
	}
	lineRange := formatSplitChunkLineRange(p.SplitDiff.model, ch)
	affected := path
	if lineRange != "" {
		affected = fmt.Sprintf("%s (%s)", path, lineRange)
	}
	a.openConfirmDialog(ConfirmDialogState{
		Open:           true,
		ProjectID:      p.ID,
		Title:          a.tr.T("diff.revert_chunk_title"),
		Message:        a.tr.Tf("diff.revert_chunk_msg", path),
		Affected:       []string{affected},
		DontAskLabel:   a.tr.T("diff.revert_chunk_dont_ask"),
		DontAskChecked: false,
		OnConfirm: func() {
			if a.confirmDlg.dontAskSig != nil && a.confirmDlg.dontAskSig.Peek() {
				a.cfg.SkipChunkRevertConfirm = true
				a.commitGeneralPref(func(latest *config.Config) bool {
					if latest.SkipChunkRevertConfirm {
						return false
					}
					latest.SkipChunkRevertConfirm = true
					return true
				})
			}
			a.execRevertSplitChunk(p, change, oldRange)
		},
	})
}

func formatSplitChunkLineRange(m diffmodel.Model, ch diffmodel.Chunk) string {
	var start, end int
	if ch.NewEnd > ch.NewStart {
		start = diffmodel.DisplayLineNum(m.NewFileNums, ch.NewStart, m.FullFile)
		end = diffmodel.DisplayLineNum(m.NewFileNums, ch.NewEnd-1, m.FullFile)
	} else if ch.OldEnd > ch.OldStart {
		start = diffmodel.DisplayLineNum(m.OldFileNums, ch.OldStart, m.FullFile)
		end = diffmodel.DisplayLineNum(m.OldFileNums, ch.OldEnd-1, m.FullFile)
	}
	if start <= 0 {
		return ""
	}
	if end <= start {
		return fmt.Sprintf("L%d", start)
	}
	return fmt.Sprintf("L%d–L%d", start, end)
}

// chunkRevertChange 为单个 diffmodel.Chunk 构造精确到行的 PartialRestore 请求。
func chunkRevertChange(opID, commitID, path string, patch editor.FilePatch, ch diffmodel.Chunk) jj.PartialChange {
	selLines := make([][]bool, len(patch.Hunks))
	if ch.HunkIdx >= 0 && ch.HunkIdx < len(patch.Hunks) {
		h := patch.Hunks[ch.HunkIdx]
		row := make([]bool, len(h.Lines))
		for _, idx := range ch.OldPatchLines {
			if idx >= 0 && idx < len(row) {
				row[idx] = true
			}
		}
		for _, idx := range ch.NewPatchLines {
			if idx >= 0 && idx < len(row) {
				row[idx] = true
			}
		}
		selLines[ch.HunkIdx] = row
	}
	return jj.PartialChange{
		OpID:          opID,
		CommitID:      commitID,
		Path:          path,
		Patch:         patch,
		Selected:      make([]bool, len(patch.Hunks)),
		SelectedLines: selLines,
		Action:        jj.PartialRestore,
	}
}

func (a *App) execRevertSplitChunk(p *ProjectUIState, change jj.PartialChange, oldRange [2]int) {
	if a.isProjectClosed(p) || p.writing || p.guardOps > 0 {
		return
	}
	if p.OpID != change.OpID && !p.chunkRevert.active {
		p.StatusErr = a.tr.T("partial.stale")
		return
	}
	if a.tryOptimisticRevertSplitChunk(p, change, oldRange) {
		return
	}
	// 非全文模式或特殊文件安全回退至标准 jj restore 流程。
	if p.Loading {
		return
	}
	a.runWriteOp(p, "toast.restored", func(ctx context.Context, client *jj.Client) error {
		return client.ApplyPartialChanges(ctx, []jj.PartialChange{change})
	})
}

// tryOptimisticRevertSplitChunk 在全文模式下执行 GoLand 级 0ms 原地单块还原：
//  1. 纯内存计算还原后全文与剩余补丁（与 jj 局部编辑器字节级一致）；
//  2. 原地增量更新右侧编辑器与左侧文件树三态勾选，锚定左侧视口位置且保持还原区域展开；
//  3. 经串行队列调用快速直连 jj restore（生成真实可见的 restore into commit 操作记录，支持逐块 Ctrl+Z），
//     并在完成后通过无快照 SyncWorkingCopyHead 并行刷新 @ 与最新 op_log。
func (a *App) tryOptimisticRevertSplitChunk(p *ProjectUIState, change jj.PartialChange, oldRange [2]int) bool {
	if p == nil || p.Project == nil || p.Path == "" || p.DiffIgnoreWhitespace {
		return false
	}
	m := p.SplitDiff.model
	if !p.SplitDiff.ready() || !m.FullFile || !m.HasRaw || m.FilePath != change.Path {
		return false
	}
	updatedRawNew, remainingPatch, err := jj.PreviewPartialRestore(m.RawOldText, m.RawNewText, change)
	if err != nil {
		return false
	}

	p.StatusErr = ""
	path := change.Path
	prevRawNew := m.RawNewText

	// 1. 同步迁移本文件其余变更块的勾选状态与左侧文件树三态。
	if len(remainingPatch.Hunks) == 0 {
		hadActive := a.hasActiveWCSelectionForPath(p, path)
		a.deletePartialSelection(p.ID, path)
		a.clearWCUnverified(p, path)
		a.removeOptimisticCleanWCFile(p, path)
		if hadActive {
			a.invalidateWCSelection(p)
			a.onWCSelectionChanged(p)
		}
	} else {
		if saved, ok := a.wcPartialChange(p, path); ok {
			if mapped, ok := remapPartialSelectionAfterRevert(saved, change, remainingPatch); ok {
				sel, total := jj.PartialChangeChunkCounts(mapped)
				switch {
				case sel == 0:
					a.deletePartialSelection(p.ID, path)
					a.clearWCUnverified(p, path)
					*p.wcCheckPtr(path) = false
					a.invalidateWCSelection(p)
					a.onWCSelectionChanged(p)
				case total > 0 && sel == total:
					a.deletePartialSelection(p.ID, path)
					a.clearWCUnverified(p, path)
					*p.wcCheckPtr(path) = true
					a.recomputeWCSelectionAfterUserChange(p, true)
					a.onWCSelectionChanged(p)
				default:
					*p.wcCheckPtr(path) = false
					a.rememberPartialChange(p, mapped)
				}
			} else {
				a.deletePartialSelection(p.ID, path)
				a.clearWCUnverified(p, path)
				a.invalidateWCSelection(p)
				a.onWCSelectionChanged(p)
			}
		}

		nextModel := diffmodel.BuildFullFile(path, remainingPatch, m.RawOldText, updatedRawNew)
		p.SplitDiff.updateModelPreservingView(nextModel, [][2]int{oldRange})
		p.DiffState.SetPatch(remainingPatch)
		p.DiffAnnotations.source.patch = remainingPatch
	}

	// 2. 将真实 jj restore 请求按 FIFO 逐块入队，不合并点击，保证每次还原都有独立可见的 oplog。
	a.enqueueChunkRevert(p, clonePartialChange(change), prevRawNew, updatedRawNew)
	return true
}

func (a *App) removeOptimisticCleanWCFile(p *ProjectUIState, path string) {
	if p == nil {
		return
	}
	nextFiles := make([]jj.ChangedFile, 0, len(p.WCFiles))
	removedIdx := -1
	for i, f := range p.WCFiles {
		if f.Path == path {
			removedIdx = i
			continue
		}
		nextFiles = append(nextFiles, f)
	}
	p.WCFiles = nextFiles
	p.WCFileTreeData = buildFileTree(nextFiles)
	openAllTreeDirs(ensureSet(&p.WCFileTreeOpen), p.WCFileTreeData)
	p.syncWCCheckboxes(nextFiles)
	if len(nextFiles) == 0 {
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
	if p.WCSelectedFile == path {
		nextIdx := min(max(0, removedIdx), len(nextFiles)-1)
		target := nextFiles[nextIdx].Path
		p.WCSelectedFile = target
		if p.WCSelectedFileSig != nil {
			p.WCSelectedFileSig.Set(target)
		}
		if p.WorkingCopy != nil {
			a.loadRevisionPreview(p, p.WorkingCopy.CommitID, target, false)
		}
	} else if p.WCSelectedFileSig != nil {
		p.WCSelectedFileSig.Set(p.WCSelectedFile)
	}
	p.bumpData()
}

func (a *App) enqueueChunkRevert(p *ProjectUIState, change jj.PartialChange, expectedDisk, targetDisk string) {
	a.onProjectWriteStarted(p)
	q := &p.chunkRevert
	q.seq++
	q.pending = append(q.pending, chunkRevertTask{
		change:       change,
		expectedDisk: expectedDisk,
		targetDisk:   targetDisk,
	})
	if !q.active {
		q.active = true
		q.nextOpID = p.OpID
		q.nextCommitID = ""
		if p.WorkingCopy != nil {
			q.nextCommitID = p.WorkingCopy.CommitID
		}
		a.pumpChunkRevertQueue(p)
	}
}

func (a *App) chunkRevertOpsFetchLimit(p *ProjectUIState) int {
	if !p.OpsPagination.HasMore && p.OpsPagination.LoadedOpID != "" && len(p.Operations) > 0 {
		return 20
	}
	return a.initialOpLogLimit()
}

func (a *App) pumpChunkRevertQueue(p *ProjectUIState) {
	if a.isProjectClosed(p) {
		p.chunkRevert = chunkRevertQueue{}
		return
	}
	q := &p.chunkRevert
	if len(q.pending) == 0 {
		q.active = false
		q.nextOpID = ""
		q.nextCommitID = ""
		needRefresh := q.needFullRefresh
		q.needFullRefresh = false
		if needRefresh {
			a.RefreshProject(p, true)
		}
		a.drainChunkRevertAfterSync(p)
		return
	}

	task := q.pending[0]
	q.pending = q.pending[1:]
	if q.nextCommitID != "" {
		task.change.CommitID = q.nextCommitID
	}
	if q.nextOpID != "" {
		task.change.OpID = q.nextOpID
	}
	syncSeq := q.seq
	hasQueuedAfter := len(q.pending) > 0
	opsLimit := 0
	if !hasQueuedAfter {
		opsLimit = a.chunkRevertOpsFetchLimit(p)
	}

	q.syncing = true
	proj := p.Project
	client := proj.Client
	ctx := p.bgContext()
	a.goBG(func() {
		err := client.RestorePartialFast(ctx, task.change)
		var res workspace.WorkingCopySyncResult
		if err == nil {
			res, err = proj.SyncWorkingCopyHead(ctx, false, !hasQueuedAfter, opsLimit)
		}
		a.postUI(func() {
			q.syncing = false
			if a.isProjectClosed(p) {
				p.chunkRevert = chunkRevertQueue{}
				return
			}
			if err != nil {
				q.pending = nil
				q.active = false
				q.nextOpID = ""
				q.nextCommitID = ""
				q.needFullRefresh = false
				p.StatusErr = a.localizeRemoteError(err)
				a.pushToast(uikit.ToastError, p.StatusErr)
				a.drainChunkRevertAfterSync(p)
				a.RefreshProject(p, true)
				return
			}
			// 若工作区文件编辑器打开了同一文件且无未保存草稿，同步其内存缓冲。
			if doc := p.FileDocuments[task.change.Path]; doc != nil && doc.Editor.Buffer != nil &&
				!doc.Editor.Buffer.Modified() && doc.Original == task.expectedDisk {
				doc.Original = task.targetDisk
				doc.Editor.Buffer.Reset(task.targetDisk)
			}
			a.applyWorkingCopySync(p, res, syncSeq, hasQueuedAfter)
		})
	})
}

func (a *App) mergeSyncedOperations(p *ProjectUIState, res workspace.WorkingCopySyncResult) {
	if len(res.Operations) == 0 {
		p.OpsPagination.HasMore = true
		p.OpsPagination.LoadedOpID = ""
		return
	}
	if p.tryPrependFullOperations(res.OpID, res.Operations) {
		return
	}
	p.Operations = res.Operations
	p.OpsPagination.HasMore = res.OpsHasMore
	if !res.OpsHasMore {
		p.OpsPagination.LoadedOpID = res.OpID
	} else {
		p.OpsPagination.LoadedOpID = ""
	}
}

func (a *App) applyWorkingCopySync(p *ProjectUIState, res workspace.WorkingCopySyncResult, syncSeq uint64, partialSync bool) {
	q := &p.chunkRevert
	// 1. 应用工作副本头信息并同步 Revisions、SelectedCommitID 与部分勾选键。
	hasMore := partialSync || len(q.pending) > 0 || q.seq != syncSeq
	a.updateWCHeadFromSync(p, res, hasMore)

	// 2. 若仍有后续还原任务排队或仅完成轻同步，继续推进队列或补拉无快照头信息。
	if hasMore {
		a.continueWorkingCopySync(p)
		return
	}

	// 3. 合并操作历史并重建工作副本文件树与三态勾选状态。
	a.mergeSyncedOperations(p, res)
	p.WCFiles = res.WCFiles
	p.WCFileTreeData = buildFileTree(res.WCFiles)
	openAllTreeDirs(ensureSet(&p.WCFileTreeOpen), p.WCFileTreeData)
	p.syncWCCheckboxes(res.WCFiles)
	p.bumpData()

	// 4. 在工作副本视图中保留已就绪的双栏 Diff（仅刷新键与归属）或回退重选。
	a.syncWCActiveDiffAfterRevert(p, res)

	// 5. 清空队列运行态，并按需触发全量刷新与后续写入回调。
	q.active = false
	q.nextOpID = ""
	q.nextCommitID = ""
	needRefresh := q.needFullRefresh
	q.needFullRefresh = false
	if needRefresh {
		a.RefreshProject(p, true)
	}
	a.drainChunkRevertAfterSync(p)
}

func (a *App) updateWCHeadFromSync(p *ProjectUIState, res workspace.WorkingCopySyncResult, hasMore bool) {
	q := &p.chunkRevert
	oldOpID := p.OpID
	oldWCCommit := a.wcPartialCommitID(p)
	oldWCChange := ""
	if p.WorkingCopy != nil {
		oldWCChange = p.WorkingCopy.ChangeID
	}

	p.OpID = res.OpID
	p.clearOpsAbandonBackupIfStale()
	q.nextOpID = res.OpID
	p.WorkingCopy = res.WorkingCopy
	if res.WorkingCopy == nil {
		return
	}
	q.nextCommitID = res.WorkingCopy.CommitID
	for i := range p.Revisions {
		if p.Revisions[i].CurrentWorkingCopy || (oldWCCommit != "" && p.Revisions[i].CommitID == oldWCCommit) {
			p.Revisions[i] = *res.WorkingCopy
			break
		}
	}
	if p.SelectedCommitID != "" && p.SelectedCommitID == oldWCCommit {
		p.SelectedCommitID = res.WorkingCopy.CommitID
		p.FilesLoadedOpID = ""
	}
	a.rebindPartialSelectionsFrom(p, oldOpID, oldWCCommit, res.OpID, res.WorkingCopy.CommitID, res.WCFiles, !hasMore, nil)
	p.syncWCAIDraftAfterSnapshot(a, oldWCCommit, oldWCChange, res.OpID)
}

func (a *App) continueWorkingCopySync(p *ProjectUIState) {
	q := &p.chunkRevert
	if len(q.pending) > 0 {
		a.pumpChunkRevertQueue(p)
		return
	}
	syncSeq := q.seq
	opsLimit := a.chunkRevertOpsFetchLimit(p)
	q.syncing = true
	proj := p.Project
	ctx := p.bgContext()
	a.goBG(func() {
		nextRes, err := proj.SyncWorkingCopyHead(ctx, false, true, opsLimit)
		a.postUI(func() {
			q.syncing = false
			if a.isProjectClosed(p) {
				p.chunkRevert = chunkRevertQueue{}
				return
			}
			if err != nil {
				q.pending = nil
				q.active = false
				q.nextOpID = ""
				q.nextCommitID = ""
				q.needFullRefresh = false
				p.StatusErr = a.localizeRemoteError(err)
				a.drainChunkRevertAfterSync(p)
				a.RefreshProject(p, true)
				return
			}
			a.applyWorkingCopySync(p, nextRes, syncSeq, false)
		})
	})
}

func (a *App) syncWCActiveDiffAfterRevert(p *ProjectUIState, res workspace.WorkingCopySyncResult) {
	if p.ActiveView != ViewWorkingCopy || res.WorkingCopy == nil {
		return
	}
	inWC := false
	for _, f := range res.WCFiles {
		if f.Path == p.WCSelectedFile {
			inWC = true
			break
		}
	}
	if inWC && !p.DiffLoading && p.DiffResult != nil && p.DiffResult.Path == p.WCSelectedFile &&
		p.SplitDiff.ready() && p.SplitDiff.model.FilePath == p.WCSelectedFile {
		if p.WCSelectedFileSig != nil {
			p.WCSelectedFileSig.Set(p.WCSelectedFile)
		}
		p.diffLoadedKey = diffLoadKey{
			opID:             res.OpID,
			afterRev:         res.WorkingCopy.CommitID,
			filePath:         p.WCSelectedFile,
			ignoreWhitespace: p.DiffIgnoreWhitespace,
		}
		p.DiffAnnotations.source.opID = res.OpID
		p.DiffAnnotations.source.afterRev = res.WorkingCopy.CommitID
		if p.DiffAnnotations.shown {
			a.refreshDiffAnnotationsSilent(p)
		}
		p.bumpData()
		return
	}
	a.ensureWorkingCopyDiffSelected(p, res.WorkingCopy.CommitID)
}

func (a *App) drainChunkRevertAfterSync(p *ProjectUIState) {
	if p == nil {
		return
	}
	q := &p.chunkRevert
	cbs := q.afterSync
	q.afterSync = nil
	if q.waitingWrite {
		q.waitingWrite = false
		p.syncLoading("")
	}
	for _, fn := range cbs {
		if fn != nil {
			fn()
		}
	}
}
