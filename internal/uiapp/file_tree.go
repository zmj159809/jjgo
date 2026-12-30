package uiapp

import (
	"path"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/jj"
)

type fileTreeData struct {
	roots    []string
	children map[string][]string
	byPath   map[string]jj.ChangedFile
	tracking *jj.WorkspaceTracking
	statuses map[string]jj.WorkspacePathStatus
	dirs     []string
}

func buildFileTree(files []jj.ChangedFile) fileTreeData {
	data := fileTreeData{
		children: make(map[string][]string),
		byPath:   make(map[string]jj.ChangedFile, len(files)),
	}
	if len(files) == 0 {
		return data
	}

	dirSet := make(map[string]bool)
	childrenSet := make(map[string]map[string]bool)
	addChild := func(parent, child string) {
		if childrenSet[parent] == nil {
			childrenSet[parent] = make(map[string]bool)
		}
		if !childrenSet[parent][child] {
			childrenSet[parent][child] = true
			if parent == "" {
				data.roots = append(data.roots, child)
			} else {
				data.children[parent] = append(data.children[parent], child)
			}
		}
	}

	for _, f := range files {
		p := strings.TrimPrefix(f.Path, "/")
		if p == "" {
			continue
		}
		data.byPath[p] = f
		parts := strings.Split(p, "/")
		for i := 0; i < len(parts)-1; i++ {
			dirPath := strings.Join(parts[:i+1], "/")
			parent := ""
			if i > 0 {
				parent = strings.Join(parts[:i], "/")
			}
			if !dirSet[dirPath] {
				dirSet[dirPath] = true
				data.dirs = append(data.dirs, dirPath)
				if data.children[dirPath] == nil {
					data.children[dirPath] = []string{}
				}
			}
			addChild(parent, dirPath)
		}
		parent := ""
		if len(parts) > 1 {
			parent = strings.Join(parts[:len(parts)-1], "/")
		}
		addChild(parent, p)
	}

	sortTreeNodes := func(items []string) {
		sort.Slice(items, func(i, j int) bool {
			di := dirSet[items[i]]
			dj := dirSet[items[j]]
			if di != dj {
				return di
			}
			return items[i] < items[j]
		})
	}
	sortTreeNodes(data.roots)
	for k, kids := range data.children {
		sortTreeNodes(kids)
		data.children[k] = kids
	}
	return data
}

func (d fileTreeData) isDir(item string) bool {
	_, ok := d.children[item]
	return ok
}

func (d fileTreeData) childrenOf(item string) []string {
	kids, ok := d.children[item]
	if !ok {
		return nil
	}
	return kids
}

func (d fileTreeData) baseName(item string) string {
	return path.Base(item)
}

// checkStateUnder 返回 item 及其下方的变更文件是全部、部分
// 还是都未被勾选。
func (d fileTreeData) checkStateUnder(item string, stateOf func(string) ui.CheckState) ui.CheckState {
	files := d.filesUnder(item)
	if len(files) == 0 {
		return ui.CheckOff
	}
	on, mixed := 0, 0
	for _, f := range files {
		switch stateOf(f) {
		case ui.CheckOn:
			on++
		case ui.CheckMixed:
			mixed++
		}
	}
	switch {
	case on == len(files):
		return ui.CheckOn
	case on > 0 || mixed > 0:
		return ui.CheckMixed
	}
	return ui.CheckOff
}

// filesUnder 返回 item 及其下方的变更文件路径。
func (d fileTreeData) filesUnder(item string) []string {
	var out []string
	var walk func(string)
	walk = func(p string) {
		if d.isDir(p) {
			for _, kid := range d.childrenOf(p) {
				walk(kid)
			}
			return
		}
		out = append(out, p)
	}
	walk(item)
	return out
}

// TODO(mygo 1.0): ui.OutlineState is gone: ui.Tree and ui.OutlineTable take the items, a key and their children; what is open is .Expanded(set), a *ui.Set of keys
func openAllTreeDirs(state *ui.OutlineState[string], data fileTreeData) {
	state.Open.Clear()
	for _, dir := range data.dirs {
		state.Open.Add(dir)
	}
	state.Generation++
}
