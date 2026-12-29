package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func isMyGoUserInstall(dir string) bool {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return false
	}
	local := filepath.Join(home, ".local")
	if real, err := filepath.EvalSymlinks(local); err == nil {
		local = real
	}
	return dir == filepath.Join(local, appStorageDirName+".app")
}

// MyGo 重装时会替换整个 .app。只复制旧版持久数据，让便携源文件保持原样。
func migrateUserInstall(paths PortablePaths) error {
	root, err := os.OpenRoot(paths.legacyAppDir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := copyLegacyJSON(root, "data/config.json", paths.ConfigPath); err != nil {
		return err
	}
	entries, err := fs.ReadDir(root.FS(), "data/reviews")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		dst := filepath.Join(paths.ReviewsDir, entry.Name())
		// 已导入 Git 的旧评审会被归档为 .migrated，避免重新导入。
		if _, err := os.Lstat(dst + ".migrated"); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := copyLegacyJSON(root, "data/reviews/"+entry.Name(), dst); err != nil {
			return err
		}
	}
	return nil
}

func copyLegacyJSON(root *os.Root, src, dst string) error {
	if _, err := os.Lstat(dst); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	info, err := root.Lstat(src)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return nil
	}
	data, err := root.ReadFile(src)
	if err != nil {
		return err
	}
	return writeAtomic(dst, data, false)
}
