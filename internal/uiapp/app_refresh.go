package uiapp

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"jjgo/internal/config"
	"jjgo/internal/jj"
	"jjgo/internal/uiapp/query"
)

// Refresh 刷新当前活动项目（为方便调用保留）。
func (a *App) Refresh(snapshot bool) {
	if p := a.activeProject(); p != nil {
		a.RefreshProject(p, snapshot)
	}
}

// RefreshProject 为 p 获取原子的 --at-op 快照并更新其状态。
func (a *App) RefreshProject(p *ProjectUIState, snapshot bool) {
	if p == nil || p.Project == nil {
		return
	}
	if p.chunkRevert.active {
		p.chunkRevert.needFullRefresh = true
		return
	}
	p.RefreshGen++
	gen := p.RefreshGen
	revset, limit := p.graphQuery(a.cfg.LogLimit)
	confirmedByChange := p.confirmedFingerprintsByChange()
	cacheCopy := p.cloneFingerprintCache()
	aliases := slices.Clone(a.cfg.SelfEmailAliases)
	proj := p.Project

	p.beginRefresh(a.tr.T("status.loading"), true)
	p.StatusErr = ""
	ctx := p.bgContext()
	opLimit := a.initialOpLogLimitForView(p)

	a.goBG(func() {
		snap, err := proj.FetchSnapshot(ctx, revset, limit, opLimit, snapshot)
		var fetched map[string]string
		if err == nil {
			fetched = hydrateReviewFingerprints(ctx, proj.Client, snap.OpID, snap.Revisions, cacheCopy, confirmedByChange, aliases)
		}
		a.postUI(func() {
			if gen != p.RefreshGen {
				return
			}
			if a.isProjectClosed(p) {
				p.endRefresh()
				return
			}
			if err != nil {
				p.endRefresh()
				a.recordProjectOpenError(p, err)
				return
			}
			p.mergeFingerprintCache(fetched)
			// 先应用快照再结束刷新标志，确保监听 LoadingSig 下降的弹窗读到最新数据。
			p.applySnapshot(snap, a)
			p.endRefresh()
		})
	})
}

func (a *App) refreshProjectAtOp(p *ProjectUIState, opID string) {
	if p == nil || p.Project == nil || opID == "" {
		return
	}
	if p.chunkRevert.active {
		p.chunkRevert.needFullRefresh = true
		return
	}
	p.RefreshGen++
	gen := p.RefreshGen
	revset, limit := p.graphQuery(a.cfg.LogLimit)
	confirmedByChange := p.confirmedFingerprintsByChange()
	cacheCopy := p.cloneFingerprintCache()
	aliases := slices.Clone(a.cfg.SelfEmailAliases)
	proj := p.Project
	ctx := p.bgContext()
	p.beginRefresh(a.tr.T("status.loading"), true)

	if !p.writing {
		p.StatusErr = ""
	}
	opLimit := a.initialOpLogLimitForView(p)

	a.goBG(func() {
		snap, err := proj.FetchSnapshotAtOp(ctx, opID, revset, limit, opLimit)
		var fetched map[string]string
		if err == nil {
			fetched = hydrateReviewFingerprints(ctx, proj.Client, snap.OpID, snap.Revisions, cacheCopy, confirmedByChange, aliases)
		}
		a.postUI(func() {
			if gen != p.RefreshGen {
				return
			}
			if a.isProjectClosed(p) {
				p.endRefresh()
				return
			}
			if err != nil {
				p.endRefresh()
				a.recordProjectOpenError(p, err)
				return
			}
			p.mergeFingerprintCache(fetched)
			// 先应用快照再结束刷新标志，确保监听 LoadingSig 下降的弹窗读到最新数据。
			p.applySnapshot(snap, a)
			p.endRefresh()
		})
	})
}

// RefreshLogOnly 在缓存的 OpID 上仅刷新提交图修订，用于筛选或书签切换。
func (a *App) RefreshLogOnly(p *ProjectUIState) {
	if p == nil || p.Project == nil {
		return
	}
	if p.OpID == "" {
		a.RefreshProject(p, false)
		return
	}
	if latest := p.Project.LastOpID(); latest != "" && latest != p.OpID {
		a.refreshProjectAtOp(p, latest)
		return
	}
	p.RefreshGen++
	gen := p.RefreshGen
	opID := p.OpID
	revset, limit := p.graphQuery(a.cfg.LogLimit)
	confirmedByChange := p.confirmedFingerprintsByChange()
	cacheCopy := p.cloneFingerprintCache()
	aliases := slices.Clone(a.cfg.SelfEmailAliases)
	client := p.Project.Client
	ctx := p.bgContext()

	p.beginRefresh(a.tr.T("status.loading"), true)
	if !p.writing {
		p.StatusErr = ""
	}

	a.goBG(func() {
		queryLimit := limit
		if limit > 0 {
			queryLimit = limit + 1
		}
		revs, err := client.LogLite(ctx, opID, revset, queryLimit)
		hasMore := false
		if err == nil && limit > 0 && len(revs) > limit {
			revs = revs[:limit]
			hasMore = true
		}
		var fetched map[string]string
		var graphRows []jj.GraphRow
		if err == nil {
			fetched = hydrateReviewFingerprints(ctx, client, opID, revs, cacheCopy, confirmedByChange, aliases)
			graphRows = jj.BuildGraph(revs)
		}
		a.postUI(func() {
			if gen != p.RefreshGen {
				return
			}
			p.endRefresh()
			if a.isProjectClosed(p) {
				return
			}
			if err != nil {
				p.StatusErr = err.Error()
				return
			}
			p.mergeFingerprintCache(fetched)
			p.applyRevisionsAndSelection(opID, revs, graphRows, hasMore, a)
		})
	})
}

func (a *App) logLoadMoreStep() int {
	if a.cfg.LogLimit > 0 {
		return a.cfg.LogLimit
	}
	return config.DefaultLogLimit
}

func (a *App) loadMoreLogRevisions(p *ProjectUIState) {
	if p == nil || p.Loading {
		return
	}
	step := a.logLoadMoreStep()
	_, cur := p.graphQuery(step)
	if cur <= 0 {
		return
	}
	p.LogLimitOverride = max(cur, len(p.Revisions)) + step
	a.RefreshLogOnly(p)
}

func (a *App) loadAllLogRevisions(p *ProjectUIState) {
	if p == nil || p.Loading {
		return
	}
	p.LogLimitOverride = -1
	a.RefreshLogOnly(p)
}

func (a *App) onSelectLogRevision(p *ProjectUIState, row int, rev jj.Revision) {
	p.SelectedRow = row
	p.SelectedCommitID = rev.CommitID
	p.SelectedChangeID = rev.ChangeID
	p.SelectedFile = ""
	if p.SelectedCommitIDSig != nil {
		p.SelectedCommitIDSig.Set(rev.CommitID)
	}
	if p.SelectedFileSig != nil {
		p.SelectedFileSig.Set("")
	}
	p.clearLoadedDiff()
	p.Preview.resetContent()
	p.syncReviewNoteFromStore(&rev)
	p.bumpData()
	a.loadRevisionFiles(p, p.OpID, rev.CommitID)
}

func (a *App) loadRevisionFiles(p *ProjectUIState, opID, commitID string) {
	if p == nil || p.Project == nil || opID == "" || commitID == "" {
		return
	}
	client := p.Project.Client
	gen := p.RefreshGen
	ctx := p.bgContext()

	a.goBG(func() {
		files, err := client.RevisionFiles(ctx, opID, commitID)
		a.postUI(func() {
			if a.isProjectClosed(p) || gen != p.RefreshGen || p.SelectedCommitID != commitID {
				return
			}
			if err != nil {
				p.FilesLoadedOpID = ""
				p.FilesLoadedCommitID = ""
				p.StatusErr = err.Error()
				return
			}
			p.FilesLoadedOpID = opID
			p.FilesLoadedCommitID = commitID
			p.Files = files
			p.FileTreeData = buildFileTree(files)
			openAllTreeDirs(ensureSet(&p.FileTreeOpen), p.FileTreeData)
			p.FileSelectedRow = -1

			if len(files) > 0 {
				target := p.SelectedFile
				found := false
				for _, f := range files {
					if f.Path == target {
						found = true
						break
					}
				}
				if !found {
					target = files[0].Path
				}
				p.SelectedFile = target
				if p.SelectedFileSig != nil {
					p.SelectedFileSig.Set(target)
				}
				if p.ActiveView == ViewLog {
					a.loadRevisionPreview(p, commitID, target, false)
				}
			} else {
				p.SelectedFile = ""
				if p.SelectedFileSig != nil {
					p.SelectedFileSig.Set("")
				}
				if p.ActiveView == ViewLog {
					p.clearLoadedDiff()
					p.Preview.resetContent()
				}
			}
			p.bumpData()
		})
	})
}

func (a *App) ensureWorkingCopyDiffSelected(p *ProjectUIState, wcCommitID string) {
	if len(p.WCFiles) == 0 {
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
	target := p.WCSelectedFile
	found := false
	for _, f := range p.WCFiles {
		if f.Path == target {
			found = true
			break
		}
	}
	if !found {
		target = p.WCFiles[0].Path
	}
	p.WCSelectedFile = target
	if p.WCSelectedFileSig != nil {
		p.WCSelectedFileSig.Set(target)
	}
	want := diffLoadKey{opID: p.OpID, afterRev: wcCommitID, filePath: target, ignoreWhitespace: p.DiffIgnoreWhitespace}
	if p.diffLoadedKey != want || p.DiffResult == nil || p.DiffErr != "" {
		a.loadRevisionPreview(p, wcCommitID, target, false)
	}
	p.bumpData()
}

func (a *App) loadRevisionPreview(p *ProjectUIState, commitID, filePath string, force bool) {
	a.loadSingleFileDiff(p, commitID, filePath, force)
	a.updatePreviewTarget(p, p.parentCommitOf(commitID), commitID, filePath, force)
}

func (a *App) initialOpLogLimitForView(p *ProjectUIState) int {
	if a.opLogLimit > 0 {
		return a.opLogLimit
	}
	if p != nil && p.ActiveView == ViewOperations {
		return defaultOpLogLimit
	}
	return -1
}

func (a *App) initialOpLogLimit() int {
	if a.opLogLimit > 0 {
		return a.opLogLimit
	}
	return defaultOpLogLimit
}

func (a *App) ensureRecentOperationsLoaded(p *ProjectUIState) {
	if p == nil || p.OpsPagination.LoadErr != "" {
		return
	}
	if len(p.Operations) > 0 || !p.OpsPagination.HasMore {
		return
	}
	a.loadRecentOperations(p)
}

func (a *App) loadRecentOperations(p *ProjectUIState) {
	if p == nil || p.Project == nil || p.OpID == "" {
		return
	}
	if p.OpsPagination.LoadingAll {
		return
	}
	limit := a.initialOpLogLimit()
	if limit <= 0 {
		limit = defaultOpLogLimit
	}
	p.OpsPagination.LoadGen++
	gen := p.OpsPagination.LoadGen
	opID := p.OpID
	client := p.Project.Client
	ctx := p.bgContext()
	p.OpsPagination.LoadingAll = true
	p.OpsPagination.LoadingKind = query.OpsLoadRecent
	p.OpsPagination.FailedKind = query.OpsLoadNone
	p.OpsPagination.FailedIntent = query.OpsLoadIntentNone
	p.OpsPagination.LoadErr = ""

	a.goBG(func() {
		ops, err := client.OpLog(ctx, opID, limit+1)
		a.postUI(func() {
			if a.isProjectClosed(p) || gen != p.OpsPagination.LoadGen || p.OpID != opID {
				return
			}
			p.OpsPagination.LoadingAll = false
			p.OpsPagination.LoadingKind = query.OpsLoadNone
			if err != nil {
				p.OpsPagination.LoadErr = err.Error()
				p.OpsPagination.FailedKind = query.OpsLoadRecent
				p.OpsPagination.FailedIntent = query.OpsLoadIntentNone
				p.bumpData()
				return
			}
			hasMore := len(ops) > limit
			if hasMore {
				ops = ops[:limit]
			}
			p.Operations = ops
			p.OpsPagination.HasMore = hasMore
			if !hasMore {
				p.OpsPagination.LoadedOpID = opID
			} else {
				p.OpsPagination.LoadedOpID = ""
			}
			p.OpsPagination.LoadErr = ""
			p.OpsPagination.FailedKind = query.OpsLoadNone
			p.OpsPagination.FailedIntent = query.OpsLoadIntentNone

			prevSelected := p.SelectedOpID
			opIdx := p.resolveOpSelectionRow(p.Operations)
			if opIdx >= 0 && opIdx < len(p.Operations) {
				op := p.Operations[opIdx]
				p.SelectedOpID = op.ID
				if p.SelectedOpIDSig != nil {
					p.SelectedOpIDSig.Set(op.ID)
				}
				if p.ActiveView == ViewOperations && (op.ID != prevSelected || (p.OpShowText == "" && !p.OpShowLoading)) {
					a.loadOpShow(p, opID, op.ID)
				}
			} else {
				p.SelectedOpID = ""
				if p.SelectedOpIDSig != nil {
					p.SelectedOpIDSig.Set("")
				}
				p.OpSelectedRow = -1
				p.OpShowText = ""
			}
			p.bumpData()
		})
	})
}

func (a *App) loadMoreOperations(p *ProjectUIState, intent query.OpsLoadIntent) {
	if p == nil || p.Project == nil || p.OpID == "" {
		return
	}
	if p.OpsPagination.LoadingAll || !p.OpsPagination.HasMore {
		return
	}
	step := a.initialOpLogLimit()
	if step <= 0 {
		step = defaultOpLogLimit
	}
	limit := len(p.Operations) + step
	prevView := a.cachedOpsPageView(p)
	prevPage := prevView.Page
	prevTotalPages := prevView.TotalPages
	prevBucketKey := prevView.ActiveBucket.Key
	prevTimeUnit := p.OpsPagination.TimeUnit

	p.OpsPagination.LoadGen++
	gen := p.OpsPagination.LoadGen
	opID := p.OpID
	client := p.Project.Client
	ctx := p.bgContext()
	p.OpsPagination.LoadingAll = true
	p.OpsPagination.LoadingKind = query.OpsLoadMore
	p.OpsPagination.FailedKind = query.OpsLoadNone
	p.OpsPagination.FailedIntent = query.OpsLoadIntentNone
	p.OpsPagination.LoadErr = ""
	p.bumpData()

	a.goBG(func() {
		ops, err := client.OpLog(ctx, opID, limit+1)
		a.postUI(func() {
			if a.isProjectClosed(p) || gen != p.OpsPagination.LoadGen || p.OpID != opID {
				return
			}
			p.OpsPagination.LoadingAll = false
			p.OpsPagination.LoadingKind = query.OpsLoadNone
			if err != nil {
				p.OpsPagination.LoadErr = err.Error()
				p.OpsPagination.FailedKind = query.OpsLoadMore
				p.OpsPagination.FailedIntent = intent
				p.bumpData()
				return
			}
			hasMore := len(ops) > limit
			if hasMore {
				ops = ops[:limit]
			}
			p.Operations = ops
			p.OpsPagination.HasMore = hasMore
			if !hasMore {
				p.OpsPagination.LoadedOpID = opID
			} else {
				p.OpsPagination.LoadedOpID = ""
			}
			p.OpsPagination.LoadErr = ""
			p.OpsPagination.FailedKind = query.OpsLoadNone
			p.OpsPagination.FailedIntent = query.OpsLoadIntentNone

			newView := a.cachedOpsPageView(p)
			switch intent {
			case query.OpsLoadIntentNextPage:
				if p.OpsPagination.TimeUnit == prevTimeUnit && newView.ActiveBucket.Key == prevBucketKey && newView.TotalPages > prevTotalPages {
					p.OpsPagination.Page = prevPage + 1
					if p.opTableEl != nil {
						p.opTableEl.Rows.ScrollTo(0, s.Start)
					}
				}
			case query.OpsLoadIntentNextPeriod:
				if p.OpsPagination.TimeUnit == prevTimeUnit && prevTimeUnit != query.OpsTimeAll && p.OpsPagination.SelectedBucket == prevBucketKey {
					for i, b := range newView.Buckets {
						if b.Key == prevBucketKey && i+1 < len(newView.Buckets) {
							p.OpsPagination.SelectedBucket = newView.Buckets[i+1].Key
							p.OpsPagination.Page = 1
							if p.opTableEl != nil {
								p.opTableEl.Rows.ScrollTo(0, s.Start)
							}
							break
						}
					}
				}
			}

			prevSelected := p.SelectedOpID
			opIdx := p.resolveOpSelectionRow(p.Operations)
			if opIdx >= 0 && opIdx < len(p.Operations) {
				op := p.Operations[opIdx]
				p.SelectedOpID = op.ID
				if p.SelectedOpIDSig != nil {
					p.SelectedOpIDSig.Set(op.ID)
				}
				if p.ActiveView == ViewOperations && (op.ID != prevSelected || (p.OpShowText == "" && !p.OpShowLoading)) {
					a.loadOpShow(p, opID, op.ID)
				}
			} else {
				p.SelectedOpID = ""
				if p.SelectedOpIDSig != nil {
					p.SelectedOpIDSig.Set("")
				}
				p.OpSelectedRow = -1
				p.OpShowText = ""
			}
			p.bumpData()
		})
	})
}

func (a *App) loadAllOperations(p *ProjectUIState) {
	if p == nil || p.Project == nil || p.OpID == "" {
		return
	}
	if p.OpsPagination.LoadingAll {
		return
	}
	if p.OpsPagination.LoadErr == "" && (!p.OpsPagination.HasMore || p.OpsPagination.LoadedOpID == p.OpID) {
		return
	}
	p.OpsPagination.LoadGen++
	gen := p.OpsPagination.LoadGen
	opID := p.OpID
	client := p.Project.Client
	ctx := p.bgContext()
	p.OpsPagination.LoadingAll = true
	p.OpsPagination.LoadingKind = query.OpsLoadAll
	p.OpsPagination.FailedKind = query.OpsLoadNone
	p.OpsPagination.FailedIntent = query.OpsLoadIntentNone
	p.OpsPagination.LoadErr = ""
	p.bumpData()

	a.goBG(func() {
		ops, err := client.OpLog(ctx, opID, 0)
		a.postUI(func() {
			if a.isProjectClosed(p) || gen != p.OpsPagination.LoadGen || p.OpID != opID {
				return
			}
			p.OpsPagination.LoadingAll = false
			p.OpsPagination.LoadingKind = query.OpsLoadNone
			if err != nil {
				p.OpsPagination.LoadErr = err.Error()
				p.OpsPagination.FailedKind = query.OpsLoadAll
				p.OpsPagination.FailedIntent = query.OpsLoadIntentNone
				p.bumpData()
				return
			}
			p.Operations = ops
			p.OpsPagination.HasMore = false
			p.OpsPagination.LoadedOpID = opID
			p.OpsPagination.LoadErr = ""
			p.OpsPagination.FailedKind = query.OpsLoadNone
			p.OpsPagination.FailedIntent = query.OpsLoadIntentNone

			prevSelected := p.SelectedOpID
			opIdx := p.resolveOpSelectionRow(p.Operations)
			if opIdx >= 0 && opIdx < len(p.Operations) {
				op := p.Operations[opIdx]
				p.SelectedOpID = op.ID
				if p.SelectedOpIDSig != nil {
					p.SelectedOpIDSig.Set(op.ID)
				}
				if p.ActiveView == ViewOperations && (op.ID != prevSelected || (p.OpShowText == "" && !p.OpShowLoading)) {
					a.loadOpShow(p, opID, op.ID)
				}
			} else {
				p.SelectedOpID = ""
				if p.SelectedOpIDSig != nil {
					p.SelectedOpIDSig.Set("")
				}
				p.OpSelectedRow = -1
				p.OpShowText = ""
			}
			p.bumpData()
		})
	})
}

func (a *App) loadOpShow(p *ProjectUIState, opID, targetOpID string) {
	if p == nil || p.Project == nil || opID == "" || targetOpID == "" {
		return
	}
	p.OpShowGen++
	gen := p.OpShowGen
	p.OpShowLoading = true
	p.OpShowErr = ""
	p.bumpData()
	client := p.Project.Client
	ctx := p.bgContext()

	a.goBG(func() {
		out, err := client.OpShow(ctx, opID, targetOpID)
		a.postUI(func() {
			if a.isProjectClosed(p) || gen != p.OpShowGen || p.SelectedOpID != targetOpID {
				return
			}
			p.OpShowLoading = false
			if err != nil {
				p.OpShowErr = err.Error()
				p.OpShowText = ""
			} else {
				p.OpShowText = out
			}
			p.bumpData()
		})
	})
}
