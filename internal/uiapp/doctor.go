package uiapp

import (
	"context"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"jjgo/internal/jj"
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

func (a *App) renderDoctor(c *ui.Context, p *ProjectUIState) {
	if p == nil {
		return
	}
	s := &p.DoctorUI
	title := a.tr.T("doctor.title")
	label := title
	if s.Identity != nil && !s.Identity.Healthy() {
		label = a.tr.T("doctor.warning")
	}
	if components.Button(c.Key("doctor-open"), label, components.ButtonOutline).Clicked() {
		s.Open = true
		a.checkDoctor(p)
	}
	components.Dialog(c.Key("doctor-dialog"), &s.Open, components.DialogOptions{Label: title}, func(panel ui.Element) {
		panel.Width(590)
		components.Text(c, title).Bold().FontSize(16)
		if s.Err != "" {
			components.Text(c, s.Err).TextColor(c.Theme().Danger)
		}
		if s.Checking {
			components.Text(c, a.tr.T("status.loading"))
		} else if r := s.Identity; r != nil {
			if r.Healthy() {
				components.Text(c, a.tr.Tf("doctor.identity", r.Name, r.Email))
			} else {
				if r.Name == "" {
					components.Text(c, a.tr.T("doctor.missing_name")).TextColor(c.Theme().Danger)
				}
				if r.Email == "" {
					components.Text(c, a.tr.T("doctor.missing_email")).TextColor(c.Theme().Danger)
				}
			}
		}
		if components.Button(c.Key("doctor-recheck"), a.tr.T("doctor.recheck"), components.ButtonSecondary).Disabled(s.Checking).Clicked() {
			a.checkDoctor(p)
		}
		components.Text(c, a.tr.T("doctor.remotes")).Bold()
		// Use the refreshed project snapshot as the source of truth. Never apply
		// a stale selection to a newly opened repository or a deleted remote.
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
		sel := components.Select(c.Key("doctor-selector"), &s.Selected)
		selLabel := s.Selected
		if selLabel == "" {
			selLabel = a.tr.T("doctor.new")
		}
		sel.Trigger.FillWidth().Children(func() { components.Text(c, selLabel) })
		sel.Popup(func(_ ui.Element) {
			sel.Item("").Children(func() { components.Text(c, a.tr.T("doctor.new")) })
			for _, r := range p.Remotes {
				sel.Item(r.Name).Children(func() { components.Text(c, r.Name) })
			}
		})
		components.TextBox(c.Key("doctor-name"), &s.Name, components.TextBoxOptions{}).Placeholder(a.tr.T("doctor.name")).FillWidth()
		components.TextBox(c.Key("doctor-url"), &s.URL, components.TextBoxOptions{}).Placeholder(a.tr.T("doctor.url")).FillWidth()
		name, url := strings.TrimSpace(s.Name), strings.TrimSpace(s.URL)
		selected := s.Selected
		ui.Row(c).FillWidth().Gap(5).Wrap().Children(func() {
			if remote == nil {
				if components.Button(c.Key("doctor-add"), a.tr.T("doctor.add"), components.ButtonPrimary).Disabled(p.Loading || name == "" || url == "").Clicked() {
					a.runWriteOp(p, "doctor.saved", func(ctx context.Context, cl *jj.Client) error { return cl.RemoteAdd(ctx, name, url) })
				}
			} else {
				if components.Button(c.Key("doctor-update"), a.tr.T("doctor.set_url"), components.ButtonPrimary).Disabled(p.Loading || url == "" || url == remote.URL).Clicked() {
					a.runWriteOp(p, "doctor.saved", func(ctx context.Context, cl *jj.Client) error { return cl.RemoteSetURL(ctx, selected, url) })
				}
				if components.Button(c.Key("doctor-rename"), a.tr.T("doctor.rename"), components.ButtonSecondary).Disabled(p.Loading || name == "" || name == selected).Clicked() {
					a.runWriteOp(p, "doctor.saved", func(ctx context.Context, cl *jj.Client) error { return cl.RemoteRename(ctx, selected, name) })
				}
				if components.Button(c.Key("doctor-remove"), a.tr.T("doctor.remove"), components.ButtonOutline).Disabled(p.Loading).Clicked() {
					s.Open = false
					a.confirmDlg = ConfirmDialogState{Open: true, Title: a.tr.T("doctor.remove"), Message: a.tr.T("doctor.remove_warning"), Affected: []string{selected}, CommandPreview: jj.FormatCommandPreview("git", "remote", "remove", "--", selected), OnConfirm: func() {
						if a.projects[p.ID] == p {
							a.runWriteOp(p, "doctor.saved", func(ctx context.Context, cl *jj.Client) error { return cl.RemoteRemove(ctx, selected) })
						}
					}}
				}
			}
			if components.Button(c.Key("doctor-close"), a.tr.T("doctor.close"), components.ButtonSecondary).Clicked() {
				s.Open = false
			}
		})
		if p.StatusErr != "" {
			components.Text(c, p.StatusErr).TextColor(c.Theme().Danger)
		}
	})
}
