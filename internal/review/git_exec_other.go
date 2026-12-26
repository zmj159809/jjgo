//go:build !windows && !unix

package review

import (
	"context"
	"os/exec"
)

// runGitProcess 在其他平台上直接运行 git 子进程。
func runGitProcess(_ context.Context, cmd *exec.Cmd) error {
	return cmd.Run()
}
