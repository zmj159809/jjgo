package uiapp

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/i18n"
)

func TestPreviewOpenExternalRejectsUnsafePathsAndUsesEditLauncher(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	root := t.TempDir()
	outside := t.TempDir()

	outsideFile := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".jj"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".jj", "config.toml"), []byte("x=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "subdir"), 0o700); err != nil {
		t.Fatal(err)
	}
	evilBat := filepath.Join(root, "evil.bat")
	if err := os.WriteFile(evilBat, []byte("@echo pwned\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	a, q := newTestModel(t, i18n.LocaleEn)
	type launchCall struct {
		absolute  string
		directory bool
		edit      bool
	}
	var mu sync.Mutex
	var calls []launchCall
	a.launchPath = func(absolute string, directory, edit bool) error {
		mu.Lock()
		calls = append(calls, launchCall{absolute: absolute, directory: directory, edit: edit})
		mu.Unlock()
		return nil
	}

	p := newTestProject("", "preview", root)
	clickExternal := func(selected string) {
		t.Helper()
		p.StatusErr = ""
		tt := ui.NewTester(func() {
			a.renderPreviewHeader(p, "", "", selected, PreviewDiff, false)
		}, 1280, 120)
		defer tt.Close()
		defer assertCleanReactivity(t, tt)
		if err := tt.Click(a.tr.T("preview.open_external")); err != nil {
			t.Fatalf("click open external for %q: %v", selected, err)
		}
		a.WaitIdle()
		q.drain(tt)
	}

	unsafeCases := []string{
		"../secret.txt",
		".jj/config.toml",
		"subdir",
		"deleted.txt",
	}
	symlinkPath := filepath.Join(root, "escape-link.txt")
	if err := os.Symlink(outsideFile, symlinkPath); err == nil {
		unsafeCases = append(unsafeCases, "escape-link.txt")
	}

	for _, rel := range unsafeCases {
		clickExternal(rel)
		if p.StatusErr == "" {
			t.Fatalf("expected unsafe path %q to fail and set StatusErr", rel)
		}
	}
	mu.Lock()
	unsafeCalls := len(calls)
	mu.Unlock()
	if unsafeCalls != 0 {
		t.Fatalf("launcher was invoked %d times for unsafe paths, want 0", unsafeCalls)
	}

	clickExternal("evil.bat")
	if p.StatusErr != "" {
		t.Fatalf("expected regular file to open in edit mode, got StatusErr=%q", p.StatusErr)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 1 {
		t.Fatalf("launcher call count = %d, want 1", len(calls))
	}
	wantAbs, err := filepath.Abs(evilBat)
	if err != nil {
		t.Fatal(err)
	}
	if calls[0].absolute != wantAbs || calls[0].directory || !calls[0].edit {
		t.Fatalf("launcher call = %+v, want {absolute:%q directory:false edit:true}", calls[0], wantAbs)
	}
}
