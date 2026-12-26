//go:build windows

package github

import (
	"context"
	"os/exec"

	"jjgo/internal/procutil"
)

// runCloneProcess 通过 procutil 在 Windows Job Object 内运行克隆进程，确保取消时连同传输子进程一并终止。
func runCloneProcess(ctx context.Context, cmd *exec.Cmd) error {
	return procutil.RunWithJob(ctx, cmd, true)
}
