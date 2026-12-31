package uiapp

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/jj"
)

// WCSelectionMode 表示工作副本的 AI 生成范围选择状态。
// 零值为 WCSelectionAll，确保新建或零值 ProjectUIState 默认表示全部变更。
type WCSelectionMode uint8

const (
	WCSelectionAll WCSelectionMode = iota
	WCSelectionSubset
	WCSelectionInvalidated
)

// String 返回 WCSelectionMode 的稳定文本标签。
func (m WCSelectionMode) String() string {
	switch m {
	case WCSelectionAll:
		return "all"
	case WCSelectionSubset:
		return "subset"
	case WCSelectionInvalidated:
		return "invalidated"
	default:
		return "unknown"
	}
}

type wcSelectionSnapshot struct {
	opID         string
	commitID     string
	mode         WCSelectionMode
	checkedPaths []string
	partialPaths []string
}

func (p *ProjectUIState) bumpWCSelectionVersion() {
	if p == nil {
		return
	}
	p.WCSelectionVersion++
}

func (p *ProjectUIState) invalidateWCSelection() {
	if p == nil || p.WCSelectionMode == WCSelectionInvalidated {
		return
	}
	p.WCSelectionMode = WCSelectionInvalidated
	p.WCSelectionVersion++
}

// invalidateWCSelection 将工作副本选择状态置为 Invalidated（若尚未失效则递增版本）。
func (a *App) invalidateWCSelection(p *ProjectUIState) {
	if p == nil {
		return
	}
	p.invalidateWCSelection()
}

// resetWCSelectionToAll 供用户显式选择“全部变更”时调用，清除残余勾选、当前 WC 局部选择与未校验标记。
func (a *App) resetWCSelectionToAll(p *ProjectUIState) {
	if p == nil {
		return
	}
	changed := p.WCSelectionMode != WCSelectionAll || len(p.wcPartialUnverified) > 0
	for _, ptr := range p.wcCheckPtrs {
		if ptr != nil && *ptr {
			*ptr = false
			changed = true
		}
	}
	wcCommit := a.wcPartialCommitID(p)
	if byPath := a.partialSelections[p.ID]; byPath != nil && p.OpID != "" && wcCommit != "" {
		for path, ch := range byPath {
			if ch.OpID == p.OpID && ch.CommitID == wcCommit {
				delete(byPath, path)
				changed = true
			}
		}
		if len(byPath) == 0 {
			delete(a.partialSelections, p.ID)
		}
		if a.partialDlg.open && a.partialDlg.projectID == p.ID &&
			(a.partialDlg.batch || (a.partialDlg.change.OpID == p.OpID && a.partialDlg.change.CommitID == wcCommit)) {
			a.closePartialDialog()
		}
	}
	p.wcPartialUnverified = nil
	p.WCSelectionMode = WCSelectionAll
	if changed {
		p.WCSelectionVersion++
	}
	p.bumpData()
}

// resetWCSelectionForNewCommit 在已确认提交完成后按新目标将工作副本选择重置为 All。
func (a *App) resetWCSelectionForNewCommit(p *ProjectUIState) {
	if p == nil {
		return
	}
	changed := p.WCSelectionMode != WCSelectionAll || len(p.wcPartialUnverified) > 0
	for _, ptr := range p.wcCheckPtrs {
		if ptr != nil && *ptr {
			*ptr = false
			changed = true
		}
	}
	if a.hasAnyActiveWCPartial(p) {
		changed = true
	}
	a.clearPartialSelectionsForCommit(p.ID)
	p.wcPartialUnverified = nil
	p.WCSelectionMode = WCSelectionAll
	if changed {
		p.WCSelectionVersion++
	}
	p.bumpData()
}

func (a *App) captureWCSelectionSnapshot(p *ProjectUIState) wcSelectionSnapshot {
	if p == nil {
		return wcSelectionSnapshot{}
	}
	snap := wcSelectionSnapshot{
		opID:     p.OpID,
		commitID: a.wcPartialCommitID(p),
		mode:     p.WCSelectionMode,
	}
	for path, ptr := range p.wcCheckPtrs {
		if ptr != nil && *ptr {
			snap.checkedPaths = append(snap.checkedPaths, path)
		}
	}
	if snap.opID != "" && snap.commitID != "" {
		for path, ch := range a.partialSelections[p.ID] {
			if ch.OpID == snap.opID && ch.CommitID == snap.commitID && partialFileHasSelection(ch) {
				snap.partialPaths = append(snap.partialPaths, path)
			}
		}
	}
	return snap
}

func (a *App) isCurrentWCPartialChange(p *ProjectUIState, change jj.PartialChange) bool {
	if p == nil || p.OpID == "" {
		return false
	}
	wcCommit := a.wcPartialCommitID(p)
	return wcCommit != "" && change.OpID == p.OpID && change.CommitID == wcCommit
}

func (a *App) hasActiveWCSelectionForPath(p *ProjectUIState, path string) bool {
	if p == nil || path == "" {
		return false
	}
	if _, ok := a.wcPartialChange(p, path); ok {
		return true
	}
	if ptr := p.wcCheckPtrs[path]; ptr != nil && *ptr {
		return true
	}
	return false
}

func (a *App) hasAnyActiveWCPartial(p *ProjectUIState) bool {
	if p == nil || p.OpID == "" {
		return false
	}
	wcCommit := a.wcPartialCommitID(p)
	if wcCommit == "" {
		return false
	}
	for _, ch := range a.partialSelections[p.ID] {
		if ch.OpID == p.OpID && ch.CommitID == wcCommit && partialFileHasSelection(ch) {
			return true
		}
	}
	return false
}

func (a *App) clearWCUnverified(p *ProjectUIState, path string) {
	if p == nil || len(p.wcPartialUnverified) == 0 {
		return
	}
	delete(p.wcPartialUnverified, path)
	if len(p.wcPartialUnverified) == 0 {
		p.wcPartialUnverified = nil
	}
}

func (a *App) markWCUnverified(p *ProjectUIState, path string) {
	if p == nil || path == "" {
		return
	}
	if p.wcPartialUnverified == nil {
		p.wcPartialUnverified = make(map[string]bool)
	}
	p.wcPartialUnverified[path] = true
}

// verifyWCPartialPatch 在重绑后核对路径对应的快照补丁；不匹配时使工作副本选择进入 Invalidated。
func (a *App) verifyWCPartialPatch(p *ProjectUIState, path string, snapshotPatch editor.FilePatch) bool {
	if p == nil {
		return false
	}
	ch, ok := a.wcPartialChange(p, path)
	if !ok {
		return false
	}
	if !wcFilePatchesEqual(ch.Patch, snapshotPatch) {
		a.invalidateWCSelection(p)
		return false
	}
	a.clearWCUnverified(p, path)
	return true
}

func (p *ProjectUIState) recomputeWCSelectionCoverage(a *App) {
	if p == nil || p.WCSelectionMode == WCSelectionInvalidated {
		return
	}
	fullCount := 0
	hasPartial := false
	for _, f := range p.WCFiles {
		if a != nil {
			switch a.wcFileCheckState(p, f.Path).state {
			case ui.CheckOn:
				fullCount++
			case ui.CheckMixed:
				hasPartial = true
			}
			continue
		}
		if ptr := p.wcCheckPtrs[f.Path]; ptr != nil && *ptr {
			fullCount++
		}
	}
	next := WCSelectionAll
	switch {
	case hasPartial:
		next = WCSelectionSubset
	case fullCount == 0:
		next = WCSelectionAll
	case len(p.WCFiles) > 0 && fullCount == len(p.WCFiles):
		next = WCSelectionAll
	default:
		next = WCSelectionSubset
	}
	if next != p.WCSelectionMode {
		p.WCSelectionMode = next
		p.WCSelectionVersion++
	}
}

func (a *App) recomputeWCSelectionAfterUserChange(p *ProjectUIState, allowClearInvalidated bool) {
	if p == nil {
		return
	}
	if p.WCSelectionMode == WCSelectionInvalidated && !allowClearInvalidated {
		p.WCSelectionVersion++
		return
	}
	fullCount := 0
	hasPartial := false
	for _, f := range p.WCFiles {
		st := a.wcFileCheckState(p, f.Path)
		switch st.state {
		case ui.CheckOn:
			fullCount++
		case ui.CheckMixed:
			hasPartial = true
		}
	}
	switch {
	case hasPartial:
		p.WCSelectionMode = WCSelectionSubset
	case fullCount == 0:
		p.WCSelectionMode = WCSelectionAll
	case len(p.WCFiles) > 0 && fullCount == len(p.WCFiles):
		p.WCSelectionMode = WCSelectionAll
	default:
		p.WCSelectionMode = WCSelectionSubset
	}
	p.WCSelectionVersion++
}

func (a *App) clearPartialSelectionsRaw(projectID string) {
	delete(a.partialSelections, projectID)
	if a.partialDlg.projectID == projectID {
		a.ensurePartialDialogSignals()
		openSig, revSig, msgSig := a.partialDlg.openSig, a.partialDlg.revSig, a.partialDlg.msgSig
		a.partialDlg = partialDialog{openSig: openSig, revSig: revSig, msgSig: msgSig}
		openSig.Set(false)
		revSig.Set(revSig.Peek() + 1)
	}
}

// clearPartialSelectionsForCommit 仅用于已确认提交（或混合提交 split 已成功需由调用方显式置 Invalidated）的场景。
func (a *App) clearPartialSelectionsForCommit(projectID string) {
	a.clearPartialSelectionsRaw(projectID)
}

func (a *App) clearPartialSelectionsForProject(p *ProjectUIState) {
	if p == nil {
		return
	}
	hadActiveWC := a.hasAnyActiveWCPartial(p)
	a.clearPartialSelectionsRaw(p.ID)
	p.wcPartialUnverified = nil
	if hadActiveWC {
		a.invalidateWCSelection(p)
	}
}

// wcAISelectionScope 冻结并校验供 AI 生成使用的 jj.ChangeScope。
// 若状态为 Invalidated、存在未校验的重绑补丁、或摘要与记录状态不一致，则返回错误并拦截生成。
func (a *App) wcAISelectionScope(p *ProjectUIState) (jj.ChangeScope, WCSelectionMode, error) {
	if p == nil {
		return jj.ChangeScope{}, WCSelectionInvalidated, jj.ErrInvalidScope
	}
	if p.WCSelectionMode == WCSelectionInvalidated {
		return jj.ChangeScope{}, WCSelectionInvalidated, fmt.Errorf("working copy selection is invalidated: %w", jj.ErrSelectionStale)
	}
	summary := a.wcSelectionSummary(p)
	switch p.WCSelectionMode {
	case WCSelectionAll:
		if len(summary.partialChanges) > 0 || (len(summary.fullPaths) > 0 && len(summary.fullPaths) < len(p.WCFiles)) {
			a.invalidateWCSelection(p)
			return jj.ChangeScope{}, WCSelectionInvalidated, fmt.Errorf("working copy selection diverged from all: %w", jj.ErrSelectionStale)
		}
		return jj.ChangeScope{Mode: jj.ChangeScopeAll}, WCSelectionAll, nil
	case WCSelectionSubset:
		if len(summary.fullPaths)+len(summary.partialChanges) == 0 {
			a.invalidateWCSelection(p)
			return jj.ChangeScope{}, WCSelectionInvalidated, fmt.Errorf("working copy subset selection is empty: %w", jj.ErrSelectionStale)
		}
		partials := make([]jj.PartialChange, len(summary.partialChanges))
		for i, ch := range summary.partialChanges {
			if p.wcPartialUnverified[ch.Path] {
				a.invalidateWCSelection(p)
				return jj.ChangeScope{}, WCSelectionInvalidated, fmt.Errorf("partial selection %q requires patch verification: %w", ch.Path, jj.ErrSelectionStale)
			}
			partials[i] = clonePartialChangeDeep(ch)
		}
		scope := jj.ChangeScope{
			Mode:           jj.ChangeScopeSubset,
			FullPaths:      slices.Clone(summary.fullPaths),
			PartialChanges: partials,
		}
		if err := scope.Validate(); err != nil {
			a.invalidateWCSelection(p)
			return jj.ChangeScope{}, WCSelectionInvalidated, err
		}
		return scope, WCSelectionSubset, nil
	default:
		return jj.ChangeScope{}, WCSelectionInvalidated, fmt.Errorf("unknown working copy selection mode %d: %w", p.WCSelectionMode, jj.ErrInvalidScope)
	}
}

func clonePartialChangeDeep(ch jj.PartialChange) jj.PartialChange {
	cp := ch
	cp.Selected = slices.Clone(ch.Selected)
	if ch.SelectedLines != nil {
		cp.SelectedLines = make([][]bool, len(ch.SelectedLines))
		for i, row := range ch.SelectedLines {
			cp.SelectedLines[i] = slices.Clone(row)
		}
	}
	if ch.Patch.Hunks != nil {
		cp.Patch.Hunks = make([]editor.PatchHunk, len(ch.Patch.Hunks))
		for i, h := range ch.Patch.Hunks {
			h.Lines = slices.Clone(h.Lines)
			cp.Patch.Hunks[i] = h
		}
	}
	return cp
}

func wcFilePatchesEqual(a, b editor.FilePatch) bool {
	if a.OldName != b.OldName || a.NewName != b.NewName ||
		a.OldMode != b.OldMode || a.NewMode != b.NewMode ||
		a.Copy != b.Copy || a.Binary != b.Binary ||
		len(a.Hunks) != len(b.Hunks) {
		return false
	}
	for i := range a.Hunks {
		ah, bh := a.Hunks[i], b.Hunks[i]
		if ah.OldStart != bh.OldStart || ah.OldLines != bh.OldLines ||
			ah.NewStart != bh.NewStart || ah.NewLines != bh.NewLines ||
			ah.Section != bh.Section || !slices.Equal(ah.Lines, bh.Lines) {
			return false
		}
	}
	return true
}
