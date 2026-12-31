package uiapp

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/jj"
)

const (
	maxConflictPrefetchFiles = 12
	conflictPrefetchWorkers  = 2
)

type conflictFileViewMode uint8

const (
	conflictFileViewTree conflictFileViewMode = iota
	conflictFileViewFlat
)

type conflictFileStatusFilter uint8

const (
	conflictFilterAll conflictFileStatusFilter = iota
	conflictFilterUnresolved
	conflictFilterResolved
)

type conflictUIState struct {
	rev                jj.Revision
	head               jj.ConflictHead
	files              []jj.ConflictEntry
	selected           int
	block              int
	doc                *conflictDocument
	busy, loaded       bool
	fileLoading        bool
	loadingPath        string
	cancel             context.CancelFunc
	err, notice        string
	resolvedFiles      []string
	resolvedChangeID   string
	sidebarCollapsed   bool
	fileViewMode       conflictFileViewMode
	fileFilter         string
	fileFilterSig      *ui.Signal[string]
	fileStatusFilter   conflictFileStatusFilter
	fileTreeOpen       *ui.Set[string]
	fileTreeRow        int
	selectedPathSig    *ui.Signal[string]
	fileFlatRow        int
	filterEl           ui.Element
	revSig             *ui.Signal[uint64]
	sidebarSyncPending bool
	sidebarCache       conflictSidebarCache
	snapshotCommit     string
	snapshotCache      map[string]string
	prefetchGen        uint64
}

func (s *conflictUIState) ensureSignals() {
	ensureSet(&s.fileTreeOpen)
	ensureSignal(&s.selectedPathSig, s.selectedConflictPath())
	ensureSignal(&s.fileFilterSig, s.fileFilter)
	ensureSignal(&s.revSig, 0)
}

func (s *conflictUIState) bump() {
	if s == nil {
		return
	}
	if s.sidebarSyncPending && s.selectedPathSig != nil {
		s.selectedPathSig.Set(s.selectedConflictPath())
	}
	bumpSignal(&s.revSig)
}

func sameConflictHead(ctx context.Context, c *jj.Client, want jj.ConflictHead) error {
	got, err := c.ConflictHead(ctx)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("working copy changed; reopen the conflict view before editing")
	}
	return nil
}
func (a *App) openConflictView(p *ProjectUIState, rev jj.Revision) {
	if p == nil || p.Project == nil {
		return
	}
	p.setActiveViewValue(ViewConflict)
	s := &p.ConflictUI
	if s.busy {
		return
	}
	if s.doc.dirty() {
		s.err = a.tr.T("conflict.draft")
		s.bump()
		return
	}
	s.ensureSignals()
	prev := *s
	*s = conflictUIState{
		rev:              rev,
		selected:         -1,
		busy:             true,
		sidebarCollapsed: prev.sidebarCollapsed,
		fileViewMode:     prev.fileViewMode,
		fileTreeOpen:     prev.fileTreeOpen,
		fileTreeRow:      -1,
		selectedPathSig:  prev.selectedPathSig,
		fileFlatRow:      -1,
		fileFilterSig:    prev.fileFilterSig,
		filterEl:         prev.filterEl,
		revSig:           prev.revSig,
		snapshotCommit:   prev.snapshotCommit,
		snapshotCache:    prev.snapshotCache,
		prefetchGen:      prev.prefetchGen + 1,
	}
	sameChange := (rev.ChangeID != "" && prev.resolvedChangeID == rev.ChangeID) ||
		(prev.head.Change != "" && rev.CommitID != "" && rev.CommitID == prev.head.Commit)
	if sameChange {
		s.resolvedFiles = slices.Clone(prev.resolvedFiles)
		s.resolvedChangeID = prev.resolvedChangeID
		s.fileFilter = prev.fileFilter
		s.fileStatusFilter = prev.fileStatusFilter
	}
	s.fileFilterSig.Set(s.fileFilter)
	s.selectedPathSig.Set("")
	s.bump()
	c, id, ctx := p.Project.Client, p.ID, p.bgContext()
	isWorkingCopy := rev.CurrentWorkingCopy || (p.WorkingCopy != nil && rev.CommitID != "" && p.WorkingCopy.CommitID == rev.CommitID)
	a.goBG(func() {
		head, err := c.ConflictHead(ctx)
		targetCommit := rev.CommitID
		if err == nil && isWorkingCopy && (rev.ChangeID == "" || head.Change == rev.ChangeID) {
			targetCommit = head.Commit
		}
		var files []jj.ConflictEntry
		if err == nil {
			files, err = c.ConflictEntries(ctx, targetCommit)
		}
		a.postUI(func() {
			if a.projects[id] != p {
				return
			}
			s.busy = false
			if err != nil {
				s.err = err.Error()
				s.bump()
				return
			}
			s.head = head
			if targetCommit != "" {
				s.rev.CommitID = targetCommit
			}
			if head.Change != "" {
				if s.resolvedChangeID != "" && s.resolvedChangeID != head.Change {
					s.resolvedFiles = nil
					s.fileFilter = ""
					s.fileFilterSig.Set("")
					s.fileStatusFilter = conflictFilterAll
				}
				s.resolvedChangeID = head.Change
			}
			s.files = files
			s.pruneResolvedConflicts()
			s.syncSnapshotCacheCommit(head.Commit)
			s.sidebarCache.valid = false
			s.sidebarSyncPending = true
			s.loaded = true
			if len(files) > 0 {
				a.loadConflictFile(p, 0)
				if s.rev.CommitID == s.head.Commit && len(files) > 1 {
					a.prefetchConflictSnapshots(p, head.Commit, s.prefetchGen)
				}
			}
			s.bump()
		})
	})
}
func (a *App) loadConflictFile(p *ProjectUIState, index int) {
	a.loadConflictFileMode(p, index, false)
}

func (s *conflictUIState) syncSnapshotCacheCommit(commit string) {
	if s.snapshotCommit == commit && s.snapshotCache != nil {
		return
	}
	s.snapshotCommit = commit
	s.snapshotCache = make(map[string]string)
}

func (a *App) prefetchConflictSnapshots(p *ProjectUIState, commit string, gen uint64) {
	s := &p.ConflictUI
	if commit == "" || s.snapshotCommit != commit || s.prefetchGen != gen {
		return
	}
	var pending []string
	for i := 1; i < len(s.files) && len(pending) < maxConflictPrefetchFiles; i++ {
		f := s.files[i]
		if !f.Manual {
			continue
		}
		if _, ok := s.snapshotCache[f.Path]; ok {
			continue
		}
		pending = append(pending, f.Path)
	}
	if len(pending) == 0 {
		return
	}
	c, id, ctx := p.Project.Client, p.ID, p.bgContext()
	jobs := make(chan string, len(pending))
	for _, path := range pending {
		jobs <- path
	}
	close(jobs)
	workers := conflictPrefetchWorkers
	if len(pending) < workers {
		workers = len(pending)
	}
	for w := 0; w < workers; w++ {
		a.goBG(func() {
			for path := range jobs {
				if ctx.Err() != nil {
					return
				}
				text, err := c.ConflictSnapshot(ctx, commit, path)
				if err != nil || ctx.Err() != nil {
					continue
				}
				a.postUI(func() {
					if a.projects[id] != p {
						return
					}
					cs := &p.ConflictUI
					if cs.prefetchGen != gen || cs.snapshotCommit != commit {
						return
					}
					if cs.snapshotCache == nil {
						cs.snapshotCache = make(map[string]string)
					}
					if _, exists := cs.snapshotCache[path]; !exists {
						cs.snapshotCache[path] = text
					}
				})
			}
		})
	}
}

func (a *App) loadConflictFileMode(p *ProjectUIState, index int, discard bool) {
	// 1. 校验并发忙状态、索引越界与未保存草稿。
	s := &p.ConflictUI
	if s.busy || index < 0 || index >= len(s.files) {
		return
	}
	if !discard && s.doc.dirty() {
		s.err = a.tr.T("conflict.draft")
		s.bump()
		return
	}

	// 2. 处理只读历史修订或不支持手动合并的冲突文件。
	f := s.files[index]
	s.err = ""
	if s.rev.CommitID != s.head.Commit {
		s.selected = index
		s.block = 0
		s.doc = nil
		s.sidebarSyncPending = true
		s.bump()
		return
	}
	if !f.Manual {
		s.selected = index
		s.block = 0
		s.doc = nil
		if detail := f.DescribeConflict(); detail != "" {
			s.err = a.tr.Tf("conflict.unsupportedDetail", detail)
		} else {
			s.err = a.tr.T("conflict.unsupported")
		}
		s.sidebarSyncPending = true
		s.bump()
		return
	}

	// 3. 同步快照缓存键并进入加载态（若已有文档则暂留旧内容避免闪烁）。
	s.syncSnapshotCacheCommit(s.head.Commit)
	if discard {
		delete(s.snapshotCache, f.Path)
	}
	cachedText, cacheHit := s.snapshotCache[f.Path]
	if s.selected < 0 || s.doc == nil {
		s.selected = index
		s.block = 0
		s.doc = nil
	}
	s.busy = true
	s.fileLoading = true
	s.loadingPath = f.Path
	s.sidebarSyncPending = true
	s.bump()

	// 4. 命中缓存时先解析并静默二次校验工作副本身份；未命中时并发校验并拉取快照后回填缓存。
	if cacheHit {
		a.loadConflictFileFromCache(p, index, f, cachedText, s.head)
		return
	}
	a.loadConflictFileFromRepo(p, index, f, s.head)
}

func (a *App) loadConflictFileFromCache(p *ProjectUIState, index int, entry jj.ConflictEntry, cachedText string, head jj.ConflictHead) {
	s := &p.ConflictUI
	c, root, id, ctx := p.Project.Client, p.Path, p.ID, p.bgContext()
	a.goBG(func() {
		d, err := buildConflictDocumentFromSnapshotForEntry(root, entry, cachedText)
		a.postUI(func() {
			s.busy = false
			s.fileLoading = false
			s.loadingPath = ""
			s.sidebarSyncPending = true
			if a.projects[id] != p {
				return
			}
			if err != nil {
				s.selected = index
				s.block = 0
				s.doc = nil
				s.err = err.Error()
				s.bump()
				return
			}
			s.selected = index
			s.block = 0
			s.doc = d
			s.bump()
			// 后台静默校验工作副本身份；保存时会再次执行完整校验。
			a.goBG(func() {
				headErr := sameConflictHead(ctx, c, head)
				if headErr == nil || ctx.Err() != nil {
					return
				}
				a.postUI(func() {
					if a.projects[id] != p {
						return
					}
					if p.ConflictUI.head == head && p.ConflictUI.err == "" {
						p.ConflictUI.err = headErr.Error()
						p.ConflictUI.bump()
					}
				})
			})
		})
	})
}

func (a *App) loadConflictFileFromRepo(p *ProjectUIState, index int, entry jj.ConflictEntry, head jj.ConflictHead) {
	s := &p.ConflictUI
	filePath := entry.Path
	c, root, id, ctx := p.Project.Client, p.Path, p.ID, p.bgContext()
	a.goBG(func() {
		d, rawText, err := loadConflictDocumentWithSnapshotForEntry(ctx, c, root, head, entry)
		a.postUI(func() {
			s.busy = false
			s.fileLoading = false
			s.loadingPath = ""
			s.sidebarSyncPending = true
			if a.projects[id] != p {
				return
			}
			if err != nil {
				s.selected = index
				s.block = 0
				s.doc = nil
				s.err = err.Error()
				s.bump()
				return
			}
			if s.snapshotCommit == head.Commit {
				if s.snapshotCache == nil {
					s.snapshotCache = make(map[string]string)
				}
				s.snapshotCache[filePath] = rawText
			}
			s.selected = index
			s.block = 0
			s.doc = d
			s.bump()
		})
	})
}

func buildConflictDocumentFromSnapshot(root, path, text string) (*conflictDocument, error) {
	return buildConflictDocumentFromSnapshotForEntry(root, jj.ConflictEntry{Path: path}, text)
}

func buildConflictDocumentFromSnapshotForEntry(root string, entry jj.ConflictEntry, text string) (*conflictDocument, error) {
	original, note, err := readWorkspaceTextFile(root, entry.Path)
	if err != nil {
		return nil, err
	}
	if note != "" {
		return nil, fmt.Errorf("%s", note)
	}
	d, err := parseConflictDocumentForEntry(text, entry)
	if err != nil {
		return nil, err
	}
	d.original = original
	d.filePath = entry.Path
	return d, nil
}

func loadConflictDocumentWithSnapshot(ctx context.Context, c *jj.Client, root string, head jj.ConflictHead, path string) (*conflictDocument, string, error) {
	return loadConflictDocumentWithSnapshotForEntry(ctx, c, root, head, jj.ConflictEntry{Path: path})
}

func loadConflictDocumentWithSnapshotForEntry(ctx context.Context, c *jj.Client, root string, head jj.ConflictHead, entry jj.ConflictEntry) (*conflictDocument, string, error) {
	path := entry.Path
	original, note, err := readWorkspaceTextFile(root, path)
	if err != nil {
		return nil, "", err
	}
	if note != "" {
		return nil, "", fmt.Errorf("%s", note)
	}
	var (
		headErr error
		text    string
		snapErr error
		wg      sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		headErr = sameConflictHead(ctx, c, head)
	}()
	go func() {
		defer wg.Done()
		text, snapErr = c.ConflictSnapshot(ctx, head.Commit, path)
	}()
	wg.Wait()
	if headErr != nil {
		return nil, "", headErr
	}
	if snapErr != nil {
		return nil, "", snapErr
	}
	d, err := parseConflictDocumentForEntry(text, entry)
	if err != nil {
		return nil, "", err
	}
	d.original = original
	d.filePath = path
	return d, text, nil
}

func loadConflictDocument(ctx context.Context, c *jj.Client, root string, head jj.ConflictHead, path string) (*conflictDocument, error) {
	d, _, err := loadConflictDocumentWithSnapshot(ctx, c, root, head, path)
	return d, err
}

// 按钮显式确认修改 @；仅打开历史变更绝不会编辑它。
func (a *App) editConflictRevision(p *ProjectUIState) {
	s := &p.ConflictUI
	if s.busy || !s.loaded || s.rev.Immutable || s.rev.CommitID == s.head.Commit {
		return
	}
	if !p.beginConflictWrite(a.tr.T("status.loading")) {
		return
	}
	head, rev, c, id, ctx := s.head, s.rev, p.Project.Client, p.ID, p.bgContext()
	s.busy = true
	a.goBG(func() {
		err := sameConflictHead(ctx, c, head)
		if err == nil {
			err = c.Edit(ctx, rev.CommitID+" & all() & conflicts()")
		}
		if err == nil {
			var h jj.ConflictHead
			h, err = c.ConflictHead(ctx)
			if err == nil && h.Commit != rev.CommitID {
				err = fmt.Errorf("selected revision is not the working copy")
			}
		}
		a.postUI(func() {
			s.busy = false
			p.endWrite()
			if a.projects[id] != p {
				return
			}
			if err != nil {
				s.err = err.Error()
				s.bump()
				return
			}
			a.RefreshProject(p, true)
			a.openConflictView(p, rev)
		})
	})
}

// 校验会对写入结果拍摄快照，并要求逻辑变更身份一致且该精确路径已移除。
func verifyConflictResolved(ctx context.Context, c *jj.Client, head jj.ConflictHead, path string) (jj.ConflictHead, error) {
	h, err := c.ConflictHead(ctx)
	if err != nil {
		return h, err
	}
	if h.Change != head.Change {
		return h, fmt.Errorf("working-copy change switched; resolution not verified")
	}
	files, err := c.ConflictEntries(ctx, h.Commit)
	if err != nil {
		return h, err
	}
	for _, f := range files {
		if f.Path == path {
			return h, fmt.Errorf("JJ still reports a conflict at %s", path)
		}
	}
	return h, nil
}

// conflictSideResultText 组装指定侧在整文件中的文本内容，不修改文档或脏状态。
func conflictSideResultText(d *conflictDocument, sideIdx int) string {
	if d == nil {
		return ""
	}
	var b strings.Builder
	for j := range d.blocks {
		if j < len(d.common) {
			b.WriteString(d.common[j])
		}
		if sideIdx >= 0 && sideIdx < len(d.blocks[j].addedSides) {
			b.WriteString(d.blocks[j].addedSides[sideIdx].Text)
		}
	}
	if len(d.common) > len(d.blocks) {
		b.WriteString(d.common[len(d.blocks)])
	}
	return b.String()
}

// finishConflictText 在不修改 d 的前提下将显式文本写入磁盘并交由 JJ 校验（用于 Modify/Delete 保留现存侧）。
func (a *App) finishConflictText(p *ProjectUIState, text string) {
	s := &p.ConflictUI
	if s.busy || s.selected < 0 || s.head.Commit != s.rev.CommitID || s.doc == nil {
		return
	}
	a.runConflictFinish(p, "manual", text, s.doc.original, s.doc.hasExecMismatch, s.doc.targetExecutable)
}

func (a *App) finishConflictFile(p *ProjectUIState, tool string) {
	s := &p.ConflictUI
	if s.busy || s.selected < 0 || s.head.Commit != s.rev.CommitID {
		return
	}
	var text, original string
	var hasExecMismatch, targetExec bool
	if tool == "manual" {
		if s.doc == nil {
			return
		}
		var err error
		text, err = s.doc.resultText()
		if err != nil {
			s.err = err.Error()
			return
		}
		original = s.doc.original
		hasExecMismatch = s.doc.hasExecMismatch
		targetExec = s.doc.targetExecutable
	} else if s.doc.dirty() {
		s.err = a.tr.T("conflict.draft")
		return
	}
	a.runConflictFinish(p, tool, text, original, hasExecMismatch, targetExec)
}

func (a *App) runConflictFinish(p *ProjectUIState, tool, text, original string, hasExecMismatch, targetExec bool) {
	s := &p.ConflictUI
	f := s.files[s.selected]
	if !p.beginConflictWrite(a.tr.T("status.loading")) {
		return
	}
	c, root, head, id := p.Project.Client, p.Path, s.head, p.ID
	rev := s.rev
	bgCtx := p.bgContext()
	ctx, cancel := context.WithCancel(bgCtx)
	s.busy = true
	s.cancel = cancel
	s.err = ""
	a.goBG(func() {
		defer cancel()
		err := sameConflictHead(ctx, c, head)
		wroteManual := false
		if err == nil {
			if tool == "manual" {
				err = writeWorkspaceTextFile(root, f.Path, text, original)
				if err == nil {
					wroteManual = true
					if hasExecMismatch {
						err = c.SetFileExecutable(ctx, f.Path, targetExec)
					}
				}
			} else {
				err = c.ResolveConflictFile(ctx, head.Commit, f.Path, tool)
			}
		}
		var next jj.ConflictHead
		if err == nil {
			next, err = verifyConflictResolved(ctx, c, head, f.Path)
		} else if wroteManual {
			// 文件已写盘但后续 chmod 失败时，尽力刷新工作副本身份，防止重试误报磁盘变更。
			if h, hErr := c.ConflictHead(bgCtx); hErr == nil {
				next = h
			}
		}
		a.postUI(func() {
			s.busy = false
			s.cancel = nil
			p.endWrite()
			if a.projects[id] != p {
				return
			}
			a.RefreshProject(p, true)
			if err != nil {
				if wroteManual && next.Commit != "" && next.Change == head.Change {
					s.head = next
					s.rev.CommitID = next.Commit
					if s.doc != nil {
						s.doc.original = text
					}
				}
				s.err = err.Error()
				s.bump()
				return
			}
			rev.CommitID = next.Commit
			if next.Change != "" {
				rev.ChangeID = next.Change
			}
			s.recordResolvedConflict(next.Change, f.Path)
			s.doc = nil
			a.openConflictView(p, rev)
			s.notice = a.tr.Tf("conflict.verified", f.Path)
			s.bump()
		})
	})
}

// finishConflictDelete 用于 Modify/Delete 冲突中选择“删除文件”，经工作副本身份与 os.Root 校验后移除文件并由 JJ 复核。
func (a *App) finishConflictDelete(p *ProjectUIState) {
	s := &p.ConflictUI
	if s.busy || s.selected < 0 || s.head.Commit != s.rev.CommitID || s.doc == nil {
		return
	}
	f := s.files[s.selected]
	original := s.doc.original
	if !p.beginConflictWrite(a.tr.T("status.loading")) {
		return
	}
	c, root, head, id := p.Project.Client, p.Path, s.head, p.ID
	rev := s.rev
	bgCtx := p.bgContext()
	ctx, cancel := context.WithCancel(bgCtx)
	s.busy = true
	s.cancel = cancel
	s.err = ""
	a.goBG(func() {
		defer cancel()
		removed := false
		err := sameConflictHead(ctx, c, head)
		if err == nil {
			err = removeWorkspaceFile(root, f.Path, original)
			if err == nil {
				removed = true
			}
		}
		var next jj.ConflictHead
		if err == nil {
			next, err = verifyConflictResolved(ctx, c, head, f.Path)
		}
		if err != nil && removed && (next.Commit == "" || next.Change != head.Change) {
			// 文件已删除但校验失败或中途取消时，尽力刷新工作副本身份，避免界面卡在过期文档上。
			if h, hErr := c.ConflictHead(bgCtx); hErr == nil {
				next = h
			}
		}
		a.postUI(func() {
			s.busy = false
			s.cancel = nil
			p.endWrite()
			if a.projects[id] != p {
				return
			}
			a.RefreshProject(p, true)
			if err != nil {
				if removed {
					if next.Commit != "" && next.Change == head.Change {
						s.head = next
						s.rev.CommitID = next.Commit
					}
					s.doc = nil
					s.sidebarSyncPending = true
				}
				s.err = err.Error()
				s.bump()
				return
			}
			rev.CommitID = next.Commit
			if next.Change != "" {
				rev.ChangeID = next.Change
			}
			s.recordResolvedConflict(next.Change, f.Path)
			s.doc = nil
			a.openConflictView(p, rev)
			s.notice = a.tr.Tf("conflict.verified", f.Path)
			s.bump()
		})
	})
}
