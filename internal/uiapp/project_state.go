package uiapp

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/jj"
	"jjgo/internal/review"
	"jjgo/internal/workspace"
)

// ViewKind identifies the active primary workspace view.
type ViewKind uint8

const (
	ViewLog ViewKind = iota
	ViewWorkingCopy
	ViewCompare
	ViewOperations
)

// ProjectUIState holds isolated per-repository UI, selection, diff, preview, review, and layout state.
type ProjectUIState struct {
	ID      string
	Name    string
	Path    string
	Project *workspace.Project

	ReviewStore    *review.Store
	ReviewStoreErr string
	GitRefBackend  *review.GitRefBackend
	ReviewBusy     bool

	OpID        string
	Revisions   []jj.Revision
	GraphRows   []jj.GraphRow
	WorkingCopy *jj.Revision
	Bookmarks   []jj.Bookmark
	Tags        []jj.Tag
	Remotes     []jj.Remote
	Operations  []jj.Operation

	ActiveView   ViewKind
	RevsetQuery  string
	RevsetPreset string
	ReviewFilter string // "all", "others", "unreviewed", "pending", "confirmed", "stale"

	LogList          ui.ListState
	LogSelection     ui.Selection[string]
	SelectedRow      int
	SelectedCommitID string
	SelectedChangeID string

	CompareBaseCommitID string
	CompareBaseLabel    string

	ReviewNoteText     string
	ReviewNoteChangeID string
	ReviewNoteDirty    bool
	reviewCheckPtrs    map[string]*bool

	Files           []jj.ChangedFile
	FileTree        ui.OutlineState[string]
	FileTreeData    fileTreeData
	FileSelectedRow int
	SelectedFile    string

	WCFiles           []jj.ChangedFile
	WCFileTree        ui.OutlineState[string]
	WCFileTreeData    fileTreeData
	WCFileSelectedRow int
	WCSelectedFile    string
	WCDescText        string
	WCDescDirty       bool
	wcCheckPtrs       map[string]*bool

	CompareFromInput       string
	CompareToInput         string
	CompareFromRev         string
	CompareToRev           string
	CompareFiles           []jj.ChangedFile
	CompareFileTree        ui.OutlineState[string]
	CompareFileTreeData    fileTreeData
	CompareFileSelectedRow int
	CompareSelectedFile    string
	CompareSplitRatio      float32
	CompareLoading         bool
	CompareErr             string
	CompareGen             uint64

	OpList        ui.ListState
	OpSelectedRow int
	SelectedOpID  string
	OpShowText    string
	OpShowLoading bool
	OpShowErr     string

	DiffState   editor.DiffState
	DiffLayout  editor.DiffLayout
	DiffResult  *jj.DiffResult
	DiffLoading bool
	DiffErr     string
	Preview     PreviewState

	RefsSplitRatio   float32
	LogSplitRatio    float32
	DetailSplitRatio float32
	WCSplitRatio     float32
	OpsSplitRatio    float32

	RefsSearch      string
	LocalExpanded   bool
	RemotesExpanded bool
	TagsExpanded    bool

	Loading     bool
	BusyMsg     string
	StatusErr   string
	SyncWarning string
	ToastMsg    string
	RefreshGen  uint64
	DiffGen     uint64
	OpShowGen   uint64
}

func newProjectUIState(proj *workspace.Project, store *review.Store, diffLayout editor.DiffLayout, activeView ViewKind, revsetPreset string) *ProjectUIState {
	if revsetPreset == "" {
		revsetPreset = "default"
	}
	return &ProjectUIState{
		ID:                     proj.ID,
		Name:                   proj.Name,
		Path:                   proj.Path,
		Project:                proj,
		ReviewStore:            store,
		ActiveView:             activeView,
		RevsetPreset:           revsetPreset,
		RevsetQuery:            revsetForPreset(revsetPreset),
		ReviewFilter:           "all",
		SelectedRow:            -1,
		FileSelectedRow:        -1,
		WCFileSelectedRow:      -1,
		CompareFileSelectedRow: -1,
		OpSelectedRow:          -1,
		wcCheckPtrs:            make(map[string]*bool),
		reviewCheckPtrs:        make(map[string]*bool),
		DiffLayout:             diffLayout,
		Preview:                PreviewState{SideSplitRatio: 50},
		RefsSplitRatio:         20,
		LogSplitRatio:          56,
		DetailSplitRatio:       40,
		WCSplitRatio:           38,
		CompareSplitRatio:      34,
		OpsSplitRatio:          48,
		LocalExpanded:          true,
		RemotesExpanded:        true,
		TagsExpanded:           true,
	}
}

func revsetForPreset(preset string) string {
	switch preset {
	case "all":
		return "all()"
	case "mine":
		return "mine()"
	case "conflicts":
		return "conflicts()"
	default:
		return ""
	}
}

func (p *ProjectUIState) selectedRevision() *jj.Revision {
	if p.SelectedCommitID != "" {
		for i := range p.Revisions {
			if p.Revisions[i].CommitID == p.SelectedCommitID {
				return &p.Revisions[i]
			}
		}
	}
	if p.SelectedRow >= 0 && p.SelectedRow < len(p.Revisions) {
		return &p.Revisions[p.SelectedRow]
	}
	return nil
}

func (p *ProjectUIState) visibleLogRevisions(aliases []string) ([]jj.Revision, []jj.GraphRow) {
	if p.ReviewFilter == "" || p.ReviewFilter == "all" {
		return p.Revisions, p.GraphRows
	}
	var filtered []jj.Revision
	for _, r := range p.Revisions {
		isOther, eff := p.evaluateReview(r, aliases)
		if !isOther {
			continue
		}
		switch p.ReviewFilter {
		case "others":
			filtered = append(filtered, r)
		case "unreviewed":
			if eff == review.EffectiveUnreviewed {
				filtered = append(filtered, r)
			}
		case "pending":
			if eff == review.EffectivePending {
				filtered = append(filtered, r)
			}
		case "confirmed":
			if eff == review.EffectiveConfirmed {
				filtered = append(filtered, r)
			}
		case "stale":
			if eff == review.EffectiveStale {
				filtered = append(filtered, r)
			}
		}
	}
	return filtered, jj.BuildGraph(filtered)
}

func (p *ProjectUIState) evaluateReview(rev jj.Revision, aliases []string) (bool, review.EffectiveStatus) {
	var recPtr *review.Record
	if p.ReviewStore != nil {
		if rec, ok := p.ReviewStore.Get(rev.ChangeID); ok {
			recPtr = &rec
		}
	}
	return review.Evaluate(rev, recPtr, aliases)
}

func (p *ProjectUIState) unreviewedCount(aliases []string) int {
	n := 0
	for _, r := range p.Revisions {
		isOther, eff := p.evaluateReview(r, aliases)
		if isOther && eff != review.EffectiveConfirmed {
			n++
		}
	}
	return n
}

func (p *ProjectUIState) selectedCompareRevisions() (*jj.Revision, *jj.Revision, bool) {
	if p.LogSelection.Len() != 2 {
		return nil, nil, false
	}
	var chosen []*jj.Revision
	for i := range p.Revisions {
		if p.LogSelection.Has(p.Revisions[i].CommitID) {
			cp := p.Revisions[i]
			chosen = append(chosen, &cp)
		}
	}
	if len(chosen) != 2 {
		return nil, nil, false
	}
	// p.Revisions is newest-first in jj log; older is chosen[1] (From), newer is chosen[0] (To).
	return chosen[1], chosen[0], true
}

func (p *ProjectUIState) selectedOperation() *jj.Operation {
	if p.OpSelectedRow >= 0 && p.OpSelectedRow < len(p.Operations) {
		return &p.Operations[p.OpSelectedRow]
	}
	return nil
}

func (p *ProjectUIState) conflictCount() int {
	n := 0
	for _, r := range p.Revisions {
		if r.Conflict {
			n++
		}
	}
	return n
}

func (p *ProjectUIState) wcCheckPtr(path string) *bool {
	if p.wcCheckPtrs == nil {
		p.wcCheckPtrs = make(map[string]*bool)
	}
	if ptr, ok := p.wcCheckPtrs[path]; ok {
		return ptr
	}
	v := false
	p.wcCheckPtrs[path] = &v
	return &v
}

func (p *ProjectUIState) reviewFileCheckPtr(changeID, filePath string) *bool {
	if p.reviewCheckPtrs == nil {
		p.reviewCheckPtrs = make(map[string]*bool)
	}
	key := changeID + "\x00" + filePath
	if ptr, ok := p.reviewCheckPtrs[key]; ok {
		return ptr
	}
	checked := false
	if p.ReviewStore != nil {
		if rec, ok := p.ReviewStore.Get(changeID); ok {
			checked = rec.ReviewedFiles[filePath]
		}
	}
	p.reviewCheckPtrs[key] = &checked
	return &checked
}

// invalidateReviewCheckboxes drops cached per-file review checkboxes so a later re-render
// re-derives them from the store after a sync merges remote records.
func (p *ProjectUIState) invalidateReviewCheckboxes() {
	p.reviewCheckPtrs = make(map[string]*bool)
}

func (p *ProjectUIState) syncReviewNoteFromStore(rev *jj.Revision) {
	if rev == nil {
		p.ReviewNoteChangeID = ""
		p.ReviewNoteText = ""
		p.ReviewNoteDirty = false
		return
	}
	if p.ReviewNoteChangeID == rev.ChangeID && p.ReviewNoteDirty {
		return
	}
	p.ReviewNoteChangeID = rev.ChangeID
	p.ReviewNoteDirty = false
	if p.ReviewStore != nil {
		if rec, ok := p.ReviewStore.Get(rev.ChangeID); ok {
			p.ReviewNoteText = rec.Note
			return
		}
	}
	p.ReviewNoteText = ""
}

func (p *ProjectUIState) syncWCCheckboxes(files []jj.ChangedFile) {
	if p.wcCheckPtrs == nil {
		p.wcCheckPtrs = make(map[string]*bool)
	}
	valid := make(map[string]bool, len(files))
	for _, f := range files {
		valid[f.Path] = true
		if _, ok := p.wcCheckPtrs[f.Path]; !ok {
			v := false
			p.wcCheckPtrs[f.Path] = &v
		}
	}
	for k := range p.wcCheckPtrs {
		if !valid[k] {
			delete(p.wcCheckPtrs, k)
		}
	}
}

func (p *ProjectUIState) setAllWCChecked(checked bool) {
	for _, f := range p.WCFiles {
		*p.wcCheckPtr(f.Path) = checked
	}
}

func (p *ProjectUIState) checkedWCPaths() []string {
	var paths []string
	for _, f := range p.WCFiles {
		if *p.wcCheckPtr(f.Path) {
			paths = append(paths, f.Path)
		}
	}
	return paths
}

func (p *ProjectUIState) resolveSelectionRow(revs []jj.Revision) int {
	if len(revs) == 0 {
		return -1
	}
	if p.SelectedCommitID != "" {
		for i, r := range revs {
			if r.CommitID == p.SelectedCommitID {
				return i
			}
		}
	}
	if p.SelectedChangeID != "" {
		for i, r := range revs {
			if r.ChangeID == p.SelectedChangeID {
				return i
			}
		}
	}
	for i, r := range revs {
		if r.CurrentWorkingCopy {
			return i
		}
	}
	return 0
}

func (p *ProjectUIState) resolveOpSelectionRow(ops []jj.Operation) int {
	if len(ops) == 0 {
		return -1
	}
	if p.SelectedOpID != "" {
		for i, op := range ops {
			if op.ID == p.SelectedOpID {
				return i
			}
		}
	}
	return 0
}

func (p *ProjectUIState) localBookmarks() []jj.Bookmark {
	var out []jj.Bookmark
	for _, bm := range p.Bookmarks {
		if !bm.IsRemote() {
			out = append(out, bm)
		}
	}
	return out
}

func (p *ProjectUIState) remoteBookmarks() []jj.Bookmark {
	var out []jj.Bookmark
	for _, bm := range p.Bookmarks {
		if bm.IsRemote() {
			out = append(out, bm)
		}
	}
	return out
}

func (p *ProjectUIState) findRevisionByCommitID(commitID string) *jj.Revision {
	if commitID == "" {
		return nil
	}
	for i := range p.Revisions {
		if p.Revisions[i].CommitID == commitID {
			return &p.Revisions[i]
		}
	}
	return nil
}

func (p *ProjectUIState) revisionLabel(commitID string) string {
	if rev := p.findRevisionByCommitID(commitID); rev != nil {
		summary := rev.Summary()
		if summary == "" {
			return fmt.Sprintf("%s (%s)", rev.DisplayChangeID(), rev.ShortCommitID())
		}
		return fmt.Sprintf("%s (%s) — %s", rev.DisplayChangeID(), rev.ShortCommitID(), summary)
	}
	if len(commitID) > 12 {
		return commitID[:12]
	}
	return commitID
}

func (p *ProjectUIState) mutableDestCandidates(excludeCommitID string) []jj.Revision {
	var out []jj.Revision
	for _, r := range p.Revisions {
		if r.Immutable || r.Root || r.CommitID == excludeCommitID {
			continue
		}
		out = append(out, r)
	}
	return out
}

func (p *ProjectUIState) parentCommitOf(commitID string) string {
	if rev := p.findRevisionByCommitID(commitID); rev != nil && len(rev.Parents) > 0 {
		return rev.Parents[0]
	}
	return ""
}

func (p *ProjectUIState) applySnapshot(snap workspace.Snapshot, a *App) {
	p.OpID = snap.OpID
	p.Revisions = snap.Revisions
	p.GraphRows = snap.GraphRows
	p.WorkingCopy = snap.WorkingCopy
	p.WCFiles = snap.WCFiles
	p.WCFileTreeData = buildFileTree(snap.WCFiles)
	openAllTreeDirs(&p.WCFileTree, p.WCFileTreeData)
	p.syncWCCheckboxes(snap.WCFiles)
	p.Bookmarks = snap.Bookmarks
	p.Tags = snap.Tags
	p.Remotes = snap.Remotes
	p.Operations = snap.Operations

	if snap.WorkingCopy != nil && !p.WCDescDirty {
		p.WCDescText = strings.TrimRight(snap.WorkingCopy.Description, "\r\n")
	}

	visRevs, _ := p.visibleLogRevisions(a.cfg.SelfEmailAliases)
	rowIdx := p.resolveSelectionRow(visRevs)
	p.SelectedRow = rowIdx
	if rowIdx >= 0 && rowIdx < len(visRevs) {
		rev := visRevs[rowIdx]
		p.SelectedCommitID = rev.CommitID
		p.SelectedChangeID = rev.ChangeID
		p.syncReviewNoteFromStore(&rev)
		a.loadRevisionFiles(p, snap.OpID, rev.CommitID)
	} else {
		p.SelectedCommitID = ""
		p.SelectedChangeID = ""
		p.syncReviewNoteFromStore(nil)
		p.Files = nil
		p.FileTreeData = buildFileTree(nil)
		p.SelectedFile = ""
		p.DiffResult = nil
	}

	if p.ActiveView == ViewWorkingCopy && snap.WorkingCopy != nil {
		a.ensureWorkingCopyDiffSelected(p, snap.WorkingCopy.CommitID)
	}

	if p.ActiveView == ViewCompare && p.CompareFromRev != "" && p.CompareToRev != "" {
		a.runCompare(p, p.CompareFromRev, p.CompareToRev)
	}

	opIdx := p.resolveOpSelectionRow(snap.Operations)
	p.OpSelectedRow = opIdx
	if opIdx >= 0 && opIdx < len(snap.Operations) {
		op := snap.Operations[opIdx]
		p.SelectedOpID = op.ID
		if p.ActiveView == ViewOperations {
			a.loadOpShow(p, snap.OpID, op.ID)
		}
	} else {
		p.SelectedOpID = ""
		p.OpShowText = ""
	}
}
