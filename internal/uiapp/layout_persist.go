package uiapp

import (
	"maps"
	"strings"
	"time"

	"jjgo/internal/config"
)

const configSaveDebounce = 350 * time.Millisecond

type splitRatioSpec struct {
	key string
	ptr func(*ProjectUIState) *float32
}

var splitRatioSpecs = [9]splitRatioSpec{
	{key: "refs", ptr: func(p *ProjectUIState) *float32 { return &p.RefsSplitRatio }},
	{key: "log", ptr: func(p *ProjectUIState) *float32 { return &p.LogSplitRatio }},
	{key: "detail", ptr: func(p *ProjectUIState) *float32 { return &p.DetailSplitRatio }},
	{key: "wc", ptr: func(p *ProjectUIState) *float32 { return &p.WCSplitRatio }},
	{key: "compare", ptr: func(p *ProjectUIState) *float32 { return &p.CompareSplitRatio }},
	{key: "ops", ptr: func(p *ProjectUIState) *float32 { return &p.OpsSplitRatio }},
	{key: "files", ptr: func(p *ProjectUIState) *float32 { return &p.FileSplitRatio }},
	{key: "preview_side", ptr: func(p *ProjectUIState) *float32 { return &p.Preview.SideSplitRatio }},
	{key: "conflict", ptr: func(p *ProjectUIState) *float32 { return &p.ConflictSplitRatio }},
}

func (p *ProjectUIState) splitRatioSnapshot() [9]float32 {
	var snap [9]float32
	for i, spec := range splitRatioSpecs {
		snap[i] = *spec.ptr(p)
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
		}
	}
	p.savedSplitRatios = p.splitRatioSnapshot()
}

func (a *App) syncProjectSplitRatios(p *ProjectUIState) {
	if p == nil || p.ID == "" {
		return
	}
	cur := p.splitRatioSnapshot()
	if cur == p.savedSplitRatios {
		return
	}
	p.savedSplitRatios = cur
	ratios := make(map[string]float32, len(splitRatioSpecs))
	for i, spec := range splitRatioSpecs {
		if cur[i] > 5 && cur[i] < 95 {
			ratios[spec.key] = cur[i]
		}
	}
	a.cfg.UpdateProject(p.ID, func(entry *config.ProjectEntry) {
		entry.SplitRatios = maps.Clone(ratios)
	})
	a.scheduleConfigSave()
}

func (a *App) scheduleConfigSave() {
	if a.cfgPath == "" {
		return
	}
	a.cfgSaveMu.Lock()
	a.cfgSaveDirty = true
	a.cfgSaveSeq++
	seq := a.cfgSaveSeq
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
			a.cfgSaveMu.Unlock()
			a.writeConfigAsync()
		})
	})
	a.cfgSaveMu.Unlock()
}

func (a *App) writeConfigAsync() {
	path := a.cfgPath
	if path == "" {
		return
	}
	data, err := config.Marshal(a.cfg)
	if err != nil {
		return
	}
	a.goBG(func() {
		a.cfgWriteMu.Lock()
		defer a.cfgWriteMu.Unlock()
		_ = config.WriteAtomic(path, data)
	})
}

func (a *App) flushPendingConfigSave() {
	a.cfgSaveMu.Lock()
	if a.cfgSaveTimer != nil {
		a.cfgSaveTimer.Stop()
		a.cfgSaveTimer = nil
	}
	dirty := a.cfgSaveDirty
	a.cfgSaveDirty = false
	a.cfgSaveSeq++
	a.cfgSaveMu.Unlock()

	if !dirty || a.cfgPath == "" {
		return
	}
	data, err := config.Marshal(a.cfg)
	if err != nil {
		return
	}
	a.cfgWriteMu.Lock()
	defer a.cfgWriteMu.Unlock()
	_ = config.WriteAtomic(a.cfgPath, data)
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
		p.LogList.ScrollTo(matchRow, 0)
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
	a.setActiveView(p, ViewLog)
	a.RefreshLogOnly(p)
}
