package uiapp

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"

	gh "jjgo/internal/github"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

type pullFixture struct {
	created chan gh.PullRequestDraft
	head    string
}

func (f pullFixture) Authenticate(context.Context, string, gh.SavedPAT, bool) (gh.Auth, error) {
	return gh.Auth{}, nil
}

func (f pullFixture) PullRequests(_ context.Context, _ gh.Auth, repo, state string, page int) ([]gh.PullRequest, bool, error) {
	if repo != "octo/project" || state != "open" || page != 1 {
		return nil, false, errors.New("unexpected pull list request")
	}
	pull := gh.PullRequest{Number: 12, Title: "Fix tests", Draft: true, State: "open"}
	pull.Head.Name, pull.Head.CommitID, pull.Head.Repo.FullName = "feature", strings.Repeat("a", 40), "fork/project"
	if f.head != "" {
		pull.Head.CommitID = f.head
	}
	pull.Base.Name, pull.Base.Repo.FullName = "main", "octo/project"
	pull.User.Login = "contributor"
	return []gh.PullRequest{pull}, false, nil
}

func (f pullFixture) CreatePullRequest(_ context.Context, _ gh.Auth, repo string, draft gh.PullRequestDraft) (gh.PullRequest, error) {
	if repo != "octo/project" {
		return gh.PullRequest{}, errors.New("unexpected repository")
	}
	f.created <- draft
	return gh.PullRequest{Number: 19}, nil
}

func (f pullFixture) PullChecks(context.Context, gh.Auth, string, string) (gh.PullCheckSummary, error) {
	return gh.PullCheckSummary{Passed: 1}, nil
}

func (f pullFixture) FetchPullHead(ctx context.Context, _ gh.Auth, source gh.Source, number int, gitDir, ref string) error {
	if source.Name != "octo/project" || number != 12 || f.head == "" {
		return errors.New("unexpected pull fetch")
	}
	return exec.CommandContext(ctx, "git", "--git-dir", gitDir, "update-ref", ref, f.head).Run()
}

func TestGitHubPullDialogChecksOutTheSelectedCommit_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not found in PATH")
	}
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	a.OpenDirectory(createRealTestRepo(t))
	waitUntil(t, tt, q, "project", func() bool {
		p := a.activeProject()
		return p != nil && !p.Loading && p.WorkingCopy != nil
	})
	p := a.activeProject()
	head := p.WorkingCopy.CommitID
	a.pullDlg.backend = pullFixture{head: head}
	p.Remotes = []jj.Remote{{Name: "origin", URL: "https://github.com/octo/project.git"}}
	tt.Frame()
	if err := tt.Click("GitHub Pull Requests"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "pull list", func() bool { return tt.HasText("#12 Fix tests") })
	if err := tt.Click("#12 Fix tests"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Check Out PR"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "working-copy child of the selected pull", func() bool {
		return !p.Loading && p.WorkingCopy != nil && len(p.WorkingCopy.Parents) == 1 && p.WorkingCopy.Parents[0] == head
	})
}

func TestGitHubPullDialogSelectsChecksAndCreatesFromPushedBranch(t *testing.T) {
	t.Parallel()
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	created := make(chan gh.PullRequestDraft, 1)
	a.pullDlg.backend = pullFixture{created: created}
	a.OpenDirectory(createRealTestRepo(t))
	waitUntil(t, tt, q, "project", func() bool { return a.activeProject() != nil && !a.activeProject().Loading })
	p := a.activeProject()
	p.Remotes = []jj.Remote{{Name: "origin", URL: "https://github.com/octo/project.git"}, {Name: "fork", URL: "git@github.com:fork/project.git"}}
	p.Bookmarks = []jj.Bookmark{{Name: "feature", Remote: "fork", Present: true}}
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v (texts=%q)", label, err, tt.Texts())
		}
		tt.Frame()
	}
	click("GitHub Pull Requests")
	waitUntil(t, tt, q, "pull list", func() bool { return tt.HasText("#12 Fix tests") })
	click("#12 Fix tests")
	waitUntil(t, tt, q, "checks", func() bool { return tt.HasText("CI · 1 passed, 0 pending, 0 failed") })
	if !tt.HasText("Draft · contributor · fork/project · feature → main") {
		t.Fatal(tt.Texts())
	}
	p.WCDescDirty = true
	click("Check Out PR")
	if !tt.HasText("Save the working-copy description") {
		t.Fatal("unsubmitted working-copy description was not protected")
	}
	click("New Pull Request…")
	click("Select a pushed head branch")
	click("feature @ fork")
	a.pullDlg.baseSig.Set("main")
	a.pullDlg.titleSig.Set("More tests")
	a.pullDlg.bodySig.Set("Details")
	tt.Frame()
	click("Create on GitHub")
	waitUntil(t, tt, q, "created pull", func() bool { return tt.HasText("Pull request #19 created") })
	select {
	case draft := <-created:
		want := gh.PullRequestDraft{HeadRepo: "fork/project", Head: "feature", Base: "main", Title: "More tests", Body: "Details"}
		if draft != want {
			t.Fatalf("sent draft %+v, want %+v", draft, want)
		}
	default:
		t.Fatal("missing create request")
	}
}
