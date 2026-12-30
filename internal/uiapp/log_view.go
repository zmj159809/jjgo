package uiapp

import (
	"fmt"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/review"
	"jjgo/internal/theme"
	"jjgo/internal/uiapp/query"
	"jjgo/internal/uikit"
)

func graphChangeIDParts(rev jj.Revision) (prefix, rest string) {
	id := rev.DisplayChangeID()
	prefix = rev.ChangeIDShort
	if prefix == "" {
		return "", id
	}
	if rest, ok := strings.CutPrefix(id, prefix); ok {
		return prefix, rest
	}
	// 常规显示 8 个字符；保留更长的唯一前缀。
	if len(prefix) > 8 && strings.HasPrefix(rev.ChangeID, prefix) {
		return prefix, id[8:]
	}
	return "", id
}

func (a *App) renderWelcomeView() {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Padding(t.Space(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("welcome-view").Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(t.Space(6))).Children(func() {
		// TODO(mygo 1.0): .Padding(t.Space(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(600), s.MaxWidth(600), s.Padding(t.Space(6)), s.Gap(t.Space(4)), s.Background(s.Palette.
			Surface), s.BorderWidth(1), s.BorderColor(a.theme.SubtleBorder), s.Radius(panelRadius+4)).Children(func() {
			// 1. 渲染应用标题与主操作按钮组（打开/GitHub 导入/初始化）。
			a.renderWelcomeHeroActions()
			// TODO(mygo 1.0): .Background(a.theme.PanelDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.theme.PanelDivider))
			// 2. 渲染最近打开项目列表（移除操作延迟到循环外执行）。
			a.renderWelcomeRecentProjects()
			// TODO(mygo 1.0): .Background(a.theme.PanelDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.theme.PanelDivider))
			// 3. 渲染底部设置与快捷键快捷链接。
			a.renderWelcomeFooterLinks()
		})
	})
}

func (a *App) renderWelcomeHeroActions() {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Gap(t.Space(3)), s.Align(s.Center)).Children(func() {
		a.renderAppLogo(52)
		// TODO(mygo 1.0): .Gap(t.Space(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(0.5))).Children(func() {
			uikit.Text(a.tr.T("welcome.heading")).Bold().FontSize(19)
			uikit.Text(a.tr.T("welcome.desc")).TextColor(s.Palette.TextMuted).FontSize(12.5)
		})
	})

	// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1.5)), s.Wrap(true)).Children(func() {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if uikit.Button(c.Key("welcome-open-btn"), "", uikit.ButtonPrimary).
			Padding(t.Space(1.25), t.Space(2.5)).
			Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(1.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Gap(t.Space(1.25)), s.Align(s.Center)).Children(func() {
					uikit.Icon(icons.FolderOpen()).Size(14, 14)
					uikit.Text(a.tr.T("toolbar.open_local")).Bold().SingleLine()
				})
			}).Clicked() {
			a.promptOpenDirectory()
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if uikit.Button(c.Key("welcome-gh-btn"), "", uikit.ButtonSecondary).
			Padding(t.Space(1.25), t.Space(2.5)).
			Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(1.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Gap(t.Space(1.25)), s.Align(s.Center)).Children(func() {
					uikit.Icon(icons.CloudDownload()).Size(14, 14)
					uikit.Text(a.tr.T("gh.launch")).SingleLine()
				})
			}).Clicked() {
			a.importUI.open = true
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if uikit.Button(c.Key("welcome-init-btn"), "", uikit.ButtonOutline).
			Padding(t.Space(1.25), t.Space(2.25)).
			Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(1.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Gap(t.Space(1.25)), s.Align(s.Center)).Children(func() {
					uikit.Icon(icons.FolderPlus()).Size(14, 14)
					uikit.Text(a.tr.T("welcome.init_btn")).SingleLine()
				})
			}).Clicked() {
			a.initRepoInDirectory()
		}
	})
}

func (a *App) renderWelcomeRecentProjects() {
	c := ui.Current()
	t := c.Theme()
	uikit.Text(a.tr.T("welcome.recent")).Bold().FontSize(13)
	if len(a.cfg.Projects) == 0 {
		uikit.Text(a.tr.T("welcome.no_recent")).TextColor(s.Palette.TextMuted)
		return
	}
	removeRecentID := ""
	// TODO(mygo 1.0): .Gap(t.Space(1.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1.25))).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, proj := range a.cfg.Projects {
			if i >= 6 {
				break
			}
			pr := proj
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("recent-row-"+pr.ID).Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Align(s.Center)).Children(func() {
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				rowBtn := uikit.Button(c.Key("recent-"+pr.ID), "", uikit.ButtonGhost).
					Grow(1).MinWidth(0).Padding(t.Space(1.25), t.Space(2)).Background(s.Palette.Background).Border(1, a.theme.SubtleBorder).Radius(t.Radius).
					Children(func() {
						// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
							uikit.Icon(icons.FolderGit2()).Size(14, 14).TextColor(a.theme.SelectedAccent)
							uikit.Text(pr.Name).Bold().SingleLine()
							uikit.Text(pr.Path).TextColor(s.Palette.TextMuted).FontSize(12).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
						})
					})
				if rowBtn.Clicked() {
					a.OpenDirectory(pr.Path)
				}
				if a.projects[pr.ID] == nil {
					removeLabel := a.tr.Tf("welcome.remove_recent_named", pr.Name)
					removeBtn := uikit.Button(c.Key("recent-remove-"+pr.ID), "", uikit.ButtonGhost).
						Size(34, 34).Padding(0).Center().Radius(t.Radius).
						Label(removeLabel).
						Tooltip(a.tr.T("welcome.remove_recent") + "\n" + a.tr.T("welcome.remove_recent_hint"))
					removeBtn.Children(func() {
						uikit.Icon(icons.Trash()).Size(13, 13).TextColor(s.Palette.Danger)
					})
					if removeBtn.Clicked() {
						removeRecentID = pr.ID
					}
				}
			})
		}
	})
	if removeRecentID != "" {
		a.removeRecentProject(removeRecentID)
	}
}

func (a *App) renderWelcomeFooterLinks() {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
		uikit.Text(a.tr.T("welcome.quick_links")).FontSize(12).TextColor(s.Palette.TextMuted)
		ui.Spacer()
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		if uikit.Button(c.Key("welcome-settings"), a.tr.T("toolbar.settings"), uikit.ButtonGhost).
			Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
			a.openSettingsDialog(SettingsTabAppearance)
		}
		if uikit.Button(c.Key("welcome-shortcuts"), a.tr.T("welcome.shortcuts"), uikit.ButtonGhost).
			Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
			a.openSettingsDialog(SettingsTabShortcuts)
		}
	})
}

func (a *App) renderLogView(p *ProjectUIState) {
	// TODO(mygo 1.0): ui.SplitPercent takes a signal in 1.0, not a pointer: keep p.RefsSplitRatio in a *ui.Signal and pass it
	// TODO(mygo 1.0): SplitReset is a split's .Reset in 1.0, called before Style
	ui.SplitPercent(&p.RefsSplitRatio, func() {
		a.renderRefsSidebar(p)
	}, func() {
		// TODO(mygo 1.0): ui.SplitPercent takes a signal in 1.0, not a pointer: keep p.LogSplitRatio in a *ui.Signal and pass it
		ui.SplitPercent(&p.LogSplitRatio, func() {
			a.renderLogCenterPane(p)
		}, func() {
			a.renderLogRightPane(p)
		}).Key("log-main-split").
			SplitReset(56).Style(s.Width(s.Fill), s.Height(s.Fill))
	}).Key("repository-sidebar-split").
		SplitReset(20).Style(s.Width(s.Fill), s.Height(s.Fill))
}

func (a *App) renderLogCenterPane(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	p.logDropHover = ""
	// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("log-left-pane").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(a.theme.SubtleBorder), s.Radius(panelRadius), s.Overflow(s.Clip)).Children(func() {
		// 1. 渲染搜索框、正则/大小写/Diff 开关、预设、收藏、审核筛选与多选操作横幅。
		a.renderLogToolbarAndBanners(p)

		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))

		// 2. 获取可见修订与泳道图；若为空则显示提示并按需保留分页栏。
		visRevs, visGraph := p.visibleLogRevisions(a.cfg.SelfEmailAliases)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(visRevs) == 0 {
			// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Padding(t.Space(4))).Children(func() {
				uikit.Text(a.tr.T("log.empty_revs")).TextColor(s.Palette.TextMuted)
			})
			if p.LogHasMore {
				a.renderLogPaginationBar(p)
			}
			return
		}

		// 3. 配置拖拽、右键菜单并渲染日志泳道表。
		a.renderLogTable(p, visRevs, visGraph)

		// 4. 若仍有更多历史修订则渲染底部分页栏。
		if p.LogHasMore {
			a.renderLogPaginationBar(p)
		}
	})
}

func (a *App) renderLogToolbarAndBanners(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	// 单独绑定草稿：watcher 刷新不得提交输入到一半的表达式。
	apply := func() {
		queryStr := query.LogSearchRevsetWithScope(p.LogSearchText, p.LogSearchRegex, p.LogSearchCase, p.LogSearchDiff)
		if queryStr == p.RevsetQuery && len(p.TrackedGraphBookmarks) == 0 {
			return
		}
		p.TrackedGraphBookmarks = nil
		p.LogLimitOverride = 0
		p.RevsetQuery, p.RevsetPreset = queryStr, ""
		if queryStr == "" {
			p.RevsetPreset = "default"
		}
		a.RefreshLogOnly(p)
	}
	// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(2)), s.Gap(t.Space(1.5)), s.Background(s.Palette.Background)).Children(func() {
		a.renderLogSearchRow(p, apply)
		a.renderLogFilterRow(p)
		a.renderLogSelectionBanner(p)
	})
}

func (a *App) renderLogSearchRow(p *ProjectUIState, apply func()) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1.5)), s.Align(s.Center)).Children(func() {
		ui.Column().Key("revset-search-wrap").Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			inp := uikit.TextBox(&p.LogSearchText, uikit.TextBoxOptions{
				LeadingIcon: icons.Search(),
			}).Bind(&a.logSearchHandle).Placeholder(a.tr.T("log.search_placeholder")).FillWidth()
			if inp.Submitted() {
				apply()
			}
		})
		toggle := func(key, label string, on *bool) {
			v := uikit.ButtonGhost
			if *on {
				v = uikit.ButtonPrimary
			}
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			uikit.Button(c.Key(key), label, v).Tooltip(a.tr.T(key)).Padding(t.Space(1), t.Space(1.5)).OnClick(func() { *on = !*on; apply() })
		}
		toggle("log.regex", ".*", &p.LogSearchRegex)
		toggle("log.case", "Aa", &p.LogSearchCase)
		toggle("log.diff_search", "Diff", &p.LogSearchDiff)
		if !p.LogSearchRegex && !p.LogSearchDiff && query.IsLogRevset(p.LogSearchText) {
			run := uikit.Button(c.Key("apply-revset"), "Revset", uikit.ButtonOutline).Tooltip(a.tr.T("log.run_revset"))
			if run.Clicked() {
				apply()
			}
		}
		if p.LogSearchText != "" || p.RevsetQuery != "" {
			if uikit.Button(a.tr.T("log.search_clear"), uikit.ButtonGhost).Padding(t.Space(1), t.Space(2)).Clicked() {
				p.TrackedGraphBookmarks = nil
				p.LogLimitOverride = 0
				p.RevsetQuery, p.LogSearchText = "", ""
				p.RevsetPreset = "default"
				a.RefreshLogOnly(p)
			}
		}
	})
}

func (a *App) renderLogFilterRow(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1.5)), s.Align(s.Center)).Children(func() {
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("log-left-filters").Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			presets := []struct {
				id     string
				revset string
				label  string
			}{
				{"default", "", a.tr.T("log.preset.default")},
				{"all", "all()", a.tr.T("log.preset.all")},
				{"ancestors", "::@", a.tr.T("log.preset.ancestors")},
				{"mine", "mine()", a.tr.T("log.preset.mine")},
				{"conflicts", "conflicts()", a.tr.T("log.preset.conflicts")},
			}
			for _, pr := range presets {
				active := p.RevsetPreset == pr.id && len(p.TrackedGraphBookmarks) == 0
				variant := uikit.ButtonOutline
				if active {
					variant = uikit.ButtonSecondary
				}
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				btn := uikit.Button(c.Key("preset-"+pr.id), pr.label, variant).Padding(t.Space(0.5), t.Space(1.75))
				if pr.revset != "" {
					btn.Tooltip(pr.revset)
				}
				if btn.Clicked() {
					p.TrackedGraphBookmarks = nil
					p.LogLimitOverride = 0
					if active && pr.id != "default" {
						p.RevsetPreset = "default"
						p.RevsetQuery = ""
						p.LogSearchText, p.LogSearchRegex = "", false
					} else {
						p.RevsetPreset = pr.id
						p.RevsetQuery = pr.revset
						p.LogSearchText, p.LogSearchRegex = pr.revset, false
					}
					a.RefreshLogOnly(p)
				}
			}
			a.renderSavedRevsetMenu(p)
			if n := len(p.TrackedGraphBookmarks); n != 0 {
				uikit.Button(c.Key("clear-bookmark-filter"), a.tr.Tf("refs.clear_filter", n), uikit.ButtonSecondary).
					OnClick(func() {
						p.TrackedGraphBookmarks = nil
						p.LogLimitOverride = 0
						a.RefreshLogOnly(p)
					})
			}
		})

		a.renderLogReviewControls(p)
	})
}

func (a *App) renderLogReviewControls(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	activeFilter := p.ReviewFilter
	if activeFilter == "all" || activeFilter == "stale" {
		activeFilter = ""
	}
	reviewFilters := []struct {
		id    string
		label string
	}{
		{"others", a.tr.T("review.filter.others")},
		{"unreviewed", a.tr.T("review.filter.unreviewed")},
		{"pending", a.tr.T("review.filter.pending")},
		{"confirmed", a.tr.T("review.filter.confirmed")},
	}
	activeFilterLabel := ""
	for _, rf := range reviewFilters {
		if rf.id == activeFilter {
			activeFilterLabel = rf.label
			break
		}
	}
	filterActive := activeFilterLabel != ""
	syncDisabled := p.Loading || p.ReviewBusy || p.ReviewStore == nil || len(p.Remotes) == 0

	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("log-review-controls").Style(s.NoShrink(true), s.Gap(t.Space(1)), s.Align(s.Center)).Children(func() {
		filterVariant := uikit.ButtonGhost
		filterText := a.tr.T("review.filter_placeholder")
		if filterActive {
			filterVariant = uikit.ButtonSecondary
			filterText = a.tr.T("review.filter_prefix") + ": " + activeFilterLabel
		}
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		filterBtn := uikit.Button(c.Key("rev-filter-menu"), "", filterVariant).
			Height(26).Padding(0, t.Space(1.5)).Radius(t.Radius).
			Label(filterText).
			Tooltip(filterText)
		if !filterActive {
			bg := s.Palette.Surface
			if !filterBtn.IsDisabled() {
				switch {
				case filterBtn.Pressed():
					bg = s.Palette.SurfacePressed
				case filterBtn.Hovered():
					bg = s.Palette.SurfaceHover
				}
			}
			filterBtn.Background(bg).Border(1, a.theme.SubtleBorder)
		}
		filterBtn.Children(func() {
			// TODO(mygo 1.0): .Gap(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Gap(t.Space(0.75)), s.Align(s.Center)).Children(func() {
				iconClr := s.Palette.TextMuted
				if filterActive {
					iconClr = a.theme.SelectedAccent
				}
				uikit.Icon(icons.ShieldCheck()).Size(12, 12).TextColor(iconClr)
				uikit.Text(filterText).FontSize(12).SingleLine()
				uikit.Icon(icons.ChevronDown()).Size(11, 11).TextColor(s.Palette.TextMuted)
			})
		})
		uikit.MenuButton(filterBtn, func(m *uikit.Menu) {
			for _, rf := range reviewFilters {
				label := rf.label
				if rf.id == activeFilter {
					label = "✓ " + label
				}
				if m.Item(label).Chosen() {
					if p.ReviewFilter == rf.id {
						p.ReviewFilter = ""
					} else {
						p.ReviewFilter = rf.id
					}
				}
			}
		})

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if p.GitRefBackend != nil {
			syncTooltip := a.tr.T("review.sync_button")
			if len(p.Remotes) == 0 {
				syncTooltip = a.tr.T("review.push_no_remote")
			}
			uikit.Button(c.Key("rev-sync-btn"), "", uikit.ButtonGhost).
				Height(26).Padding(0, t.Space(1.5)).Radius(t.Radius).
				Border(1, a.theme.SubtleBorder).Background(s.Palette.Surface).
				Disabled(syncDisabled).
				Label(a.tr.T("review.sync_button")).
				Tooltip(syncTooltip).
				Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Gap(t.Space(0.75)), s.Align(s.Center)).Children(func() {
						uikit.Icon(icons.CloudUpload()).Size(12, 12).TextColor(s.Palette.TextMuted)
						uikit.Text(a.tr.T("review.sync_button")).FontSize(12).SingleLine()
					})
				}).
				OnClick(func() { a.pushReviewRecords(p) })
		}
	})
}

func (a *App) renderLogSelectionBanner(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	// 固定对比基线或双行/多行多选操作横幅
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if cmpFrom, cmpTo, ok := p.selectedCompareRevisions(); ok {
		// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("multi-sel-banner").Style(s.Width(s.Fill), s.Padding(t.Space(1), t.Space(2)), s.Gap(t.Space(2)), s.Align(s.Center), s.Background(s.Palette.
			Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Accent), s.Radius(t.Radius)).Children(func() {
			uikit.Text(fmt.Sprintf("%s %s ↔ %s", a.tr.T("compare.selected_banner"), cmpFrom.DisplayChangeID(), cmpTo.DisplayChangeID())).
				FontSize(12).Bold().Grow(1).MinWidth(0)
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			if uikit.Button(c.Key("banner-compare-2"), a.tr.T("compare.selected_compare"), uikit.ButtonPrimary).
				Padding(t.Space(0.5), t.Space(1.75)).Clicked() {
				a.openCompare(p, cmpFrom.CommitID, cmpTo.CommitID)
			}
			if uikit.Button(c.Key("banner-merge-2"), a.tr.T("compare.selected_merge"), uikit.ButtonOutline).
				Padding(t.Space(0.5), t.Space(1.75)).Clicked() {
				a.openMergeDialogParents(p, []string{cmpFrom.CommitID, cmpTo.CommitID})
			}
			if uikit.Button(c.Key("banner-parallelize-2"), a.tr.T("action.parallelize"), uikit.ButtonOutline).
				Padding(t.Space(0.5), t.Space(1.75)).Clicked() {
				a.promptParallelize(p)
			}
		})
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if chosen := p.selectedRevisionsOldestFirst(); p.LogSelection.Len() > 2 && len(chosen) > 2 {
		// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("multi-sel-n-banner").Style(s.Width(s.Fill), s.Padding(t.Space(1), t.Space(2)), s.Gap(t.Space(2)), s.Align(s.Center), s.Background(s.Palette.
			Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Accent), s.Radius(t.Radius)).Children(func() {
			uikit.Text(a.tr.Tf("merge.selected_n", len(chosen))).
				FontSize(12).Bold().Grow(1).MinWidth(0)
			if uikit.Button(c.Key("banner-merge-n"), a.tr.T("merge.selected_n_btn"), uikit.ButtonPrimary).
				Padding(t.Space(0.5), t.Space(1.75)).Clicked() {
				ids := make([]string, len(chosen))
				for i, r := range chosen {
					ids[i] = r.CommitID
				}
				a.openMergeDialogParents(p, ids)
			}
			if uikit.Button(c.Key("banner-parallelize-n"), a.tr.T("action.parallelize"), uikit.ButtonOutline).
				Padding(t.Space(0.5), t.Space(1.75)).Clicked() {
				a.promptParallelize(p)
			}
		})
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.CompareBaseCommitID != "" {
		// TODO(mygo 1.0): .Padding(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("pinned-base-banner").Style(s.Width(s.Fill), s.Padding(t.Space(0.75), t.Space(2)), s.Gap(t.Space(2)), s.Align(s.Center), s.Background(s.Palette.
			Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.Radius(t.Radius)).Children(func() {
			uikit.Text(a.tr.Tf("compare.base_pinned", p.CompareBaseLabel)).FontSize(12).TextColor(s.Palette.TextMuted).Grow(1).MinWidth(0)
			if p.SelectedCommitID != "" && p.SelectedCommitID != p.CompareBaseCommitID {
				if uikit.Button(c.Key("banner-cmp-base"), a.tr.T("compare.with_base"), uikit.ButtonOutline).
					Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
					a.openCompare(p, p.CompareBaseCommitID, p.SelectedCommitID)
				}
			}
			if uikit.Button(c.Key("banner-clear-base"), a.tr.T("log.search_clear"), uikit.ButtonGhost).
				Padding(t.Space(0.5), t.Space(1.25)).Clicked() {
				p.CompareBaseCommitID = ""
				p.CompareBaseLabel = ""
			}
		})
	}
}

func (a *App) renderLogTable(p *ProjectUIState, visRevs []jj.Revision, visGraph []jj.GraphRow) {
	c := ui.Current()
	p.LogList.RowHeight = theme.RowHeight(a.cfg.RowDensity)
	p.LogList.Selected = &p.SelectedRow
	p.LogList.Selection = &p.LogSelection
	p.LogList.SelectionColor = s.Palette.Selection
	p.LogList.Key = func(row int) any {
		return visRevs[row].CommitID
	}
	a.configureLogDrag(p, visRevs)
	// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	services := c.Services()
	p.LogList.CellMenu = func(m *ui.Menu, row, _ int) {
		a.buildLogRowContextMenu(m, p, visRevs, row, services)
	}
	graphW := graphColumnWidth(visGraph)
	cols := []ui.TableColumn{
		{ID: "graph", Title: a.tr.T("log.col.graph"), Width: graphW, MinWidth: 52, MaxWidth: 180},
		{ID: "change", Title: a.tr.T("log.col.change"), Width: 90, MinWidth: 74},
		{ID: "summary", Title: a.tr.T("log.col.summary")},
		{ID: "author", Title: a.tr.T("log.col.author"), Width: 110, MinWidth: 70},
		{ID: "time", Title: a.tr.T("log.col.time"), Width: 130, MinWidth: 90},
	}

	// TODO(mygo 1.0): ui.Table takes the items and a key in 1.0, not a *ListState: ui.Table(items, key, columns, func(it T, col int) { … }); selection is .Select or .SelectMany
	tbl := ui.Table(&p.LogList, cols, len(visRevs), func(row, col int) {
		rev := visRevs[row]
		selected := row == p.SelectedRow || p.LogSelection.Has(rev.CommitID)
		prefixClr, restClr, summaryClr, metaClr := a.logRowColors(rev, selected)
		cell := ui.Row().Key(fmt.Sprintf("log-drop-%s-%d", rev.CommitID, col)).Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center))
		cell.Children(func() {
			switch col {
			case 0:
				var gr jj.GraphRow
				if row < len(visGraph) {
					gr = visGraph[row]
				}
				th := a.theme
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(painter *ui.Painter, bounds ui.Rect) {
					drawGraphCell(painter, bounds, gr, th)
				})
			case 1:
				prefix, rest := graphChangeIDParts(rev)
				// TODO(mygo 1.0): .Font(a.theme.MonoFont.Family) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.RichText(func() {
					ui.Text(prefix).Style(s.TextColor(prefixClr), s.FontWeight(700))
					ui.Text(rest).Style(s.TextColor(restClr))
				}).
					Style(s.Font(a.theme.MonoFont.Family), s.SingleLine(true), s.Ellipsis("…"))
			case 2:
				a.renderLogSummaryCell(p, rev, selected, summaryClr)
			case 3:
				author := rev.AuthorName
				if author == "" {
					author = rev.AuthorEmail
				}
				uikit.Text(author).TextColor(metaClr).SingleLine().Ellipsis("…")
			case 4:
				uikit.Text(query.ShortTime(rev.AuthorTime)).Font(a.theme.MonoFont.Family).TextColor(metaClr).SingleLine()
			}
		})
		// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if d, ok := ui.DragOver[*logRowDrag](cell); ok && a.dropTargetValid(p, d, rev) {
			p.logDropHover = rev.CommitID
		}
		hoverID := rev.CommitID
		hoverClr := s.Palette.Accent.Alpha(0.18)
		cell.Draw(func(painter *ui.Painter, bounds ui.Rect) {
			if p.logDropHover == hoverID {
				painter.Fill(bounds, hoverClr, 0)
			}
		})
		// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if d, ok := ui.Drop[*logRowDrag](cell); ok {
			a.openDropActionDialog(p, d, rev)
		}
	}).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))

	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if tbl.Changed() && p.SelectedRow >= 0 && p.SelectedRow < len(visRevs) {
		a.onSelectLogRevision(p, p.SelectedRow, visRevs[p.SelectedRow])
	}
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
func (a *App) buildLogRowContextMenu(m *ui.Menu, p *ProjectUIState, visRevs []jj.Revision, row int, services ui.Services) {
	if row < 0 || row >= len(visRevs) {
		return
	}
	r := visRevs[row]
	if p.SelectedCommitID != r.CommitID {
		a.onSelectLogRevision(p, row, r)
	}
	m.Item(a.tr.T("detail.action.new")).Disabled(p.Loading).OnClick(func() {
		a.execNew(p, r.CommitID)
	})
	m.Item(a.tr.T("detail.action.edit")).Disabled(p.Loading || r.Immutable || r.CurrentWorkingCopy).OnClick(func() {
		a.execEdit(p, r.CommitID)
	})
	m.Item(a.tr.T("detail.action.describe")).Disabled(p.Loading || r.Immutable).OnClick(func() {
		a.openDescribeDialog(p, r)
	})
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if r.Conflict && m.Item(a.tr.T("merge.open")).Disabled(p.Loading).Chosen() {
		a.openConflictView(p, r)
	}
	m.Item(a.tr.T("detail.copy_change")).Disabled(r.ChangeID == "").OnClick(func() {
		services.WriteClipboard(r.DisplayChangeID())
		a.pushToast(uikit.ToastSuccess, a.tr.T("toast.copied"))
	})
	wc := p.WorkingCopy
	disableWCAction := p.Loading || wc == nil || wc.Immutable || wc.Root || wc.CommitID == r.CommitID
	m.Item(a.tr.T("node.rebase")).Disabled(disableWCAction).OnClick(func() {
		a.promptRebaseHere(p, r)
	})
	m.Separator()
	m.Submenu(a.tr.T("log.menu.compare"), func(m *ui.Menu) {
		disableCompareWC := p.OpID == "" || wc == nil || wc.CommitID == "" || wc.CommitID == r.CommitID || r.CurrentWorkingCopy
		m.Item(a.tr.T("compare.with_working_copy")).Disabled(disableCompareWC).OnClick(func() {
			if !disableCompareWC {
				a.openCompare(p, r.CommitID, wc.CommitID)
			}
		})
		m.Item(a.tr.T("history.evolution")).Disabled(r.Root || p.OpID == "").OnClick(func() {
			a.openHistoryDialog(p, r.CommitID, "", false)
		})
		// TODO(mygo 1.0): this handler changes p.CompareBaseCommitID, p.CompareBaseLabel, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		m.Item(a.tr.T("compare.set_base")).OnClick(func() {
			p.CompareBaseCommitID = r.CommitID
			p.CompareBaseLabel = r.DisplayChangeID()
		})
		if p.CompareBaseCommitID != "" && p.CompareBaseCommitID != r.CommitID {
			m.Item(a.tr.T("compare.with_base")).OnClick(func() {
				a.openCompare(p, p.CompareBaseCommitID, r.CommitID)
			})
		}
	})
	m.Submenu(a.tr.T("log.menu.rewrite"), func(m *ui.Menu) {
		m.Item(a.tr.T("action.squash")).Disabled(p.Loading || r.Immutable || r.Root).OnClick(func() {
			a.openSquashDialog(p, r, nil)
		})
		m.Item(a.tr.T("action.split")).Disabled(p.Loading || r.Immutable || r.Root).OnClick(func() {
			a.openSplitDialog(p, r, nil)
		})
		m.Item(a.tr.T("action.simplify_parents")).Disabled(p.Loading || r.Immutable || r.Root || len(r.Parents) < 2).OnClick(func() {
			a.execSimplifyParents(p, r.CommitID)
		})
		m.Item(a.tr.T("action.duplicate")).Disabled(p.Loading || r.Root).OnClick(func() {
			a.openDuplicateDialog(p, r)
		})
		m.Item(a.tr.T("action.absorb")).Disabled(p.Loading || r.Immutable || r.Root).OnClick(func() {
			a.execAbsorb(p, r.CommitID)
		})
		m.Item(a.tr.T("action.fix")).Disabled(p.Loading || r.Immutable || r.Root).OnClick(func() {
			a.promptFix(p, r)
		})
		m.Item(a.tr.T("action.revert")).Disabled(p.Loading || r.Root).OnClick(func() {
			a.promptRevert(p, r)
		})
	})
	m.Submenu(a.tr.T("log.menu.bookmarks"), func(m *ui.Menu) {
		m.Item(a.tr.T("refs.create")).Disabled(p.Loading).OnClick(func() {
			a.openBookmarkCreateDialog(p, r.CommitID)
		})
		m.Item(a.tr.T("refs.advance")).Disabled(p.Loading).OnClick(func() {
			a.execBookmarkAdvance(p, nil, r.CommitID)
		})
		m.Separator()
		m.Item(a.tr.T("refs.workspace_from_change")).Disabled(p.Loading || r.Root).OnClick(func() {
			a.openWorkspaceCreateDialog(p, r.CommitID, p.revisionLabel(r.CommitID), "ws-"+r.DisplayChangeID())
		})
	})
	m.Submenu(a.tr.T("refs.tags"), func(m *ui.Menu) {
		m.Item(a.tr.T("refs.tag_create")).Disabled(p.Loading || r.Root).OnClick(func() {
			a.openTagCreateDialog(p, r.CommitID)
		})
		for _, tg := range p.localTagsForCommit(r.CommitID) {
			m.Item(a.tr.Tf("refs.tag_push_named", tg.Name)).Disabled(p.Loading || len(p.Remotes) == 0).OnClick(func() {
				a.openPushTagDialog(p, tg.Name)
			})
			m.Item(a.tr.Tf("refs.tag_delete_named", tg.Name)).Disabled(p.Loading).OnClick(func() {
				a.promptTagDelete(p, tg.Name)
			})
		}
	})
	m.Separator()
	m.Item(a.tr.T("detail.action.abandon")).Disabled(p.Loading || r.Immutable || r.Root).OnClick(func() {
		a.promptAbandon(p, r)
	})
}

func (a *App) renderLogPaginationBar(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	step := a.logLoadMoreStep()
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
	// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("log-pagination-bar").Style(s.Width(s.Fill), s.Padding(t.Space(1), t.Space(2)), s.Gap(t.Space(1.5)), s.Align(s.Center), s.Background(s.Palette.
		Background)).Children(func() {
		uikit.Text(a.tr.Tf("log.truncated_hint", len(p.Revisions))).
			FontSize(12).TextColor(s.Palette.TextMuted).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		if uikit.Button(c.Key("log-load-more"), a.tr.Tf("log.load_more", step), uikit.ButtonOutline).
			Padding(t.Space(0.5), t.Space(1.75)).Disabled(p.Loading).Clicked() {
			a.loadMoreLogRevisions(p)
		}
		if uikit.Button(c.Key("log-load-all"), a.tr.T("log.load_all"), uikit.ButtonGhost).
			Padding(t.Space(0.5), t.Space(1.75)).Disabled(p.Loading).Clicked() {
			a.loadAllLogRevisions(p)
		}
	})
}

func (a *App) logRowColors(rev jj.Revision, selected bool) (changePrefix, changeRest, summary, meta s.Color) {
	t := a.theme.UI
	if rev.Immutable || rev.Root {
		if selected {
			return t.Text.Alpha(0.84), t.TextMuted, t.Text.Alpha(0.84), t.TextMuted
		}
		return a.theme.Immutable, a.theme.Immutable.Alpha(0.72), a.theme.Immutable, a.theme.Immutable.Alpha(0.86)
	}
	if selected {
		return a.theme.SelectedAccent, t.Text, t.Text, t.Text
	}
	prefix := t.Accent
	if rev.CurrentWorkingCopy {
		prefix = a.theme.WorkingCopy
	}
	return prefix, t.TextMuted, t.Text, t.TextMuted
}

func (a *App) renderLogSummaryCell(p *ProjectUIState, rev jj.Revision, selected bool, summaryClr s.Color) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
		if rev.Immutable || rev.Root {
			lockClr := a.theme.Immutable
			if selected {
				lockClr = s.Palette.TextMuted
			}
			uikit.Icon(icons.Lock()).Size(11, 11).TextColor(lockClr).Tooltip(a.tr.T("badge.immutable_hint"))
		}
		if rev.CurrentWorkingCopy {
			a.renderCurrentWorkspaceBadge(p)
		}
		a.renderRevisionWorkspaceBadges(p, rev)
		for _, bm := range rev.LocalBookmarks {
			uikit.Badge(bm, uikit.BadgeOptions{Tone: uikit.BadgeSuccess})
		}
		for _, rbm := range rev.RemoteBookmarks {
			if a.cfg.HideGitTrackingRefs && isGitTrackingRef(rbm) {
				continue
			}
			uikit.Badge(rbm, uikit.BadgeOptions{Tone: uikit.BadgeNeutral})
		}
		for _, tag := range rev.Tags {
			if a.cfg.HideGitTrackingRefs && isGitTrackingRef(tag) {
				continue
			}
			uikit.Badge(tag, uikit.BadgeOptions{Tone: uikit.BadgeNeutral})
		}
		if rev.Conflict {
			uikit.Badge(a.tr.T("badge.conflict"), uikit.BadgeOptions{Tone: uikit.BadgeDanger})
		}
		if rev.Divergent {
			uikit.Badge(a.tr.T("badge.divergent"), uikit.BadgeOptions{Tone: uikit.BadgeWarning})
		}
		if rev.Empty && !rev.Root {
			uikit.Badge(a.tr.T("badge.empty"))
		}
		if isOther, eff := p.evaluateReview(rev, a.cfg.SelfEmailAliases); isOther {
			a.renderReviewBadge("", eff)
		}

		summary := rev.Summary()
		if summary == "" {
			if rev.Root {
				summary = "(root)"
			} else {
				summary = a.tr.T("log.no_description")
			}
			emptyClr := s.Palette.TextMuted
			if rev.Immutable || rev.Root {
				emptyClr = summaryClr
			} else if selected {
				emptyClr = s.Palette.Text
			}
			uikit.Text(summary).TextColor(emptyClr).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		} else {
			el := uikit.Text(summary).TextColor(summaryClr).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			if rev.CurrentWorkingCopy {
				el.Bold()
			}
		}
	})
}

func (a *App) renderCurrentWorkspaceBadge(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	tooltip := a.tr.T("badge.working_copy")
	if ws := p.currentWorkspace(); ws != nil {
		if ws.Root != "" {
			tooltip = a.tr.Tf("badge.workspace_tooltip_path", ws.Name, ws.Root)
		} else {
			tooltip = a.tr.Tf("badge.workspace_tooltip", ws.Name)
		}
	}
	// TODO(mygo 1.0): .Gap(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(a.theme.WorkingCopy) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(a.theme.WorkingCopy) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Align(s.Center), s.Gap(t.Space(0.75)), s.NoShrink(true), s.Padding(2, 7), s.Radius(t.Space(3)), s.Background(a.theme.WorkingCopy), s.BorderWidth(1), s.BorderColor(a.theme.WorkingCopy)).
		Tooltip(tooltip).
		Children(func() {
			uikit.Icon(icons.MapPin()).Size(11, 11).TextColor(s.Palette.AccentText).Shrink(0)
			uikit.Text(a.tr.T("badge.working_copy")).
				FontSize(t.Rem(0.82)).FontWeight(700).TextColor(s.Palette.AccentText).
				SingleLine().Unselectable().Shrink(0)
		})
}

func (a *App) renderWorkspaceBadge(name, root string) {
	c := ui.Current()
	t := c.Theme()
	clr := a.theme.Workspace
	bg := t.Background.Mix(clr, 0.16)
	fg := clr.Mix(t.Text, 0.25)
	border := t.Background.Mix(clr, 0.45)
	tooltip := a.tr.Tf("badge.workspace_tooltip", name)
	if root != "" {
		tooltip = a.tr.Tf("badge.workspace_tooltip_path", name, root)
	}
	// TODO(mygo 1.0): .Gap(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Align(s.Center), s.Gap(t.Space(0.75)), s.NoShrink(true), s.Padding(2, 6), s.Radius(t.Space(3)), s.Background(bg), s.BorderWidth(1), s.BorderColor(border)).
		Tooltip(tooltip).
		Children(func() {
			uikit.Icon(icons.Layers()).Size(11, 11).TextColor(fg).Shrink(0)
			uikit.Text(name).
				FontSize(t.Rem(0.82)).FontWeight(600).TextColor(fg).
				SingleLine().Unselectable().Shrink(0)
		})
}

func (a *App) renderRevisionWorkspaceBadges(p *ProjectUIState, rev jj.Revision) {
	if matches := p.workspacesForCommit(rev.CommitID); len(matches) > 0 {
		for _, ws := range matches {
			if ws.Current && len(p.Workspaces) <= 1 && ws.Name == "default" {
				continue
			}
			a.renderWorkspaceBadge(ws.Name, ws.Root)
		}
		return
	}
	if len(p.Workspaces) == 0 && len(rev.WorkingCopies) > 0 {
		curName := ""
		if p.WorkingCopy != nil && p.WorkingCopy.CommitID == rev.CommitID && len(rev.WorkingCopies) == 1 {
			curName = rev.WorkingCopies[0]
		}
		for _, name := range rev.WorkingCopies {
			if name == curName && name == "default" {
				continue
			}
			a.renderWorkspaceBadge(name, "")
		}
	}
}

func (a *App) renderLogRightPane(p *ProjectUIState) {
	rev := p.selectedRevision()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if rev == nil {
		// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(a.theme.SubtleBorder), s.Radius(panelRadius)).Children(func() {
			uikit.Text(a.tr.T("log.select_revision")).TextColor(s.Palette.TextMuted)
		})
		return
	}

	// TODO(mygo 1.0): ui.SplitVerticalPercent takes a signal in 1.0, not a pointer: keep p.DetailSplitRatio in a *ui.Signal and pass it
	// TODO(mygo 1.0): SplitReset is a split's .Reset in 1.0, called before Style
	ui.SplitVerticalPercent(&p.DetailSplitRatio, func() {
		a.renderRevisionDetailTop(p, *rev)
	}, func() {
		a.renderPreviewPaneEx(p, p.parentCommitOf(rev.CommitID), rev.CommitID, p.SelectedFile, false, false, true)
	}).Key("log-detail-split").
		SplitReset(40).Style(s.Width(s.Fill), s.Height(s.Fill))
}

const detailDescExpandRuneLimit = 120

func isLongRevisionDesc(desc string) bool {
	return strings.ContainsRune(desc, '\n') || utf8.RuneCountInString(desc) > detailDescExpandRuneLimit
}

func (a *App) renderRevisionDescription(p *ProjectUIState, rev jj.Revision) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	services := c.Services()
	desc := strings.TrimSpace(rev.Description)
	if desc == "" {
		uikit.Text(a.tr.T("log.no_description"))
		return
	}
	if !isLongRevisionDesc(desc) {
		uikit.Text(desc)
		return
	}

	expanded := p.DescExpandedCommitID != "" && p.DescExpandedCommitID == rev.CommitID
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !expanded {
		summary := desc
		hasBody := false
		if nl := strings.IndexByte(desc, '\n'); nl >= 0 {
			summary = strings.TrimSpace(desc[:nl])
			hasBody = strings.TrimSpace(desc[nl+1:]) != ""
		}
		if summary == "" {
			summary = desc
		}
		// TODO(mygo 1.0): .Gap(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("revision-desc-collapsed").Style(s.Width(s.Fill), s.Gap(t.Space(0.75))).Children(func() {
			uikit.Text(summary).MaxLines(2).Ellipsis("…").FillWidth()
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(t.Space(2))).Children(func() {
				if hasBody {
					uikit.Text(a.tr.T("detail.desc_folded_hint")).FontSize(11.5).TextColor(s.Palette.TextMuted).SingleLine()
				} else {
					ui.Box().Style(s.Grow(1))
				}
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				uikit.Button(c.Key("revision-desc-toggle"), "", uikit.ButtonGhost).
					Padding(t.Space(0.25), t.Space(1)).Radius(4).
					Children(func() {
						// TODO(mygo 1.0): .Gap(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Gap(t.Space(0.75)), s.Align(s.Center)).Children(func() {
							uikit.Text(a.tr.T("detail.desc_expand")).FontSize(11.5).TextColor(a.theme.SelectedAccent).SingleLine()
							uikit.Icon(icons.ChevronDown()).Size(12, 12).TextColor(a.theme.SelectedAccent)
						})
					}).OnClick(func() {
					p.DescExpandedCommitID = rev.CommitID
				})
			})
		})
		return
	}

	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("revision-desc-expanded").Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
		// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.ScrollView().Key("revision-desc-scroll").
			Style(s.Width(s.Fill), s.MaxHeight(160), s.Padding(t.Space(1.5), t.Space(2)), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(a.theme.SubtleBorder), s.Radius(t.Radius)).
			Children(func() {
				uikit.Text(desc)
			})
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(t.Space(1))).Children(func() {
			uikit.Button(c.Key("revision-desc-copy"), "", uikit.ButtonGhost).
				Padding(t.Space(0.25), t.Space(1)).Radius(4).
				Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Gap(t.Space(0.75)), s.Align(s.Center)).Children(func() {
						uikit.Icon(icons.Copy()).Size(11, 11).TextColor(s.Palette.TextMuted)
						uikit.Text(a.tr.T("detail.desc_copy")).FontSize(11.5).TextColor(s.Palette.TextMuted).SingleLine()
					})
				}).OnClick(func() {
				services.WriteClipboard(desc)
				a.pushToast(uikit.ToastSuccess, a.tr.T("toast.copied"))
			})
			uikit.Button(c.Key("revision-desc-toggle"), "", uikit.ButtonGhost).
				Padding(t.Space(0.25), t.Space(1)).Radius(4).
				Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Gap(t.Space(0.75)), s.Align(s.Center)).Children(func() {
						uikit.Text(a.tr.T("detail.desc_collapse")).FontSize(11.5).TextColor(a.theme.SelectedAccent).SingleLine()
						uikit.Icon(icons.ChevronUp()).Size(12, 12).TextColor(a.theme.SelectedAccent)
					})
				}).OnClick(func() {
				p.DescExpandedCommitID = ""
			})
		})
	})
}

func (a *App) renderRevisionDetailTop(p *ProjectUIState, rev jj.Revision) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	services := c.Services()
	isOther := !review.IsSelf(rev, a.cfg.SelfEmailAliases)

	// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("revision-detail-top").Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(t.Space(1.5))).Children(func() {
		// 元数据与操作卡片
		// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(1.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(2)), s.Gap(t.Space(1.25)), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(a.theme.SubtleBorder), s.Radius(panelRadius)).Children(func() {
			// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1.5)), s.Align(s.Center), s.Wrap(true)).Children(func() {
				uikit.Text(a.tr.T("detail.change_id") + ": " + rev.DisplayChangeID()).Font(a.theme.MonoFont.Family).Bold()
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				if uikit.Button(c.Key("copy-change-id"), "", uikit.ButtonGhost).
					Size(22, 22).Padding(0).Center().Radius(4).Tooltip(a.tr.T("detail.copy_change")).
					Children(func() { uikit.Icon(icons.Copy()).Size(12, 12).TextColor(s.Palette.TextMuted) }).Clicked() {
					services.WriteClipboard(rev.DisplayChangeID())
					a.pushToast(uikit.ToastSuccess, a.tr.T("toast.copied"))
				}
				if rev.CurrentWorkingCopy {
					a.renderCurrentWorkspaceBadge(p)
				}
				a.renderRevisionWorkspaceBadges(p, rev)
				if rev.Immutable {
					// TODO(mygo 1.0): .Gap(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Padding(2, 7), s.Gap(t.Space(0.75)), s.Align(s.Center), s.Background(s.Palette.
						Background), s.BorderWidth(1), s.BorderColor(a.theme.SubtleBorder), s.Radius(t.Radius)).
						Tooltip(a.tr.T("badge.immutable_hint")).Children(func() {
						uikit.Icon(icons.Lock()).Size(11, 11).TextColor(a.theme.Immutable)
						uikit.Text(a.tr.T("badge.immutable")).FontSize(11.5).TextColor(a.theme.Immutable).SingleLine()
					})
				}
				if rev.Conflict {
					uikit.Button(c.Key("resolve-selected"), a.tr.T("merge.open"), uikit.ButtonOutline).Disabled(p.Loading).OnClick(func() { a.openConflictView(p, rev) })
				}
			})

			// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
				author := rev.AuthorName
				if rev.AuthorEmail != "" {
					author = fmt.Sprintf("%s <%s>", rev.AuthorName, rev.AuthorEmail)
				}
				uikit.Text(a.tr.T("detail.author") + ": " + author).TextColor(s.Palette.TextMuted).SingleLine().Ellipsis("…")
				uikit.Text(query.ShortTime(rev.AuthorTime)).Font(a.theme.MonoFont.Family).TextColor(s.Palette.TextMuted).SingleLine()
			})

			a.renderRevisionDescription(p, rev)
		})

		if isOther {
			a.renderReviewPanel(p, rev)
		}

		// 变更文件 Outline 树
		// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(a.theme.SubtleBorder), s.Radius(panelRadius), s.Overflow(s.Clip)).Children(func() {
			// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(1.5), t.Space(2.5)), s.Background(s.Palette.Background), s.Align(s.Center)).Children(func() {
				uikit.Text(a.tr.Tf("detail.files_header", len(p.Files))).Bold().FontSize(12)
			})
			// TODO(mygo 1.0): .Background(a.theme.PanelDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.theme.PanelDivider))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(p.Files) == 0 {
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					uikit.Text(a.tr.T("detail.no_files")).TextColor(s.Palette.TextMuted)
				})
			} else {
				var checkPtr func(string) *bool
				var onCheckChanged func(string, bool)
				if isOther && p.ReviewStore != nil {
					checkPtr = func(path string) *bool {
						return p.reviewFileCheckPtr(rev.ChangeID, path)
					}
					onCheckChanged = func(path string, checked bool) {
						if p.ReviewBusy || p.ReviewStore == nil {
							p.invalidateReviewCheckboxes()
							return
						}
						reviewer := a.currentReviewerIdentity(p)
						a.saveRevisionReview(p, rev, func(store *review.Store, resolved jj.Revision) error {
							return store.SetFileReviewed(resolved, path, reviewer, checked)
						}, nil)
					}
				}
				a.renderChangedFileTreeWithHook(&p.FileTree, &p.FileSelectedRow, p.FileTreeData, checkPtr, p.ReviewBusy, onCheckChanged, nil, func(path string) {
					p.SelectedFile = path
					a.loadRevisionPreview(p, rev.CommitID, path, false)
				}, func(m *ui.Menu, path string) {
					a.fileHistoryMenu(m, p, rev.CommitID, path)
				})
			}
		})
	})
}

// TODO(mygo 1.0): ui.OutlineState is gone: ui.Tree and ui.OutlineTable take the items, a key and their children; what is open is .Expanded(set), a *ui.Set of keys
func (a *App) renderChangedFileTree(

	state *ui.OutlineState[string],
	selRow *int,
	tree fileTreeData,
	checkPtr func(path string) *bool,
	onSelectFile func(string),
) {
	a.renderChangedFileTreeWithHook(state, selRow, tree, checkPtr, false, nil, nil, onSelectFile, nil)
}

type fileTreeCheckState struct {
	state   ui.CheckState
	partial bool
	sel     int
	total   int
}

// TODO(mygo 1.0): ui.OutlineState is gone: ui.Tree and ui.OutlineTable take the items, a key and their children; what is open is .Expanded(set), a *ui.Set of keys
func (a *App) renderChangedFileTreeWithHook(

	state *ui.OutlineState[string],
	selRow *int,
	tree fileTreeData,
	checkPtr func(path string) *bool,
	checksDisabled bool,
	onCheckChanged func(path string, checked bool),
	onDirCheck func(path string, checked bool),
	onSelectFile func(string),
	onFileMenu func(*ui.Menu, string),
) {
	a.renderChangedFileTreeWithState(state, selRow, tree, checkPtr, nil, checksDisabled, onCheckChanged, onDirCheck, onSelectFile, onFileMenu)
}

// TODO(mygo 1.0): ui.OutlineState is gone: ui.Tree and ui.OutlineTable take the items, a key and their children; what is open is .Expanded(set), a *ui.Set of keys
func (a *App) renderChangedFileTreeWithState(

	state *ui.OutlineState[string],
	selRow *int,
	tree fileTreeData,
	checkPtr func(path string) *bool,
	stateOf func(path string) fileTreeCheckState,
	checksDisabled bool,
	onCheckChanged func(path string, checked bool),
	onDirCheck func(path string, checked bool),
	onSelectFile func(string),
	onFileMenu func(*ui.Menu, string),
) {
	c := ui.Current()
	t := c.Theme()
	state.List.RowHeight = 24
	state.List.Selected = selRow
	state.List.SelectionColor = s.Palette.Selection
	hasChecks := stateOf != nil || checkPtr != nil
	resolveState := func(f string) ui.CheckState {
		if stateOf != nil {
			return stateOf(f).state
		}
		if checkPtr != nil && *checkPtr(f) {
			return ui.CheckOn
		}
		return ui.CheckOff
	}
	// TODO(mygo 1.0): ui.Outline is ui.Tree in 1.0: ui.Tree(roots, key, children, func(it T, r ui.TreeRow) { … }); what is open is .Expanded(set), a *ui.Set of keys
	out := ui.Outline(state, tree.roots, tree.childrenOf, func(item string) {
		if tree.isDir(item) {
			// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1.5)), s.Align(s.Center)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if hasChecks && onDirCheck != nil {
					dirState := tree.checkStateUnder(item, resolveState)
					// TODO(mygo 1.0): ui.CheckboxState takes a signal in 1.0, not a pointer: keep dirState in a *ui.Signal and pass it
					ui.CheckboxState(&dirState, "").Key("chk-dir-" + item).Disabled(checksDisabled).
						OnChange(func() { onDirCheck(item, dirState == ui.CheckOn) })
				}
				uikit.Icon(icons.FolderOpen()).Size(13, 13).TextColor(s.Palette.TextMuted)
				uikit.Text(tree.baseName(item)).SingleLine().Ellipsis("…")
			})
			return
		}
		cf := tree.byPath[item]
		statusClr := a.statusColor(cf.Status)
		var st fileTreeCheckState
		if stateOf != nil {
			st = stateOf(item)
		}
		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		row := ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1.5)), s.Align(s.Center))
		if onFileMenu != nil {
			row.ContextMenu(func(m *ui.Menu) { onFileMenu(m, item) })
		}
		row.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if stateOf != nil {
				chkState := st.state
				// TODO(mygo 1.0): ui.CheckboxState takes a signal in 1.0, not a pointer: keep chkState in a *ui.Signal and pass it
				chk := ui.CheckboxState(&chkState, "").Key("chk-" + item).Disabled(checksDisabled)
				if onCheckChanged != nil {
					chk.OnChange(func() { onCheckChanged(item, chkState == ui.CheckOn) })
				}
			} else if checkPtr != nil {
				ptr := checkPtr(item)
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				chk := uikit.Checkbox(c.Key("chk-"+item), ptr, "").Disabled(checksDisabled)
				if onCheckChanged != nil {
					chk.OnChange(func() { onCheckChanged(item, *ptr) })
				}
			}
			uikit.Text(string(cf.Status)).Font(a.theme.MonoFont.Family).Bold().TextColor(statusClr).SingleLine().Width(14)
			if st.partial && st.total > 0 {
				uikit.Text(tree.baseName(item)).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
				uikit.Text(c.Key("partial-count-"+item), a.tr.Tf("wc.partial_changes_count", st.sel, st.total)).
					Italic().FontSize(11).TextColor(s.Palette.TextMuted).SingleLine().Shrink(0)
				ui.Spacer()
			} else {
				uikit.Text(tree.baseName(item)).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			}
			if cf.Added > 0 {
				uikit.Text(fmt.Sprintf("+%d", cf.Added)).Font(a.theme.MonoFont.Family).TextColor(a.theme.Added).SingleLine()
			}
			if cf.Deleted > 0 {
				uikit.Text(fmt.Sprintf("-%d", cf.Deleted)).Font(a.theme.MonoFont.Family).TextColor(a.theme.Deleted).SingleLine()
			}
		})
	}).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))

	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if out.Changed() && *selRow >= 0 && *selRow < state.Rows() {
		item := state.Item(*selRow)
		if !tree.isDir(item) && onSelectFile != nil {
			onSelectFile(item)
		}
	}
}
