package config

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// DefaultLockTimeout bounds how long a coordinator waits for the cross-process
// config file lock before reporting ErrConfigBusy.
const DefaultLockTimeout = 5 * time.Second

// SnapshotState classifies the outcome of reading config.json from disk.
type SnapshotState string

const (
	StateMissing             SnapshotState = "missing"
	StateLoaded              SnapshotState = "loaded"
	StateCorrupt             SnapshotState = "corrupt"
	StateUnreadable          SnapshotState = "unreadable"
	StateUnexpectedlyMissing SnapshotState = "unexpectedly_missing"
)

// Snapshot is the parsed state of config.json together with its revision and hash.
type Snapshot struct {
	State    SnapshotState
	Config   Config
	Revision uint64
	SHA256   string
	Err      error
}

// PublishStatus classifies the durability outcome of a coordinated config write.
type PublishStatus string

const (
	PublishNotPublished PublishStatus = "not_published"
	PublishPublished    PublishStatus = "published"
	PublishUnknown      PublishStatus = "unknown"
)

// PublishResult reports the outcome of Commit or Reconcile.
type PublishResult struct {
	Status        PublishStatus
	Revision      uint64
	Config        Config
	ConfigSHA256  string
	NoOp          bool
	AIChanged     bool
	DirSyncFailed bool
	Err           error
}

// CommitKind identifies the logical owner of a config mutation.
type CommitKind string

const (
	CommitSettings           CommitKind = "settings"
	CommitLayout             CommitKind = "layout"
	CommitProjectHistory     CommitKind = "project_history"
	CommitRevsetFavorites    CommitKind = "revset_favorites"
	CommitSecretPrepare      CommitKind = "secret_prepare"
	CommitSecretPublish      CommitKind = "secret_publish"
	CommitSecretClear        CommitKind = "secret_clear"
	CommitSecretCleanupState CommitKind = "secret_cleanup_state"
	CommitGeneralPref        CommitKind = "general_pref"
)

// CommitRequest describes a field-level mutation applied on top of the latest
// on-disk config while holding the per-path FIFO queue and cross-process lock.
type CommitRequest struct {
	Kind            CommitKind
	Seq             uint64
	DebounceKey     string
	SensitiveValues []string
	// CheckConflict optionally rejects stale mutations when the authoritative
	// config file already existed on disk (existed=true). It is skipped when
	// existed=false (first install) unless the caller handles absence itself.
	CheckConflict func(latest Config, existed bool) error
	// Apply mutates latest (a deep clone of the authoritative config).
	// Returning changed=false skips writing and leaves Revision unchanged.
	// Returning a non-nil error aborts with PublishNotPublished.
	Apply func(latest *Config) (changed bool, err error)
}

// FileLock represents an acquired exclusive cross-process lock.
type FileLock interface {
	Unlock() error
}

// Sentinel errors returned by Coordinator operations.
var (
	ErrConfigBusy      = errors.New("config file is locked by another operation")
	ErrEntryBusy       = errors.New("credential entry is locked by another operation")
	ErrConfigCorrupt   = errors.New("config file is corrupt")
	ErrConfigMissing   = errors.New("existing config file is unexpectedly missing")
	ErrConfigRead      = errors.New("config file cannot be read")
	ErrConfigConflict  = errors.New("config fields changed concurrently")
	ErrPublishUnknown  = errors.New("config publish outcome is unknown; reconcile required")
	ErrStaleCommit     = errors.New("superseded debounced config commit skipped")
	ErrSecretConflict  = errors.New("conflicting credential storage fields")
	ErrPlaintextSecret = errors.New("refused to write plaintext credential into config")
	ErrNoConfigPath    = errors.New("no writable configuration path")
)

type tempFile interface {
	Name() string
	Write([]byte) (int, error)
	Sync() error
	Close() error
}

type fsOps struct {
	readFile   func(string) ([]byte, error)
	stat       func(string) (os.FileInfo, error)
	mkdirAll   func(string, os.FileMode) error
	createTemp func(string, string) (tempFile, error)
	remove     func(string) error
	rename     func(string, string) error
	syncDir    func(string) error
}

func defaultFSOps() fsOps {
	return fsOps{
		readFile: os.ReadFile,
		stat:     os.Stat,
		mkdirAll: os.MkdirAll,
		createTemp: func(dir, pattern string) (tempFile, error) {
			return os.CreateTemp(dir, pattern)
		},
		remove: os.Remove,
		rename: os.Rename,
		syncDir: func(dir string) error {
			if runtime.GOOS == "windows" {
				return nil
			}
			d, err := os.Open(dir)
			if err != nil {
				return fmt.Errorf("open config directory for sync: %w", err)
			}
			defer d.Close()
			if err := d.Sync(); err != nil {
				return fmt.Errorf("sync config directory: %w", err)
			}
			return nil
		},
	}
}

type pendingUnknown struct {
	baseExisted      bool
	baseRevision     uint64
	baseHash         string
	expectedRevision uint64
	expectedHash     string
	expectedConfig   Config
	aiChanged        bool
	dirSyncFailed    bool
	lastErr          error
}

type queueWaiter struct {
	ch chan struct{}
}

// Coordinator serializes all writes to a canonical config.json path across
// goroutines (strict FIFO) and processes (OS file lock), merges updates onto
// the latest on-disk snapshot, tracks publish outcomes, and reconciles Unknown
// states before resuming credential writes or cleanup.
type Coordinator struct {
	path      string
	canonical string
	lockPath  string
	lockWait  time.Duration

	mu                sync.Mutex
	busy              bool
	waiters           []*queueWaiter
	latestDebounceSeq map[string]uint64
	everExisted       bool
	lastKnownRevision uint64
	lastKnownHash     string
	unknown           *pendingUnknown
	ops               fsOps
}

var (
	registryMu sync.Mutex
	registry   = make(map[string]*Coordinator)
)

// CoordinatorForPath returns the process-wide Coordinator shared by all callers
// targeting the same canonical config path.
func CoordinatorForPath(path string) *Coordinator {
	canon := canonicalConfigPath(path)
	key := coordinatorMapKey(canon)
	registryMu.Lock()
	defer registryMu.Unlock()
	if c, ok := registry[key]; ok {
		return c
	}
	c := newCoordinator(path, canon)
	registry[key] = c
	return c
}

// NewCoordinator constructs an isolated Coordinator for path (primarily useful
// for tests and fault injection).
func NewCoordinator(path string) *Coordinator {
	return newCoordinator(path, canonicalConfigPath(path))
}

func newCoordinator(path, canon string) *Coordinator {
	clean := filepath.Clean(path)
	return &Coordinator{
		path:              clean,
		canonical:         canon,
		lockPath:          filepath.Join(filepath.Dir(canon), "."+filepath.Base(canon)+".lock"),
		lockWait:          DefaultLockTimeout,
		latestDebounceSeq: make(map[string]uint64),
		ops:               defaultFSOps(),
	}
}

// Path returns the coordinator's configured path.
func (c *Coordinator) Path() string { return c.path }

// SetLockTimeout overrides how long Commit/Reconcile wait for the OS file lock.
func (c *Coordinator) SetLockTimeout(d time.Duration) {
	c.mu.Lock()
	c.lockWait = d
	c.mu.Unlock()
}

// MarkKnownExisting records that the config file is known to have existed
// previously so a sudden disappearance is treated as StateUnexpectedlyMissing
// rather than a fresh first install.
func (c *Coordinator) MarkKnownExisting() {
	c.mu.Lock()
	c.everExisted = true
	c.mu.Unlock()
}

// IsUnknown reports whether the coordinator is paused due to an unresolved
// PublishUnknown outcome.
func (c *Coordinator) IsUnknown() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.unknown != nil
}

// UnknownError returns the error associated with the current Unknown state, if any.
func (c *Coordinator) UnknownError() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.unknown == nil {
		return nil
	}
	return c.unknown.lastErr
}

// LoadSnapshot reads config.json without taking the file lock and classifies
// missing, loaded, corrupt, and unreadable states.
func LoadSnapshot(path string) Snapshot {
	return readSnapshotWithOps(path, defaultFSOps(), false)
}

// ReadSnapshot reads config.json using the coordinator's state (including
// whether the file was previously observed to exist).
func (c *Coordinator) ReadSnapshot() Snapshot {
	c.mu.Lock()
	ever := c.everExisted
	ops := c.ops
	c.mu.Unlock()
	return readSnapshotWithOps(c.path, ops, ever)
}

// AcquireEntryLock obtains an exclusive cross-process lock for a single
// credential cleanup/prepare entry under <configDir>/.jjgo-locks/.
// Callers must always acquire entry locks BEFORE calling Coordinator.Commit.
func (c *Coordinator) AcquireEntryLock(ctx context.Context, entry PendingSecretCleanup, timeout time.Duration) (FileLock, error) {
	if strings.TrimSpace(c.path) == "" {
		return nil, ErrNoConfigPath
	}
	if err := entry.Validate(); err != nil {
		return nil, err
	}
	lockPath := c.entryLockPath(entry)
	return acquireFileLock(ctx, lockPath, timeout, ErrEntryBusy)
}

func (c *Coordinator) entryLockPath(entry PendingSecretCleanup) string {
	sum := sha256.Sum256([]byte(entry.Backend + "\x00" + entry.Purpose + "\x00" + entry.Target + "\x00" + entry.ID))
	return filepath.Join(filepath.Dir(c.canonical), ".jjgo-locks", "secret-"+hex.EncodeToString(sum[:16])+".lock")
}

// Commit executes a coordinated read-merge-publish-verify cycle.
func (c *Coordinator) Commit(ctx context.Context, req CommitRequest) PublishResult {
	if strings.TrimSpace(c.path) == "" {
		return PublishResult{Status: PublishNotPublished, Err: ErrNoConfigPath}
	}
	if req.Apply == nil {
		return PublishResult{Status: PublishNotPublished, Err: errors.New("config commit missing Apply function")}
	}
	if ctx == nil {
		ctx = context.Background()
	}

	if req.DebounceKey != "" && req.Seq > 0 {
		c.mu.Lock()
		if cur := c.latestDebounceSeq[req.DebounceKey]; req.Seq < cur {
			c.mu.Unlock()
			return PublishResult{Status: PublishNotPublished, Err: ErrStaleCommit}
		} else {
			c.latestDebounceSeq[req.DebounceKey] = req.Seq
		}
		c.mu.Unlock()
	}

	if err := c.enterQueue(ctx); err != nil {
		return PublishResult{Status: PublishNotPublished, Err: err}
	}
	defer c.leaveQueue()

	// Re-check debounce staleness after waiting behind earlier commits.
	if req.DebounceKey != "" && req.Seq > 0 {
		c.mu.Lock()
		stale := req.Seq < c.latestDebounceSeq[req.DebounceKey]
		c.mu.Unlock()
		if stale {
			return PublishResult{Status: PublishNotPublished, Err: ErrStaleCommit}
		}
	}

	c.mu.Lock()
	unk := c.unknown
	lockWait := c.lockWait
	ops := c.ops
	ever := c.everExisted
	c.mu.Unlock()
	if unk != nil {
		return PublishResult{
			Status:        PublishUnknown,
			DirSyncFailed: unk.dirSyncFailed,
			Err:           fmt.Errorf("%w: %v", ErrPublishUnknown, unk.lastErr),
		}
	}

	flock, err := acquireFileLock(ctx, c.lockPath, lockWait, ErrConfigBusy)
	if err != nil {
		return PublishResult{Status: PublishNotPublished, Err: err}
	}
	defer func() { _ = flock.Unlock() }()

	snap := readSnapshotWithOps(c.path, ops, ever)
	switch snap.State {
	case StateLoaded:
		c.mu.Lock()
		c.everExisted = true
		c.lastKnownRevision = snap.Revision
		c.lastKnownHash = snap.SHA256
		c.mu.Unlock()
	case StateMissing:
		// Confirmed first install (never observed existing before).
	case StateCorrupt:
		return PublishResult{Status: PublishNotPublished, Err: fmt.Errorf("%w: %v", ErrConfigCorrupt, snap.Err)}
	case StateUnexpectedlyMissing:
		return PublishResult{Status: PublishNotPublished, Err: ErrConfigMissing}
	default:
		return PublishResult{Status: PublishNotPublished, Err: fmt.Errorf("%w: %v", ErrConfigRead, snap.Err)}
	}

	before := snap.Config.Clone()
	next := snap.Config.Clone()
	if req.CheckConflict != nil {
		if err := req.CheckConflict(before, snap.State == StateLoaded); err != nil {
			return PublishResult{Status: PublishNotPublished, Revision: snap.Revision, Config: before, Err: err}
		}
	}
	changed, err := req.Apply(&next)
	if err != nil {
		return PublishResult{Status: PublishNotPublished, Revision: snap.Revision, Config: before, Err: err}
	}
	if !changed {
		return PublishResult{
			Status:       PublishPublished,
			Revision:     snap.Revision,
			Config:       before,
			ConfigSHA256: snap.SHA256,
			NoOp:         true,
		}
	}

	if err := validateCommitSecretInvariants(req.Kind, before, next); err != nil {
		return PublishResult{Status: PublishNotPublished, Revision: snap.Revision, Config: before, Err: err}
	}

	next.Revision = snap.Revision + 1
	data, err := Marshal(next)
	if err != nil {
		return PublishResult{Status: PublishNotPublished, Revision: snap.Revision, Config: before, Err: err}
	}
	// Keep next normalized to match exact marshaled JSON.
	next.applyDefaults()

	if err := RejectPlaintextSecrets(data, req.SensitiveValues); err != nil {
		return PublishResult{Status: PublishNotPublished, Revision: snap.Revision, Config: before, Err: err}
	}

	aiChanged := AIConfigChanged(before, next)
	return c.publishObserved(ops, snap, data, next, aiChanged)
}

// Reconcile resolves a prior PublishUnknown outcome by acquiring the config lock,
// re-reading config.json, comparing against the expected and base snapshots, and
// retrying directory sync when the new version is visible but unsynced.
// If disk state matches neither expected nor base, Reconcile stays Unknown.
func (c *Coordinator) Reconcile(ctx context.Context) PublishResult {
	if strings.TrimSpace(c.path) == "" {
		return PublishResult{Status: PublishNotPublished, Err: ErrNoConfigPath}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := c.enterQueue(ctx); err != nil {
		return PublishResult{Status: PublishUnknown, Err: err}
	}
	defer c.leaveQueue()

	c.mu.Lock()
	unk := c.unknown
	lockWait := c.lockWait
	ops := c.ops
	ever := c.everExisted
	c.mu.Unlock()

	flock, err := acquireFileLock(ctx, c.lockPath, lockWait, ErrConfigBusy)
	if err != nil {
		return PublishResult{Status: PublishUnknown, Err: err}
	}
	defer func() { _ = flock.Unlock() }()

	if unk == nil {
		snap := readSnapshotWithOps(c.path, ops, ever)
		switch snap.State {
		case StateLoaded:
			c.mu.Lock()
			c.everExisted = true
			c.lastKnownRevision = snap.Revision
			c.lastKnownHash = snap.SHA256
			c.mu.Unlock()
			return PublishResult{
				Status:       PublishPublished,
				Revision:     snap.Revision,
				Config:       snap.Config,
				ConfigSHA256: snap.SHA256,
				NoOp:         true,
			}
		case StateMissing:
			return PublishResult{Status: PublishNotPublished, NoOp: true}
		case StateCorrupt:
			return PublishResult{Status: PublishUnknown, Err: fmt.Errorf("%w: %v", ErrConfigCorrupt, snap.Err)}
		case StateUnexpectedlyMissing:
			return PublishResult{Status: PublishUnknown, Err: ErrConfigMissing}
		default:
			return PublishResult{Status: PublishUnknown, Err: fmt.Errorf("%w: %v", ErrConfigRead, snap.Err)}
		}
	}

	dir := filepath.Dir(c.path)
	snap := readSnapshotWithOps(c.path, ops, unk.baseExisted)
	if snap.State == StateCorrupt || snap.State == StateUnreadable || snap.State == StateUnexpectedlyMissing {
		return PublishResult{
			Status:        PublishUnknown,
			DirSyncFailed: unk.dirSyncFailed,
			Err:           fmt.Errorf("%w: %v", ErrPublishUnknown, snap.Err),
		}
	}

	// Case 1: New version is visible on disk. Ensure parent dir sync succeeds.
	if snap.State == StateLoaded && snap.SHA256 == unk.expectedHash {
		if unk.dirSyncFailed {
			if err := ops.syncDir(dir); err != nil {
				c.mu.Lock()
				if c.unknown != nil {
					c.unknown.lastErr = err
					c.unknown.dirSyncFailed = true
				}
				c.mu.Unlock()
				return PublishResult{
					Status:        PublishUnknown,
					Revision:      snap.Revision,
					Config:        snap.Config,
					ConfigSHA256:  snap.SHA256,
					DirSyncFailed: true,
					Err:           err,
				}
			}
		}
		c.mu.Lock()
		c.unknown = nil
		c.everExisted = true
		c.lastKnownRevision = snap.Revision
		c.lastKnownHash = snap.SHA256
		c.mu.Unlock()
		return PublishResult{
			Status:       PublishPublished,
			Revision:     snap.Revision,
			Config:       snap.Config,
			ConfigSHA256: snap.SHA256,
			AIChanged:    unk.aiChanged,
		}
	}

	// Case 2: Base version (or pre-install absence) is visible. Sync dir and re-verify.
	matchesBase := (unk.baseExisted && snap.State == StateLoaded && snap.SHA256 == unk.baseHash) ||
		(!unk.baseExisted && snap.State == StateMissing)
	if matchesBase {
		if unk.dirSyncFailed {
			if err := ops.syncDir(dir); err != nil {
				c.mu.Lock()
				if c.unknown != nil {
					c.unknown.lastErr = err
					c.unknown.dirSyncFailed = true
				}
				c.mu.Unlock()
				return PublishResult{
					Status:        PublishUnknown,
					DirSyncFailed: true,
					Err:           err,
				}
			}
		}
		// Re-read after dir sync completes to confirm state did not flip.
		recheck := readSnapshotWithOps(c.path, ops, unk.baseExisted)
		if recheck.State == StateLoaded && recheck.SHA256 == unk.expectedHash {
			c.mu.Lock()
			c.unknown = nil
			c.everExisted = true
			c.lastKnownRevision = recheck.Revision
			c.lastKnownHash = recheck.SHA256
			c.mu.Unlock()
			return PublishResult{
				Status:       PublishPublished,
				Revision:     recheck.Revision,
				Config:       recheck.Config,
				ConfigSHA256: recheck.SHA256,
				AIChanged:    unk.aiChanged,
			}
		}
		stillBase := (unk.baseExisted && recheck.State == StateLoaded && recheck.SHA256 == unk.baseHash) ||
			(!unk.baseExisted && recheck.State == StateMissing)
		if stillBase {
			c.mu.Lock()
			c.unknown = nil
			if recheck.State == StateLoaded {
				c.everExisted = true
				c.lastKnownRevision = recheck.Revision
				c.lastKnownHash = recheck.SHA256
			}
			c.mu.Unlock()
			return PublishResult{
				Status:       PublishNotPublished,
				Revision:     recheck.Revision,
				Config:       recheck.Config,
				ConfigSHA256: recheck.SHA256,
				Err:          unk.lastErr,
			}
		}
	}

	// Case 3: Disk matches neither expected nor base; refuse to guess or roll back.
	return PublishResult{
		Status:        PublishUnknown,
		Revision:      snap.Revision,
		Config:        snap.Config,
		ConfigSHA256:  snap.SHA256,
		DirSyncFailed: unk.dirSyncFailed,
		Err:           fmt.Errorf("%w: disk state matches neither expected revision %d nor base revision %d", ErrPublishUnknown, unk.expectedRevision, unk.baseRevision),
	}
}

func (c *Coordinator) writeRawAtomic(ctx context.Context, data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if !strings.HasPrefix(trimmed, "{") {
		return fmt.Errorf("parse config %q: expected a JSON object", c.path)
	}
	var parsed Config
	if err := json.Unmarshal(data, &parsed); err != nil {
		return fmt.Errorf("parse config %q: %w", c.path, err)
	}
	parsed.applyDefaults()
	if ctx == nil {
		ctx = context.Background()
	}
	if err := c.enterQueue(ctx); err != nil {
		return err
	}
	defer c.leaveQueue()

	c.mu.Lock()
	unk := c.unknown
	lockWait := c.lockWait
	ops := c.ops
	ever := c.everExisted
	c.mu.Unlock()
	if unk != nil {
		return fmt.Errorf("%w: %v", ErrPublishUnknown, unk.lastErr)
	}

	flock, err := acquireFileLock(ctx, c.lockPath, lockWait, ErrConfigBusy)
	if err != nil {
		return err
	}
	defer func() { _ = flock.Unlock() }()

	snap := readSnapshotWithOps(c.path, ops, ever)
	switch snap.State {
	case StateLoaded:
		c.mu.Lock()
		c.everExisted = true
		c.mu.Unlock()
	case StateMissing:
	case StateCorrupt:
		return fmt.Errorf("%w: %v", ErrConfigCorrupt, snap.Err)
	case StateUnexpectedlyMissing:
		return ErrConfigMissing
	default:
		return fmt.Errorf("%w: %v", ErrConfigRead, snap.Err)
	}

	res := c.publishObserved(ops, snap, data, parsed, AIConfigChanged(snap.Config, parsed))
	if res.Status != PublishPublished {
		return res.Err
	}
	return nil
}

func (c *Coordinator) publishObserved(ops fsOps, base Snapshot, data []byte, expectedCfg Config, aiChanged bool) PublishResult {
	expectedHash := sha256Hex(data)
	dir := filepath.Dir(c.path)
	baseExisted := base.State == StateLoaded

	if err := ops.mkdirAll(dir, 0o755); err != nil {
		return PublishResult{
			Status:   PublishNotPublished,
			Revision: base.Revision,
			Config:   base.Config,
			Err:      fmt.Errorf("create config dir %q: %w", dir, err),
		}
	}
	tmp, err := ops.createTemp(dir, "config-*.tmp")
	if err != nil {
		return PublishResult{
			Status:   PublishNotPublished,
			Revision: base.Revision,
			Config:   base.Config,
			Err:      fmt.Errorf("create temp config: %w", err),
		}
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = ops.remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return PublishResult{
			Status:   PublishNotPublished,
			Revision: base.Revision,
			Config:   base.Config,
			Err:      fmt.Errorf("write temp config: %w", err),
		}
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return PublishResult{
			Status:   PublishNotPublished,
			Revision: base.Revision,
			Config:   base.Config,
			Err:      fmt.Errorf("sync temp config: %w", err),
		}
	}
	if err := tmp.Close(); err != nil {
		return PublishResult{
			Status:   PublishNotPublished,
			Revision: base.Revision,
			Config:   base.Config,
			Err:      fmt.Errorf("close temp config: %w", err),
		}
	}

	if err := ops.rename(tmpPath, c.path); err != nil {
		// Re-check disk in case rename completed despite returning an error.
		recheck := readSnapshotWithOps(c.path, ops, baseExisted)
		matchesBase := (baseExisted && recheck.State == StateLoaded && recheck.SHA256 == base.SHA256) ||
			(!baseExisted && recheck.State == StateMissing)
		if matchesBase {
			return PublishResult{
				Status:   PublishNotPublished,
				Revision: base.Revision,
				Config:   base.Config,
				Err:      fmt.Errorf("replace config %q: %w", c.path, err),
			}
		}
		if recheck.State == StateLoaded && recheck.SHA256 == expectedHash {
			cleanup = false
			// Fall through to directory sync and final verification.
		} else {
			wrapped := fmt.Errorf("replace config %q (outcome unknown): %w", c.path, err)
			c.recordUnknown(&pendingUnknown{
				baseExisted:      baseExisted,
				baseRevision:     base.Revision,
				baseHash:         base.SHA256,
				expectedRevision: expectedCfg.Revision,
				expectedHash:     expectedHash,
				expectedConfig:   expectedCfg.Clone(),
				aiChanged:        aiChanged,
				dirSyncFailed:    false,
				lastErr:          wrapped,
			})
			return PublishResult{
				Status:   PublishUnknown,
				Revision: expectedCfg.Revision,
				Err:      wrapped,
			}
		}
	} else {
		cleanup = false
	}

	if err := ops.syncDir(dir); err != nil {
		wrapped := fmt.Errorf("sync config directory: %w", err)
		c.recordUnknown(&pendingUnknown{
			baseExisted:      baseExisted,
			baseRevision:     base.Revision,
			baseHash:         base.SHA256,
			expectedRevision: expectedCfg.Revision,
			expectedHash:     expectedHash,
			expectedConfig:   expectedCfg.Clone(),
			aiChanged:        aiChanged,
			dirSyncFailed:    true,
			lastErr:          wrapped,
		})
		return PublishResult{
			Status:        PublishUnknown,
			Revision:      expectedCfg.Revision,
			DirSyncFailed: true,
			Err:           wrapped,
		}
	}

	verify := readSnapshotWithOps(c.path, ops, true)
	if verify.State != StateLoaded || verify.SHA256 != expectedHash || verify.Revision != expectedCfg.Revision {
		var reason error
		if verify.Err != nil {
			reason = fmt.Errorf("verify published config: %w", verify.Err)
		} else {
			reason = fmt.Errorf("verify published config: content mismatch (got rev %d, want rev %d)", verify.Revision, expectedCfg.Revision)
		}
		c.recordUnknown(&pendingUnknown{
			baseExisted:      baseExisted,
			baseRevision:     base.Revision,
			baseHash:         base.SHA256,
			expectedRevision: expectedCfg.Revision,
			expectedHash:     expectedHash,
			expectedConfig:   expectedCfg.Clone(),
			aiChanged:        aiChanged,
			dirSyncFailed:    false,
			lastErr:          reason,
		})
		return PublishResult{
			Status:   PublishUnknown,
			Revision: verify.Revision,
			Err:      reason,
		}
	}

	c.mu.Lock()
	c.unknown = nil
	c.everExisted = true
	c.lastKnownRevision = verify.Revision
	c.lastKnownHash = verify.SHA256
	c.mu.Unlock()
	return PublishResult{
		Status:       PublishPublished,
		Revision:     verify.Revision,
		Config:       verify.Config,
		ConfigSHA256: verify.SHA256,
		AIChanged:    aiChanged,
	}
}

func (c *Coordinator) recordUnknown(unk *pendingUnknown) {
	c.mu.Lock()
	c.unknown = unk
	c.mu.Unlock()
}

func (c *Coordinator) enterQueue(ctx context.Context) error {
	c.mu.Lock()
	if !c.busy {
		c.busy = true
		c.mu.Unlock()
		return nil
	}
	w := &queueWaiter{ch: make(chan struct{})}
	c.waiters = append(c.waiters, w)
	c.mu.Unlock()

	select {
	case <-w.ch:
		return nil
	case <-ctx.Done():
		c.mu.Lock()
		for i, cur := range c.waiters {
			if cur == w {
				c.waiters = append(c.waiters[:i], c.waiters[i+1:]...)
				c.mu.Unlock()
				return ctx.Err()
			}
		}
		c.mu.Unlock()
		// Waiter was already dequeued and granted ownership; wait for close
		// and immediately pass the baton onward so the queue cannot stall.
		<-w.ch
		c.leaveQueue()
		return ctx.Err()
	}
}

func (c *Coordinator) leaveQueue() {
	c.mu.Lock()
	if len(c.waiters) == 0 {
		c.busy = false
		c.mu.Unlock()
		return
	}
	next := c.waiters[0]
	c.waiters = c.waiters[1:]
	c.mu.Unlock()
	close(next.ch)
}

func readSnapshotWithOps(path string, ops fsOps, everExisted bool) Snapshot {
	if info, err := ops.stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if everExisted {
				return Snapshot{State: StateUnexpectedlyMissing, Err: ErrConfigMissing}
			}
			return Snapshot{State: StateMissing, Config: DefaultConfig()}
		}
		return Snapshot{State: StateUnreadable, Err: fmt.Errorf("stat config %q: %w", path, err)}
	} else if info.IsDir() {
		return Snapshot{State: StateUnreadable, Err: fmt.Errorf("config %q is a directory", path)}
	}

	data, err := ops.readFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if everExisted {
				return Snapshot{State: StateUnexpectedlyMissing, Err: ErrConfigMissing}
			}
			return Snapshot{State: StateMissing, Config: DefaultConfig()}
		}
		return Snapshot{State: StateUnreadable, Err: fmt.Errorf("read config %q: %w", path, err)}
	}
	if !strings.HasPrefix(strings.TrimSpace(string(data)), "{") {
		return Snapshot{State: StateCorrupt, Err: fmt.Errorf("parse config %q: expected a JSON object", path)}
	}
	cfg := DefaultConfig()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Snapshot{State: StateCorrupt, Err: fmt.Errorf("parse config %q: %w", path, err)}
	}
	cfg.applyDefaults()
	return Snapshot{
		State:    StateLoaded,
		Config:   cfg,
		Revision: cfg.Revision,
		SHA256:   sha256Hex(data),
	}
}

func validateCommitSecretInvariants(kind CommitKind, before, next Config) error {
	// Preserve pre-existing conflicting fields on unrelated preference/layout saves.
	ghTouched := before.EncryptedGitHubPAT != next.EncryptedGitHubPAT || !before.GitHubPATRef.Equal(next.GitHubPATRef)
	if ghTouched || kind == CommitSecretPrepare || kind == CommitSecretPublish || kind == CommitSecretClear {
		if next.EncryptedGitHubPAT != "" && next.GitHubPATRef != nil {
			return ErrSecretConflict
		}
		if ghTouched && next.GitHubPATRef != nil {
			if err := next.GitHubPATRef.Validate(); err != nil {
				return err
			}
		}
	}
	aiTouched := before.AI.EncryptedAPIKey != next.AI.EncryptedAPIKey || !before.AI.CredentialRef.Equal(next.AI.CredentialRef)
	if aiTouched || kind == CommitSecretPrepare || kind == CommitSecretPublish || kind == CommitSecretClear {
		if next.AI.EncryptedAPIKey != "" && next.AI.CredentialRef != nil {
			return ErrSecretConflict
		}
		if aiTouched && next.AI.CredentialRef != nil {
			if err := next.AI.CredentialRef.Validate(); err != nil {
				return err
			}
		}
	}
	for id, profile := range next.AIProfiles {
		prior, exists := before.AIProfiles[id]
		if !exists && !before.AIProfilesMigrated && next.AIProfilesMigrated {
			// The legacy slot may contain unsupported metadata. Moving it unchanged
			// preserves recovery options and leaves runtime binding checks in force.
			migrated := before.Clone()
			migrated.MigrateAIProfiles()
			if legacy, ok := migrated.AIProfiles[id]; ok && legacy.Equal(profile) {
				continue
			}
		}
		if prior.EncryptedAPIKey == profile.EncryptedAPIKey && prior.CredentialRef.Equal(profile.CredentialRef) {
			continue
		}
		if profile.EncryptedAPIKey != "" && profile.CredentialRef != nil {
			return ErrSecretConflict
		}
		if profile.CredentialRef != nil {
			if err := profile.CredentialRef.Validate(); err != nil {
				return err
			}
		}
	}
	if kind == CommitSecretPrepare || kind == CommitSecretPublish || kind == CommitSecretClear || kind == CommitSecretCleanupState {
		for _, entry := range next.PendingSecretCleanup {
			if err := entry.Validate(); err != nil {
				return err
			}
		}
	}
	return nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func canonicalConfigPath(raw string) string {
	clean := filepath.Clean(raw)
	if abs, err := filepath.Abs(clean); err == nil {
		clean = abs
	}
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		return filepath.Clean(resolved)
	}
	dir := filepath.Dir(clean)
	if resolvedDir, err := filepath.EvalSymlinks(dir); err == nil {
		return filepath.Join(filepath.Clean(resolvedDir), filepath.Base(clean))
	}
	return clean
}

func coordinatorMapKey(canon string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(canon)
	}
	return canon
}
