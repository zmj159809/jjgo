//go:build !windows

package review

import "os/exec"

func configureHideWindow(_ *exec.Cmd) {}
