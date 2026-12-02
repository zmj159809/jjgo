package workspace

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"jjgo/internal/config"
	"jjgo/internal/jj"
)

const defaultOpLogLimit = 100

// Snapshot represents a consistent, single-operation repository state read via --at-op.
type Snapshot struct {
	OpID        string
	Revisions   []jj.Revision
	GraphRows   []jj.GraphRow
	WorkingCopy *jj.Revision
	WCFiles     []jj.ChangedFile
	Bookmarks   []jj.Bookmark
	Tags        []jj.Tag
	Remotes     []jj.Remote
	Operations  []jj.Operation
	// SyncWarning means this snapshot was read without synchronizing the working copy.
	SyncWarning error
}

// Project owns the jj.Client, op_heads watcher, and atomic snapshot reader for one repository.
type Project struct {
	ID     string
	Name   string
	Path   string
	Client *jj.Client

	mu        sync.Mutex
	lastOpID  string
	checking  bool
	watchStop func()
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
	opID, err := p.Client.CurrentOpID(ctx, snapshot)
	if err == nil {
		return p.FetchSnapshotAtOp(ctx, opID, revset, logLimit, opLimit)
	}
	// A colocated repo can be readable even when jj cannot create the
	// import/export lock needed for a working-copy snapshot.
	if !snapshot || !strings.Contains(err.Error(), "Failed to take lock for Git import/export") {
		return Snapshot{}, err
	}
	warning := err
	opID, err = p.Client.CurrentOpID(ctx, false)
	if err == nil {
		var snap Snapshot
		snap, err = p.FetchSnapshotAtOp(ctx, opID, revset, logLimit, opLimit)
		if err == nil {
			snap.SyncWarning = warning
			return snap, nil
		}
	}
	return Snapshot{}, fmt.Errorf("%w; read-only snapshot failed: %w", warning, err)
}

// FetchSnapshotAtOp loads a full atomic snapshot at the exact opID without snapshotting or mutating op_heads.
func (p *Project) FetchSnapshotAtOp(ctx context.Context, opID, revset string, logLimit, opLimit int) (Snapshot, error) {
	if opID == "" {
		return Snapshot{}, errors.New("opID is required")
	}
	if opLimit <= 0 {
		opLimit = defaultOpLogLimit
	}

	var (
		revs    []jj.Revision
		bms     []jj.Bookmark
		tags    []jj.Tag
		remotes []jj.Remote
		ops     []jj.Operation
		revsErr error
		bmsErr  error
		tagsErr error
		remErr  error
		opsErr  error
		wg      sync.WaitGroup
	)

	wg.Add(5)
	go func() {
		defer wg.Done()
		revs, revsErr = p.Client.Log(ctx, opID, revset, logLimit)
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
	go func() {
		defer wg.Done()
		ops, opsErr = p.Client.OpLog(ctx, opID, opLimit)
	}()
	wg.Wait()

	if revsErr != nil {
		return Snapshot{}, revsErr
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
		if wcRevs, wcErr := p.Client.Log(ctx, opID, "@", 1); wcErr == nil && len(wcRevs) == 1 {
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
	if opsErr != nil {
		ops = nil
	}

	p.mu.Lock()
	p.lastOpID = opID
	p.mu.Unlock()

	return Snapshot{
		OpID:        opID,
		Revisions:   revs,
		GraphRows:   jj.BuildGraph(revs),
		WorkingCopy: wc,
		WCFiles:     wcFiles,
		Bookmarks:   bms,
		Tags:        tags,
		Remotes:     remotes,
		Operations:  ops,
	}, nil
}

// CheckExternalOpChange queries the latest op_id with --ignore-working-copy (never touching op_heads)
// and reports changed=true only if it differs from the last known op_id.
func (p *Project) CheckExternalOpChange(ctx context.Context) (string, bool, error) {
	p.mu.Lock()
	if p.checking {
		p.mu.Unlock()
		return "", false, nil
	}
	p.checking = true
	prev := p.lastOpID
	p.mu.Unlock()

	defer func() {
		p.mu.Lock()
		p.checking = false
		p.mu.Unlock()
	}()

	cur, err := p.Client.CurrentOpID(ctx, false)
	if err != nil {
		return "", false, err
	}
	if cur == "" || cur == prev {
		return cur, false, nil
	}

	p.mu.Lock()
	if cur == p.lastOpID {
		p.mu.Unlock()
		return cur, false, nil
	}
	p.lastOpID = cur
	p.mu.Unlock()
	return cur, true, nil
}

// StartWatch begins watching .jj/repo/op_heads using factory and calls onOpChanged when an external op change occurs.
func (p *Project) StartWatch(factory WatcherFactory, onOpChanged func(projectID, newOpID string)) error {
	if factory == nil {
		return nil
	}
	p.StopWatch()

	dir, err := jj.ResolveOpHeadsDir(p.Path)
	if err != nil {
		return err
	}

	watchCtx, cancel := context.WithCancel(context.Background())
	stopWatch, err := factory(watchCtx, dir, func() {
		go func() {
			newOpID, changed, checkErr := p.CheckExternalOpChange(watchCtx)
			if checkErr == nil && changed && onOpChanged != nil {
				onOpChanged(p.ID, newOpID)
			}
		}()
	})
	if err != nil {
		cancel()
		return err
	}

	p.mu.Lock()
	p.watchStop = func() {
		cancel()
		if stopWatch != nil {
			stopWatch()
		}
	}
	p.mu.Unlock()
	return nil
}

// StopWatch stops the active op_heads watcher if running.
func (p *Project) StopWatch() {
	p.mu.Lock()
	stop := p.watchStop
	p.watchStop = nil
	p.mu.Unlock()
	if stop != nil {
		stop()
	}
}
