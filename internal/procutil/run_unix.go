//go:build unix

package procutil

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// RunWithJob 在 Unix 上将子进程放入独立进程组，取消时向整个进程组发送 SIGKILL。
func RunWithJob(_ context.Context, cmd *exec.Cmd, _ bool) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	return cmd.Run()
}
