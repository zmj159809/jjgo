package uiapp

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/uikit"
)

func (a *App) renderStatusBar() {
	c := ui.Current()
	ui.Column().Key("status-bar-wrap").Style(
		s.Width(s.Fill),
		s.Dynamic(func() s.Attr {
			if !a.glassChrome() {
				return s.Background(a.currentTheme().HeaderBg)
			}
			return s.Background(s.Transparent)
		}),
	).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(func() s.Color { return a.currentTheme().PanelDivider }))
		ui.Row().Key("status-bar").Style(
			s.Width(s.Fill),
			s.Height(26),
			s.Align(s.Center),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Of(s.Padding(0, t.Space(2.5)), s.Gap(t.Space(2.5)))
			}),
		).Children(func() {
			type statusBarKey struct {
				id        string
				rev       uint64
				statusRev uint64
				loading   bool
			}
			statusKey := func() statusBarKey {
				id := a.activeProjectIDSig.Get()
				statusRev := ensureSignal(&a.statusRevSig, 0).Get()
				var rev uint64
				var loading bool
				if p := a.projects[id]; p != nil {
					rev = ensureSignal(&p.DataRevSig, 0).Get()
					loading = ensureSignal(&p.LoadingSig, p.Loading).Get()
				}
				return statusBarKey{id: id, rev: rev, statusRev: statusRev, loading: loading}
			}
			// 1. 渲染左侧项目路径与状态徽章（工作区、@、冲突与未审核数）。
			ui.DynamicOn(statusKey, func(k statusBarKey) {
				a.renderStatusBarProjectInfo(a.projects[k.id])
			})
			ui.Spacer()
			// 2. 渲染右侧加载、错误、同步或就绪提示。
			ui.DynamicOn(statusKey, func(k statusBarKey) {
				a.renderStatusBarMessage(a.projects[k.id])
			})
			// 3. 渲染控制台抽屉开关按钮。
			consoleLabel := func() string {
				return fmt.Sprintf("%s (%d)", a.tr.T("toolbar.console"), len(a.commandLogsSig.Get()))
			}
			ui.DynamicOn(a.consoleOpenSig.Get, func(open bool) {
				variant := uikit.ButtonGhost
				if open {
					variant = uikit.ButtonSecondary
				}
				uikit.Button(consoleLabel, variant).Key("status-console-btn").Style(
					s.Dynamic(func() s.Attr {
						t := c.Theme()
						return s.Padding(t.Space(0.5), t.Space(2))
					}),
				).OnClick(func() {
					a.setConsoleOpen(!a.consoleOpenSig.Peek())
				})
			})
		})
	})
}

func (a *App) renderStatusBarProjectInfo(p *ProjectUIState) {
	c := ui.Current()
	if p == nil {
		uikit.Text(a.tr.T("status.no_repo")).Style(s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
		return
	}
	uikit.Icon(icons.FolderGit2()).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
	uikit.Text(p.Path).Style(s.SingleLine(true), s.Ellipsis("…"), s.TextColor(s.Palette.TextMuted), s.MaxWidth(320))

	if ws := p.currentWorkspace(); ws != nil {
		uikit.Badge(ws.Name, uikit.BadgeOptions{
			Tone: uikit.BadgeNeutral,
			Icon: icons.Layers(),
		}).Key("status-ws-badge")
	}
	if p.WorkingCopy != nil {
		uikit.Badge("@ "+p.WorkingCopy.DisplayChangeID(), uikit.BadgeOptions{
			Tone: uikit.BadgeAccent,
		}).Key("status-wc-badge")
	}
	if n := p.conflictCount(); n > 0 {
		uikit.Badge(a.tr.TfCount("status.conflicts", n), uikit.BadgeOptions{
			Tone: uikit.BadgeDanger,
		}).Key("status-conflict-badge")
	}
	if u := p.unreviewedCount(a.cfg.SelfEmailAliases); u > 0 {
		label := a.tr.Tf("status.unreviewed", u)
		uikit.Button("", uikit.ButtonGhost).Key("status-unreviewed-btn").
			Label(label).
			Style(
				s.Height(20),
				s.Background(s.Palette.Surface),
				s.BorderWidth(1),
				s.BorderColor(func() s.Color { return a.currentTheme().SubtleBorder }),
				s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Of(s.Padding(0, t.Space(1.5)), s.Radius(t.Radius))
				}),
			).Children(func() {
			ui.Row().Style(s.Gap(func() float32 { return c.Theme().Space(0.75) }), s.Align(s.Center)).Children(func() {
				uikit.Icon(icons.ShieldAlert()).Style(
					s.Width(11),
					s.Height(11),
					s.TextColor(func() s.Color { return a.currentTheme().ReviewPending }),
				)
				uikit.Text(label).Style(
					s.FontSize(11.5),
					s.TextColor(func() s.Color { return a.currentTheme().ReviewPending }),
					s.SingleLine(true),
				)
			})
		}).OnClick(func() {
			if p.activeViewValue() == ViewLog && p.ReviewFilter == "unreviewed" {
				p.ReviewFilter = ""
			} else {
				p.ReviewFilter = "unreviewed"
				a.setActiveView(p, ViewLog)
			}
			if p.ReviewFilterSig != nil {
				p.ReviewFilterSig.Set(p.ReviewFilter)
			}
			p.bumpData()
		})
	}
}

func (a *App) renderStatusBarMessage(p *ProjectUIState) {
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
		uikit.Text(msg).Style(s.SingleLine(true), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }))
	case statusErr != "":
		uikit.Text(statusErr).Style(s.SingleLine(true), s.Ellipsis("…"), s.TextColor(s.Palette.Danger), s.MaxWidth(420)).Tooltip(statusErr)
	case p != nil && (p.chunkRevert.syncing || len(p.chunkRevert.pending) > 0):
		msg := a.tr.T("status.syncing_ops")
		if n := len(p.chunkRevert.pending); n > 0 {
			msg = a.tr.Tf("status.syncing_ops_queued", n)
		}
		uikit.Text(msg).Key("status-syncing-ops").Style(s.SingleLine(true), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }))
	case p != nil && p.ReviewStoreErr != "":
		uikit.Text(a.tr.T("err.review_store_unavailable")).Style(s.SingleLine(true), s.TextColor(s.Palette.Warning)).Tooltip(p.ReviewStoreErr)
	case toastMsg != "":
		uikit.Text(toastMsg).Style(s.SingleLine(true), s.Ellipsis("…"), s.TextColor(s.Palette.Success), s.MaxWidth(360))
	default:
		uikit.Text(a.tr.T("status.ready")).Style(s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
	}
}

func (a *App) renderConsoleDrawer() {
	c := ui.Current()
	ui.Column().Key("console-drawer").Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(func() s.Color { return a.currentTheme().ConsoleBg }),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Background(s.Palette.Surface),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Of(s.Padding(t.Space(1.5), t.Space(2.5)), s.Gap(t.Space(2)))
			}),
		).Children(func() {
			uikit.Icon(icons.Terminal()).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
			uikit.Text(a.tr.T("console.title")).Style(s.FontWeight(s.Bold), s.SingleLine(true))
			ui.Spacer()
			uikit.Button(a.tr.T("console.clear"), uikit.ButtonGhost).Style(
				s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Padding(t.Space(0.5), t.Space(2))
				}),
			).OnClick(func() {
				a.runner.ClearLogs()
				a.setCommandLogs(nil)
				a.selectedLogID = 0
				a.selectedLogIDSig.Set(0)
			})
			uikit.Button(a.tr.T("console.close"), uikit.ButtonGhost).Style(
				s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Padding(t.Space(0.5), t.Space(2))
				}),
			).OnClick(func() {
				a.setConsoleOpen(false)
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))

		ui.Show(func() bool { return len(a.commandLogsSig.Get()) == 0 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				uikit.Text(a.tr.T("console.empty")).Style(s.TextColor(s.Palette.TextMuted))
			})
		}, func() {
			ui.SplitPercent(a.consoleSplitRatioSig, func() {
				a.renderConsoleList()
			}, func() {
				a.renderConsoleDetail()
			}).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
		})
	})
}

func (a *App) renderConsoleList() {
	// 最新条目显示在最前。
	items := ui.NewMemoFunc(func() []jj.CommandLogEntry {
		logs := a.commandLogsSig.Get()
		out := slices.Clone(logs)
		slices.Reverse(out)
		return out
	}, nil)
	cols := []ui.TableColumn{
		{ID: "time", Title: "Time", Width: 72, Fixed: true},
		{ID: "code", Title: "Exit", Width: 44, Fixed: true},
		{ID: "cmd", Title: "Command"},
		{ID: "dur", Title: "Dur", Width: 64, Fixed: true, Align: s.End},
	}
	ui.Table(items, func(e jj.CommandLogEntry) uint64 { return e.ID }, cols, func(entry jj.CommandLogEntry, col int) {
		mutedOrText := func() s.Color {
			if a.selectedLogIDSig.Get() == entry.ID {
				return cColorText()
			}
			return cColorMuted()
		}
		mono := func() string { return a.currentTheme().MonoFont.Family }
		switch col {
		case 0:
			uikit.Text(entry.Timestamp.Format("15:04:05")).Style(s.Font(mono), s.TextColor(mutedOrText), s.SingleLine(true))
		case 1:
			clr := s.Palette.Success
			if entry.ExitCode != 0 {
				clr = s.Palette.Danger
			}
			uikit.Text(fmt.Sprintf("%d", entry.ExitCode)).Style(s.Font(mono), s.TextColor(clr), s.SingleLine(true))
		case 2:
			cmdText := entry.Command
			if entry.TargetChanges != "" {
				cmdText = "[Change ID: " + entry.TargetChanges + "] " + cmdText
			}
			uikit.Text(cmdText).Style(s.Font(mono), s.SingleLine(true), s.Ellipsis("…"))
		case 3:
			uikit.Text(fmt.Sprintf("%dms", entry.Duration.Milliseconds())).Style(s.Font(mono), s.TextColor(mutedOrText), s.SingleLine(true))
		}
	}).Select(a.selectedLogIDSig).RowHeight(24).Style(s.Width(s.Fill), s.Height(s.Fill))
}

func cColorText() s.Color  { return ui.Current().Theme().Text }
func cColorMuted() s.Color { return ui.Current().Theme().TextMuted }

func (a *App) renderConsoleDetail() {
	c := ui.Current()
	selected := ui.NewMemoFunc(func() *jj.CommandLogEntry {
		logs := a.commandLogsSig.Get()
		id := a.selectedLogIDSig.Get()
		for i := range logs {
			if logs[i].ID == id {
				entry := logs[i]
				return &entry
			}
		}
		if len(logs) > 0 {
			entry := logs[len(logs)-1]
			return &entry
		}
		return nil
	}, nil)

	ui.ScrollView().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(s.Padding(t.Space(2)), s.Gap(t.Space(1)))
		}),
	).Children(func() {
		ui.DynamicOn(func() uint64 {
			if sel := selected.Get(); sel != nil {
				return sel.ID
			}
			return 0
		}, func(_ uint64) {
			sel := selected.Peek()
			if sel == nil {
				uikit.Text(a.tr.T("console.select_hint")).Style(s.TextColor(s.Palette.TextMuted))
				return
			}
			mono := func() string { return a.currentTheme().MonoFont.Family }
			if sel.TargetChanges != "" {
				uikit.Text("Change ID: " + sel.TargetChanges).Style(
					s.Font(mono),
					s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }),
				)
			}
			uikit.Text(sel.Command).Style(s.Font(mono), s.FontWeight(s.Bold))
			if sel.Err != "" {
				uikit.Text(sel.Err).Style(s.Font(mono), s.TextColor(s.Palette.Danger))
			}
			if strings.TrimSpace(sel.Stderr) != "" {
				uikit.Text(strings.TrimSpace(sel.Stderr)).Style(s.Font(mono), s.TextColor(s.Palette.Warning))
			}
			if strings.TrimSpace(sel.Stdout) != "" {
				uikit.Text(strings.TrimSpace(sel.Stdout)).Style(s.Font(mono), s.TextColor(s.Palette.TextMuted))
			}
		})
	})
}
