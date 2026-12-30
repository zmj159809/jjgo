package uiapp

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/uikit"

	"jjgo/internal/jj"
	"jjgo/internal/uiapp/diffmodel"
)

type diffAnnotationFields struct {
	ShowChangeID bool
	ShowAuthor   bool
	ShowTime     bool
}

func (f diffAnnotationFields) enabledCount() int {
	n := 0
	if f.ShowChangeID {
		n++
	}
	if f.ShowAuthor {
		n++
	}
	if f.ShowTime {
		n++
	}
	return n
}

func (a *App) annotateFields() diffAnnotationFields {
	f := diffAnnotationFields{
		ShowChangeID: a.cfg.AnnotateShowChangeID,
		ShowAuthor:   a.cfg.AnnotateShowAuthor,
		ShowTime:     a.cfg.AnnotateShowTime,
	}
	if f.enabledCount() == 0 {
		f.ShowChangeID = true
	}
	return f
}

type diffAnnotationSource struct {
	opID, beforeRev, afterRev string
	patch                     editor.FilePatch
}

type diffAnnotationState struct {
	source         diffAnnotationSource
	cancel         context.CancelFunc
	request        uint64
	shown, loading bool
	mergedParent   bool
	err            error
	lines          diffAnnotationLines
	oldByLine      map[int]jj.FileAnnotation
	newByLine      map[int]jj.FileAnnotation
	widths         annotationWidths
	splitWidths    splitAnnotationWidths
}

type annotationWidths struct {
	fields              diffAnnotationFields
	before, after, both float32
	valid               bool
}

type splitAnnotationWidths struct {
	fields        diffAnnotationFields
	fullFile      bool
	before, after float32
	valid         bool
}

func (s *diffAnnotationState) columnWidths(fields diffAnnotationFields) annotationWidths {
	if !s.widths.valid || s.widths.fields != fields {
		s.widths = annotationWidths{
			fields: fields, valid: true,
			before: annotationColumnWidth(s.lines.before, fields),
			after:  annotationColumnWidth(s.lines.after, fields),
			both:   annotationColumnWidth(s.lines.unified, fields),
		}
	}
	return s.widths
}

func (s *diffAnnotationState) splitColumnWidths(fields diffAnnotationFields, fullFile bool) (before, after float32) {
	if !s.splitWidths.valid || s.splitWidths.fields != fields || s.splitWidths.fullFile != fullFile {
		bw := annotationColumnWidth(s.lines.before, fields)
		aw := annotationColumnWidth(s.lines.after, fields)
		if fullFile {
			bw = max(bw, annotationMapColumnWidth(s.oldByLine, fields))
			aw = max(aw, annotationMapColumnWidth(s.newByLine, fields))
		}
		s.splitWidths = splitAnnotationWidths{
			fields:   fields,
			fullFile: fullFile,
			before:   bw,
			after:    aw,
			valid:    true,
		}
	}
	return s.splitWidths.before, s.splitWidths.after
}

func (p *ProjectUIState) resetDiffAnnotations() {
	s := &p.DiffAnnotations
	if s.cancel != nil {
		s.cancel()
	}
	*s = diffAnnotationState{request: s.request + 1}
}

func (p *ProjectUIState) clearLoadedDiff() {
	p.DiffGen++
	p.diffLoadedKey = diffLoadKey{}
	p.DiffLoading, p.DiffResult, p.DiffErr = false, nil, ""
	p.DiffState.SetPatch(editor.FilePatch{})
	p.DiffState.SetSelectedLines(editor.DiffLineRange{}, false)
	p.SplitDiff.reset()
	p.resetDiffAnnotations()
}

func (a *App) toggleDiffAnnotations(p *ProjectUIState) {
	s := &p.DiffAnnotations
	if len(s.source.patch.Hunks) == 0 || p.DiffLoading {
		return
	}
	s.request++
	if s.shown {
		if s.cancel != nil {
			s.cancel()
		}
		s.cancel, s.err, s.lines = nil, nil, diffAnnotationLines{}
		s.oldByLine, s.newByLine = nil, nil
		s.widths.valid = false
		s.splitWidths.valid = false
		s.shown, s.loading, s.mergedParent = false, false, false
		return
	}
	source, request, generation := s.source, s.request, p.DiffGen
	client := p.Project.Client
	ctx, cancel := context.WithCancel(p.bgContext())
	s.cancel, s.shown, s.loading = cancel, true, true
	a.goBG(func() {
		defer cancel()
		annotations, oldMap, newMap, mergedParent, err := fetchDiffAnnotations(ctx, client, source)
		a.postUI(func() {
			if a.isProjectClosed(p) || p.DiffGen != generation || s.request != request || !s.shown {
				return
			}
			s.cancel, s.loading = nil, false
			s.err, s.mergedParent = err, mergedParent
			s.lines = annotations
			s.oldByLine, s.newByLine = oldMap, newMap
			s.widths.valid = false
			s.splitWidths.valid = false
		})
	})
}

// refreshDiffAnnotationsSilent 在不闪出加载提示、不隐藏现有归属列的前提下静默更新逐行归属。
func (a *App) refreshDiffAnnotationsSilent(p *ProjectUIState) {
	if p == nil || p.Project == nil {
		return
	}
	s := &p.DiffAnnotations
	if !s.shown || len(s.source.patch.Hunks) == 0 {
		return
	}
	s.request++
	if s.cancel != nil {
		s.cancel()
	}
	source, request, generation := s.source, s.request, p.DiffGen
	client := p.Project.Client
	ctx, cancel := context.WithCancel(p.bgContext())
	s.cancel = cancel
	a.goBG(func() {
		defer cancel()
		annotations, oldMap, newMap, mergedParent, err := fetchDiffAnnotations(ctx, client, source)
		a.postUI(func() {
			if a.isProjectClosed(p) || p.DiffGen != generation || s.request != request || !s.shown {
				return
			}
			s.cancel = nil
			s.err, s.mergedParent = err, mergedParent
			s.lines = annotations
			s.oldByLine, s.newByLine = oldMap, newMap
			s.widths.valid = false
			s.splitWidths.valid = false
		})
	})
}

func fetchDiffAnnotations(ctx context.Context, client *jj.Client, source diffAnnotationSource) (diffAnnotationLines, map[int]jj.FileAnnotation, map[int]jj.FileAnnotation, bool, error) {
	patch, oldRev := source.patch, source.beforeRev
	var old, new map[int]jj.FileAnnotation
	var oldErr, newErr error
	var mergedParent bool
	if patch.OldName != "" && oldRev == "" {
		var parents []jj.Revision
		parents, oldErr = client.LogLite(ctx, source.opID, "parents(("+source.afterRev+"))", 2)
		switch len(parents) {
		case 1:
			oldRev = parents[0].CommitID
		case 2:
			mergedParent = true // 合成的合并父提交没有对应的真实提交。
		}
	}
	if patch.OldName != "" && oldRev != "" {
		old, oldErr = client.FileAnnotate(ctx, source.opID, oldRev, patch.OldName)
	}
	if patch.NewName != "" {
		new, newErr = client.FileAnnotate(ctx, source.opID, source.afterRev, patch.NewName)
	}
	return diffLineAnnotations(patch, old, new), old, new, mergedParent, errors.Join(oldErr, newErr)
}

type diffAnnotationLine struct {
	Side          editor.DiffSide
	Line          int
	Before, After jj.FileAnnotation
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(strings.TrimSpace(s))
	if len(runes) <= maxRunes {
		return string(runes)
	}
	return string(runes[:maxRunes-1]) + "…"
}

func formatSingleAnnotation(ann jj.FileAnnotation, f diffAnnotationFields) string {
	var parts []string
	if f.ShowChangeID && ann.ChangeID != "" {
		parts = append(parts, ann.ChangeID)
	}
	if f.ShowAuthor {
		if author := truncateRunes(ann.DisplayAuthor(), 14); author != "" {
			parts = append(parts, author)
		}
	}
	if f.ShowTime && ann.Time != "" {
		parts = append(parts, ann.Time)
	}
	return strings.Join(parts, " · ")
}

func formatTooltipAnnotation(ann jj.FileAnnotation) string {
	if ann.ChangeID == "" && ann.DisplayAuthor() == "" && ann.Time == "" {
		return ""
	}
	var parts []string
	if ann.ChangeID != "" {
		parts = append(parts, ann.ChangeID)
	}
	name := strings.TrimSpace(ann.AuthorName)
	email := strings.TrimSpace(ann.AuthorEmail)
	switch {
	case name != "" && email != "":
		parts = append(parts, fmt.Sprintf("%s <%s>", name, email))
	case name != "":
		parts = append(parts, name)
	case email != "":
		parts = append(parts, email)
	}
	if ann.Time != "" {
		parts = append(parts, ann.Time)
	}
	return strings.Join(parts, " · ")
}

func sameAnnotationMeta(a, b jj.FileAnnotation) bool {
	return a.ChangeID == b.ChangeID && a.Time == b.Time && a.DisplayAuthor() == b.DisplayAuthor()
}

func (l diffAnnotationLine) text(f diffAnnotationFields) string {
	before := formatSingleAnnotation(l.Before, f)
	after := formatSingleAnnotation(l.After, f)
	switch {
	case before == "" || sameAnnotationMeta(l.Before, l.After):
		if after != "" {
			return after
		}
		return before
	case after == "":
		return before
	case before == after:
		return after
	default:
		return before + " → " + after
	}
}

type diffAnnotationLines struct {
	before, after, unified []diffAnnotationLine
}

func annotationMapColumnWidth(byLine map[int]jj.FileAnnotation, f diffAnnotationFields) float32 {
	var width float32
	for _, ann := range byLine {
		txt := formatSingleAnnotation(ann, f)
		if txt == "" {
			continue
		}
		var textW float32
		for _, r := range txt {
			if r <= unicode.MaxASCII {
				textW += 7.0
			} else {
				textW += 12.0
			}
		}
		width = max(width, 22+textW)
	}
	if width > 320 {
		return 320
	}
	return width
}

func annotationColumnWidth(lines []diffAnnotationLine, f diffAnnotationFields) float32 {
	var width float32
	for _, line := range lines {
		txt := line.text(f)
		if txt == "" {
			continue
		}
		var textW float32
		for _, r := range txt {
			if r <= unicode.MaxASCII {
				textW += 7.0
			} else {
				textW += 12.0
			}
		}
		width = max(width, 22+textW)
	}
	if width > 320 {
		return 320
	}
	return width
}

func diffLineAnnotations(patch editor.FilePatch, old, new map[int]jj.FileAnnotation) diffAnnotationLines {
	var annotations diffAnnotationLines
	var oldCompact, newCompact int
	allFields := diffAnnotationFields{ShowChangeID: true, ShowAuthor: true, ShowTime: true}
	push := func(dst *[]diffAnnotationLine, line diffAnnotationLine) {
		if line.text(allFields) != "" {
			*dst = append(*dst, line)
		}
	}
	for _, hunk := range patch.Hunks {
		oldNumber, newNumber := hunk.OldStart, hunk.NewStart
		for _, row := range hunk.Lines {
			if row == "" {
				continue
			}
			var before, after diffAnnotationLine
			if row[0] == ' ' || row[0] == '-' {
				before = diffAnnotationLine{Side: editor.DiffOld, Line: oldCompact, Before: old[oldNumber]}
				push(&annotations.before, before)
				oldNumber++
				oldCompact++
			}
			if row[0] == ' ' || row[0] == '+' {
				after = diffAnnotationLine{Side: editor.DiffNew, Line: newCompact, After: new[newNumber]}
				push(&annotations.after, after)
				newNumber++
				newCompact++
			}
			// 每个可见行一个标签；共享文本被两侧独立修改时同时显示两个来源。
			line := before
			if row[0] == ' ' || row[0] == '+' {
				line = after
				line.Before = before.Before
			}
			push(&annotations.unified, line)
		}
	}
	return annotations
}

func (a *App) attachDiffAnnotationsMenu(target ui.Element, p *ProjectUIState) {
	generation := p.DiffGen
	target.ContextMenu(func(m *ui.Menu) {
		label := "diff.annotate.show"
		if p.DiffAnnotations.shown {
			label = "diff.annotate.hide"
		}
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if m.Item(a.tr.T(label)).Chosen() && p.DiffGen == generation {
			a.toggleDiffAnnotations(p)
		}
		m.Separator()
		fields := a.annotateFields()
		enabledCount := fields.enabledCount()
		toggleItem := func(key string, val *bool, current bool) {
			text := a.tr.T(key)
			if current {
				text = "✓ " + text
			}
			// TODO(mygo 1.0): this handler changes *val, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			m.Item(text).Disabled(current && enabledCount <= 1).OnClick(func() {
				*val = !current
				a.saveConfigQuietly()
			})
		}
		toggleItem("diff.annotate.menu_show_change_id", &a.cfg.AnnotateShowChangeID, fields.ShowChangeID)
		toggleItem("diff.annotate.menu_show_author", &a.cfg.AnnotateShowAuthor, fields.ShowAuthor)
		toggleItem("diff.annotate.menu_show_time", &a.cfg.AnnotateShowTime, fields.ShowTime)
	})
}

func (a *App) renderDiffAnnotations(p *ProjectUIState) {
	c := ui.Current()
	p.DiffState.OnGutterButton = nil
	p.DiffState.RenderGutterButton = nil

	s := &p.DiffAnnotations
	if len(s.source.patch.Hunks) == 0 {
		return
	}
	// 未开启归属且无加载/错误/合并父提示时不占用任何垂直高度。
	if !s.shown && !s.loading && s.err == nil && !s.mergedParent {
		return
	}
	t := c.Theme()
	// TODO(mygo 1.0): .Padding(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	header := ui.Row().Key("diff-annotation-header").Style(style.Width(style.Fill), style.Padding(t.Space(0.75), t.Space(2)), style.Gap(t.Space(2)), style.Align(style.Center), style.Background(style.Palette.Background)).Direction(ui.LeftToRight)
	a.attachDiffAnnotationsMenu(header, p)
	header.Children(func() {
		label := "diff.annotate.active"
		if s.loading {
			label = "diff.annotate.loading"
		}
		if s.shown || s.loading {
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			uikit.Text(c.Key("diff-annotation-instruction"), a.tr.T(label)).TextColor(style.Palette.TextMuted).FontSize(11).SingleLine()
		}
		if s.mergedParent {
			uikit.Text(a.tr.T("diff.annotate.merged_parent")).TextColor(style.Palette.TextMuted).FontSize(11).SingleLine()
		}
		if s.err != nil {
			uikit.Text(a.tr.Tf("diff.annotate.error", s.err)).TextColor(style.Palette.Danger).FontSize(11).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		}
	})
}

func (a *App) renderAnnotatedDiff(p *ProjectUIState) {
	a.renderAnnotatedDiffEx(p, "", "", false)
}

func (a *App) renderAnnotatedDiffEx(p *ProjectUIState, afterRev, selectedFile string, partialEnabled bool) {
	c := ui.Current()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.DiffLayout == editor.DiffSplit {
		ui.Row().Key("annotated-diff").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(0)).Direction(ui.LeftToRight).Children(func() {
			a.renderSplitDiffView(p, afterRev, selectedFile, partialEnabled)
		})
		return
	}
	d := &p.DiffState
	lines := &p.DiffAnnotations.lines
	fields := a.annotateFields()
	widths := p.DiffAnnotations.columnWidths(fields)
	ui.Row().Key("annotated-diff").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(0)).Direction(ui.LeftToRight).Children(func() {
		// TODO(mygo 1.0): renderDiffAnnotationColumn no longer takes a context: give the key to the element it makes with .Key
		a.renderDiffAnnotationColumn(p, widths.both, lines.unified, fields)
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		editor.DiffView(c.Key("diff-editor"), d).FillHeight().Grow(1).MinWidth(0)
	})
}

func (a *App) renderSplitDiffAnnotationColumn(p *ProjectUIState, side editor.DiffSide, width float32, ed *editor.State, fileNums []int, lineCount int, fullFile bool, fields diffAnnotationFields) {
	if width <= 0 || lineCount <= 0 {
		return
	}

	col := ui.Box().Style(style.Width(width), style.Height(style.Fill), style.NoShrink(true), style.Overflow(style.Clip), style.Background(style.Palette.Surface))
	a.attachDiffAnnotationsMenu(col, p)
	col.Children(func() {
		vh := ed.ViewportHeight()
		if vh <= 0 {
			vh = 480
		}
		const labelHeight = 16
		scroll := ed.ScrollY()

		var byLine map[int]jj.FileAnnotation
		var compactLines []diffAnnotationLine
		if side == editor.DiffOld {
			byLine = p.DiffAnnotations.oldByLine
			compactLines = p.DiffAnnotations.lines.before
		} else {
			byLine = p.DiffAnnotations.newByLine
			compactLines = p.DiffAnnotations.lines.after
		}

		// 1. 若持有逐行 map（来自真实 FileAnnotate），按可见缓冲行映射真实文件行号（支持全文折叠展开）。
		if len(byLine) > 0 {
			a.renderSplitAnnotationMapColumn(p, side, width, ed, fileNums, lineCount, fullFile, byLine, fields, scroll, vh, labelHeight)
			return
		}
		// 2. 回退：使用紧凑补丁行坐标（兼容直接注入 DiffAnnotations.lines 的测试场景）。
		if len(compactLines) == 0 || fullFile {
			return
		}
		a.renderSplitAnnotationCompactColumn(p, side, width, ed, compactLines, fields, scroll, vh, labelHeight)
	})
}

func (a *App) renderSplitAnnotationMapColumn(

	p *ProjectUIState,
	side editor.DiffSide,
	width float32,
	ed *editor.State,
	fileNums []int,
	lineCount int,
	fullFile bool,
	byLine map[int]jj.FileAnnotation,
	fields diffAnnotationFields,
	scroll, vh float64,
	labelHeight float32,
) {
	first, last := splitVisibleLineRange(ed, lineCount, scroll, vh)
	for i := first; i <= last; i++ {
		top := ed.LineTop(i)
		if ed.LineTop(i+1)-top <= 0.5 {
			continue
		}
		y := top - scroll
		if y+float64(labelHeight) < 0 || y >= vh {
			continue
		}
		fileNo := diffmodel.DisplayLineNum(fileNums, i, fullFile)
		ann, ok := byLine[fileNo]
		if !ok {
			continue
		}
		txt := formatSingleAnnotation(ann, fields)
		if txt == "" {
			continue
		}
		a.renderSplitAnnotationEntry(p, side, i, y, width, labelHeight, txt, ann)
	}
}

func (a *App) renderSplitAnnotationCompactColumn(

	p *ProjectUIState,
	side editor.DiffSide,
	width float32,
	ed *editor.State,
	compactLines []diffAnnotationLine,
	fields diffAnnotationFields,
	scroll, vh float64,
	labelHeight float32,
) {
	first := sort.Search(len(compactLines), func(i int) bool {
		return ed.LineTop(compactLines[i].Line) >= scroll-float64(labelHeight)
	})
	for i := first; i < len(compactLines); i++ {
		line := compactLines[i]
		y := ed.LineTop(line.Line) - scroll
		if y >= vh {
			break
		}
		txt := line.text(fields)
		if txt == "" {
			continue
		}
		target := line.After
		if side == editor.DiffOld || (target.ChangeID == "" && target.CommitID == "") {
			target = line.Before
		}
		a.renderSplitAnnotationEntry(p, side, i, y, width, labelHeight, txt, target)
	}
}

func (a *App) renderSplitAnnotationEntry(

	p *ProjectUIState,
	side editor.DiffSide,
	key int,
	y float64,
	width, labelHeight float32,
	txt string,
	target jj.FileAnnotation,
) {
	var hint string
	if tip := formatTooltipAnnotation(target); tip != "" {
		if side == editor.DiffOld {
			hint = a.tr.Tf("diff.annotate.before", tip)
		} else {
			hint = a.tr.Tf("diff.annotate.after", tip)
		}
	}
	a.renderDiffAnnotationBox(p, key, float32(y)+1, width-12, labelHeight, txt, hint, target)
}

func (a *App) renderDiffAnnotationBox(p *ProjectUIState, key int, top, width, height float32, txt, hint string, target jj.FileAnnotation) {
	box := ui.Box().Key(key).Style(style.Position(style.Absolute), style.Left(6), style.Top(top), style.Width(width), style.Height(height), style.Justify(style.Start), style.Align(style.Center))
	box.Tooltip(hint)
	if target.ChangeID != "" || target.CommitID != "" {
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		box.Cursor(style.CursorPointer).OnClick(func() {
			a.jumpToRevisionByID(p, target.CommitID, target.ChangeID)
		})
	}
	box.Children(func() {
		text := uikit.Text(txt).Font(a.theme.MonoFont.Family).FontSize(11).TextColor(style.Palette.TextMuted).SingleLine().Ellipsis("…")
		if target.ChangeID != "" || target.CommitID != "" {
			text.TextColor(a.theme.SelectedAccent)
		}
	})
}

func (a *App) renderDiffAnnotationColumn(p *ProjectUIState, width float32, lines []diffAnnotationLine, fields diffAnnotationFields) {
	if len(lines) == 0 || width <= 0 {
		return
	}

	d := &p.DiffState
	col := ui.Box().Style(style.Width(width), style.Height(style.Fill), style.NoShrink(true), style.Overflow(style.Clip), style.Background(style.Palette.Surface))
	a.attachDiffAnnotationsMenu(col, p)
	col.Children(func() {
		// DiffView 负责滚动、补丁头、自动换行与分栏对齐。
		// 跟随其实际坐标，而非猜测固定的逻辑行高。
		if d.ViewportHeight() <= 0 {
			return
		}
		const labelHeight = 16
		scroll := d.ScrollY()
		first := sort.Search(len(lines), func(i int) bool {
			line := lines[i]
			return d.LineTop(line.Side, line.Line) >= scroll-labelHeight
		})
		for i := first; i < len(lines); i++ {
			line := lines[i]
			y := d.LineTop(line.Side, line.Line) - scroll
			if y >= d.ViewportHeight() {
				break
			}
			txt := line.text(fields)
			if txt == "" {
				continue
			}
			// TODO(mygo 1.0): .Top(float32(y) + 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			box := ui.Box().Key(i).Style(style.Position(style.Absolute), style.Left(6), style.Top(float32(y)+1), style.Width(width-12), style.Height(labelHeight), style.Justify(style.Start), style.Align(style.Center))
			var hint string
			if beforeTip := formatTooltipAnnotation(line.Before); beforeTip != "" {
				hint = a.tr.Tf("diff.annotate.before", beforeTip)
			}
			if afterTip := formatTooltipAnnotation(line.After); afterTip != "" {
				if hint != "" {
					hint += "\n"
				}
				hint += a.tr.Tf("diff.annotate.after", afterTip)
			}
			target := line.After
			if target.ChangeID == "" && target.CommitID == "" {
				target = line.Before
			}
			box.Tooltip(hint)
			if target.ChangeID != "" || target.CommitID != "" {
				// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
				box.Cursor(style.CursorPointer).OnClick(func() {
					a.jumpToRevisionByID(p, target.CommitID, target.ChangeID)
				})
			}
			box.Children(func() {
				text := uikit.Text(txt).Font(a.theme.MonoFont.Family).FontSize(11).TextColor(style.Palette.TextMuted).SingleLine().Ellipsis("…")
				if target.ChangeID != "" || target.CommitID != "" {
					text.TextColor(a.theme.SelectedAccent)
				}
			})
		}
	})
}
