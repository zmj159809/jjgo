package uiapp

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/jj"
	"jjgo/internal/theme"
)

func filterVisibleOperations(ops []jj.Operation, showSnapshots bool) (visible []jj.Operation, snapshotCount int) {
	visible = make([]jj.Operation, 0, len(ops))
	for _, op := range ops {
		if op.Snapshot {
			snapshotCount++
			if !showSnapshots {
				continue
			}
		}
		visible = append(visible, op)
	}
	return visible, snapshotCount
}

func (a *App) renderOperationsView(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	if len(p.Operations) == 0 {
		ui.Column(c).Key("ops-view-empty").Fill().Center().Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Text(c, a.tr.T("ops.empty")).TextColor(t.TextMuted)
		})
		return
	}

	visible, snapshotCount := filterVisibleOperations(p.Operations, p.OpsShowSnapshots)

	ui.SplitPercent(c.Key("ops-main-split"), &p.OpsSplitRatio, func() {
		ui.Column(c).Key("ops-left-pane").Fill().Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Clip().Children(func() {
			ui.Row(c).FillWidth().Padding(t.Space(1.5), t.Space(2.5)).Gap(t.Space(1.5)).AlignItems(ui.Center).Background(t.Background).Children(func() {
				components.Icon(c, lucide.RotateCcwClock()).Size(14, 14).TextColor(t.Accent)
				components.Text(c, a.tr.T("ops.title")).Bold().FontSize(13)
				ui.Spacer(c)
				if snapshotCount > 0 {
					toggleLabel := a.tr.Tf("ops.snapshots.show", snapshotCount)
					toggleVariant := components.ButtonOutline
					if p.OpsShowSnapshots {
						toggleLabel = a.tr.Tf("ops.snapshots.hide", snapshotCount)
						toggleVariant = components.ButtonSecondary
					}
					if components.Button(c.Key("ops-toggle-snapshots"), toggleLabel, toggleVariant).
						Padding(t.Space(0.5), t.Space(1.75)).Clicked() {
						p.OpsShowSnapshots = !p.OpsShowSnapshots
					}
				}
				if components.Button(c.Key("ops-undo"), a.tr.T("toolbar.undo"), components.ButtonOutline).
					Padding(t.Space(0.5), t.Space(2)).Disabled(p.Loading).Clicked() {
					a.execUndo(p)
				}
				if components.Button(c.Key("ops-redo"), a.tr.T("toolbar.redo"), components.ButtonOutline).
					Padding(t.Space(0.5), t.Space(2)).Disabled(p.Loading).Clicked() {
					a.execRedo(p)
				}
			})
			ui.Box(c).FillWidth().Height(1).Background(t.Border)

			if len(visible) == 0 {
				ui.Column(c).FillWidth().Grow(1).MinHeight(0).Center().Padding(t.Space(4)).Children(func() {
					components.Text(c, a.tr.T("ops.snapshots.all_hidden")).TextColor(t.TextMuted)
				})
				return
			}

			p.OpSelectedRow = -1
			if p.SelectedOpID != "" {
				for i, op := range visible {
					if op.ID == p.SelectedOpID {
						p.OpSelectedRow = i
						break
					}
				}
			}

			p.OpList.RowHeight = theme.RowHeight(a.cfg.RowDensity)
			p.OpList.Selected = &p.OpSelectedRow
			p.OpList.SelectionColor = t.Selection
			p.OpList.Key = func(row int) any {
				if row < 0 || row >= len(visible) {
					return row
				}
				return visible[row].ID
			}
			p.OpList.CellMenu = func(m *ui.Menu, row, _ int) {
				if row < 0 || row >= len(visible) {
					return
				}
				op := visible[row]
				disabled := p.Loading || p.OpID == ""
				if m.Item(a.tr.T("ops.restore_btn")).Disabled(disabled || op.Current).Chosen() {
					a.promptOpAction(p, op, false)
				}
				if m.Item(a.tr.T("ops.revert_btn")).Disabled(disabled || op.Root).Chosen() {
					a.promptOpAction(p, op, true)
				}
			}
			cols := []ui.TableColumn{
				{ID: "id", Title: a.tr.T("ops.col.id"), Width: 108, MinWidth: 92},
				{ID: "desc", Title: a.tr.T("ops.col.desc")},
				{ID: "user", Title: a.tr.T("ops.col.user"), Width: 120, MinWidth: 80},
				{ID: "time", Title: a.tr.T("ops.col.time"), Width: 130, MinWidth: 90},
			}
			tbl := ui.Table(c, &p.OpList, cols, len(visible), func(row, col int) {
				op := visible[row]
				selected := row == p.OpSelectedRow
				mutedOrText := t.TextMuted
				if selected {
					mutedOrText = t.Text
				}
				switch col {
				case 0:
					clr := mutedOrText
					if op.Current {
						clr = a.theme.WorkingCopy
						if selected {
							clr = a.theme.SelectedAccent
						}
					}
					el := components.Text(c, op.ShortID()).Font(a.theme.MonoFont.Family).TextColor(clr).SingleLine()
					if op.Current {
						el.Bold()
					}
				case 1:
					a.renderOpDescCell(c, op)
				case 2:
					components.Text(c, op.User).TextColor(mutedOrText).SingleLine().Ellipsis("…")
				case 3:
					components.Text(c, shortTime(op.Time)).Font(a.theme.MonoFont.Family).TextColor(mutedOrText).SingleLine()
				}
			}).FillWidth().Grow(1).MinHeight(0)

			if tbl.Changed() && p.OpSelectedRow >= 0 && p.OpSelectedRow < len(visible) {
				op := visible[p.OpSelectedRow]
				p.SelectedOpID = op.ID
				a.loadOpShow(p, p.OpID, op.ID)
			}
		})
	}, func() {
		a.renderOpDetailPane(c, p)
	}).SplitReset(48).Fill()
}

func (a *App) renderOpDescCell(c *ui.Context, op jj.Operation) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Clip().Children(func() {
		if op.Current {
			components.Badge(c, a.tr.T("ops.badge.current"), components.BadgeOptions{Tone: components.BadgeAccent})
		}
		if op.Snapshot {
			components.Badge(c, a.tr.T("ops.badge.snapshot"), components.BadgeOptions{Tone: components.BadgeNeutral})
		}
		if op.Root {
			components.Badge(c, a.tr.T("ops.badge.root"), components.BadgeOptions{Tone: components.BadgeNeutral})
		}
		desc := strings.TrimSpace(op.Description)
		if desc == "" {
			desc = "-"
		}
		el := components.Text(c, desc).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		if op.Current {
			el.Bold()
		}
	})
}

func (a *App) renderOpDetailPane(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	op := p.selectedOperation()
	if op == nil {
		ui.Column(c).Fill().Center().Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Text(c, a.tr.T("ops.select_op")).TextColor(t.TextMuted)
		})
		return
	}

	ui.Column(c).Key("ops-right-pane").Fill().Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Clip().Children(func() {
		ui.Column(c).FillWidth().Padding(t.Space(2.5)).Gap(t.Space(1.5)).Background(t.Background).Children(func() {
			ui.Row(c).FillWidth().Gap(t.Space(2)).AlignItems(ui.Center).Wrap().Children(func() {
				components.Text(c, op.ShortID()).Font(a.theme.MonoFont.Family).Bold()
				if op.Current {
					components.Badge(c, a.tr.T("ops.badge.current"), components.BadgeOptions{Tone: components.BadgeAccent})
				}
				if op.WorkspaceName != "" {
					components.Badge(c, op.WorkspaceName)
				}
				ui.Spacer(c)
				if components.Button(c.Key("ops-revert-btn"), a.tr.T("ops.revert_btn"), components.ButtonOutline).
					Disabled(p.Loading || op.Root || p.OpID == "").Clicked() {
					a.promptOpAction(p, *op, true)
				}
				if components.Button(c.Key("ops-restore-btn"), a.tr.T("ops.restore_btn"), components.ButtonOutline).
					TextColor(t.Danger).
					Disabled(p.Loading || op.Current || p.OpID == "").Clicked() {
					a.promptOpAction(p, *op, false)
				}
			})
			components.Text(c, op.Description).Bold()
			meta := fmt.Sprintf("%s  •  %s (%s)", op.User, op.Time, op.Duration)
			components.Text(c, meta).FontSize(12).TextColor(t.TextMuted)
		})
		ui.Box(c).FillWidth().Height(1).Background(t.Border)

		if p.OpShowLoading {
			ui.Column(c).FillWidth().Grow(1).MinHeight(0).Center().Padding(t.Space(4)).Children(func() {
				components.Text(c, a.tr.T("ops.loading_detail")).TextColor(t.TextMuted)
			})
			return
		}
		if p.OpShowErr != "" {
			ui.Column(c).FillWidth().Grow(1).MinHeight(0).Center().Padding(t.Space(4)).Children(func() {
				components.Text(c, p.OpShowErr).TextColor(t.Danger)
			})
			return
		}
		ui.Scroll(c).FillWidth().Grow(1).MinHeight(0).Padding(t.Space(2.5)).Background(a.theme.ConsoleBg).Children(func() {
			txt := strings.TrimSpace(p.OpShowText)
			if txt == "" {
				txt = op.ID
			}
			components.Text(c, txt).Font(a.theme.MonoFont.Family)
		})
	})
}
