package procutil

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// EnsureDesktopPath 在启动后台任务前补齐桌面会话缺少的 CLI 目录。
// 保留原 PATH 优先级，并让 jj 启动的 git 也能使用相同的搜索路径。
func EnsureDesktopPath() {
	home, _ := os.UserHomeDir()
	cargo := os.Getenv("CARGO_HOME")
	if !filepath.IsAbs(cargo) {
		cargo = filepath.Join(home, ".cargo")
	}
	dirs := []string{filepath.Join(cargo, "bin")}
	switch runtime.GOOS {
	case "windows":
		local := os.Getenv("LOCALAPPDATA")
		programs := os.Getenv("ProgramFiles")
		dirs = append(dirs,
			filepath.Join(local, "Microsoft", "WinGet", "Links"),
			filepath.Join(local, "Programs", "Git", "cmd"),
			filepath.Join(programs, "Git", "cmd"),
			filepath.Join(programs, "GitHub CLI"),
		)
	case "linux", "darwin":
		dirs = append(dirs, filepath.Join(home, ".local", "bin"))
		if runtime.GOOS == "darwin" {
			dirs = append(dirs, "/opt/homebrew/bin")
		} else {
			dirs = append(dirs, "/home/linuxbrew/.linuxbrew/bin")
		}
		dirs = append(dirs, "/usr/local/bin", "/usr/bin", "/bin")
	default:
		return
	}

	path := os.Getenv("PATH")
	seen := make(map[string]bool)
	for _, dir := range filepath.SplitList(path) {
		seen[filepath.Clean(dir)] = true
	}
	for _, dir := range dirs {
		if !filepath.IsAbs(dir) || seen[dir] || strings.ContainsRune(dir, os.PathListSeparator) {
			continue
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			continue
		}
		if path != "" {
			path += string(os.PathListSeparator)
		}
		path += dir
		seen[dir] = true
	}
	if path != os.Getenv("PATH") {
		_ = os.Setenv("PATH", path)
	}
}
