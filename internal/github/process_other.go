//go:build !windows && !unix

package github

import (
	"context"
	"os/exec"
)

func runCloneProcess(_ context.Context, cmd *exec.Cmd) error { return cmd.Run() }
