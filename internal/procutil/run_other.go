//go:build !windows && !unix

package procutil

import (
	"context"
	"os/exec"
)

// RunWithJob 在其他平台上直接运行子进程。
func RunWithJob(_ context.Context, cmd *exec.Cmd, _ bool) error {
	return cmd.Run()
}
