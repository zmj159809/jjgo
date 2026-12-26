//go:build unix

package review

import (
	"context"
	"os/exec"
	"syscall"
)

// runGitProcess 在 Unix 上将 git 放入独立进程组，取消时向整个进程组发送 SIGKILL。
func runGitProcess(_ context.Context, cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	return cmd.Run()
}
