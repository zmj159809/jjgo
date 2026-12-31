package uiapp

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	gh "jjgo/internal/github"
	"jjgo/internal/jj"
	"jjgo/internal/secret"
	"jjgo/internal/uikit"
)

type githubPullBackend interface {
	Authenticate(context.Context, string, gh.SavedPAT, bool) (gh.Auth, error)
	PullRequests(context.Context, gh.Auth, string, string, int) ([]gh.PullRequest, bool, error)
	CreatePullRequest(context.Context, gh.Auth, string, gh.PullRequestDraft) (gh.PullRequest, error)
	PullChecks(context.Context, gh.Auth, string, string) (gh.PullCheckSummary, error)
	FetchPullHead(context.Context, gh.Auth, gh.Source, int, string, string) error
}

type githubPullRemote struct {
	name   string
	source gh.Source
}

type githubPullBranch struct {
	remote githubPullRemote
	name   string
}

type githubPullDialog struct {
	filter                      string
	open, busy, next, composing bool
	projectID, pat, err         string
	remote                      githubPullRemote
	rows                        []gh.PullRequest
	page                        int
	selected, created           gh.PullRequest
	checks                      string
	head                        githubPullBranch
	base, title, body           string
	auth                        gh.Auth
	generation, checkGeneration uint64
	cancel, cancelChecks        context.CancelFunc
	backend                     githubPullBackend
	openSig                     *ui.Signal[bool]
	remoteSig                   *ui.Signal[githubPullRemote]
	filterSig                   *ui.Signal[string]
	patSig                      *ui.Signal[string]
	headSig                     *ui.Signal[githubPullBranch]
	baseSig                     *ui.Signal[string]
	titleSig                    *ui.Signal[string]
	bodySig                     *ui.Signal[string]
	composingSig                *ui.Signal[bool]
	revSig                      *ui.Signal[uint64]
}

func (s *githubPullDialog) ensureSignals() {
	ensureSignal(&s.openSig, s.open)
	ensureSignal(&s.remoteSig, s.remote)
	ensureSignal(&s.filterSig, s.filter)
	ensureSignal(&s.patSig, s.pat)
	ensureSignal(&s.headSig, s.head)
	ensureSignal(&s.baseSig, s.base)
	ensureSignal(&s.titleSig, s.title)
	ensureSignal(&s.bodySig, s.body)
	ensureSignal(&s.composingSig, s.composing)
	ensureSignal(&s.revSig, 0)
}

func githubPullRemotes(remotes []jj.Remote) []githubPullRemote {
	var choices []githubPullRemote
	for _, remote := range remotes {
		if !strings.Contains(remote.URL, "://") && !strings.HasPrefix(remote.URL, "git@github.com:") {
			continue
		}
		if source, err := gh.Parse(remote.URL); err == nil {
			choices = append(choices, githubPullRemote{name: remote.Name, source: source})
		}
	}
	return choices
}

func githubPullBranches(bookmarks []jj.Bookmark, remotes []githubPullRemote) []githubPullBranch {
	byName := make(map[string]githubPullRemote, len(remotes))
	for _, remote := range remotes {
		byName[remote.name] = remote
	}
	var branches []githubPullBranch
	for _, bookmark := range bookmarks {
		remote := byName[bookmark.Remote]
		if remote != (githubPullRemote{}) && bookmark.Present && !bookmark.Conflict {
			branches = append(branches, githubPullBranch{remote: remote, name: bookmark.Name})
		}
	}
	return branches
}

func (a *App) openGitHubPullDialog(p *ProjectUIState) {
	a.cancelGitHubPullDialog()
	s := &a.pullDlg
	s.ensureSignals()
	s.open, s.projectID, s.filter = true, p.ID, "open"
	s.filterSig.Set("open")
	remotes := githubPullRemotes(p.Remotes)
	if len(remotes) == 0 {
		s.revSig.Set(s.revSig.Peek() + 1)
		s.openSig.Set(true)
		return
	}
	s.remote = remotes[0]
	for _, remote := range remotes {
		if remote.name == "origin" {
			s.remote = remote
			break
		}
	}
	s.remoteSig.Set(s.remote)
	s.revSig.Set(s.revSig.Peek() + 1)
	s.openSig.Set(true)
	a.loadGitHubPulls(p, 1)
}

func (a *App) cancelGitHubPullDialog() {
	s := &a.pullDlg
	s.ensureSignals()
	if s.cancel != nil {
		s.cancel()
	}
	s.clearSelection()
	openSig, remoteSig, filterSig, patSig := s.openSig, s.remoteSig, s.filterSig, s.patSig
	headSig, baseSig, titleSig, bodySig := s.headSig, s.baseSig, s.titleSig, s.bodySig
	composingSig, revSig := s.composingSig, s.revSig
	*s = githubPullDialog{
		generation:      s.generation + 1,
		checkGeneration: s.checkGeneration,
		backend:         s.backend,
		openSig:         openSig,
		remoteSig:       remoteSig,
		filterSig:       filterSig,
		patSig:          patSig,
		headSig:         headSig,
		baseSig:         baseSig,
		titleSig:        titleSig,
		bodySig:         bodySig,
		composingSig:    composingSig,
		revSig:          revSig,
	}
	openSig.Set(false)
	remoteSig.Set(githubPullRemote{})
	filterSig.Set("")
	patSig.Set("")
	headSig.Set(githubPullBranch{})
	baseSig.Set("")
	titleSig.Set("")
	bodySig.Set("")
	composingSig.Set(false)
	revSig.Set(revSig.Peek() + 1)
}

func (s *githubPullDialog) clearSelection() {
	if s.cancelChecks != nil {
		s.cancelChecks()
		s.cancelChecks = nil
	}
	s.checkGeneration++
	s.selected = gh.PullRequest{}
	s.checks = ""
}

func (a *App) pullService() githubPullBackend {
	if a.pullDlg.backend != nil {
		return a.pullDlg.backend
	}
	return gh.Service{Store: a.configStore()}
}

func (a *App) beginGitHubPullJob(p *ProjectUIState) (context.Context, uint64) {
	s := &a.pullDlg
	s.generation++
	timeout := time.Duration(a.cfg.RemoteTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	ctx, cancel := context.WithTimeout(p.bgContext(), timeout)
	s.cancel = cancel
	s.busy = true
	s.err = ""
	bumpSignal(&s.revSig)
	return ctx, s.generation
}

func (a *App) finishGitHubPullJob(p *ProjectUIState, generation uint64, err error) bool {
	s := &a.pullDlg
	if !s.open || s.generation != generation || a.isProjectClosed(p) {
		return false
	}
	s.cancel()
	s.cancel = nil
	s.busy = false
	if err != nil {
		s.err = err.Error()
	}
	bumpSignal(&s.revSig)
	return err == nil
}

func (a *App) loadGitHubPulls(p *ProjectUIState, page int) {
	s := &a.pullDlg
	s.ensureSignals()
	if !s.open || s.busy || s.remote.name == "" {
		return
	}
	s.clearSelection()
	filter := s.filterSig.Peek()
	pat := s.patSig.Peek()
	s.filter, s.pat = filter, pat
	backend, repo := a.pullService(), s.remote.source.Name
	saved := savedGitHubPAT(a.cfg, secret.InteractionNone)
	ctx, generation := a.beginGitHubPullJob(p)
	a.goBG(func() {
		auth, err := backend.Authenticate(ctx, pat, saved, true)
		var rows []gh.PullRequest
		var next bool
		if err == nil {
			rows, next, err = backend.PullRequests(ctx, auth, repo, filter, page)
		}
		a.postUI(func() {
			if a.finishGitHubPullJob(p, generation, err) {
				s.rows, s.next, s.page, s.auth = rows, next, page, auth
				bumpSignal(&s.revSig)
			}
		})
	})
}

func (a *App) selectGitHubPull(p *ProjectUIState, pull gh.PullRequest) {
	s := &a.pullDlg
	s.clearSelection()
	s.selected = pull
	s.checks = a.tr.T("pull.checking")
	bumpSignal(&s.revSig)
	ctx, cancel := context.WithTimeout(p.bgContext(), 30*time.Second)
	s.cancelChecks = cancel
	backend, auth, repo, generation := a.pullService(), s.auth, s.remote.source.Name, s.checkGeneration
	a.goBG(func() {
		checks, err := backend.PullChecks(ctx, auth, repo, pull.Head.CommitID)
		a.postUI(func() {
			if !s.open || s.checkGeneration != generation || a.isProjectClosed(p) {
				return
			}
			cancel()
			s.cancelChecks = nil
			if err != nil {
				s.checks = a.tr.T("pull.checks_unavailable")
			} else if !checks.Partial && checks.Passed+checks.Pending+checks.Failed == 0 {
				s.checks = a.tr.T("pull.checks_empty")
			} else {
				s.checks = a.tr.Tf("pull.checks", checks.Passed, checks.Pending, checks.Failed)
				if checks.Partial {
					s.checks += " · " + a.tr.T("pull.checks_partial")
				}
			}
			bumpSignal(&s.revSig)
		})
	})
}

func (a *App) checkoutGitHubPull(p *ProjectUIState) {
	s := &a.pullDlg
	if !s.open || s.busy || s.selected.Number <= 0 || p.Loading {
		return
	}
	if p.WCDescDirty {
		s.err = a.tr.T("pull.dirty_description")
		bumpSignal(&s.revSig)
		return
	}
	if a.blockIfDirtyDraft(p) {
		s.err = p.StatusErr
		bumpSignal(&s.revSig)
		return
	}
	backend, auth, remote, pull := a.pullService(), s.auth, s.remote.source, s.selected
	timeout := time.Duration(a.cfg.RemoteTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	a.cancelGitHubPullDialog()
	a.runWriteOp(p, "pull.checked_out", func(ctx context.Context, client *jj.Client) error {
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		return client.CheckoutPullHead(ctx, pull.Head.CommitID, func(ctx context.Context, gitDir, destRef string) error {
			return backend.FetchPullHead(ctx, auth, remote, pull.Number, gitDir, destRef)
		})
	})
}

func (a *App) createGitHubPull(p *ProjectUIState) {
	s := &a.pullDlg
	s.ensureSignals()
	head := s.headSig.Peek()
	base := s.baseSig.Peek()
	title := s.titleSig.Peek()
	body := s.bodySig.Peek()
	pat := s.patSig.Peek()
	s.head, s.base, s.title, s.body, s.pat = head, base, title, body, pat
	if !s.open || s.busy || !s.composing || head.name == "" || strings.TrimSpace(title) == "" || strings.TrimSpace(base) == "" {
		return
	}
	draft := gh.PullRequestDraft{HeadRepo: head.remote.source.Name, Head: head.name, Base: strings.TrimSpace(base), Title: title, Body: body}
	backend, repo := a.pullService(), s.remote.source.Name
	saved := savedGitHubPAT(a.cfg, secret.InteractionAllow)
	ctx, generation := a.beginGitHubPullJob(p)
	a.goBG(func() {
		auth, err := backend.Authenticate(ctx, pat, saved, false)
		var created gh.PullRequest
		if err == nil {
			created, err = backend.CreatePullRequest(ctx, auth, repo, draft)
		}
		a.postUI(func() {
			if !a.finishGitHubPullJob(p, generation, err) {
				return
			}
			s.created = created
			s.composing = false
			s.composingSig.Set(false)
			s.title, s.body = "", ""
			s.titleSig.Set("")
			s.bodySig.Set("")
			bumpSignal(&s.revSig)
			a.loadGitHubPulls(p, 1)
		})
	})
}

func (a *App) renderGitHubPullDialog() {
	c := ui.Current()
	s := &a.pullDlg
	s.ensureSignals()
	tr := a.tr.T

	ui.Watch(s.openSig.Get, func(open, prev bool) {
		s.open = open
		if prev && !open && s.projectID != "" {
			a.cancelGitHubPullDialog()
		}
	})
	ui.Watch(s.patSig.Get, func(v, _ string) { s.pat = v })
	ui.Watch(s.baseSig.Get, func(v, _ string) { s.base = v })
	ui.Watch(s.titleSig.Get, func(v, _ string) { s.title = v })
	ui.Watch(s.bodySig.Get, func(v, _ string) { s.body = v })
	ui.Watch(s.headSig.Get, func(v, _ githubPullBranch) { s.head = v })
	ui.Watch(s.composingSig.Get, func(v, _ bool) { s.composing = v })

	uikit.Dialog(s.openSig, uikit.DialogOptions{
		Label: tr("pull.title"), DisableBackdropClose: true, DisableEscapeClose: true,
	}, func(panel ui.Element) {
		p := a.dialogProjectForOpen(s.projectID, s.openSig)
		if p == nil {
			return
		}
		panel.Key("github-pull-dialog").Style(
			style.Width(680),
			style.Dynamic(func() style.Attr {
				t := c.Theme()
				return style.Of(style.Padding(t.Space(3)), style.Gap(t.Space(2)))
			}),
		)
		busy := func() bool { _ = s.revSig.Get(); return s.busy }
		busyComposing := func() bool {
			_ = s.revSig.Get()
			return s.busy && s.composingSig.Get()
		}
		panel.OverlayShortcut(0, ui.KeyEscape, func() {
			if !busyComposing() {
				a.cancelGitHubPullDialog()
			}
		})
		remotes := githubPullRemotes(p.Remotes)

		ui.Row().Key("pull-header").Style(
			style.Width(style.Fill),
			style.Align(style.Center),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
		).Children(func() {
			uikit.Text(tr("pull.title")).Style(style.FontWeight(style.Bold), style.Grow(1))
			uikit.Button(tr("dialog.close"), uikit.ButtonSecondary).Key("pull-close").
				Disabled(busyComposing).OnClick(a.cancelGitHubPullDialog)
		})
		if len(remotes) == 0 {
			uikit.Text(tr("pull.no_remote")).Style(style.TextColor(style.Palette.TextMuted))
			return
		}

		remoteSelectTrigger, remoteSelect := uikit.Select(s.remoteSig)
		remoteSelectTrigger.Key("pull-remote").Style(style.Width(style.Fill)).Label(tr("pull.target")).Disabled(busy).Children(func() {
			uikit.Text(func() string {
				rem := s.remoteSig.Get()
				if slices.Contains(remotes, rem) {
					return rem.name + " · " + rem.source.Name
				}
				return tr("pull.target")
			}).Style(style.SingleLine(true), style.Ellipsis("…"))
		})
		remoteSelect.Popup(func(_ ui.Element) {
			for _, remote := range remotes {
				remote := remote
				remoteSelect.Item(remote).Children(func() { uikit.Text(remote.name + " · " + remote.source.Name) })
			}
		})
		firstRemote := true
		ui.Watch(s.remoteSig.Get, func(rem, _ githubPullRemote) {
			if firstRemote {
				firstRemote = false
				return
			}
			s.remote = rem
			if !s.busy && slices.Contains(remotes, rem) {
				s.rows, s.page, s.next = nil, 0, false
				s.created = gh.PullRequest{}
				s.composing = false
				s.composingSig.Set(false)
				bumpSignal(&s.revSig)
				a.loadGitHubPulls(p, 1)
			}
		})

		ui.Show(func() bool { return slices.Contains(remotes, s.remoteSig.Get()) }, func() {
			ui.TextInput(s.patSig).Placeholder(tr("gh.pat")).Password(true).ReadOnly(busy).Key("pull-pat").Label(tr("gh.pat")).Style(style.Width(style.Fill))
			ui.Show(func() bool { _ = s.revSig.Get(); return s.err != "" }, func() {
				uikit.Text(func() string { _ = s.revSig.Get(); return s.err }).Style(style.TextColor(style.Palette.Danger))
			})
			ui.Show(busy, func() {
				uikit.Text(tr("gh.working")).Style(style.TextColor(style.Palette.TextMuted))
			})
			ui.Show(func() bool { _ = s.revSig.Get(); return s.created.Number > 0 }, func() {
				uikit.Button(func() string {
					_ = s.revSig.Get()
					return a.tr.Tf("pull.created", s.created.Number)
				}, uikit.ButtonSecondary).Key("pull-created").
					OnClick(func() { c.OpenURL(s.created.URL(s.remote.source.Name)) })
			})
			ui.DynamicOn(s.composingSig.Get, func(composing bool) {
				if composing {
					a.renderGitHubPullDraft(p, githubPullBranches(p.Bookmarks, remotes))
				} else {
					a.renderGitHubPullList(p)
				}
			})
		})
	})
}

func (a *App) renderGitHubPullList(p *ProjectUIState) {
	c := ui.Current()
	s := &a.pullDlg
	tr := a.tr.T
	busy := func() bool { _ = s.revSig.Get(); return s.busy }

	ui.Row().Key("pull-list-buttons").Style(
		style.Width(style.Fill),
		style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
	).Children(func() {
		filterTrigger, filter := uikit.Select(s.filterSig)
		filterTrigger.Key("pull-filter").Label(tr("pull.filter")).Disabled(busy).Children(func() {
			uikit.Text(func() string {
				f := s.filterSig.Get()
				if f == "" {
					f = "open"
				}
				return tr("pull." + f)
			})
		})
		filter.Popup(func(_ ui.Element) {
			for _, state := range []string{"open", "closed", "all"} {
				state := state
				filter.Item(state).Children(func() { uikit.Text(tr("pull." + state)) })
			}
		})
		firstFilter := true
		ui.Watch(s.filterSig.Get, func(f, _ string) {
			if firstFilter {
				firstFilter = false
				return
			}
			s.filter = f
			if !s.busy && f != "" {
				s.rows, s.page, s.next = nil, 0, false
				bumpSignal(&s.revSig)
				a.loadGitHubPulls(p, 1)
			}
		})
		uikit.Button(tr("pull.refresh"), uikit.ButtonSecondary).Key("pull-refresh").
			Disabled(busy).OnClick(func() { a.loadGitHubPulls(p, 1) })
		uikit.Button(tr("pull.compose"), uikit.ButtonPrimary).Key("pull-create-mode").
			Disabled(busy).OnClick(func() {
			s.composing = true
			s.err = ""
			s.clearSelection()
			s.composingSig.Set(true)
			bumpSignal(&s.revSig)
		})
	})

	ui.DynamicOn(s.revSig.Get, func(_ uint64) {
		if s.page > 0 && len(s.rows) == 0 {
			uikit.Text(tr("pull.empty")).Style(style.TextColor(style.Palette.TextMuted))
		}
		if len(s.rows) > 0 {
			height := min(224, float32(len(s.rows)*36))
			ui.ScrollView().Key("pull-list").Style(
				style.Width(style.Fill),
				style.Height(height),
				style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(.5)) }),
			).Children(func() {
				for _, pull := range s.rows {
					pull := pull
					label := fmt.Sprintf("#%d %s", pull.Number, pull.Title)
					btn := uikit.Button("", uikit.ButtonSecondary).
						Key(pull.Number).
						Style(style.Width(style.Fill), style.MinWidth(0)).
						Disabled(s.busy).Label(label).
						Children(func() { uikit.Text(label).Style(style.SingleLine(true), style.Ellipsis("…")) })
					if s.selected.Number == pull.Number {
						btn.Style(style.BorderWidth(1), style.BorderColor(style.Palette.Accent))
					}
					btn.OnClick(func() { a.selectGitHubPull(p, pull) })
				}
			})
		}
		if s.page > 1 || s.next {
			ui.Row().Key("pull-pagination").Style(style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) })).Children(func() {
				uikit.Button(tr("pull.previous"), uikit.ButtonSecondary).Key("pull-prev").
					Disabled(s.busy || s.page < 2).OnClick(func() { a.loadGitHubPulls(p, s.page-1) })
				uikit.Button(tr("pull.next"), uikit.ButtonSecondary).Key("pull-next").
					Disabled(s.busy || !s.next).OnClick(func() { a.loadGitHubPulls(p, s.page+1) })
			})
		}
		if s.selected.Number == 0 {
			return
		}
		pull := s.selected
		state := "open"
		switch {
		case pull.MergedAt != "":
			state = "merged"
		case pull.State == "closed":
			state = "closed"
		case pull.Draft:
			state = "draft"
		}
		head := pull.Head.Name
		if pull.Head.Repo.FullName != "" {
			head = pull.Head.Repo.FullName + " · " + head
		}
		uikit.Text(a.tr.Tf("pull.details", tr("pull."+state), pull.User.Login, head, pull.Base.Name)).Style(style.SingleLine(true), style.Ellipsis("…"))
		uikit.Text(s.checks).Style(style.TextColor(style.Palette.TextMuted))
		ui.Row().Key("pull-actions").Style(style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) })).Children(func() {
			uikit.Button(tr("pull.browser"), uikit.ButtonSecondary).Key("pull-browser").
				OnClick(func() { c.OpenURL(pull.URL(s.remote.source.Name)) })
			uikit.Button(tr("pull.checkout"), uikit.ButtonPrimary).Key("pull-checkout").
				Disabled(p.isLoadingValue).OnClick(func() { a.checkoutGitHubPull(p) })
		})
	})
}

func (a *App) renderGitHubPullDraft(p *ProjectUIState, branches []githubPullBranch) {
	c := ui.Current()
	s := &a.pullDlg
	tr := a.tr.T
	busy := func() bool { _ = s.revSig.Get(); return s.busy }

	if len(branches) == 0 {
		uikit.Text(tr("pull.no_branches")).Style(style.TextColor(style.Palette.TextMuted))
	}
	branchSelectTrigger, branchSelect := uikit.Select(s.headSig)
	branchSelectTrigger.Key("pull-head").Style(style.Width(style.Fill)).Label(tr("pull.head")).
		Disabled(func() bool { return busy() || len(branches) == 0 }).
		Children(func() {
			uikit.Text(func() string {
				head := s.headSig.Get()
				if slices.Contains(branches, head) {
					return head.name + " @ " + head.remote.name
				}
				return tr("pull.head")
			}).Style(style.SingleLine(true), style.Ellipsis("…"))
		})
	branchSelect.Popup(func(panel ui.Element) {
		panel.Style(style.MaxHeight(240))
		ui.ScrollView().Key("pull-head-choices").Style(style.MaxHeight(224)).Children(func() {
			for _, branch := range branches {
				branch := branch
				branchSelect.Item(branch).Children(func() { uikit.Text(branch.name + " @ " + branch.remote.name) })
			}
		})
	})
	ui.TextInput(s.baseSig).Placeholder(tr("pull.base")).ReadOnly(busy).Key("pull-base").Label(tr("pull.base")).Style(style.Width(style.Fill))
	ui.TextInput(s.titleSig).Placeholder(tr("pull.subject")).ReadOnly(busy).Key("pull-title").Label(tr("pull.subject")).Style(style.Width(style.Fill))
	uikit.TextArea(s.bodySig).
		Placeholder(tr("pull.body")).Lines(3, 5).ReadOnly(busy).
		Key("pull-body").Label(tr("pull.body")).Style(style.Width(style.Fill))
	ui.Row().Key("pull-draft-buttons").Style(style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) })).Children(func() {
		uikit.Button(tr("pull.back"), uikit.ButtonSecondary).Key("pull-back").
			Disabled(busy).OnClick(func() {
			s.composing = false
			s.err = ""
			s.composingSig.Set(false)
			bumpSignal(&s.revSig)
		})
		uikit.Button(tr("pull.create"), uikit.ButtonPrimary).Key("pull-create").
			Disabled(func() bool {
				return busy() || !slices.Contains(branches, s.headSig.Get()) ||
					strings.TrimSpace(s.baseSig.Get()) == "" || strings.TrimSpace(s.titleSig.Get()) == ""
			}).
			OnClick(func() { a.createGitHubPull(p) })
	})
}
