package uiapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/config"
	gh "jjgo/internal/github"
	"jjgo/internal/secret"
	"jjgo/internal/uikit"
)

type githubBackend interface {
	Authenticate(context.Context, string, gh.SavedPAT, bool) (gh.Auth, error)
	Repos(context.Context, gh.Auth, string, int) ([]gh.Repo, bool, error)
	Clone(context.Context, string, string, gh.Auth, func(string)) (string, error)
}
type githubImportState struct {
	open, busy, next, canRemember                   bool
	source, parent, query, listedQuery, pat, notice string
	rows                                            []gh.Repo
	page                                            int
	generation                                      uint64
	cancel                                          context.CancelFunc
	backend                                         githubBackend // 测试可注入完全离线的实现
	openSig                                         *ui.Signal[bool]
	sourceSig                                       *ui.Signal[string]
	parentSig                                       *ui.Signal[string]
	querySig                                        *ui.Signal[string]
	patSig                                          *ui.Signal[string]
	revSig                                          *ui.Signal[uint64]
}

func (a *App) ensureGitHubImportSignals() {
	s := &a.importUI
	ensureSignal(&s.openSig, s.open)
	ensureSignal(&s.sourceSig, s.source)
	ensureSignal(&s.parentSig, s.parent)
	ensureSignal(&s.querySig, s.query)
	ensureSignal(&s.patSig, s.pat)
	ensureSignal(&s.revSig, 0)
}

func savedGitHubPAT(cfg config.Config, policy secret.InteractionPolicy) gh.SavedPAT {
	var ref *secret.Ref
	if cfg.GitHubPATRef != nil {
		ref = &secret.Ref{
			Version: cfg.GitHubPATRef.Version,
			Backend: secret.Backend(cfg.GitHubPATRef.Backend),
			ID:      cfg.GitHubPATRef.ID,
		}
	}
	return gh.SavedPAT{
		Ciphertext: cfg.EncryptedGitHubPAT,
		Ref:        ref,
		Policy:     policy,
	}
}

func (a *App) invalidateGitHubAuth() {
	s := &a.pullDlg
	s.auth = gh.Auth{}
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
		s.busy = false
	}
	s.generation++
	if s.cancelChecks != nil {
		s.cancelChecks()
		s.cancelChecks = nil
	}
	s.checkGeneration++
	s.checks = ""
	bumpSignal(&s.revSig)
}

func (a *App) openGitHubImportDialog() {
	a.ensureGitHubImportSignals()
	s := &a.importUI
	s.open = true
	s.canRemember = gh.CanRemember
	gen := s.generation
	s.revSig.Set(s.revSig.Peek() + 1)
	s.openSig.Set(true)
	store := a.configStore()
	a.goBG(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		avail := store.Available(ctx, secret.InteractionNone)
		can := avail.Status != secret.StatusUnavailable
		a.postUI(func() {
			if a.importUI.open && a.importUI.generation == gen && a.importUI.canRemember != can {
				a.importUI.canRemember = can
				bumpSignal(&a.importUI.revSig)
			}
		})
	})
}

func (a *App) cancelGitHubImport() {
	a.ensureGitHubImportSignals()
	s := &a.importUI
	if s.cancel != nil {
		s.cancel()
	}
	openSig, sourceSig, parentSig, querySig, patSig, revSig := s.openSig, s.sourceSig, s.parentSig, s.querySig, s.patSig, s.revSig
	*s = githubImportState{
		generation: s.generation + 1,
		backend:    s.backend,
		openSig:    openSig,
		sourceSig:  sourceSig,
		parentSig:  parentSig,
		querySig:   querySig,
		patSig:     patSig,
		revSig:     revSig,
	}
	sourceSig.Set("")
	parentSig.Set("")
	querySig.Set("")
	patSig.Set("")
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(false)
}
func (a *App) importJob() (context.Context, uint64) {
	a.ensureGitHubImportSignals()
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
	s.revSig.Set(s.revSig.Peek() + 1)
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
	bumpSignal(&s.revSig)
	return true
}
func (a *App) startGitHub(list bool, page int) {
	a.ensureGitHubImportSignals()
	s := &a.importUI
	if !s.open || s.busy {
		return
	}
	input, parent, query, pat := s.sourceSig.Peek(), s.parentSig.Peek(), s.querySig.Peek(), s.patSig.Peek()
	saved := savedGitHubPAT(a.cfg, secret.InteractionAllow)
	s.source, s.parent, s.query, s.pat = input, parent, query, pat
	var source gh.Source
	if !list {
		var err error
		source, err = gh.Parse(input)
		if err != nil {
			s.notice = err.Error()
			bumpSignal(&s.revSig)
			return
		}
		if strings.TrimSpace(parent) == "" {
			s.notice = a.tr.T("gh.parent")
			bumpSignal(&s.revSig)
			return
		}
	}
	backend := s.backend
	if backend == nil {
		backend = gh.Service{JJ: a.cfg.JJBinary, Store: a.configStore()}
	}
	ctx, gen := a.importJob()
	a.goBG(func() {
		var auth gh.Auth
		var err error
		if !source.SSH {
			auth, err = backend.Authenticate(ctx, pat, saved, !list)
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
							bumpSignal(&a.importUI.revSig)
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
				bumpSignal(&s.revSig)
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
				s.parentSig.Set(dir)
			}
		})
	})
}
func (a *App) saveGitHubPAT(forget bool) {
	a.ensureGitHubImportSignals()
	s := &a.importUI
	if s.busy {
		return
	}
	pat := s.patSig.Peek()
	s.pat = pat
	expectedCipher := a.cfg.EncryptedGitHubPAT
	expectedRef := a.cfg.GitHubPATRef.Clone()
	ctx, gen := a.importJob()
	a.goBG(func() {
		var (
			err            error
			newCfg         config.Config
			newRev         uint64
			cleanupPending bool
			cleanupErr     error
		)
		if forget {
			res := a.clearSecret(ctx, clearSecretRequest{
				Purpose:        secret.PurposeGitHubPAT,
				Target:         secret.GitHubTarget,
				ExpectedCipher: expectedCipher,
				ExpectedRef:    expectedRef,
				Policy:         secret.InteractionAllow,
			})
			if res.Status != config.PublishPublished {
				err = res.Err
			} else {
				newCfg = res.Config
				newRev = res.Revision
				cleanupPending = res.CleanupPending
				cleanupErr = res.Err
			}
		} else {
			secretBytes := []byte(pat)
			res := a.saveSecret(ctx, saveSecretRequest{
				Purpose:        secret.PurposeGitHubPAT,
				Target:         secret.GitHubTarget,
				Secret:         secretBytes,
				ExpectedCipher: expectedCipher,
				ExpectedRef:    expectedRef,
			})
			clear(secretBytes)
			if res.Status != config.PublishPublished {
				err = res.Err
			} else {
				newCfg = res.Config
				newRev = res.Revision
				cleanupPending = res.CleanupPending
				cleanupErr = res.Err
			}
		}
		a.postUI(func() {
			if !a.finishImport(gen, err) || err != nil {
				return
			}
			a.cfg.EncryptedGitHubPAT = newCfg.EncryptedGitHubPAT
			a.cfg.GitHubPATRef = newCfg.GitHubPATRef.Clone()
			a.cfg.Revision = newRev
			a.invalidateGitHubAuth()
			a.settingsDlg.GHLogin = ""
			a.settingsDlg.GHErr = ""
			a.settingsDlg.GHChecking = false
			a.settingsDlg.LoadGen++
			bumpSignal(&a.settingsDlg.revSig)
			s.pat = ""
			s.patSig.Set("")
			if cleanupPending && cleanupErr != nil {
				s.notice = cleanupErr.Error()
			} else {
				s.notice = a.tr.T("gh.updated")
			}
			bumpSignal(&s.revSig)
		})
	})
}

// renderGitHubImportDialog 在用户请求 Browse 或 Clone 前不会访问凭据或网络。
func (a *App) renderGitHubImportDialog() {
	a.ensureGitHubImportSignals()
	s := &a.importUI
	t := a.tr.T
	ui.Watch(s.openSig.Get, func(open, _ bool) { s.open = open })
	ui.Watch(s.sourceSig.Get, func(v, _ string) { s.source = v })
	ui.Watch(s.parentSig.Get, func(v, _ string) { s.parent = v })
	ui.Watch(s.querySig.Get, func(v, _ string) { s.query = v })
	ui.Watch(s.patSig.Get, func(v, _ string) { s.pat = v })

	uikit.Dialog(s.openSig, uikit.DialogOptions{Label: t("gh.launch"), DisableEscapeClose: true, DisableBackdropClose: true}, func(panel ui.Element) {
		panel.Key("github-import-dialog")
		busy := func() bool { _ = s.revSig.Get(); return s.busy }
		uikit.Text(t("gh.launch")).Style(style.FontWeight(style.Bold))
		button := func(key, label string, disabled func() bool, action func()) {
			uikit.Button(label, uikit.ButtonSecondary).Key("gh-" + key).Disabled(disabled).OnClick(action)
		}
		ui.TextInput(s.sourceSig).Placeholder(t("gh.source")).ReadOnly(busy).Key("gh-source").Label(t("gh.source")).Style(style.Width(style.Fill))
		ui.Row().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
			ui.TextInput(s.parentSig).Placeholder(t("gh.parent")).ReadOnly(busy).Key("gh-parent").Label(t("gh.parent")).Style(style.Grow(1))
			button("choose", t("gh.choose"), busy, a.pickImportDirectory)
		})
		ui.TextInput(s.patSig).Placeholder(t("gh.pat")).Password(true).ReadOnly(busy).Key("gh-pat").Label(t("gh.pat")).Style(style.Width(style.Fill))
		ui.Show(func() bool { _ = s.revSig.Get(); return s.canRemember }, func() {
			ui.Row().Style(style.Gap(6)).Children(func() {
				button("save", t("gh.save"), func() bool { return busy() || s.patSig.Get() == "" }, func() { a.saveGitHubPAT(false) })
				button("forget", t("gh.forget"), func() bool {
					return busy() || (a.cfg.EncryptedGitHubPAT == "" && a.cfg.GitHubPATRef == nil)
				}, func() { a.saveGitHubPAT(true) })
			})
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
			ui.TextInput(s.querySig).Placeholder(t("gh.search")).ReadOnly(busy).Key("gh-search").Label(t("gh.search")).Style(style.Grow(1))
			button("browse", t("gh.browse"), busy, func() { a.startGitHub(true, 1) })
		})
		ui.Show(func() bool { _ = s.revSig.Get(); return s.page > 0 }, func() {
			rows := func() []gh.Repo { _ = s.revSig.Get(); return s.rows }
			ui.ScrollView().Key("gh-results").Style(style.Width(style.Fill), style.Height(100)).Children(func() {
				ui.For(rows, func(r gh.Repo) string { return r.FullName }, func(repo gh.Repo) {
					name := repo.FullName
					label := name
					if repo.Private {
						label += " · " + t("gh.private")
					}
					button("repo-"+name, label, busy, func() { s.sourceSig.Set(name) })
				})
			})
			ui.Row().Style(style.Gap(5)).Children(func() {
				button("previous", "‹", func() bool {
					return busy() || s.page < 2 || s.querySig.Get() != s.listedQuery
				}, func() { a.startGitHub(true, s.page-1) })
				uikit.Text(func() string { _ = s.revSig.Get(); return fmt.Sprint(s.page) })
				button("next", "›", func() bool {
					return busy() || !s.next || s.querySig.Get() != s.listedQuery
				}, func() { a.startGitHub(true, s.page+1) })
			})
		})
		ui.Show(func() bool { _ = s.revSig.Get(); return s.notice != "" }, func() {
			uikit.Text(func() string { _ = s.revSig.Get(); return s.notice })
		})
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(6)).Children(func() {
			button("cancel", t("dialog.cancel"), func() bool { return false }, a.cancelGitHubImport)
			uikit.Button(t("gh.clone"), uikit.ButtonPrimary).Key("gh-clone").
				Disabled(func() bool { return busy() || s.sourceSig.Get() == "" || s.parentSig.Get() == "" }).
				OnClick(func() { a.startGitHub(false, 0) })
		})
	})
}
