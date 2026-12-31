package uiapp

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"jjgo/internal/i18n"
)

func TestHistoryViewsFromLogMenus_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(createRealTestRepo(t))
	waitUntil(t, tt, q, "changed file in log", func() bool {
		project := app.activeProject()
		return project != nil && !project.Loading && tt.HasText("hello.txt")
	})

	if err := tt.RightClick("hello.txt"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("File History"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "file history and diff", func() bool {
		detail := app.historyDlg.detail
		return tt.HasText("File History") && tt.HasText("File Blame") &&
			detail != nil && !detail.loading && len(detail.diff.Hunks()) > 0
	})
	if err := tt.Click("File Blame"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "complete file attribution", func() bool {
		return tt.HasText("line1") && tt.HasText("line2 modified") && tt.HasText("UI Tester")
	})
	if err := tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	if app.historyDlg.open {
		t.Fatal("file history dialog did not close")
	}

	// 通过日志行徽章定位，避免 RightClick 命中右侧详情面板中同名的描述文本。
	if badgeRect, ok := tt.Find(app.tr.T("badge.working_copy")); ok {
		tt.RightClickAt(ui.Point{X: badgeRect.X + 4, Y: badgeRect.Y + badgeRect.H/2})
	} else if err := tt.RightClick("wip: edit hello"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Compare and History", "Change Evolution"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "evolution interdiff", func() bool {
		detail := app.historyDlg.detail
		return tt.HasText("Change Evolution") && tt.HasText("Compare with") &&
			detail != nil && !detail.loading && len(detail.diff.Hunks()) > 0
	})
	if err := tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Working Copy"); err != nil {
		t.Fatal(err)
	}
	if err := tt.RightClick("hello.txt"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("File Blame"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "working copy attribution", func() bool {
		return app.historyDlg.open && !app.historyDlg.loading && tt.HasText("line1") && tt.HasText("line2 modified")
	})
	if app.historyDlg.row < 0 {
		t.Fatal("file history did not select the attributed revision")
	}
	if err := tt.Click("File Diff"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "switch from direct attribution to diff", func() bool {
		detail := app.historyDlg.detail
		return detail != nil && !detail.loading && len(detail.diff.Hunks()) > 0
	})
}
