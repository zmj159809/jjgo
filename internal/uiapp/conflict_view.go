package uiapp

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/oneo-me/onevra/source/components"
)

func (a *App) renderConflictView(c *ui.Context, p *ProjectUIState) {
	if p == nil {
		return
	}
	s := &p.ConflictUI
	t := c.Theme()
	button := func(key string, off bool, fn func()) {
		components.Button(c.Key("conflict-"+key), a.tr.T("conflict."+key), components.ButtonSecondary).Disabled(off).OnClick(fn)
	}
	ui.Column(c).Fill().Padding(t.Space(2)).Gap(t.Space(1)).
		Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(panelRadius).Clip().
		Children(func() {
			components.Text(c, a.tr.T("conflict.title")+"  "+s.rev.DisplayChangeID()).Bold()
			if s.notice != "" {
				components.Text(c, s.notice)
			}
			if s.err != "" {
				components.Text(c, s.err).TextColor(t.Danger)
			}
			if s.busy {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					components.Text(c, a.tr.T("conflict.busy"))
					if s.cancel != nil {
						button("cancel", false, func() { s.cancel() })
					}
				})
				return
			}
			if !s.loaded {
				components.Text(c, a.tr.T("conflict.select"))
				return
			}
			if len(s.files) == 0 {
				components.Text(c, a.tr.T("conflict.none"))
				return
			}
			if s.rev.CommitID != s.head.Commit {
				components.Text(c, a.tr.T("conflict.confirmText"))
				ui.Row(c).Gap(6).Children(func() {
					button("confirmEdit", s.rev.Immutable, func() { a.editConflictRevision(p) })
					button("cancel", false, func() { a.setActiveView(p, ViewLog) })
				})
				return
			}
			if s.selected < 0 {
				return
			}
			i := s.selected
			f := s.files[i]
			dirty := s.doc.dirty()
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				button("prevFile", dirty || i == 0, func() { a.loadConflictFile(p, i-1) })
				components.Text(c, fmt.Sprintf("%d/%d  %s", i+1, len(s.files), f.Path))
				button("nextFile", dirty || i+1 >= len(s.files), func() { a.loadConflictFile(p, i+1) })
				button("discard", !dirty, func() { s.doc = nil; a.loadConflictFile(p, i) })
			})
			ui.Row(c).Gap(6).Wrap().Children(func() {
				for _, pair := range [][2]string{{"ours", ":ours"}, {"theirs", ":theirs"}, {"editor", ":editor"}, {"external", ""}} {
					button(pair[0], dirty || (!f.Manual && (pair[1] == ":ours" || pair[1] == ":theirs")), func() { a.finishConflictFile(p, pair[1]) })
				}
			})
			d := s.doc
			if d == nil {
				return
			}
			n := s.block
			b := &d.blocks[n]
			remaining := 0
			for j := range d.blocks {
				if !d.blocks[j].done {
					remaining++
				}
			}
			ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
				button("prev", n == 0, func() { s.block-- })
				components.Text(c, a.tr.Tf("conflict.position", n+1, len(d.blocks), remaining))
				if b.done {
					components.Text(c, "✓")
				}
				button("next", n+1 == len(d.blocks), func() { s.block++ })
				button("complete", b.done, func() { b.done = true })
				button("save", remaining != 0, func() { a.finishConflictFile(p, "manual") })
			})
			ui.Row(c).FillWidth().Grow(1).MinHeight(0).Gap(6).Children(func() {
				pane := func(key string, st *editor.State, accept func()) {
					ui.Column(c.Key(key)).Width(0).Grow(1).FillHeight().Clip().Gap(4).Children(func() {
						components.Text(c, a.tr.T("conflict."+key)).Bold()
						if accept != nil {
							button("accept"+key, false, accept)
						}
						editor.View(c.Key(fmt.Sprintf("%s/%s/%d/%s", s.rev.CommitID, f.Path, n, key)), st).FillWidth().Grow(1).MinHeight(0)
					})
				}
				pane("left", &b.left, func() { b.accept(&b.left) })
				pane("result", &b.result, nil)
				pane("right", &b.right, func() { b.accept(&b.right) })
			})
		})
}
