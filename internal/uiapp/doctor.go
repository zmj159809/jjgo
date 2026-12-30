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
}

func (a *App) checkDoctor(p *ProjectUIState) {
	if p == nil || p.Project == nil || p.DoctorUI.Checking {
		return
	}
	client := p.Project.Client
	p.DoctorUI.Checking = true
	p.DoctorUI.Err = ""
	a.goBG(func() {
		r, err := client.Doctor(context.Background())
		a.postUI(func() {
			if a.projects[p.ID] != p {
				return
			}
			s := &p.DoctorUI
			s.Checking = false
			if err != nil {
				s.Identity = nil
				s.Err = err.Error()
				return
			}
			s.Identity = &r
		})
	})
}

func (a *App) renderDoctor(p *ProjectUIState) {
	c := ui.Current()
	if p == nil {
		return
	}
	t := c.Theme()
	s := &p.DoctorUI
	title := a.tr.T("doctor.title")
	// 1. 渲染工具栏诊断胶囊按钮。
	a.renderDoctorTrigger(p, s, title)

	// 2. 渲染诊断对话框（身份检查与远端快速管理）。
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	uikit.Dialog(c.Key("doctor-dialog"), &s.Open, uikit.DialogOptions{Label: title}, func(panel ui.Element) {
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Width(600).Padding(t.Space(3)).Gap(t.Space(2))
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2)), style.Align(style.Center)).Children(func() {
			uikit.Icon(icons.ShieldCheck()).Size(17, 17).TextColor(a.theme.SelectedAccent)
			uikit.Text(title).Bold().FontSize(15)
		})
		a.renderDoctorIdentitySection(p, s)
		a.renderDoctorRemotesSection(p, s)
		if p.StatusErr != "" {
			uikit.Text(p.StatusErr).TextColor(style.Palette.Danger)
		}
	})
}

func (a *App) renderDoctorTrigger(p *ProjectUIState, s *doctorUIState, title string) {
	c := ui.Current()
	t := c.Theme()
	label := title
	unhealthy := s.Identity != nil && !s.Identity.Healthy()
	if unhealthy {
		label = a.tr.T("doctor.warning")
	}
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	btn := uikit.Button(c.Key("doctor-open"), "", uikit.ButtonGhost).
		Height(34).Padding(0, t.Space(2)).
		Label(label).Tooltip(title)
	a.styleCapsule(btn, barRadius, style.Palette.Surface, true).Children(func() {
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Gap(t.Space(1)), style.Align(style.Center)).Children(func() {
			if unhealthy {
				uikit.Icon(icons.ShieldAlert()).Size(13, 13).TextColor(style.Palette.Warning)
				uikit.Text(label).FontSize(12).TextColor(style.Palette.Warning).Bold().SingleLine()
			} else {
				uikit.Icon(icons.ShieldCheck()).Size(13, 13).TextColor(style.Palette.Success)
				uikit.Text(label).FontSize(12).TextColor(style.Palette.TextMuted).SingleLine()
			}
		})
	})
	if btn.Clicked() {
		s.Open = true
		a.checkDoctor(p)
	}
}

func (a *App) renderDoctorIdentitySection(p *ProjectUIState, s *doctorUIState) {
	c := ui.Current()
	if s.Err != "" {
		uikit.Text(s.Err).TextColor(style.Palette.Danger)
	}
	if s.Checking {
		uikit.Text(a.tr.T("status.loading"))
	} else if r := s.Identity; r != nil {
		if r.Healthy() {
			uikit.Text(a.tr.Tf("doctor.identity", r.Name, r.Email))
		} else {
			if r.Name == "" {
				uikit.Text(a.tr.T("doctor.missing_name")).TextColor(style.Palette.Danger)
			}
			if r.Email == "" {
				uikit.Text(a.tr.T("doctor.missing_email")).TextColor(style.Palette.Danger)
			}
		}
	}
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	if uikit.Button(c.Key("doctor-recheck"), a.tr.T("doctor.recheck"), uikit.ButtonSecondary).Disabled(s.Checking).Clicked() {
		a.checkDoctor(p)
	}
}

func (a *App) renderDoctorRemotesSection(p *ProjectUIState, s *doctorUIState) {
	c := ui.Current()
	uikit.Text(a.tr.T("doctor.remotes")).Bold()
	// 以刷新后的项目快照作为单一事实来源。切勿将过期的选择
	// 应用到新打开的仓库或已删除的远端。
	var remote *jj.Remote
	for i := range p.Remotes {
		if p.Remotes[i].Name == s.Selected {
			remote = &p.Remotes[i]
			break
		}
	}
	if remote == nil {
		s.Selected = ""
	}
	if s.previous != s.Selected {
		s.Name = ""
		s.URL = ""
		if remote != nil {
			s.Name = remote.Name
			if jj.RemoteURLSafeForLog(remote.URL) {
				s.URL = remote.URL
			}
		}
		s.previous = s.Selected
	}
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	selTrigger, sel := uikit.Select(c.Key("doctor-selector"), &s.Selected)
	selLabel := s.Selected
	if selLabel == "" {
		selLabel = a.tr.T("doctor.new")
	}
	selTrigger.FillWidth().Children(func() { uikit.Text(selLabel) })
	sel.Popup(func(_ ui.Element) {
		sel.Item("").Children(func() { uikit.Text(a.tr.T("doctor.new")) })
		for _, r := range p.Remotes {
			sel.Item(r.Name).Children(func() { uikit.Text(r.Name) })
		}
	})
	uikit.TextBox(c.Key("doctor-name"), &s.Name, uikit.TextBoxOptions{}).Placeholder(a.tr.T("doctor.name")).FillWidth()
	uikit.TextBox(c.Key("doctor-url"), &s.URL, uikit.TextBoxOptions{}).Placeholder(a.tr.T("doctor.url")).FillWidth()
	name, url := strings.TrimSpace(s.Name), strings.TrimSpace(s.URL)
	selected := s.Selected
	ui.Row().Style(style.Width(style.Fill), style.Gap(5), style.Wrap(true)).Children(func() {
		if remote == nil {
			if uikit.Button(c.Key("doctor-add"), a.tr.T("doctor.add"), uikit.ButtonPrimary).Disabled(p.Loading || name == "" || url == "").Clicked() {
				a.runWriteOp(p, "doctor.saved", func(ctx context.Context, cl *jj.Client) error { return cl.RemoteAdd(ctx, name, url) })
			}
		} else {
			if uikit.Button(c.Key("doctor-update"), a.tr.T("doctor.set_url"), uikit.ButtonPrimary).Disabled(p.Loading || url == "" || url == remote.URL).Clicked() {
				a.runWriteOp(p, "doctor.saved", func(ctx context.Context, cl *jj.Client) error { return cl.RemoteSetURL(ctx, selected, url) })
			}
			if uikit.Button(c.Key("doctor-rename"), a.tr.T("doctor.rename"), uikit.ButtonSecondary).Disabled(p.Loading || name == "" || name == selected).Clicked() {
				a.runWriteOp(p, "doctor.saved", func(ctx context.Context, cl *jj.Client) error { return cl.RemoteRename(ctx, selected, name) })
			}
			if uikit.Button(c.Key("doctor-remove"), a.tr.T("doctor.remove"), uikit.ButtonOutline).Disabled(p.Loading).Clicked() {
				s.Open = false
				a.confirmDlg = ConfirmDialogState{Open: true, Title: a.tr.T("doctor.remove"), Message: a.tr.T("doctor.remove_warning"), Affected: []string{selected}, CommandPreview: jj.FormatCommandPreview("git", "remote", "remove", "--", selected), OnConfirm: func() {
					if a.projects[p.ID] == p {
						a.runWriteOp(p, "doctor.saved", func(ctx context.Context, cl *jj.Client) error { return cl.RemoteRemove(ctx, selected) })
					}
				}}
			}
		}
		if uikit.Button(c.Key("doctor-close"), a.tr.T("doctor.close"), uikit.ButtonSecondary).Clicked() {
			s.Open = false
		}
	})
}
