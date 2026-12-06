//go:build !windows && !unix

package review

import (
	"context"
	"os/exec"
)

func runGitProcess(_ context.Context, cmd *exec.Cmd) error {
	return cmd.Run()
}
