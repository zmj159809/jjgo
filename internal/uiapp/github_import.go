package uiapp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"jjgo/internal/config"
	gh "jjgo/internal/github"
)

type githubBackend interface {
	Authenticate(context.Context, string, string, bool) (gh.Auth, error)
	Repos(context.Context, gh.Auth, string, int) ([]gh.Repo, bool, error)
	Clone(context.Context, string, string, gh.Auth, func(string)) (string, error)
}
type githubImportState struct {
	open, busy, next                                bool
	source, parent, query, listedQuery, pat, notice string
	rows                                            []gh.Repo
	page                                            int
	generation                                      uint64
	cancel                                          context.CancelFunc
	backend                                         githubBackend // tests can supply a fully offline implementation
}

func (a *App) cancelGitHubImport() {
	s := &a.importUI
	if s.cancel != nil {
		s.cancel()
	}
	*s = githubImportState{generation: s.generation + 1, backend: s.backend}
}
func (a *App) importJob() (context.Context, uint64) {
	s := &a.importUI
	s.generation++
	timeout := time.Duration(a.cfg.RemoteTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	s.cancel = cancel
	s.busy = true
	s.notice = a.tr.T("gh.working")
	return ctx, s.generation
}
func (a *App) finishImport(gen uint64, err error) bool {
	s := &a.importUI
	if s.generation != gen || !s.open {
		return false
	}
	s.cancel()
	s.cancel = nil
	s.busy = false
	s.notice = ""
	if err != nil {
		s.notice = err.Error()
	}
	return true
}
func (a *App) startGitHub(list bool, page int) {
	s := &a.importUI
	if !s.open || s.busy {
		return
	}
	input, parent, query, pat, sealed := s.source, s.parent, s.query, s.pat, a.cfg.EncryptedGitHubPAT
	var source gh.Source
	if !list {
		var err error
		source, err = gh.Parse(input)
		if err != nil {
			s.notice = err.Error()
			return
		}
		if strings.TrimSpace(parent) == "" {
			s.notice = a.tr.T("gh.parent")
			return
		}
	}
	backend := s.backend
	if backend == nil {
		backend = gh.Service{JJ: a.cfg.JJBinary}
	}
	ctx, gen := a.importJob()
	a.goBG(func() {
		var auth gh.Auth
		var err error
		if !source.SSH {
			auth, err = backend.Authenticate(ctx, pat, sealed, !list)
		}
		var rows []gh.Repo
		var next bool
		var dest string
		if err == nil {
			if list {
				rows, next, err = backend.Repos(ctx, auth, query, page)
			} else {
				dest, err = backend.Clone(ctx, input, parent, auth, func(msg string) {
					a.postUI(func() {
						if a.importUI.generation == gen && a.importUI.busy {
							a.importUI.notice = msg
						}
					})
				})
			}
		}
		a.postUI(func() {
			if !a.finishImport(gen, err) || err != nil {
				return
			}
			if list {
				s.rows, s.next, s.page, s.listedQuery = rows, next, page, query
				if len(rows) == 0 {
					s.notice = a.tr.T("gh.empty")
				}
				return
			}
			a.cancelGitHubImport()
			a.OpenDirectory(dest)
		})
	})
}
func (a *App) pickImportDirectory() {
	s := &a.importUI
	if s.busy {
		return
	}
	_, gen := a.importJob()
	a.goBG(func() {
		dir, e := a.openDirDialog()
		a.postUI(func() {
			if a.finishImport(gen, e) && e == nil && dir != "" {
				s.parent = dir
			}
		})
	})
}
func (a *App) saveGitHubPAT(forget bool) {
	s := &a.importUI
	if s.busy {
		return
	}
	pat := s.pat
	_, gen := a.importJob()
	a.goBG(func() {
		var cipher string
		var err error
		if !forget {
			cipher, err = gh.Seal(pat)
		}
		a.postUI(func() {
			if !a.finishImport(gen, err) || err != nil {
				return
			}
			cfg := a.cfg
			cfg.EncryptedGitHubPAT = cipher
			if a.cfgPath == "" {
				err = errors.New("no configuration location")
			} else {
				err = config.Save(a.cfgPath, cfg)
			}
			if err != nil {
				s.notice = err.Error()
				return
			}
			a.cfg.EncryptedGitHubPAT = cipher
			s.pat = ""
			s.notice = a.tr.T("gh.updated")
		})
	})
}

// renderGitHubImport is shared by the welcome and project toolbar. No credential lookup or network traffic occurs until Browse/Search or Clone is requested.
func (a *App) renderGitHubImport(c *ui.Context) {
	s := &a.importUI
	t := a.tr.T
	components.Button(c.Key("github-import-launch"), t("gh.launch"), components.ButtonSecondary).OnClick(func() { s.open = true })
	components.Dialog(c.Key("github-import-dialog"), &s.open, components.DialogOptions{Label: t("gh.launch"), DisableEscapeClose: true, DisableBackdropClose: true}, func(_ ui.Element) {
		components.Text(c, t("gh.launch")).Bold()
		button := func(key, label string, disabled bool, action func()) {
			components.Button(c.Key("gh-"+key), label, components.ButtonSecondary).Disabled(disabled).OnClick(action)
		}
		ui.TextInput(c.Key("gh-source"), &s.source).Label(t("gh.source")).Placeholder(t("gh.source")).FillWidth().ReadOnly(s.busy)
		ui.Row(c).FillWidth().Gap(6).Children(func() {
			ui.TextInput(c.Key("gh-parent"), &s.parent).Label(t("gh.parent")).Placeholder(t("gh.parent")).Grow(1).ReadOnly(s.busy)
			button("choose", t("gh.choose"), s.busy, a.pickImportDirectory)
		})
		ui.TextInput(c.Key("gh-pat"), &s.pat).Label(t("gh.pat")).Placeholder(t("gh.pat")).Password().FillWidth().ReadOnly(s.busy)
		if gh.CanRemember {
			ui.Row(c).Gap(6).Children(func() {
				button("save", t("gh.save"), s.busy || s.pat == "", func() { a.saveGitHubPAT(false) })
				button("forget", t("gh.forget"), s.busy || a.cfg.EncryptedGitHubPAT == "", func() { a.saveGitHubPAT(true) })
			})
		}
		ui.Row(c).FillWidth().Gap(6).Children(func() {
			ui.TextInput(c.Key("gh-search"), &s.query).Label(t("gh.search")).Placeholder(t("gh.search")).Grow(1).ReadOnly(s.busy)
			button("browse", t("gh.browse"), s.busy, func() { a.startGitHub(true, 1) })
		})
		if s.page > 0 {
			ui.Scroll(c.Key("gh-results")).FillWidth().Height(100).Children(func() {
				for _, repo := range s.rows {
					name := repo.FullName
					label := name
					if repo.Private {
						label += " · " + t("gh.private")
					}
					button("repo-"+name, label, s.busy, func() { s.source = name })
				}
			})
			ui.Row(c).Gap(5).Children(func() {
				button("previous", "‹", s.busy || s.page < 2 || s.query != s.listedQuery, func() { a.startGitHub(true, s.page-1) })
				components.Text(c, fmt.Sprint(s.page))
				button("next", "›", s.busy || !s.next || s.query != s.listedQuery, func() { a.startGitHub(true, s.page+1) })
			})
		}
		if s.notice != "" {
			components.Text(c, s.notice)
		}
		ui.Row(c).FillWidth().Justify(ui.End).Gap(6).Children(func() {
			button("cancel", t("dialog.cancel"), false, a.cancelGitHubImport)
			components.Button(c.Key("gh-clone"), t("gh.clone"), components.ButtonPrimary).Disabled(s.busy || s.source == "" || s.parent == "").OnClick(func() { a.startGitHub(false, 0) })
		})
	})
}
