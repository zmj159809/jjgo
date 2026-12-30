package uiapp

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

const (
	conflictUndoMaxSteps        = 100
	conflictUndoTextMergeWindow = time.Second
)

type conflictUndoKind uint8

const (
	conflictUndoAction conflictUndoKind = iota
	conflictUndoText
)

type conflictSideSnapshot struct {
	applied  bool
	selected []bool
}

type conflictBlockSnapshot struct {
	resultText     string
	resultModified bool
	done           bool
	leftApplied    bool
	rightApplied   bool
	leftSelected   []bool
	rightSelected  []bool
	leftSideIdx    int
	rightSideIdx   int
	addedSides     []conflictSideSnapshot
}

type conflictUndoSnapshot struct {
	blocks           []conflictBlockSnapshot
	fullResultEdited bool
	fullResultText   string
	resultRanges     []conflictLineRange
	gapResults       []conflictLineRange
	gapExpanded      []bool
	activeBlock      int
}

func isConflictUndoInput(ev editor.InputEvent) bool {
	return (ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyZ && (ev.Mods == ui.Ctrl || ev.Mods == ui.Cmd)) ||
		(ev.Kind == editor.InputCommand && ev.Text == "undo")
}

func isConflictRedoInput(ev editor.InputEvent) bool {
	return (ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyY && (ev.Mods == ui.Ctrl || ev.Mods == ui.Cmd)) ||
		(ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyZ && (ev.Mods == ui.Ctrl|ui.Shift || ev.Mods == ui.Cmd|ui.Shift)) ||
		(ev.Kind == editor.InputCommand && ev.Text == "redo")
}

func clampConflictBlock(idx, count int) int {
	if count <= 0 {
		return 0
	}
	return max(0, min(idx, count-1))
}

func (ms *conflictMergeState) captureSnapshot(d *conflictDocument, activeBlock int) conflictUndoSnapshot {
	blocks := make([]conflictBlockSnapshot, len(d.blocks))
	for i := range d.blocks {
		b := &d.blocks[i]
		var resText string
		var resMod bool
		if b.result.Buffer != nil {
			resText = bufferText(b.result.Buffer)
			resMod = b.result.Buffer.Modified()
		}
		addedSnaps := make([]conflictSideSnapshot, len(b.addedSides))
		for si := range b.addedSides {
			addedSnaps[si] = conflictSideSnapshot{
				applied:  b.addedSides[si].Applied,
				selected: slices.Clone(b.addedSides[si].Selected),
			}
		}
		// 保持当前视图侧的勾选/应用状态与快照一致，但不修改原 block。
		if b.leftSideIdx >= 0 && b.leftSideIdx < len(addedSnaps) {
			addedSnaps[b.leftSideIdx] = conflictSideSnapshot{
				applied:  b.leftApplied,
				selected: slices.Clone(b.leftSelected),
			}
		}
		if b.rightSideIdx >= 0 && b.rightSideIdx < len(addedSnaps) && b.rightSideIdx != b.leftSideIdx {
			addedSnaps[b.rightSideIdx] = conflictSideSnapshot{
				applied:  b.rightApplied,
				selected: slices.Clone(b.rightSelected),
			}
		}
		blocks[i] = conflictBlockSnapshot{
			resultText:     resText,
			resultModified: resMod,
			done:           b.done,
			leftApplied:    b.leftApplied,
			rightApplied:   b.rightApplied,
			leftSelected:   slices.Clone(b.leftSelected),
			rightSelected:  slices.Clone(b.rightSelected),
			leftSideIdx:    b.leftSideIdx,
			rightSideIdx:   b.rightSideIdx,
			addedSides:     addedSnaps,
		}
	}
	var fullText string
	if ms.resultEd.Buffer != nil {
		fullText = bufferText(ms.resultEd.Buffer)
	}
	gapResults := make([]conflictLineRange, len(ms.gaps))
	gapExpanded := make([]bool, len(ms.gaps))
	for i := range ms.gaps {
		gapResults[i] = ms.gaps[i].result
		gapExpanded[i] = ms.gaps[i].expanded
	}
	return conflictUndoSnapshot{
		blocks:           blocks,
		fullResultEdited: d.fullResultEdited,
		fullResultText:   fullText,
		resultRanges:     slices.Clone(ms.resultRanges),
		gapResults:       gapResults,
		gapExpanded:      gapExpanded,
		activeBlock:      clampConflictBlock(activeBlock, len(d.blocks)),
	}
}

func (ms *conflictMergeState) syncBaseline(d *conflictDocument, activeBlock int) {
	if !ms.ready || d == nil {
		return
	}
	ms.lastSyncedSnapshot = ms.captureSnapshot(d, activeBlock)
	ms.hasSyncedSnapshot = true
}

func (ms *conflictMergeState) syncFoldBaseline() {
	if !ms.hasSyncedSnapshot || len(ms.lastSyncedSnapshot.gapExpanded) != len(ms.gaps) {
		return
	}
	for i := range ms.gaps {
		ms.lastSyncedSnapshot.gapExpanded[i] = ms.gaps[i].expanded
	}
}

func (ms *conflictMergeState) pushUndoSnapshot(snap conflictUndoSnapshot, kind conflictUndoKind) {
	ms.undoStack = append(ms.undoStack, snap)
	if len(ms.undoStack) > conflictUndoMaxSteps {
		trimmed := make([]conflictUndoSnapshot, conflictUndoMaxSteps)
		copy(trimmed, ms.undoStack[len(ms.undoStack)-conflictUndoMaxSteps:])
		ms.undoStack = trimmed
	}
	ms.redoStack = nil
	ms.lastUndoKind = kind
}

func (ms *conflictMergeState) recordUndo(d *conflictDocument, activeBlock int) {
	if !ms.ready || d == nil {
		return
	}
	ms.pushUndoSnapshot(ms.captureSnapshot(d, activeBlock), conflictUndoAction)
	ms.lastTextEditAt = time.Time{}
}

func (ms *conflictMergeState) applySnapshot(d *conflictDocument, s *conflictUIState, snap conflictUndoSnapshot) {
	if len(snap.blocks) != len(d.blocks) {
		return
	}
	prevBlock := s.block
	if len(ms.lastBlockVersions) < len(d.blocks) {
		ms.lastBlockVersions = make([]uint64, len(d.blocks))
	}
	sidesChanged := false
	for i := range d.blocks {
		b := &d.blocks[i]
		bs := snap.blocks[i]
		if len(bs.addedSides) == len(b.addedSides) {
			for si := range b.addedSides {
				b.addedSides[si].Applied = bs.addedSides[si].applied
				b.addedSides[si].Selected = slices.Clone(bs.addedSides[si].selected)
			}
		}
		if len(b.addedSides) > 0 && bs.leftSideIdx >= 0 && bs.leftSideIdx < len(b.addedSides) && bs.rightSideIdx >= 0 && bs.rightSideIdx < len(b.addedSides) {
			if b.leftSideIdx != bs.leftSideIdx || b.rightSideIdx != bs.rightSideIdx {
				b.leftSideIdx = bs.leftSideIdx
				b.rightSideIdx = bs.rightSideIdx
				b.refreshViewSides()
				sidesChanged = true
			}
		}
		b.done = bs.done
		b.leftApplied = bs.leftApplied
		b.rightApplied = bs.rightApplied
		b.leftSelected = slices.Clone(bs.leftSelected)
		b.rightSelected = slices.Clone(bs.rightSelected)

		curText := ""
		curMod := false
		if b.result.Buffer != nil {
			curText = bufferText(b.result.Buffer)
			curMod = b.result.Buffer.Modified()
		}
		if b.result.Buffer == nil || curText != bs.resultText || curMod != bs.resultModified {
			if !bs.resultModified {
				b.result = blockEditor(bs.resultText, false)
			} else {
				b.result = blockEditor(b.baseText, false)
				b.result.Buffer.Edit(editor.Edit{Start: 0, End: b.result.Buffer.Len(), Text: bs.resultText})
			}
		}
		ms.lastBlockVersions[i] = b.result.Buffer.Version()
	}

	d.fullResultEdited = snap.fullResultEdited
	if ms.resultEd.Buffer != nil {
		if bufferText(ms.resultEd.Buffer) != snap.fullResultText {
			ms.resultEd.Buffer.Edit(editor.Edit{Start: 0, End: ms.resultEd.Buffer.Len(), Text: snap.fullResultText})
		}
		ms.lastResultVersion = ms.resultEd.Buffer.Version()
	}
	if len(snap.resultRanges) == len(ms.resultRanges) {
		ms.resultRanges = slices.Clone(snap.resultRanges)
	}
	if len(snap.gapResults) == len(ms.gaps) && len(snap.gapExpanded) == len(ms.gaps) {
		for i := range ms.gaps {
			ms.gaps[i].result = snap.gapResults[i]
			ms.gaps[i].expanded = snap.gapExpanded[i]
		}
	}

	if sidesChanged && ms.ready {
		ms.sidePanesDirty = true
	}
	ms.highlightsDirty = true
	ms.foldsDirty = true
	s.block = clampConflictBlock(snap.activeBlock, len(d.blocks))
	if s.block != prevBlock {
		ms.pendingScrollBlock = s.block
	}
	s.err = ""
	ms.lastUndoKind = conflictUndoAction
	ms.lastTextEditAt = time.Time{}
	ms.syncBaseline(d, s.block)
}

func (a *App) conflictStepEditable(p *ProjectUIState) (*conflictUIState, *conflictDocument, bool) {
	if p == nil || p.ActiveView != ViewConflict {
		return nil, nil, false
	}
	s := &p.ConflictUI
	if s.busy || p.writing || p.guardOps > 0 || s.rev.CommitID != s.head.Commit || s.doc == nil || !s.doc.mergeState.ready {
		return nil, nil, false
	}
	return s, s.doc, true
}

func (a *App) undoConflictStep(p *ProjectUIState) bool {
	s, d, ok := a.conflictStepEditable(p)
	if !ok {
		return false
	}
	ms := &d.mergeState
	ms.syncExternalBlockEdits(d, s.block)
	ms.syncFromResultEditor(d, s.block)
	if len(ms.undoStack) == 0 {
		return false
	}
	cur := ms.captureSnapshot(d, s.block)
	prev := ms.undoStack[len(ms.undoStack)-1]
	ms.undoStack = ms.undoStack[:len(ms.undoStack)-1]
	ms.redoStack = append(ms.redoStack, cur)
	ms.applySnapshot(d, s, prev)
	return true
}

func (a *App) redoConflictStep(p *ProjectUIState) bool {
	s, d, ok := a.conflictStepEditable(p)
	if !ok {
		return false
	}
	ms := &d.mergeState
	ms.syncExternalBlockEdits(d, s.block)
	ms.syncFromResultEditor(d, s.block)
	if len(ms.redoStack) == 0 {
		return false
	}
	cur := ms.captureSnapshot(d, s.block)
	next := ms.redoStack[len(ms.redoStack)-1]
	ms.redoStack = ms.redoStack[:len(ms.redoStack)-1]
	ms.undoStack = append(ms.undoStack, cur)
	ms.applySnapshot(d, s, next)
	return true
}
