package uiapp

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/uikit"
)

// RemotesDialogState 保存查看与编辑仓库远端的 UI 状态。
type RemotesDialogState struct {
	Open          bool
	ProjectID     string
	Selected      string
	Name          string
	URL           string
	PrevSelected  string
	PrevURL       string
	PendingSelect string
	AddingNew     bool
}

func findRemote(remotes []jj.Remote, name string) *jj.Remote {
	for i := range remotes {
		if remotes[i].Name == name {
			return &remotes[i]
		}
	}
	return nil
}

func defaultRemoteName(remotes []jj.Remote) string {
	if len(remotes) == 0 {
		return ""
	}
	if r := findRemote(remotes, "origin"); r != nil {
		return r.Name
	}
	return remotes[0].Name
}

func syncRemoteForm(s *RemotesDialogState, rem *jj.Remote) {
	if rem == nil {
		s.Name = ""
		s.URL = ""
		s.PrevSelected = ""
		s.PrevURL = ""
		return
	}
	s.Name = rem.Name
	if jj.RemoteURLSafeForLog(rem.URL) {
		s.URL = rem.URL
	} else {
		s.URL = ""
	}
	s.PrevSelected = rem.Name
	s.PrevURL = rem.URL
}

func (a *App) openRemotesDialog(p *ProjectUIState) {
	if p == nil {
		return
	}
	p.StatusErr = ""
	s := RemotesDialogState{
		Open:      true,
		ProjectID: p.ID,
	}
	if len(p.Remotes) > 0 {
		sel := defaultRemoteName(p.Remotes)
		s.Selected = sel
		syncRemoteForm(&s, findRemote(p.Remotes, sel))
	} else {
		s.AddingNew = true
		s.Name = "origin"
	}
	a.remotesDlg = s
}

func (a *App) renderRemotesDialog() {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	services := c.Services()
	title := a.tr.T("remotes.title")

	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	uikit.Dialog(c.Key("remotes-dialog"), &a.remotesDlg.Open, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Width(640).Padding(t.Space(3)).Gap(t.Space(2))

		s := &a.remotesDlg
		p := a.dialogProject(s.ProjectID, &s.Open)
		if p == nil {
			return
		}

		// 1. 将选中项与表单输入同步为最新项目快照。
		syncRemoteDialogSelection(s, p)

		// 2. 渲染对话框标题栏与“新增远端”按钮。
		a.renderRemotesDialogHeader(p, s, title)

		// 3. 渲染已配置的远端列表（选择、复制、抓取、删除）。
		a.renderRemotesList(services, p, s)

		selectedRemote := findRemote(p.Remotes, s.Selected)
		isAdding := s.AddingNew || selectedRemote == nil
		name := strings.TrimSpace(s.Name)
		url := strings.TrimSpace(s.URL)
		duplicateName := name != "" && ((isAdding && findRemote(p.Remotes, name) != nil) ||
			(!isAdding && name != selectedRemote.Name && findRemote(p.Remotes, name) != nil))
		unsafeURL := url != "" && !jj.RemoteURLSafeForLog(url)

		// 4. 渲染新增/编辑表单卡片与命令预览。
		a.renderRemotesEditorCard(p, s, selectedRemote, isAdding, name, url, duplicateName, unsafeURL)

		// 5. 渲染关闭与添加/保存底部操作按钮。
		a.renderRemotesDialogFooter(p, s, selectedRemote, isAdding, name, url, duplicateName, unsafeURL)
	})
}

func syncRemoteDialogSelection(s *RemotesDialogState, p *ProjectUIState) {
	if s.PendingSelect != "" {
		if !p.Loading {
			if rem := findRemote(p.Remotes, s.PendingSelect); rem != nil {
				s.AddingNew = false
				s.Selected = rem.Name
				syncRemoteForm(s, rem)
			}
			s.PendingSelect = ""
		}
		return
	}
	if s.AddingNew {
		return
	}
	rem := findRemote(p.Remotes, s.Selected)
	if rem == nil {
		if def := defaultRemoteName(p.Remotes); def != "" {
			s.Selected = def
			rem = findRemote(p.Remotes, def)
			syncRemoteForm(s, rem)
		} else {
			s.AddingNew = true
			s.Selected = ""
			s.PrevSelected = ""
			s.PrevURL = ""
			if strings.TrimSpace(s.Name) == "" {
				s.Name = "origin"
			}
		}
		return
	}
	if s.PrevSelected != rem.Name || s.PrevURL != rem.URL {
		syncRemoteForm(s, rem)
	}
}

func (a *App) renderRemotesDialogHeader(p *ProjectUIState, s *RemotesDialogState, title string) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1.5)), style.Align(style.Center)).Children(func() {
		uikit.Icon(icons.Link()).Size(17, 17).TextColor(a.theme.SelectedAccent)
		uikit.Text(title).Bold().FontSize(15)
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		uikit.Badge(c.Key("remotes-count-badge"), fmt.Sprintf("%d", len(p.Remotes)), uikit.BadgeOptions{
			Tone: uikit.BadgeNeutral,
		})
		ui.Spacer()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !s.AddingNew && len(p.Remotes) > 0 {
			btn := uikit.Button(c.Key("remotes-mode-add"), "", uikit.ButtonOutline).
				Padding(t.Space(0.75), t.Space(1.5)).
				Label(a.tr.T("remotes.new_btn")).
				Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Gap(t.Space(1)), style.Align(style.Center)).Children(func() {
						uikit.Icon(icons.Plus()).Size(13, 13)
						uikit.Text(a.tr.T("remotes.new_btn")).FontSize(12).SingleLine()
					})
				})
			if btn.Clicked() {
				s.AddingNew = true
				s.PendingSelect = ""
				s.Name = ""
				s.URL = ""
				p.StatusErr = ""
			}
		}
	})
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
func (a *App) renderRemotesList(services ui.Services, p *ProjectUIState, s *RemotesDialogState) {
	c := ui.Current()
	t := c.Theme()
	uikit.Text(a.tr.T("remotes.configured")).Bold().FontSize(12).TextColor(style.Palette.TextMuted)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(p.Remotes) == 0 {
		// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("remotes-empty-card").Style(style.Width(style.Fill), style.Padding(t.Space(2)), style.Background(style.Palette.
			Surface), style.BorderWidth(1), style.BorderColor(a.theme.SubtleBorder), style.Radius(t.Radius)).Children(func() {
			uikit.Text(a.tr.T("remotes.empty")).FontSize(12.5).TextColor(style.Palette.TextMuted)
		})
		return
	}
	scrollH := float32(len(p.Remotes))*56 + 12
	if scrollH > 180 {
		scrollH = 180
	}
	// TODO(mygo 1.0): .Height(scrollH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.ScrollView().Key("remotes-list-scroll").Style(style.Width(style.Fill), style.Height(scrollH), style.Padding(t.Space(1)), style.Gap(t.Space(1)), style.Background(style.Palette.
		Background), style.BorderWidth(1), style.BorderColor(a.theme.SubtleBorder), style.Radius(t.Radius)).Children(func() {
		for _, r := range p.Remotes {
			a.renderRemoteRow(services, p, s, r)
		}
	})
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
func (a *App) renderRemoteRow(services ui.Services, p *ProjectUIState, s *RemotesDialogState, rem jj.Remote) {
	c := ui.Current()
	t := c.Theme()
	isSel := !s.AddingNew && rem.Name == s.Selected
	safeURL := jj.RemoteURLSafeForLog(rem.URL)
	displayURL := rem.URL
	if !safeURL {
		displayURL = a.tr.T("remotes.url_redacted")
	}
	rowBg := style.Transparent
	rowBorder := a.theme.SubtleBorder
	if isSel {
		rowBg = style.Palette.Surface
		rowBorder = style.Palette.Accent
	}
	// TODO(mygo 1.0): .Padding(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(rowBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("remote-row-"+rem.Name).Style(style.Width(style.Fill), style.Padding(t.Space(0.75), t.Space(1.25)), style.Gap(t.Space(1)), style.Align(style.Center), style.Background(rowBg), style.BorderWidth(1), style.BorderColor(rowBorder), style.Radius(t.Radius)).Children(func() {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		selBtn := uikit.Button(c.Key("remote-sel-"+rem.Name), "", uikit.ButtonGhost).
			Grow(1).MinWidth(0).Padding(t.Space(0.5), t.Space(0.75)).
			Label(rem.Name).
			Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1.5)), style.Align(style.Center)).Children(func() {
					iconClr := style.Palette.TextMuted
					if isSel {
						iconClr = style.Palette.Accent
					}
					uikit.Icon(icons.Globe()).Size(14, 14).TextColor(iconClr)
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
						uikit.Text(rem.Name).Bold().FontSize(13).SingleLine().Ellipsis("…")
						uikit.Text(displayURL).Font(a.theme.MonoFont.Family).FontSize(11.5).
							TextColor(style.Palette.TextMuted).SingleLine().Ellipsis("…")
					})
				})
			})
		if selBtn.Clicked() {
			s.AddingNew = false
			s.Selected = rem.Name
			s.PendingSelect = ""
			syncRemoteForm(s, &rem)
			p.StatusErr = ""
		}

		copyBtn := uikit.Button(c.Key("remote-copy-"+rem.Name), "", uikit.ButtonGhost).
			Size(26, 26).Padding(0).Center().Radius(4).
			Label(a.tr.T("remotes.copy_url") + " " + rem.Name).
			Tooltip(a.tr.T("remotes.copy_url")).
			Disabled(!safeURL || rem.URL == "").
			Children(func() {
				uikit.Icon(icons.Copy()).Size(13, 13).TextColor(style.Palette.TextMuted)
			})
		if copyBtn.Clicked() {
			services.WriteClipboard(rem.URL)
			a.pushToast(uikit.ToastSuccess, a.tr.T("toast.copied"))
		}

		fetchBtn := uikit.Button(c.Key("remote-fetch-"+rem.Name), "", uikit.ButtonGhost).
			Size(26, 26).Padding(0).Center().Radius(4).
			Label(a.tr.T("remotes.fetch_one") + " " + rem.Name).
			Tooltip(a.tr.T("remotes.fetch_one")).
			Disabled(p.Loading).
			Children(func() {
				uikit.Icon(icons.CloudDownload()).Size(13, 13).TextColor(style.Palette.TextMuted)
			})
		if fetchBtn.Clicked() {
			a.execFetch(p, rem.Name, false)
		}

		delBtn := uikit.Button(c.Key("remote-del-"+rem.Name), "", uikit.ButtonGhost).
			Size(26, 26).Padding(0).Center().Radius(4).
			Label(a.tr.T("remotes.remove_btn") + " " + rem.Name).
			Tooltip(a.tr.T("remotes.remove_btn")).
			Disabled(p.Loading).
			Children(func() {
				uikit.Icon(icons.Trash()).Size(13, 13).TextColor(style.Palette.Danger)
			})
		if delBtn.Clicked() {
			remName := rem.Name
			a.confirmDlg = ConfirmDialogState{
				Open:           true,
				Title:          a.tr.T("doctor.remove"),
				Message:        a.tr.T("doctor.remove_warning"),
				Affected:       []string{remName},
				CommandPreview: jj.FormatCommandPreview("git", "remote", "remove", "--", remName),
				OnConfirm: func() {
					if a.projects[p.ID] == p {
						a.runWriteOp(p, "remotes.removed", func(ctx context.Context, cl *jj.Client) error {
							return cl.RemoteRemove(ctx, remName)
						})
					}
				},
			}
		}
	})
}

func (a *App) renderRemotesEditorCard(

	p *ProjectUIState,
	s *RemotesDialogState,
	selectedRemote *jj.Remote,
	isAdding bool,
	name, url string,
	duplicateName, unsafeURL bool,
) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("remotes-editor-card").Style(style.Width(style.Fill), style.Padding(t.Space(2)), style.Gap(t.Space(1.5)), style.Background(style.Palette.
		Surface), style.BorderWidth(1), style.BorderColor(a.theme.SubtleBorder), style.Radius(t.Radius)).Children(func() {
		heading := a.tr.T("remotes.section_add")
		if !isAdding {
			heading = a.tr.Tf("remotes.section_edit", selectedRemote.Name)
		}
		uikit.Text(heading).Bold().FontSize(13)

		uikit.Text(a.tr.T("remotes.name_label")).FontSize(12).TextColor(style.Palette.TextMuted)
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		uikit.TextBox(c.Key("remotes-name-input"), &s.Name, uikit.TextBoxOptions{}).
			Placeholder(a.tr.T("remotes.name_placeholder")).FillWidth()

		uikit.Text(a.tr.T("remotes.url_label")).FontSize(12).TextColor(style.Palette.TextMuted)
		uikit.TextBox(c.Key("remotes-url-input"), &s.URL, uikit.TextBoxOptions{}).
			Placeholder(a.tr.T("remotes.url_placeholder")).FillWidth()

		if !isAdding && !jj.RemoteURLSafeForLog(selectedRemote.URL) {
			uikit.Text(a.tr.T("remotes.url_redacted_hint")).FontSize(11.5).TextColor(style.Palette.Warning)
		}
		if duplicateName {
			uikit.Text(a.tr.T("remotes.err_duplicate")).FontSize(12).TextColor(style.Palette.Danger)
		}
		if unsafeURL {
			uikit.Text(a.tr.T("remotes.err_unsafe_url")).FontSize(12).TextColor(style.Palette.Danger)
		}

		cmds := buildRemoteCommandPreviews(selectedRemote, isAdding, name, url, duplicateName, unsafeURL)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(cmds) > 0 {
			// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(a.theme.ConsoleBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(1.5)), style.Gap(t.Space(0.5)), style.Background(a.theme.ConsoleBg), style.BorderWidth(1), style.BorderColor(style.Palette.
				Border), style.Radius(t.Radius)).Children(func() {
				uikit.Text(a.tr.T("remotes.command_preview")).Bold().FontSize(11.5).TextColor(style.Palette.TextMuted)
				for _, cmd := range cmds {
					uikit.Text(cmd).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(a.theme.SelectedAccent)
				}
			})
		}

		if p.StatusErr != "" {
			uikit.Text(p.StatusErr).FontSize(12).TextColor(style.Palette.Danger)
		}
	})
}

func buildRemoteCommandPreviews(selectedRemote *jj.Remote, isAdding bool, name, url string, duplicateName, unsafeURL bool) []string {
	var cmds []string
	if isAdding {
		if name != "" && url != "" && !duplicateName && !unsafeURL {
			cmds = append(cmds, jj.FormatCommandPreview("git", "remote", "add", "--", name, url))
		}
		return cmds
	}
	nameChanged := name != "" && name != selectedRemote.Name && !duplicateName
	urlChanged := url != "" && url != selectedRemote.URL && !unsafeURL
	targetName := selectedRemote.Name
	if nameChanged {
		cmds = append(cmds, jj.FormatCommandPreview("git", "remote", "rename", "--", selectedRemote.Name, name))
		targetName = name
	}
	if urlChanged {
		cmds = append(cmds, jj.FormatCommandPreview("git", "remote", "set-url", "--", targetName, url))
	}
	return cmds
}

func (a *App) renderRemotesDialogFooter(

	p *ProjectUIState,
	s *RemotesDialogState,
	selectedRemote *jj.Remote,
	isAdding bool,
	name, url string,
	duplicateName, unsafeURL bool,
) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(t.Space(2))).Children(func() {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		if uikit.Button(c.Key("remotes-close-btn"), a.tr.T("dialog.close"), uikit.ButtonSecondary).Clicked() {
			s.Open = false
		}
		if isAdding {
			canAdd := !p.Loading && name != "" && url != "" && !duplicateName && !unsafeURL
			if uikit.Button(c.Key("remotes-submit-add"), a.tr.T("remotes.add_submit"), uikit.ButtonPrimary).
				Disabled(!canAdd).Clicked() {
				newName, newURL := name, url
				s.PendingSelect = newName
				a.runWriteOp(p, "remotes.added", func(ctx context.Context, cl *jj.Client) error {
					return cl.RemoteAdd(ctx, newName, newURL)
				})
			}
			return
		}
		nameChanged := name != selectedRemote.Name
		existingSafe := jj.RemoteURLSafeForLog(selectedRemote.URL)
		urlChanged := url != "" && url != selectedRemote.URL
		missingRequiredURL := existingSafe && url == ""
		canSave := !p.Loading && name != "" && !duplicateName && !unsafeURL && !missingRequiredURL && (nameChanged || urlChanged)
		if uikit.Button(c.Key("remotes-submit-save"), a.tr.T("remotes.save"), uikit.ButtonPrimary).
			Disabled(!canSave).Clicked() {
			oldName := selectedRemote.Name
			newName := name
			newURL := url
			doRename := nameChanged
			doSetURL := urlChanged
			s.PendingSelect = newName
			a.runWriteOp(p, "remotes.saved", func(ctx context.Context, cl *jj.Client) error {
				if doRename {
					if err := cl.RemoteRename(ctx, oldName, newName); err != nil {
						return err
					}
				}
				if doSetURL {
					if err := cl.RemoteSetURL(ctx, newName, newURL); err != nil {
						return err
					}
				}
				return nil
			})
		}
	})
}
