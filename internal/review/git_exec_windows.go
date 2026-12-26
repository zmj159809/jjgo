//go:build windows

package review

import (
	"context"
	"os/exec"

	"jjgo/internal/procutil"
)

// runGitProcess 通过 procutil 在 Windows Job Object 内运行 git 子进程，防止孙进程逃逸。
func runGitProcess(ctx context.Context, cmd *exec.Cmd) error {
	return procutil.RunWithJob(ctx, cmd, true)
}
