package uiapp

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
)

func (a *App) renderDiffBody(c *ui.Context, p *ProjectUIState, beforeRev, afterRev, selectedFile string, isRange bool) {
	a.renderDiffBodyEx(c, p, beforeRev, afterRev, selectedFile, isRange, false)
}

func (a *App) renderDiffBodyEx(c *ui.Context, p *ProjectUIState, beforeRev, afterRev, selectedFile string, isRange, readOnly bool) {
	t := c.Theme()
	if p.DiffLoading {
		ui.Column(c).Fill().Center().Padding(t.Space(4)).Children(func() {
			components.Text(c, a.tr.T("diff.loading")).TextColor(t.TextMuted)
		})
		return
	}
	if p.DiffErr != "" {
		ui.Column(c).Fill().Center().Padding(t.Space(4)).Children(func() {
			components.Text(c, p.DiffErr).TextColor(t.Danger)
		})
		return
	}
	if p.DiffResult == nil {
		ui.Column(c).Fill().Center().Padding(t.Space(4)).Children(func() {
			components.Text(c, a.tr.T("diff.empty_patch")).TextColor(t.TextMuted)
		})
		return
	}
	if p.DiffResult.Binary {
		ui.Column(c).Fill().Center().Gap(t.Space(2)).Padding(t.Space(4)).Children(func() {
			components.Badge(c, "BINARY", components.BadgeOptions{Tone: components.BadgeWarning})
			components.Text(c, a.tr.T("diff.binary_notice")).TextColor(t.TextMuted)
		})
		return
	}
	if p.DiffResult.Truncated {
		ui.Column(c).Fill().Center().Gap(t.Space(3)).Padding(t.Space(4)).Children(func() {
			limitMB := fmt.Sprintf("%.1f MB", float64(a.cfg.MaxPreviewBytes)/(1024*1024))
			components.Text(c, a.tr.Tf("diff.truncated_notice", limitMB)).TextColor(t.TextMuted)
			if components.Button(c, a.tr.T("diff.force_load"), components.ButtonPrimary).Clicked() {
				if isRange {
					a.loadRangeSingleFileDiff(p, beforeRev, afterRev, selectedFile, true)
				} else {
					a.loadSingleFileDiff(p, afterRev, selectedFile, true)
				}
			}
		})
		return
	}
	if p.DiffResult.Patch == "" {
		ui.Column(c).Fill().Center().Padding(t.Space(4)).Children(func() {
			components.Text(c, a.tr.T("diff.empty_patch")).TextColor(t.TextMuted)
		})
		return
	}

	p.DiffState.Layout = p.DiffLayout
	p.DiffState.Theme = a.theme.Editor
	p.DiffState.Font = a.theme.MonoFont
	partialEnabled := !readOnly && !isRange && partialRevision(p, afterRev, selectedFile) != nil
	p.DiffState.LineSelection = partialEnabled
	if partialEnabled {
		components.Button(c.Key("select-diff-hunks"), a.tr.T("partial.open"), components.ButtonOutline).
			Disabled(p.Loading).OnClick(func() { a.openPartialDialog(p, afterRev, selectedFile) })
	}
	if !readOnly {
		if count := a.partialSelectionCount(p.ID); count > 0 {
			components.Button(c.Key("apply-multifile-hunks"), a.tr.Tf("partial.apply_files", count), components.ButtonPrimary).
				Disabled(p.Loading).OnClick(func() { a.openPartialBatchDialog(p) })
		}
	}
	a.renderDiffAnnotations(c, p)
	a.renderAnnotatedDiff(c, p)
}

func (a *App) stepDiffHunk(p *ProjectUIState, delta int) {
	hunks := p.DiffState.Hunks()
	if len(hunks) == 0 {
		return
	}
	cur, _ := p.DiffState.CurrentHunk()
	next := cur + delta
	if next < 0 {
		next = len(hunks) - 1
	} else if next >= len(hunks) {
		next = 0
	}
	p.DiffState.GoToHunk(next)
	p.DiffState.Focus()
}
