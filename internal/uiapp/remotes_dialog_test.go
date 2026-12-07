package uiapp

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestRemotesDialogCRUDCopyAndValidation_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createRealTestRepo(t)
	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading
	})
	p := app.activeProject()

	if err := tt.Click(app.tr.T("toolbar.remotes")); err != nil {
		t.Fatalf("click Remotes toolbar button: %v", err)
	}
	tt.Frame()
	if !app.remotesDlg.Open || !app.remotesDlg.AddingNew || app.remotesDlg.Name != "origin" {
		t.Fatalf("unexpected initial remotes dialog state: %+v", app.remotesDlg)
	}
	if !tt.HasText(app.tr.T("remotes.empty")) {
		t.Fatalf("expected empty remotes guidance, texts=%q", tt.Texts())
	}

	// Reject URL containing embedded credentials.
	app.remotesDlg.URL = "https://user:secret@example.invalid/repo.git"
	tt.Frame()
	if !tt.HasText(app.tr.T("remotes.err_unsafe_url")) {
		t.Fatalf("expected unsafe URL warning, texts=%q", tt.Texts())
	}
	_ = tt.Click(app.tr.T("remotes.add_submit"))
	tt.Frame()
	if len(p.Remotes) != 0 {
		t.Fatalf("unsafe URL must not be added: %+v", p.Remotes)
	}

	// Add clean origin remote.
	app.remotesDlg.URL = "https://example.invalid/origin.git"
	tt.Frame()
	if err := tt.Click(app.tr.T("remotes.add_submit")); err != nil {
		t.Fatalf("click Add Remote: %v", err)
	}
	waitUntil(t, tt, q, "origin remote added", func() bool {
		return !p.Loading && len(p.Remotes) == 1 && p.Remotes[0].Name == "origin"
	})
	if app.remotesDlg.AddingNew || app.remotesDlg.Selected != "origin" {
		t.Fatalf("expected origin auto-selected after add: %+v", app.remotesDlg)
	}
	if !tt.HasText("https://example.invalid/origin.git") {
		t.Fatalf("expected origin URL displayed in list, texts=%q", tt.Texts())
	}

	// Copy URL to clipboard.
	if err := tt.Click(app.tr.T("remotes.copy_url") + " origin"); err != nil {
		t.Fatalf("click Copy remote URL: %v", err)
	}
	if got := tt.Clipboard(); got != "https://example.invalid/origin.git" {
		t.Fatalf("clipboard = %q, want %q", got, "https://example.invalid/origin.git")
	}

	// Switch to New Remote mode and test duplicate name guard, then add backup.
	if err := tt.Click(app.tr.T("remotes.new_btn")); err != nil {
		t.Fatalf("click New Remote: %v", err)
	}
	tt.Frame()
	if !app.remotesDlg.AddingNew {
		t.Fatal("expected AddingNew mode")
	}
	app.remotesDlg.Name = "origin"
	app.remotesDlg.URL = "https://example.invalid/dup.git"
	tt.Frame()
	if !tt.HasText(app.tr.T("remotes.err_duplicate")) {
		t.Fatalf("expected duplicate remote error, texts=%q", tt.Texts())
	}

	app.remotesDlg.Name = "backup"
	app.remotesDlg.URL = "https://example.invalid/backup.git"
	tt.Frame()
	if err := tt.Click(app.tr.T("remotes.add_submit")); err != nil {
		t.Fatalf("click Add Remote for backup: %v", err)
	}
	waitUntil(t, tt, q, "backup remote added", func() bool {
		return !p.Loading && len(p.Remotes) == 2
	})

	// Select origin, rename + change URL in one save.
	if err := tt.Click("origin"); err != nil {
		t.Fatalf("select origin: %v", err)
	}
	tt.Frame()
	if app.remotesDlg.Selected != "origin" || app.remotesDlg.AddingNew {
		t.Fatalf("expected origin selected, state=%+v", app.remotesDlg)
	}
	app.remotesDlg.Name = "upstream"
	app.remotesDlg.URL = "https://example.invalid/upstream.git"
	tt.Frame()
	if err := tt.Click(app.tr.T("remotes.save")); err != nil {
		t.Fatalf("click Save Changes: %v", err)
	}
	waitUntil(t, tt, q, "origin renamed and URL updated", func() bool {
		if p.Loading {
			return false
		}
		rem := findRemote(p.Remotes, "upstream")
		return rem != nil && rem.URL == "https://example.invalid/upstream.git" && findRemote(p.Remotes, "origin") == nil
	})
	if app.remotesDlg.Selected != "upstream" {
		t.Fatalf("expected upstream selected after save, state=%+v", app.remotesDlg)
	}

	// Remove upstream through confirmation dialog.
	if err := tt.Click(app.tr.T("remotes.remove_btn") + " upstream"); err != nil {
		t.Fatalf("click remove upstream: %v", err)
	}
	tt.Frame()
	if !app.confirmDlg.Open || !strings.Contains(app.confirmDlg.CommandPreview, "upstream") {
		t.Fatalf("expected danger confirm for remote removal, dlg=%+v", app.confirmDlg)
	}
	if err := tt.Click(app.tr.T("dialog.confirm")); err != nil {
		t.Fatalf("confirm remote removal: %v", err)
	}
	waitUntil(t, tt, q, "upstream remote removed", func() bool {
		return !p.Loading && findRemote(p.Remotes, "upstream") == nil && len(p.Remotes) == 1
	})

	// Close, run extra frames, and reopen to verify element lifetime stability.
	if err := tt.Click(app.tr.T("dialog.close")); err != nil {
		t.Fatalf("close remotes dialog: %v", err)
	}
	tt.Frame()
	if app.remotesDlg.Open {
		t.Fatal("expected remotes dialog closed")
	}
	if err := tt.Click(app.tr.T("toolbar.remotes")); err != nil {
		t.Fatalf("reopen remotes dialog: %v", err)
	}
	tt.Frame()
	if !app.remotesDlg.Open || app.remotesDlg.Selected != "backup" {
		t.Fatalf("unexpected state on reopen: %+v", app.remotesDlg)
	}
}

func TestRemotesDialogEntryFromPushAndPalette(t *testing.T) {
	t.Parallel()
	app, tt, _ := newTestApp(t, i18n.LocaleEn)
	attachTestProject(app, "p-remotes-entry", "remotes-entry", "/tmp/remotes-entry", []jj.Revision{
		{ChangeID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", ChangeIDShort: "aa", CommitID: "1111111111111111111111111111111111111111", Description: "wip", CurrentWorkingCopy: true},
	})
	tt.Frame()

	// Open Push dialog and jump to Manage Remotes…
	if err := tt.Click(app.tr.T("toolbar.push")); err != nil {
		t.Fatalf("click Push: %v", err)
	}
	tt.Frame()
	if !app.pushDlg.Open {
		t.Fatalf("expected Push dialog open")
	}
	if err := tt.Click(app.tr.T("remotes.manage")); err != nil {
		t.Fatalf("click Manage Remotes in Push dialog: %v", err)
	}
	tt.Frame()
	if app.pushDlg.Open || !app.remotesDlg.Open {
		t.Fatalf("expected push closed and remotes open: push=%v remotes=%v", app.pushDlg.Open, app.remotesDlg.Open)
	}
	if err := tt.Click(app.tr.T("dialog.close")); err != nil {
		t.Fatalf("close remotes dialog: %v", err)
	}
	tt.Frame()

	// Open via Command Palette.
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyA)
	tt.Frame()
	if !app.cmdPaletteOpen {
		t.Fatal("Command Palette did not open")
	}
	tt.Type("Remote Repositories")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if app.cmdPaletteOpen || !app.remotesDlg.Open {
		t.Fatalf("expected Command Palette to open Remotes dialog: palette=%v remotes=%v", app.cmdPaletteOpen, app.remotesDlg.Open)
	}
}
