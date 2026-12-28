//go:build !windows

package oslaunch

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// LaunchWorkspacePath 在非 Windows 平台打开目录、在文件管理器中定位文件，或启动系统编辑器编辑文件。
func LaunchWorkspacePath(absolute string, directory, edit bool) error {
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
		// 在 Unix 上使用配置的编辑器或系统默认编辑器替代项。
		// 不要将环境变量或仓库路径当作 shell 代码解释。
		editor := os.Getenv("VISUAL")
		if editor == "" {
			editor = os.Getenv("EDITOR")
		}
		if editor == "" {
			editor = "editor"
		}
		args, err := splitCommandArgs(editor)
		if err != nil {
			return err
		}
		program, err := exec.LookPath(args[0])
		if err != nil {
			return err
		}
		args[0] = program
		args = append(args, absolute)
		if terminalEditor(program, args[1:len(args)-1]) {
			launcher, prefix := workspaceTerminal()
			if launcher == "" {
				return errors.New("configured editor needs a terminal, but no supported terminal launcher was found")
			}
			args = append(append([]string{launcher}, prefix...), args...)
		}
		cmd := exec.Command(args[0], args[1:]...)
		if err := cmd.Start(); err != nil {
			return err
		}
		go func() { _ = cmd.Wait() }()
		return nil
	}
	if !directory {
		absolute = filepath.Dir(absolute)
	}
	return exec.Command("xdg-open", absolute).Run()
}

func terminalEditor(program string, args []string) bool {
	resolved, err := filepath.EvalSymlinks(program)
	if err != nil {
		resolved = program
	}
	name := filepath.Base(resolved)
	switch name {
	case "editor", "vi", "vim", "vim.basic", "vim.tiny", "nvim", "nano", "pico", "micro", "helix", "hx", "joe", "kak", "ed":
		return true
	}
	return strings.HasSuffix(name, "-nox") || slices.Contains(args, "-nw") || slices.Contains(args, "--no-window-system")
}

func workspaceTerminal() (string, []string) {
	for _, terminal := range []struct{ program, arg string }{
		{"x-terminal-emulator", "-e"}, {"gnome-terminal", "--"}, {"konsole", "-e"}, {"xterm", "-e"},
	} {
		if executable, err := exec.LookPath(terminal.program); err == nil {
			return executable, []string{terminal.arg}
		}
	}
	return "", nil
}
