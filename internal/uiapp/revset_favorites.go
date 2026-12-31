package uiapp

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/config"
	"jjgo/internal/icons"
	"jjgo/internal/uikit"
)

// RevsetFavoriteDialogState 持有可编辑表单和当前选中的已保存 Revset。
type RevsetFavoriteDialogState struct {
	Open         bool
	ProjectID    string
	SelectedName string
	Name         string
	Expression   string
	Err          string
	openSig      *ui.Signal[bool]
	nameSig      *ui.Signal[string]
	exprSig      *ui.Signal[string]
	errSig       *ui.Signal[string]
	revSig       *ui.Signal[uint64]
}

func (s *RevsetFavoriteDialogState) ensureSignals() {
	ensureSignal(&s.openSig, s.Open)
	ensureSignal(&s.nameSig, s.Name)
	ensureSignal(&s.exprSig, s.Expression)
	ensureSignal(&s.errSig, s.Err)
	ensureSignal(&s.revSig, 0)
}

func (a *App) closeRevsetFavoriteDialog() {
	a.revsetFavDlg.ensureSignals()
	a.revsetFavDlg.Open = false
	a.revsetFavDlg.openSig.Set(false)
}

func (a *App) revsetFavoritesForProject(p *ProjectUIState) []config.RevsetFavorite {
	if p == nil {
		return nil
	}
	entry, ok := a.cfg.FindProject(p.ID)
	if !ok {
		return nil
	}
	return entry.RevsetFavorites
}

func revsetFavoriteIndex(favorites []config.RevsetFavorite, name string) int {
	for i, favorite := range favorites {
		if config.SameRevsetFavoriteName(favorite.Name, name) {
			return i
		}
	}
	return -1
}

func revsetFavoriteNameUsed(favorites []config.RevsetFavorite, name string, except int) bool {
	for i, favorite := range favorites {
		if i != except && config.SameRevsetFavoriteName(favorite.Name, name) {
			return true
		}
	}
	return false
}

func (a *App) renderSavedRevsetMenu(p *ProjectUIState) {
	c := ui.Current()
	favorites := a.revsetFavoritesForProject(p)
	query := strings.TrimSpace(p.RevsetQuery)
	active := query != "" && slices.ContainsFunc(favorites, func(favorite config.RevsetFavorite) bool {
		return strings.TrimSpace(favorite.Expression) == query
	})
	variant := uikit.ButtonOutline
	if active {
		variant = uikit.ButtonSecondary
	}
	label := a.tr.T("log.saved.menu")
	button := uikit.Button("", variant).
		Key("saved-revsets-menu").
		Style(style.Dynamic(func() style.Attr {
			t := c.Theme()
			return style.Padding(t.Space(0.5), t.Space(1.75))
		})).
		Label(label).
		Tooltip(a.tr.T("log.saved.tooltip"))
	button.Children(func() {
		ui.Row().Style(
			style.Align(style.Center),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(0.75)) }),
		).Children(func() {
			iconColor := style.Palette.TextMuted
			if active {
				iconColor = style.Palette.Accent
			}
			uikit.Icon(icons.Star()).Style(style.Width(12), style.Height(12), style.TextColor(iconColor))
			uikit.Text(label).Style(style.FontSize(12), style.SingleLine(true))
			if len(favorites) > 0 {
				uikit.Text(strconv.Itoa(len(favorites))).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			}
			uikit.Icon(icons.ChevronDown()).Style(style.Width(11), style.Height(11), style.TextColor(style.Palette.TextMuted))
		})
	})
	uikit.MenuButton(button, func(m *uikit.Menu) {
		favorites := a.revsetFavoritesForProject(p)
		query := strings.TrimSpace(p.RevsetQuery)
		m.Group(a.tr.T("log.saved.group"), func(m *uikit.Menu) {
			if len(favorites) == 0 {
				m.Item(a.tr.T("log.saved.empty_menu")).Disabled(true)
				return
			}
			for _, favorite := range favorites {
				favorite := favorite
				m.Item(favorite.Name).
					Checked(query != "" && strings.TrimSpace(favorite.Expression) == query).
					OnClick(func() { a.applyRevsetFavorite(p, favorite) })
			}
		})
		m.Separator()
		m.Item(a.tr.T("log.saved.save_current")).Disabled(query == "").OnClick(func() {
			a.openRevsetFavoriteDialog(p, query, "")
		})
		m.Item(a.tr.T("log.saved.manage")).OnClick(func() {
			a.openRevsetFavoriteDialog(p, "", "")
		})
	})
}

func (a *App) openRevsetFavoriteDialog(p *ProjectUIState, expression, selectedName string) {
	if p == nil {
		return
	}
	a.revsetFavDlg.ensureSignals()
	d := &a.revsetFavDlg
	openSig, nameSig, exprSig, errSig, revSig := d.openSig, d.nameSig, d.exprSig, d.errSig, d.revSig
	state := RevsetFavoriteDialogState{
		Open:      true,
		ProjectID: p.ID,
		openSig:   openSig,
		nameSig:   nameSig,
		exprSig:   exprSig,
		errSig:    errSig,
		revSig:    revSig,
	}
	favorites := a.revsetFavoritesForProject(p)
	if idx := revsetFavoriteIndex(favorites, selectedName); idx >= 0 {
		favorite := favorites[idx]
		state.SelectedName = favorite.Name
		state.Name = favorite.Name
		state.Expression = favorite.Expression
	} else {
		state.Expression = strings.TrimSpace(expression)
	}
	a.revsetFavDlg = state
	nameSig.Set(state.Name)
	exprSig.Set(state.Expression)
	errSig.Set("")
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(true)
}

func (a *App) applyRevsetFavorite(p *ProjectUIState, favorite config.RevsetFavorite) {
	expression := strings.TrimSpace(favorite.Expression)
	if p == nil || expression == "" {
		return
	}
	a.closeRevsetFavoriteDialog()
	if p.RevsetQuery == expression && len(p.TrackedGraphBookmarks) == 0 && p.LogLimitOverride == 0 {
		return
	}
	p.TrackedGraphBookmarks = nil
	p.LogLimitOverride = 0
	p.RevsetPreset = ""
	p.RevsetQuery = expression
	p.LogSearchText = expression
	p.LogSearchRegex = false
	p.syncLogSignals()
	p.bumpData()
	p.StatusErr = ""
	a.RefreshLogOnly(p)
}

func (a *App) persistRevsetFavorites(p *ProjectUIState, favorites []config.RevsetFavorite) error {
	if p == nil {
		return fmt.Errorf("project is not available")
	}
	if a.cfgPath == "" {
		return fmt.Errorf("%s", a.tr.T("log.saved.dialog.readonly"))
	}
	idx := slices.IndexFunc(a.cfg.Projects, func(entry config.ProjectEntry) bool {
		return entry.ID == p.ID
	})
	if idx < 0 {
		return fmt.Errorf("project %q is not registered", p.ID)
	}
	baseFavorites := slices.Clone(a.cfg.Projects[idx].RevsetFavorites)
	wantFavorites := slices.Clone(favorites)
	res := a.commitConfig(context.Background(), config.CommitRequest{
		Kind: config.CommitRevsetFavorites,
		Apply: func(latest *config.Config) (bool, error) {
			targetIdx := slices.IndexFunc(latest.Projects, func(entry config.ProjectEntry) bool {
				return entry.ID == p.ID
			})
			if targetIdx < 0 {
				return false, fmt.Errorf("project %q is not registered", p.ID)
			}
			if !slices.Equal(latest.Projects[targetIdx].RevsetFavorites, baseFavorites) {
				return false, config.ErrConfigConflict
			}
			latest.Projects[targetIdx].RevsetFavorites = slices.Clone(wantFavorites)
			return true, nil
		},
	})
	if res.Status != config.PublishPublished {
		return res.Err
	}
	a.cfg.Revision = res.Revision
	if updated, ok := res.Config.FindProject(p.ID); ok {
		a.cfg.Projects[idx].RevsetFavorites = slices.Clone(updated.RevsetFavorites)
	} else {
		a.cfg.Projects[idx].RevsetFavorites = slices.Clone(wantFavorites)
	}
	return nil
}

func (a *App) saveRevsetFavorite(p *ProjectUIState) {
	s := &a.revsetFavDlg
	s.ensureSignals()
	if p == nil {
		a.closeRevsetFavoriteDialog()
		return
	}
	name := strings.TrimSpace(s.nameSig.Peek())
	expression := strings.TrimSpace(s.exprSig.Peek())
	if name == "" || expression == "" {
		msg := a.tr.T("log.saved.dialog.required")
		s.Err = msg
		s.errSig.Set(msg)
		return
	}

	favorites := slices.Clone(a.revsetFavoritesForProject(p))
	editIdx := -1
	if s.SelectedName != "" {
		editIdx = revsetFavoriteIndex(favorites, s.SelectedName)
		if editIdx < 0 {
			s.SelectedName = ""
			msg := a.tr.T("log.saved.dialog.required")
			s.Err = msg
			s.errSig.Set(msg)
			bumpSignal(&s.revSig)
			return
		}
	}
	if revsetFavoriteNameUsed(favorites, name, editIdx) {
		msg := a.tr.T("log.saved.dialog.duplicate")
		s.Err = msg
		s.errSig.Set(msg)
		return
	}

	favorite := config.RevsetFavorite{Name: name, Expression: expression}
	toastKey := "log.saved.toast.added"
	if editIdx >= 0 {
		favorites[editIdx] = favorite
		toastKey = "log.saved.toast.updated"
	} else {
		favorites = append(favorites, favorite)
	}
	if err := a.persistRevsetFavorites(p, favorites); err != nil {
		msg := a.tr.Tf("log.saved.dialog.save_failed", err)
		s.Err = msg
		s.errSig.Set(msg)
		return
	}
	s.SelectedName = name
	s.Name = name
	s.Expression = expression
	s.Err = ""
	s.nameSig.Set(name)
	s.exprSig.Set(expression)
	s.errSig.Set("")
	bumpSignal(&s.revSig)
	a.pushToast(uikit.ToastSuccess, a.tr.Tf(toastKey, name))
}

func (a *App) deleteRevsetFavorite(p *ProjectUIState, name string) {
	s := &a.revsetFavDlg
	s.ensureSignals()
	favorites := slices.Clone(a.revsetFavoritesForProject(p))
	idx := revsetFavoriteIndex(favorites, name)
	if idx < 0 {
		return
	}
	favorites = slices.Delete(favorites, idx, idx+1)
	if err := a.persistRevsetFavorites(p, favorites); err != nil {
		if s.Open && s.ProjectID == p.ID {
			msg := a.tr.Tf("log.saved.dialog.save_failed", err)
			s.Err = msg
			s.errSig.Set(msg)
		}
		a.pushToast(uikit.ToastError, a.tr.Tf("log.saved.dialog.save_failed", err))
		return
	}
	if config.SameRevsetFavoriteName(s.SelectedName, name) {
		s.SelectedName = ""
		s.Name = ""
		s.Expression = ""
		s.nameSig.Set("")
		s.exprSig.Set("")
	}
	s.Err = ""
	s.errSig.Set("")
	bumpSignal(&s.revSig)
	a.pushToast(uikit.ToastSuccess, a.tr.Tf("log.saved.toast.deleted", name))
}

func (a *App) renderRevsetFavoriteDialog() {
	c := ui.Current()
	s := &a.revsetFavDlg
	s.ensureSignals()
	ui.Watch(s.openSig.Get, func(open, _ bool) { s.Open = open })
	ui.Watch(s.nameSig.Get, func(v, _ string) { s.Name = v })
	ui.Watch(s.exprSig.Get, func(v, _ string) { s.Expression = v })
	ui.Watch(s.errSig.Get, func(v, _ string) { s.Err = v })

	title := a.tr.T("log.saved.dialog.title")
	uikit.Dialog(s.openSig, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Key("revset-favorites-dialog").Style(
			style.Width(720),
			style.Dynamic(func() style.Attr {
				t := c.Theme()
				return style.Of(style.Padding(t.Space(3)), style.Gap(t.Space(2)))
			}),
		)
		p := a.dialogProjectForOpen(s.ProjectID, s.openSig)
		if p == nil {
			return
		}

		// 1. 渲染对话框标题栏与数量徽章。
		ui.Row().Style(
			style.Width(style.Fill),
			style.Align(style.Center),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1.5)) }),
		).Children(func() {
			uikit.Icon(icons.Star()).Style(style.Width(17), style.Height(17), style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }))
			ui.Column().Style(
				style.Grow(1),
				style.MinWidth(0),
				style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(0.25)) }),
			).Children(func() {
				uikit.Text(title).Style(style.FontWeight(style.Bold), style.FontSize(15), style.SingleLine(true))
				uikit.Text(a.tr.T("log.saved.dialog.desc")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
			})
			uikit.Badge(func() string {
				_ = s.revSig.Get()
				return strconv.Itoa(len(a.revsetFavoritesForProject(p)))
			}, uikit.BadgeOptions{Tone: uikit.BadgeNeutral})
		})

		// 2. 渲染已保存 Revset 列表（应用、编辑、删除）。
		ui.DynamicOn(s.revSig.Get, func(_ uint64) {
			a.renderSavedRevsetList(p, s, a.revsetFavoritesForProject(p), strings.TrimSpace(p.RevsetQuery))
		})

		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(func() style.Color { return a.currentTheme().PanelDivider }))

		// 3. 渲染新建/编辑表单与校验提示。
		a.renderSavedRevsetEditor(p, s)

		// 4. 渲染底部关闭按钮。
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
			uikit.Button(a.tr.T("log.saved.dialog.close"), uikit.ButtonSecondary).Key("saved-revsets-close").OnClick(func() {
				a.closeRevsetFavoriteDialog()
			})
		})
	})
}

func (a *App) renderSavedRevsetList(p *ProjectUIState, s *RevsetFavoriteDialogState, favorites []config.RevsetFavorite, query string) {
	c := ui.Current()
	mono := func() string { return a.currentTheme().MonoFont.Family }
	uikit.Text(a.tr.T("log.saved.dialog.list")).Style(style.FontWeight(style.Bold), style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	if len(favorites) == 0 {
		ui.Column().Key("saved-revsets-empty").Style(
			style.Width(style.Fill),
			style.Background(style.Palette.Surface),
			style.BorderWidth(1),
			style.Dynamic(func() style.Attr {
				t := c.Theme()
				return style.Of(
					style.Padding(t.Space(2)),
					style.BorderColor(a.currentTheme().SubtleBorder),
					style.Radius(t.Radius),
				)
			}),
		).Children(func() {
			uikit.Text(a.tr.T("log.saved.empty")).Style(style.FontSize(12.5), style.TextColor(style.Palette.TextMuted))
		})
		return
	}
	listHeight := float32(len(favorites))*58 + 12
	if listHeight > 232 {
		listHeight = 232
	}
	ui.ScrollView().Key("saved-revsets-list").Style(
		style.Width(style.Fill),
		style.Height(listHeight),
		style.Background(style.Palette.Background),
		style.BorderWidth(1),
		style.Dynamic(func() style.Attr {
			t := c.Theme()
			return style.Of(
				style.Padding(t.Space(1)),
				style.Gap(t.Space(1)),
				style.BorderColor(a.currentTheme().SubtleBorder),
				style.Radius(t.Radius),
			)
		}),
	).Children(func() {
		iconBtnStyle := style.Of(
			style.Width(26),
			style.Height(26),
			style.Padding(0),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Radius(4),
		)
		for _, favorite := range favorites {
			favorite := favorite
			selected := config.SameRevsetFavoriteName(s.SelectedName, favorite.Name)
			applied := query != "" && strings.TrimSpace(favorite.Expression) == query
			ui.Row().Key("saved-revset-row-"+favorite.Name).Style(
				style.Width(style.Fill),
				style.Align(style.Center),
				style.BorderWidth(1),
				style.Dynamic(func() style.Attr {
					t := c.Theme()
					rowBg := style.Transparent
					rowBorder := a.currentTheme().SubtleBorder
					if selected {
						rowBg = t.Surface
						rowBorder = t.Accent
					} else if applied {
						rowBg = t.Accent.Alpha(0.08)
						rowBorder = t.Accent.Alpha(0.35)
					}
					return style.Of(
						style.Padding(t.Space(0.75), t.Space(1.25)),
						style.Gap(t.Space(1)),
						style.Background(rowBg),
						style.BorderColor(rowBorder),
						style.Radius(t.Radius),
					)
				}),
			).Children(func() {
				applyLabel := a.tr.Tf("log.saved.action.apply_named", favorite.Name)
				uikit.Button("", uikit.ButtonGhost).
					Style(
						style.Grow(1),
						style.MinWidth(0),
						style.Dynamic(func() style.Attr {
							t := c.Theme()
							return style.Padding(t.Space(0.5), t.Space(1.25))
						}),
					).
					Label(applyLabel).Tooltip(applyLabel).
					Children(func() {
						ui.Row().Style(
							style.Width(style.Fill),
							style.Align(style.Center),
							style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1.5)) }),
						).Children(func() {
							uikit.Icon(icons.Play()).Style(style.Width(13), style.Height(13), style.TextColor(style.Palette.TextMuted))
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
								ui.Row().Style(
									style.Width(style.Fill),
									style.Align(style.Center),
									style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
								).Children(func() {
									uikit.Text(favorite.Name).Style(style.FontWeight(style.Bold), style.FontSize(13), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
									if applied {
										uikit.Text(a.tr.T("log.saved.active")).Style(style.FontSize(11), style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }), style.SingleLine(true))
									}
								})
								uikit.Text(favorite.Expression).Style(
									style.Font(mono),
									style.FontSize(11.5),
									style.TextColor(style.Palette.TextMuted),
									style.SingleLine(true),
									style.Ellipsis("…"),
								)
							})
						})
					}).
					OnClick(func() { a.applyRevsetFavorite(p, favorite) })

				editLabel := a.tr.Tf("log.saved.action.edit_named", favorite.Name)
				uikit.Button("", uikit.ButtonGhost).Style(iconBtnStyle).
					Label(editLabel).Tooltip(editLabel).
					Children(func() {
						uikit.Icon(icons.Pencil()).Style(style.Width(13), style.Height(13), style.TextColor(style.Palette.TextMuted))
					}).
					OnClick(func() { a.openRevsetFavoriteDialog(p, "", favorite.Name) })

				deleteLabel := a.tr.Tf("log.saved.action.delete_named", favorite.Name)
				uikit.Button("", uikit.ButtonGhost).Style(iconBtnStyle).
					Label(deleteLabel).Tooltip(deleteLabel).
					Children(func() {
						uikit.Icon(icons.Trash()).Style(style.Width(13), style.Height(13), style.TextColor(style.Palette.Danger))
					}).
					OnClick(func() { a.deleteRevsetFavorite(p, favorite.Name) })
			})
		}
	})
}

func (a *App) renderSavedRevsetEditor(p *ProjectUIState, s *RevsetFavoriteDialogState) {
	c := ui.Current()
	editIdx := func() int {
		_ = s.revSig.Get()
		if s.SelectedName == "" {
			return -1
		}
		return revsetFavoriteIndex(a.revsetFavoritesForProject(p), s.SelectedName)
	}
	heading := func() string {
		idx := editIdx()
		favorites := a.revsetFavoritesForProject(p)
		if idx >= 0 && idx < len(favorites) {
			return a.tr.Tf("log.saved.dialog.edit", favorites[idx].Name)
		}
		return a.tr.T("log.saved.dialog.new")
	}

	ui.Column().Key("saved-revset-editor").Style(
		style.Width(style.Fill),
		style.Background(style.Palette.Surface),
		style.BorderWidth(1),
		style.Dynamic(func() style.Attr {
			t := c.Theme()
			return style.Of(
				style.Padding(t.Space(2)),
				style.Gap(t.Space(1.5)),
				style.BorderColor(a.currentTheme().SubtleBorder),
				style.Radius(t.Radius),
			)
		}),
	).Children(func() {
		uikit.Text(heading).Style(style.FontWeight(style.Bold), style.FontSize(13))

		uikit.Text(a.tr.T("log.saved.dialog.name")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		uikit.TextInput(s.nameSig).
			Label(a.tr.T("log.saved.dialog.name")).
			Placeholder(a.tr.T("log.saved.dialog.name_placeholder")).
			Style(style.Width(style.Fill)).
			OnChange(func() { s.errSig.Set("") })

		uikit.Text(a.tr.T("log.saved.dialog.expression")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		uikit.TextInput(s.exprSig).
			Label(a.tr.T("log.saved.dialog.expression")).
			Placeholder(a.tr.T("log.saved.dialog.expression_placeholder")).
			Style(style.Width(style.Fill)).
			OnChange(func() { s.errSig.Set("") })

		duplicate := func() bool {
			name := strings.TrimSpace(s.nameSig.Get())
			return name != "" && revsetFavoriteNameUsed(a.revsetFavoritesForProject(p), name, editIdx())
		}
		statusKind := func() string {
			switch {
			case duplicate():
				return "dup"
			case s.errSig.Get() != "":
				return "err"
			case a.cfgPath == "":
				return "ro"
			default:
				return ""
			}
		}
		ui.Show(func() bool { return statusKind() == "dup" }, func() {
			uikit.Text(a.tr.T("log.saved.dialog.duplicate")).Style(style.FontSize(12), style.TextColor(style.Palette.Danger))
		})
		ui.Show(func() bool { return statusKind() == "err" }, func() {
			uikit.Text(s.errSig).Style(style.FontSize(12), style.TextColor(style.Palette.Danger))
		})
		ui.Show(func() bool { return statusKind() == "ro" }, func() {
			uikit.Text(a.tr.T("log.saved.dialog.readonly")).Style(style.FontSize(12), style.TextColor(style.Palette.Warning))
		})

		ui.Row().Style(
			style.Width(style.Fill),
			style.Justify(style.End),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1.5)) }),
		).Children(func() {
			ui.Show(func() bool { return editIdx() >= 0 }, func() {
				uikit.Button(a.tr.T("log.saved.dialog.reset"), uikit.ButtonGhost).Key("saved-revset-new").OnClick(func() {
					s.SelectedName = ""
					s.Name = ""
					s.Expression = ""
					s.Err = ""
					s.nameSig.Set("")
					s.exprSig.Set("")
					s.errSig.Set("")
					bumpSignal(&s.revSig)
				})
			})
			disabled := func() bool {
				name := strings.TrimSpace(s.nameSig.Get())
				expr := strings.TrimSpace(s.exprSig.Get())
				return name == "" || expr == "" || duplicate() || a.cfgPath == ""
			}
			uikit.Button(a.tr.T("log.saved.dialog.save"), uikit.ButtonPrimary).Key("saved-revset-save").
				Disabled(disabled).
				OnClick(func() {
					if !disabled() {
						a.saveRevsetFavorite(p)
					}
				})
		})
	})
}
