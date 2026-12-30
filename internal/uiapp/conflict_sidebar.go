package uiapp

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/uikit"
)

type conflictSidebarItem struct {
	path            string
	fileIndex       int // >= 0 for unresolved entries in s.files; -1 for session-resolved entries
	manual          bool
	resolved        bool
	kind            jj.ConflictKind
	hasExecMismatch bool
	addedCount      int
	detail          string
}

type conflictSidebarCounts struct {
	all        int
	unresolved int
	resolved   int
	matched    int
}

type conflictSidebarCache struct {
	valid     bool
	files     []jj.ConflictEntry
	resolved  []string
	query     string
	status    conflictFileStatusFilter
	items     []conflictSidebarItem
	byPath    map[string]conflictSidebarItem
	tree      fileTreeData
	dirCounts map[string][2]int // [0] unresolved, [1] resolved
	counts    conflictSidebarCounts
}

func (s *conflictUIState) recordResolvedConflict(changeID, filePath string) {
	if s == nil || filePath == "" {
		return
	}
	if changeID != "" {
		s.resolvedChangeID = changeID
	}
	if !slices.Contains(s.resolvedFiles, filePath) {
		s.resolvedFiles = append(s.resolvedFiles, filePath)
	}
	s.sidebarCache.valid = false
}

func (s *conflictUIState) pruneResolvedConflicts() {
	if s == nil || len(s.resolvedFiles) == 0 {
		return
	}
	active := make(map[string]bool, len(s.files))
	for _, f := range s.files {
		active[f.Path] = true
	}
	kept := s.resolvedFiles[:0]
	for _, p := range s.resolvedFiles {
		if !active[p] {
			kept = append(kept, p)
		}
	}
	if len(kept) == 0 {
		s.resolvedFiles = nil
	} else {
		s.resolvedFiles = kept
	}
	s.sidebarCache.valid = false
}

func conflictEntriesEqual(a, b []jj.ConflictEntry) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Path != b[i].Path ||
			a[i].Manual != b[i].Manual ||
			a[i].Kind != b[i].Kind ||
			a[i].HasExecMismatch != b[i].HasExecMismatch ||
			!slices.Equal(a[i].Added, b[i].Added) ||
			!slices.Equal(a[i].Removed, b[i].Removed) {
			return false
		}
	}
	return true
}

func cloneConflictEntries(src []jj.ConflictEntry) []jj.ConflictEntry {
	if len(src) == 0 {
		return nil
	}
	dst := make([]jj.ConflictEntry, len(src))
	for i := range src {
		dst[i] = src[i]
		dst[i].Added = slices.Clone(src[i].Added)
		dst[i].Removed = slices.Clone(src[i].Removed)
	}
	return dst
}

func (s *conflictUIState) ensureConflictSidebarCache() *conflictSidebarCache {
	// 1. 归一化查询词并校验缓存是否命中。
	query := strings.ToLower(strings.TrimSpace(s.fileFilter))
	cache := &s.sidebarCache
	if cache.valid &&
		cache.query == query &&
		cache.status == s.fileStatusFilter &&
		conflictEntriesEqual(cache.files, s.files) &&
		slices.Equal(cache.resolved, s.resolvedFiles) {
		return cache
	}

	// 2. 排除仍处于冲突列表中的路径并对会话已解决文件去重，汇总总数。
	resolvedDedup := dedupResolvedConflicts(s.files, s.resolvedFiles)
	counts := conflictSidebarCounts{
		unresolved: len(s.files),
		resolved:   len(resolvedDedup),
	}
	counts.all = counts.unresolved + counts.resolved

	// 3. 根据状态筛选与关键字构建条目、路径映射与文件树输入。
	items, byPath, changed := filterConflictSidebarItems(s, resolvedDedup, counts.all, query)
	counts.matched = len(items)

	// 4. 构建文件树、默认展开目录并汇总各目录的冲突/已解决计数。
	tree := buildFileTree(changed)
	openAllTreeDirs(&s.fileTree, tree)
	dirCounts := countConflictDirStatuses(items, len(tree.dirs))

	// 5. 写入缓存副本并标记侧栏需要重新同步选中行。
	*cache = conflictSidebarCache{
		valid:     true,
		files:     cloneConflictEntries(s.files),
		resolved:  slices.Clone(s.resolvedFiles),
		query:     query,
		status:    s.fileStatusFilter,
		items:     items,
		byPath:    byPath,
		tree:      tree,
		dirCounts: dirCounts,
		counts:    counts,
	}
	s.sidebarSyncPending = true
	return cache
}

func dedupResolvedConflicts(files []jj.ConflictEntry, resolved []string) []string {
	activeSet := make(map[string]bool, len(files))
	for _, f := range files {
		activeSet[f.Path] = true
	}
	resolvedDedup := make([]string, 0, len(resolved))
	seenResolved := make(map[string]bool, len(resolved))
	for _, p := range resolved {
		if p == "" || activeSet[p] || seenResolved[p] {
			continue
		}
		seenResolved[p] = true
		resolvedDedup = append(resolvedDedup, p)
	}
	return resolvedDedup
}

func filterConflictSidebarItems(
	s *conflictUIState,
	resolvedDedup []string,
	capacity int,
	query string,
) ([]conflictSidebarItem, map[string]conflictSidebarItem, []jj.ChangedFile) {
	items := make([]conflictSidebarItem, 0, capacity)
	byPath := make(map[string]conflictSidebarItem, capacity)
	changed := make([]jj.ChangedFile, 0, capacity)
	matchesQuery := func(p string) bool {
		return query == "" || strings.Contains(strings.ToLower(p), query)
	}

	if s.fileStatusFilter == conflictFilterAll || s.fileStatusFilter == conflictFilterUnresolved {
		for i, f := range s.files {
			if !matchesQuery(f.Path) {
				continue
			}
			it := conflictSidebarItem{
				path:            f.Path,
				fileIndex:       i,
				manual:          f.Manual,
				resolved:        false,
				kind:            f.Kind,
				hasExecMismatch: f.HasExecMismatch,
				addedCount:      len(f.Added),
				detail:          f.DescribeConflict(),
			}
			items = append(items, it)
			byPath[strings.TrimPrefix(f.Path, "/")] = it
			changed = append(changed, jj.ChangedFile{Path: f.Path})
		}
	}

	if s.fileStatusFilter == conflictFilterAll || s.fileStatusFilter == conflictFilterResolved {
		for _, p := range resolvedDedup {
			if !matchesQuery(p) {
				continue
			}
			it := conflictSidebarItem{
				path:      p,
				fileIndex: -1,
				resolved:  true,
			}
			items = append(items, it)
			byPath[strings.TrimPrefix(p, "/")] = it
			changed = append(changed, jj.ChangedFile{Path: p})
		}
	}
	return items, byPath, changed
}

func countConflictDirStatuses(items []conflictSidebarItem, dirCap int) map[string][2]int {
	dirCounts := make(map[string][2]int, dirCap)
	for _, it := range items {
		norm := strings.TrimPrefix(it.path, "/")
		parts := strings.Split(norm, "/")
		for i := 0; i < len(parts)-1; i++ {
			dir := strings.Join(parts[:i+1], "/")
			dc := dirCounts[dir]
			if it.resolved {
				dc[1]++
			} else {
				dc[0]++
			}
			dirCounts[dir] = dc
		}
	}
	return dirCounts
}

func (s *conflictUIState) selectedConflictPath() string {
	if s.fileLoading && s.loadingPath != "" {
		return strings.TrimPrefix(s.loadingPath, "/")
	}
	if s.selected >= 0 && s.selected < len(s.files) {
		return strings.TrimPrefix(s.files[s.selected].Path, "/")
	}
	return ""
}

func (s *conflictUIState) conflictActiveFileAllDone() bool {
	if s.doc == nil || len(s.doc.blocks) == 0 {
		return false
	}
	for i := range s.doc.blocks {
		if !s.doc.blocks[i].done {
			return false
		}
	}
	return true
}

func (a *App) renderConflictSidebar(p *ProjectUIState) {
	c := ui.Current()
	s := &p.ConflictUI
	t := c.Theme()
	cache := s.ensureConflictSidebarCache()
	counts := cache.counts
	selectedPath := s.selectedConflictPath()
	activeAllDone := s.conflictActiveFileAllDone()
	filtered := strings.TrimSpace(s.fileFilter) != "" || s.fileStatusFilter != conflictFilterAll

	headerLabel := a.tr.Tf("conflict.filesHeader", counts.all)
	if filtered {
		headerLabel = a.tr.Tf("conflict.filesHeaderFiltered", counts.matched, counts.all)
	}

	selectItem := func(info conflictSidebarItem) {
		a.selectConflictSidebarItem(p, info)
	}

	// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("conflict-sidebar").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(a.theme.SubtleBorder), style.Radius(panelRadius), style.Overflow(style.Clip)).Children(func() {
		// 1. 渲染侧栏标题与文件树/平铺视图切换按钮。
		a.renderConflictSidebarHeader(s, headerLabel)
		// 2. 渲染搜索框与状态筛选按钮组。
		a.renderConflictSidebarFilters(s, counts)

		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.Palette.Border))

		// 3. 空状态显示提示；否则按当前视图模式渲染文件树或平铺列表。
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(cache.items) == 0 {
			emptyKey := "conflict.filterEmpty"
			if s.fileStatusFilter == conflictFilterResolved && counts.resolved == 0 {
				emptyKey = "conflict.noResolved"
			}
			// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Key("conflict-sidebar-empty").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Align(style.Center), style.Justify(style.Center), style.Padding(t.Space(3))).Children(func() {
				uikit.Text(a.tr.T(emptyKey)).FontSize(12).TextColor(style.Palette.TextMuted)
			})
			return
		}

		if s.fileViewMode == conflictFileViewTree {
			a.renderConflictFileTree(s, cache, selectedPath, activeAllDone, selectItem)
		} else {
			a.renderConflictFileFlat(s, cache, selectedPath, activeAllDone, selectItem)
		}
	})
}

func (a *App) selectConflictSidebarItem(p *ProjectUIState, info conflictSidebarItem) {
	s := &p.ConflictUI
	if s.busy {
		s.sidebarSyncPending = true
		return
	}
	if info.resolved {
		s.notice = a.tr.Tf("conflict.resolvedNotice", info.path)
		s.sidebarSyncPending = true
		return
	}
	if info.fileIndex < 0 || info.fileIndex == s.selected {
		return
	}
	prev := s.selected
	a.loadConflictFile(p, info.fileIndex)
	if !s.fileLoading && s.selected == prev {
		s.sidebarSyncPending = true
	}
}

func (a *App) renderConflictSidebarHeader(s *conflictUIState, headerLabel string) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Padding(t.Space(1.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("conflict-sidebar-header").Style(style.Width(style.Fill), style.Padding(t.Space(1.25), t.Space(2)), style.Gap(t.Space(1)), style.Align(style.Center), style.Background(style.Palette.
		Background)).Children(func() {
		uikit.Text(headerLabel).Bold().FontSize(12).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		modeBtn := func(key, tipKey string, icon *ui.SVG, mode conflictFileViewMode) {
			variant := uikit.ButtonGhost
			if s.fileViewMode == mode {
				variant = uikit.ButtonSecondary
			}
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			btn := uikit.Button(c.Key(key), "", variant).
				Size(24, 22).Padding(0).Center().Radius(4).
				Label(a.tr.T(tipKey)).
				Tooltip(a.tr.T(tipKey)).
				Children(func() {
					uikit.Icon(icon).Size(13, 13)
				})
			if btn.Clicked() && s.fileViewMode != mode {
				s.fileViewMode = mode
				s.sidebarSyncPending = true
			}
		}
		modeBtn("conflict-view-tree", "conflict.viewTree", icons.FolderTree(), conflictFileViewTree)
		modeBtn("conflict-view-flat", "conflict.viewFlat", icons.List(), conflictFileViewFlat)
	})
}

func (a *App) renderConflictSidebarFilters(s *conflictUIState, counts conflictSidebarCounts) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("conflict-sidebar-filters").Style(style.Width(style.Fill), style.Padding(t.Space(1), t.Space(2)), style.Gap(t.Space(1)), style.Background(style.Palette.
		Background)).Children(func() {
		// TODO(mygo 1.0): .Gap(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(0.75)), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				uikit.TextBox(c.Key("conflict-filter-input"), &s.fileFilter, uikit.TextBoxOptions{
					LeadingIcon: icons.Search(),
				}).Bind(&s.filterHandle).
					Label(a.tr.T("conflict.filterPlaceholder")).
					Placeholder(a.tr.T("conflict.filterPlaceholder")).
					FillWidth()
			})
			if s.fileFilter != "" {
				clearBtn := uikit.Button(c.Key("conflict-filter-clear"), "", uikit.ButtonGhost).
					Size(22, 22).Padding(0).Center().Radius(4).
					Label(a.tr.T("conflict.clearFilter")).
					Tooltip(a.tr.T("conflict.clearFilter")).
					Children(func() {
						uikit.Icon(icons.X()).Size(12, 12).TextColor(style.Palette.TextMuted)
					})
				if clearBtn.Clicked() {
					s.fileFilter = ""
					s.sidebarSyncPending = true
				}
			}
		})
		// TODO(mygo 1.0): .Gap(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("conflict-status-filters").Style(style.Width(style.Fill), style.Gap(t.Space(0.75)), style.Wrap(true), style.Align(style.Center)).Children(func() {
			for _, st := range []struct {
				key    string
				filter conflictFileStatusFilter
				label  string
			}{
				{"conflict-status-all", conflictFilterAll, a.tr.Tf("conflict.statusAll", counts.all)},
				{"conflict-status-unresolved", conflictFilterUnresolved, a.tr.Tf("conflict.statusUnresolved", counts.unresolved)},
				{"conflict-status-resolved", conflictFilterResolved, a.tr.Tf("conflict.statusResolved", counts.resolved)},
			} {
				variant := uikit.ButtonGhost
				if s.fileStatusFilter == st.filter {
					variant = uikit.ButtonSecondary
				}
				filter := st.filter
				uikit.Button(c.Key(st.key), st.label, variant).
					Padding(t.Space(0.3), t.Space(1.25)).FontSize(11).
					OnClick(func() {
						if s.fileStatusFilter != filter {
							s.fileStatusFilter = filter
							s.sidebarSyncPending = true
						}
					})
			}
		})
	})
}

// TODO(mygo 1.0): ui.Selection is gone: a multiple selection is a *ui.Set[K] (ui.NewSet[K]()) given to the collection's .SelectMany, one row a *ui.Signal[K] given to .Select
func findConflictOutlineRow(tree fileTreeData, open *ui.Selection[string], target string) int {
	if target == "" {
		return -1
	}
	row := 0
	var walk func(items []string) int
	walk = func(items []string) int {
		for _, item := range items {
			if item == target {
				return row
			}
			row++
			if tree.isDir(item) && open.Has(item) {
				if found := walk(tree.childrenOf(item)); found >= 0 {
					return found
				}
			}
		}
		return -1
	}
	return walk(tree.roots)
}

func (a *App) renderConflictFileTree(

	s *conflictUIState,
	cache *conflictSidebarCache,
	selectedPath string,
	activeAllDone bool,
	selectItem func(conflictSidebarItem),
) {
	c := ui.Current()
	t := c.Theme()
	tree := cache.tree
	if s.sidebarSyncPending {
		s.fileTreeRow = findConflictOutlineRow(tree, &s.fileTree.Open, selectedPath)
		s.sidebarSyncPending = false
	}
	openBefore := s.fileTree.Open.Len()
	s.fileTree.List.RowHeight = 24
	s.fileTree.List.Selected = &s.fileTreeRow
	s.fileTree.List.SelectionColor = style.Palette.Selection

	// TODO(mygo 1.0): ui.Outline is ui.Tree in 1.0: ui.Tree(roots, key, children, func(it T, r ui.TreeRow) { … }); what is open is .Expanded(set), a *ui.Set of keys
	out := ui.Outline(&s.fileTree, tree.roots, tree.childrenOf, func(item string) {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if tree.isDir(item) {
			folderIcon := icons.Folder()
			if s.fileTree.Open.Has(item) {
				folderIcon = icons.FolderOpen()
			}
			dc := cache.dirCounts[item]
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1)), style.Padding(0, 4, 0, 0), style.Align(style.Center)).Children(func() {
				uikit.Icon(folderIcon).Size(13, 13).TextColor(style.Palette.TextMuted).Shrink(0)
				uikit.Text(tree.baseName(item)).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
				if dc[0] > 0 {
					uikit.Text(fmt.Sprintf("%d", dc[0])).
						Font(a.theme.MonoFont.Family).FontSize(11).Bold().
						TextColor(a.theme.Conflict).SingleLine().Shrink(0)
				} else if dc[1] > 0 {
					uikit.Icon(icons.Check()).Size(12, 12).TextColor(a.theme.Added).Shrink(0)
				}
			})
			return
		}
		info, ok := cache.byPath[item]
		if !ok {
			return
		}
		isActive := !info.resolved && strings.TrimPrefix(info.path, "/") == selectedPath
		isPendingSave := activeAllDone && !info.resolved && info.fileIndex >= 0 && info.fileIndex == s.selected && !s.fileLoading
		noEOL := isActive && s.doc != nil && s.doc.hasNoTrailingNewline
		a.renderConflictSidebarFileRow(info, false, isActive, isPendingSave, noEOL)
	}).Key("conflict-file-tree").
		Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))

	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if out.Changed() && s.fileTreeRow >= 0 && s.fileTreeRow < s.fileTree.Rows() {
		itemPath := s.fileTree.Item(s.fileTreeRow)
		if !tree.isDir(itemPath) {
			if info, ok := cache.byPath[itemPath]; ok {
				selectItem(info)
			}
		}
	}
	if s.fileTree.Open.Len() != openBefore {
		s.fileTreeRow = findConflictOutlineRow(tree, &s.fileTree.Open, selectedPath)
		s.sidebarSyncPending = true
	}
}

func (a *App) renderConflictFileFlat(

	s *conflictUIState,
	cache *conflictSidebarCache,
	selectedPath string,
	activeAllDone bool,
	selectItem func(conflictSidebarItem),
) {
	items := cache.items
	if s.sidebarSyncPending {
		s.fileFlatRow = -1
		if selectedPath != "" {
			for i, it := range items {
				if strings.TrimPrefix(it.path, "/") == selectedPath {
					s.fileFlatRow = i
					break
				}
			}
		}
		s.sidebarSyncPending = false
	}

	s.fileFlatList.RowHeight = 26
	s.fileFlatList.Selected = &s.fileFlatRow
	s.fileFlatList.SelectionColor = style.Palette.Selection

	// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
	// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
	// TODO(mygo 1.0): ItemKey is gone: a collection's key is its second argument (ui.List(items, key, row))
	list := ui.List(&s.fileFlatList, len(items)).Key("conflict-file-flat").
		Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).
		ItemKey(func(i int) any { return items[i].path }).
		Rows(func(row ui.ListRow) {
			info := items[row.Index]
			isActive := !info.resolved && strings.TrimPrefix(info.path, "/") == selectedPath
			isPendingSave := activeAllDone && !info.resolved && info.fileIndex >= 0 && info.fileIndex == s.selected && !s.fileLoading
			noEOL := isActive && s.doc != nil && s.doc.hasNoTrailingNewline
			a.renderConflictSidebarFileRow(info, true, isActive, isPendingSave, noEOL)
		})
	list.OnChange(func() {
		if s.fileFlatRow >= 0 && s.fileFlatRow < len(items) {
			selectItem(items[s.fileFlatRow])
		}
	})
}

func renderConflictTagPill(key, label string, fg, bg, border style.Color) {
	ui.Row().Key(key).Style(style.Padding(1, 5), style.Radius(4), style.Background(bg), style.BorderWidth(1), style.BorderColor(border), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		uikit.Text(label).FontSize(10).Bold().TextColor(fg).SingleLine()
	})
}

func (a *App) conflictMultiSidedColor(t *ui.Theme) style.Color {
	if t.Dark {
		return style.RGB(186, 134, 252)
	}
	return style.RGB(124, 58, 237)
}

func (a *App) renderConflictSidebarFileRow(

	info conflictSidebarItem,
	showDir bool,
	isActive bool,
	pendingSave bool,
	noEOL bool,
) {
	c := ui.Current()
	t := c.Theme()
	norm := strings.TrimPrefix(info.path, "/")
	base := path.Base(norm)
	dir := path.Dir(norm)

	tip := info.path
	switch {
	case info.resolved:
		tip = a.tr.Tf("conflict.resolvedNotice", info.path)
	case !info.manual:
		if info.detail != "" {
			tip = info.path + " — " + a.tr.Tf("conflict.unsupportedDetail", info.detail)
		} else {
			tip = info.path + " — " + a.tr.T("conflict.unsupportedTip")
		}
	case info.detail != "":
		tip = info.path + " — " + info.detail
	}

	// TODO(mygo 1.0): .Gap(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(0.75)), style.Padding(0, 6, 0, 2), style.Align(style.Center)).Tooltip(tip)
	row.Children(func() {
		ui.Row().Style(style.Width(14), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
			switch {
			case info.resolved:
				uikit.Icon(icons.Check()).Size(12, 12).TextColor(a.theme.Added)
			case !info.manual || info.kind == jj.ConflictUnsupported:
				uikit.Icon(icons.TriangleAlert()).Size(12, 12).TextColor(style.Palette.Warning)
			case info.kind == jj.ConflictModifyDelete:
				ui.Box().Style(style.Width(7), style.Height(7), style.Radius(4), style.Background(style.Palette.Warning))
			case info.kind == jj.ConflictMultiSided:
				// TODO(mygo 1.0): .Background(a.conflictMultiSidedColor(t)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(7), style.Height(7), style.Radius(4), style.Background(a.conflictMultiSidedColor(t)))
			case info.kind == jj.ConflictAddAdd:
				ui.Box().Style(style.Width(7), style.Height(7), style.Radius(4), style.Background(style.Palette.Accent))
			case info.kind == jj.ConflictExecutableMode:
				ui.Box().Style(style.Width(7), style.Height(7), style.Radius(4), style.Background(style.Palette.Warning))
			default:
				// TODO(mygo 1.0): .Background(a.theme.Conflict) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(7), style.Height(7), style.Radius(4), style.Background(a.theme.Conflict))
			}
		})
		name := uikit.Text(base).SingleLine().Ellipsis("…").MinWidth(48)
		if isActive {
			name.Bold()
		}
		if info.resolved {
			name.TextColor(style.Palette.TextMuted)
		}
		if showDir && dir != "." && dir != "" {
			name.Shrink(1)
			uikit.Text(dir + "/").FontSize(11).TextColor(style.Palette.TextMuted).
				SingleLine().Ellipsis("…").Grow(1).Shrink(3).MinWidth(0)
		} else {
			name.Grow(1)
		}
		if !info.resolved {
			a.renderConflictSidebarBadges(info, noEOL && !pendingSave, pendingSave)
		}
		if pendingSave {
			uikit.Text(a.tr.T("conflict.pendingSave")).
				FontSize(10.5).TextColor(style.Palette.Warning).SingleLine().Shrink(0)
		}
	})
}

func (a *App) renderConflictSidebarBadges(info conflictSidebarItem, noEOL, pendingSave bool) {
	c := ui.Current()
	t := c.Theme()
	prefix := "conflict-sb-badge-" + info.path
	primaryShown := true
	switch {
	case !info.manual || info.kind == jj.ConflictUnsupported:
		renderConflictTagPill(prefix+"-unsup", a.tr.T("conflict.badgeUnsupported"), style.Palette.Danger, style.Palette.Danger.Alpha(0.14), style.Palette.Danger.Alpha(0.4))
	case info.kind == jj.ConflictModifyDelete:
		renderConflictTagPill(prefix+"-moddel", a.tr.T("conflict.badgeModDel"), style.Palette.Warning, style.Palette.Warning.Alpha(0.16), style.Palette.Warning.Alpha(0.45))
	case info.kind == jj.ConflictAddAdd:
		renderConflictTagPill(prefix+"-addadd", a.tr.T("conflict.badgeAddAdd"), style.Palette.Accent, style.Palette.Accent.Alpha(0.14), style.Palette.Accent.Alpha(0.4))
	case info.kind == jj.ConflictMultiSided:
		n := info.addedCount
		if n < 3 {
			n = 3
		}
		col := a.conflictMultiSidedColor(t)
		renderConflictTagPill(prefix+"-multi", a.tr.Tf("conflict.badgeMultiSided", n), col, col.Alpha(0.15), col.Alpha(0.45))
	case info.kind == jj.ConflictExecutableMode:
		renderConflictTagPill(prefix+"-exec", a.tr.T("conflict.badgeExec"), style.Palette.Warning, style.Palette.Warning.Alpha(0.16), style.Palette.Warning.Alpha(0.45))
	default:
		primaryShown = false
	}
	if !pendingSave && info.hasExecMismatch && info.kind != jj.ConflictExecutableMode && info.manual {
		renderConflictTagPill(prefix+"-execm", a.tr.T("conflict.badgeExec"), style.Palette.Warning, style.Palette.Warning.Alpha(0.12), style.Palette.Warning.Alpha(0.35))
	}
	if noEOL && !(primaryShown && info.hasExecMismatch) {
		renderConflictTagPill(prefix+"-noeol", a.tr.T("conflict.badgeNoEOL"), style.Palette.TextMuted, style.Palette.TextMuted.Alpha(0.14), style.Palette.TextMuted.Alpha(0.35))
	}
}
