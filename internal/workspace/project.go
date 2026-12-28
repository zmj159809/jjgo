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

// WorkingCopySyncResult 表示轻量级工作副本快照同步的结果。
type WorkingCopySyncResult struct {
	OpID        string
	WorkingCopy *jj.Revision
	WCFiles     []jj.ChangedFile
	Operations  []jj.Operation
	OpsHasMore  bool
}

type snapshotFetchData struct {
	opID       string
	opLimit    int
	skipOps    bool
	logHasMore bool
	divergent  []jj.Revision
	revs       []jj.Revision
	wc         *jj.Revision
	wcFiles    []jj.ChangedFile
	bms        []jj.Bookmark
	bmsErr     error
	tags       []jj.Tag
	tagsErr    error
	remotes    []jj.Remote
	remErr     error
	ops        []jj.Operation
	opsErr     error
	workspaces []jj.Workspace
	wsErr      error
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
	// 1. 校验 opID 并规范化日志与操作历史查询上限（多查 1 条用于判断 hasMore）。
	if opID == "" {
		return Snapshot{}, errors.New("opID is required")
	}
	skipOps := opLimit < 0
	if opLimit == 0 {
		opLimit = defaultOpLogLimit
	}
	queryLimit := logLimit
	if logLimit > 0 {
		queryLimit = logLimit + 1
	}
	opQueryLimit := opLimit + 1

	// 2. 并发拉取分叉列表、提交日志、引用元数据、操作日志与工作区。
	data := snapshotFetchData{
		opID:    opID,
		opLimit: opLimit,
		skipOps: skipOps,
	}
	var (
		revsErr error
		wg      sync.WaitGroup
	)
	wg.Add(6)
	if !skipOps {
		wg.Add(1)
	}
	go func() {
		defer wg.Done()
		// 独立于日志 revset 查询：分叉的兄弟节点可能被当前过滤条件排除。
		data.divergent, _ = p.Client.LogLite(ctx, opID, "divergent()", 0)
	}()
	go func() {
		defer wg.Done()
		data.revs, revsErr = p.Client.LogLite(ctx, opID, revset, queryLimit)
	}()
	go func() {
		defer wg.Done()
		data.bms, data.bmsErr = p.Client.Bookmarks(ctx, opID)
	}()
	go func() {
		defer wg.Done()
		data.tags, data.tagsErr = p.Client.Tags(ctx, opID)
	}()
	go func() {
		defer wg.Done()
		data.remotes, data.remErr = p.Client.Remotes(ctx, opID)
	}()
	if !skipOps {
		go func() {
			defer wg.Done()
			data.ops, data.opsErr = p.Client.OpLog(ctx, opID, opQueryLimit)
		}()
	}
	go func() {
		defer wg.Done()
		data.workspaces, data.wsErr = p.Client.Workspaces(ctx, opID)
	}()
	wg.Wait()

	// 3. 校验核心日志结果，截断超出 logLimit 的探测记录。
	if revsErr != nil {
		return Snapshot{}, revsErr
	}
	if logLimit > 0 && len(data.revs) > logLimit {
		data.revs = data.revs[:logLimit]
		data.logHasMore = true
	}

	// 4. 定位当前工作副本 @ 并加载其变更文件列表。
	data.wc, data.wcFiles = p.resolveWorkingCopyAndFiles(ctx, opID, data.revs)

	// 5. 对非致命元数据错误执行优雅降级并构建 DAG 图谱快照。
	return finalizeSnapshot(data), nil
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

func (p *Project) resolveWorkingCopyAndFiles(ctx context.Context, opID string, revs []jj.Revision) (*jj.Revision, []jj.ChangedFile) {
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
	return wc, wcFiles
}

func finalizeSnapshot(data snapshotFetchData) Snapshot {
	// 核心 Log 成功时，非致命元数据错误应优雅降级。
	if data.bmsErr != nil {
		data.bms = nil
	}
	if data.tagsErr != nil {
		data.tags = nil
	}
	if data.remErr != nil {
		data.remotes = nil
	}
	opsHasMore := data.skipOps
	if data.skipOps || data.opsErr != nil {
		data.ops = nil
	} else if len(data.ops) > data.opLimit {
		data.ops = data.ops[:data.opLimit]
		opsHasMore = true
	}
	if data.wsErr != nil {
		data.workspaces = nil
	}

	return Snapshot{
		OpID:        data.opID,
		Divergent:   data.divergent,
		Revisions:   data.revs,
		GraphRows:   jj.BuildGraph(data.revs),
		LogHasMore:  data.logHasMore,
		WorkingCopy: data.wc,
		WCFiles:     data.wcFiles,
		Bookmarks:   data.bms,
		Tags:        data.tags,
		Remotes:     data.remotes,
		Operations:  data.ops,
		OpsHasMore:  opsHasMore,
		Workspaces:  data.workspaces,
	}
}
