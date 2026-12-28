package uiapp

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/jj"
)

func (a *App) renderStatusBar(c *ui.Context) {
	t := c.Theme()
	p := a.activeProject()

	wrap := ui.Column(c.Key("status-bar-wrap")).FillWidth()
	if !a.UsesWindowBackdrop(c) {
		wrap.Background(a.theme.HeaderBg)
	}
	wrap.Children(func() {
		ui.Box(c).FillWidth().Height(1).Background(a.theme.PanelDivider)
		ui.Row(c).Key("status-bar").FillWidth().Height(26).Padding(0, t.Space(2.5)).Gap(t.Space(2.5)).
			AlignItems(ui.Center).Children(func() {
			// 1. 渲染左侧项目路径与状态徽章（工作区、@、冲突与未审核数）。
			a.renderStatusBarProjectInfo(c, p)
			ui.Spacer(c)
			// 2. 渲染右侧加载、错误、同步或就绪提示。
			a.renderStatusBarMessage(c, p)
			// 3. 渲染控制台抽屉开关按钮。
			consoleLabel := fmt.Sprintf("%s (%d)", a.tr.T("toolbar.console"), len(a.commandLogs))
			variant := components.ButtonGhost
			if a.consoleOpen {
				variant = components.ButtonSecondary
			}
			if b := components.Button(c.Key("status-console-btn"), consoleLabel, variant).Padding(t.Space(0.5), t.Space(2)); b.Clicked() {
				a.consoleOpen = !a.consoleOpen
			}
		})
	})
}

func (a *App) renderStatusBarProjectInfo(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	if p == nil {
		components.Text(c, a.tr.T("status.no_repo")).SingleLine().TextColor(t.TextMuted)
		return
	}
	components.Icon(c, lucide.FolderGit2()).Size(13, 13).TextColor(t.TextMuted)
	components.Text(c, p.Path).SingleLine().Ellipsis("…").TextColor(t.TextMuted).MaxWidth(320)

	if ws := p.currentWorkspace(); ws != nil {
		components.Badge(c.Key("status-ws-badge"), ws.Name, components.BadgeOptions{
			Tone: components.BadgeNeutral,
			Icon: lucide.Layers(),
		})
	}
	if p.WorkingCopy != nil {
		components.Badge(c.Key("status-wc-badge"), "@ "+p.WorkingCopy.DisplayChangeID(), components.BadgeOptions{
			Tone: components.BadgeAccent,
		})
	}
	if n := p.conflictCount(); n > 0 {
		components.Badge(c.Key("status-conflict-badge"), a.tr.Tf("status.conflicts", n), components.BadgeOptions{
			Tone: components.BadgeDanger,
		})
	}
	if u := p.unreviewedCount(a.cfg.SelfEmailAliases); u > 0 {
		label := a.tr.Tf("status.unreviewed", u)
		unrevBtn := components.Button(c.Key("status-unreviewed-btn"), "", components.ButtonGhost).
			Height(20).Padding(0, t.Space(1.5)).Radius(t.Radius).
			Background(t.Surface).Border(1, a.theme.SubtleBorder).
			Label(label).
			Children(func() {
				ui.Row(c).Gap(t.Space(0.75)).AlignItems(ui.Center).Children(func() {
					components.Icon(c, lucide.ShieldAlert()).Size(11, 11).TextColor(a.theme.ReviewPending)
					components.Text(c, label).FontSize(11.5).TextColor(a.theme.ReviewPending).SingleLine()
				})
			})
		if unrevBtn.Clicked() {
			if p.ActiveView == ViewLog && p.ReviewFilter == "unreviewed" {
				p.ReviewFilter = ""
			} else {
				p.ReviewFilter = "unreviewed"
				a.setActiveView(p, ViewLog)
			}
		}
	}
}

func (a *App) renderStatusBarMessage(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	loading := a.globalLoading
	busyMsg := a.globalBusyMsg
	statusErr := a.globalErr
	if statusErr == "" && a.configLoadError != "" {
		statusErr = a.tr.Tf("status.config_load_failed", a.configLoadError)
	}
	toastMsg := a.globalToast
	if p != nil {
		if p.Loading {
			loading = true
			busyMsg = p.BusyMsg
		} else if p.ReviewBusy {
			loading = true
			busyMsg = a.tr.T("review.save_in_progress")
		}
		if p.StatusErr != "" {
			statusErr = p.StatusErr
		}
		if p.ToastMsg != "" && statusErr == "" {
			toastMsg = p.ToastMsg
		}
	}

	switch {
	case loading:
		msg := busyMsg
		if msg == "" {
			msg = a.tr.T("status.loading")
		}
		components.Text(c, msg).SingleLine().TextColor(a.theme.SelectedAccent)
	case statusErr != "":
		components.Text(c, statusErr).SingleLine().Ellipsis("…").TextColor(t.Danger).MaxWidth(420).Tooltip(statusErr)
	case p != nil && (p.chunkRevert.syncing || len(p.chunkRevert.pending) > 0):
		msg := a.tr.T("status.syncing_ops")
		if n := len(p.chunkRevert.pending); n > 0 {
			msg = a.tr.Tf("status.syncing_ops_queued", n)
		}
		components.Text(c.Key("status-syncing-ops"), msg).SingleLine().TextColor(a.theme.SelectedAccent)
	case p != nil && p.ReviewStoreErr != "":
		components.Text(c, a.tr.T("err.review_store_unavailable")).SingleLine().TextColor(t.Warning).Tooltip(p.ReviewStoreErr)
	case toastMsg != "":
		components.Text(c, toastMsg).SingleLine().Ellipsis("…").TextColor(t.Success).MaxWidth(360)
	default:
		components.Text(c, a.tr.T("status.ready")).SingleLine().TextColor(t.TextMuted)
	}
}

func (a *App) renderConsoleDrawer(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Key("console-drawer").Fill().Background(a.theme.ConsoleBg).Border(1, t.Border).Children(func() {
		ui.Row(c).FillWidth().Padding(t.Space(1.5), t.Space(2.5)).Gap(t.Space(2)).AlignItems(ui.Center).Background(t.Surface).Children(func() {
			components.Icon(c, lucide.Terminal()).Size(14, 14).TextColor(t.TextMuted)
			components.Text(c, a.tr.T("console.title")).Bold().SingleLine()
			ui.Spacer(c)
			if components.Button(c, a.tr.T("console.clear"), components.ButtonGhost).Padding(t.Space(0.5), t.Space(2)).Clicked() {
				a.runner.ClearLogs()
				a.commandLogs = nil
				a.selectedLogID = 0
			}
			if components.Button(c, a.tr.T("console.close"), components.ButtonGhost).Padding(t.Space(0.5), t.Space(2)).Clicked() {
				a.consoleOpen = false
			}
		})
		ui.Box(c).FillWidth().Height(1).Background(t.Border)

		if len(a.commandLogs) == 0 {
			ui.Column(c).FillWidth().Grow(1).MinHeight(0).Center().Children(func() {
				components.Text(c, a.tr.T("console.empty")).TextColor(t.TextMuted)
			})
			return
		}

		ui.SplitPercent(c, &a.consoleSplitRatio, func() {
			a.renderConsoleList(c)
		}, func() {
			a.renderConsoleDetail(c)
		}).FillWidth().Grow(1).MinHeight(0)
	})
}

func (a *App) renderConsoleList(c *ui.Context) {
	t := c.Theme()
	// 最新条目显示在最前。
	n := len(a.commandLogs)
	a.consoleList.RowHeight = 24
	a.consoleList.Selected = &a.consoleSelectedRow
	a.consoleList.SelectionColor = t.Selection
	a.consoleList.Key = func(row int) any {
		return a.commandLogs[n-1-row].ID
	}
	cols := []ui.TableColumn{
		{ID: "time", Title: "Time", Width: 72, Fixed: true},
		{ID: "code", Title: "Exit", Width: 44, Fixed: true},
		{ID: "cmd", Title: "Command"},
		{ID: "dur", Title: "Dur", Width: 64, Fixed: true, Align: ui.End},
	}
	tbl := ui.Table(c, &a.consoleList, cols, n, func(row, col int) {
		entry := a.commandLogs[n-1-row]
		mutedOrText := t.TextMuted
		if row == a.consoleSelectedRow {
			mutedOrText = t.Text
		}
		switch col {
		case 0:
			components.Text(c, entry.Timestamp.Format("15:04:05")).Font(a.theme.MonoFont.Family).TextColor(mutedOrText).SingleLine()
		case 1:
			clr := t.Success
			if entry.ExitCode != 0 {
				clr = t.Danger
			}
			components.Text(c, fmt.Sprintf("%d", entry.ExitCode)).Font(a.theme.MonoFont.Family).TextColor(clr).SingleLine()
		case 2:
			command := entry.Command
			if entry.TargetChanges != "" {
				command = "[Change ID: " + entry.TargetChanges + "] " + command
			}
			components.Text(c, command).Font(a.theme.MonoFont.Family).SingleLine().Ellipsis("…")
		case 3:
			components.Text(c, fmt.Sprintf("%dms", entry.Duration.Milliseconds())).Font(a.theme.MonoFont.Family).TextColor(mutedOrText).SingleLine()
		}
	}).Fill()
	if tbl.Changed() && a.consoleSelectedRow >= 0 && a.consoleSelectedRow < n {
		a.selectedLogID = a.commandLogs[n-1-a.consoleSelectedRow].ID
	}
}

func (a *App) renderConsoleDetail(c *ui.Context) {
	t := c.Theme()
	var selected *jj.CommandLogEntry
	for i := range a.commandLogs {
		if a.commandLogs[i].ID == a.selectedLogID {
			selected = &a.commandLogs[i]
			break
		}
	}
	if selected == nil && len(a.commandLogs) > 0 {
		selected = &a.commandLogs[len(a.commandLogs)-1]
	}

	ui.Scroll(c).Fill().Padding(t.Space(2)).Gap(t.Space(1)).Children(func() {
		if selected == nil {
			components.Text(c, a.tr.T("console.select_hint")).TextColor(t.TextMuted)
			return
		}
		if selected.TargetChanges != "" {
			components.Text(c, "Change ID: "+selected.TargetChanges).Font(a.theme.MonoFont.Family).TextColor(a.theme.SelectedAccent)
		}
		components.Text(c, selected.Command).Font(a.theme.MonoFont.Family).Bold()
		if selected.Err != "" {
			components.Text(c, selected.Err).Font(a.theme.MonoFont.Family).TextColor(t.Danger)
		}
		if strings.TrimSpace(selected.Stderr) != "" {
			components.Text(c, strings.TrimSpace(selected.Stderr)).Font(a.theme.MonoFont.Family).TextColor(t.Warning)
		}
		if strings.TrimSpace(selected.Stdout) != "" {
			components.Text(c, strings.TrimSpace(selected.Stdout)).Font(a.theme.MonoFont.Family).TextColor(t.TextMuted)
		}
	})
}
