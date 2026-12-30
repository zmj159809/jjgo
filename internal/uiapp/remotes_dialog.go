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
	openSig       *ui.Signal[bool]
	nameSig       *ui.Signal[string]
	urlSig        *ui.Signal[string]
	revSig        *ui.Signal[uint64]
}

func (s *RemotesDialogState) ensureSignals() {
	ensureSignal(&s.openSig, s.Open)
	ensureSignal(&s.nameSig, s.Name)
	ensureSignal(&s.urlSig, s.URL)
	ensureSignal(&s.revSig, 0)
}

func (a *App) closeRemotesDialog() {
	a.remotesDlg.ensureSignals()
	a.remotesDlg.Open = false
	a.remotesDlg.openSig.Set(false)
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
	} else {
		s.Name = rem.Name
		if jj.RemoteURLSafeForLog(rem.URL) {
			s.URL = rem.URL
		} else {
			s.URL = ""
		}
		s.PrevSelected = rem.Name
		s.PrevURL = rem.URL
	}
	if s.nameSig != nil {
		s.nameSig.Set(s.Name)
	}
	if s.urlSig != nil {
		s.urlSig.Set(s.URL)
	}
}

func (a *App) openRemotesDialog(p *ProjectUIState) {
	if p == nil {
		return
	}
	p.StatusErr = ""
	a.remotesDlg.ensureSignals()
	openSig, nameSig, urlSig, revSig := a.remotesDlg.openSig, a.remotesDlg.nameSig, a.remotesDlg.urlSig, a.remotesDlg.revSig
	s := RemotesDialogState{
		Open:      true,
		ProjectID: p.ID,
		openSig:   openSig,
		nameSig:   nameSig,
		urlSig:    urlSig,
		revSig:    revSig,
	}
	if len(p.Remotes) > 0 {
		sel := defaultRemoteName(p.Remotes)
		s.Selected = sel
		syncRemoteForm(&s, findRemote(p.Remotes, sel))
	} else {
		s.AddingNew = true
		s.Name = "origin"
		nameSig.Set("origin")
		urlSig.Set("")
	}
	a.remotesDlg = s
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(true)
}

func (a *App) renderRemotesDialog() {
	c := ui.Current()
	s := &a.remotesDlg
	s.ensureSignals()
	ui.Watch(s.openSig.Get, func(open, _ bool) { s.Open = open })
	ui.Watch(s.nameSig.Get, func(v, _ string) { s.Name = v })
	ui.Watch(s.urlSig.Get, func(v, _ string) { s.URL = v })

	title := a.tr.T("remotes.title")
	uikit.Dialog(s.openSig, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Key("remotes-dialog").Style(
			style.Width(640),
			style.Dynamic(func() style.Attr {
				t := c.Theme()
				return style.Of(style.Padding(t.Space(3)), style.Gap(t.Space(2)))
			}),
		)

		p := a.dialogProjectForOpen(s.ProjectID, s.openSig)
		if p == nil {
			return
		}
		// 监听加载状态变化，在写操作完成后自动选中新远端或同步表单。
		ui.Watch(func() bool {
			_ = s.revSig.Get()
			return p.isLoadingValue()
		}, func(_, _ bool) {
			if syncRemoteDialogSelection(s, p) {
				bumpSignal(&s.revSig)
			}
		})
		syncRemoteDialogSelection(s, p)

		// 1. 渲染对话框标题栏与“新增远端”按钮。
		a.renderRemotesDialogHeader(p, s, title)

		// 2. 渲染已配置的远端列表（选择、复制、抓取、删除）。
		ui.DynamicOn(s.revSig.Get, func(_ uint64) {
			a.renderRemotesList(p, s)
		})

		// 3. 渲染新增/编辑表单卡片与命令预览（输入框留在 DynamicOn 之外以保持焦点）。
		a.renderRemotesEditorCard(p, s)

		// 4. 渲染关闭与添加/保存底部操作按钮。
		a.renderRemotesDialogFooter(p, s)
	})
}

func syncRemoteDialogSelection(s *RemotesDialogState, p *ProjectUIState) bool {
	if s.PendingSelect != "" {
		if !p.isLoadingValue() {
			if rem := findRemote(p.Remotes, s.PendingSelect); rem != nil {
				s.AddingNew = false
				s.Selected = rem.Name
				syncRemoteForm(s, rem)
			}
			s.PendingSelect = ""
			return true
		}
		return false
	}
	if s.AddingNew {
		return false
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
				if s.nameSig != nil {
					s.nameSig.Set("origin")
				}
			}
		}
		return true
	}
	if s.PrevSelected != rem.Name || s.PrevURL != rem.URL {
		syncRemoteForm(s, rem)
		return true
	}
	return false
}

func (a *App) renderRemotesDialogHeader(p *ProjectUIState, s *RemotesDialogState, title string) {
	c := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1.5)) }),
	).Children(func() {
		uikit.Icon(icons.Link()).Style(style.Width(17), style.Height(17), style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }))
		uikit.Text(title).Style(style.FontWeight(style.Bold), style.FontSize(15))
		uikit.Badge(func() string {
			_ = s.revSig.Get()
			return fmt.Sprintf("%d", len(p.Remotes))
		}, uikit.BadgeOptions{Tone: uikit.BadgeNeutral}).Key("remotes-count-badge")
		ui.Spacer()
		ui.Show(func() bool {
			_ = s.revSig.Get()
			return !s.AddingNew && len(p.Remotes) > 0
		}, func() {
			uikit.Button("", uikit.ButtonOutline).
				Key("remotes-mode-add").
				Style(style.Dynamic(func() style.Attr {
					t := c.Theme()
					return style.Padding(t.Space(0.75), t.Space(1.5))
				})).
				Label(a.tr.T("remotes.new_btn")).
				Children(func() {
					ui.Row().Style(
						style.Align(style.Center),
						style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
					).Children(func() {
						uikit.Icon(icons.Plus()).Style(style.Width(13), style.Height(13))
						uikit.Text(a.tr.T("remotes.new_btn")).Style(style.FontSize(12), style.SingleLine(true))
					})
				}).
				OnClick(func() {
					s.AddingNew = true
					s.PendingSelect = ""
					s.Name = ""
					s.URL = ""
					s.nameSig.Set("")
					s.urlSig.Set("")
					p.StatusErr = ""
					bumpSignal(&s.revSig)
				})
		})
	})
}

func (a *App) renderRemotesList(p *ProjectUIState, s *RemotesDialogState) {
	c := ui.Current()
	uikit.Text(a.tr.T("remotes.configured")).Style(style.FontWeight(style.Bold), style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	if len(p.Remotes) == 0 {
		ui.Column().Key("remotes-empty-card").Style(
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
			uikit.Text(a.tr.T("remotes.empty")).Style(style.FontSize(12.5), style.TextColor(style.Palette.TextMuted))
		})
		return
	}
	scrollH := float32(len(p.Remotes))*56 + 12
	if scrollH > 180 {
		scrollH = 180
	}
	ui.ScrollView().Key("remotes-list-scroll").Style(
		style.Width(style.Fill),
		style.Height(scrollH),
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
		for _, r := range p.Remotes {
			a.renderRemoteRow(p, s, r)
		}
	})
}

func (a *App) renderRemoteRow(p *ProjectUIState, s *RemotesDialogState, rem jj.Remote) {
	c := ui.Current()
	isSel := !s.AddingNew && rem.Name == s.Selected
	safeURL := jj.RemoteURLSafeForLog(rem.URL)
	displayURL := rem.URL
	if !safeURL {
		displayURL = a.tr.T("remotes.url_redacted")
	}
	mono := func() string { return a.currentTheme().MonoFont.Family }

	ui.Row().Key("remote-row-"+rem.Name).Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.BorderWidth(1),
		style.Dynamic(func() style.Attr {
			t := c.Theme()
			rowBg := style.Transparent
			rowBorder := a.currentTheme().SubtleBorder
			if isSel {
				rowBg = t.Surface
				rowBorder = t.Accent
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
		uikit.Button("", uikit.ButtonGhost).
			Key("remote-sel-"+rem.Name).
			Style(
				style.Grow(1),
				style.MinWidth(0),
				style.Dynamic(func() style.Attr {
					t := c.Theme()
					return style.Padding(t.Space(0.5), t.Space(0.75))
				}),
			).
			Label(rem.Name).
			Children(func() {
				ui.Row().Style(
					style.Width(style.Fill),
					style.Align(style.Center),
					style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1.5)) }),
				).Children(func() {
					iconClr := style.Palette.TextMuted
					if isSel {
						iconClr = style.Palette.Accent
					}
					uikit.Icon(icons.Globe()).Style(style.Width(14), style.Height(14), style.TextColor(iconClr))
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
						uikit.Text(rem.Name).Style(style.FontWeight(style.Bold), style.FontSize(13), style.SingleLine(true), style.Ellipsis("…"))
						uikit.Text(displayURL).Style(
							style.Font(mono),
							style.FontSize(11.5),
							style.TextColor(style.Palette.TextMuted),
							style.SingleLine(true),
							style.Ellipsis("…"),
						)
					})
				})
			}).
			OnClick(func() {
				s.AddingNew = false
				s.Selected = rem.Name
				s.PendingSelect = ""
				syncRemoteForm(s, &rem)
				p.StatusErr = ""
				bumpSignal(&s.revSig)
			})

		iconBtnStyle := style.Of(
			style.Width(26),
			style.Height(26),
			style.Padding(0),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Radius(4),
		)

		uikit.Button("", uikit.ButtonGhost).
			Key("remote-copy-"+rem.Name).
			Style(iconBtnStyle).
			Label(a.tr.T("remotes.copy_url") + " " + rem.Name).
			Tooltip(a.tr.T("remotes.copy_url")).
			Disabled(!safeURL || rem.URL == "").
			Children(func() {
				uikit.Icon(icons.Copy()).Style(style.Width(13), style.Height(13), style.TextColor(style.Palette.TextMuted))
			}).
			OnClick(func() {
				c.WriteClipboard(rem.URL)
				a.pushToast(uikit.ToastSuccess, a.tr.T("toast.copied"))
			})

		uikit.Button("", uikit.ButtonGhost).
			Key("remote-fetch-"+rem.Name).
			Style(iconBtnStyle).
			Label(a.tr.T("remotes.fetch_one") + " " + rem.Name).
			Tooltip(a.tr.T("remotes.fetch_one")).
			Disabled(p.isLoadingValue).
			Children(func() {
				uikit.Icon(icons.CloudDownload()).Style(style.Width(13), style.Height(13), style.TextColor(style.Palette.TextMuted))
			}).
			OnClick(func() {
				a.execFetch(p, rem.Name, false)
			})

		uikit.Button("", uikit.ButtonGhost).
			Key("remote-del-"+rem.Name).
			Style(iconBtnStyle).
			Label(a.tr.T("remotes.remove_btn") + " " + rem.Name).
			Tooltip(a.tr.T("remotes.remove_btn")).
			Disabled(p.isLoadingValue).
			Children(func() {
				uikit.Icon(icons.Trash()).Style(style.Width(13), style.Height(13), style.TextColor(style.Palette.Danger))
			}).
			OnClick(func() {
				remName := rem.Name
				a.openConfirmDialog(ConfirmDialogState{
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
				})
			})
	})
}

func (a *App) remoteEditorState(p *ProjectUIState, s *RemotesDialogState) (selectedRemote *jj.Remote, isAdding bool, name, url string, duplicateName, unsafeURL bool) {
	selectedRemote = findRemote(p.Remotes, s.Selected)
	isAdding = s.AddingNew || selectedRemote == nil
	name = strings.TrimSpace(s.nameSig.Get())
	url = strings.TrimSpace(s.urlSig.Get())
	duplicateName = name != "" && ((isAdding && findRemote(p.Remotes, name) != nil) ||
		(!isAdding && name != selectedRemote.Name && findRemote(p.Remotes, name) != nil))
	unsafeURL = url != "" && !jj.RemoteURLSafeForLog(url)
	return
}

func (a *App) renderRemotesEditorCard(p *ProjectUIState, s *RemotesDialogState) {
	c := ui.Current()
	mono := func() string { return a.currentTheme().MonoFont.Family }

	ui.Column().Key("remotes-editor-card").Style(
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
		uikit.Text(func() string {
			_ = s.revSig.Get()
			sel := findRemote(p.Remotes, s.Selected)
			if s.AddingNew || sel == nil {
				return a.tr.T("remotes.section_add")
			}
			return a.tr.Tf("remotes.section_edit", sel.Name)
		}).Style(style.FontWeight(style.Bold), style.FontSize(13))

		uikit.Text(a.tr.T("remotes.name_label")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		uikit.TextInput(s.nameSig).Key("remotes-name-input").
			Placeholder(a.tr.T("remotes.name_placeholder")).Style(style.Width(style.Fill))

		uikit.Text(a.tr.T("remotes.url_label")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		uikit.TextInput(s.urlSig).Key("remotes-url-input").
			Placeholder(a.tr.T("remotes.url_placeholder")).Style(style.Width(style.Fill))

		ui.Show(func() bool {
			_ = s.revSig.Get()
			sel := findRemote(p.Remotes, s.Selected)
			return !s.AddingNew && sel != nil && !jj.RemoteURLSafeForLog(sel.URL)
		}, func() {
			uikit.Text(a.tr.T("remotes.url_redacted_hint")).Style(style.FontSize(11.5), style.TextColor(style.Palette.Warning))
		})
		ui.Show(func() bool {
			_ = s.revSig.Get()
			_, _, _, _, dup, _ := a.remoteEditorState(p, s)
			return dup
		}, func() {
			uikit.Text(a.tr.T("remotes.err_duplicate")).Style(style.FontSize(12), style.TextColor(style.Palette.Danger))
		})
		ui.Show(func() bool {
			_ = s.revSig.Get()
			_, _, _, _, _, unsafe := a.remoteEditorState(p, s)
			return unsafe
		}, func() {
			uikit.Text(a.tr.T("remotes.err_unsafe_url")).Style(style.FontSize(12), style.TextColor(style.Palette.Danger))
		})

		cmds := func() []string {
			_ = s.revSig.Get()
			sel, isAdding, name, url, dup, unsafe := a.remoteEditorState(p, s)
			return buildRemoteCommandPreviews(sel, isAdding, name, url, dup, unsafe)
		}
		ui.Show(func() bool { return len(cmds()) > 0 }, func() {
			ui.Column().Style(
				style.Width(style.Fill),
				style.BorderWidth(1),
				style.BorderColor(style.Palette.Border),
				style.Dynamic(func() style.Attr {
					t := c.Theme()
					return style.Of(
						style.Padding(t.Space(1.5)),
						style.Gap(t.Space(0.5)),
						style.Background(a.currentTheme().ConsoleBg),
						style.Radius(t.Radius),
					)
				}),
			).Children(func() {
				uikit.Text(a.tr.T("remotes.command_preview")).Style(style.FontWeight(style.Bold), style.FontSize(11.5), style.TextColor(style.Palette.TextMuted))
				ui.For(cmds, func(cmd string) string { return cmd }, func(cmd string) {
					uikit.Text(cmd).Style(style.Font(mono), style.FontSize(12), style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }))
				})
			})
		})

		ui.Show(func() bool { _ = s.revSig.Get(); return p.StatusErr != "" }, func() {
			uikit.Text(func() string { _ = s.revSig.Get(); return p.StatusErr }).Style(style.FontSize(12), style.TextColor(style.Palette.Danger))
		})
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

func (a *App) renderRemotesDialogFooter(p *ProjectUIState, s *RemotesDialogState) {
	c := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.Justify(style.End),
		style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(2)) }),
	).Children(func() {
		uikit.Button(a.tr.T("dialog.close"), uikit.ButtonSecondary).Key("remotes-close-btn").OnClick(func() {
			a.closeRemotesDialog()
		})
		isAddingMode := func() bool {
			_ = s.revSig.Get()
			return s.AddingNew || findRemote(p.Remotes, s.Selected) == nil
		}
		ui.Show(isAddingMode, func() {
			canAdd := func() bool {
				_ = s.revSig.Get()
				_, _, name, url, dup, unsafe := a.remoteEditorState(p, s)
				return !p.isLoadingValue() && name != "" && url != "" && !dup && !unsafe
			}
			uikit.Button(a.tr.T("remotes.add_submit"), uikit.ButtonPrimary).Key("remotes-submit-add").
				Disabled(func() bool { return !canAdd() }).
				OnClick(func() {
					if !canAdd() {
						return
					}
					newName := strings.TrimSpace(s.nameSig.Peek())
					newURL := strings.TrimSpace(s.urlSig.Peek())
					s.PendingSelect = newName
					a.runWriteOp(p, "remotes.added", func(ctx context.Context, cl *jj.Client) error {
						return cl.RemoteAdd(ctx, newName, newURL)
					})
				})
		}, func() {
			canSave := func() bool {
				_ = s.revSig.Get()
				sel, _, name, url, dup, unsafe := a.remoteEditorState(p, s)
				if sel == nil {
					return false
				}
				nameChanged := name != sel.Name
				existingSafe := jj.RemoteURLSafeForLog(sel.URL)
				urlChanged := url != "" && url != sel.URL
				missingRequiredURL := existingSafe && url == ""
				return !p.isLoadingValue() && name != "" && !dup && !unsafe && !missingRequiredURL && (nameChanged || urlChanged)
			}
			uikit.Button(a.tr.T("remotes.save"), uikit.ButtonPrimary).Key("remotes-submit-save").
				Disabled(func() bool { return !canSave() }).
				OnClick(func() {
					if !canSave() {
						return
					}
					sel := findRemote(p.Remotes, s.Selected)
					if sel == nil {
						return
					}
					oldName := sel.Name
					newName := strings.TrimSpace(s.nameSig.Peek())
					newURL := strings.TrimSpace(s.urlSig.Peek())
					doRename := newName != oldName
					doSetURL := newURL != "" && newURL != sel.URL
					s.PendingSelect = newName
					a.runWriteOp(p, "remotes.saved", func(ctx context.Context, cl *jj.Client) error {
						if doRename {
							if err := cl.RemoteRename(ctx, oldName, newName); err != nil {
								return err
							}
						}
						if doSetURL {
							target := oldName
							if doRename {
								target = newName
							}
							return cl.RemoteSetURL(ctx, target, newURL)
						}
						return nil
					})
				})
		})
	})
}
