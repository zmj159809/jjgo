//go:build !windows

package jj

import "os/exec"

func configureHideWindow(_ *exec.Cmd) {}
