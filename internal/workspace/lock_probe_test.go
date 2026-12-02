package workspace

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"jjgo/internal/config"
	"jjgo/internal/jj"
)

type lockTestRunner func(jj.RunRequest) jj.RunResult

func (f lockTestRunner) Run(_ context.Context, req jj.RunRequest) jj.RunResult { return f(req) }

func TestSnapshotGitLockFallback(t *testing.T) {
	const lockErr = "Error: Failed to take lock for Git import/export\nCaused by: Access is denied. (os error 5)"
	for _, tc := range []struct {
		name, snapshotErr string
		readFails         bool
	}{
		{"recover", lockErr, false},
		{"preserve both errors", lockErr, true},
		{"unrelated failure", "invalid configuration", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			readAttempted := false
			p := NewProject(config.ProjectEntry{Path: t.TempDir()}, lockTestRunner(func(req jj.RunRequest) jj.RunResult {
				if len(req.Args) >= 2 && req.Args[0] == "op" && req.Args[1] == "log" && !slices.Contains(req.Args, "--at-op=saved-operation") {
					if !slices.Contains(req.Args, "--ignore-working-copy") {
						return jj.RunResult{Err: errors.New("exit 1"), Stderr: tc.snapshotErr}
					}
					readAttempted = true
					if tc.readFails {
						return jj.RunResult{Err: errors.New("read failed")}
					}
					return jj.RunResult{Stdout: "saved-operation\n"}
				}
				if !slices.Contains(req.Args, "--at-op=saved-operation") {
					t.Errorf("snapshot read is not pinned: %v", req.Args)
				}
				return jj.RunResult{}
			}))
			snap, err := p.FetchSnapshot(context.Background(), "", 10, 10, true)
			switch tc.name {
			case "recover":
				if err != nil || snap.OpID != "saved-operation" || snap.SyncWarning == nil || !strings.Contains(snap.SyncWarning.Error(), lockErr) {
					t.Fatalf("snapshot=%+v error=%v", snap, err)
				}
			case "preserve both errors":
				if err == nil || !strings.Contains(err.Error(), lockErr) || !strings.Contains(err.Error(), "read failed") {
					t.Fatalf("unexpected error: %v", err)
				}
			default:
				if err == nil || readAttempted {
					t.Fatalf("unexpected retry=%v error=%v", readAttempted, err)
				}
			}
		})
	}
}
