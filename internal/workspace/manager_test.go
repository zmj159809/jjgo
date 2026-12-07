package workspace

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"jjgo/internal/config"
	"jjgo/internal/jj"
)

type watcherTestRunner func(context.Context, jj.RunRequest) jj.RunResult

func (fn watcherTestRunner) Run(ctx context.Context, req jj.RunRequest) jj.RunResult {
	return fn(ctx, req)
}

func TestWatchChecksAgainAfterNotificationDuringQuery(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".jj", "repo", "op_heads"), 0o755); err != nil {
		t.Fatal(err)
	}
	started, release := make(chan struct{}), make(chan struct{})
	first := true
	runner := watcherTestRunner(func(ctx context.Context, _ jj.RunRequest) jj.RunResult {
		if first {
			first = false
			close(started)
			select {
			case <-release:
				return jj.RunResult{Stdout: "initial"}
			case <-ctx.Done():
				return jj.RunResult{Err: ctx.Err()}
			}
		}
		return jj.RunResult{Stdout: "latest"}
	})
	p := NewProject(config.ProjectEntry{ID: "test", Path: root}, runner)
	p.lastOpID = "initial"
	var trigger func()
	notified := make(chan string, 1)
	if err := p.StartWatch(func(_ context.Context, _ string, change func()) (func(), error) {
		trigger = change
		return nil, nil
	}, func(_, op string) { notified <- op }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.StopWatch)
	trigger()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("watcher did not query the initial operation")
	}
	trigger()
	close(release)
	select {
	case op := <-notified:
		if op != "latest" {
			t.Fatalf("unexpected operation: %s", op)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("notification during the query was lost")
	}
}

func initTestRepo(t *testing.T, name string) (string, *jj.ExecRunner) {
	t.Helper()
	if _, err := exec.LookPath("jj"); err != nil {
		t.Skip("jj binary not found in PATH")
	}
	base, err := os.MkdirTemp("", "jjgo-ws-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	dir := filepath.Join(base, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	runner := jj.NewExecRunner("jj")
	ctx := context.Background()
	if res := runner.Run(ctx, jj.RunRequest{Dir: dir, UseDirOnly: true, Args: []string{"git", "init"}}); res.Err != nil {
		t.Fatalf("jj git init: %v (%s)", res.Err, res.Stderr)
	}
	for _, kv := range [][2]string{
		{"user.name", "WS Tester"},
		{"user.email", "ws@example.com"},
	} {
		if res := runner.Run(ctx, jj.RunRequest{Dir: dir, Args: []string{"config", "set", "--repo", kv[0], kv[1]}}); res.Err != nil {
			t.Fatalf("config set: %v (%s)", res.Err, res.Stderr)
		}
	}
	return dir, runner
}

func TestMultiProjectManagerAndZeroLoopWatcher_Slow(t *testing.T) {
	if testing.Short() {
		t.Skip("slow integration test (run without -short or via `make test-slow`)")
	}
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("JJ_CONFIG", filepath.Join(t.TempDir(), "jj-config.toml"))

	dirA, runner := initTestRepo(t, "repo-alpha")
	dirB, _ := initTestRepo(t, "repo-beta")

	var cfg config.Config
	entryA := cfg.UpsertProject(dirA, time.Now())
	entryB := cfg.UpsertProject(dirB, time.Now())

	var mu sync.Mutex
	triggers := make(map[string]func())
	var stopped atomic.Int32

	factory := func(_ context.Context, dir string, onChange func()) (func(), error) {
		mu.Lock()
		triggers[dir] = onChange
		mu.Unlock()
		return func() {
			stopped.Add(1)
		}, nil
	}

	mgr := NewManager(factory)
	defer mgr.CloseAll()

	var notifyMu sync.Mutex
	var notifications []string
	notifyCh := make(chan string, 10)
	onOp := func(project *Project, newOpID string) {
		projectID := project.ID
		notifyMu.Lock()
		notifications = append(notifications, projectID+":"+newOpID)
		notifyMu.Unlock()
		notifyCh <- projectID
	}

	projA, addedA := mgr.Open(entryA, runner, onOp)
	projB, addedB := mgr.Open(entryB, runner, onOp)
	if !addedA || !addedB {
		t.Fatalf("expected both projects newly added: %v %v", addedA, addedB)
	}
	if _, addedDup := mgr.Open(entryA, runner, onOp); addedDup {
		t.Fatal("expected duplicate Open to return added=false")
	}
	if mgr.Active().ID != entryA.ID || len(mgr.List()) != 2 {
		t.Fatalf("unexpected active/list state: active=%q len=%d", mgr.Active().ID, len(mgr.List()))
	}

	// Fetch initial atomic snapshot for A.
	ctx := context.Background()
	snapA, err := projA.FetchSnapshot(ctx, "", 50, 50, true)
	if err != nil || snapA.OpID == "" || len(snapA.Operations) == 0 {
		t.Fatalf("FetchSnapshot A: op=%q ops=%d err=%v", snapA.OpID, len(snapA.Operations), err)
	}
	snapB, err := projB.FetchSnapshot(ctx, "", 50, 50, true)
	if err != nil || snapB.OpID == "" {
		t.Fatalf("FetchSnapshot B: op=%q err=%v", snapB.OpID, err)
	}

	opHeadsA, err := jj.ResolveOpHeadsDir(dirA)
	if err != nil {
		t.Fatalf("ResolveOpHeadsDir A: %v", err)
	}
	mu.Lock()
	triggerA := triggers[opHeadsA]
	mu.Unlock()
	if triggerA == nil {
		t.Fatalf("expected watcher registered for %q, got %v", opHeadsA, triggers)
	}

	// 1. Trigger watcher without external op change -> must NOT fire onOpChanged or mutate op_heads.
	triggerA()
	time.Sleep(150 * time.Millisecond)
	notifyMu.Lock()
	countBefore := len(notifications)
	notifyMu.Unlock()
	if countBefore != 0 {
		t.Fatalf("expected 0 notifications when op_id unchanged, got %d", countBefore)
	}

	// 2. Simulate external CLI change in repo A -> trigger watcher -> must fire ONCE.
	if err := projA.Client.Describe(ctx, "@", "feat: external terminal edit"); err != nil {
		t.Fatalf("external Describe: %v", err)
	}
	triggerA()
	select {
	case gotID := <-notifyCh:
		if gotID != projA.ID {
			t.Fatalf("notified project = %q, want %q", gotID, projA.ID)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for external op change notification")
	}

	// 3. Trigger watcher again immediately -> must NOT loop or fire again!
	triggerA()
	time.Sleep(150 * time.Millisecond)
	notifyMu.Lock()
	countAfter := len(notifications)
	notifyMu.Unlock()
	if countAfter != 1 {
		t.Fatalf("expected exactly 1 notification (zero feedback loop), got %d (%v)", countAfter, notifications)
	}

	// Verify FetchSnapshotAtOp loads the external edit cleanly without snapshotting.
	refreshedA, err := projA.FetchSnapshotAtOp(ctx, projA.LastOpID(), "", 50, 50)
	if err != nil || refreshedA.WorkingCopy == nil || refreshedA.WorkingCopy.Summary() != "feat: external terminal edit" {
		t.Fatalf("unexpected refreshed snapshot: wc=%+v err=%v", refreshedA.WorkingCopy, err)
	}

	// Close A -> B becomes active and A's watcher stops.
	nextActive := mgr.Close(entryA.ID)
	if nextActive != entryB.ID || mgr.Active().ID != entryB.ID || stopped.Load() != 1 {
		t.Fatalf("unexpected close state: next=%q stopped=%d", nextActive, stopped.Load())
	}
}
