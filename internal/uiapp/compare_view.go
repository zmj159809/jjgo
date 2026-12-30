package uiapp

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/uiapp/query"
	"jjgo/internal/uikit"
	"jjgo/internal/uikit/command"
)

type comparePickerBuilder struct {
	items       []command.Item
	lookup      map[string]string
	revByCommit map[string]jj.Revision
}

func (b *comparePickerBuilder) add(item command.Item, target string) {
	if _, exists := b.lookup[item.ID]; exists {
		return
	}
	b.lookup[item.ID] = target
	b.items = append(b.items, item)
}

func (b *comparePickerBuilder) lookupRev(commitID string) (jj.Revision, bool) {
	if commitID == "" {
		return jj.Revision{}, false
	}
	r, ok := b.revByCommit[commitID]
	return r, ok
}

func (a *App) ensureCompareAllRevisions(p *ProjectUIState) {
	if p == nil || p.Project == nil || p.OpID == "" {
		return
	}
	if p.CompareAllRevsOpID == p.OpID && (p.CompareAllRevsLoading || len(p.CompareAllRevs) > 0) {
		return
	}
	p.CompareAllRevsGen++
	gen := p.CompareAllRevsGen
	opID := p.OpID
	client := p.Project.Client
	id, ctx := p.ID, p.bgContext()
	limit := max(a.cfg.LogLimit*4, 1000)
	p.CompareAllRevsLoading = true
	p.CompareAllRevsErr = ""
	p.CompareAllRevsOpID = opID

	a.goBG(func() {
		revs, err := client.LogLite(ctx, opID, "all()", limit)
		a.postUI(func() {
			if a.projects[id] != p || gen != p.CompareAllRevsGen {
				return
			}
			p.CompareAllRevsLoading = false
			if err != nil {
				p.CompareAllRevsErr = err.Error()
				p.CompareAllRevsOpID = ""
				return
			}
			p.CompareAllRevs = revs
		})
	})
}

func (a *App) openCompare(p *ProjectUIState, fromRev, toRev string) {
	if p == nil {
		return
	}
	p.ActiveView = ViewCompare
	a.ensureCompareAllRevisions(p)
	a.runCompare(p, fromRev, toRev)
}

func (a *App) runCompare(p *ProjectUIState, fromRev, toRev string) {
	if p == nil {
		return
	}
	// 1. 规范化输入表达式并重置对比结果与缓存状态。
	fromRev = strings.TrimSpace(fromRev)
	toRev = strings.TrimSpace(toRev)
	gen, fromMeta, toMeta := resetCompareState(p, fromRev, toRev)

	// 2. 任一端点为空或项目未就绪时提前返回。
	if fromRev == "" || toRev == "" || p.Project == nil || p.OpID == "" {
		p.CompareSelectedFile = ""
		return
	}
	p.CompareLoading = true
	client := p.Project.Client
	opID := p.OpID
	ctx := p.bgContext()

	// 3. 后台查询区间差异文件清单并补全缺失的端点修订元数据。
	a.goBG(func() {
		files, resolvedFrom, resolvedTo, err := fetchCompareRange(ctx, client, opID, fromRev, toRev, fromMeta, toMeta)
		// 4. 回到主线程校验代际与 opID 后应用结果并选中目标文件。
		a.postUI(func() {
			a.applyCompareRangeResult(p, gen, opID, fromRev, toRev, files, resolvedFrom, resolvedTo, err)
		})
	})
}

func resetCompareState(p *ProjectUIState, fromRev, toRev string) (uint64, *jj.Revision, *jj.Revision) {
	p.CompareGen++
	fromMeta := p.findRevisionByExpr(fromRev)
	toMeta := p.findRevisionByExpr(toRev)
	p.CompareFromRev = fromRev
	p.CompareToRev = toRev
	p.CompareFromInput = formatCompareInput(fromRev, fromMeta)
	p.CompareToInput = formatCompareInput(toRev, toMeta)
	p.CompareFromMeta = fromMeta
	p.CompareToMeta = toMeta
	p.clearLoadedDiff()
	p.Preview.resetContent()
	p.CompareFiles = nil
	p.CompareFileTreeData = buildFileTree(nil)
	p.CompareFileSelectedRow = -1
	p.CompareLoading = false
	p.CompareErr = ""
	return p.CompareGen, fromMeta, toMeta
}

func fetchCompareRange(
	ctx context.Context,
	client *jj.Client,
	opID, fromRev, toRev string,
	fromMeta, toMeta *jj.Revision,
) ([]jj.ChangedFile, *jj.Revision, *jj.Revision, error) {
	files, err := client.DiffRangeFiles(ctx, opID, fromRev, toRev)
	if err != nil {
		return nil, fromMeta, toMeta, err
	}
	if fromMeta == nil {
		if revs, lerr := client.LogLite(ctx, opID, fromRev, 1); lerr == nil && len(revs) > 0 {
			r := revs[0]
			fromMeta = &r
		}
	}
	if toMeta == nil {
		if revs, lerr := client.LogLite(ctx, opID, toRev, 1); lerr == nil && len(revs) > 0 {
			r := revs[0]
			toMeta = &r
		}
	}
	return files, fromMeta, toMeta, nil
}

func (a *App) applyCompareRangeResult(
	p *ProjectUIState,
	gen uint64,
	opID, fromRev, toRev string,
	files []jj.ChangedFile,
	fromMeta, toMeta *jj.Revision,
	err error,
) {
	if a.isProjectClosed(p) || gen != p.CompareGen || opID != p.OpID {
		return
	}
	p.CompareLoading = false
	if err != nil {
		p.CompareErr = err.Error()
		p.CompareFromMeta = nil
		p.CompareToMeta = nil
		p.CompareFiles = nil
		p.CompareFileTreeData = buildFileTree(nil)
		p.CompareSelectedFile = ""
		p.clearLoadedDiff()
		p.Preview.resetContent()
		return
	}
	p.CompareFromMeta = fromMeta
	p.CompareToMeta = toMeta
	if strings.TrimSpace(p.CompareFromInput) == fromRev {
		p.CompareFromInput = formatCompareInput(fromRev, fromMeta)
	}
	if strings.TrimSpace(p.CompareToInput) == toRev {
		p.CompareToInput = formatCompareInput(toRev, toMeta)
	}
	p.CompareFiles = files
	p.CompareFileTreeData = buildFileTree(files)
	openAllTreeDirs(&p.CompareFileTree, p.CompareFileTreeData)
	p.CompareFileSelectedRow = -1

	if len(files) == 0 {
		p.CompareSelectedFile = ""
		p.clearLoadedDiff()
		p.Preview.resetContent()
		return
	}
	target := p.CompareSelectedFile
	found := false
	for _, f := range files {
		if f.Path == target {
			found = true
			break
		}
	}
	if !found {
		target = files[0].Path
	}
	p.CompareSelectedFile = target
	a.selectOutlinePath(&p.CompareFileTree, &p.CompareFileSelectedRow, target)
	a.loadCompareFile(p, fromRev, toRev, target, false)
}

func (p *ProjectUIState) filteredCompareFileTree() (fileTreeData, int) {
	query := strings.ToLower(strings.TrimSpace(p.CompareFileFilter))
	status := p.CompareFileStatus
	if query == "" && status == "" {
		return p.CompareFileTreeData, len(p.CompareFiles)
	}
	ck := &p.compareFilterKey
	if ck.valid && len(ck.source) == len(p.CompareFiles) &&
		(len(p.CompareFiles) == 0 || &ck.source[0] == &p.CompareFiles[0]) &&
		ck.query == query && ck.status == status {
		return p.CompareFilteredTree, ck.matches
	}
	filtered := make([]jj.ChangedFile, 0, len(p.CompareFiles))
	for _, f := range p.CompareFiles {
		if status != "" {
			if status == "R" {
				if f.Status != jj.FileRenamed && f.Status != jj.FileCopied {
					continue
				}
			} else if string(f.Status) != status {
				continue
			}
		}
		if query != "" && !strings.Contains(strings.ToLower(f.Path), query) && !strings.Contains(strings.ToLower(f.OldPath), query) {
			continue
		}
		filtered = append(filtered, f)
	}
	tree := buildFileTree(filtered)
	openAllTreeDirs(&p.CompareFileTree, tree)
	p.CompareFilteredTree = tree
	*ck = compareFilterCacheKey{
		valid:   true,
		source:  p.CompareFiles,
		query:   query,
		status:  status,
		matches: len(filtered),
	}
	return tree, len(filtered)
}

func (a *App) loadCompareFile(p *ProjectUIState, fromRev, toRev, filePath string, force bool) {
	a.loadRangeSingleFileDiff(p, fromRev, toRev, filePath, force)
	a.updatePreviewTarget(p, fromRev, toRev, filePath, force)
}

func (p *ProjectUIState) findCompareRevisionByCommitID(commitID string) *jj.Revision {
	if p == nil || commitID == "" {
		return nil
	}
	if rev := p.findRevisionByCommitID(commitID); rev != nil {
		cp := *rev
		return &cp
	}
	if p.WorkingCopy != nil && p.WorkingCopy.CommitID == commitID {
		cp := *p.WorkingCopy
		return &cp
	}
	for i := range p.Divergent {
		if p.Divergent[i].CommitID == commitID {
			cp := p.Divergent[i]
			return &cp
		}
	}
	for i := range p.CompareAllRevs {
		if p.CompareAllRevs[i].CommitID == commitID {
			cp := p.CompareAllRevs[i]
			return &cp
		}
	}
	return nil
}

func (p *ProjectUIState) findRevisionByExpr(expr string) *jj.Revision {
	if p == nil {
		return nil
	}
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil
	}
	if rev := p.findCompareRevisionByCommitID(expr); rev != nil {
		return rev
	}
	if expr == "@" && p.WorkingCopy != nil {
		r := *p.WorkingCopy
		return &r
	}
	if expr == "@-" && p.WorkingCopy != nil && len(p.WorkingCopy.Parents) == 1 {
		if rev := p.findCompareRevisionByCommitID(p.WorkingCopy.Parents[0]); rev != nil {
			return rev
		}
	}
	for _, bm := range p.localBookmarks() {
		if bm.Name == expr && bm.TargetCommitID != "" {
			if rev := p.findCompareRevisionByCommitID(bm.TargetCommitID); rev != nil {
				return rev
			}
		}
	}
	source := p.Revisions
	if len(p.CompareAllRevs) > 0 {
		source = p.CompareAllRevs
	}
	var match *jj.Revision
	for i := range source {
		r := source[i]
		if r.ChangeID == expr || r.DisplayChangeID() == expr {
			if match != nil && match.CommitID != r.CommitID {
				return nil
			}
			cp := r
			match = &cp
		}
	}
	return match
}

func (p *ProjectUIState) displayChangeIDForRev(expr string) string {
	if p == nil {
		return ""
	}
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return ""
	}
	if expr == p.CompareFromRev && p.CompareFromMeta != nil {
		return p.CompareFromMeta.DisplayChangeID()
	}
	if expr == p.CompareToRev && p.CompareToMeta != nil {
		return p.CompareToMeta.DisplayChangeID()
	}
	if rev := p.findRevisionByExpr(expr); rev != nil {
		return rev.DisplayChangeID()
	}
	return ""
}

func (a *App) renderCompareView(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	services := c.Services()
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("compare-view").Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(t.Space(2))).Children(func() {
		// 1. 渲染源/目标修订对比控制栏。
		a.renderCompareControlBar(p)

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if p.CompareFromRev == "" || p.CompareToRev == "" {
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(panelRadius)).Children(func() {
				uikit.Text(a.tr.T("compare.select_prompt")).TextColor(s.Palette.TextMuted)
			})
			return
		}

		// 2. 渲染端点修订摘要栏（存在任一端点元数据时）。
		fromMeta := p.CompareFromMeta
		if fromMeta == nil {
			fromMeta = p.findRevisionByExpr(p.CompareFromRev)
		}
		toMeta := p.CompareToMeta
		if toMeta == nil {
			toMeta = p.findRevisionByExpr(p.CompareToRev)
		}
		if fromMeta != nil || toMeta != nil {
			a.renderCompareRevisionBar(services, p.CompareFromRev, p.CompareToRev, fromMeta, toMeta)
		}

		// 3. 渲染左侧文件筛选/树面板与右侧差异预览面板。
		// TODO(mygo 1.0): ui.SplitPercent takes a signal in 1.0, not a pointer: keep p.CompareSplitRatio in a *ui.Signal and pass it
		// TODO(mygo 1.0): SplitReset is a split's .Reset in 1.0, called before Style
		ui.SplitPercent(&p.CompareSplitRatio, func() {
			a.renderCompareFilesPane(p)
		}, func() {
			a.renderPreviewPane(p, p.CompareFromRev, p.CompareToRev, p.CompareSelectedFile, true)
		}).Key("compare-main-split").
			SplitReset(34).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
	})
}

func (a *App) renderCompareControlBar(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(2)), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true), s.Background(s.Palette.
		Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Radius(panelRadius)).Children(func() {
		uikit.Icon(icons.ArrowLeftRight()).Size(15, 15).TextColor(a.theme.SelectedAccent)
		uikit.Text(a.tr.T("compare.from")).Bold().FontSize(12)
		a.renderCompareRevCombobox(p, "cmp-from-wrap", &p.CompareFromInput, a.tr.T("compare.from_placeholder"),
			"cmp-pick-from", a.tr.T("compare.pick_from"),
			&p.CompareFromPickerOpen, &p.CompareToPickerOpen, &p.CompareFromPickerState, func(rev string) {
				toTarget := resolveCompareSubmitExpr(p.CompareToInput, p.CompareToRev, p.CompareToMeta)
				a.runCompare(p, rev, toTarget)
			})

		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		if uikit.Button(c.Key("cmp-swap-btn"), a.tr.T("compare.swap"), uikit.ButtonOutline).
			Padding(t.Space(0.75), t.Space(1.75)).Clicked() {
			fromTarget := resolveCompareSubmitExpr(p.CompareFromInput, p.CompareFromRev, p.CompareFromMeta)
			toTarget := resolveCompareSubmitExpr(p.CompareToInput, p.CompareToRev, p.CompareToMeta)
			a.runCompare(p, toTarget, fromTarget)
		}

		uikit.Text(a.tr.T("compare.to")).Bold().FontSize(12)
		a.renderCompareRevCombobox(p, "cmp-to-wrap", &p.CompareToInput, a.tr.T("compare.to_placeholder"),
			"cmp-pick-to", a.tr.T("compare.pick_to"),
			&p.CompareToPickerOpen, &p.CompareFromPickerOpen, &p.CompareToPickerState, func(rev string) {
				fromTarget := resolveCompareSubmitExpr(p.CompareFromInput, p.CompareFromRev, p.CompareFromMeta)
				a.runCompare(p, fromTarget, rev)
			})

		if uikit.Button(c.Key("cmp-run-btn"), a.tr.T("compare.run"), uikit.ButtonPrimary).
			Padding(t.Space(0.75), t.Space(2)).
			Disabled(strings.TrimSpace(p.CompareFromInput) == "" || strings.TrimSpace(p.CompareToInput) == "" || p.CompareLoading).
			Clicked() {
			fromTarget := resolveCompareSubmitExpr(p.CompareFromInput, p.CompareFromRev, p.CompareFromMeta)
			toTarget := resolveCompareSubmitExpr(p.CompareToInput, p.CompareToRev, p.CompareToMeta)
			a.runCompare(p, fromTarget, toTarget)
		}
	})
}

func (a *App) renderCompareFilesPane(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	ui.Column().Key("compare-files-pane").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(panelRadius), s.Overflow(s.Clip)).Children(func() {
		treeData, matchCount := p.filteredCompareFileTree()
		headerLabel := a.tr.Tf("compare.files_header", len(p.CompareFiles))
		if strings.TrimSpace(p.CompareFileFilter) != "" || p.CompareFileStatus != "" {
			headerLabel = a.tr.Tf("compare.files_header_filtered", matchCount, len(p.CompareFiles))
		}
		// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(1.5), t.Space(2.5)), s.Background(s.Palette.Background), s.Align(s.Center)).Children(func() {
			uikit.Text(headerLabel).Bold().FontSize(12)
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(p.CompareFiles) > 0 {
			// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Key("compare-files-filter-bar").Style(s.Width(s.Fill), s.Padding(t.Space(1), t.Space(2)), s.Gap(t.Space(1)), s.Background(s.Palette.Background)).Children(func() {
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				uikit.TextBox(c.Key("compare-file-filter-input"), &p.CompareFileFilter, uikit.TextBoxOptions{
					LeadingIcon: icons.Search(),
				}).Bind(&a.compareFilterHandle).Placeholder(a.tr.T("compare.filter_placeholder")).FillWidth()
				// TODO(mygo 1.0): .Gap(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(0.75)), s.Wrap(true), s.Align(s.Center)).Children(func() {
					for _, st := range []struct {
						code  string
						label string
					}{
						{"", a.tr.T("compare.status.all")},
						{"M", "M"},
						{"A", "A"},
						{"D", "D"},
						{"R", "R/C"},
					} {
						variant := uikit.ButtonGhost
						if p.CompareFileStatus == st.code {
							variant = uikit.ButtonSecondary
						}
						code := st.code
						uikit.Button(c.Key("cmp-st-"+st.code), st.label, variant).
							Padding(t.Space(0.3), t.Space(1.25)).FontSize(11).
							OnClick(func() {
								p.CompareFileStatus = code
								p.CompareFileSelectedRow = -1
							})
					}
				})
			})
		}
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case p.CompareLoading:
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				uikit.Text(a.tr.T("status.loading")).TextColor(s.Palette.TextMuted)
			})
		case p.CompareErr != "":
			// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Padding(t.Space(3))).Children(func() {
				uikit.Text(p.CompareErr).TextColor(s.Palette.Danger)
			})
		case len(p.CompareFiles) == 0:
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				uikit.Text(a.tr.T("compare.empty")).TextColor(s.Palette.TextMuted)
			})
		case matchCount == 0:
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				uikit.Text(a.tr.T("compare.filter_empty")).TextColor(s.Palette.TextMuted)
			})
		default:
			a.renderChangedFileTree(&p.CompareFileTree, &p.CompareFileSelectedRow, treeData, nil, func(path string) {
				p.CompareSelectedFile = path
				a.loadCompareFile(p, p.CompareFromRev, p.CompareToRev, path, false)
			})
		}
	})
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
func (a *App) renderCompareRevisionBar(services ui.Services, fromExpr, toExpr string, fromMeta, toMeta *jj.Revision) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Padding(t.Space(1.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("compare-rev-summary").Style(s.Width(s.Fill), s.Padding(t.Space(1.25), t.Space(2)), s.Gap(t.Space(2)), s.Align(s.Center), s.Background(s.Palette.
		Surface), s.BorderWidth(1), s.BorderColor(a.theme.SubtleBorder), s.Radius(panelRadius)).Children(func() {
		a.renderCompareRevBadge(services, "cmp-from-meta", a.tr.T("compare.from"), fromMeta, fromExpr)
		uikit.Icon(icons.ArrowRight()).Size(14, 14).TextColor(s.Palette.TextMuted)
		a.renderCompareRevBadge(services, "cmp-to-meta", a.tr.T("compare.to"), toMeta, toExpr)
	})
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
func (a *App) renderCompareRevBadge(services ui.Services, key, roleLabel string, rev *jj.Revision, fallbackExpr string) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key(key).Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1)), s.Align(s.Center)).Children(func() {
		uikit.Text(roleLabel).FontSize(11.5).TextColor(s.Palette.TextMuted).SingleLine()
		if rev == nil {
			uikit.Text(fallbackExpr).Font(a.theme.MonoFont.Family).FontSize(12).
				TextColor(s.Palette.TextMuted).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			return
		}
		changeID := rev.DisplayChangeID()
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		uikit.Badge(c.Key(key+"-change"), changeID, uikit.BadgeOptions{
			Tone: uikit.BadgeAccent,
		})
		copyBtn := uikit.Button(c.Key(key+"-copy"), "", uikit.ButtonGhost).
			Size(20, 20).Padding(0).Center().Radius(4).
			Label(a.tr.T("detail.copy_change") + " " + roleLabel).
			Tooltip(a.tr.T("detail.copy_change")).
			Children(func() {
				uikit.Icon(icons.Copy()).Size(11, 11).TextColor(s.Palette.TextMuted)
			})
		if copyBtn.Clicked() {
			services.WriteClipboard(changeID)
			a.pushToast(uikit.ToastSuccess, a.tr.T("toast.copied"))
		}
		summary := rev.Summary()
		if summary == "" {
			if rev.Root {
				summary = "(root)"
			} else {
				summary = a.tr.T("log.no_description")
			}
		}
		uikit.Text(summary).FontSize(12).TextColor(s.Palette.TextMuted).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
	})
}

func (a *App) renderCompareRevCombobox(p *ProjectUIState, wrapKey string, value *string, placeholder, pickerKey, pickerLabel string, open, otherOpen *bool, state *command.State, onPick func(string)) {
	c := ui.Current()
	t := c.Theme()
	var inp ui.Element
	// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	wrap := ui.Row().Key(wrapKey).Style(s.Width(228), s.Align(s.Center), s.Padding(0, t.Space(1), 0, t.Space(2.5)), s.Gap(t.Space(1)), s.Radius(t.Radius), s.Background(s.Palette.
		Background), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border))
	wrap.Children(func() {
		// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		inp = ui.TextInputBase(value).
			Placeholder(placeholder).Key("input").
			Style(s.Grow(1), s.MinWidth(0), s.Padding(t.Space(1.5), 0)).
			FocusRing(false)
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		btn := uikit.Button(c.Key(pickerKey), "", uikit.ButtonGhost).
			Size(24, 24).Padding(0).Center().Radius(max(t.Radius-4, 4)).
			Label(pickerLabel).
			Tooltip(pickerLabel).
			Children(func() {
				uikit.Icon(icons.ChevronDown()).Size(13, 13).TextColor(s.Palette.TextMuted)
			})
		if btn.Clicked() {
			*open = !*open
			if *open {
				if otherOpen != nil {
					*otherOpen = false
				}
				state.Query = ""
				state.Focus()
				a.ensureCompareAllRevisions(p)
			}
		}
	})
	if inp.Focused() || (open != nil && *open) {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		wrap.Border(1.5, s.Palette.Focus)
	}
	inp.OnSubmit(func() {
		fromTarget := resolveCompareSubmitExpr(p.CompareFromInput, p.CompareFromRev, p.CompareFromMeta)
		toTarget := resolveCompareSubmitExpr(p.CompareToInput, p.CompareToRev, p.CompareToMeta)
		a.runCompare(p, fromTarget, toTarget)
	})
	uikit.Popover(c.Key(pickerKey+"-popover"), wrap, open, func(panel ui.Element) {
		// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Width(460).Height(380).Padding(0).Gap(0).Clip()
		items, lookup := a.buildComparePickerItems(p)
		command.CommandView(c.Key(pickerKey+"-cmd"), state, items, command.Options{
			SearchLabel: a.tr.T("compare.picker_search"),
			Placeholder: a.tr.T("compare.picker_placeholder"),
			Loading:     p.CompareAllRevsLoading && len(p.CompareAllRevs) == 0,
			Error:       p.CompareAllRevsErr,
			LoadingText: a.tr.T("status.loading"),
			EmptyText:   a.tr.T("compare.picker_empty"),
			OnActivate: func(id string) {
				*open = false
				if rev, ok := lookup[id]; ok {
					onPick(rev)
				}
			},
		})
	})
}

func (a *App) buildComparePickerItems(p *ProjectUIState) ([]command.Item, map[string]string) {
	// 1. 构造缓存键；命中时直接复用已构建的选项与映射表。
	wcCommit := ""
	if p.WorkingCopy != nil {
		wcCommit = p.WorkingCopy.CommitID
	}
	cacheKey := comparePickerCacheKey{
		opID:     p.OpID,
		revs:     len(p.Revisions),
		allRevs:  len(p.CompareAllRevs),
		bms:      len(p.Bookmarks),
		tags:     len(p.Tags),
		hideGit:  a.cfg.HideGitTrackingRefs,
		locale:   a.tr.Locale(),
		wcCommit: wcCommit,
	}
	if p.comparePickerItems != nil && p.comparePickerKey == cacheKey {
		return p.comparePickerItems, p.comparePickerLookup
	}

	// 2. 构建 commitID 索引与去重构建器。
	b := comparePickerBuilder{
		items:       make([]command.Item, 0, len(p.CompareAllRevs)+len(p.Bookmarks)+len(p.Tags)+2),
		lookup:      make(map[string]string),
		revByCommit: indexComparePickerRevisions(p),
	}

	// 3. 依次填充快捷符号、书签、标签与修订列表条目。
	a.appendCompareQuickItems(p, &b)
	a.appendCompareBookmarkItems(p, &b)
	a.appendCompareTagItems(p, &b)
	a.appendCompareRevisionItems(p, &b)

	// 4. 写回缓存并返回结果。
	p.comparePickerKey = cacheKey
	p.comparePickerItems = b.items
	p.comparePickerLookup = b.lookup
	return b.items, b.lookup
}

func indexComparePickerRevisions(p *ProjectUIState) map[string]jj.Revision {
	revByCommit := make(map[string]jj.Revision, len(p.CompareAllRevs)+len(p.Revisions)+len(p.Divergent))
	for _, r := range p.CompareAllRevs {
		revByCommit[r.CommitID] = r
	}
	for _, r := range p.Divergent {
		revByCommit[r.CommitID] = r
	}
	for _, r := range p.Revisions {
		revByCommit[r.CommitID] = r
	}
	return revByCommit
}

func (a *App) appendCompareQuickItems(p *ProjectUIState, b *comparePickerBuilder) {
	quickGroup := a.tr.T("compare.picker_group.quick")
	wcTitle := "@ (Working Copy)"
	var wcDesc, wcShortcut string
	wcKeywords := []string{"@", "working", "copy"}
	if p.WorkingCopy != nil {
		wc := p.WorkingCopy
		wcTitle = fmt.Sprintf("@ — %s (Working Copy)", wc.DisplayChangeID())
		wcDesc = wc.Summary()
		wcShortcut = wc.DisplayChangeID()
		wcKeywords = append(wcKeywords, wc.ChangeID, wc.DisplayChangeID(), wc.CommitID, wc.ShortCommitID(), wc.Description)
	}
	b.add(command.Item{
		ID:          "sym:@",
		Title:       wcTitle,
		Description: wcDesc,
		Group:       quickGroup,
		Shortcut:    wcShortcut,
		Icon:        icons.GitBranch(),
		Keywords:    wcKeywords,
	}, "@")

	if p.WorkingCopy == nil {
		return
	}
	parentTitle := "@- (Parent of @)"
	var parentDesc, parentShortcut string
	parentKeywords := []string{"@-", "parent"}
	if parent := p.findRevisionByExpr("@-"); parent != nil {
		parentTitle = fmt.Sprintf("@- — %s (Parent of @)", parent.DisplayChangeID())
		parentDesc = parent.Summary()
		parentShortcut = parent.DisplayChangeID()
		parentKeywords = append(parentKeywords, parent.ChangeID, parent.DisplayChangeID(), parent.CommitID, parent.ShortCommitID(), parent.Description)
	}
	b.add(command.Item{
		ID:          "sym:@-",
		Title:       parentTitle,
		Description: parentDesc,
		Group:       quickGroup,
		Shortcut:    parentShortcut,
		Icon:        icons.GitBranch(),
		Keywords:    parentKeywords,
	}, "@-")
}

func (a *App) appendCompareBookmarkItems(p *ProjectUIState, b *comparePickerBuilder) {
	bmGroup := a.tr.T("compare.picker_group.bookmarks")
	appendOne := func(bm jj.Bookmark, icon *ui.SVG) {
		if !bm.Present && bm.TargetCommitID == "" {
			return
		}
		full := bm.FullName()
		targetExpr := bm.TargetCommitID
		if targetExpr == "" {
			targetExpr = full
		}
		var desc, shortcut string
		keywords := []string{bm.Name, full, bm.Remote, bm.TargetCommitID}
		if rev, ok := b.lookupRev(bm.TargetCommitID); ok {
			shortcut = rev.DisplayChangeID()
			desc = rev.Summary()
			keywords = append(keywords, rev.ChangeID, rev.DisplayChangeID(), rev.ShortCommitID(), rev.Description)
		}
		b.add(command.Item{
			ID:          "bm:" + full,
			Title:       full,
			Description: desc,
			Group:       bmGroup,
			Shortcut:    shortcut,
			Icon:        icon,
			Keywords:    keywords,
		}, targetExpr)
	}
	for _, bm := range p.localBookmarks() {
		appendOne(bm, icons.Bookmark())
	}
	for _, bm := range p.visibleRemoteBookmarks(a.cfg.HideGitTrackingRefs) {
		appendOne(bm, icons.Globe())
	}
}

func (a *App) appendCompareTagItems(p *ProjectUIState, b *comparePickerBuilder) {
	tagGroup := a.tr.T("compare.picker_group.tags")
	for _, tg := range p.visibleTags(a.cfg.HideGitTrackingRefs) {
		if !tg.Present && tg.TargetCommitID == "" {
			continue
		}
		full := tg.FullName()
		targetExpr := tg.TargetCommitID
		if targetExpr == "" {
			targetExpr = tg.Name
		}
		var desc, shortcut string
		keywords := []string{tg.Name, full, tg.TargetCommitID}
		if rev, ok := b.lookupRev(tg.TargetCommitID); ok {
			shortcut = rev.DisplayChangeID()
			desc = rev.Summary()
			keywords = append(keywords, rev.ChangeID, rev.DisplayChangeID(), rev.ShortCommitID(), rev.Description)
		}
		b.add(command.Item{
			ID:          "tag:" + full,
			Title:       full,
			Description: desc,
			Group:       tagGroup,
			Shortcut:    shortcut,
			Icon:        icons.Tag(),
			Keywords:    keywords,
		}, targetExpr)
	}
}

func (a *App) appendCompareRevisionItems(p *ProjectUIState, b *comparePickerBuilder) {
	revs := p.CompareAllRevs
	if len(revs) == 0 {
		revs = p.Revisions
	}
	revGroup := a.tr.Tf("compare.picker_group.revisions", len(revs))
	for _, rev := range revs {
		summary := rev.Summary()
		if summary == "" {
			if rev.Root {
				summary = "(root)"
			} else {
				summary = a.tr.T("log.no_description")
			}
		}
		var descParts []string
		for _, bm := range rev.LocalBookmarks {
			descParts = append(descParts, bm)
		}
		for _, rbm := range rev.RemoteBookmarks {
			if a.cfg.HideGitTrackingRefs && isGitTrackingRef(rbm) {
				continue
			}
			descParts = append(descParts, rbm)
		}
		for _, tg := range rev.Tags {
			if a.cfg.HideGitTrackingRefs && isGitTrackingRef(tg) {
				continue
			}
			descParts = append(descParts, tg)
		}
		if rev.AuthorName != "" {
			descParts = append(descParts, rev.AuthorName)
		} else if rev.AuthorEmail != "" {
			descParts = append(descParts, rev.AuthorEmail)
		}
		if t := query.ShortTime(rev.AuthorTime); t != "" {
			descParts = append(descParts, t)
		}

		icon := icons.GitBranch()
		if rev.Immutable || rev.Root {
			icon = icons.Lock()
		}
		keywords := make([]string, 0, 8+len(rev.LocalBookmarks)+len(rev.RemoteBookmarks)+len(rev.Tags))
		keywords = append(keywords, rev.ChangeID, rev.DisplayChangeID(), rev.CommitID, rev.ShortCommitID(), rev.Description, rev.AuthorName, rev.AuthorEmail)
		keywords = append(keywords, rev.LocalBookmarks...)
		keywords = append(keywords, rev.RemoteBookmarks...)
		keywords = append(keywords, rev.Tags...)

		b.add(command.Item{
			ID:          "rev:" + rev.CommitID,
			Title:       fmt.Sprintf("%s  %s", rev.DisplayChangeID(), summary),
			Description: strings.Join(descParts, " · "),
			Group:       revGroup,
			Shortcut:    rev.DisplayChangeID(),
			Icon:        icon,
			Keywords:    keywords,
		}, rev.CommitID)
	}
}

func formatCompareInput(revExpr string, meta *jj.Revision) string {
	revExpr = strings.TrimSpace(revExpr)
	if meta != nil && (revExpr == meta.CommitID || (len(revExpr) >= 12 && strings.HasPrefix(meta.CommitID, revExpr))) {
		if cid := meta.DisplayChangeID(); cid != "" {
			return cid
		}
	}
	return revExpr
}

func resolveCompareSubmitExpr(input, currentRev string, meta *jj.Revision) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return ""
	}
	if meta != nil && currentRev != "" && input == meta.DisplayChangeID() {
		return currentRev
	}
	return input
}
