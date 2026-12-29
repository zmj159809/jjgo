package uiapp

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/jj"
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

func (a *App) renderConflictSidebar(c *ui.Context, p *ProjectUIState) {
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

	ui.Column(c.Key("conflict-sidebar")).Fill().Background(t.Surface).
		Border(1, a.theme.SubtleBorder).Radius(panelRadius).Clip().Children(func() {
		// 1. 渲染侧栏标题与文件树/平铺视图切换按钮。
		a.renderConflictSidebarHeader(c, s, headerLabel)
		// 2. 渲染搜索框与状态筛选按钮组。
		a.renderConflictSidebarFilters(c, s, counts)

		ui.Box(c).FillWidth().Height(1).Background(t.Border)

		// 3. 空状态显示提示；否则按当前视图模式渲染文件树或平铺列表。
		if len(cache.items) == 0 {
			emptyKey := "conflict.filterEmpty"
			if s.fileStatusFilter == conflictFilterResolved && counts.resolved == 0 {
				emptyKey = "conflict.noResolved"
			}
			ui.Column(c.Key("conflict-sidebar-empty")).FillWidth().Grow(1).MinHeight(0).
				Center().Padding(t.Space(3)).Children(func() {
				components.Text(c, a.tr.T(emptyKey)).FontSize(12).TextColor(t.TextMuted)
			})
			return
		}

		if s.fileViewMode == conflictFileViewTree {
			a.renderConflictFileTree(c, s, cache, selectedPath, activeAllDone, selectItem)
		} else {
			a.renderConflictFileFlat(c, s, cache, selectedPath, activeAllDone, selectItem)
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

func (a *App) renderConflictSidebarHeader(c *ui.Context, s *conflictUIState, headerLabel string) {
	t := c.Theme()
	ui.Row(c.Key("conflict-sidebar-header")).FillWidth().
		Padding(t.Space(1.25), t.Space(2)).Gap(t.Space(1)).
		AlignItems(ui.Center).Background(t.Background).Children(func() {
		components.Text(c, headerLabel).Bold().FontSize(12).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		modeBtn := func(key, tipKey string, icon *ui.SVG, mode conflictFileViewMode) {
			variant := components.ButtonGhost
			if s.fileViewMode == mode {
				variant = components.ButtonSecondary
			}
			btn := components.Button(c.Key(key), "", variant).
				Size(24, 22).Padding(0).Center().Radius(4).
				Label(a.tr.T(tipKey)).
				Tooltip(a.tr.T(tipKey)).
				Children(func() {
					components.Icon(c, icon).Size(13, 13)
				})
			if btn.Clicked() && s.fileViewMode != mode {
				s.fileViewMode = mode
				s.sidebarSyncPending = true
			}
		}
		modeBtn("conflict-view-tree", "conflict.viewTree", lucide.FolderTree(), conflictFileViewTree)
		modeBtn("conflict-view-flat", "conflict.viewFlat", lucide.List(), conflictFileViewFlat)
	})
}

func (a *App) renderConflictSidebarFilters(c *ui.Context, s *conflictUIState, counts conflictSidebarCounts) {
	t := c.Theme()
	ui.Column(c.Key("conflict-sidebar-filters")).FillWidth().
		Padding(t.Space(1), t.Space(2)).Gap(t.Space(1)).Background(t.Background).Children(func() {
		ui.Row(c).FillWidth().Gap(t.Space(0.75)).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				components.TextBox(c.Key("conflict-filter-input"), &s.fileFilter, components.TextBoxOptions{
					LeadingIcon: lucide.Search(),
				}).Bind(&s.filterHandle).
					Label(a.tr.T("conflict.filterPlaceholder")).
					Placeholder(a.tr.T("conflict.filterPlaceholder")).
					FillWidth()
			})
			if s.fileFilter != "" {
				clearBtn := components.Button(c.Key("conflict-filter-clear"), "", components.ButtonGhost).
					Size(22, 22).Padding(0).Center().Radius(4).
					Label(a.tr.T("conflict.clearFilter")).
					Tooltip(a.tr.T("conflict.clearFilter")).
					Children(func() {
						components.Icon(c, lucide.X()).Size(12, 12).TextColor(t.TextMuted)
					})
				if clearBtn.Clicked() {
					s.fileFilter = ""
					s.sidebarSyncPending = true
				}
			}
		})
		ui.Row(c.Key("conflict-status-filters")).FillWidth().Gap(t.Space(0.75)).Wrap().AlignItems(ui.Center).Children(func() {
			for _, st := range []struct {
				key    string
				filter conflictFileStatusFilter
				label  string
			}{
				{"conflict-status-all", conflictFilterAll, a.tr.Tf("conflict.statusAll", counts.all)},
				{"conflict-status-unresolved", conflictFilterUnresolved, a.tr.Tf("conflict.statusUnresolved", counts.unresolved)},
				{"conflict-status-resolved", conflictFilterResolved, a.tr.Tf("conflict.statusResolved", counts.resolved)},
			} {
				variant := components.ButtonGhost
				if s.fileStatusFilter == st.filter {
					variant = components.ButtonSecondary
				}
				filter := st.filter
				components.Button(c.Key(st.key), st.label, variant).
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
	c *ui.Context,
	s *conflictUIState,
	cache *conflictSidebarCache,
	selectedPath string,
	activeAllDone bool,
	selectItem func(conflictSidebarItem),
) {
	t := c.Theme()
	tree := cache.tree
	if s.sidebarSyncPending {
		s.fileTreeRow = findConflictOutlineRow(tree, &s.fileTree.Open, selectedPath)
		s.sidebarSyncPending = false
	}
	openBefore := s.fileTree.Open.Len()
	s.fileTree.List.RowHeight = 24
	s.fileTree.List.Selected = &s.fileTreeRow
	s.fileTree.List.SelectionColor = t.Selection

	out := ui.Outline(c.Key("conflict-file-tree"), &s.fileTree, tree.roots, tree.childrenOf, func(item string) {
		if tree.isDir(item) {
			folderIcon := lucide.Folder()
			if s.fileTree.Open.Has(item) {
				folderIcon = lucide.FolderOpen()
			}
			dc := cache.dirCounts[item]
			ui.Row(c).FillWidth().Gap(t.Space(1)).Padding(0, 4, 0, 0).AlignItems(ui.Center).Children(func() {
				components.Icon(c, folderIcon).Size(13, 13).TextColor(t.TextMuted).Shrink(0)
				components.Text(c, tree.baseName(item)).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
				if dc[0] > 0 {
					components.Text(c, fmt.Sprintf("%d", dc[0])).
						Font(a.theme.MonoFont.Family).FontSize(11).Bold().
						TextColor(a.theme.Conflict).SingleLine().Shrink(0)
				} else if dc[1] > 0 {
					components.Icon(c, lucide.Check()).Size(12, 12).TextColor(a.theme.Added).Shrink(0)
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
		a.renderConflictSidebarFileRow(c, info, false, isActive, isPendingSave, noEOL)
	}).FillWidth().Grow(1).MinHeight(0)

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
	c *ui.Context,
	s *conflictUIState,
	cache *conflictSidebarCache,
	selectedPath string,
	activeAllDone bool,
	selectItem func(conflictSidebarItem),
) {
	t := c.Theme()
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
	s.fileFlatList.SelectionColor = t.Selection

	list := ui.List(c.Key("conflict-file-flat"), &s.fileFlatList, len(items)).
		FillWidth().Grow(1).MinHeight(0).
		ItemKey(func(i int) any { return items[i].path }).
		Rows(func(row ui.ListRow) {
			info := items[row.Index]
			isActive := !info.resolved && strings.TrimPrefix(info.path, "/") == selectedPath
			isPendingSave := activeAllDone && !info.resolved && info.fileIndex >= 0 && info.fileIndex == s.selected && !s.fileLoading
			noEOL := isActive && s.doc != nil && s.doc.hasNoTrailingNewline
			a.renderConflictSidebarFileRow(c, info, true, isActive, isPendingSave, noEOL)
		})
	list.OnChange(func() {
		if s.fileFlatRow >= 0 && s.fileFlatRow < len(items) {
			selectItem(items[s.fileFlatRow])
		}
	})
}

func renderConflictTagPill(c *ui.Context, key, label string, fg, bg, border ui.Color) {
	ui.Row(c.Key(key)).Padding(1, 5).Radius(4).Background(bg).Border(1, border).
		AlignItems(ui.Center).Shrink(0).Children(func() {
		components.Text(c, label).FontSize(10).Bold().TextColor(fg).SingleLine()
	})
}

func (a *App) conflictMultiSidedColor(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGB(186, 134, 252)
	}
	return ui.RGB(124, 58, 237)
}

func (a *App) renderConflictSidebarFileRow(
	c *ui.Context,
	info conflictSidebarItem,
	showDir bool,
	isActive bool,
	pendingSave bool,
	noEOL bool,
) {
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

	row := ui.Row(c).FillWidth().Gap(t.Space(0.75)).Padding(0, 6, 0, 2).AlignItems(ui.Center).Tooltip(tip)
	row.Children(func() {
		ui.Row(c).Width(14).Center().Shrink(0).Children(func() {
			switch {
			case info.resolved:
				components.Icon(c, lucide.Check()).Size(12, 12).TextColor(a.theme.Added)
			case !info.manual || info.kind == jj.ConflictUnsupported:
				components.Icon(c, lucide.TriangleAlert()).Size(12, 12).TextColor(t.Warning)
			case info.kind == jj.ConflictModifyDelete:
				ui.Box(c).Size(7, 7).Radius(4).Background(t.Warning)
			case info.kind == jj.ConflictMultiSided:
				ui.Box(c).Size(7, 7).Radius(4).Background(a.conflictMultiSidedColor(t))
			case info.kind == jj.ConflictAddAdd:
				ui.Box(c).Size(7, 7).Radius(4).Background(t.Accent)
			case info.kind == jj.ConflictExecutableMode:
				ui.Box(c).Size(7, 7).Radius(4).Background(t.Warning)
			default:
				ui.Box(c).Size(7, 7).Radius(4).Background(a.theme.Conflict)
			}
		})
		name := components.Text(c, base).SingleLine().Ellipsis("…").MinWidth(48)
		if isActive {
			name.Bold()
		}
		if info.resolved {
			name.TextColor(t.TextMuted)
		}
		if showDir && dir != "." && dir != "" {
			name.Shrink(1)
			components.Text(c, dir+"/").FontSize(11).TextColor(t.TextMuted).
				SingleLine().Ellipsis("…").Grow(1).Shrink(3).MinWidth(0)
		} else {
			name.Grow(1)
		}
		if !info.resolved {
			a.renderConflictSidebarBadges(c, info, noEOL && !pendingSave, pendingSave)
		}
		if pendingSave {
			components.Text(c, a.tr.T("conflict.pendingSave")).
				FontSize(10.5).TextColor(t.Warning).SingleLine().Shrink(0)
		}
	})
}

func (a *App) renderConflictSidebarBadges(c *ui.Context, info conflictSidebarItem, noEOL, pendingSave bool) {
	t := c.Theme()
	prefix := "conflict-sb-badge-" + info.path
	primaryShown := true
	switch {
	case !info.manual || info.kind == jj.ConflictUnsupported:
		renderConflictTagPill(c, prefix+"-unsup", a.tr.T("conflict.badgeUnsupported"), t.Danger, t.Danger.Alpha(0.14), t.Danger.Alpha(0.4))
	case info.kind == jj.ConflictModifyDelete:
		renderConflictTagPill(c, prefix+"-moddel", a.tr.T("conflict.badgeModDel"), t.Warning, t.Warning.Alpha(0.16), t.Warning.Alpha(0.45))
	case info.kind == jj.ConflictAddAdd:
		renderConflictTagPill(c, prefix+"-addadd", a.tr.T("conflict.badgeAddAdd"), t.Accent, t.Accent.Alpha(0.14), t.Accent.Alpha(0.4))
	case info.kind == jj.ConflictMultiSided:
		n := info.addedCount
		if n < 3 {
			n = 3
		}
		col := a.conflictMultiSidedColor(t)
		renderConflictTagPill(c, prefix+"-multi", a.tr.Tf("conflict.badgeMultiSided", n), col, col.Alpha(0.15), col.Alpha(0.45))
	case info.kind == jj.ConflictExecutableMode:
		renderConflictTagPill(c, prefix+"-exec", a.tr.T("conflict.badgeExec"), t.Warning, t.Warning.Alpha(0.16), t.Warning.Alpha(0.45))
	default:
		primaryShown = false
	}
	if !pendingSave && info.hasExecMismatch && info.kind != jj.ConflictExecutableMode && info.manual {
		renderConflictTagPill(c, prefix+"-execm", a.tr.T("conflict.badgeExec"), t.Warning, t.Warning.Alpha(0.12), t.Warning.Alpha(0.35))
	}
	if noEOL && !(primaryShown && info.hasExecMismatch) {
		renderConflictTagPill(c, prefix+"-noeol", a.tr.T("conflict.badgeNoEOL"), t.TextMuted, t.TextMuted.Alpha(0.14), t.TextMuted.Alpha(0.35))
	}
}
