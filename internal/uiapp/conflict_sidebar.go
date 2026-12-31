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
	s.fileTreeOpen = ui.NewSet(tree.dirs...)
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
	s.ensureSignals()
	ui.Watch(s.fileFilterSig.Get, func(val, prev string) {
		if val == prev {
			return
		}
		s.fileFilter = val
		s.sidebarSyncPending = true
		s.bump()
	})

	ui.Column().Key("conflict-sidebar").Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(style.Palette.Surface),
		style.BorderWidth(1),
		style.Radius(panelRadius),
		style.Overflow(style.Clip),
		style.Dynamic(func() style.Attr { return style.BorderColor(a.currentTheme().SubtleBorder) }),
	).Children(func() {
		// 1. 渲染侧栏标题与筛选框（输入框保持挂载避免键入时失焦）。
		ui.DynamicOn(s.revSig.Get, func(_ uint64) {
			cache := s.ensureConflictSidebarCache()
			counts := cache.counts
			filtered := strings.TrimSpace(s.fileFilter) != "" || s.fileStatusFilter != conflictFilterAll
			headerLabel := a.tr.Tf("conflict.filesHeader", counts.all)
			if filtered {
				headerLabel = a.tr.Tf("conflict.filesHeaderFiltered", counts.matched, counts.all)
			}
			a.renderConflictSidebarHeader(s, headerLabel)
		})
		a.renderConflictSidebarFilters(s)

		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.Palette.Border))

		// 2. 空状态显示提示；否则按当前视图模式渲染文件树或平铺列表。
		ui.DynamicOn(s.revSig.Get, func(_ uint64) {
			cache := s.ensureConflictSidebarCache()
			counts := cache.counts
			selectedPath := s.selectedConflictPath()
			activeAllDone := s.conflictActiveFileAllDone()
			selectItem := func(info conflictSidebarItem) {
				a.selectConflictSidebarItem(p, info)
			}
			if len(cache.items) == 0 {
				emptyKey := "conflict.filterEmpty"
				if s.fileStatusFilter == conflictFilterResolved && counts.resolved == 0 {
					emptyKey = "conflict.noResolved"
				}
				ui.Column().Key("conflict-sidebar-empty").Style(
					style.Width(style.Fill),
					style.Grow(1),
					style.MinHeight(0),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Dynamic(func() style.Attr { return style.Padding(c.Theme().Space(3)) }),
				).Children(func() {
					uikit.Text(a.tr.T(emptyKey)).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				})
				return
			}

			if s.fileViewMode == conflictFileViewTree {
				a.renderConflictFileTree(s, cache, selectedPath, activeAllDone, selectItem)
			} else {
				a.renderConflictFileFlat(s, cache, selectedPath, activeAllDone, selectItem)
			}
		})
	})
}

func (a *App) selectConflictSidebarItem(p *ProjectUIState, info conflictSidebarItem) {
	s := &p.ConflictUI
	if s.busy {
		s.sidebarSyncPending = true
		s.bump()
		return
	}
	if info.resolved {
		s.notice = a.tr.Tf("conflict.resolvedNotice", info.path)
		s.sidebarSyncPending = true
		s.bump()
		return
	}
	if info.fileIndex < 0 || info.fileIndex == s.selected {
		return
	}
	prev := s.selected
	a.loadConflictFile(p, info.fileIndex)
	if !s.fileLoading && s.selected == prev {
		s.sidebarSyncPending = true
		s.bump()
	}
}

func (a *App) renderConflictSidebarHeader(s *conflictUIState, headerLabel string) {
	c := ui.Current()
	ui.Row().Key("conflict-sidebar-header").Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Background(style.Palette.Background),
		style.Dynamic(func() style.Attr {
			t := c.Theme()
			return style.Of(style.Padding(t.Space(1.25), t.Space(2)), style.Gap(t.Space(1)))
		}),
	).Children(func() {
		uikit.Text(headerLabel).Style(style.FontWeight(style.Bold), style.FontSize(12), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
		modeBtn := func(key, tipKey string, icon *ui.SVG, mode conflictFileViewMode) {
			variant := uikit.ButtonGhost
			if s.fileViewMode == mode {
				variant = uikit.ButtonSecondary
			}
			uikit.Button("", variant).
				Key(key).
				Style(style.Width(24), style.Height(22), style.Padding(0), style.Align(style.Center), style.Justify(style.Center), style.Radius(4)).
				Label(a.tr.T(tipKey)).
				Tooltip(a.tr.T(tipKey)).
				Children(func() {
					uikit.Icon(icon).Style(style.Width(13), style.Height(13))
				}).
				OnClick(func() {
					if s.fileViewMode != mode {
						s.fileViewMode = mode
						s.sidebarSyncPending = true
						s.bump()
					}
				})
		}
		modeBtn("conflict-view-tree", "conflict.viewTree", icons.FolderTree(), conflictFileViewTree)
		modeBtn("conflict-view-flat", "conflict.viewFlat", icons.List(), conflictFileViewFlat)
	})
}

func (a *App) renderConflictSidebarFilters(s *conflictUIState) {
	c := ui.Current()
	ui.Column().Key("conflict-sidebar-filters").Style(
		style.Width(style.Fill),
		style.Background(style.Palette.Background),
		style.Dynamic(func() style.Attr {
			t := c.Theme()
			return style.Of(style.Padding(t.Space(1), t.Space(2)), style.Gap(t.Space(1)))
		}),
	).Children(func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Align(style.Center),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(0.75)) }),
		).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				uikit.TextInput(s.fileFilterSig, uikit.TextInputOptions{
					LeadingIcon: icons.Search(),
				}).Key("conflict-filter-input").
					Ref(&s.filterEl).
					Label(a.tr.T("conflict.filterPlaceholder")).
					Placeholder(a.tr.T("conflict.filterPlaceholder")).
					Style(style.Width(style.Fill))
			})
			ui.Show(func() bool { return s.fileFilterSig.Get() != "" }, func() {
				uikit.Button("", uikit.ButtonGhost).
					Key("conflict-filter-clear").
					Style(style.Width(22), style.Height(22), style.Padding(0), style.Align(style.Center), style.Justify(style.Center), style.Radius(4)).
					Label(a.tr.T("conflict.clearFilter")).
					Tooltip(a.tr.T("conflict.clearFilter")).
					Children(func() {
						uikit.Icon(icons.X()).Style(style.Width(12), style.Height(12), style.TextColor(style.Palette.TextMuted))
					}).
					OnClick(func() {
						s.fileFilter = ""
						s.fileFilterSig.Set("")
						s.sidebarSyncPending = true
						s.bump()
					})
			})
		})
		ui.DynamicOn(s.revSig.Get, func(_ uint64) {
			counts := s.ensureConflictSidebarCache().counts
			ui.Row().Key("conflict-status-filters").Style(
				style.Width(style.Fill),
				style.Wrap(true),
				style.Align(style.Center),
				style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(0.75)) }),
			).Children(func() {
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
					uikit.Button(st.label, variant).
						Key(st.key).
						Style(
							style.FontSize(11),
							style.Dynamic(func() style.Attr {
								t := c.Theme()
								return style.Padding(t.Space(0.3), t.Space(1.25))
							}),
						).
						OnClick(func() {
							if s.fileStatusFilter != filter {
								s.fileStatusFilter = filter
								s.sidebarSyncPending = true
								s.bump()
							}
						})
				}
			})
		})
	})
}

func findConflictOutlineRow(tree fileTreeData, open *ui.Set[string], target string) int {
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
			if tree.isDir(item) && open != nil && open.PeekHas(item) {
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
	tree := cache.tree
	openSet := ensureSet(&s.fileTreeOpen)
	selSig := ensureSignal(&s.selectedPathSig, selectedPath)
	if s.sidebarSyncPending {
		s.fileTreeRow = findConflictOutlineRow(tree, openSet, selectedPath)
		s.sidebarSyncPending = false
	}

	firstSel := true
	ui.Watch(selSig.Get, func(itemPath, _ string) {
		if firstSel {
			firstSel = false
			return
		}
		if itemPath == "" || tree.isDir(itemPath) {
			return
		}
		if info, ok := cache.byPath[itemPath]; ok {
			selectItem(info)
		}
	})

	conflictTree := ui.Tree(tree.roots, func(item string) string { return item }, tree.childrenOf, func(item string, _ ui.TreeRow) {
		if tree.isDir(item) {
			dc := cache.dirCounts[item]
			ui.Row().Style(
				style.Width(style.Fill),
				style.Padding(0, 4, 0, 0),
				style.Align(style.Center),
				style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
			).Children(func() {
				ui.DynamicOn(func() bool { return openSet.Has(item) }, func(isOpen bool) {
					folderIcon := icons.Folder()
					if isOpen {
						folderIcon = icons.FolderOpen()
					}
					uikit.Icon(folderIcon).Style(style.Width(13), style.Height(13), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
				})
				uikit.Text(tree.baseName(item)).Style(style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
				if dc[0] > 0 {
					uikit.Text(fmt.Sprintf("%d", dc[0])).Style(
						style.Font(func() string { return a.currentTheme().MonoFont.Family }),
						style.FontSize(11),
						style.FontWeight(style.Bold),
						style.TextColor(func() style.Color { return a.currentTheme().Conflict }),
						style.SingleLine(true),
						style.NoShrink(true),
					)
				} else if dc[1] > 0 {
					uikit.Icon(icons.Check()).Style(style.Width(12), style.Height(12), style.TextColor(func() style.Color { return a.currentTheme().Added }), style.NoShrink(true))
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
	}).Expanded(openSet).Select(selSig).RowHeight(24)
	conflictTree.Key("conflict-file-tree").
		Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
	ui.Effect(func() {
		conflictTree.SelectionColor(a.currentTheme().UI.Selection)
	})
}

func (a *App) renderConflictFileFlat(
	s *conflictUIState,
	cache *conflictSidebarCache,
	selectedPath string,
	activeAllDone bool,
	selectItem func(conflictSidebarItem),
) {
	items := cache.items
	selSig := ensureSignal(&s.selectedPathSig, selectedPath)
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

	firstSel := true
	ui.Watch(selSig.Get, func(itemPath, _ string) {
		if firstSel {
			firstSel = false
			return
		}
		if itemPath == "" {
			return
		}
		for _, it := range items {
			if strings.TrimPrefix(it.path, "/") == itemPath || it.path == itemPath {
				selectItem(it)
				return
			}
		}
	})

	ui.List(items, func(it conflictSidebarItem) string {
		return strings.TrimPrefix(it.path, "/")
	}, func(info conflictSidebarItem, _ ui.ListRow) {
		isActive := !info.resolved && strings.TrimPrefix(info.path, "/") == selectedPath
		isPendingSave := activeAllDone && !info.resolved && info.fileIndex >= 0 && info.fileIndex == s.selected && !s.fileLoading
		noEOL := isActive && s.doc != nil && s.doc.hasNoTrailingNewline
		a.renderConflictSidebarFileRow(info, true, isActive, isPendingSave, noEOL)
	}).Select(selSig).RowHeight(26).
		Key("conflict-file-flat").
		Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
}

func renderConflictTagPill(key, label string, fg, bg, border style.Color) {
	ui.Row().Key(key).Style(style.Padding(1, 5), style.Radius(4), style.Background(bg), style.BorderWidth(1), style.BorderColor(border), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		uikit.Text(label).Style(style.FontSize(10), style.FontWeight(style.Bold), style.TextColor(fg), style.SingleLine(true))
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

	row := ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(0, 6, 0, 2),
		style.Align(style.Center),
		style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(0.75)) }),
	).Tooltip(tip)
	row.Children(func() {
		ui.Row().Style(style.Width(14), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
			switch {
			case info.resolved:
				uikit.Icon(icons.Check()).Style(style.Width(12), style.Height(12), style.TextColor(func() style.Color { return a.currentTheme().Added }))
			case !info.manual || info.kind == jj.ConflictUnsupported:
				uikit.Icon(icons.TriangleAlert()).Style(style.Width(12), style.Height(12), style.TextColor(style.Palette.Warning))
			case info.kind == jj.ConflictModifyDelete:
				ui.Box().Style(style.Width(7), style.Height(7), style.Radius(4), style.Background(style.Palette.Warning))
			case info.kind == jj.ConflictMultiSided:
				ui.Box().Style(style.Width(7), style.Height(7), style.Radius(4), style.Background(func() style.Color { return a.conflictMultiSidedColor(c.Theme()) }))
			case info.kind == jj.ConflictAddAdd:
				ui.Box().Style(style.Width(7), style.Height(7), style.Radius(4), style.Background(style.Palette.Accent))
			case info.kind == jj.ConflictExecutableMode:
				ui.Box().Style(style.Width(7), style.Height(7), style.Radius(4), style.Background(style.Palette.Warning))
			default:
				ui.Box().Style(style.Width(7), style.Height(7), style.Radius(4), style.Background(func() style.Color { return a.currentTheme().Conflict }))
			}
		})
		nameAttrs := []style.Attr{style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(48)}
		if isActive {
			nameAttrs = append(nameAttrs, style.FontWeight(style.Bold))
		}
		if info.resolved {
			nameAttrs = append(nameAttrs, style.TextColor(style.Palette.TextMuted))
		}
		if showDir && dir != "." && dir != "" {
			nameAttrs = append(nameAttrs, style.Shrink(1))
			uikit.Text(base).Style(nameAttrs...)
			uikit.Text(dir + "/").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.Shrink(3), style.MinWidth(0))
		} else {
			nameAttrs = append(nameAttrs, style.Grow(1))
			uikit.Text(base).Style(nameAttrs...)
		}
		if !info.resolved {
			a.renderConflictSidebarBadges(info, noEOL && !pendingSave, pendingSave)
		}
		if pendingSave {
			uikit.Text(a.tr.T("conflict.pendingSave")).Style(style.FontSize(10.5), style.TextColor(style.Palette.Warning), style.SingleLine(true), style.NoShrink(true))
		}
	})
}

func (a *App) renderConflictSidebarBadges(info conflictSidebarItem, noEOL, pendingSave bool) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	prefix := "conflict-sb-badge-" + info.path
	primaryShown := true
	switch {
	case !info.manual || info.kind == jj.ConflictUnsupported:
		renderConflictTagPill(prefix+"-unsup", a.tr.T("conflict.badgeUnsupported"), t.Danger, t.Danger.Alpha(0.14), t.Danger.Alpha(0.4))
	case info.kind == jj.ConflictModifyDelete:
		renderConflictTagPill(prefix+"-moddel", a.tr.T("conflict.badgeModDel"), t.Warning, t.Warning.Alpha(0.16), t.Warning.Alpha(0.45))
	case info.kind == jj.ConflictAddAdd:
		renderConflictTagPill(prefix+"-addadd", a.tr.T("conflict.badgeAddAdd"), t.Accent, t.Accent.Alpha(0.14), t.Accent.Alpha(0.4))
	case info.kind == jj.ConflictMultiSided:
		n := info.addedCount
		if n < 3 {
			n = 3
		}
		col := a.conflictMultiSidedColor(t)
		renderConflictTagPill(prefix+"-multi", a.tr.Tf("conflict.badgeMultiSided", n), col, col.Alpha(0.15), col.Alpha(0.45))
	case info.kind == jj.ConflictExecutableMode:
		renderConflictTagPill(prefix+"-exec", a.tr.T("conflict.badgeExec"), t.Warning, t.Warning.Alpha(0.16), t.Warning.Alpha(0.45))
	default:
		primaryShown = false
	}
	if !pendingSave && info.hasExecMismatch && info.kind != jj.ConflictExecutableMode && info.manual {
		renderConflictTagPill(prefix+"-execm", a.tr.T("conflict.badgeExec"), t.Warning, t.Warning.Alpha(0.12), t.Warning.Alpha(0.35))
	}
	if noEOL && !(primaryShown && info.hasExecMismatch) {
		renderConflictTagPill(prefix+"-noeol", a.tr.T("conflict.badgeNoEOL"), t.TextMuted, t.TextMuted.Alpha(0.14), t.TextMuted.Alpha(0.35))
	}
}
