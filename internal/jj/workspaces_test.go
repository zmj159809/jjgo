package jj

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceHelpers(t *testing.T) {
	t.Parallel()
	ws := Workspace{
		Name:              "feature-x",
		TargetChangeID:    "lwwmmzwmkswspmsoylqyvqswxmztnkwt",
		TargetDescription: "\n  feat: workspace helper check \nmore details\n",
	}
	if got := ws.ShortChangeID(); got != "lwwmmzwm" {
		t.Fatalf("ShortChangeID() = %q, want lwwmmzwm", got)
	}
	if got := ws.TargetSummary(); got != "feat: workspace helper check" {
		t.Fatalf("TargetSummary() = %q, want feat: workspace helper check", got)
	}

	short := Workspace{TargetChangeID: "abc", TargetDescription: "   \n\t "}
	if got := short.ShortChangeID(); got != "abc" {
		t.Fatalf("short ShortChangeID() = %q, want abc", got)
	}
	if got := short.TargetSummary(); got != "" {
		t.Fatalf("empty TargetSummary() = %q, want empty", got)
	}
}

func TestWorkspacesListWithRealJJ(t *testing.T) {
	t.Parallel()
	dir, runner, client := initTestJJRepo(t)
	ctx := context.Background()

	if err := os.WriteFile(filepath.Join(dir, "base.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Commit(ctx, "feat: base commit"); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	ws2Dir := filepath.Join(t.TempDir(), "ws2")
	res := runner.Run(ctx, RunRequest{
		Dir:  dir,
		Args: []string{"workspace", "add", ws2Dir, "--name", "ws2"},
	})
	if res.Err != nil {
		t.Fatalf("jj workspace add: %v (%s)", res.Err, res.Stderr)
	}

	opID, err := client.CurrentOpID(ctx, false)
	if err != nil {
		t.Fatalf("CurrentOpID: %v", err)
	}
	workspaces, err := client.Workspaces(ctx, opID)
	if err != nil {
		t.Fatalf("Workspaces: %v", err)
	}
	if len(workspaces) != 2 {
		t.Fatalf("len(Workspaces) = %d, want 2: %+v", len(workspaces), workspaces)
	}
	if workspaces[0].Name != "default" || !workspaces[0].Current {
		t.Fatalf("workspaces[0] = %+v, want current default workspace", workspaces[0])
	}
	if workspaces[1].Name != "ws2" || workspaces[1].Current {
		t.Fatalf("workspaces[1] = %+v, want non-current ws2 workspace", workspaces[1])
	}
	for i, ws := range workspaces {
		if ws.Root == "" || ws.TargetCommitID == "" || ws.TargetChangeID == "" {
			t.Fatalf("workspaces[%d] missing required fields: %+v", i, ws)
		}
	}
}

func TestWorkspaceAddAndRemoveWithRealJJ_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir, _, client := initTestJJRepo(t)
	ctx := context.Background()

	if err := os.WriteFile(filepath.Join(dir, "base.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Commit(ctx, "feat: base commit"); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	opID, err := client.CurrentOpID(ctx, false)
	if err != nil {
		t.Fatalf("CurrentOpID: %v", err)
	}
	parentRevs, err := client.Log(ctx, opID, "@-", 1)
	if err != nil || len(parentRevs) == 0 {
		t.Fatalf("Log @-: %v", err)
	}
	if err := client.BookmarkCreate(ctx, "feat/ws", parentRevs[0].CommitID); err != nil {
		t.Fatalf("BookmarkCreate: %v", err)
	}

	wsDir := filepath.Join(t.TempDir(), "ws-new")
	if err := client.WorkspaceAdd(ctx, wsDir, "ws-new", "feat/ws"); err != nil {
		t.Fatalf("WorkspaceAdd: %v", err)
	}

	opID, _ = client.CurrentOpID(ctx, false)
	workspaces, err := client.Workspaces(ctx, opID)
	if err != nil {
		t.Fatalf("Workspaces after add: %v", err)
	}
	if len(workspaces) != 2 || workspaces[1].Name != "ws-new" {
		t.Fatalf("expected ws-new in workspaces, got %+v", workspaces)
	}

	if _, err := client.WorkspaceRemove(ctx, "default", dir); err == nil {
		t.Fatal("expected removing default workspace to be rejected")
	}

	res, err := client.WorkspaceRemove(ctx, "ws-new", wsDir)
	if err != nil {
		t.Fatalf("WorkspaceRemove: %v", err)
	}
	if res.UsedForget {
		t.Fatalf("expected jj workspace remove to succeed without forget fallback on jj 0.47+")
	}
	if _, statErr := os.Stat(wsDir); !os.IsNotExist(statErr) {
		t.Fatalf("expected workspace directory removed from disk, statErr=%v", statErr)
	}
	opID, _ = client.CurrentOpID(ctx, false)
	workspacesAfter, err := client.Workspaces(ctx, opID)
	if err != nil {
		t.Fatalf("Workspaces after remove: %v", err)
	}
	if len(workspacesAfter) != 1 || workspacesAfter[0].Name != "default" {
		t.Fatalf("expected only default workspace after remove, got %+v", workspacesAfter)
	}
}

type legacyRemoveRunner struct {
	base Runner
}

func (r *legacyRemoveRunner) Run(ctx context.Context, req RunRequest) RunResult {
	if len(req.Args) >= 2 && req.Args[0] == "workspace" && req.Args[1] == "remove" {
		return RunResult{
			ExitCode: 2,
			Stderr:   "error: unrecognized subcommand 'remove'\n",
			Err:      errors.New("exit status 2"),
		}
	}
	return r.base.Run(ctx, req)
}

func TestWorkspaceRemoveFallsBackToForgetOnOldJJ(t *testing.T) {
	t.Parallel()
	dir, runner, client := initTestJJRepo(t)
	ctx := context.Background()

	if err := os.WriteFile(filepath.Join(dir, "base.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Commit(ctx, "feat: base commit"); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	wsDir := filepath.Join(t.TempDir(), "ws-legacy")
	if err := client.WorkspaceAdd(ctx, wsDir, "ws-legacy", "@-"); err != nil {
		t.Fatalf("WorkspaceAdd: %v", err)
	}

	legacyClient := NewClient(dir, &legacyRemoveRunner{base: runner})
	res, err := legacyClient.WorkspaceRemove(ctx, "ws-legacy", wsDir)
	if err != nil {
		t.Fatalf("WorkspaceRemove fallback: %v", err)
	}
	if !res.UsedForget || res.Root != wsDir {
		t.Fatalf("unexpected fallback result: %+v", res)
	}

	if _, statErr := os.Stat(wsDir); statErr != nil {
		t.Fatalf("expected workspace directory preserved on disk after forget fallback, statErr=%v", statErr)
	}
	opID, _ := client.CurrentOpID(ctx, false)
	workspacesAfter, err := client.Workspaces(ctx, opID)
	if err != nil {
		t.Fatalf("Workspaces after forget: %v", err)
	}
	if len(workspacesAfter) != 1 || workspacesAfter[0].Name != "default" {
		t.Fatalf("expected only default workspace after forget, got %+v", workspacesAfter)
	}
}
