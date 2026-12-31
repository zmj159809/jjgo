package uiapp

import (
	"context"
	"errors"
	gh "jjgo/internal/github"
	"jjgo/internal/i18n"
	"path/filepath"
	"testing"
)

type fixtureGitHub struct {
	root string
	fail bool
}

func (f fixtureGitHub) Authenticate(context.Context, string, gh.SavedPAT, bool) (gh.Auth, error) {
	return gh.Auth{}, nil
}
func (f fixtureGitHub) Repos(context.Context, gh.Auth, string, int) ([]gh.Repo, bool, error) {
	return []gh.Repo{{FullName: "octo/private", Private: true}}, false, nil
}
func (f fixtureGitHub) Clone(_ context.Context, s, p string, _ gh.Auth, log func(string)) (string, error) {
	if s != "octo/private" || p != filepath.Dir(f.root) {
		return "", errors.New("incorrect selection")
	}
	log("receiving objects 30%")
	if f.fail {
		return "", errors.New("offline clone failure")
	}
	return f.root, nil
}
func TestGitHubImportWelcomeBrowseThenOpen(t *testing.T) {
	t.Parallel()
	dir := createRealTestRepo(t)
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	a.importUI.backend = fixtureGitHub{dir, true}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %s: %v (%s)", label, err, tt.Texts())
		}
		tt.Frame()
	}
	openImport := func() {
		click("Add Repository")
		if !tt.HasText("Open Local Repository…") {
			t.Fatal("local repository entry missing from + menu")
		}
		if err := tt.Click("Import GitHub"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	openImport()
	click("Browse / Search")
	waitUntil(t, tt, q, "browse results", func() bool { return !a.importUI.busy && tt.HasText("octo/private · private") })
	click("octo/private · private")
	a.importUI.parentSig.Set(filepath.Dir(dir))
	tt.Frame()
	click("Clone and open")
	waitUntil(t, tt, q, "clone error", func() bool { return tt.HasText("offline clone failure") })
	if a.activeProject() != nil || !a.importUI.open {
		t.Fatal("failed clone must not open project")
	}
	a.importUI.backend = fixtureGitHub{dir, false}
	click("Clone and open")
	waitUntil(t, tt, q, "open JJ checkout", func() bool { return a.activeProject() != nil && !a.importUI.open })
	openImport()
	if !tt.HasText("Browse / Search") {
		t.Fatal("import unavailable in active project")
	}
	click("Cancel")
	tt.Frame()
	if a.importUI.open {
		t.Fatal("dialog not dismissed")
	}
}
