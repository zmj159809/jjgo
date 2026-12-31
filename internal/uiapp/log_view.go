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
	ui.Column().Key("welcome-view").Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Dynamic(func() s.Attr { return s.Padding(c.Theme().Space(6)) }),
	).Children(func() {
		ui.Column().Style(
			s.Width(600),
			s.MaxWidth(600),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.Radius(panelRadius+4),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Of(
					s.Padding(t.Space(6)),
					s.Gap(t.Space(4)),
					s.BorderColor(a.currentTheme().SubtleBorder),
				)
			}),
		).Children(func() {
			// 1. 渲染应用标题与主操作按钮组（打开/GitHub 导入/初始化）。
			a.renderWelcomeHeroActions()
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(func() s.Color { return a.currentTheme().PanelDivider }))
			// 2. 渲染最近打开项目列表（移除操作延迟到循环外执行）。
			a.renderWelcomeRecentProjects()
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(func() s.Color { return a.currentTheme().PanelDivider }))
			// 3. 渲染底部设置与快捷键快捷链接。
			a.renderWelcomeFooterLinks()
		})
	})
}

func (a *App) renderWelcomeHeroActions() {
	c := ui.Current()
	ui.Row().Style(
		s.Align(s.Center),
		s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(3)) }),
	).Children(func() {
		a.renderAppLogo(52)
		ui.Column().Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(0.5)) }),
		).Children(func() {
			uikit.Text(a.tr.T("welcome.heading")).Style(s.FontWeight(s.Bold), s.FontSize(19))
			uikit.Text(a.tr.T("welcome.desc")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12.5))
		})
	})

	ui.Row().Style(
		s.Width(s.Fill),
		s.Wrap(true),
		s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) }),
	).Children(func() {
		uikit.Button("", uikit.ButtonPrimary).
			Key("welcome-open-btn").
			Style(s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Padding(t.Space(1.25), t.Space(2.5))
			})).
			Children(func() {
				ui.Row().Style(
					s.Align(s.Center),
					s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.25)) }),
				).Children(func() {
					uikit.Icon(icons.FolderOpen()).Style(s.Width(14), s.Height(14))
					uikit.Text(a.tr.T("toolbar.open_local")).Style(s.FontWeight(s.Bold), s.SingleLine(true))
				})
			}).
			OnClick(func() { a.promptOpenDirectory() })

		uikit.Button("", uikit.ButtonSecondary).
			Key("welcome-gh-btn").
			Style(s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Padding(t.Space(1.25), t.Space(2.5))
			})).
			Children(func() {
				ui.Row().Style(
					s.Align(s.Center),
					s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.25)) }),
				).Children(func() {
					uikit.Icon(icons.CloudDownload()).Style(s.Width(14), s.Height(14))
					uikit.Text(a.tr.T("gh.launch")).Style(s.SingleLine(true))
				})
			}).
			OnClick(func() { a.openGitHubImportDialog() })

		uikit.Button("", uikit.ButtonOutline).
			Key("welcome-init-btn").
			Style(s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Padding(t.Space(1.25), t.Space(2.25))
			})).
			Children(func() {
				ui.Row().Style(
					s.Align(s.Center),
					s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.25)) }),
				).Children(func() {
					uikit.Icon(icons.FolderPlus()).Style(s.Width(14), s.Height(14))
					uikit.Text(a.tr.T("welcome.init_btn")).Style(s.SingleLine(true))
				})
			}).
			OnClick(func() { a.initRepoInDirectory() })
	})
}

func (a *App) renderWelcomeRecentProjects() {
	c := ui.Current()
	recentRev := ui.NewSignal[uint64](0)
	uikit.Text(a.tr.T("welcome.recent")).Style(s.FontWeight(s.Bold), s.FontSize(13))
	ui.DynamicOn(recentRev.Get, func(_ uint64) {
		if len(a.cfg.Projects) == 0 {
			uikit.Text(a.tr.T("welcome.no_recent")).Style(s.TextColor(s.Palette.TextMuted))
			return
		}
		ui.Column().Style(
			s.Width(s.Fill),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.25)) }),
		).Children(func() {
			for i, proj := range a.cfg.Projects {
				if i >= 6 {
					break
				}
				pr := proj
				ui.Row().Key("recent-row-"+pr.ID).Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) }),
				).Children(func() {
					uikit.Button("", uikit.ButtonGhost).
						Key("recent-"+pr.ID).
						Style(
							s.Grow(1),
							s.MinWidth(0),
							s.Background(s.Palette.Background),
							s.BorderWidth(1),
							s.Dynamic(func() s.Attr {
								t := c.Theme()
								return s.Of(
									s.Padding(t.Space(1.25), t.Space(2)),
									s.BorderColor(a.currentTheme().SubtleBorder),
									s.Radius(t.Radius),
								)
							}),
						).
						Children(func() {
							ui.Row().Style(
								s.Width(s.Fill),
								s.Align(s.Center),
								s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
							).Children(func() {
								uikit.Icon(icons.FolderGit2()).Style(s.Width(14), s.Height(14), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }))
								uikit.Text(pr.Name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
								uikit.Text(pr.Path).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
							})
						}).
						OnClick(func() { a.OpenDirectory(pr.Path) })

					if a.projects[pr.ID] == nil {
						removeLabel := a.tr.Tf("welcome.remove_recent_named", pr.Name)
						uikit.Button("", uikit.ButtonGhost).
							Key("recent-remove-"+pr.ID).
							Style(
								s.Width(34),
								s.Height(34),
								s.Padding(0),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.Dynamic(func() s.Attr { return s.Radius(c.Theme().Radius) }),
							).
							Label(removeLabel).
							Tooltip(a.tr.T("welcome.remove_recent") + "\n" + a.tr.T("welcome.remove_recent_hint")).
							Children(func() {
								uikit.Icon(icons.Trash()).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Danger))
							}).
							OnClick(func() {
								a.removeRecentProject(pr.ID)
								recentRev.Set(recentRev.Peek() + 1)
							})
					}
				})
			}
		})
	})
}

func (a *App) renderWelcomeFooterLinks() {
	c := ui.Current()
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
	).Children(func() {
		uikit.Text(a.tr.T("welcome.quick_links")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Spacer()
		uikit.Button(a.tr.T("toolbar.settings"), uikit.ButtonGhost).
			Key("welcome-settings").
			Style(s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Padding(t.Space(0.5), t.Space(1.5))
			})).
			OnClick(func() { a.openSettingsDialog(SettingsTabAppearance) })
		uikit.Button(a.tr.T("welcome.shortcuts"), uikit.ButtonGhost).
			Key("welcome-shortcuts").
			Style(s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Padding(t.Space(0.5), t.Space(1.5))
			})).
			OnClick(func() { a.openSettingsDialog(SettingsTabShortcuts) })
	})
}

func (a *App) renderLogView(p *ProjectUIState) {
	p.ensureLogSignals()
	ui.SplitPercent(p.SplitSignals.Refs, func() {
		a.renderRefsSidebar(p)
	}, func() {
		ui.SplitPercent(p.SplitSignals.Log, func() {
			a.renderLogCenterPane(p)
		}, func() {
			a.renderLogRightPane(p)
		}).Reset(51).Key("log-main-split").Style(s.Width(s.Fill), s.Height(s.Fill))
	}).Reset(17).Key("repository-sidebar-split").Style(s.Width(s.Fill), s.Height(s.Fill))
}

type logCenterData struct {
	revs      []jj.Revision
	graph     []jj.GraphRow
	graphByID map[string]jj.GraphRow
}

func (a *App) renderLogCenterPane(p *ProjectUIState) {
	p.ensureLogSignals()
	logData := ui.NewMemoFunc(func() logCenterData {
		_ = p.DataRevSig.Get()
		_ = p.ReviewFilterSig.Get()
		revs, graph := p.visibleLogRevisions(a.cfg.SelfEmailAliases)
		byID := make(map[string]jj.GraphRow, len(revs))
		for i, rev := range revs {
			if i < len(graph) {
				byID[rev.CommitID] = graph[i]
			}
		}
		return logCenterData{revs: revs, graph: graph, graphByID: byID}
	}, func(_, _ logCenterData) bool { return false })

	c := ui.Current()
	ui.Column().Key("log-left-pane").Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.Radius(panelRadius),
		s.Overflow(s.Clip),
		s.Dynamic(func() s.Attr { return s.BorderColor(a.currentTheme().SubtleBorder) }),
	).Children(func() {
		// 1. 渲染搜索框、正则/大小写/Diff 开关、预设、收藏、审核筛选与多选操作横幅。
		a.renderLogToolbarAndBanners(p)

		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))

		// 2. 可见修订为空时显示占位提示，否则渲染日志泳道表。
		ui.Show(func() bool {
			return len(logData.Get().revs) > 0
		}, func() {
			a.renderLogTable(p, logData)
		}, func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Grow(1),
				s.MinHeight(0),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Dynamic(func() s.Attr { return s.Padding(c.Theme().Space(4)) }),
			).Children(func() {
				uikit.Text(a.tr.T("log.empty_revs")).Style(s.TextColor(s.Palette.TextMuted))
			})
		})

		// 3. 若仍有更多历史修订则渲染底部分页栏。
		ui.Show(func() bool {
			_ = p.DataRevSig.Get()
			return p.LogHasMore
		}, func() {
			a.renderLogPaginationBar(p)
		})
	})
}

func (a *App) renderLogToolbarAndBanners(p *ProjectUIState) {
	c := ui.Current()
	// 单独绑定草稿：watcher 刷新不得提交输入到一半的表达式。
	apply := func() {
		queryStr := query.LogSearchRevsetWithScope(
			p.LogSearchTextSig.Peek(),
			p.LogSearchRegexSig.Peek(),
			p.LogSearchCaseSig.Peek(),
			p.LogSearchDiffSig.Peek(),
		)
		if queryStr == p.RevsetQuery && len(p.TrackedGraphBookmarks) == 0 {
			return
		}
		p.TrackedGraphBookmarks = nil
		p.LogLimitOverride = 0
		p.RevsetQuery, p.RevsetPreset = queryStr, ""
		if queryStr == "" {
			p.RevsetPreset = "default"
		}
		p.bumpData()
		a.RefreshLogOnly(p)
	}
	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(s.Palette.Background),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(s.Padding(t.Space(2)), s.Gap(t.Space(1.5)))
		}),
	).Children(func() {
		a.renderLogSearchRow(p, apply)
		a.renderLogFilterRow(p)
		a.renderLogSelectionBanner(p)
	})
}

func (a *App) renderLogSearchRow(p *ProjectUIState, apply func()) {
	c := ui.Current()
	ui.Watch(p.LogSearchTextSig.Get, func(v, _ string) { p.LogSearchText = v })
	ui.Watch(p.LogSearchRegexSig.Get, func(v, _ bool) { p.LogSearchRegex = v })
	ui.Watch(p.LogSearchCaseSig.Get, func(v, _ bool) { p.LogSearchCase = v })
	ui.Watch(p.LogSearchDiffSig.Get, func(v, _ bool) { p.LogSearchDiff = v })
	ui.Watch(p.ReviewFilterSig.Get, func(v, _ string) { p.ReviewFilter = v })
	ui.Watch(p.CompareBaseCommitIDSig.Get, func(v, _ string) { p.CompareBaseCommitID = v })
	ui.Watch(p.DescExpandedCommitIDSig.Get, func(v, _ string) { p.DescExpandedCommitID = v })

	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) }),
	).Children(func() {
		ui.Column().Key("revset-search-wrap").Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			inp := uikit.TextInput(p.LogSearchTextSig, uikit.TextInputOptions{
				LeadingIcon: icons.Search(),
			})
			a.logSearchEl = inp
			inp.Placeholder(a.tr.T("log.search_placeholder")).
				OnSubmit(apply).
				Style(s.Width(s.Fill))
		})
		toggle := func(key, label string, sig *ui.Signal[bool]) {
			ui.DynamicOn(sig.Get, func(on bool) {
				v := uikit.ButtonGhost
				if on {
					v = uikit.ButtonPrimary
				}
				uikit.Button(label, v).
					Key(key).
					Tooltip(a.tr.T(key)).
					Style(s.Dynamic(func() s.Attr {
						t := c.Theme()
						return s.Padding(t.Space(1), t.Space(1.5))
					})).
					OnClick(func() {
						sig.Set(!sig.Peek())
						apply()
					})
			})
		}
		toggle("log.regex", ".*", p.LogSearchRegexSig)
		toggle("log.case", "Aa", p.LogSearchCaseSig)
		toggle("log.diff_search", "Diff", p.LogSearchDiffSig)

		ui.Show(func() bool {
			return !p.LogSearchRegexSig.Get() && !p.LogSearchDiffSig.Get() && query.IsLogRevset(p.LogSearchTextSig.Get())
		}, func() {
			uikit.Button("Revset", uikit.ButtonOutline).
				Key("apply-revset").
				Tooltip(a.tr.T("log.run_revset")).
				OnClick(apply)
		})

		ui.Show(func() bool {
			_ = p.DataRevSig.Get()
			return p.LogSearchTextSig.Get() != "" || p.RevsetQuery != ""
		}, func() {
			uikit.Button(a.tr.T("log.search_clear"), uikit.ButtonGhost).
				Style(s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Padding(t.Space(1), t.Space(2))
				})).
				OnClick(func() {
					p.TrackedGraphBookmarks = nil
					p.LogLimitOverride = 0
					p.RevsetQuery = ""
					p.LogSearchText = ""
					p.LogSearchTextSig.Set("")
					p.RevsetPreset = "default"
					p.bumpData()
					a.RefreshLogOnly(p)
				})
		})
	})
}

func (a *App) renderLogFilterRow(p *ProjectUIState) {
	c := ui.Current()
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) }),
	).Children(func() {
		ui.Row().Key("log-left-filters").Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Wrap(true),
			s.Align(s.Center),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) }),
		).Children(func() {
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
				preset := pr
				ui.DynamicOn(func() bool {
					_ = p.DataRevSig.Get()
					return p.RevsetPreset == preset.id && len(p.TrackedGraphBookmarks) == 0
				}, func(active bool) {
					variant := uikit.ButtonOutline
					if active {
						variant = uikit.ButtonSecondary
					}
					btn := uikit.Button(preset.label, variant).
						Key("preset-"+preset.id).
						Style(s.Dynamic(func() s.Attr {
							t := c.Theme()
							return s.Padding(t.Space(0.5), t.Space(1.75))
						})).
						OnClick(func() {
							p.TrackedGraphBookmarks = nil
							p.LogLimitOverride = 0
							if active && preset.id != "default" {
								p.RevsetPreset = "default"
								p.RevsetQuery = ""
								p.LogSearchText = ""
								p.LogSearchRegex = false
							} else {
								p.RevsetPreset = preset.id
								p.RevsetQuery = preset.revset
								p.LogSearchText = preset.revset
								p.LogSearchRegex = false
							}
							p.LogSearchTextSig.Set(p.LogSearchText)
							p.LogSearchRegexSig.Set(false)
							p.bumpData()
							a.RefreshLogOnly(p)
						})
					if preset.revset != "" {
						btn.Tooltip(preset.revset)
					}
				})
			}
			a.renderSavedRevsetMenu(p)
			ui.DynamicOn(func() int {
				_ = p.DataRevSig.Get()
				return len(p.TrackedGraphBookmarks)
			}, func(n int) {
				if n == 0 {
					return
				}
				uikit.Button(a.tr.Tf("refs.clear_filter", n), uikit.ButtonSecondary).
					Key("clear-bookmark-filter").
					OnClick(func() {
						p.TrackedGraphBookmarks = nil
						p.LogLimitOverride = 0
						p.bumpData()
						a.RefreshLogOnly(p)
					})
			})
		})

		a.renderLogReviewControls(p)
	})
}

type logReviewControlsKey struct {
	filter     string
	loading    bool
	busy       bool
	hasStore   bool
	hasRemotes bool
	hasBackend bool
}

func (a *App) renderLogReviewControls(p *ProjectUIState) {
	c := ui.Current()
	reviewFilters := []struct {
		id    string
		label string
	}{
		{"others", a.tr.T("review.filter.others")},
		{"unreviewed", a.tr.T("review.filter.unreviewed")},
		{"pending", a.tr.T("review.filter.pending")},
		{"confirmed", a.tr.T("review.filter.confirmed")},
	}
	ui.DynamicOn(func() logReviewControlsKey {
		_ = p.DataRevSig.Get()
		f := p.ReviewFilterSig.Get()
		if f == "all" || f == "stale" {
			f = ""
		}
		return logReviewControlsKey{
			filter:     f,
			loading:    p.isLoadingValue(),
			busy:       p.ReviewBusy,
			hasStore:   p.ReviewStore != nil,
			hasRemotes: len(p.Remotes) > 0,
			hasBackend: p.GitRefBackend != nil,
		}
	}, func(k logReviewControlsKey) {
		activeFilterLabel := ""
		for _, rf := range reviewFilters {
			if rf.id == k.filter {
				activeFilterLabel = rf.label
				break
			}
		}
		filterActive := activeFilterLabel != ""
		syncDisabled := k.loading || k.busy || !k.hasStore || !k.hasRemotes

		ui.Row().Key("log-review-controls").Style(
			s.NoShrink(true),
			s.Align(s.Center),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) }),
		).Children(func() {
			filterVariant := uikit.ButtonGhost
			filterText := a.tr.T("review.filter_placeholder")
			if filterActive {
				filterVariant = uikit.ButtonSecondary
				filterText = a.tr.T("review.filter_prefix") + ": " + activeFilterLabel
			}
			filterBtn := uikit.Button("", filterVariant).
				Key("rev-filter-menu").
				Style(
					s.Height(26),
					s.Dynamic(func() s.Attr {
						t := c.Theme()
						attrs := []s.Attr{s.Padding(0, t.Space(1.5)), s.Radius(t.Radius)}
						if !filterActive {
							attrs = append(attrs,
								s.Background(s.Palette.Surface),
								s.BorderWidth(1),
								s.BorderColor(a.currentTheme().SubtleBorder),
							)
						}
						return s.Of(attrs...)
					}),
				).
				Label(filterText).
				Tooltip(filterText).
				Children(func() {
					ui.Row().Style(
						s.Align(s.Center),
						s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(0.75)) }),
					).Children(func() {
						uikit.Icon(icons.ShieldCheck()).Style(
							s.Width(12),
							s.Height(12),
							s.TextColor(func() s.Color {
								if filterActive {
									return a.currentTheme().SelectedAccent
								}
								return c.Theme().TextMuted
							}),
						)
						uikit.Text(filterText).Style(s.FontSize(12), s.SingleLine(true))
						uikit.Icon(icons.ChevronDown()).Style(s.Width(11), s.Height(11), s.TextColor(s.Palette.TextMuted))
					})
				})
			uikit.MenuButton(filterBtn, func(m *uikit.Menu) {
				for _, rf := range reviewFilters {
					rf := rf
					label := rf.label
					if rf.id == k.filter {
						label = "✓ " + label
					}
					m.Item(label).OnClick(func() {
						if p.ReviewFilterSig.Peek() == rf.id {
							p.ReviewFilter = ""
							p.ReviewFilterSig.Set("")
						} else {
							p.ReviewFilter = rf.id
							p.ReviewFilterSig.Set(rf.id)
						}
						p.bumpData()
					})
				}
			})

			if k.hasBackend {
				syncTooltip := a.tr.T("review.sync_button")
				if !k.hasRemotes {
					syncTooltip = a.tr.T("review.push_no_remote")
				}
				uikit.Button("", uikit.ButtonGhost).
					Key("rev-sync-btn").
					Style(
						s.Height(26),
						s.BorderWidth(1),
						s.Background(s.Palette.Surface),
						s.Dynamic(func() s.Attr {
							t := c.Theme()
							return s.Of(
								s.Padding(0, t.Space(1.5)),
								s.Radius(t.Radius),
								s.BorderColor(a.currentTheme().SubtleBorder),
							)
						}),
					).
					Disabled(syncDisabled).
					Label(a.tr.T("review.sync_button")).
					Tooltip(syncTooltip).
					Children(func() {
						ui.Row().Style(
							s.Align(s.Center),
							s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(0.75)) }),
						).Children(func() {
							uikit.Icon(icons.CloudUpload()).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
							uikit.Text(a.tr.T("review.sync_button")).Style(s.FontSize(12), s.SingleLine(true))
						})
					}).
					OnClick(func() { a.pushReviewRecords(p) })
			}
		})
	})
}

type logSelectionBannerKey struct {
	cmpFromID string
	cmpToID   string
	multiLen  int
	baseID    string
	selID     string
}

func (a *App) renderLogSelectionBanner(p *ProjectUIState) {
	c := ui.Current()
	ui.DynamicOn(func() logSelectionBannerKey {
		_ = p.DataRevSig.Get()
		selLen := p.LogSelection.Len()
		baseID := p.CompareBaseCommitIDSig.Get()
		selID := p.SelectedCommitIDSig.Get()
		if cmpFrom, cmpTo, ok := p.selectedCompareRevisions(); ok {
			return logSelectionBannerKey{cmpFromID: cmpFrom.CommitID, cmpToID: cmpTo.CommitID}
		}
		if selLen > 2 {
			if chosen := p.selectedRevisionsOldestFirst(); len(chosen) > 2 {
				return logSelectionBannerKey{multiLen: len(chosen)}
			}
		}
		return logSelectionBannerKey{baseID: baseID, selID: selID}
	}, func(k logSelectionBannerKey) {
		// 固定对比基线或双行/多行多选操作横幅
		if k.cmpFromID != "" && k.cmpToID != "" {
			var cmpFrom, cmpTo *jj.Revision
			var ok bool
			ui.Untrack(func() int {
				cmpFrom, cmpTo, ok = p.selectedCompareRevisions()
				return 0
			})
			if !ok {
				return
			}
			ui.Row().Key("multi-sel-banner").Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Background(s.Palette.Surface),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Accent),
				s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Of(s.Padding(t.Space(1), t.Space(2)), s.Gap(t.Space(2)), s.Radius(t.Radius))
				}),
			).Children(func() {
				uikit.Text(fmt.Sprintf("%s %s ↔ %s", a.tr.T("compare.selected_banner"), cmpFrom.DisplayChangeID(), cmpTo.DisplayChangeID())).
					Style(s.FontSize(12), s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0))
				uikit.Button(a.tr.T("compare.selected_compare"), uikit.ButtonPrimary).
					Key("banner-compare-2").
					Style(s.Dynamic(func() s.Attr {
						t := c.Theme()
						return s.Padding(t.Space(0.5), t.Space(1.75))
					})).
					OnClick(func() { a.openCompare(p, cmpFrom.CommitID, cmpTo.CommitID) })
				uikit.Button(a.tr.T("compare.selected_merge"), uikit.ButtonOutline).
					Key("banner-merge-2").
					Style(s.Dynamic(func() s.Attr {
						t := c.Theme()
						return s.Padding(t.Space(0.5), t.Space(1.75))
					})).
					OnClick(func() { a.openMergeDialogParents(p, []string{cmpFrom.CommitID, cmpTo.CommitID}) })
				uikit.Button(a.tr.T("action.parallelize"), uikit.ButtonOutline).
					Key("banner-parallelize-2").
					Style(s.Dynamic(func() s.Attr {
						t := c.Theme()
						return s.Padding(t.Space(0.5), t.Space(1.75))
					})).
					OnClick(func() { a.promptParallelize(p) })
			})
			return
		}
		if k.multiLen > 2 {
			chosen := ui.Untrack(p.selectedRevisionsOldestFirst)
			if len(chosen) <= 2 {
				return
			}
			ui.Row().Key("multi-sel-n-banner").Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Background(s.Palette.Surface),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Accent),
				s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Of(s.Padding(t.Space(1), t.Space(2)), s.Gap(t.Space(2)), s.Radius(t.Radius))
				}),
			).Children(func() {
				uikit.Text(a.tr.Tf("merge.selected_n", len(chosen))).
					Style(s.FontSize(12), s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0))
				uikit.Button(a.tr.T("merge.selected_n_btn"), uikit.ButtonPrimary).
					Key("banner-merge-n").
					Style(s.Dynamic(func() s.Attr {
						t := c.Theme()
						return s.Padding(t.Space(0.5), t.Space(1.75))
					})).
					OnClick(func() {
						ids := make([]string, len(chosen))
						for i, r := range chosen {
							ids[i] = r.CommitID
						}
						a.openMergeDialogParents(p, ids)
					})
				uikit.Button(a.tr.T("action.parallelize"), uikit.ButtonOutline).
					Key("banner-parallelize-n").
					Style(s.Dynamic(func() s.Attr {
						t := c.Theme()
						return s.Padding(t.Space(0.5), t.Space(1.75))
					})).
					OnClick(func() { a.promptParallelize(p) })
			})
			return
		}
		if k.baseID != "" {
			ui.Row().Key("pinned-base-banner").Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Background(s.Palette.Surface),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
				s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Of(s.Padding(t.Space(0.75), t.Space(2)), s.Gap(t.Space(2)), s.Radius(t.Radius))
				}),
			).Children(func() {
				uikit.Text(a.tr.Tf("compare.base_pinned", p.CompareBaseLabel)).
					Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0))
				if k.selID != "" && k.selID != k.baseID {
					uikit.Button(a.tr.T("compare.with_base"), uikit.ButtonOutline).
						Key("banner-cmp-base").
						Style(s.Dynamic(func() s.Attr {
							t := c.Theme()
							return s.Padding(t.Space(0.5), t.Space(1.5))
						})).
						OnClick(func() { a.openCompare(p, k.baseID, k.selID) })
				}
				uikit.Button(a.tr.T("log.search_clear"), uikit.ButtonGhost).
					Key("banner-clear-base").
					Style(s.Dynamic(func() s.Attr {
						t := c.Theme()
						return s.Padding(t.Space(0.5), t.Space(1.25))
					})).
					OnClick(func() {
						p.CompareBaseCommitID = ""
						p.CompareBaseLabel = ""
						p.CompareBaseCommitIDSig.Set("")
						p.bumpData()
					})
			})
		}
	})
}

func (a *App) renderLogTable(p *ProjectUIState, logData *ui.Memo[logCenterData]) {
	initialGraph := logData.Peek().graph
	graphW := graphColumnWidth(initialGraph)
	cols := []ui.TableColumn{
		{ID: "graph", Title: a.tr.T("log.col.graph"), Width: graphW, MinWidth: 68, MaxWidth: 180},
		{ID: "change", Title: a.tr.T("log.col.change"), Width: 88, MinWidth: 74},
		{ID: "summary", Title: a.tr.T("log.col.summary")},
		{ID: "author", Title: a.tr.T("log.col.author"), Width: 100, MinWidth: 70},
		{ID: "time", Title: a.tr.T("log.col.time"), Width: 156, MinWidth: 132},
	}

	ui.Watch(p.SelectedCommitIDSig.Get, func(commitID, _ string) {
		a.selectLogRevisionAfterFrame(p, commitID, commitID)
	})

	hoverSig := p.logDropHoverSig
	tbl := ui.Table(func() []jj.Revision {
		return logData.Get().revs
	}, func(r jj.Revision) string {
		return r.CommitID
	}, cols, func(rev jj.Revision, col int) {
		isSelected := func() bool {
			return p.SelectedCommitIDSig.Get() == rev.CommitID || p.LogSelection.Has(rev.CommitID)
		}
		cell := ui.Row().Key(fmt.Sprintf("log-drop-%s-%d", rev.CommitID, col)).Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center))
		cell.Children(func() {
			switch col {
			case 0:
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(painter *ui.Painter, bounds ui.Rect) {
					gr := logData.Peek().graphByID[rev.CommitID]
					drawGraphCell(painter, bounds, gr, a.currentTheme())
				})
			case 1:
				prefix, rest := graphChangeIDParts(rev)
				ui.Dynamic(func() {
					selected := isSelected()
					prefixClr, restClr, _, _ := logRowColors(a.currentTheme(), rev, selected)
					ui.RichText(func() {
						ui.Text(prefix).Style(s.TextColor(prefixClr), s.FontWeight(s.Bold))
						ui.Text(rest).Style(s.TextColor(restClr))
					}).Style(
						s.Font(func() string { return a.currentTheme().MonoFont.Family }),
						s.SingleLine(true),
						s.Ellipsis("…"),
					)
				})
			case 2:
				ui.Dynamic(func() {
					selected := isSelected()
					_, _, summaryClr, _ := logRowColors(a.currentTheme(), rev, selected)
					a.renderLogSummaryCell(p, rev, selected, summaryClr)
				})
			case 3:
				author := rev.AuthorName
				if author == "" {
					author = rev.AuthorEmail
				}
				uikit.Text(author).Style(
					s.SingleLine(true),
					s.Ellipsis("…"),
					s.TextColor(func() s.Color {
						_, _, _, metaClr := logRowColors(a.currentTheme(), rev, isSelected())
						return metaClr
					}),
				)
			case 4:
				uikit.Text(query.ShortTime(rev.AuthorTime)).Style(
					s.Font(func() string { return a.currentTheme().MonoFont.Family }),
					s.SingleLine(true),
					s.TextColor(func() s.Color {
						_, _, _, metaClr := logRowColors(a.currentTheme(), rev, isSelected())
						return metaClr
					}),
				)
			}
		})
		hoverID := rev.CommitID
		cell.OnDragOver(func(d *logRowDrag, over bool) {
			if over && a.dropTargetValid(p, d, rev) {
				p.logDropHover = hoverID
				hoverSig.Set(hoverID)
			} else if !over && hoverSig.Peek() == hoverID {
				p.logDropHover = ""
				hoverSig.Set("")
			}
		})
		ui.Watch(func() bool { return hoverSig.Get() == hoverID }, func(_, _ bool) { cell.Repaint() })
		cell.Draw(func(painter *ui.Painter, bounds ui.Rect) {
			if hoverSig.Peek() == hoverID {
				painter.Fill(bounds, painter.Theme().Accent.Alpha(0.18), 0)
			}
		})
		cell.OnDrop(func(d *logRowDrag, _ ui.Point) {
			p.logDropHover = ""
			hoverSig.Set("")
			a.openDropActionDialog(p, d, rev)
		})
	})

	p.logTableEl = tbl
	ui.Watch(func() float32 { return theme.RowHeight(a.rowDensityValue()) }, func(h, _ float32) {
		tbl.RowHeight(h)
	})
	tbl.Select(p.SelectedCommitIDSig)
	tbl.SelectMany(p.LogSelection)
	a.configureLogDrag(p, tbl, func() []jj.Revision { return logData.Peek().revs })
	tbl.CellMenu(func(m *ui.Menu, rev jj.Revision, _ int) {
		a.buildLogRowContextMenu(m, p, rev)
	})
	tbl.Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
}

func (a *App) selectLogRevisionAfterFrame(p *ProjectUIState, commitID, expectedSelection string) {
	if commitID == "" || commitID == p.SelectedCommitID {
		return
	}
	// AfterFrame 在组件存活期间每帧执行，每次选择只处理一次。
	pending := true
	ui.AfterFrame(func() {
		if !pending {
			return
		}
		pending = false
		if p.SelectedCommitIDSig.Peek() != expectedSelection || commitID == p.SelectedCommitID {
			return
		}
		revs, _ := p.visibleLogRevisions(a.cfg.SelfEmailAliases)
		for i, rev := range revs {
			if rev.CommitID == commitID {
				a.onSelectLogRevision(p, i, rev)
				return
			}
		}
	})
}

func (a *App) buildLogRowContextMenu(m *ui.Menu, p *ProjectUIState, r jj.Revision) {
	c := ui.Current()
	// 右键点击多选中的一行时，表格可能仍以另一行为主选中项。
	a.selectLogRevisionAfterFrame(p, r.CommitID, p.SelectedCommitIDSig.Peek())
	m.Item(a.tr.T("detail.action.new")).Disabled(p.Loading).OnClick(func() {
		a.execNew(p, r.CommitID)
	})
	m.Item(a.tr.T("detail.action.edit")).Disabled(p.Loading || r.Immutable || r.CurrentWorkingCopy).OnClick(func() {
		a.execEdit(p, r.CommitID)
	})
	m.Item(a.tr.T("detail.action.describe")).Disabled(p.Loading || r.Immutable).OnClick(func() {
		a.openDescribeDialog(p, r)
	})
	if r.Conflict {
		m.Item(a.tr.T("merge.open")).Disabled(p.Loading).OnClick(func() {
			a.openConflictView(p, r)
		})
	}
	m.Item(a.tr.T("detail.copy_change")).Disabled(r.ChangeID == "").OnClick(func() {
		c.WriteClipboard(r.DisplayChangeID())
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
		m.Item(a.tr.T("compare.set_base")).OnClick(func() {
			p.CompareBaseCommitID = r.CommitID
			p.CompareBaseLabel = r.DisplayChangeID()
			p.CompareBaseCommitIDSig.Set(r.CommitID)
			p.bumpData()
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
			tgName := tg.Name
			m.Item(a.tr.Tf("refs.tag_push_named", tgName)).Disabled(p.Loading || len(p.Remotes) == 0).OnClick(func() {
				a.openPushTagDialog(p, tgName)
			})
			m.Item(a.tr.Tf("refs.tag_delete_named", tgName)).Disabled(p.Loading).OnClick(func() {
				a.promptTagDelete(p, tgName)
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
	step := a.logLoadMoreStep()
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
	ui.Row().Key("log-pagination-bar").Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Background(s.Palette.Background),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(s.Padding(t.Space(1), t.Space(2)), s.Gap(t.Space(1.5)))
		}),
	).Children(func() {
		ui.DynamicOn(func() int {
			_ = p.DataRevSig.Get()
			return len(p.Revisions)
		}, func(n int) {
			uikit.Text(a.tr.TfCount("log.truncated_hint", n)).
				Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
		})
		ui.DynamicOn(p.isLoadingValue, func(loading bool) {
			uikit.Button(a.tr.Tf("log.load_more", step), uikit.ButtonOutline).
				Key("log-load-more").
				Style(s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Padding(t.Space(0.5), t.Space(1.75))
				})).
				Disabled(loading).
				OnClick(func() { a.loadMoreLogRevisions(p) })
			uikit.Button(a.tr.T("log.load_all"), uikit.ButtonGhost).
				Key("log-load-all").
				Style(s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Padding(t.Space(0.5), t.Space(1.75))
				})).
				Disabled(loading).
				OnClick(func() { a.loadAllLogRevisions(p) })
		})
	})
}

func logRowColors(th theme.AppTheme, rev jj.Revision, selected bool) (changePrefix, changeRest, summary, meta s.Color) {
	t := th.UI
	if rev.Immutable || rev.Root {
		if selected {
			return t.Text.Alpha(0.84), t.TextMuted, t.Text.Alpha(0.84), t.TextMuted
		}
		return th.Immutable, th.Immutable.Alpha(0.72), th.Immutable, th.Immutable.Alpha(0.86)
	}
	if selected {
		return th.SelectedAccent, t.Text, t.Text, t.Text
	}
	prefix := t.Accent
	if rev.CurrentWorkingCopy {
		prefix = th.WorkingCopy
	}
	return prefix, t.TextMuted, t.Text, t.TextMuted
}

func (a *App) renderLogSummaryCell(p *ProjectUIState, rev jj.Revision, selected bool, summaryClr s.Color) {
	c := ui.Current()
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Overflow(s.Clip),
		s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) }),
	).Children(func() {
		if rev.Immutable || rev.Root {
			uikit.Icon(icons.Lock()).Style(
				s.Width(11),
				s.Height(11),
				s.TextColor(func() s.Color {
					if selected {
						return c.Theme().TextMuted
					}
					return a.currentTheme().Immutable
				}),
			).Tooltip(a.tr.T("badge.immutable_hint"))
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
			uikit.Text(summary).Style(
				s.SingleLine(true),
				s.Ellipsis("…"),
				s.Grow(1),
				s.MinWidth(0),
				s.TextColor(func() s.Color {
					if rev.Immutable || rev.Root {
						return summaryClr
					}
					if selected {
						return c.Theme().Text
					}
					return c.Theme().TextMuted
				}),
			)
		} else {
			weight := s.Regular
			if rev.CurrentWorkingCopy {
				weight = s.Bold
			}
			uikit.Text(summary).Style(
				s.TextColor(summaryClr),
				s.FontWeight(weight),
				s.SingleLine(true),
				s.Ellipsis("…"),
				s.Grow(1),
				s.MinWidth(0),
			)
		}
	})
}

func (a *App) renderCurrentWorkspaceBadge(p *ProjectUIState) {
	c := ui.Current()
	tooltip := a.tr.T("badge.working_copy")
	if ws := p.currentWorkspace(); ws != nil {
		if ws.Root != "" {
			tooltip = a.tr.Tf("badge.workspace_tooltip_path", ws.Name, ws.Root)
		} else {
			tooltip = a.tr.Tf("badge.workspace_tooltip", ws.Name)
		}
	}
	ui.Row().Style(
		s.Align(s.Center),
		s.NoShrink(true),
		s.Padding(2, 7),
		s.BorderWidth(1),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			wc := a.currentTheme().WorkingCopy
			return s.Of(
				s.Gap(t.Space(0.75)),
				s.Radius(t.Space(3)),
				s.Background(wc),
				s.BorderColor(wc),
			)
		}),
	).Tooltip(tooltip).Children(func() {
		uikit.Icon(icons.MapPin()).Style(s.Width(11), s.Height(11), s.TextColor(s.Palette.AccentText), s.NoShrink(true))
		uikit.Text(a.tr.T("badge.working_copy")).Style(
			s.FontSize(func() float32 { return c.Theme().Rem(0.82) }),
			s.FontWeight(s.Bold),
			s.TextColor(s.Palette.AccentText),
			s.SingleLine(true),
			s.NoShrink(true),
		).Unselectable()
	})
}

func (a *App) renderWorkspaceBadge(name, root string) {
	c := ui.Current()
	tooltip := a.tr.Tf("badge.workspace_tooltip", name)
	if root != "" {
		tooltip = a.tr.Tf("badge.workspace_tooltip_path", name, root)
	}
	fgColor := func() s.Color {
		t := c.Theme()
		return a.currentTheme().Workspace.Mix(t.Text, 0.25)
	}
	ui.Row().Style(
		s.Align(s.Center),
		s.NoShrink(true),
		s.Padding(2, 6),
		s.BorderWidth(1),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			clr := a.currentTheme().Workspace
			return s.Of(
				s.Gap(t.Space(0.75)),
				s.Radius(t.Space(3)),
				s.Background(t.Background.Mix(clr, 0.16)),
				s.BorderColor(t.Background.Mix(clr, 0.45)),
			)
		}),
	).Tooltip(tooltip).Children(func() {
		uikit.Icon(icons.Layers()).Style(s.Width(11), s.Height(11), s.TextColor(fgColor), s.NoShrink(true))
		uikit.Text(name).Style(
			s.FontSize(func() float32 { return c.Theme().Rem(0.82) }),
			s.FontWeight(s.Semibold),
			s.TextColor(fgColor),
			s.SingleLine(true),
			s.NoShrink(true),
		).Unselectable()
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
	// Recheck the selected revision on data updates, but keep the note editor
	// mounted when only review records or the file list change.
	type detailKey struct {
		commitID, changeID, displayChangeID                  string
		description, author, email, authorTime               string
		localBookmarks, remoteBookmarks, tags, workingCopies string
		mine, currentWorkingCopy, conflict, immutable        bool
	}
	ui.DynamicOn(func() detailKey {
		_ = ensureSignal(&p.DataRevSig, 0).Get()
		rev := p.findRevisionByCommitID(p.selectedCommitIDValue())
		if rev == nil {
			return detailKey{}
		}
		return detailKey{
			commitID:           rev.CommitID,
			changeID:           rev.ChangeID,
			displayChangeID:    rev.DisplayChangeID(),
			description:        rev.Description,
			author:             rev.AuthorName,
			email:              rev.AuthorEmail,
			authorTime:         rev.AuthorTime,
			localBookmarks:     strings.Join(rev.LocalBookmarks, "\x00"),
			remoteBookmarks:    strings.Join(rev.RemoteBookmarks, "\x00"),
			tags:               strings.Join(rev.Tags, "\x00"),
			workingCopies:      strings.Join(rev.WorkingCopies, "\x00"),
			mine:               rev.Mine,
			currentWorkingCopy: rev.CurrentWorkingCopy,
			conflict:           rev.Conflict,
			immutable:          rev.Immutable,
		}
	}, func(k detailKey) {
		rev := p.findRevisionByCommitID(k.commitID)
		if rev == nil {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Background(s.Palette.Surface),
				s.BorderWidth(1),
				s.Radius(panelRadius),
				s.Dynamic(func() s.Attr { return s.BorderColor(a.currentTheme().SubtleBorder) }),
			).Children(func() {
				uikit.Text(a.tr.T("log.select_revision")).Style(s.TextColor(s.Palette.TextMuted))
			})
			return
		}

		curRev := *rev
		ui.SplitVerticalPercent(p.SplitSignals.Detail, func() {
			a.renderRevisionDetailTop(p, curRev)
		}, func() {
			type previewKey struct {
				rev  uint64
				file string
			}
			ui.DynamicOn(func() previewKey {
				return previewKey{
					rev:  ensureSignal(&p.DataRevSig, 0).Get(),
					file: p.SelectedFileSig.Get(),
				}
			}, func(k previewKey) {
				a.renderPreviewPaneEx(p, p.parentCommitOf(curRev.CommitID), curRev.CommitID, k.file, false, false, true)
			})
		}).Reset(48).Key("log-detail-split").Style(s.Width(s.Fill), s.Height(s.Fill))
	})
}

const detailDescExpandRuneLimit = 120

func isLongRevisionDesc(desc string) bool {
	return strings.ContainsRune(desc, '\n') || utf8.RuneCountInString(desc) > detailDescExpandRuneLimit
}

func (a *App) renderRevisionDescription(p *ProjectUIState, rev jj.Revision) {
	c := ui.Current()
	desc := strings.TrimSpace(rev.Description)
	if desc == "" {
		uikit.Text(a.tr.T("log.no_description"))
		return
	}
	if !isLongRevisionDesc(desc) {
		uikit.Text(desc)
		return
	}

	ui.DynamicOn(func() bool {
		return p.DescExpandedCommitIDSig.Get() == rev.CommitID
	}, func(expanded bool) {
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
			ui.Column().Key("revision-desc-collapsed").Style(
				s.Width(s.Fill),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(0.75)) }),
			).Children(func() {
				uikit.Text(summary).Style(s.MaxLines(2), s.Ellipsis("…"), s.Width(s.Fill))
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
				).Children(func() {
					if hasBody {
						uikit.Text(a.tr.T("detail.desc_folded_hint")).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					} else {
						ui.Box().Style(s.Grow(1))
					}
					uikit.Button("", uikit.ButtonGhost).
						Key("revision-desc-toggle").
						Style(
							s.Radius(4),
							s.Dynamic(func() s.Attr {
								t := c.Theme()
								return s.Padding(t.Space(0.25), t.Space(1))
							}),
						).
						Children(func() {
							ui.Row().Style(
								s.Align(s.Center),
								s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(0.75)) }),
							).Children(func() {
								uikit.Text(a.tr.T("detail.desc_expand")).Style(s.FontSize(11.5), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }), s.SingleLine(true))
								uikit.Icon(icons.ChevronDown()).Style(s.Width(12), s.Height(12), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }))
							})
						}).
						OnClick(func() {
							p.DescExpandedCommitID = rev.CommitID
							p.DescExpandedCommitIDSig.Set(rev.CommitID)
						})
				})
			})
			return
		}

		ui.Column().Key("revision-desc-expanded").Style(
			s.Width(s.Fill),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) }),
		).Children(func() {
			ui.ScrollView().Key("revision-desc-scroll").Style(
				s.Width(s.Fill),
				s.MaxHeight(160),
				s.Background(s.Palette.Background),
				s.BorderWidth(1),
				s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Of(
						s.Padding(t.Space(1.5), t.Space(2)),
						s.BorderColor(a.currentTheme().SubtleBorder),
						s.Radius(t.Radius),
					)
				}),
			).Children(func() {
				uikit.Text(desc)
			})
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.End),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) }),
			).Children(func() {
				uikit.Button("", uikit.ButtonGhost).
					Key("revision-desc-copy").
					Style(
						s.Radius(4),
						s.Dynamic(func() s.Attr {
							t := c.Theme()
							return s.Padding(t.Space(0.25), t.Space(1))
						}),
					).
					Children(func() {
						ui.Row().Style(
							s.Align(s.Center),
							s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(0.75)) }),
						).Children(func() {
							uikit.Icon(icons.Copy()).Style(s.Width(11), s.Height(11), s.TextColor(s.Palette.TextMuted))
							uikit.Text(a.tr.T("detail.desc_copy")).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
						})
					}).
					OnClick(func() {
						c.WriteClipboard(desc)
						a.pushToast(uikit.ToastSuccess, a.tr.T("toast.copied"))
					})
				uikit.Button("", uikit.ButtonGhost).
					Key("revision-desc-toggle").
					Style(
						s.Radius(4),
						s.Dynamic(func() s.Attr {
							t := c.Theme()
							return s.Padding(t.Space(0.25), t.Space(1))
						}),
					).
					Children(func() {
						ui.Row().Style(
							s.Align(s.Center),
							s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(0.75)) }),
						).Children(func() {
							uikit.Text(a.tr.T("detail.desc_collapse")).Style(s.FontSize(11.5), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }), s.SingleLine(true))
							uikit.Icon(icons.ChevronUp()).Style(s.Width(12), s.Height(12), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }))
						})
					}).
					OnClick(func() {
						p.DescExpandedCommitID = ""
						p.DescExpandedCommitIDSig.Set("")
					})
			})
		})
	})
}

func (a *App) renderRevisionDetailTop(p *ProjectUIState, rev jj.Revision) {
	c := ui.Current()

	ui.Column().Key("revision-detail-top").Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) }),
	).Children(func() {
		// 元数据与操作卡片
		ui.Column().Style(
			s.Width(s.Fill),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.Radius(panelRadius),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Of(
					s.Padding(t.Space(2)),
					s.Gap(t.Space(1.25)),
					s.BorderColor(a.currentTheme().SubtleBorder),
				)
			}),
		).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Wrap(true),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) }),
			).Children(func() {
				uikit.Text(a.tr.T("detail.change_id") + ": " + rev.DisplayChangeID()).Style(
					s.Font(func() string { return a.currentTheme().MonoFont.Family }),
					s.FontWeight(s.Bold),
				)
				uikit.Button("", uikit.ButtonGhost).
					Key("copy-change-id").
					Style(s.Width(22), s.Height(22), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.Radius(4)).
					Tooltip(a.tr.T("detail.copy_change")).
					Children(func() {
						uikit.Icon(icons.Copy()).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
					}).
					OnClick(func() {
						c.WriteClipboard(rev.DisplayChangeID())
						a.pushToast(uikit.ToastSuccess, a.tr.T("toast.copied"))
					})
				if rev.CurrentWorkingCopy {
					a.renderCurrentWorkspaceBadge(p)
				}
				a.renderRevisionWorkspaceBadges(p, rev)
				if rev.Immutable {
					ui.Row().Style(
						s.Padding(2, 7),
						s.Align(s.Center),
						s.Background(s.Palette.Background),
						s.BorderWidth(1),
						s.Dynamic(func() s.Attr {
							t := c.Theme()
							return s.Of(
								s.Gap(t.Space(0.75)),
								s.BorderColor(a.currentTheme().SubtleBorder),
								s.Radius(t.Radius),
							)
						}),
					).Tooltip(a.tr.T("badge.immutable_hint")).Children(func() {
						uikit.Icon(icons.Lock()).Style(s.Width(11), s.Height(11), s.TextColor(func() s.Color { return a.currentTheme().Immutable }))
						uikit.Text(a.tr.T("badge.immutable")).Style(s.FontSize(11.5), s.TextColor(func() s.Color { return a.currentTheme().Immutable }), s.SingleLine(true))
					})
				}
				if rev.Conflict {
					ui.DynamicOn(p.isLoadingValue, func(loading bool) {
						uikit.Button(a.tr.T("merge.open"), uikit.ButtonOutline).
							Key("resolve-selected").
							Disabled(loading).
							OnClick(func() { a.openConflictView(p, rev) })
					})
				}
			})

			ui.Row().Style(
				s.Width(s.Fill),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(3)) }),
			).Children(func() {
				author := rev.AuthorName
				if rev.AuthorEmail != "" {
					author = fmt.Sprintf("%s <%s>", rev.AuthorName, rev.AuthorEmail)
				}
				uikit.Text(a.tr.T("detail.author") + ": " + author).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
				uikit.Text(query.ShortTime(rev.AuthorTime)).Style(
					s.Font(func() string { return a.currentTheme().MonoFont.Family }),
					s.TextColor(s.Palette.TextMuted),
					s.SingleLine(true),
				)
			})

			a.renderRevisionDescription(p, rev)
		})

		ui.Show(func() bool {
			_ = ensureSignal(&p.DataRevSig, 0).Get()
			return !review.IsSelf(rev, a.cfg.SelfEmailAliases)
		}, func() {
			a.renderReviewPanel(p, rev)
		})

		// 变更文件 Outline 树
		ui.Column().Style(
			s.Width(s.Fill),
			s.Grow(1),
			s.MinHeight(0),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.Radius(panelRadius),
			s.Overflow(s.Clip),
			s.Dynamic(func() s.Attr { return s.BorderColor(a.currentTheme().SubtleBorder) }),
		).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Background(s.Palette.Background),
				s.Align(s.Center),
				s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Padding(t.Space(1.5), t.Space(2.5))
				}),
			).Children(func() {
				ui.DynamicOn(func() int {
					_ = p.DataRevSig.Get()
					return len(p.Files)
				}, func(n int) {
					uikit.Text(a.tr.Tf("detail.files_header", n)).Style(s.FontWeight(s.Bold), s.FontSize(12))
				})
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(func() s.Color { return a.currentTheme().PanelDivider }))
			ui.DynamicOn(p.DataRevSig.Get, func(_ uint64) {
				if len(p.Files) == 0 {
					ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						uikit.Text(a.tr.T("detail.no_files")).Style(s.TextColor(s.Palette.TextMuted))
					})
					return
				}
				var checkPtr func(string) *bool
				var onCheckChanged func(string, bool)
				if !review.IsSelf(rev, a.cfg.SelfEmailAliases) && p.ReviewStore != nil {
					checkPtr = func(path string) *bool {
						return p.reviewFileCheckPtr(rev.ChangeID, path)
					}
					onCheckChanged = func(path string, checked bool) {
						if p.ReviewBusy || p.ReviewStore == nil {
							p.invalidateReviewCheckboxes()
							p.bumpData()
							return
						}
						reviewer := a.currentReviewerIdentity(p)
						a.saveRevisionReview(p, rev, func(store *review.Store, resolved jj.Revision) error {
							return store.SetFileReviewed(resolved, path, reviewer, checked)
						}, nil)
					}
				}
				a.renderChangedFileTreeWithHook(ensureSet(&p.FileTreeOpen), p.SelectedFileSig, p.FileTreeData, checkPtr, p.ReviewBusy, onCheckChanged, nil, func(path string) {
					p.SelectedFile = path
					if p.SelectedFileSig != nil {
						p.SelectedFileSig.Set(path)
					}
					a.loadRevisionPreview(p, rev.CommitID, path, false)
				}, func(m *ui.Menu, path string) {
					a.fileHistoryMenu(m, p, rev.CommitID, path)
				})
			})
		})
	})
}

func (a *App) renderChangedFileTree(
	openSet *ui.Set[string],
	selSig *ui.Signal[string],
	tree fileTreeData,
	checkPtr func(path string) *bool,
	onSelectFile func(string),
) {
	a.renderChangedFileTreeWithHook(openSet, selSig, tree, checkPtr, false, nil, nil, onSelectFile, nil)
}

type fileTreeCheckState struct {
	state   ui.CheckState
	partial bool
	sel     int
	total   int
}

func (a *App) renderChangedFileTreeWithHook(
	openSet *ui.Set[string],
	selSig *ui.Signal[string],
	tree fileTreeData,
	checkPtr func(path string) *bool,
	checksDisabled bool,
	onCheckChanged func(path string, checked bool),
	onDirCheck func(path string, checked bool),
	onSelectFile func(string),
	onFileMenu func(*ui.Menu, string),
) {
	a.renderChangedFileTreeWithState(openSet, selSig, tree, checkPtr, nil, checksDisabled, onCheckChanged, onDirCheck, onSelectFile, onFileMenu)
}

func (a *App) renderChangedFileTreeWithState(
	openSet *ui.Set[string],
	selSig *ui.Signal[string],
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
	if selSig == nil {
		selSig = ui.NewSignal("")
	}
	if openSet == nil {
		openSet = ui.NewSet[string]()
	}
	firstSel := true
	ui.Watch(selSig.Get, func(item, _ string) {
		if firstSel {
			firstSel = false
			return
		}
		if item != "" && !tree.isDir(item) && onSelectFile != nil {
			onSelectFile(item)
		}
	})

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

	ui.Tree(tree.roots, func(item string) string { return item }, tree.childrenOf, func(item string, _ ui.TreeRow) {
		if tree.isDir(item) {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) }),
			).Children(func() {
				if hasChecks && onDirCheck != nil {
					dirSig := ui.NewSignal(tree.checkStateUnder(item, resolveState))
					first := true
					ui.Watch(dirSig.Get, func(val, _ ui.CheckState) {
						if first {
							first = false
							return
						}
						onDirCheck(item, val == ui.CheckOn)
					})
					ui.CheckboxState(dirSig, "").Key("chk-dir-" + item).Disabled(checksDisabled)
				}
				uikit.Icon(icons.FolderOpen()).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
				uikit.Text(tree.baseName(item)).Style(s.SingleLine(true), s.Ellipsis("…"))
			})
			return
		}
		cf := tree.byPath[item]
		statusClr := func() s.Color { return a.statusColor(cf.Status) }
		var st fileTreeCheckState
		if stateOf != nil {
			st = stateOf(item)
		}
		row := ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) }),
		)
		if onFileMenu != nil {
			row.ContextMenu(func(m *ui.Menu) { onFileMenu(m, item) })
		}
		row.Children(func() {
			if stateOf != nil {
				chkSig := ui.NewSignal(st.state)
				first := true
				ui.Watch(chkSig.Get, func(val, _ ui.CheckState) {
					if first {
						first = false
						return
					}
					if onCheckChanged != nil {
						onCheckChanged(item, val == ui.CheckOn)
					}
				})
				ui.CheckboxState(chkSig, "").Key("chk-" + item).Disabled(checksDisabled)
			} else if checkPtr != nil {
				ptr := checkPtr(item)
				boolSig := ui.NewSignal(*ptr)
				first := true
				ui.Watch(boolSig.Get, func(val, _ bool) {
					if first {
						first = false
						return
					}
					*ptr = val
					if onCheckChanged != nil {
						onCheckChanged(item, val)
					}
				})
				uikit.Checkbox(boolSig, "").Key("chk-" + item).Disabled(checksDisabled)
			}
			uikit.Text(string(cf.Status)).Style(
				s.Font(func() string { return a.currentTheme().MonoFont.Family }),
				s.FontWeight(s.Bold),
				s.TextColor(statusClr),
				s.SingleLine(true),
				s.Width(14),
			)
			if st.partial && st.total > 0 {
				uikit.Text(tree.baseName(item)).Style(s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0))
				uikit.Text(a.tr.Tf("wc.partial_changes_count", st.sel, st.total)).
					Key("partial-count-" + item).
					Style(s.Italic(true), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
				ui.Spacer()
			} else {
				uikit.Text(tree.baseName(item)).Style(s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
			}
			if cf.Added > 0 {
				uikit.Text(fmt.Sprintf("+%d", cf.Added)).Style(
					s.Font(func() string { return a.currentTheme().MonoFont.Family }),
					s.TextColor(func() s.Color { return a.currentTheme().Added }),
					s.SingleLine(true),
				)
			}
			if cf.Deleted > 0 {
				uikit.Text(fmt.Sprintf("-%d", cf.Deleted)).Style(
					s.Font(func() string { return a.currentTheme().MonoFont.Family }),
					s.TextColor(func() s.Color { return a.currentTheme().Deleted }),
					s.SingleLine(true),
				)
			}
		})
	}).Expanded(openSet).Select(selSig).RowHeight(24).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
}
