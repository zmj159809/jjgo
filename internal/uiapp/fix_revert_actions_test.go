package uiapp

import (
	"strings"
	"testing"

	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestPromptFixAndRevertConfirmPreviews(t *testing.T) {
	t.Parallel()
	app, _, _ := newTestApp(t, i18n.LocaleEn)
	p := attachTestProject(app, "p-fr", "fr", t.TempDir(), nil)

	mutRev := jj.Revision{
		CommitID:    "1111111111111111111111111111111111111111",
		ChangeID:    "klmnopqrstuv",
		Description: "feat: format me",
	}
	immRev := jj.Revision{
		CommitID:    "2222222222222222222222222222222222222222",
		ChangeID:    "zyxwvutsrqpo",
		Description: "published commit",
		Immutable:   true,
	}

	app.promptFix(p, immRev)
	if app.confirmDlg.Open {
		t.Fatal("promptFix must not open for immutable commit")
	}

	app.promptFix(p, mutRev)
	if !app.confirmDlg.Open || !strings.Contains(app.confirmDlg.CommandPreview, "fix -s "+mutRev.CommitID) {
		t.Fatalf("unexpected fix confirm dialog: %+v", app.confirmDlg)
	}
	app.confirmDlg = ConfirmDialogState{}

	app.promptRevert(p, immRev)
	if !app.confirmDlg.Open || !strings.Contains(app.confirmDlg.CommandPreview, "revert -r "+immRev.CommitID+" -o @") {
		t.Fatalf("unexpected revert confirm dialog for immutable commit: %+v", app.confirmDlg)
	}
}
