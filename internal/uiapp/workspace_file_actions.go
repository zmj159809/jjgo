package uiapp

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
)

type workspaceFileActions struct {
	open                          bool
	folder                        bool
	parent, name, copied, problem string
	busy                          bool
	openSig                       *ui.Signal[bool]
	nameSig                       *ui.Signal[string]
	revSig                        *ui.Signal[uint64]
}

func addWorkspaceIgnoreRule(root, item string, directory bool) (string, error) {
	if item == "." || !fs.ValidPath(item) || strings.ContainsAny(item, "\r\n") {
		return "", errors.New("cannot ignore the workspace root")
	}
	rule := "/" + strings.NewReplacer("[", `\[`, "]", `\]`, "*", `\*`, "?", `\?`).Replace(item)
	if directory {
		rule += "/"
	}
	const name = ".gitignore"
	original, note, err := readWorkspaceTextFile(root, name)
	if errors.Is(err, fs.ErrNotExist) {
		workspace, err := os.OpenRoot(root)
		if err != nil {
			return "", err
		}
		defer workspace.Close()
		file, err := workspace.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
		if err != nil {
			return "", err
		}
		text := rule + "\n"
		_, err = file.WriteString(text)
		return text, errors.Join(err, file.Close())
	}
	if err != nil {
		return "", err
	}
	if note != "" {
		return "", fmt.Errorf(".gitignore: %s", note)
	}
	newline := "\n"
	if strings.Contains(original, "\r\n") {
		newline = "\r\n"
	}
	text := original
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += newline
	}
	if strings.HasSuffix("\n"+text, "\n"+rule+newline) {
		return original, nil
	}
	text += rule + newline
	return text, writeWorkspaceTextFile(root, name, text, original)
}

// 由 UI 提供的名称必须是单个路径分量，绝不能是绝对路径、路径穿越、
// Windows 备用数据流、设备名或 Windows 下会混淆的拼写别名。
func workspaceEntryName(name string) error {
	if name == "" || name == "." || name == ".." || isRepoMetadata(name) ||
		strings.ContainsAny(name, `/\:*?"<>|`) || strings.TrimSpace(name) != name || strings.HasSuffix(name, ".") ||
		strings.ContainsFunc(name, func(r rune) bool { return r < 32 }) {
		return fmt.Errorf("invalid workspace name: %q", name)
	}
	stem, _, _ := strings.Cut(strings.ToUpper(name), ".")
	switch strings.TrimRight(stem, " ") {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9", "COM¹", "COM²", "COM³", "LPT¹", "LPT²", "LPT³":
		return fmt.Errorf("reserved device name: %q", name)
	}
	return nil
}

// 工作区路径使用斜杠分隔的 fs 路径。拒绝链接及其他非常规节点；
// 若路径在校验后被替换，os.Root 也会拒绝穿越出工作区之外。
func checkedWorkspaceEntry(root *os.Root, rel string) (string, fs.FileInfo, error) {
	if !fs.ValidPath(rel) {
		return "", nil, fmt.Errorf("invalid workspace path: %q", rel)
	}
	if rel == "." {
		info, err := root.Stat(".")
		return ".", info, err
	}
	prefix := ""
	var info fs.FileInfo
	for _, part := range strings.Split(rel, "/") {
		if err := workspaceEntryName(part); err != nil {
			return "", nil, err
		}
		prefix = filepath.Join(prefix, part)
		var err error
		info, err = root.Lstat(prefix)
		if err != nil {
			return "", nil, err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return "", nil, fmt.Errorf("not a regular file or directory: %q", rel)
		}
	}
	return prefix, info, nil
}

func openWorkspaceActionDir(root *os.Root, rel string) (*os.Root, error) {
	native, info, err := checkedWorkspaceEntry(root, rel)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("not a directory: %q", rel)
	}
	dir, err := root.OpenRoot(native)
	if err != nil {
		return nil, err
	}
	actual, err := dir.Stat(".")
	if err != nil || !os.SameFile(info, actual) {
		dir.Close()
		return nil, errors.New("directory changed while opening")
	}
	return dir, nil
}

func createWorkspaceEntry(root, parent, name string, folder bool) error {
	if err := workspaceEntryName(name); err != nil {
		return err
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer r.Close()
	dir, err := openWorkspaceActionDir(r, parent)
	if err != nil {
		return err
	}
	defer dir.Close()
	if folder {
		return dir.Mkdir(name, 0o755)
	}
	f, err := dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return err
	}
	return f.Close()
}

func copyWorkspaceEntry(root, source, parent string) error {
	if source == "." {
		return errors.New("cannot copy the workspace root")
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer r.Close()
	native, info, err := checkedWorkspaceEntry(r, source)
	if err != nil {
		return err
	}
	dstDir, err := openWorkspaceActionDir(r, parent)
	if err != nil {
		return err
	}
	defer dstDir.Close()
	// 校验物理身份而非区分大小写的拼写。尤其是不要递归进入
	// 新创建的源目录副本之中。
	if info.IsDir() {
		for ancestor := parent; ; ancestor = path.Dir(ancestor) {
			_, dirInfo, err := checkedWorkspaceEntry(r, ancestor)
			if err != nil {
				return err
			}
			if os.SameFile(info, dirInfo) {
				return errors.New("cannot copy a directory into itself")
			}
			if ancestor == "." {
				break
			}
		}
	}
	return copyWorkspaceNode(r, native, info, dstDir, path.Base(source))
}

func copyWorkspaceNode(src *os.Root, source string, info fs.FileInfo, dst *os.Root, name string) (err error) {
	if info.IsDir() {
		from, err := src.OpenRoot(source)
		if err != nil {
			return err
		}
		defer from.Close()
		actual, err := from.Stat(".")
		if err != nil || !os.SameFile(info, actual) {
			return errors.New("source directory changed while opening")
		}
		entries, err := fs.ReadDir(from.FS(), ".")
		if err != nil {
			return err
		}
		if err = dst.Mkdir(name, 0o755); err != nil {
			return err
		}
		result := func() error {
			to, err := openWorkspaceActionDir(dst, name)
			if err != nil {
				return err
			}
			defer to.Close()
			for _, entry := range entries {
				child := entry.Name()
				// 仓库元数据绝不会被复制，即使来自嵌套仓库。
				if isRepoMetadata(child) {
					continue
				}
				native, childInfo, err := checkedWorkspaceEntry(from, child)
				if err != nil {
					return err
				}
				if err := copyWorkspaceNode(from, native, childInfo, to, child); err != nil {
					return err
				}
			}
			return nil
		}()
		if result != nil {
			return errors.Join(result, dst.RemoveAll(name))
		}
		return nil
	}
	if !info.Mode().IsRegular() {
		return errors.New("cannot copy a non-regular file")
	}
	in, err := src.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	actual, err := in.Stat()
	if err != nil || !os.SameFile(info, actual) {
		return errors.New("source file changed while opening")
	}
	out, err := dst.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	if err = errors.Join(copyErr, out.Close()); err != nil {
		return errors.Join(err, dst.Remove(name))
	}
	return nil
}

func workspaceActionPath(root, rel string) (string, bool, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return "", false, err
	}
	defer r.Close()
	native, info, err := checkedWorkspaceEntry(r, rel)
	if err != nil {
		return "", false, err
	}
	absolute, err := filepath.Abs(filepath.Join(root, native))
	return absolute, info.IsDir(), err
}
