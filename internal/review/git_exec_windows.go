//go:build windows

package review

import (
	"os/exec"
	"syscall"
)

func configureHideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
