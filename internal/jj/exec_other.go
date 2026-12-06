//go:build !windows

package jj

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"syscall"
)

func startAndWaitProcess(_ context.Context, cmd *exec.Cmd) error {
	cmd.WaitDelay = cmdWaitDelay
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
