package workspace

import (
	"context"
	"errors"
	"sync"

	"jjgo/internal/config"
	"jjgo/internal/jj"
)

const defaultOpLogLimit = 100

// Snapshot represents a consistent, single-operation repository state read via --at-op.
type Snapshot struct {
	Divergent   []jj.Revision
	OpID        string
	Revisions   []jj.Revision
	GraphRows   []jj.GraphRow
	LogHasMore  bool
	WorkingCopy *jj.Revision
	WCFiles     []jj.ChangedFile
	Bookmarks   []jj.Bookmark
	Tags        []jj.Tag
	Remotes     []jj.Remote
	Operations  []jj.Operation
	OpsHasMore  bool
	Workspaces  []jj.Workspace
}

// Project owns the jj.Client, op_heads watcher, and atomic snapshot reader for one repository.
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

// NewProject builds a Project from a config entry and jj.Runner.
func NewProject(entry config.ProjectEntry, runner jj.Runner) *Project {
	return &Project{
		ID:     entry.ID,
		Name:   entry.Name,
		Path:   entry.Path,
		Client: jj.NewClient(entry.Path, runner),
	}
}

// LastOpID returns the last observed operation ID for this project.
func (p *Project) LastOpID() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.lastOpID
}

// FetchSnapshot resolves the current op_id (optionally snapshotting @ once) and reads all views atomically.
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

// FetchSnapshotAtOp loads a full atomic snapshot at the exact opID without snapshotting or mutating op_heads.
// Pass opLimit < 0 to skip loading OpLog (marking OpsHasMore=true for lazy loading).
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
		// Independent of the log revset: a sibling may be filtered out.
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

	// Non-fatal metadata errors degrade cleanly if core Log succeeded.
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

// CheckExternalOpChange queries the latest op_id with --ignore-working-copy (never touching op_heads)
// and reports changed=true only if it differs from the last known op_id.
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

// StartWatch begins watching .jj/repo/op_heads using factory and calls onOpChanged when an external op change occurs.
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

// StopWatch stops the active op_heads watcher if running.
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
