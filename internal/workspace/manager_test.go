package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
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

	// 为项目 A 获取初始原子快照。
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

	// 1. 外部操作未变化时触发监听器 -> 不得触发 onOpChanged 或修改 op_heads。
	triggerA()
	time.Sleep(150 * time.Millisecond)
	notifyMu.Lock()
	countBefore := len(notifications)
	notifyMu.Unlock()
	if countBefore != 0 {
		t.Fatalf("expected 0 notifications when op_id unchanged, got %d", countBefore)
	}

	// 2. 模拟仓库 A 中的外部 CLI 变更 -> 触发监听器 -> 必须恰好触发一次。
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

	// 3. 立即再次触发监听器 -> 不得形成反馈循环或重复触发。
	triggerA()
	time.Sleep(150 * time.Millisecond)
	notifyMu.Lock()
	countAfter := len(notifications)
	notifyMu.Unlock()
	if countAfter != 1 {
		t.Fatalf("expected exactly 1 notification (zero feedback loop), got %d (%v)", countAfter, notifications)
	}

	// 验证 FetchSnapshotAtOp 在不触发快照的情况下干净加载外部编辑。
	refreshedA, err := projA.FetchSnapshotAtOp(ctx, projA.LastOpID(), "", 50, 50)
	if err != nil || refreshedA.WorkingCopy == nil || refreshedA.WorkingCopy.Summary() != "feat: external terminal edit" {
		t.Fatalf("unexpected refreshed snapshot: wc=%+v err=%v", refreshedA.WorkingCopy, err)
	}

	// 关闭 A -> B 成为活动项目，且 A 的监听器停止。
	nextActive := mgr.Close(entryA.ID)
	if nextActive != entryB.ID || mgr.Active().ID != entryB.ID || stopped.Load() != 1 {
		t.Fatalf("unexpected close state: next=%q stopped=%d", nextActive, stopped.Load())
	}
}

func TestFetchSnapshotAtOpOpsHasMore(t *testing.T) {
	allOps := make([]jj.Operation, 5)
	for i := range allOps {
		allOps[i] = jj.Operation{
			ID:          fmt.Sprintf("op-%012d", 5-i),
			IDShort:     fmt.Sprintf("op-%09d", 5-i),
			Description: fmt.Sprintf("op %d", 5-i),
			User:        "tester",
			Time:        fmt.Sprintf("2026-12-08 00:0%d:00 +0800", 5-i),
			Current:     i == 0,
			Root:        i == len(allOps)-1,
		}
	}

	makeRunner := func(failOpLog bool) watcherTestRunner {
		return watcherTestRunner(func(_ context.Context, req jj.RunRequest) jj.RunResult {
			if len(req.Args) >= 2 && req.Args[0] == "op" && req.Args[1] == "log" {
				if failOpLog {
					return jj.RunResult{Err: errors.New("op log failed")}
				}
				limit := len(allOps)
				for i := 0; i+1 < len(req.Args); i++ {
					if req.Args[i] == "-n" {
						if n, err := strconv.Atoi(req.Args[i+1]); err == nil && n < limit {
							limit = n
						}
					}
				}
				var sb strings.Builder
				for _, op := range allOps[:limit] {
					b, _ := json.Marshal(op)
					sb.Write(b)
					sb.WriteByte('\n')
				}
				return jj.RunResult{Stdout: sb.String()}
			}
			return jj.RunResult{}
		})
	}

	ctx := context.Background()
	p := NewProject(config.ProjectEntry{ID: "ops-probe", Path: t.TempDir()}, makeRunner(false))

	snapTrunc, err := p.FetchSnapshotAtOp(ctx, "op-head", "", 50, 3)
	if err != nil {
		t.Fatalf("FetchSnapshotAtOp(limit=3): %v", err)
	}
	if !snapTrunc.OpsHasMore || len(snapTrunc.Operations) != 3 {
		t.Fatalf("limit=3: OpsHasMore=%v len=%d, want true and 3", snapTrunc.OpsHasMore, len(snapTrunc.Operations))
	}

	snapExact, err := p.FetchSnapshotAtOp(ctx, "op-head", "", 50, 5)
	if err != nil {
		t.Fatalf("FetchSnapshotAtOp(limit=5): %v", err)
	}
	if snapExact.OpsHasMore || len(snapExact.Operations) != 5 {
		t.Fatalf("limit=5: OpsHasMore=%v len=%d, want false and 5", snapExact.OpsHasMore, len(snapExact.Operations))
	}

	snapOver, err := p.FetchSnapshotAtOp(ctx, "op-head", "", 50, 10)
	if err != nil {
		t.Fatalf("FetchSnapshotAtOp(limit=10): %v", err)
	}
	if snapOver.OpsHasMore || len(snapOver.Operations) != 5 {
		t.Fatalf("limit=10: OpsHasMore=%v len=%d, want false and 5", snapOver.OpsHasMore, len(snapOver.Operations))
	}

	pErr := NewProject(config.ProjectEntry{ID: "ops-err", Path: t.TempDir()}, makeRunner(true))
	snapErr, err := pErr.FetchSnapshotAtOp(ctx, "op-head", "", 50, 3)
	if err != nil {
		t.Fatalf("FetchSnapshotAtOp(opsErr): %v", err)
	}
	if snapErr.OpsHasMore || len(snapErr.Operations) != 0 {
		t.Fatalf("opsErr: OpsHasMore=%v len=%d, want false and 0", snapErr.OpsHasMore, len(snapErr.Operations))
	}
}

func TestProjectSyncWorkingCopyUpdatesLastOpID(t *testing.T) {
	t.Parallel()
	const nextOp = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	runner := watcherTestRunner(func(_ context.Context, req jj.RunRequest) jj.RunResult {
		if len(req.Args) >= 2 && req.Args[0] == "op" && req.Args[1] == "log" {
			return jj.RunResult{Stdout: nextOp + "\n"}
		}
		if len(req.Args) >= 1 && req.Args[0] == "log" {
			rev := jj.Revision{
				ChangeID:           "qpvuntsmwlqt",
				CommitID:           "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
				CurrentWorkingCopy: true,
				Description:        "wip",
			}
			b, _ := json.Marshal(rev)
			return jj.RunResult{Stdout: string(b) + "\n"}
		}
		if len(req.Args) >= 1 && req.Args[0] == "diff" {
			return jj.RunResult{Stdout: "M sample.go\n"}
		}
		return jj.RunResult{}
	})

	ctx := context.Background()
	p := NewProject(config.ProjectEntry{ID: "sync-wc", Path: t.TempDir()}, runner)
	res, err := p.SyncWorkingCopy(ctx)
	if err != nil {
		t.Fatalf("SyncWorkingCopy: %v", err)
	}
	if res.OpID != nextOp || res.WorkingCopy == nil || len(res.WCFiles) != 1 || res.WCFiles[0].Path != "sample.go" {
		t.Fatalf("unexpected SyncWorkingCopy result: %+v", res)
	}
	if p.LastOpID() != nextOp {
		t.Fatalf("LastOpID = %q, want %q", p.LastOpID(), nextOp)
	}
	// 随后监听器检查同一 op_id 不得再误判为外部变更。
	gotOp, changed, err := p.CheckExternalOpChange(ctx)
	if err != nil || changed || gotOp != nextOp {
		t.Fatalf("CheckExternalOpChange = (%q, %v, %v), want (%q, false, nil)", gotOp, changed, err, nextOp)
	}

	// SyncWorkingCopyHead(snapshot=false, includeFiles=true, opsLimit=2) 应使用 --ignore-working-copy 并返回最新操作。
	var sawIgnoreWC, sawOpList bool
	headRunner := watcherTestRunner(func(_ context.Context, req jj.RunRequest) jj.RunResult {
		if len(req.Args) >= 2 && req.Args[0] == "op" && req.Args[1] == "log" {
			hasAtOp := false
			for _, a := range req.Args {
				if a == "--ignore-working-copy" {
					sawIgnoreWC = true
				}
				if strings.HasPrefix(a, "--at-op=") {
					hasAtOp = true
				}
			}
			if !hasAtOp {
				return jj.RunResult{Stdout: nextOp + "\n"}
			}
			sawOpList = true
			var sb strings.Builder
			for i := 0; i < 3; i++ {
				b, _ := json.Marshal(jj.Operation{ID: fmt.Sprintf("op-%d", i), Description: fmt.Sprintf("restore %d", i)})
				sb.Write(b)
				sb.WriteByte('\n')
			}
			return jj.RunResult{Stdout: sb.String()}
		}
		if len(req.Args) >= 1 && req.Args[0] == "log" {
			b, _ := json.Marshal(jj.Revision{ChangeID: "qpvuntsmwlqt", CommitID: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", CurrentWorkingCopy: true})
			return jj.RunResult{Stdout: string(b) + "\n"}
		}
		if len(req.Args) >= 1 && req.Args[0] == "diff" {
			return jj.RunResult{Stdout: "M sample.go\n"}
		}
		return jj.RunResult{}
	})
	p2 := NewProject(config.ProjectEntry{ID: "sync-head", Path: t.TempDir()}, headRunner)
	res2, err := p2.SyncWorkingCopyHead(ctx, false, true, 2)
	if err != nil {
		t.Fatalf("SyncWorkingCopyHead: %v", err)
	}
	if !sawIgnoreWC || !sawOpList || !res2.OpsHasMore || len(res2.Operations) != 2 || res2.Operations[0].Description != "restore 0" {
		t.Fatalf("unexpected SyncWorkingCopyHead: ignoreWC=%v opList=%v res=%+v", sawIgnoreWC, sawOpList, res2)
	}
}

func TestFetchSnapshotAtOpOpsHasMore_Slow(t *testing.T) {
	if testing.Short() {
		t.Skip("slow integration test (run without -short or via `make test-slow`)")
	}
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("JJ_CONFIG", filepath.Join(t.TempDir(), "jj-config.toml"))

	dir, runner := initTestRepo(t, "repo-ops-limit")
	p := NewProject(config.ProjectEntry{ID: "ops-real", Path: dir}, runner)
	ctx := context.Background()
	for i := 1; i <= 4; i++ {
		if err := p.Client.Describe(ctx, "@", fmt.Sprintf("step %d", i)); err != nil {
			t.Fatalf("Describe step %d: %v", i, err)
		}
	}

	opID, err := p.Client.CurrentOpID(ctx, false)
	if err != nil {
		t.Fatalf("CurrentOpID: %v", err)
	}
	allOps, err := p.Client.OpLog(ctx, opID, 0)
	if err != nil {
		t.Fatalf("OpLog(0): %v", err)
	}
	if len(allOps) < 5 {
		t.Fatalf("expected at least 5 operations, got %d", len(allOps))
	}

	snapTrunc, err := p.FetchSnapshotAtOp(ctx, opID, "", 50, 3)
	if err != nil {
		t.Fatalf("FetchSnapshotAtOp(limit=3): %v", err)
	}
	if !snapTrunc.OpsHasMore || len(snapTrunc.Operations) != 3 {
		t.Fatalf("real limit=3: OpsHasMore=%v len=%d, want true and 3", snapTrunc.OpsHasMore, len(snapTrunc.Operations))
	}

	snapExact, err := p.FetchSnapshotAtOp(ctx, opID, "", 50, len(allOps))
	if err != nil {
		t.Fatalf("FetchSnapshotAtOp(limit=%d): %v", len(allOps), err)
	}
	if snapExact.OpsHasMore || len(snapExact.Operations) != len(allOps) || !snapExact.Operations[len(snapExact.Operations)-1].Root {
		t.Fatalf("real exact limit=%d: OpsHasMore=%v len=%d lastRoot=%v", len(allOps), snapExact.OpsHasMore, len(snapExact.Operations), len(snapExact.Operations) > 0 && snapExact.Operations[len(snapExact.Operations)-1].Root)
	}
}
