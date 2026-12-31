package uiapp

import (
	"context"
	"sync"
	"unsafe"

	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/jj"
	"jjgo/internal/uiapp/diffmodel"
)

func (a *App) loadSingleFileDiff(p *ProjectUIState, commitID, filePath string, force bool) {
	if p == nil || p.Project == nil || p.OpID == "" || commitID == "" || filePath == "" {
		return
	}
	preserveView := !force && p.DiffLayout == editor.DiffSplit &&
		p.SplitDiff.ready() && p.SplitDiff.model.FilePath == filePath &&
		p.DiffResult != nil && p.DiffResult.Path == filePath && p.DiffErr == ""
	if preserveView {
		p.DiffGen++
		p.DiffErr = ""
	} else {
		p.clearLoadedDiff()
		p.DiffLoading = true
		p.DiffErr = ""
		p.bumpData()
	}
	gen := p.DiffGen

	maxBytes := a.cfg.MaxPreviewBytes
	if force {
		maxBytes = 0
	}
	client := p.Project.Client
	opID := p.OpID
	ignoreWS := p.DiffIgnoreWhitespace
	keepRaw := p.WorkingCopy != nil && p.WorkingCopy.CommitID == commitID
	var knownParents []string
	hasKnownParents := false
	if rev := p.findRevisionByCommitID(commitID); rev != nil {
		knownParents = append([]string(nil), rev.Parents...)
		hasKnownParents = true
	} else if p.WorkingCopy != nil && p.WorkingCopy.CommitID == commitID {
		knownParents = append([]string(nil), p.WorkingCopy.Parents...)
		hasKnownParents = true
	}
	ctx := p.bgContext()

	a.goBG(func() {
		res, parsed, splitModel, hasModel, err, parseErr := fetchSingleFileDiffModel(ctx, client, opID, commitID, filePath, maxBytes, ignoreWS, keepRaw, knownParents, hasKnownParents)
		a.postUI(func() {
			if a.isProjectClosed(p) || gen != p.DiffGen {
				return
			}
			p.DiffLoading = false
			if err != nil {
				p.DiffErr = err.Error()
				p.DiffResult = nil
				p.bumpData()
				return
			}
			if parseErr != nil {
				p.DiffErr = parseErr.Error()
				p.DiffResult = nil
				p.bumpData()
				return
			}
			p.DiffResult = &res
			p.diffLoadedKey = diffLoadKey{opID: opID, afterRev: commitID, filePath: filePath, ignoreWhitespace: ignoreWS}
			if len(parsed) > 0 {
				p.DiffState.SetPatch(parsed[0])
				p.DiffAnnotations.source = diffAnnotationSource{opID: opID, afterRev: commitID, patch: parsed[0]}
				if hasModel {
					if preserveView {
						p.SplitDiff.updateModelPreservingView(splitModel, nil)
					} else {
						p.SplitDiff.setModel(splitModel)
					}
				} else {
					p.SplitDiff.reset()
				}
				if preserveView && p.DiffAnnotations.shown {
					a.refreshDiffAnnotationsSilent(p)
				}
			} else if preserveView {
				p.DiffState.SetPatch(editor.FilePatch{})
				p.SplitDiff.reset()
				p.resetDiffAnnotations()
			}
			p.bumpData()
		})
	})
}

func (a *App) loadRangeSingleFileDiff(p *ProjectUIState, fromRev, toRev, filePath string, force bool) {
	if p == nil || p.Project == nil || p.OpID == "" || fromRev == "" || toRev == "" || filePath == "" {
		return
	}
	p.clearLoadedDiff()
	gen := p.DiffGen
	p.DiffLoading = true
	p.DiffErr = ""
	p.bumpData()

	maxBytes := a.cfg.MaxPreviewBytes
	if force {
		maxBytes = 0
	}
	client := p.Project.Client
	opID := p.OpID
	ignoreWS := p.DiffIgnoreWhitespace
	ctx := p.bgContext()

	a.goBG(func() {
		res, err := client.DiffRangeSingleFileGitWithOptions(ctx, opID, fromRev, toRev, filePath, maxBytes, ignoreWS)
		parsed, splitModel, hasModel, parseErr := parseAndBuildDiffModel(ctx, client, opID, fromRev, toRev, filePath, res, err, maxBytes, ignoreWS, false, nil, false)
		a.postUI(func() {
			if a.isProjectClosed(p) || gen != p.DiffGen {
				return
			}
			p.DiffLoading = false
			if err != nil {
				p.DiffErr = err.Error()
				p.DiffResult = nil
				p.bumpData()
				return
			}
			if parseErr != nil {
				p.DiffErr = parseErr.Error()
				p.DiffResult = nil
				p.bumpData()
				return
			}
			p.DiffResult = &res
			p.diffLoadedKey = diffLoadKey{opID: opID, beforeRev: fromRev, afterRev: toRev, filePath: filePath, ignoreWhitespace: ignoreWS}
			if len(parsed) > 0 {
				p.DiffState.SetPatch(parsed[0])
				p.DiffAnnotations.source = diffAnnotationSource{opID: opID, beforeRev: fromRev, afterRev: toRev, patch: parsed[0]}
				if hasModel {
					p.SplitDiff.setModel(splitModel)
				}
			}
			p.bumpData()
		})
	})
}

func fetchSingleFileDiffModel(ctx context.Context, client *jj.Client, opID, commitID, filePath string, maxBytes int64, ignoreWS, keepRaw bool, knownParents []string, hasKnownParents bool) (jj.DiffResult, []editor.FilePatch, diffmodel.Model, bool, error, error) {
	res, err := client.DiffSingleFileGitWithOptions(ctx, opID, commitID, filePath, maxBytes, ignoreWS)
	parsed, splitModel, hasModel, parseErr := parseAndBuildDiffModel(ctx, client, opID, "", commitID, filePath, res, err, maxBytes, ignoreWS, keepRaw, knownParents, hasKnownParents)
	return res, parsed, splitModel, hasModel, err, parseErr
}

func parseAndBuildDiffModel(
	ctx context.Context,
	client *jj.Client,
	opID, beforeRev, afterRev, filePath string,
	res jj.DiffResult,
	err error,
	maxBytes int64,
	ignoreWS, keepRaw bool,
	knownParents []string,
	hasKnownParents bool,
) ([]editor.FilePatch, diffmodel.Model, bool, error) {
	if err != nil || res.Binary || res.Truncated || res.Patch == "" {
		return nil, diffmodel.Model{}, false, nil
	}
	parsed, parseErr := editor.ParsePatch(res.Patch)
	if parseErr != nil || len(parsed) == 0 {
		return parsed, diffmodel.Model{}, false, parseErr
	}
	var oldFull, newFull string
	var hasFull bool
	if !ignoreWS {
		oldFull, newFull, hasFull = fetchSplitDiffFullFiles(ctx, client, opID, beforeRev, afterRev, parsed[0], maxBytes, knownParents, hasKnownParents)
	}
	splitModel := diffmodel.Build(filePath, parsed[0], oldFull, newFull, hasFull, ignoreWS)
	if !keepRaw {
		splitModel.ClearRawText()
	}
	return parsed, splitModel, true, nil
}

func fetchSplitDiffFullFiles(ctx context.Context, client *jj.Client, opID, beforeRev, afterRev string, patch editor.FilePatch, maxBytes int64, knownParents []string, hasKnownParents bool) (oldText, newText string, hasFull bool) {
	if patch.Binary || len(patch.Hunks) == 0 {
		return "", "", false
	}
	oldRev := beforeRev
	if patch.OldName != "" && oldRev == "" {
		if hasKnownParents {
			if len(knownParents) == 1 {
				oldRev = knownParents[0]
			} else {
				return "", "", false
			}
		} else {
			parents, err := client.LogLite(ctx, opID, "parents(("+afterRev+"))", 2)
			if err != nil || len(parents) != 1 {
				return "", "", false
			}
			oldRev = parents[0].CommitID
		}
	}

	var oldRes, newRes jj.FileContentResult
	var oldErr, newErr error
	var wg sync.WaitGroup
	if patch.OldName != "" && oldRev != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			oldRes, oldErr = client.FileShowBytes(ctx, opID, oldRev, patch.OldName, maxBytes)
		}()
	}
	if patch.NewName != "" && afterRev != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			newRes, newErr = client.FileShowBytes(ctx, opID, afterRev, patch.NewName, maxBytes)
		}()
	}
	wg.Wait()
	if oldErr != nil || newErr != nil || oldRes.Truncated || newRes.Truncated {
		return "", "", false
	}
	if patch.OldName != "" && oldRes.Missing {
		return "", "", false
	}
	if patch.NewName != "" && newRes.Missing {
		return "", "", false
	}
	return ownedBytesToString(oldRes.Data), ownedBytesToString(newRes.Data), true
}

// ownedBytesToString 将调用方独占且不再修改的新鲜字节切片无拷贝转为只读字符串。
func ownedBytesToString(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	return unsafe.String(unsafe.SliceData(b), len(b))
}
