package oslaunch

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"unicode"
)

var unixTerminalCandidates = []string{
	"xdg-terminal-exec",
	"x-terminal-emulator",
	"ghostty",
	"kitty",
	"alacritty",
	"foot",
	"wezterm",
	"gnome-terminal",
	"konsole",
	"xfce4-terminal",
	"lxterminal",
	"mate-terminal",
	"tilix",
	"terminator",
	"urxvt",
	"xterm",
}

// LaunchTerminalInDir 在指定仓库目录中启动配置的或系统默认的终端模拟器。
func LaunchTerminalInDir(repoDir, configuredCmd string) error {
	repoDir = strings.TrimSpace(repoDir)
	if repoDir == "" {
		return errors.New("repository directory is empty")
	}
	info, err := os.Stat(repoDir)
	if err != nil {
		return fmt.Errorf("repository directory %q: %w", repoDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("repository path %q is not a directory", repoDir)
	}

	if strings.TrimSpace(configuredCmd) != "" {
		exe, args, err := buildConfiguredTerminalArgs(repoDir, configuredCmd)
		if err != nil {
			return err
		}
		cmd := exec.Command(exe, args...)
		cmd.Dir = repoDir
		return startAndReapCommand(cmd)
	}

	switch runtime.GOOS {
	case "darwin":
		cmd := exec.Command("/usr/bin/open", "-a", "Terminal", repoDir)
		return startAndReapCommand(cmd)
	case "windows":
		var cmd *exec.Cmd
		if wtPath, err := exec.LookPath("wt.exe"); err == nil {
			cmd = exec.Command(wtPath, "-d", repoDir)
		} else {
			cmd = exec.Command("cmd.exe", "/c", "start", "", "/D", repoDir, "cmd.exe")
		}
		cmd.Dir = repoDir
		return startAndReapCommand(cmd)
	default:
		if termEnv := strings.TrimSpace(os.Getenv("TERMINAL")); termEnv != "" {
			if exe, args, err := buildConfiguredTerminalArgs(repoDir, termEnv); err == nil {
				cmd := exec.Command(exe, args...)
				cmd.Dir = repoDir
				return startAndReapCommand(cmd)
			}
		}
		for _, candidate := range unixTerminalCandidates {
			exe, err := exec.LookPath(candidate)
			if err != nil {
				continue
			}
			var cmd *exec.Cmd
			if candidate == "wezterm" {
				cmd = exec.Command(exe, "start", "--cwd", repoDir)
			} else {
				cmd = exec.Command(exe)
			}
			cmd.Dir = repoDir
			return startAndReapCommand(cmd)
		}
		return errors.New("no supported terminal emulator found; configure a terminal command in Settings")
	}
}

// buildConfiguredTerminalArgs 解析用户配置的终端命令并替换 {dir} 占位符。
func buildConfiguredTerminalArgs(repoDir, configuredCmd string) (string, []string, error) {
	args, err := splitCommandArgs(configuredCmd)
	if err != nil {
		return "", nil, err
	}
	exe, err := resolveCommandExecutable(args[0])
	if err != nil {
		return "", nil, err
	}
	outArgs := make([]string, len(args)-1)
	for i, arg := range args[1:] {
		outArgs[i] = strings.ReplaceAll(arg, "{dir}", repoDir)
	}
	return exe, outArgs, nil
}

// splitCommandArgs 将命令行字符串按引号与转义切分为参数切片，兼容 Windows 路径反斜杠。
func splitCommandArgs(command string) ([]string, error) {
	var args []string
	var arg strings.Builder
	var quote rune
	started, escaped := false, false
	runes := []rune(command)
	for i, ch := range runes {
		switch {
		case escaped:
			arg.WriteRune(ch)
			escaped = false
		case ch == '\\' && quote != '\'':
			// 仅在末尾悬空或后续为空白、引号、反斜杠时视为 POSIX 转义符，
			// 以兼容 C:\Program Files\WezTerm\wezterm.exe 等常见 Windows 路径。
			if i+1 >= len(runes) {
				escaped, started = true, true
				continue
			}
			next := runes[i+1]
			if unicode.IsSpace(next) || next == '"' || next == '\'' || next == '\\' {
				escaped, started = true, true
			} else {
				arg.WriteRune(ch)
				started = true
			}
		case quote != 0:
			if quote == ch {
				quote = 0
			} else {
				arg.WriteRune(ch)
			}
		case ch == '\'' || ch == '"':
			quote, started = ch, true
		case unicode.IsSpace(ch):
			if started {
				args = append(args, arg.String())
				arg.Reset()
				started = false
			}
		default:
			arg.WriteRune(ch)
			started = true
		}
	}
	if quote != 0 || escaped {
		return nil, errors.New("unfinished quote or escape in the configured command")
	}
	if started {
		args = append(args, arg.String())
	}
	if len(args) == 0 || args[0] == "" {
		return nil, errors.New("configured command is empty")
	}
	return args, nil
}

func resolveCommandExecutable(program string) (string, error) {
	if strings.ContainsRune(program, os.PathSeparator) || strings.ContainsRune(program, '/') {
		return program, nil
	}
	return exec.LookPath(program)
}

func startAndReapCommand(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
