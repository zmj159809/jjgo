package uiapp

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"

	"jjgo/internal/jj"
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
	widths         annotationWidths
}

type annotationWidths struct {
	fields              diffAnnotationFields
	before, after, both float32
	valid               bool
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
		s.widths.valid = false
		s.shown, s.loading, s.mergedParent = false, false, false
		return
	}
	source, request, generation := s.source, s.request, p.DiffGen
	client := p.Project.Client
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel, s.shown, s.loading = cancel, true, true
	a.goBG(func() {
		defer cancel()
		annotations, mergedParent, err := fetchDiffAnnotations(ctx, client, source)
		a.postUI(func() {
			if p.DiffGen != generation || s.request != request || !s.shown {
				return
			}
			s.cancel, s.loading = nil, false
			s.err, s.mergedParent = err, mergedParent
			s.lines = annotations
			s.widths.valid = false
		})
	})
}

func fetchDiffAnnotations(ctx context.Context, client *jj.Client, source diffAnnotationSource) (diffAnnotationLines, bool, error) {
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
			mergedParent = true // There is no real commit for the synthetic merged parent.
		}
	}
	if patch.OldName != "" && oldRev != "" {
		old, oldErr = client.FileAnnotate(ctx, source.opID, oldRev, patch.OldName)
	}
	if patch.NewName != "" {
		new, newErr = client.FileAnnotate(ctx, source.opID, source.afterRev, patch.NewName)
	}
	return diffLineAnnotations(patch, old, new), mergedParent, errors.Join(oldErr, newErr)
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
			// One label per visual row; show both origins when shared text was changed independently.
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
			if m.Item(text).Disabled(current && enabledCount <= 1).Chosen() {
				*val = !current
				a.saveConfigQuietly()
			}
		}
		toggleItem("diff.annotate.menu_show_change_id", &a.cfg.AnnotateShowChangeID, fields.ShowChangeID)
		toggleItem("diff.annotate.menu_show_author", &a.cfg.AnnotateShowAuthor, fields.ShowAuthor)
		toggleItem("diff.annotate.menu_show_time", &a.cfg.AnnotateShowTime, fields.ShowTime)
	})
}

func (a *App) renderDiffAnnotations(c *ui.Context, p *ProjectUIState) {
	s := &p.DiffAnnotations
	if len(s.source.patch.Hunks) == 0 {
		return
	}
	t := c.Theme()
	fields := a.annotateFields()
	widths := s.columnWidths(fields)

	header := ui.Row(c.Key("diff-annotation-header")).FillWidth().Gap(0).Direction(ui.LeftToRight).AlignItems(ui.Center)
	a.attachDiffAnnotationsMenu(header, p)
	header.Children(func() {
		if p.DiffLayout == editor.DiffSplit {
			for _, pane := range []struct {
				key   string
				width float32
			}{
				{"diff.annotate.old_column", widths.before},
				{"diff.annotate.new_column", widths.after},
			} {
				if pane.width > 0 {
					ui.Box(c.Key(pane.key)).Width(pane.width).Clip().Padding(0, 6).Children(func() {
						components.Text(c, a.tr.T(pane.key)).TextColor(t.TextMuted).FontSize(11)
					})
				}
			}
		}
		label := "diff.annotate.hint"
		if s.shown {
			label = "diff.annotate.active"
		}
		if s.loading {
			label = "diff.annotate.loading"
		}
		ui.Box(c.Key("diff-annotation-instruction")).FillWidth().Padding(t.Space(1)).Children(func() {
			components.Text(c, a.tr.T(label)).TextColor(t.TextMuted).FontSize(11)
		})
	})
	if s.mergedParent {
		components.Text(c, a.tr.T("diff.annotate.merged_parent")).TextColor(t.TextMuted)
	}
	if s.err != nil {
		components.Text(c, a.tr.Tf("diff.annotate.error", s.err)).TextColor(t.Danger)
	}

	p.DiffState.OnGutterButton = func(editor.DiffLineRange) { a.toggleDiffAnnotations(p) }
	p.DiffState.RenderGutterButton = func(c *ui.Context, btn ui.Element, _ editor.DiffLineRange) {
		label := "diff.annotate.show"
		if s.shown {
			label = "diff.annotate.hide"
		}
		t := c.Theme()
		btn.Center().Radius(4).Background(t.Accent).Label(a.tr.T(label)).Tooltip(a.tr.T(label)).Children(func() {
			components.Icon(c, lucide.Clock3()).Size(11, 11).TextColor(t.AccentText)
		})
		a.attachDiffAnnotationsMenu(btn, p)
	}
}

func (a *App) renderAnnotatedDiff(c *ui.Context, p *ProjectUIState) {
	d := &p.DiffState
	lines := &p.DiffAnnotations.lines
	fields := a.annotateFields()
	widths := p.DiffAnnotations.columnWidths(fields)
	ui.Row(c.Key("annotated-diff")).FillWidth().Grow(1).MinHeight(0).Gap(0).Direction(ui.LeftToRight).Children(func() {
		if p.DiffLayout == editor.DiffUnified {
			a.renderDiffAnnotationColumn(c.Key("unified-change-ids"), p, widths.both, lines.unified, fields)
		} else {
			a.renderDiffAnnotationColumn(c.Key("before-change-ids"), p, widths.before, lines.before, fields)
			a.renderDiffAnnotationColumn(c.Key("after-change-ids"), p, widths.after, lines.after, fields)
		}
		editor.DiffView(c.Key("diff-editor"), d).FillHeight().Grow(1).MinWidth(0)
	})
}

func (a *App) renderDiffAnnotationColumn(c *ui.Context, p *ProjectUIState, width float32, lines []diffAnnotationLine, fields diffAnnotationFields) {
	if len(lines) == 0 || width <= 0 {
		return
	}
	t := c.Theme()
	d := &p.DiffState
	col := ui.Box(c).Width(width).FillHeight().Clip().Background(t.Surface)
	a.attachDiffAnnotationsMenu(col, p)
	col.Children(func() {
		// DiffView owns scrolling, patch headers, line wrapping and split alignment.
		// Follow its coordinates rather than guessing a fixed logical-line pitch.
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
			box := ui.Box(c.Key(i)).Absolute().Left(6).Top(float32(y) + 1).Width(width - 12).Height(labelHeight).Justify(ui.Start).AlignItems(ui.Center)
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
				box.Cursor(ui.CursorPointer).OnClick(func() {
					a.jumpToRevisionByID(p, target.CommitID, target.ChangeID)
				})
			}
			box.Children(func() {
				text := components.Text(c, txt).Font(a.theme.MonoFont.Family).FontSize(11).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
				if target.ChangeID != "" || target.CommitID != "" {
					text.TextColor(t.Accent)
				}
			})
		}
	})
}
