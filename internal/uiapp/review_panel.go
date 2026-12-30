package uiapp

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/review"
	"jjgo/internal/uikit"
)

func (a *App) renderReviewPanel(p *ProjectUIState, rev jj.Revision) {
	c := ui.Current()
	if review.IsSelf(rev, a.cfg.SelfEmailAliases) {
		return
	}
	t := c.Theme()
	reviewer := a.currentReviewerIdentity(p)
	canEdit := p.GitRefBackend != nil && !p.ReviewBusy
	var recPtr *review.Record
	if rec, ok := p.ReviewStore.Get(rev.ChangeID); ok {
		recPtr = &rec
	}
	_, eff := review.Evaluate(rev, recPtr, a.cfg.SelfEmailAliases)
	doneFiles, totalFiles := p.ReviewStore.ReviewedFileCount(rev.ChangeID, p.Files)

	// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(1.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(a.reviewBorderColor(eff)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("review-panel").Style(style.Width(style.Fill), style.Padding(t.Space(2)), style.Gap(t.Space(1.25)), style.Background(style.Palette.
		Surface), style.BorderWidth(1), style.BorderColor(a.reviewBorderColor(eff)), style.Radius(t.Radius)).Children(func() {
		// 1. 若审核存储异常则显示警告条。
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if p.ReviewStoreErr != "" {
			// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(1), t.Space(1.5)), style.Gap(t.Space(2)), style.Align(style.Center), style.Background(style.Palette.
				Background), style.BorderWidth(1), style.BorderColor(a.theme.SubtleBorder), style.Radius(t.Radius)).Children(func() {
				uikit.Icon(icons.TriangleAlert()).Size(13, 13).TextColor(style.Palette.Warning)
				uikit.Text(a.tr.Tf("review.store_error", p.ReviewStoreErr)).FontSize(12).TextColor(style.Palette.Warning).Grow(1).MinWidth(0)
			})
		}
		// 2. 渲染标题、状态徽章、进度、三态分段按钮与导出入口。
		a.renderReviewPanelHeader(p, &rev, eff, doneFiles, totalFiles, reviewer, canEdit)
		// 3. 若审核记录已过期则渲染对比横幅。
		if eff == review.EffectiveStale && recPtr != nil {
			a.renderReviewStaleBanner(p, &rev, recPtr)
		}
		// TODO(mygo 1.0): .Background(a.theme.PanelDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(a.theme.PanelDivider))
		// 4. 渲染审核备注输入框与保存按钮。
		a.renderReviewNoteRow(p, &rev, reviewer, canEdit)
	})
}

func (a *App) renderReviewPanelHeader(

	p *ProjectUIState,
	rev *jj.Revision,
	eff review.EffectiveStatus,
	doneFiles, totalFiles int,
	reviewer string,
	canEdit bool,
) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(1.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1.25)), style.Align(style.Center), style.Wrap(true)).Children(func() {
		uikit.Icon(icons.ShieldCheck()).Size(13, 13).TextColor(a.reviewStatusColor(eff))
		uikit.Text(a.tr.T("review.title")).Bold().FontSize(12)
		a.renderReviewBadge("rev-panel-badge", eff)

		if totalFiles > 0 {
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			uikit.Badge(c.Key("rev-files-progress"), a.tr.Tf("review.files_progress", doneFiles, totalFiles), uikit.BadgeOptions{
				Tone: uikit.BadgeNeutral,
			})
		}

		ui.Spacer()

		// 三态分段按钮：Unreviewed | Confirmed | Pending
		// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("rev-state-group").Style(style.Padding(2, 3), style.Gap(2), style.Align(style.Center), style.Background(style.Palette.
			Background), style.BorderWidth(1), style.BorderColor(a.theme.SubtleBorder), style.Radius(t.Radius)).Children(func() {
			stateBtn := func(key string, st review.Status, activeMatch review.EffectiveStatus, label string) {
				variant := uikit.ButtonGhost
				if eff == activeMatch {
					variant = uikit.ButtonToolbar
				}
				if uikit.Button(c.Key(key), label, variant).Padding(t.Space(0.25), t.Space(1.25)).Radius(t.Radius).Disabled(!canEdit).Clicked() {
					a.saveRevisionReview(p, *rev, func(store *review.Store, resolved jj.Revision) error {
						return store.SetStatus(resolved, st, reviewer)
					}, nil)
				}
			}
			stateBtn("rev-btn-unreviewed", review.StatusUnreviewed, review.EffectiveUnreviewed, a.tr.T("review.action.unreviewed"))
			stateBtn("rev-btn-pending", review.StatusPending, review.EffectivePending, a.tr.T("review.action.pending"))
			stateBtn("rev-btn-confirmed", review.StatusConfirmed, review.EffectiveConfirmed, a.tr.T("review.action.confirmed"))
		})

		if uikit.Button(c.Key("rev-export-md"), "", uikit.ButtonGhost).
			Size(24, 24).Padding(0).Center().Radius(4).
			Label(a.tr.T("review.export_md")).
			Tooltip(a.tr.T("review.export_md")).
			Children(func() { uikit.Icon(icons.Copy()).Size(12, 12).TextColor(style.Palette.TextMuted) }).
			Clicked() {
			md := review.ExportMarkdown(p.Name, p.Revisions, p.ReviewStore, a.cfg.SelfEmailAliases)
			c.WriteClipboard(md)
			msg := a.tr.T("toast.review_exported")
			p.ToastMsg = msg
			a.pushToast(uikit.ToastSuccess, msg)
		}
	})
}

func (a *App) renderReviewStaleBanner(p *ProjectUIState, rev *jj.Revision, recPtr *review.Record) {
	c := ui.Current()
	t := c.Theme()
	shortOld := recPtr.ReviewedCommitID
	if len(shortOld) > 8 {
		shortOld = shortOld[:8]
	}
	// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(a.theme.ReviewStale) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(1), t.Space(1.5)), style.Gap(t.Space(2)), style.Align(style.Center), style.Background(style.Palette.
		Background), style.BorderWidth(1), style.BorderColor(a.theme.ReviewStale), style.Radius(t.Radius)).Children(func() {
		uikit.Icon(icons.TriangleAlert()).Size(13, 13).TextColor(a.theme.ReviewStale)
		uikit.Text(a.tr.Tf("review.stale_banner", shortOld)).FontSize(12).TextColor(a.theme.ReviewStale).Grow(1).MinWidth(0)
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		if uikit.Button(c.Key("rev-stale-cmp"), a.tr.T("review.stale_compare"), uikit.ButtonOutline).
			Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
			a.openCompare(p, recPtr.ReviewedCommitID, rev.CommitID)
		}
	})
}

func (a *App) renderReviewNoteRow(p *ProjectUIState, rev *jj.Revision, reviewer string, canEdit bool) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1.5)), style.Align(style.Start)).Children(func() {
		ui.Column().Key("rev-note-wrap").Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			inp := uikit.TextBox(&p.ReviewNoteText, uikit.TextBoxOptions{Multiline: true}).
				Placeholder(a.tr.T("review.note_placeholder")).
				Lines(1, 3).
				FillWidth()
			if inp.Changed() {
				p.ReviewNoteDirty = true
			}
		})
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		if uikit.Button(c.Key("rev-save-note"), a.tr.T("review.save_note"), uikit.ButtonSecondary).
			Padding(t.Space(0.75), t.Space(1.75)).Disabled(!canEdit).Clicked() {
			note := p.ReviewNoteText
			changeID := rev.ChangeID
			a.saveRevisionReview(p, *rev, func(store *review.Store, resolved jj.Revision) error {
				return store.SetNote(resolved, note, reviewer)
			}, func() {
				if p.ReviewNoteChangeID == changeID && p.ReviewNoteText == note {
					p.ReviewNoteDirty = false
					p.syncReviewNoteFromStore(p.selectedRevision())
				}
			})
		}
	})
}

func (a *App) renderReviewBadge(key string, eff review.EffectiveStatus) {
	c := ui.Current()
	label := a.reviewStatusLabel(eff)
	tone := uikit.BadgeNeutral
	switch eff {
	case review.EffectiveConfirmed:
		tone = uikit.BadgeSuccess
	case review.EffectivePending:
		tone = uikit.BadgeWarning
	case review.EffectiveStale:
		tone = uikit.BadgeDanger
	}
	if key != "" {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		uikit.Badge(c.Key(key), label, uikit.BadgeOptions{Tone: tone})
		return
	}
	uikit.Badge(label, uikit.BadgeOptions{Tone: tone})
}

func (a *App) reviewStatusLabel(eff review.EffectiveStatus) string {
	switch eff {
	case review.EffectiveConfirmed:
		return a.tr.T("review.status.confirmed")
	case review.EffectivePending:
		return a.tr.T("review.status.pending")
	case review.EffectiveStale:
		return a.tr.T("review.status.stale")
	default:
		return a.tr.T("review.status.unreviewed")
	}
}

func (a *App) reviewStatusColor(eff review.EffectiveStatus) style.Color {
	switch eff {
	case review.EffectiveConfirmed:
		return a.theme.ReviewConfirmed
	case review.EffectivePending:
		return a.theme.ReviewPending
	case review.EffectiveStale:
		return a.theme.ReviewStale
	default:
		return a.theme.ReviewUnreviewed
	}
}

func (a *App) reviewBorderColor(eff review.EffectiveStatus) style.Color {
	if eff == review.EffectiveStale {
		return a.theme.ReviewStale
	}
	return a.theme.SubtleBorder
}

func formatAliasesCSV(aliases []string) string {
	var clean []string
	for _, s := range aliases {
		if t := strings.TrimSpace(s); t != "" {
			clean = append(clean, t)
		}
	}
	return strings.Join(clean, ", ")
}

func parseAliasesCSV(raw string) []string {
	var out []string
	seen := make(map[string]bool)
	for _, part := range strings.Split(raw, ",") {
		t := strings.TrimSpace(part)
		if t == "" {
			continue
		}
		low := strings.ToLower(t)
		if !seen[low] {
			seen[low] = true
			out = append(out, t)
		}
	}
	return out
}

func formatReviewIssueLine(issue review.MergeIssue) string {
	summary := issue.Revision.Summary()
	if summary == "" {
		summary = "(no description)"
	}
	author := issue.Revision.AuthorName
	if issue.Revision.AuthorEmail != "" {
		author = fmt.Sprintf("%s <%s>", issue.Revision.AuthorName, issue.Revision.AuthorEmail)
	}
	return fmt.Sprintf("%s — %s (%s)", issue.Revision.DisplayChangeID(), summary, author)
}
