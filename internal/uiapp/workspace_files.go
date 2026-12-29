package uiapp

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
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

func listWorkspaceFiles(root, parent string) (fileTreeData, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return fileTreeData{}, err
	}
	defer r.Close()
	dir, err := openWorkspaceActionDir(r, parent)
	if err != nil {
		return fileTreeData{}, err
	}
	defer dir.Close()
	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return fileTreeData{}, err
	}
	data := fileTreeData{
		roots:    []string{},
		children: make(map[string][]string),
		byPath:   make(map[string]jj.ChangedFile),
	}
	for _, entry := range entries {
		if isRepoMetadata(entry.Name()) {
			continue
		}
		if !entry.IsDir() && !entry.Type().IsRegular() {
			continue
		}
		rel := path.Join(parent, entry.Name())
		if entry.IsDir() {
			data.dirs = append(data.dirs, rel)
			data.children[rel] = nil
		} else {
			data.byPath[rel] = jj.ChangedFile{Path: rel}
		}
		data.roots = append(data.roots, rel)
	}
	sort.SliceStable(data.roots, func(i, j int) bool { return data.isDir(data.roots[i]) && !data.isDir(data.roots[j]) })
	return data, nil
}

func validateWorkspaceRegularFile(r *os.Root, localRel string) (fs.FileInfo, error) {
	prefix := ""
	var last fs.FileInfo
	for _, part := range strings.Split(localRel, string(filepath.Separator)) {
		if isRepoMetadata(part) {
			return nil, errors.New("repository metadata is not editable")
		}
		prefix = filepath.Join(prefix, part)
		var err error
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
	return last, nil
}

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
	last, err := validateWorkspaceRegularFile(r, rel)
	if err != nil {
		return nil, err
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

func createRootTempFile(r *os.Root, dir string, perm fs.FileMode) (string, *os.File, error) {
	if perm == 0 {
		perm = 0o600
	}
	var suffix [8]byte
	for range 16 {
		if _, err := rand.Read(suffix[:]); err != nil {
			return "", nil, err
		}
		name := ".jjgo-tmp-" + hex.EncodeToString(suffix[:])
		rel := name
		if dir != "" && dir != "." {
			rel = filepath.Join(dir, name)
		}
		f, err := r.OpenFile(rel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
		if err == nil {
			return rel, f, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", nil, err
		}
	}
	return "", nil, errors.New("could not allocate temporary file")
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

func openValidatedWorkspaceText(r *os.Root, localRel string) (fs.FileInfo, string, error) {
	last, err := validateWorkspaceRegularFile(r, localRel)
	if err != nil {
		return nil, "", err
	}
	f, err := r.Open(localRel)
	if err != nil {
		return nil, "", err
	}
	info, statErr := f.Stat()
	b, note, readErr := readWorkspaceBytes(f)
	closeErr := f.Close()
	if statErr != nil || !os.SameFile(info, last) {
		return nil, "", errors.New("file changed while opening")
	}
	if err := errors.Join(readErr, closeErr); err != nil {
		return nil, "", err
	}
	if note != "" {
		return nil, "", errors.New(note)
	}
	return last, string(b), nil
}

func writeWorkspaceTextFile(root, rel, text, expectedOriginal string) error {
	if int64(len(text)) > maxEditableFileBytes || !utf8.ValidString(text) || strings.IndexByte(text, 0) >= 0 {
		return errors.New("content exceeds the limit or is not UTF-8 text")
	}
	localRel, err := filepath.Localize(rel)
	if err != nil || localRel == "." {
		return errors.New("invalid workspace-relative file path")
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer r.Close()
	last, content, err := openValidatedWorkspaceText(r, localRel)
	if err != nil {
		return err
	}
	if content != expectedOriginal {
		return errors.New("file changed on disk; unsaved edits were kept")
	}

	tmpRel, tmp, err := createRootTempFile(r, filepath.Dir(localRel), last.Mode().Perm())
	if err != nil {
		return err
	}
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = r.Remove(tmpRel)
		}
	}()
	if _, err := tmp.Write([]byte(text)); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	cur, err := r.Lstat(localRel)
	if err != nil || !os.SameFile(cur, last) {
		return errors.New("file changed while saving; unsaved edits were kept")
	}
	if err := r.Rename(tmpRel, localRel); err != nil {
		return err
	}
	cleanupTmp = false
	return nil
}

func removeWorkspaceFile(root, rel, expectedOriginal string) error {
	localRel, err := filepath.Localize(rel)
	if err != nil || localRel == "." {
		return errors.New("invalid workspace-relative file path")
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer r.Close()
	last, content, err := openValidatedWorkspaceText(r, localRel)
	if err != nil {
		return err
	}
	if content != expectedOriginal {
		return errors.New("file changed on disk; delete cancelled")
	}
	cur, err := r.Lstat(localRel)
	if err != nil || !os.SameFile(cur, last) {
		return errors.New("file changed while deleting; delete cancelled")
	}
	return r.Remove(localRel)
}
