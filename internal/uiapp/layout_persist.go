package uiapp

import (
	"context"
	"maps"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/config"
)

const configSaveDebounce = 350 * time.Millisecond

type splitRatioSignals struct {
	Refs        *ui.Signal[float32]
	Log         *ui.Signal[float32]
	Detail      *ui.Signal[float32]
	WC          *ui.Signal[float32]
	Compare     *ui.Signal[float32]
	Ops         *ui.Signal[float32]
	Files       *ui.Signal[float32]
	PreviewSide *ui.Signal[float32]
	Conflict    *ui.Signal[float32]
}

func newSplitRatioSignals(p *ProjectUIState) splitRatioSignals {
	return splitRatioSignals{
		Refs:        ui.NewSignal(p.RefsSplitRatio),
		Log:         ui.NewSignal(p.LogSplitRatio),
		Detail:      ui.NewSignal(p.DetailSplitRatio),
		WC:          ui.NewSignal(p.WCSplitRatio),
		Compare:     ui.NewSignal(p.CompareSplitRatio),
		Ops:         ui.NewSignal(p.OpsSplitRatio),
		Files:       ui.NewSignal(p.FileSplitRatio),
		PreviewSide: ui.NewSignal(p.Preview.SideSplitRatio),
		Conflict:    ui.NewSignal(p.ConflictSplitRatio),
	}
}

type splitRatioSpec struct {
	key string
	ptr func(*ProjectUIState) *float32
	sig func(*ProjectUIState) *ui.Signal[float32]
}

var splitRatioSpecs = [9]splitRatioSpec{
	{key: "refs", ptr: func(p *ProjectUIState) *float32 { return &p.RefsSplitRatio }, sig: func(p *ProjectUIState) *ui.Signal[float32] { return p.SplitSignals.Refs }},
	{key: "log", ptr: func(p *ProjectUIState) *float32 { return &p.LogSplitRatio }, sig: func(p *ProjectUIState) *ui.Signal[float32] { return p.SplitSignals.Log }},
	{key: "detail", ptr: func(p *ProjectUIState) *float32 { return &p.DetailSplitRatio }, sig: func(p *ProjectUIState) *ui.Signal[float32] { return p.SplitSignals.Detail }},
	{key: "wc", ptr: func(p *ProjectUIState) *float32 { return &p.WCSplitRatio }, sig: func(p *ProjectUIState) *ui.Signal[float32] { return p.SplitSignals.WC }},
	{key: "compare", ptr: func(p *ProjectUIState) *float32 { return &p.CompareSplitRatio }, sig: func(p *ProjectUIState) *ui.Signal[float32] { return p.SplitSignals.Compare }},
	{key: "ops", ptr: func(p *ProjectUIState) *float32 { return &p.OpsSplitRatio }, sig: func(p *ProjectUIState) *ui.Signal[float32] { return p.SplitSignals.Ops }},
	{key: "files", ptr: func(p *ProjectUIState) *float32 { return &p.FileSplitRatio }, sig: func(p *ProjectUIState) *ui.Signal[float32] { return p.SplitSignals.Files }},
	{key: "preview_side", ptr: func(p *ProjectUIState) *float32 { return &p.Preview.SideSplitRatio }, sig: func(p *ProjectUIState) *ui.Signal[float32] { return p.SplitSignals.PreviewSide }},
	{key: "conflict", ptr: func(p *ProjectUIState) *float32 { return &p.ConflictSplitRatio }, sig: func(p *ProjectUIState) *ui.Signal[float32] { return p.SplitSignals.Conflict }},
}

func (p *ProjectUIState) splitRatioSnapshot() [9]float32 {
	var snap [9]float32
	for i, spec := range splitRatioSpecs {
		if s := spec.sig(p); s != nil {
			v := s.Peek()
			*spec.ptr(p) = v
			snap[i] = v
		} else {
			snap[i] = *spec.ptr(p)
		}
	}
	return snap
}

func (p *ProjectUIState) watchSplitRatios() [9]float32 {
	var snap [9]float32
	for i, spec := range splitRatioSpecs {
		if s := spec.sig(p); s != nil {
			snap[i] = s.Get()
		} else {
			snap[i] = *spec.ptr(p)
		}
	}
	return snap
}

func (p *ProjectUIState) applySavedSplitRatios(saved map[string]float32) {
	if p == nil {
		return
	}
	for _, spec := range splitRatioSpecs {
		if v, ok := saved[spec.key]; ok && v > 5 && v < 95 {
			*spec.ptr(p) = v
			if s := spec.sig(p); s != nil {
				s.Set(v)
			}
		} else if s := spec.sig(p); s != nil {
			s.Set(*spec.ptr(p))
		}
	}
	p.savedSplitRatios = p.splitRatioSnapshot()
}

func (a *App) syncProjectSplitRatios(p *ProjectUIState) {
	if p == nil || p.ID == "" {
		return
	}
	cur := p.splitRatioSnapshot()
	a.persistSplitRatios(p, cur)
}

func (a *App) persistSplitRatios(p *ProjectUIState, cur [9]float32) {
	if p == nil || p.ID == "" || cur == p.savedSplitRatios {
		return
	}
	p.savedSplitRatios = cur
	for i, spec := range splitRatioSpecs {
		*spec.ptr(p) = cur[i]
	}
	ratios := make(map[string]float32, len(splitRatioSpecs))
	for i, spec := range splitRatioSpecs {
		if cur[i] > 5 && cur[i] < 95 {
			ratios[spec.key] = cur[i]
		}
	}
	a.cfg.UpdateProject(p.ID, func(entry *config.ProjectEntry) {
		entry.SplitRatios = maps.Clone(ratios)
	})
	a.recordLayoutDelta(p.ID, func(d *layoutDelta) {
		d.hasSplitRatios = true
		d.splitRatios = maps.Clone(ratios)
	})
}

func (a *App) recordLayoutDelta(projectID string, mutate func(*layoutDelta)) {
	if a.cfgPath == "" || a.configLoadError != "" || projectID == "" {
		return
	}
	a.cfgSaveMu.Lock()
	a.cfgSaveSeq++
	seq := a.cfgSaveSeq
	if a.cfgPendingLayout == nil {
		a.cfgPendingLayout = make(map[string]layoutDelta)
	}
	d := a.cfgPendingLayout[projectID]
	before := d.clone()
	mutate(&d)
	if d.hasActiveView && d.activeViewSeq <= before.activeViewSeq && d.activeView != before.activeView || (d.hasActiveView && !before.hasActiveView) {
		d.activeViewSeq = seq
	} else if d.hasActiveView && d.activeView == before.activeView && before.activeViewSeq == 0 {
		d.activeViewSeq = seq
	}
	if d.hasDiffLayout && d.diffLayoutSeq <= before.diffLayoutSeq && d.diffLayout != before.diffLayout || (d.hasDiffLayout && !before.hasDiffLayout) {
		d.diffLayoutSeq = seq
	} else if d.hasDiffLayout && d.diffLayout == before.diffLayout && before.diffLayoutSeq == 0 {
		d.diffLayoutSeq = seq
	}
	if d.hasSplitRatios && d.splitRatiosSeq <= before.splitRatiosSeq && !maps.Equal(d.splitRatios, before.splitRatios) || (d.hasSplitRatios && !before.hasSplitRatios) {
		d.splitRatiosSeq = seq
	} else if d.hasSplitRatios && maps.Equal(d.splitRatios, before.splitRatios) && before.splitRatiosSeq == 0 {
		d.splitRatiosSeq = seq
	}
	a.cfgPendingLayout[projectID] = d
	a.cfgSaveDirty = true
	if a.cfgSaveTimer != nil {
		a.cfgSaveTimer.Stop()
	}
	a.cfgSaveTimer = time.AfterFunc(configSaveDebounce, func() {
		a.postUI(func() {
			a.cfgSaveMu.Lock()
			if seq != a.cfgSaveSeq || !a.cfgSaveDirty {
				a.cfgSaveMu.Unlock()
				return
			}
			a.cfgSaveDirty = false
			a.cfgSaveTimer = nil
			snapshot := cloneLayoutDeltaMap(a.cfgPendingLayout)
			a.cfgSaveMu.Unlock()
			a.writeLayoutAsync(snapshot, seq)
		})
	})
	a.cfgSaveMu.Unlock()
}

func cloneLayoutDeltaMap(src map[string]layoutDelta) map[string]layoutDelta {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]layoutDelta, len(src))
	for k, v := range src {
		out[k] = v.clone()
	}
	return out
}

func (a *App) clearCommittedLayoutDeltas(committed map[string]layoutDelta) {
	if len(committed) == 0 {
		return
	}
	a.cfgSaveMu.Lock()
	defer a.cfgSaveMu.Unlock()
	for id, done := range committed {
		cur, ok := a.cfgPendingLayout[id]
		if !ok {
			continue
		}
		if done.hasActiveView && cur.activeViewSeq <= done.activeViewSeq {
			cur.hasActiveView = false
			cur.activeView = ""
			cur.activeViewSeq = 0
		}
		if done.hasDiffLayout && cur.diffLayoutSeq <= done.diffLayoutSeq {
			cur.hasDiffLayout = false
			cur.diffLayout = ""
			cur.diffLayoutSeq = 0
		}
		if done.hasSplitRatios && cur.splitRatiosSeq <= done.splitRatiosSeq {
			cur.hasSplitRatios = false
			cur.splitRatios = nil
			cur.splitRatiosSeq = 0
		}
		if cur.empty() {
			delete(a.cfgPendingLayout, id)
		} else {
			a.cfgPendingLayout[id] = cur
		}
	}
	if len(a.cfgPendingLayout) == 0 {
		a.cfgSaveDirty = false
	}
}

func (a *App) commitLayoutDeltas(snapshot map[string]layoutDelta, seq uint64, debounce bool) config.PublishResult {
	if len(snapshot) == 0 || a.cfgPath == "" || a.configLoadError != "" {
		return config.PublishResult{Status: config.PublishPublished, NoOp: true}
	}
	req := config.CommitRequest{
		Kind: config.CommitLayout,
		Seq:  seq,
		Apply: func(latest *config.Config) (bool, error) {
			changed := false
			for projectID, d := range snapshot {
				updated := latest.UpdateProject(projectID, func(entry *config.ProjectEntry) {
					if d.hasActiveView && entry.ActiveView != d.activeView {
						entry.ActiveView = d.activeView
						changed = true
					}
					if d.hasDiffLayout && entry.DiffLayout != d.diffLayout {
						entry.DiffLayout = d.diffLayout
						changed = true
					}
					if d.hasSplitRatios && !maps.Equal(entry.SplitRatios, d.splitRatios) {
						entry.SplitRatios = maps.Clone(d.splitRatios)
						changed = true
					}
				})
				_ = updated
			}
			return changed, nil
		},
	}
	if debounce {
		req.DebounceKey = "layout"
	}
	res := a.commitConfig(context.Background(), req)
	if res.Status == config.PublishPublished {
		a.clearCommittedLayoutDeltas(snapshot)
	}
	return res
}

func (a *App) writeLayoutAsync(snapshot map[string]layoutDelta, seq uint64) {
	if len(snapshot) == 0 || a.cfgPath == "" || a.configLoadError != "" {
		return
	}
	a.cfgInFlightWG.Add(1)
	a.goBG(func() {
		defer a.cfgInFlightWG.Done()
		res := a.commitLayoutDeltas(snapshot, seq, true)
		if res.Status == config.PublishPublished && !res.NoOp {
			rev := res.Revision
			a.postUI(func() {
				if rev > a.cfg.Revision {
					a.cfg.Revision = rev
				}
			})
		}
	})
}

func (a *App) flushPendingConfigSave() {
	a.cfgSaveMu.Lock()
	if a.cfgSaveTimer != nil {
		a.cfgSaveTimer.Stop()
		a.cfgSaveTimer = nil
	}
	a.cfgSaveDirty = false
	a.cfgSaveSeq++
	a.cfgSaveMu.Unlock()

	// Wait for any in-flight async layout writes before committing remaining deltas.
	a.cfgInFlightWG.Wait()

	a.cfgSaveMu.Lock()
	snapshot := cloneLayoutDeltaMap(a.cfgPendingLayout)
	a.cfgSaveSeq++
	seq := a.cfgSaveSeq
	a.cfgSaveMu.Unlock()

	if len(snapshot) == 0 || a.cfgPath == "" || a.configLoadError != "" {
		return
	}
	res := a.commitLayoutDeltas(snapshot, seq, false)
	if res.Status == config.PublishPublished && res.Revision > a.cfg.Revision {
		a.cfg.Revision = res.Revision
	}
}

func (a *App) jumpToRevisionByID(p *ProjectUIState, commitID, changeID string) {
	if p == nil {
		return
	}
	commitID = strings.TrimSpace(commitID)
	changeID = strings.TrimSpace(changeID)
	if commitID == "" && changeID == "" {
		return
	}
	visRevs, _ := p.visibleLogRevisions(a.cfg.SelfEmailAliases)
	matchRow := -1
	for i, rev := range visRevs {
		if commitID != "" && rev.CommitID == commitID {
			matchRow = i
			break
		}
		if matchRow < 0 && changeID != "" && (rev.ChangeID == changeID || rev.ChangeIDShort == changeID || strings.HasPrefix(rev.ChangeID, changeID)) {
			matchRow = i
		}
	}
	if matchRow >= 0 {
		a.setActiveView(p, ViewLog)
		a.onSelectLogRevision(p, matchRow, visRevs[matchRow])
		if p.logTableEl != nil {
			p.logTableEl.Rows.ScrollTo(matchRow, s.Start)
		}
		return
	}
	// 若被当前筛选或数量上限隐藏，则切换为精确的 revset 查询。
	query := commitID
	if query == "" {
		query = changeID
	}
	p.TrackedGraphBookmarks = nil
	p.ReviewFilter = ""
	p.LogLimitOverride = 0
	p.LogSearchText = query
	p.LogSearchRegex = false
	p.RevsetQuery = query
	p.RevsetPreset = ""
	p.syncLogSignals()
	p.bumpData()
	a.setActiveView(p, ViewLog)
	a.RefreshLogOnly(p)
}
