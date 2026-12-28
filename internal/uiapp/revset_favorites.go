package uiapp

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/config"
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

func (a *App) renderSavedRevsetMenu(c *ui.Context, p *ProjectUIState) {
	favorites := a.revsetFavoritesForProject(p)
	query := strings.TrimSpace(p.RevsetQuery)
	active := query != "" && slices.ContainsFunc(favorites, func(favorite config.RevsetFavorite) bool {
		return strings.TrimSpace(favorite.Expression) == query
	})
	variant := components.ButtonOutline
	if active {
		variant = components.ButtonSecondary
	}
	t := c.Theme()
	label := a.tr.T("log.saved.menu")
	button := components.Button(c.Key("saved-revsets-menu"), "", variant).
		Padding(t.Space(0.5), t.Space(1.75)).
		Label(label).
		Tooltip(a.tr.T("log.saved.tooltip"))
	button.Children(func() {
		ui.Row(c).Gap(t.Space(0.75)).AlignItems(ui.Center).Children(func() {
			iconColor := t.TextMuted
			if active {
				iconColor = t.Accent
			}
			components.Icon(c, lucide.Star()).Size(12, 12).TextColor(iconColor)
			components.Text(c, label).FontSize(12).SingleLine()
			if len(favorites) > 0 {
				components.Text(c, strconv.Itoa(len(favorites))).FontSize(11).TextColor(t.TextMuted).SingleLine()
			}
			components.Icon(c, lucide.ChevronDown()).Size(11, 11).TextColor(t.TextMuted)
		})
	})
	components.MenuButton(c, button, func(m *components.Menu) {
		m.Group(a.tr.T("log.saved.group"), func(m *components.Menu) {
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
	a.pushToast(components.ToastSuccess, a.tr.Tf(toastKey, name))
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
		a.pushToast(components.ToastError, a.tr.Tf("log.saved.dialog.save_failed", err))
		return
	}
	if config.SameRevsetFavoriteName(a.revsetFavDlg.SelectedName, name) {
		a.revsetFavDlg.SelectedName = ""
		a.revsetFavDlg.Name = ""
		a.revsetFavDlg.Expression = ""
	}
	a.revsetFavDlg.Err = ""
	a.pushToast(components.ToastSuccess, a.tr.Tf("log.saved.toast.deleted", name))
}

func (a *App) renderRevsetFavoriteDialog(c *ui.Context) {
	t := c.Theme()
	title := a.tr.T("log.saved.dialog.title")
	components.Dialog(c.Key("revset-favorites-dialog"), &a.revsetFavDlg.Open, components.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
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
		ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.Star()).Size(17, 17).TextColor(a.theme.SelectedAccent)
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(0.25)).Children(func() {
				components.Text(c, title).Bold().FontSize(15).SingleLine()
				components.Text(c, a.tr.T("log.saved.dialog.desc")).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
			})
			components.Badge(c, strconv.Itoa(len(favorites)), components.BadgeOptions{Tone: components.BadgeNeutral})
		})

		// 2. 渲染已保存 Revset 列表（应用、编辑、删除）。
		a.renderSavedRevsetList(c, p, s, favorites, query)

		ui.Box(c).FillWidth().Height(1).Background(a.theme.PanelDivider)

		// 3. 渲染新建/编辑表单与校验提示。
		a.renderSavedRevsetEditor(c, p, s, favorites, editIdx)

		// 4. 渲染底部关闭按钮。
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			if components.Button(c.Key("saved-revsets-close"), a.tr.T("log.saved.dialog.close"), components.ButtonSecondary).Clicked() {
				s.Open = false
			}
		})
	})
}

func (a *App) renderSavedRevsetList(c *ui.Context, p *ProjectUIState, s *RevsetFavoriteDialogState, favorites []config.RevsetFavorite, query string) {
	t := c.Theme()
	components.Text(c, a.tr.T("log.saved.dialog.list")).Bold().FontSize(12).TextColor(t.TextMuted)
	if len(favorites) == 0 {
		ui.Column(c.Key("saved-revsets-empty")).FillWidth().Padding(t.Space(2)).
			Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(t.Radius).Children(func() {
			components.Text(c, a.tr.T("log.saved.empty")).FontSize(12.5).TextColor(t.TextMuted)
		})
		return
	}
	listHeight := float32(len(favorites))*58 + 12
	if listHeight > 232 {
		listHeight = 232
	}
	ui.Scroll(c.Key("saved-revsets-list")).FillWidth().Height(listHeight).
		Padding(t.Space(1)).Gap(t.Space(1)).
		Background(t.Background).Border(1, a.theme.SubtleBorder).Radius(t.Radius).Children(func() {
		for _, favorite := range favorites {
			favorite := favorite
			selected := config.SameRevsetFavoriteName(s.SelectedName, favorite.Name)
			applied := query != "" && strings.TrimSpace(favorite.Expression) == query
			rowBg := ui.Transparent
			rowBorder := a.theme.SubtleBorder
			if selected {
				rowBg = t.Surface
				rowBorder = t.Accent
			} else if applied {
				rowBg = t.Accent.Alpha(0.08)
				rowBorder = t.Accent.Alpha(0.35)
			}
			ui.Row(c.Key("saved-revset-row-"+favorite.Name)).FillWidth().
				Padding(t.Space(0.75), t.Space(1.25)).Gap(t.Space(1)).
				AlignItems(ui.Center).Background(rowBg).Border(1, rowBorder).Radius(t.Radius).Children(func() {
				applyLabel := a.tr.Tf("log.saved.action.apply_named", favorite.Name)
				apply := components.Button(c, "", components.ButtonGhost).
					Grow(1).MinWidth(0).Padding(t.Space(0.5), t.Space(0.75)).
					Label(applyLabel).Tooltip(applyLabel)
				apply.Children(func() {
					ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
						components.Icon(c, lucide.Play()).Size(13, 13).TextColor(t.TextMuted)
						ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
							ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
								components.Text(c, favorite.Name).Bold().FontSize(13).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
								if applied {
									components.Text(c, a.tr.T("log.saved.active")).FontSize(11).TextColor(a.theme.SelectedAccent).SingleLine()
								}
							})
							components.Text(c, favorite.Expression).Font(a.theme.MonoFont.Family).FontSize(11.5).
								TextColor(t.TextMuted).SingleLine().Ellipsis("…")
						})
					})
				})
				if apply.Clicked() {
					a.applyRevsetFavorite(p, favorite)
				}

				editLabel := a.tr.Tf("log.saved.action.edit_named", favorite.Name)
				if components.Button(c, "", components.ButtonGhost).Size(26, 26).Padding(0).Center().Radius(4).
					Label(editLabel).Tooltip(editLabel).
					Children(func() {
						components.Icon(c, lucide.Pencil()).Size(13, 13).TextColor(t.TextMuted)
					}).Clicked() {
					a.openRevsetFavoriteDialog(p, "", favorite.Name)
				}

				deleteLabel := a.tr.Tf("log.saved.action.delete_named", favorite.Name)
				if components.Button(c, "", components.ButtonGhost).Size(26, 26).Padding(0).Center().Radius(4).
					Label(deleteLabel).Tooltip(deleteLabel).
					Children(func() {
						components.Icon(c, lucide.Trash()).Size(13, 13).TextColor(t.Danger)
					}).Clicked() {
					a.deleteRevsetFavorite(p, favorite.Name)
				}
			})
		}
	})
}

func (a *App) renderSavedRevsetEditor(c *ui.Context, p *ProjectUIState, s *RevsetFavoriteDialogState, favorites []config.RevsetFavorite, editIdx int) {
	t := c.Theme()
	heading := a.tr.T("log.saved.dialog.new")
	if editIdx >= 0 {
		heading = a.tr.Tf("log.saved.dialog.edit", favorites[editIdx].Name)
	}
	ui.Column(c.Key("saved-revset-editor")).FillWidth().Padding(t.Space(2)).Gap(t.Space(1.5)).
		Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(t.Radius).Children(func() {
		components.Text(c, heading).Bold().FontSize(13)

		components.Text(c, a.tr.T("log.saved.dialog.name")).FontSize(12).TextColor(t.TextMuted)
		nameInput := components.TextBox(c, &s.Name, components.TextBoxOptions{}).
			Label(a.tr.T("log.saved.dialog.name")).
			Placeholder(a.tr.T("log.saved.dialog.name_placeholder")).
			FillWidth()

		components.Text(c, a.tr.T("log.saved.dialog.expression")).FontSize(12).TextColor(t.TextMuted)
		expressionInput := components.TextBox(c, &s.Expression, components.TextBoxOptions{}).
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
			components.Text(c, a.tr.T("log.saved.dialog.duplicate")).FontSize(12).TextColor(t.Danger)
		case s.Err != "":
			components.Text(c, s.Err).FontSize(12).TextColor(t.Danger)
		case a.cfgPath == "":
			components.Text(c, a.tr.T("log.saved.dialog.readonly")).FontSize(12).TextColor(t.Warning)
		}

		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(1.5)).Children(func() {
			if editIdx >= 0 {
				if components.Button(c.Key("saved-revset-new"), a.tr.T("log.saved.dialog.reset"), components.ButtonGhost).Clicked() {
					s.SelectedName = ""
					s.Name = ""
					s.Expression = ""
					s.Err = ""
				}
			}
			save := components.Button(c.Key("saved-revset-save"), a.tr.T("log.saved.dialog.save"), components.ButtonPrimary).
				Disabled(required || duplicate || a.cfgPath == "")
			if save.Clicked() && !required && !duplicate && a.cfgPath != "" {
				a.saveRevsetFavorite(p)
			}
		})
	})
}
