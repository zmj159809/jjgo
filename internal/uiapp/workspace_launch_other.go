//go:build !windows

package uiapp

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func launchWorkspacePath(absolute string, directory, edit bool) error {
	if edit && directory {
		return errors.New("cannot edit a directory")
	}
	if runtime.GOOS == "darwin" {
		if edit {
			return exec.Command("/usr/bin/open", "-t", absolute).Run()
		}
		if !directory {
			return exec.Command("/usr/bin/open", "-R", absolute).Run()
		}
		return exec.Command("/usr/bin/open", absolute).Run()
	}
	if edit {
		// On Unix use the configured editor or the system editor alternative.
		// Do not interpret an environment variable or repository path as shell code.
		editor := os.Getenv("VISUAL")
		if editor == "" {
			editor = os.Getenv("EDITOR")
		}
		if editor == "" {
			editor = "editor"
		}
		cmd := exec.Command(editor, absolute)
		if err := cmd.Start(); err != nil {
			return err
		}
		return cmd.Process.Release()
	}
	if !directory {
		absolute = filepath.Dir(absolute)
	}
	return exec.Command("xdg-open", absolute).Run()
}
