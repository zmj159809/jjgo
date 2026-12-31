package uiapp

import (
	"fmt"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/theme"
	"jjgo/internal/workspace"
)

func TestDefaultSplitRatiosAndGraphMinWidth(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	p := newProjectUIState(&workspace.Project{ID: "p-defaults", Name: "demo", Path: t.TempDir()}, nil, editor.DiffSplit, ViewLog, "default")
	if p.RefsSplitRatio != 17 || p.LogSplitRatio != 51 || p.DetailSplitRatio != 48 {
		t.Fatalf("unexpected default split ratios: refs=%v log=%v detail=%v (want 17, 51, 48)",
			p.RefsSplitRatio, p.LogSplitRatio, p.DetailSplitRatio)
	}
	if p.SplitSignals.Refs.Peek() != 17 || p.SplitSignals.Log.Peek() != 51 || p.SplitSignals.Detail.Peek() != 48 {
		t.Fatalf("unexpected default split signals: refs=%v log=%v detail=%v (want 17, 51, 48)",
			p.SplitSignals.Refs.Peek(), p.SplitSignals.Log.Peek(), p.SplitSignals.Detail.Peek())
	}

	p.applySavedSplitRatios(map[string]float32{"refs": 22, "log": 58, "detail": 42})
	if p.RefsSplitRatio != 22 || p.LogSplitRatio != 58 || p.DetailSplitRatio != 42 {
		t.Fatalf("saved ratios did not override defaults: refs=%v log=%v detail=%v",
			p.RefsSplitRatio, p.LogSplitRatio, p.DetailSplitRatio)
	}

	if got := graphColumnWidth(nil); got != 68 {
		t.Fatalf("graphColumnWidth(nil) = %v, want 68", got)
	}
	if got := graphColumnWidth([]jj.GraphRow{{MaxCols: 1}}); got != 68 {
		t.Fatalf("graphColumnWidth(1 col) = %v, want 68", got)
	}
}

func TestOpsAndLogTableColumnWidthsAt1440(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)

	app, _ := newTestModel(t, i18n.LocaleEn)
	revs := []jj.Revision{
		{
			CommitID:           "c111111111111111111111111111111111111111",
			ChangeID:           "kpqrstuvwx",
			ChangeIDShort:      "kp",
			AuthorName:         "Alice Chen",
			AuthorTime:         "2026-12-31 09:30:00 +08:00",
			Description:        "feat: verify column widths",
			CurrentWorkingCopy: true,
		},
	}
	p := attachTestProject(app, "proj-cols", "demo", t.TempDir(), revs)
	p.Operations = []jj.Operation{
		{
			ID:          "1234567890abcdef",
			User:        "alice@example.com",
			Time:        "2026-12-31 09:30:00 +08:00",
			Description: "describe commit",
			Current:     true,
		},
	}
	p.SelectedOpID = p.Operations[0].ID

	checkCols := func(name string, view func(), wants map[string]float32) {
		t.Helper()
		tt := ui.NewTester(view, 1440, 820)
		defer tt.Close()
		defer assertCleanReactivity(t, tt)
		tt.Frame()
		for label, minW := range wants {
			r, ok := tt.Find(label)
			if !ok {
				t.Fatalf("%s: missing column header %q (texts=%v)", name, label, tt.Texts())
			}
			// Check the header slot width by finding the next column's X or verifying rect is present.
			t.Logf("%s col %q rect={X:%.1f Y:%.1f W:%.1f H:%.1f} target>=%.1f", name, label, r.X, r.Y, r.W, r.H, minW)
		}
	}

	// Verify rendered header spacing reflects the configured column widths.
	assertHeaderSpan := func(name string, view func(), ordered []struct {
		label string
		minW  float32
	}) {
		t.Helper()
		tt := ui.NewTester(view, 1440, 820)
		defer tt.Close()
		defer assertCleanReactivity(t, tt)
		tt.Frame()
		rects := make([]ui.Rect, len(ordered))
		for i, col := range ordered {
			r, ok := tt.Find(col.label)
			if !ok {
				t.Fatalf("%s: missing column header %q (texts=%v)", name, col.label, tt.Texts())
			}
			rects[i] = r
		}
		for i, col := range ordered {
			if col.minW <= 0 {
				continue
			}
			var span float32
			if i+1 < len(rects) {
				span = rects[i+1].X - rects[i].X
			} else {
				span = 1440 - rects[i].X
			}
			if span+1 < col.minW {
				t.Fatalf("%s: column %q width span=%.1f < %.1f (rect=%+v all=%+v)", name, col.label, span, col.minW, rects[i], rects)
			}
			t.Logf("%s: col %q span=%.1f (target>=%.1f)", name, col.label, span, col.minW)
		}
	}
	_ = checkCols

	assertHeaderSpan("ops", func() { app.renderOperationsView(p) }, []struct {
		label string
		minW  float32
	}{
		{app.tr.T("ops.col.id"), 108},
		{app.tr.T("ops.col.desc"), 0},
		{app.tr.T("ops.col.user"), 100},
		{app.tr.T("ops.col.time"), 132},
	})

	assertHeaderSpan("log", func() { app.renderLogView(p) }, []struct {
		label string
		minW  float32
	}{
		{app.tr.T("log.col.graph"), 68},
		{app.tr.T("log.col.change"), 74},
		{app.tr.T("log.col.summary"), 0},
		{app.tr.T("log.col.author"), 70},
		{app.tr.T("log.col.time"), 132},
	})
}

func TestPreviewHeaderSingleRowAndLightModeSegmentedContrast(t *testing.T) {
	t.Parallel()
	checkHeaderRow := func(t *testing.T, locale string, view ViewKind, file string, canRender bool, paneW float32) {
		t.Helper()
		filePatchText := fmt.Sprintf("diff --git a/%s b/%s\n--- a/%s\n+++ b/%s\n@@ -1,2 +1,3 @@\n # Demo\n-old line\n+new line\n+extra line\n", file, file, file, file)
		filePatches, err := editor.ParsePatch(filePatchText)
		if err != nil || len(filePatches) == 0 {
			t.Fatalf("parse patch for %s: err=%v len=%d", file, err, len(filePatches))
		}
		app, _ := newTestModel(t, locale)
		revs := []jj.Revision{
			{CommitID: "wc111", ChangeID: "kk111", Parents: []string{"par000"}, CurrentWorkingCopy: true},
		}
		p := attachTestProject(app, "proj-hdr", "demo", t.TempDir(), revs)
		p.OpID = "op1"
		p.WorkingCopy = &revs[0]
		p.WCSelectedFile = file
		p.CompareFromRev = "par000"
		p.CompareToRev = "wc111"
		p.CompareSelectedFile = file
		p.DiffResult = &jj.DiffResult{Patch: filePatchText}
		p.DiffState.SetPatch(filePatches[0])
		p.DiffAnnotations.source = diffAnnotationSource{opID: "op1", afterRev: "wc111", patch: filePatches[0]}
		isRange := view == ViewCompare
		p.setActiveViewValue(view)

		tt := ui.NewTester(func() {
			ui.DynamicOn(p.DataRevSig.Get, func(_ uint64) {
				app.renderPreviewHeaderEx(p, "par000", "wc111", file, isRange, PreviewDiff, canRender, false, false)
			})
		}, paneW, 140)
		defer tt.Close()
		defer assertCleanReactivity(t, tt)
		tt.Frame()

		labels := []string{
			file,
			app.tr.T("diff.prev_hunk"),
			app.tr.T("diff.next_hunk"),
			app.tr.T("diff.blame"),
			app.tr.T("diff.ignore_whitespace"),
			app.tr.T("diff.layout.split"),
			app.tr.T("diff.layout.unified"),
			app.tr.T("diff.open_external"),
			app.tr.T("preview.open_external"),
			app.tr.T("diff.popout"),
		}
		if canRender {
			labels = append(labels,
				app.tr.T("preview.mode.diff"),
				app.tr.T("preview.mode.render"),
				app.tr.T("preview.mode.side_by_side"),
			)
		}
		if !isRange {
			labels = append(labels, app.tr.T("partial.open"))
		}

		var minCY, maxCY float32
		first := true
		for _, lbl := range labels {
			r, ok := tt.Find(lbl)
			if !ok {
				t.Fatalf("locale=%s view=%v file=%s paneW=%.0f missing header item %q (texts=%v)", locale, view, file, paneW, lbl, tt.Texts())
			}
			cy := r.Y + r.H*0.5
			if first || cy < minCY {
				minCY = cy
				first = false
			}
			if cy > maxCY {
				maxCY = cy
			}
			t.Logf("locale=%s view=%v file=%s item %q rect={X:%.1f Y:%.1f W:%.1f H:%.1f} cy=%.1f", locale, view, file, lbl, r.X, r.Y, r.W, r.H, cy)
		}
		if math.Abs(float64(maxCY-minCY)) > 4 {
			t.Fatalf("locale=%s view=%v file=%s paneW=%.0f header wrapped across rows: minCY=%.1f maxCY=%.1f", locale, view, file, paneW, minCY, maxCY)
		}
	}

	// Approximate right diff pane widths at 1440px (WCSplitRatio=38 -> ~868px, CompareSplitRatio=34 -> ~926px).
	// Matches docs_assets_test.go files: Working Copy edits hello.txt; Compare includes docs/workflow.md.
	for _, tc := range []struct {
		name      string
		locale    string
		view      ViewKind
		file      string
		canRender bool
		paneW     float32
	}{
		{"en-wc", i18n.LocaleEn, ViewWorkingCopy, "hello.txt", false, 868},
		{"zh-wc", i18n.LocaleZhHans, ViewWorkingCopy, "hello.txt", false, 868},
		{"en-compare", i18n.LocaleEn, ViewCompare, "docs/workflow.md", true, 926},
		{"zh-compare", i18n.LocaleZhHans, ViewCompare, "docs/workflow.md", true, 926},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ui.TakeTurn(t)
			checkHeaderRow(t, tc.locale, tc.view, tc.file, tc.canRender, tc.paneW)
		})
	}

	t.Run("light-mode-split-unified-contrast", func(t *testing.T) {
		ui.TakeTurn(t)
		for _, themeID := range []string{theme.ThemeJetBrainsLight, theme.ThemeLiquidGlassLight} {
			app, _ := newTestModel(t, i18n.LocaleEn)
			app.cfg.ThemeID = themeID
			app.syncThemeConfig()
			app.theme = theme.Resolve(themeID, false)

			p := attachTestProject(app, "proj-contrast-"+themeID, "demo", t.TempDir(), nil)
			p.DiffLayout = editor.DiffSplit

			tt := ui.NewTester(func() {
				ui.DynamicOn(p.DataRevSig.Get, func(_ uint64) {
					app.renderPreviewHeaderEx(p, "par000", "wc111", "main.go", true, PreviewDiff, false, false, true)
				})
			}, 900, 120)
			tt.SetDark(false)
			tt.Frame()

			splitRect, ok := tt.Find(app.tr.T("diff.layout.split"))
			if !ok {
				tt.Close()
				t.Fatalf("theme=%s missing Split button", themeID)
			}
			unifiedRect, ok := tt.Find(app.tr.T("diff.layout.unified"))
			if !ok {
				tt.Close()
				t.Fatalf("theme=%s missing Unified button", themeID)
			}

			imgSplit := cloneImage(tt.Image())
			scale := float64(imgSplit.Bounds().Dx()) / 900.0
			// Compare active Split border edge pixel vs inactive Unified edge pixel (at actual image scale).
			sx := int(math.Round(float64(splitRect.X+0.5) * scale))
			sy := int(math.Round(float64(splitRect.Y+splitRect.H*0.5) * scale))
			ux := int(math.Round(float64(unifiedRect.X+0.5) * scale))
			uy := int(math.Round(float64(unifiedRect.Y+unifiedRect.H*0.5) * scale))
			splitPx := imgSplit.At(sx, sy)
			unifiedPx := imgSplit.At(ux, uy)
			sr, sg, sb, _ := splitPx.RGBA()
			ur, ug, ub, _ := unifiedPx.RGBA()
			diffSum := math.Abs(float64(int(sr>>8)-int(ur>>8))) +
				math.Abs(float64(int(sg>>8)-int(ug>>8))) +
				math.Abs(float64(int(sb>>8)-int(ub>>8)))
			if diffSum < 40 {
				tt.Close()
				t.Fatalf("theme=%s light-mode Split vs Unified edge contrast too low: split=%v unified=%v (L1=%.1f, scale=%.2f)", themeID, splitPx, unifiedPx, diffSum, scale)
			}

			if err := tt.Click(app.tr.T("diff.layout.unified")); err != nil {
				tt.Close()
				t.Fatalf("theme=%s click Unified: %v", themeID, err)
			}
			tt.Frame()
			imgUnified := cloneImage(tt.Image())
			if !rectPixelsDiffer(imgSplit, imgUnified, splitRect, 900) {
				tt.Close()
				t.Fatalf("theme=%s Split button pixels did not update when switching to Unified", themeID)
			}
			if !rectPixelsDiffer(imgSplit, imgUnified, unifiedRect, 900) {
				tt.Close()
				t.Fatalf("theme=%s Unified button pixels did not update when becoming active", themeID)
			}
			assertCleanReactivity(t, tt)
			tt.Close()
		}
	})
}
