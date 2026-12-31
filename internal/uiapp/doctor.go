package uiapp

import (
	"context"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/uikit"
)

type doctorUIState struct {
	Open, Checking           bool
	Identity                 *jj.IdentityReport
	Err, Selected, Name, URL string
	previous                 string
	openSig                  *ui.Signal[bool]
	selectedSig              *ui.Signal[string]
	nameSig                  *ui.Signal[string]
	urlSig                   *ui.Signal[string]
	revSig                   *ui.Signal[uint64]
}

func (s *doctorUIState) ensureSignals() {
	ensureSignal(&s.openSig, s.Open)
	ensureSignal(&s.selectedSig, s.Selected)
	ensureSignal(&s.nameSig, s.Name)
	ensureSignal(&s.urlSig, s.URL)
	ensureSignal(&s.revSig, 0)
}

func (a *App) openDoctorDialog(p *ProjectUIState) {
	if p == nil {
		return
	}
	s := &p.DoctorUI
	s.ensureSignals()
	s.Open = true
	s.revSig.Set(s.revSig.Peek() + 1)
	s.openSig.Set(true)
	a.checkDoctor(p)
}

func (a *App) checkDoctor(p *ProjectUIState) {
	if p == nil || p.Project == nil || p.DoctorUI.Checking {
		return
	}
	s := &p.DoctorUI
	s.ensureSignals()
	client := p.Project.Client
	s.Checking = true
	s.Err = ""
	s.revSig.Set(s.revSig.Peek() + 1)
	a.goBG(func() {
		r, err := client.Doctor(context.Background())
		a.postUI(func() {
			if a.projects[p.ID] != p {
				return
			}
			s := &p.DoctorUI
			s.ensureSignals()
			s.Checking = false
			if err != nil {
				s.Identity = nil
				s.Err = err.Error()
			} else {
				s.Identity = &r
			}
			s.revSig.Set(s.revSig.Peek() + 1)
		})
	})
}

func (a *App) renderDoctor(p *ProjectUIState) {
	c := ui.Current()
	if p == nil {
		return
	}
	s := &p.DoctorUI
	s.ensureSignals()
	ui.Watch(s.openSig.Get, func(open, _ bool) { s.Open = open })
	ui.Watch(s.selectedSig.Get, func(v, _ string) { s.Selected = v })
	ui.Watch(s.nameSig.Get, func(v, _ string) { s.Name = v })
	ui.Watch(s.urlSig.Get, func(v, _ string) { s.URL = v })

	title := a.tr.T("doctor.title")
	// 1. 渲染工具栏诊断胶囊按钮。
	ui.Dynamic(func() { a.renderDoctorTrigger(p, s, title) })

	// 2. 渲染诊断对话框（身份检查与远端快速管理）。
	uikit.Dialog(s.openSig, uikit.DialogOptions{Label: title}, func(panel ui.Element) {
		panel.Key("doctor-dialog").Style(
			style.Width(600),
			style.Dynamic(func() style.Attr {
				t := c.Theme()
				return style.Of(style.Padding(t.Space(3)), style.Gap(t.Space(2)))
			}),
		)
		ui.Row().Style(
			style.Width(style.Fill),
			style.Align(style.Center),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(2)) }),
		).Children(func() {
			uikit.Icon(icons.ShieldCheck()).Style(style.Width(17), style.Height(17), style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }))
			uikit.Text(title).Style(style.FontWeight(style.Bold), style.FontSize(15))
		})
		a.renderDoctorIdentitySection(p, s)
		a.renderDoctorRemotesSection(p, s)
		ui.Show(func() bool { _ = s.revSig.Get(); return p.StatusErr != "" }, func() {
			uikit.Text(func() string { _ = s.revSig.Get(); return p.StatusErr }).Style(style.TextColor(style.Palette.Danger))
		})
	})
}

func (a *App) renderDoctorTrigger(p *ProjectUIState, s *doctorUIState, title string) {
	c := ui.Current()
	unhealthy := func() bool {
		_ = s.revSig.Get()
		return s.Identity != nil && !s.Identity.Healthy()
	}
	label := func() string {
		if unhealthy() {
			return a.tr.T("doctor.warning")
		}
		return title
	}
	ui.DynamicOn(a.capsuleStyle, func(k capsuleKey) {
		btn := uikit.Button("", uikit.ButtonGhost).
			Key("doctor-open").
			Style(
				style.Height(34),
				style.Dynamic(func() style.Attr { return style.Padding(0, c.Theme().Space(2)) }),
			).
			Label(label).Tooltip(title)
		a.styleCapsule(k, btn, barRadius, style.Palette.Surface, true).Children(func() {
			ui.DynamicOn(unhealthy, func(bad bool) {
				ui.Row().Style(
					style.Align(style.Center),
					style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
				).Children(func() {
					if bad {
						uikit.Icon(icons.ShieldAlert()).Style(style.Width(13), style.Height(13), style.TextColor(style.Palette.Warning))
						uikit.Text(a.tr.T("doctor.warning")).Style(style.FontSize(12), style.TextColor(style.Palette.Warning), style.FontWeight(style.Bold), style.SingleLine(true))
					} else {
						uikit.Icon(icons.ShieldCheck()).Style(style.Width(13), style.Height(13), style.TextColor(style.Palette.Success))
						uikit.Text(title).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
					}
				})
			})
		})
		btn.OnClick(func() {
			a.openDoctorDialog(p)
		})
	})
}

func (a *App) renderDoctorIdentitySection(p *ProjectUIState, s *doctorUIState) {
	ui.DynamicOn(s.revSig.Get, func(_ uint64) {
		if s.Err != "" {
			uikit.Text(s.Err).Style(style.TextColor(style.Palette.Danger))
		}
		if s.Checking {
			uikit.Text(a.tr.T("status.loading"))
		} else if r := s.Identity; r != nil {
			if r.Healthy() {
				uikit.Text(a.tr.Tf("doctor.identity", r.Name, r.Email))
			} else {
				if r.Name == "" {
					uikit.Text(a.tr.T("doctor.missing_name")).Style(style.TextColor(style.Palette.Danger))
				}
				if r.Email == "" {
					uikit.Text(a.tr.T("doctor.missing_email")).Style(style.TextColor(style.Palette.Danger))
				}
			}
		}
	})
	uikit.Button(a.tr.T("doctor.recheck"), uikit.ButtonSecondary).
		Key("doctor-recheck").
		Disabled(func() bool { _ = s.revSig.Get(); return s.Checking }).
		OnClick(func() { a.checkDoctor(p) })
}

func (a *App) renderDoctorRemotesSection(p *ProjectUIState, s *doctorUIState) {
	uikit.Text(a.tr.T("doctor.remotes")).Style(style.FontWeight(style.Bold))

	findSel := func(sel string) *jj.Remote {
		for i := range p.Remotes {
			if p.Remotes[i].Name == sel {
				return &p.Remotes[i]
			}
		}
		return nil
	}
	syncSelection := func(sel string) {
		remote := findSel(sel)
		if remote == nil {
			sel = ""
			if s.selectedSig.Peek() != "" {
				s.selectedSig.Set("")
			}
			s.Selected = ""
		}
		if s.previous != sel {
			name, url := "", ""
			if remote != nil {
				name = remote.Name
				if jj.RemoteURLSafeForLog(remote.URL) {
					url = remote.URL
				}
			}
			s.Name, s.URL = name, url
			s.nameSig.Set(name)
			s.urlSig.Set(url)
			s.previous = sel
		}
	}
	// 以刷新后的项目快照作为单一事实来源，通过 Watch 在切换选中项或刷新时同步表单。
	ui.Watch(func() string {
		_ = s.revSig.Get()
		return s.selectedSig.Get()
	}, func(sel, _ string) {
		syncSelection(sel)
	})
	if s.previous != s.selectedSig.Peek() || findSel(s.selectedSig.Peek()) == nil {
		// 打开对话框初始化时同步一次（不在渲染绑定内执行）
		syncSelection(s.selectedSig.Peek())
	}

	selTrigger, sel := uikit.Select(s.selectedSig)
	selTrigger.Key("doctor-selector").Style(style.Width(style.Fill)).Children(func() {
		uikit.Text(func() string {
			if v := s.selectedSig.Get(); v != "" {
				return v
			}
			return a.tr.T("doctor.new")
		})
	})
	sel.Popup(func(_ ui.Element) {
		sel.Item("").Children(func() { uikit.Text(a.tr.T("doctor.new")) })
		for _, r := range p.Remotes {
			sel.Item(r.Name).Children(func() { uikit.Text(r.Name) })
		}
	})
	uikit.TextInput(s.nameSig).Key("doctor-name").Placeholder(a.tr.T("doctor.name")).Style(style.Width(style.Fill))
	uikit.TextInput(s.urlSig).Key("doctor-url").Placeholder(a.tr.T("doctor.url")).Style(style.Width(style.Fill))

	ui.Row().Style(style.Width(style.Fill), style.Gap(5), style.Wrap(true)).Children(func() {
		isNew := func() bool { return findSel(s.selectedSig.Get()) == nil }
		ui.Show(isNew, func() {
			uikit.Button(a.tr.T("doctor.add"), uikit.ButtonPrimary).Key("doctor-add").
				Disabled(func() bool {
					return p.isLoadingValue() || strings.TrimSpace(s.nameSig.Get()) == "" || strings.TrimSpace(s.urlSig.Get()) == ""
				}).
				OnClick(func() {
					name, url := strings.TrimSpace(s.nameSig.Peek()), strings.TrimSpace(s.urlSig.Peek())
					a.runWriteOp(p, "doctor.saved", func(ctx context.Context, cl *jj.Client) error { return cl.RemoteAdd(ctx, name, url) })
				})
		}, func() {
			uikit.Button(a.tr.T("doctor.set_url"), uikit.ButtonPrimary).Key("doctor-update").
				Disabled(func() bool {
					rem := findSel(s.selectedSig.Get())
					url := strings.TrimSpace(s.urlSig.Get())
					return p.isLoadingValue() || rem == nil || url == "" || url == rem.URL
				}).
				OnClick(func() {
					selected, url := s.selectedSig.Peek(), strings.TrimSpace(s.urlSig.Peek())
					a.runWriteOp(p, "doctor.saved", func(ctx context.Context, cl *jj.Client) error { return cl.RemoteSetURL(ctx, selected, url) })
				})
			uikit.Button(a.tr.T("doctor.rename"), uikit.ButtonSecondary).Key("doctor-rename").
				Disabled(func() bool {
					selected := s.selectedSig.Get()
					name := strings.TrimSpace(s.nameSig.Get())
					return p.isLoadingValue() || name == "" || name == selected
				}).
				OnClick(func() {
					selected, name := s.selectedSig.Peek(), strings.TrimSpace(s.nameSig.Peek())
					a.runWriteOp(p, "doctor.saved", func(ctx context.Context, cl *jj.Client) error { return cl.RemoteRename(ctx, selected, name) })
				})
			uikit.Button(a.tr.T("doctor.remove"), uikit.ButtonOutline).Key("doctor-remove").
				Disabled(p.isLoadingValue).
				OnClick(func() {
					selected := s.selectedSig.Peek()
					s.Open = false
					s.openSig.Set(false)
					a.openConfirmDialog(ConfirmDialogState{
						Open:           true,
						Title:          a.tr.T("doctor.remove"),
						Message:        a.tr.T("doctor.remove_warning"),
						Affected:       []string{selected},
						CommandPreview: jj.FormatCommandPreview("git", "remote", "remove", "--", selected),
						OnConfirm: func() {
							if a.projects[p.ID] == p {
								a.runWriteOp(p, "doctor.saved", func(ctx context.Context, cl *jj.Client) error { return cl.RemoteRemove(ctx, selected) })
							}
						},
					})
				})
		})
		uikit.Button(a.tr.T("doctor.close"), uikit.ButtonSecondary).Key("doctor-close").OnClick(func() {
			s.Open = false
			s.openSig.Set(false)
		})
	})
}
