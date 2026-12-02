package uiapp

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"jjgo/internal/jj"
)

const maxEditableFileBytes int64 = 1 << 20

func isRepoMetadata(name string) bool {
	return strings.EqualFold(name, ".jj") || strings.EqualFold(name, ".git")
}

func listWorkspaceFiles(root string) (fileTreeData, error) {
	data := fileTreeData{
		children: make(map[string][]string),
		byPath:   make(map[string]jj.ChangedFile),
	}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		if isRepoMetadata(entry.Name()) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.IsDir() && !entry.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if entry.IsDir() {
			data.dirs = append(data.dirs, rel)
			data.children[rel] = nil
		} else {
			data.byPath[rel] = jj.ChangedFile{Path: rel}
		}
		parent := filepath.ToSlash(filepath.Dir(rel))
		if parent == "." {
			data.roots = append(data.roots, rel)
		} else {
			data.children[parent] = append(data.children[parent], rel)
		}
		return nil
	})
	if err != nil {
		return fileTreeData{}, err
	}
	dirsFirst := func(items []string) {
		sort.SliceStable(items, func(i, j int) bool { return data.isDir(items[i]) && !data.isDir(items[j]) })
	}
	dirsFirst(data.roots)
	for _, children := range data.children {
		dirsFirst(children)
	}
	return data, nil
}

// Open through a rooted handle. Validate the opened object as well as its path;
// saving must never create a deleted file or truncate before validation.
func openWorkspaceFileHandle(root, rel string, flags int) (*os.File, error) {
	rel, err := filepath.Localize(rel)
	if err != nil || rel == "." {
		return nil, errors.New("invalid workspace-relative file path")
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	prefix := ""
	var last fs.FileInfo
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if isRepoMetadata(part) {
			return nil, errors.New("repository metadata is not editable")
		}
		prefix = filepath.Join(prefix, part)
		last, err = r.Lstat(prefix)
		if err != nil {
			return nil, err
		}
		if last.Mode()&fs.ModeSymlink != 0 {
			return nil, errors.New("symbolic links are not editable")
		}
	}
	if last == nil || !last.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	f, err := r.OpenFile(rel, flags, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !os.SameFile(info, last) {
		f.Close()
		return nil, errors.New("file changed while opening")
	}
	return f, nil
}

func readWorkspaceBytes(f *os.File) ([]byte, string, error) {
	b, err := io.ReadAll(io.LimitReader(f, maxEditableFileBytes+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(b)) > maxEditableFileBytes {
		return nil, "File exceeds 1 MiB; it is read-only.", nil
	}
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return nil, "Binary or non-UTF-8 file; it is read-only.", nil
	}
	return b, "", nil
}
func readWorkspaceTextFile(root, rel string) (string, string, error) {
	f, err := openWorkspaceFileHandle(root, rel, os.O_RDONLY)
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	b, note, err := readWorkspaceBytes(f)
	return string(b), note, err
}
func writeWorkspaceTextFile(root, rel, text, expectedOriginal string) (err error) {
	if int64(len(text)) > maxEditableFileBytes || !utf8.ValidString(text) || strings.IndexByte(text, 0) >= 0 {
		return errors.New("content exceeds the limit or is not UTF-8 text")
	}
	f, err := openWorkspaceFileHandle(root, rel, os.O_RDWR)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	b, note, err := readWorkspaceBytes(f)
	if err != nil {
		return err
	}
	if note != "" {
		return errors.New(note)
	}
	if string(b) != expectedOriginal {
		return errors.New("file changed on disk; unsaved edits were kept")
	}
	if _, err = f.WriteAt([]byte(text), 0); err != nil {
		return err
	}
	return f.Truncate(int64(len(text)))
}
