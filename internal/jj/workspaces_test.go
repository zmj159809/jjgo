package jj

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceHelpers(t *testing.T) {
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
