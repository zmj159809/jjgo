//go:build windows

package jj

import (
	"context"
	"os/exec"

	"jjgo/internal/procutil"
)

// startAndWaitProcess 通过 procutil 在 Windows Job Object 内启动并等待子进程。
func startAndWaitProcess(ctx context.Context, cmd *exec.Cmd) error {
	cmd.WaitDelay = cmdWaitDelay
	return procutil.RunWithJob(ctx, cmd, true)
}
