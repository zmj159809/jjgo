package workspace

import (
	"context"
	"errors"
	"sync"

	"jjgo/internal/config"
	"jjgo/internal/jj"
)

const defaultOpLogLimit = 100

// Snapshot 表示通过 --at-op 读取的单个操作点一致的仓库状态快照。
type Snapshot struct {
	WorkingCopy *jj.Revision
	OpID        string
	Divergent   []jj.Revision
	Revisions   []jj.Revision
	GraphRows   []jj.GraphRow
	WCFiles     []jj.ChangedFile
	Bookmarks   []jj.Bookmark
	Tags        []jj.Tag
	Remotes     []jj.Remote
	Operations  []jj.Operation
	Workspaces  []jj.Workspace
	LogHasMore  bool
	OpsHasMore  bool
}

// Project 管理单个仓库的 jj.Client、op_heads 监听器及原子快照读取。
// checkMu 串行化外部 op_id 轮询，watchGen 防止旧监听启动流程覆盖已停止的新状态。
type Project struct {
	ID     string
	Name   string
	Path   string
	Client *jj.Client

	mu        sync.Mutex
	lastOpID  string
	checkMu   sync.Mutex
	watchStop func()
	watchGen  uint64
}

// NewProject 根据配置条目与 jj.Runner 构建 Project。
func NewProject(entry config.ProjectEntry, runner jj.Runner) *Project {
	return &Project{
		ID:     entry.ID,
		Name:   entry.Name,
		Path:   entry.Path,
		Client: jj.NewClient(entry.Path, runner),
	}
}

// LastOpID 返回该项目最后观测到的操作 ID。
func (p *Project) LastOpID() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.lastOpID
}

// FetchSnapshot 解析当前 op_id（可选对 @ 执行一次快照）并原子读取各视图数据。
func (p *Project) FetchSnapshot(ctx context.Context, revset string, logLimit, opLimit int, snapshot bool) (Snapshot, error) {
	lastOp := p.LastOpID()
	opID, err := p.Client.CurrentOpID(ctx, snapshot)
	if err != nil {
		return Snapshot{}, err
	}
	p.mu.Lock()
	if p.lastOpID == lastOp && ctx.Err() == nil {
		p.lastOpID = opID
	}
	p.mu.Unlock()
	return p.FetchSnapshotAtOp(ctx, opID, revset, logLimit, opLimit)
}

// FetchSnapshotAtOp 在精确的 opID 处加载完整原子快照，不触发工作区快照也不修改 op_heads。
// 传入 opLimit < 0 可跳过 OpLog 加载（并将 OpsHasMore 标记为 true 以便懒加载）。
func (p *Project) FetchSnapshotAtOp(ctx context.Context, opID, revset string, logLimit, opLimit int) (Snapshot, error) {
	if opID == "" {
		return Snapshot{}, errors.New("opID is required")
	}
	skipOps := opLimit < 0
	if opLimit == 0 {
		opLimit = defaultOpLogLimit
	}

	var (
		revs       []jj.Revision
		bms        []jj.Bookmark
		tags       []jj.Tag
		remotes    []jj.Remote
		ops        []jj.Operation
		workspaces []jj.Workspace
		revsErr    error
		bmsErr     error
		tagsErr    error
		remErr     error
		opsErr     error
		wsErr      error
		wg         sync.WaitGroup
	)

	queryLimit := logLimit
	if logLimit > 0 {
		queryLimit = logLimit + 1
	}
	opQueryLimit := opLimit + 1

	var divergent []jj.Revision
	wg.Add(6)
	if !skipOps {
		wg.Add(1)
	}
	go func() {
		defer wg.Done()
		// 独立于日志 revset 查询：分叉的兄弟节点可能被当前过滤条件排除。
		divergent, _ = p.Client.LogLite(ctx, opID, "divergent()", 0)
	}()
	go func() {
		defer wg.Done()
		revs, revsErr = p.Client.LogLite(ctx, opID, revset, queryLimit)
	}()
	go func() {
		defer wg.Done()
		bms, bmsErr = p.Client.Bookmarks(ctx, opID)
	}()
	go func() {
		defer wg.Done()
		tags, tagsErr = p.Client.Tags(ctx, opID)
	}()
	go func() {
		defer wg.Done()
		remotes, remErr = p.Client.Remotes(ctx, opID)
	}()
	if !skipOps {
		go func() {
			defer wg.Done()
			ops, opsErr = p.Client.OpLog(ctx, opID, opQueryLimit)
		}()
	}
	go func() {
		defer wg.Done()
		workspaces, wsErr = p.Client.Workspaces(ctx, opID)
	}()
	wg.Wait()

	if revsErr != nil {
		return Snapshot{}, revsErr
	}

	logHasMore := false
	if logLimit > 0 && len(revs) > logLimit {
		revs = revs[:logLimit]
		logHasMore = true
	}

	var wc *jj.Revision
	for i := range revs {
		if revs[i].CurrentWorkingCopy {
			cp := revs[i]
			wc = &cp
			break
		}
	}
	if wc == nil {
		if wcRevs, wcErr := p.Client.LogLite(ctx, opID, "@", 1); wcErr == nil && len(wcRevs) == 1 {
			cp := wcRevs[0]
			wc = &cp
		}
	}

	var wcFiles []jj.ChangedFile
	if wc != nil {
		wcFiles, _ = p.Client.RevisionFiles(ctx, opID, wc.CommitID)
	}

	// 核心 Log 成功时，非致命元数据错误应优雅降级。
	if bmsErr != nil {
		bms = nil
	}
	if tagsErr != nil {
		tags = nil
	}
	if remErr != nil {
		remotes = nil
	}
	opsHasMore := skipOps
	if skipOps {
		ops = nil
	} else if opsErr != nil {
		ops = nil
	} else if len(ops) > opLimit {
		ops = ops[:opLimit]
		opsHasMore = true
	}
	if wsErr != nil {
		workspaces = nil
	}

	return Snapshot{
		OpID:        opID,
		Divergent:   divergent,
		Revisions:   revs,
		GraphRows:   jj.BuildGraph(revs),
		LogHasMore:  logHasMore,
		WorkingCopy: wc,
		WCFiles:     wcFiles,
		Bookmarks:   bms,
		Tags:        tags,
		Remotes:     remotes,
		Operations:  ops,
		OpsHasMore:  opsHasMore,
		Workspaces:  workspaces,
	}, nil
}

// WorkingCopySyncResult 表示轻量级工作副本快照同步的结果。
type WorkingCopySyncResult struct {
	OpID        string
	WorkingCopy *jj.Revision
	WCFiles     []jj.ChangedFile
	Operations  []jj.Operation
	OpsHasMore  bool
}

// SyncWorkingCopy 触发一次 @ 工作副本快照并原子更新内部 lastOpID，仅拉取最新 @ 修订与变更文件列表。
// 持有 checkMu 串行化外部 op_heads 检查，防止自有快照再次触发外部监听器全量刷新。
func (p *Project) SyncWorkingCopy(ctx context.Context) (WorkingCopySyncResult, error) {
	return p.SyncWorkingCopyHead(ctx, true, true, 0)
}

// SyncWorkingCopyHead 在当前操作头（可选执行工作副本快照）上并行拉取 @ 修订、可选变更文件与可选最新操作日志。
// 持有 checkMu 并更新 lastOpID，防止刚完成的自有操作被 op_heads 监听器重复触发全量刷新。
func (p *Project) SyncWorkingCopyHead(ctx context.Context, snapshot, includeFiles bool, opsLimit int) (WorkingCopySyncResult, error) {
	p.checkMu.Lock()
	opID, err := p.Client.CurrentOpID(ctx, snapshot)
	if err == nil && ctx.Err() == nil {
		p.mu.Lock()
		p.lastOpID = opID
		p.mu.Unlock()
	}
	p.checkMu.Unlock()
	if err != nil {
		return WorkingCopySyncResult{}, err
	}

	var (
		revs     []jj.Revision
		revsErr  error
		files    []jj.ChangedFile
		filesErr error
		ops      []jj.Operation
		opsErr   error
		wg       sync.WaitGroup
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		revs, revsErr = p.Client.LogLite(ctx, opID, "@", 1)
	}()
	if includeFiles {
		wg.Add(1)
		go func() {
			defer wg.Done()
			files, filesErr = p.Client.RevisionFiles(ctx, opID, "@")
		}()
	}
	if opsLimit > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ops, opsErr = p.Client.OpLog(ctx, opID, opsLimit+1)
		}()
	}
	wg.Wait()
	if revsErr != nil {
		return WorkingCopySyncResult{}, revsErr
	}
	if filesErr != nil {
		return WorkingCopySyncResult{}, filesErr
	}

	var wc *jj.Revision
	if len(revs) == 1 {
		cp := revs[0]
		wc = &cp
	}
	opsHasMore := false
	if opsLimit > 0 && opsErr == nil {
		if len(ops) > opsLimit {
			ops = ops[:opsLimit]
			opsHasMore = true
		}
	} else {
		ops = nil
	}
	return WorkingCopySyncResult{
		OpID:        opID,
		WorkingCopy: wc,
		WCFiles:     files,
		Operations:  ops,
		OpsHasMore:  opsHasMore,
	}, nil
}

// CheckExternalOpChange 使用 --ignore-working-copy 查询最新 op_id（绝不写入 op_heads），
// 仅当与上次已知 op_id 不同时返回 changed=true。
func (p *Project) CheckExternalOpChange(ctx context.Context) (string, bool, error) {
	p.checkMu.Lock()
	defer p.checkMu.Unlock()
	for ctx.Err() == nil {
		previous := p.LastOpID()
		current, err := p.Client.CurrentOpID(ctx, false)
		if err != nil {
			return "", false, err
		}
		p.mu.Lock()
		if current == p.lastOpID || ctx.Err() != nil {
			p.mu.Unlock()
			return current, false, ctx.Err()
		}
		if previous != p.lastOpID {
			p.mu.Unlock()
			continue
		}
		p.lastOpID = current
		p.mu.Unlock()
		return current, true, nil
	}
	return "", false, ctx.Err()
}

// StartWatch 使用 factory 开始监听 .jj/repo/op_heads，并在检测到外部操作变更时调用 onOpChanged。
func (p *Project) StartWatch(factory WatcherFactory, onOpChanged func(projectID, newOpID string)) error {
	if factory == nil {
		return nil
	}
	watchCtx, cancel := context.WithCancel(context.Background())
	p.mu.Lock()
	previous := p.watchStop
	p.watchGen++
	gen := p.watchGen
	p.watchStop = cancel
	p.mu.Unlock()
	if previous != nil {
		previous()
	}

	dir, err := jj.ResolveOpHeadsDir(p.Path)
	if err != nil {
		cancel()
		return err
	}
	if err := watchCtx.Err(); err != nil {
		return err
	}
	pending := make(chan struct{}, 1)
	stopWatch, err := factory(watchCtx, dir, func() {
		select {
		case pending <- struct{}{}:
		default:
		}
	})
	stop := func() {
		cancel()
		if stopWatch != nil {
			stopWatch()
		}
	}
	if err != nil {
		stop()
		return err
	}

	p.mu.Lock()
	if p.watchGen != gen {
		p.mu.Unlock()
		stop()
		return context.Canceled
	}
	p.watchStop = stop
	p.mu.Unlock()
	go func() {
		for watchCtx.Err() == nil {
			select {
			case <-watchCtx.Done():
				return
			case <-pending:
				newOpID, changed, err := p.CheckExternalOpChange(watchCtx)
				if err == nil && changed && onOpChanged != nil && watchCtx.Err() == nil {
					onOpChanged(p.ID, newOpID)
				}
			}
		}
	}()
	return nil
}

// StopWatch 停止当前正在运行的 op_heads 监听器（若存在）。
func (p *Project) StopWatch() {
	p.mu.Lock()
	stop := p.watchStop
	p.watchGen++
	p.watchStop = nil
	p.mu.Unlock()
	if stop != nil {
		stop()
	}
}
