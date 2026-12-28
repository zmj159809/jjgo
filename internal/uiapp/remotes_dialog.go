package uiapp

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/jj"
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

func (a *App) renderRemotesDialog(c *ui.Context) {
	t := c.Theme()
	services := c.Services()
	title := a.tr.T("remotes.title")

	components.Dialog(c.Key("remotes-dialog"), &a.remotesDlg.Open, components.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Width(640).Padding(t.Space(3)).Gap(t.Space(2))

		s := &a.remotesDlg
		p := a.dialogProject(s.ProjectID, &s.Open)
		if p == nil {
			return
		}

		// 1. 将选中项与表单输入同步为最新项目快照。
		syncRemoteDialogSelection(s, p)

		// 2. 渲染对话框标题栏与“新增远端”按钮。
		a.renderRemotesDialogHeader(c, p, s, title)

		// 3. 渲染已配置的远端列表（选择、复制、抓取、删除）。
		a.renderRemotesList(c, services, p, s)

		selectedRemote := findRemote(p.Remotes, s.Selected)
		isAdding := s.AddingNew || selectedRemote == nil
		name := strings.TrimSpace(s.Name)
		url := strings.TrimSpace(s.URL)
		duplicateName := name != "" && ((isAdding && findRemote(p.Remotes, name) != nil) ||
			(!isAdding && name != selectedRemote.Name && findRemote(p.Remotes, name) != nil))
		unsafeURL := url != "" && !jj.RemoteURLSafeForLog(url)

		// 4. 渲染新增/编辑表单卡片与命令预览。
		a.renderRemotesEditorCard(c, p, s, selectedRemote, isAdding, name, url, duplicateName, unsafeURL)

		// 5. 渲染关闭与添加/保存底部操作按钮。
		a.renderRemotesDialogFooter(c, p, s, selectedRemote, isAdding, name, url, duplicateName, unsafeURL)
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

func (a *App) renderRemotesDialogHeader(c *ui.Context, p *ProjectUIState, s *RemotesDialogState, title string) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
		components.Icon(c, lucide.Link()).Size(17, 17).TextColor(a.theme.SelectedAccent)
		components.Text(c, title).Bold().FontSize(15)
		components.Badge(c.Key("remotes-count-badge"), fmt.Sprintf("%d", len(p.Remotes)), components.BadgeOptions{
			Tone: components.BadgeNeutral,
		})
		ui.Spacer(c)
		if !s.AddingNew && len(p.Remotes) > 0 {
			btn := components.Button(c.Key("remotes-mode-add"), "", components.ButtonOutline).
				Padding(t.Space(0.75), t.Space(1.5)).
				Label(a.tr.T("remotes.new_btn")).
				Children(func() {
					ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
						components.Icon(c, lucide.Plus()).Size(13, 13)
						components.Text(c, a.tr.T("remotes.new_btn")).FontSize(12).SingleLine()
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

func (a *App) renderRemotesList(c *ui.Context, services ui.Services, p *ProjectUIState, s *RemotesDialogState) {
	t := c.Theme()
	components.Text(c, a.tr.T("remotes.configured")).Bold().FontSize(12).TextColor(t.TextMuted)
	if len(p.Remotes) == 0 {
		ui.Column(c.Key("remotes-empty-card")).FillWidth().Padding(t.Space(2)).
			Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(t.Radius).Children(func() {
			components.Text(c, a.tr.T("remotes.empty")).FontSize(12.5).TextColor(t.TextMuted)
		})
		return
	}
	scrollH := float32(len(p.Remotes))*56 + 12
	if scrollH > 180 {
		scrollH = 180
	}
	ui.Scroll(c.Key("remotes-list-scroll")).FillWidth().Height(scrollH).
		Padding(t.Space(1)).Gap(t.Space(1)).
		Background(t.Background).Border(1, a.theme.SubtleBorder).Radius(t.Radius).Children(func() {
		for _, r := range p.Remotes {
			a.renderRemoteRow(c, services, p, s, r)
		}
	})
}

func (a *App) renderRemoteRow(c *ui.Context, services ui.Services, p *ProjectUIState, s *RemotesDialogState, rem jj.Remote) {
	t := c.Theme()
	isSel := !s.AddingNew && rem.Name == s.Selected
	safeURL := jj.RemoteURLSafeForLog(rem.URL)
	displayURL := rem.URL
	if !safeURL {
		displayURL = a.tr.T("remotes.url_redacted")
	}
	rowBg := ui.Transparent
	rowBorder := a.theme.SubtleBorder
	if isSel {
		rowBg = t.Surface
		rowBorder = t.Accent
	}
	ui.Row(c.Key("remote-row-"+rem.Name)).FillWidth().
		Padding(t.Space(0.75), t.Space(1.25)).Gap(t.Space(1)).
		AlignItems(ui.Center).Background(rowBg).Border(1, rowBorder).Radius(t.Radius).Children(func() {
		selBtn := components.Button(c.Key("remote-sel-"+rem.Name), "", components.ButtonGhost).
			Grow(1).MinWidth(0).Padding(t.Space(0.5), t.Space(0.75)).
			Label(rem.Name).
			Children(func() {
				ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
					iconClr := t.TextMuted
					if isSel {
						iconClr = t.Accent
					}
					components.Icon(c, lucide.Globe()).Size(14, 14).TextColor(iconClr)
					ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
						components.Text(c, rem.Name).Bold().FontSize(13).SingleLine().Ellipsis("…")
						components.Text(c, displayURL).Font(a.theme.MonoFont.Family).FontSize(11.5).
							TextColor(t.TextMuted).SingleLine().Ellipsis("…")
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

		copyBtn := components.Button(c.Key("remote-copy-"+rem.Name), "", components.ButtonGhost).
			Size(26, 26).Padding(0).Center().Radius(4).
			Label(a.tr.T("remotes.copy_url") + " " + rem.Name).
			Tooltip(a.tr.T("remotes.copy_url")).
			Disabled(!safeURL || rem.URL == "").
			Children(func() {
				components.Icon(c, lucide.Copy()).Size(13, 13).TextColor(t.TextMuted)
			})
		if copyBtn.Clicked() {
			services.WriteClipboard(rem.URL)
			a.pushToast(components.ToastSuccess, a.tr.T("toast.copied"))
		}

		fetchBtn := components.Button(c.Key("remote-fetch-"+rem.Name), "", components.ButtonGhost).
			Size(26, 26).Padding(0).Center().Radius(4).
			Label(a.tr.T("remotes.fetch_one") + " " + rem.Name).
			Tooltip(a.tr.T("remotes.fetch_one")).
			Disabled(p.Loading).
			Children(func() {
				components.Icon(c, lucide.CloudDownload()).Size(13, 13).TextColor(t.TextMuted)
			})
		if fetchBtn.Clicked() {
			a.execFetch(p, rem.Name, false)
		}

		delBtn := components.Button(c.Key("remote-del-"+rem.Name), "", components.ButtonGhost).
			Size(26, 26).Padding(0).Center().Radius(4).
			Label(a.tr.T("remotes.remove_btn") + " " + rem.Name).
			Tooltip(a.tr.T("remotes.remove_btn")).
			Disabled(p.Loading).
			Children(func() {
				components.Icon(c, lucide.Trash()).Size(13, 13).TextColor(t.Danger)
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
	c *ui.Context,
	p *ProjectUIState,
	s *RemotesDialogState,
	selectedRemote *jj.Remote,
	isAdding bool,
	name, url string,
	duplicateName, unsafeURL bool,
) {
	t := c.Theme()
	ui.Column(c.Key("remotes-editor-card")).FillWidth().Padding(t.Space(2)).Gap(t.Space(1.5)).
		Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(t.Radius).Children(func() {
		heading := a.tr.T("remotes.section_add")
		if !isAdding {
			heading = a.tr.Tf("remotes.section_edit", selectedRemote.Name)
		}
		components.Text(c, heading).Bold().FontSize(13)

		components.Text(c, a.tr.T("remotes.name_label")).FontSize(12).TextColor(t.TextMuted)
		components.TextBox(c.Key("remotes-name-input"), &s.Name, components.TextBoxOptions{}).
			Placeholder(a.tr.T("remotes.name_placeholder")).FillWidth()

		components.Text(c, a.tr.T("remotes.url_label")).FontSize(12).TextColor(t.TextMuted)
		components.TextBox(c.Key("remotes-url-input"), &s.URL, components.TextBoxOptions{}).
			Placeholder(a.tr.T("remotes.url_placeholder")).FillWidth()

		if !isAdding && !jj.RemoteURLSafeForLog(selectedRemote.URL) {
			components.Text(c, a.tr.T("remotes.url_redacted_hint")).FontSize(11.5).TextColor(t.Warning)
		}
		if duplicateName {
			components.Text(c, a.tr.T("remotes.err_duplicate")).FontSize(12).TextColor(t.Danger)
		}
		if unsafeURL {
			components.Text(c, a.tr.T("remotes.err_unsafe_url")).FontSize(12).TextColor(t.Danger)
		}

		cmds := buildRemoteCommandPreviews(selectedRemote, isAdding, name, url, duplicateName, unsafeURL)
		if len(cmds) > 0 {
			ui.Column(c).FillWidth().Padding(t.Space(1.5)).Gap(t.Space(0.5)).
				Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
				components.Text(c, a.tr.T("remotes.command_preview")).Bold().FontSize(11.5).TextColor(t.TextMuted)
				for _, cmd := range cmds {
					components.Text(c, cmd).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(a.theme.SelectedAccent)
				}
			})
		}

		if p.StatusErr != "" {
			components.Text(c, p.StatusErr).FontSize(12).TextColor(t.Danger)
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
	c *ui.Context,
	p *ProjectUIState,
	s *RemotesDialogState,
	selectedRemote *jj.Remote,
	isAdding bool,
	name, url string,
	duplicateName, unsafeURL bool,
) {
	t := c.Theme()
	ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(2)).Children(func() {
		if components.Button(c.Key("remotes-close-btn"), a.tr.T("dialog.close"), components.ButtonSecondary).Clicked() {
			s.Open = false
		}
		if isAdding {
			canAdd := !p.Loading && name != "" && url != "" && !duplicateName && !unsafeURL
			if components.Button(c.Key("remotes-submit-add"), a.tr.T("remotes.add_submit"), components.ButtonPrimary).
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
		if components.Button(c.Key("remotes-submit-save"), a.tr.T("remotes.save"), components.ButtonPrimary).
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
