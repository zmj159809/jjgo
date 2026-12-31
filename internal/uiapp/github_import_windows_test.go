//go:build windows

package uiapp

import (
	"bytes"
	gh "jjgo/internal/github"
	"jjgo/internal/i18n"
	"os"
	"testing"
)

func TestGitHubImportRememberAndForgetFakePAT(t *testing.T) {
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	if err := tt.Click("Add Repository"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Import GitHub"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	const secret = "synthetic-no-real-credential"
	a.importUI.patSig.Set(secret)
	tt.Frame()
	if err := tt.Click("Remember PAT (Windows)"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "DPAPI save", func() bool { return !a.importUI.busy && a.cfg.EncryptedGitHubPAT != "" })
	b, e := os.ReadFile(a.cfgPath)
	if e != nil || bytes.Contains(b, []byte(secret)) || !bytes.Contains(b, []byte(a.cfg.EncryptedGitHubPAT)) || a.importUI.pat != "" {
		t.Fatal("save must clear UI and persist only ciphertext")
	}
	plain, e := gh.Unseal(a.cfg.EncryptedGitHubPAT)
	if e != nil || plain != secret {
		t.Fatal("saved token not recoverable by same user")
	}
	if err := tt.Click("Forget saved PAT"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "credential removal", func() bool { return !a.importUI.busy && a.cfg.EncryptedGitHubPAT == "" })
	b, e = os.ReadFile(a.cfgPath)
	if e != nil || bytes.Contains(b, []byte("encrypted_github_pat")) {
		t.Fatal("saved credential not removed")
	}
}
