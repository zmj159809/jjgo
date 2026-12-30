package uiapp

import (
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
	t := c.Theme()
	label := a.tr.T("log.saved.menu")
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	button := uikit.Button(c.Key("saved-revsets-menu"), "", variant).
		Padding(t.Space(0.5), t.Space(1.75)).
		Label(label).
		Tooltip(a.tr.T("log.saved.tooltip"))
	button.Children(func() {
		// TODO(mygo 1.0): .Gap(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Gap(t.Space(0.75)), style.Align(style.Center)).Children(func() {
			iconColor := style.Palette.TextMuted
			if active {
				iconColor = style.Palette.Accent
			}
			uikit.Icon(icons.Star()).Size(12, 12).TextColor(iconColor)
			uikit.Text(label).FontSize(12).SingleLine()
			if len(favorites) > 0 {
				uikit.Text(strconv.Itoa(len(favorites))).FontSize(11).TextColor(style.Palette.TextMuted).SingleLine()
			}
			uikit.Icon(icons.ChevronDown()).Size(11, 11).TextColor(style.Palette.TextMuted)
		})
	})
	uikit.MenuButton(button, func(m *uikit.Menu) {
		m.Group(a.tr.T("log.saved.group"), func(m *uikit.Menu) {
			if len(favorites) == 0 {
				m.Item(a.tr.T("log.saved.empty_menu")).Disabled(true)
				return
			}
			for _, favorite := range favorites {
				favorite := favorite
				item := m.Item(favorite.Name).
					Checked(query != "" && strings.TrimSpace(favorite.Expression) == query)
				if item.Chosen() {
					a.applyRevsetFavorite(p, favorite)
				}
			}
		})
		m.Separator()
		if m.Item(a.tr.T("log.saved.save_current")).Disabled(query == "").Chosen() {
			a.openRevsetFavoriteDialog(p, query, "")
		}
		if m.Item(a.tr.T("log.saved.manage")).Chosen() {
			a.openRevsetFavoriteDialog(p, "", "")
		}
	})
}

func (a *App) openRevsetFavoriteDialog(p *ProjectUIState, expression, selectedName string) {
	if p == nil {
		return
	}
	state := RevsetFavoriteDialogState{
		Open:      true,
		ProjectID: p.ID,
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
}

func (a *App) applyRevsetFavorite(p *ProjectUIState, favorite config.RevsetFavorite) {
	expression := strings.TrimSpace(favorite.Expression)
	if p == nil || expression == "" {
		return
	}
	a.revsetFavDlg.Open = false
	if p.RevsetQuery == expression && len(p.TrackedGraphBookmarks) == 0 && p.LogLimitOverride == 0 {
		return
	}
	p.TrackedGraphBookmarks = nil
	p.LogLimitOverride = 0
	p.RevsetPreset = ""
	p.RevsetQuery = expression
	p.LogSearchText = expression
	p.LogSearchRegex = false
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
	next := a.cfg
	next.Projects = slices.Clone(a.cfg.Projects)
	next.Projects[idx].RevsetFavorites = slices.Clone(favorites)
	if err := config.Save(a.cfgPath, next); err != nil {
		return err
	}
	a.cfg.Projects = next.Projects
	return nil
}

func (a *App) saveRevsetFavorite(p *ProjectUIState) {
	s := &a.revsetFavDlg
	if p == nil {
		s.Open = false
		return
	}
	name := strings.TrimSpace(s.Name)
	expression := strings.TrimSpace(s.Expression)
	if name == "" || expression == "" {
		s.Err = a.tr.T("log.saved.dialog.required")
		return
	}

	favorites := slices.Clone(a.revsetFavoritesForProject(p))
	editIdx := -1
	if s.SelectedName != "" {
		editIdx = revsetFavoriteIndex(favorites, s.SelectedName)
		if editIdx < 0 {
			s.SelectedName = ""
			s.Err = a.tr.T("log.saved.dialog.required")
			return
		}
	}
	if revsetFavoriteNameUsed(favorites, name, editIdx) {
		s.Err = a.tr.T("log.saved.dialog.duplicate")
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
		s.Err = a.tr.Tf("log.saved.dialog.save_failed", err)
		return
	}
	s.SelectedName = name
	s.Name = name
	s.Expression = expression
	s.Err = ""
	a.pushToast(uikit.ToastSuccess, a.tr.Tf(toastKey, name))
}

func (a *App) deleteRevsetFavorite(p *ProjectUIState, name string) {
	favorites := slices.Clone(a.revsetFavoritesForProject(p))
	idx := revsetFavoriteIndex(favorites, name)
	if idx < 0 {
		return
	}
	favorites = slices.Delete(favorites, idx, idx+1)
	if err := a.persistRevsetFavorites(p, favorites); err != nil {
		if a.revsetFavDlg.Open && a.revsetFavDlg.ProjectID == p.ID {
			a.revsetFavDlg.Err = a.tr.Tf("log.saved.dialog.save_failed", err)
		}
		a.pushToast(uikit.ToastError, a.tr.Tf("log.saved.dialog.save_failed", err))
		return
	}
	if config.SameRevsetFavoriteName(a.revsetFavDlg.SelectedName, name) {
		a.revsetFavDlg.SelectedName = ""
		a.revsetFavDlg.Name = ""
		a.revsetFavDlg.Expression = ""
	}
	a.revsetFavDlg.Err = ""
	a.pushToast(uikit.ToastSuccess, a.tr.Tf("log.saved.toast.deleted", name))
}

func (a *App) renderRevsetFavoriteDialog() {
	c := ui.Current()
	t := c.Theme()
	title := a.tr.T("log.saved.dialog.title")
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	uikit.Dialog(c.Key("revset-favorites-dialog"), &a.revsetFavDlg.Open, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Width(720).Padding(t.Space(3)).Gap(t.Space(2))
		s := &a.revsetFavDlg
		p := a.dialogProject(s.ProjectID, &s.Open)
		if p == nil {
			return
		}
		favorites := a.revsetFavoritesForProject(p)
		query := strings.TrimSpace(p.RevsetQuery)
		editIdx := -1
		if s.SelectedName != "" {
			editIdx = revsetFavoriteIndex(favorites, s.SelectedName)
		}

		// 1. 渲染对话框标题栏与数量徽章。
		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1.5)), style.Align(style.Center)).Children(func() {
			uikit.Icon(icons.Star()).Size(17, 17).TextColor(a.theme.SelectedAccent)
			// TODO(mygo 1.0): .Gap(t.Space(0.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(0.25))).Children(func() {
				uikit.Text(title).Bold().FontSize(15).SingleLine()
				uikit.Text(a.tr.T("log.saved.dialog.desc")).FontSize(12).TextColor(style.Palette.TextMuted).SingleLine().Ellipsis("…")
			})
			uikit.Badge(strconv.Itoa(len(favorites)), uikit.BadgeOptions{Tone: uikit.BadgeNeutral})
		})

		// 2. 渲染已保存 Revset 列表（应用、编辑、删除）。
		a.renderSavedRevsetList(p, s, favorites, query)

		// TODO(mygo 1.0): .Background(a.theme.PanelDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(a.theme.PanelDivider))

		// 3. 渲染新建/编辑表单与校验提示。
		a.renderSavedRevsetEditor(p, s, favorites, editIdx)

		// 4. 渲染底部关闭按钮。
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
			if uikit.Button(c.Key("saved-revsets-close"), a.tr.T("log.saved.dialog.close"), uikit.ButtonSecondary).Clicked() {
				s.Open = false
			}
		})
	})
}

func (a *App) renderSavedRevsetList(p *ProjectUIState, s *RevsetFavoriteDialogState, favorites []config.RevsetFavorite, query string) {
	c := ui.Current()
	t := c.Theme()
	uikit.Text(a.tr.T("log.saved.dialog.list")).Bold().FontSize(12).TextColor(style.Palette.TextMuted)
	if len(favorites) == 0 {
		// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("saved-revsets-empty").Style(style.Width(style.Fill), style.Padding(t.Space(2)), style.Background(style.Palette.
			Surface), style.BorderWidth(1), style.BorderColor(a.theme.SubtleBorder), style.Radius(t.Radius)).Children(func() {
			uikit.Text(a.tr.T("log.saved.empty")).FontSize(12.5).TextColor(style.Palette.TextMuted)
		})
		return
	}
	listHeight := float32(len(favorites))*58 + 12
	if listHeight > 232 {
		listHeight = 232
	}
	// TODO(mygo 1.0): .Height(listHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.ScrollView().Key("saved-revsets-list").Style(style.Width(style.Fill), style.Height(listHeight), style.Padding(t.Space(1)), style.Gap(t.Space(1)), style.Background(style.Palette.
		Background), style.BorderWidth(1), style.BorderColor(a.theme.SubtleBorder), style.Radius(t.Radius)).Children(func() {
		for _, favorite := range favorites {
			favorite := favorite
			selected := config.SameRevsetFavoriteName(s.SelectedName, favorite.Name)
			applied := query != "" && strings.TrimSpace(favorite.Expression) == query
			rowBg := style.Transparent
			rowBorder := a.theme.SubtleBorder
			if selected {
				rowBg = style.Palette.Surface
				rowBorder = style.Palette.Accent
			} else if applied {
				rowBg = style.Palette.Accent.Alpha(0.08)
				rowBorder = style.Palette.Accent.Alpha(0.35)
			}
			// TODO(mygo 1.0): .Padding(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(rowBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("saved-revset-row-"+favorite.Name).Style(style.Width(style.Fill), style.Padding(t.Space(0.75), t.Space(1.25)), style.Gap(t.Space(1)), style.Align(style.Center), style.Background(rowBg), style.BorderWidth(1), style.BorderColor(rowBorder), style.Radius(t.Radius)).Children(func() {
				applyLabel := a.tr.Tf("log.saved.action.apply_named", favorite.Name)
				apply := uikit.Button("", uikit.ButtonGhost).
					Grow(1).MinWidth(0).Padding(t.Space(0.5), t.Space(1.25)).
					Label(applyLabel).Tooltip(applyLabel)
				apply.Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1.5)), style.Align(style.Center)).Children(func() {
						uikit.Icon(icons.Play()).Size(13, 13).TextColor(style.Palette.TextMuted)
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
							// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1)), style.Align(style.Center)).Children(func() {
								uikit.Text(favorite.Name).Bold().FontSize(13).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
								if applied {
									uikit.Text(a.tr.T("log.saved.active")).FontSize(11).TextColor(a.theme.SelectedAccent).SingleLine()
								}
							})
							uikit.Text(favorite.Expression).Font(a.theme.MonoFont.Family).FontSize(11.5).
								TextColor(style.Palette.TextMuted).SingleLine().Ellipsis("…")
						})
					})
				})
				if apply.Clicked() {
					a.applyRevsetFavorite(p, favorite)
				}

				editLabel := a.tr.Tf("log.saved.action.edit_named", favorite.Name)
				if uikit.Button("", uikit.ButtonGhost).Size(26, 26).Padding(0).Center().Radius(4).
					Label(editLabel).Tooltip(editLabel).
					Children(func() {
						uikit.Icon(icons.Pencil()).Size(13, 13).TextColor(style.Palette.TextMuted)
					}).Clicked() {
					a.openRevsetFavoriteDialog(p, "", favorite.Name)
				}

				deleteLabel := a.tr.Tf("log.saved.action.delete_named", favorite.Name)
				if uikit.Button("", uikit.ButtonGhost).Size(26, 26).Padding(0).Center().Radius(4).
					Label(deleteLabel).Tooltip(deleteLabel).
					Children(func() {
						uikit.Icon(icons.Trash()).Size(13, 13).TextColor(style.Palette.Danger)
					}).Clicked() {
					a.deleteRevsetFavorite(p, favorite.Name)
				}
			})
		}
	})
}

func (a *App) renderSavedRevsetEditor(p *ProjectUIState, s *RevsetFavoriteDialogState, favorites []config.RevsetFavorite, editIdx int) {
	c := ui.Current()
	t := c.Theme()
	heading := a.tr.T("log.saved.dialog.new")
	if editIdx >= 0 {
		heading = a.tr.Tf("log.saved.dialog.edit", favorites[editIdx].Name)
	}
	// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("saved-revset-editor").Style(style.Width(style.Fill), style.Padding(t.Space(2)), style.Gap(t.Space(1.5)), style.Background(style.Palette.
		Surface), style.BorderWidth(1), style.BorderColor(a.theme.SubtleBorder), style.Radius(t.Radius)).Children(func() {
		uikit.Text(heading).Bold().FontSize(13)

		uikit.Text(a.tr.T("log.saved.dialog.name")).FontSize(12).TextColor(style.Palette.TextMuted)
		nameInput := uikit.TextBox(&s.Name, uikit.TextBoxOptions{}).
			Label(a.tr.T("log.saved.dialog.name")).
			Placeholder(a.tr.T("log.saved.dialog.name_placeholder")).
			FillWidth()

		uikit.Text(a.tr.T("log.saved.dialog.expression")).FontSize(12).TextColor(style.Palette.TextMuted)
		expressionInput := uikit.TextBox(&s.Expression, uikit.TextBoxOptions{}).
			Label(a.tr.T("log.saved.dialog.expression")).
			Placeholder(a.tr.T("log.saved.dialog.expression_placeholder")).
			FillWidth()
		if nameInput.Changed() || expressionInput.Changed() {
			s.Err = ""
		}

		name := strings.TrimSpace(s.Name)
		expression := strings.TrimSpace(s.Expression)
		required := name == "" || expression == ""
		duplicate := name != "" && revsetFavoriteNameUsed(favorites, name, editIdx)
		switch {
		case duplicate:
			uikit.Text(a.tr.T("log.saved.dialog.duplicate")).FontSize(12).TextColor(style.Palette.Danger)
		case s.Err != "":
			uikit.Text(s.Err).FontSize(12).TextColor(style.Palette.Danger)
		case a.cfgPath == "":
			uikit.Text(a.tr.T("log.saved.dialog.readonly")).FontSize(12).TextColor(style.Palette.Warning)
		}

		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(t.Space(1.5))).Children(func() {
			if editIdx >= 0 {
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				if uikit.Button(c.Key("saved-revset-new"), a.tr.T("log.saved.dialog.reset"), uikit.ButtonGhost).Clicked() {
					s.SelectedName = ""
					s.Name = ""
					s.Expression = ""
					s.Err = ""
				}
			}
			save := uikit.Button(c.Key("saved-revset-save"), a.tr.T("log.saved.dialog.save"), uikit.ButtonPrimary).
				Disabled(required || duplicate || a.cfgPath == "")
			if save.Clicked() && !required && !duplicate && a.cfgPath != "" {
				a.saveRevsetFavorite(p)
			}
		})
	})
}
