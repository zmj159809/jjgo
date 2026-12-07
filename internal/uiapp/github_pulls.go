package uiapp

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	gh "jjgo/internal/github"
	"jjgo/internal/jj"
)

type githubPullBackend interface {
	Authenticate(context.Context, string, string, bool) (gh.Auth, error)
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
	s.open, s.projectID, s.filter = true, p.ID, "open"
	remotes := githubPullRemotes(p.Remotes)
	if len(remotes) == 0 {
		return
	}
	s.remote = remotes[0]
	for _, remote := range remotes {
		if remote.name == "origin" {
			s.remote = remote
			break
		}
	}
	a.loadGitHubPulls(p, 1)
}

func (a *App) cancelGitHubPullDialog() {
	s := &a.pullDlg
	if s.cancel != nil {
		s.cancel()
	}
	s.clearSelection()
	*s = githubPullDialog{generation: s.generation + 1, checkGeneration: s.checkGeneration, backend: s.backend}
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

func (s *githubPullDialog) service() githubPullBackend {
	if s.backend != nil {
		return s.backend
	}
	return gh.Service{}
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
	return err == nil
}

func (a *App) loadGitHubPulls(p *ProjectUIState, page int) {
	s := &a.pullDlg
	if !s.open || s.busy || s.remote.name == "" {
		return
	}
	s.clearSelection()
	backend, repo, filter, pat, sealed := s.service(), s.remote.source.Name, s.filter, s.pat, a.cfg.EncryptedGitHubPAT
	ctx, generation := a.beginGitHubPullJob(p)
	a.goBG(func() {
		auth, err := backend.Authenticate(ctx, pat, sealed, true)
		var rows []gh.PullRequest
		var next bool
		if err == nil {
			rows, next, err = backend.PullRequests(ctx, auth, repo, filter, page)
		}
		a.postUI(func() {
			if a.finishGitHubPullJob(p, generation, err) {
				s.rows, s.next, s.page, s.auth = rows, next, page, auth
			}
		})
	})
}

func (a *App) selectGitHubPull(p *ProjectUIState, pull gh.PullRequest) {
	s := &a.pullDlg
	s.clearSelection()
	s.selected = pull
	s.checks = a.tr.T("pull.checking")
	ctx, cancel := context.WithTimeout(p.bgContext(), 30*time.Second)
	s.cancelChecks = cancel
	backend, auth, repo, generation := s.service(), s.auth, s.remote.source.Name, s.checkGeneration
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
		return
	}
	if a.blockIfDirtyDraft(p) {
		s.err = p.StatusErr
		return
	}
	backend, auth, remote, pull := s.service(), s.auth, s.remote.source, s.selected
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
	if !s.open || s.busy || !s.composing || s.head.name == "" || strings.TrimSpace(s.title) == "" || strings.TrimSpace(s.base) == "" {
		return
	}
	draft := gh.PullRequestDraft{HeadRepo: s.head.remote.source.Name, Head: s.head.name, Base: strings.TrimSpace(s.base), Title: s.title, Body: s.body}
	backend, repo, pat, sealed := s.service(), s.remote.source.Name, s.pat, a.cfg.EncryptedGitHubPAT
	ctx, generation := a.beginGitHubPullJob(p)
	a.goBG(func() {
		auth, err := backend.Authenticate(ctx, pat, sealed, false)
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
			s.title, s.body = "", ""
			a.loadGitHubPulls(p, 1)
		})
	})
}

func (a *App) renderGitHubPullDialog(c *ui.Context) {
	s := &a.pullDlg
	t, tr := c.Theme(), a.tr.T
	services := c.Services()
	components.Dialog(c.Key("github-pull-dialog"), &s.open, components.DialogOptions{
		Label: tr("pull.title"), DisableBackdropClose: s.busy && s.composing, DisableEscapeClose: s.busy && s.composing,
	}, func(panel ui.Element) {
		p := a.dialogProject(s.projectID, &s.open)
		if p == nil {
			return
		}
		panel.Width(680).Padding(t.Space(3)).Gap(t.Space(2))
		remotes := githubPullRemotes(p.Remotes)
		remoteValid := slices.Contains(remotes, s.remote)
		ui.Row(c.Key("pull-header")).FillWidth().AlignItems(ui.Center).Gap(t.Space(1)).Children(func() {
			components.Text(c, tr("pull.title")).Bold().Grow(1)
			components.Button(c.Key("pull-close"), tr("dialog.close"), components.ButtonSecondary).
				Disabled(s.busy && s.composing).OnClick(a.cancelGitHubPullDialog)
		})
		if len(remotes) == 0 {
			components.Text(c, tr("pull.no_remote")).TextColor(t.TextMuted)
			return
		}
		remoteSelect := components.Select(c.Key("pull-remote"), &s.remote)
		remoteSelect.Trigger.FillWidth().Label(tr("pull.target")).Disabled(s.busy).Children(func() {
			label := tr("pull.target")
			if remoteValid {
				label = s.remote.name + " · " + s.remote.source.Name
			}
			components.Text(c, label).SingleLine().Ellipsis("…")
		})
		remoteSelect.Popup(func(_ ui.Element) {
			for _, remote := range remotes {
				remoteSelect.Item(remote).Children(func() { components.Text(c, remote.name+" · "+remote.source.Name) })
			}
		})
		if remoteSelect.Trigger.Changed() && !s.busy {
			s.rows, s.page, s.next = nil, 0, false
			s.created = gh.PullRequest{}
			s.composing = false
			a.loadGitHubPulls(p, 1)
		}
		if !remoteValid {
			return
		}
		ui.TextInput(c.Key("pull-pat"), &s.pat).Label(tr("gh.pat")).Placeholder(tr("gh.pat")).Password().FillWidth().ReadOnly(s.busy)
		if s.err != "" {
			components.Text(c, s.err).TextColor(t.Danger)
		}
		if s.busy {
			components.Text(c, tr("gh.working")).TextColor(t.TextMuted)
		}
		if s.created.Number > 0 {
			components.Button(c.Key("pull-created"), a.tr.Tf("pull.created", s.created.Number), components.ButtonSecondary).
				OnClick(func() { services.OpenURL(s.created.URL(s.remote.source.Name)) })
		}
		if s.composing {
			a.renderGitHubPullDraft(c, p, githubPullBranches(p.Bookmarks, remotes))
		} else {
			a.renderGitHubPullList(c, p)
		}
	})
	if !s.open && s.projectID != "" {
		a.cancelGitHubPullDialog()
	}
}

func (a *App) renderGitHubPullList(c *ui.Context, p *ProjectUIState) {
	s := &a.pullDlg
	t, tr := c.Theme(), a.tr.T
	services := c.Services()
	ui.Row(c.Key("pull-list-buttons")).FillWidth().Gap(t.Space(1)).Children(func() {
		filter := components.Select(c.Key("pull-filter"), &s.filter)
		filter.Trigger.Label(tr("pull.filter")).Disabled(s.busy).Children(func() { components.Text(c, tr("pull."+s.filter)) })
		filter.Popup(func(_ ui.Element) {
			for _, state := range []string{"open", "closed", "all"} {
				filter.Item(state).Children(func() { components.Text(c, tr("pull."+state)) })
			}
		})
		if filter.Trigger.Changed() && !s.busy {
			s.rows, s.page, s.next = nil, 0, false
			a.loadGitHubPulls(p, 1)
		}
		components.Button(c.Key("pull-refresh"), tr("pull.refresh"), components.ButtonSecondary).
			Disabled(s.busy).OnClick(func() { a.loadGitHubPulls(p, 1) })
		components.Button(c.Key("pull-create-mode"), tr("pull.compose"), components.ButtonPrimary).
			Disabled(s.busy).OnClick(func() { s.composing = true; s.err = ""; s.clearSelection() })
	})
	if s.page > 0 && len(s.rows) == 0 {
		components.Text(c, tr("pull.empty")).TextColor(t.TextMuted)
	}
	if len(s.rows) > 0 {
		height := min(224, float32(len(s.rows)*36))
		ui.Scroll(c.Key("pull-list")).FillWidth().Height(height).Gap(t.Space(.5)).Children(func() {
			for _, pull := range s.rows {
				label := fmt.Sprintf("#%d %s", pull.Number, pull.Title)
				button := components.Button(c.Key(pull.Number), "", components.ButtonSecondary).
					FillWidth().MinWidth(0).Disabled(s.busy).Label(label).
					Children(func() { components.Text(c, label).SingleLine().Ellipsis("…") })
				if s.selected.Number == pull.Number {
					button.Border(1, t.Accent)
				}
				button.OnClick(func() { a.selectGitHubPull(p, pull) })
			}
		})
	}
	if s.page > 1 || s.next {
		ui.Row(c.Key("pull-pagination")).Gap(t.Space(1)).Children(func() {
			components.Button(c.Key("pull-prev"), tr("pull.previous"), components.ButtonSecondary).
				Disabled(s.busy || s.page < 2).OnClick(func() { a.loadGitHubPulls(p, s.page-1) })
			components.Button(c.Key("pull-next"), tr("pull.next"), components.ButtonSecondary).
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
	components.Text(c, a.tr.Tf("pull.details", tr("pull."+state), pull.User.Login, head, pull.Base.Name)).SingleLine().Ellipsis("…")
	components.Text(c, s.checks).TextColor(t.TextMuted)
	ui.Row(c.Key("pull-actions")).Gap(t.Space(1)).Children(func() {
		components.Button(c.Key("pull-browser"), tr("pull.browser"), components.ButtonSecondary).
			OnClick(func() { services.OpenURL(pull.URL(s.remote.source.Name)) })
		components.Button(c.Key("pull-checkout"), tr("pull.checkout"), components.ButtonPrimary).
			Disabled(p.Loading).OnClick(func() { a.checkoutGitHubPull(p) })
	})
}

func (a *App) renderGitHubPullDraft(c *ui.Context, p *ProjectUIState, branches []githubPullBranch) {
	s := &a.pullDlg
	t, tr := c.Theme(), a.tr.T
	if len(branches) == 0 {
		components.Text(c, tr("pull.no_branches")).TextColor(t.TextMuted)
	}
	branchValid := slices.Contains(branches, s.head)
	branchSelect := components.Select(c.Key("pull-head"), &s.head)
	branchSelect.Trigger.FillWidth().Label(tr("pull.head")).Disabled(s.busy || len(branches) == 0).Children(func() {
		label := tr("pull.head")
		if branchValid {
			label = s.head.name + " @ " + s.head.remote.name
		}
		components.Text(c, label).SingleLine().Ellipsis("…")
	})
	branchSelect.Popup(func(panel ui.Element) {
		panel.MaxHeight(240)
		ui.Scroll(c.Key("pull-head-choices")).MaxHeight(224).Children(func() {
			for _, branch := range branches {
				branchSelect.Item(branch).Children(func() { components.Text(c, branch.name+" @ "+branch.remote.name) })
			}
		})
	})
	ui.TextInput(c.Key("pull-base"), &s.base).Label(tr("pull.base")).Placeholder(tr("pull.base")).FillWidth().ReadOnly(s.busy)
	ui.TextInput(c.Key("pull-title"), &s.title).Label(tr("pull.subject")).Placeholder(tr("pull.subject")).FillWidth().ReadOnly(s.busy)
	components.TextBox(c.Key("pull-body"), &s.body, components.TextBoxOptions{Multiline: true}).
		Label(tr("pull.body")).Placeholder(tr("pull.body")).FillWidth().Lines(3, 5).ReadOnly(s.busy)
	ui.Row(c.Key("pull-draft-buttons")).Gap(t.Space(1)).Children(func() {
		components.Button(c.Key("pull-back"), tr("pull.back"), components.ButtonSecondary).
			Disabled(s.busy).OnClick(func() { s.composing = false; s.err = "" })
		components.Button(c.Key("pull-create"), tr("pull.create"), components.ButtonPrimary).
			Disabled(s.busy || !branchValid || strings.TrimSpace(s.base) == "" || strings.TrimSpace(s.title) == "").
			OnClick(func() { a.createGitHubPull(p) })
	})
}
