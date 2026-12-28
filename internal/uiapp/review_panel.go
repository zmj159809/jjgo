package uiapp

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/jj"
	"jjgo/internal/review"
)

func (a *App) renderReviewPanel(c *ui.Context, p *ProjectUIState, rev jj.Revision) {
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

	ui.Column(c).Key("review-panel").FillWidth().Padding(t.Space(2)).Gap(t.Space(1.25)).
		Background(t.Surface).Border(1, a.reviewBorderColor(eff)).Radius(t.Radius).Children(func() {
		// 1. 若审核存储异常则显示警告条。
		if p.ReviewStoreErr != "" {
			ui.Row(c).FillWidth().Padding(t.Space(1), t.Space(1.5)).Gap(t.Space(2)).AlignItems(ui.Center).
				Background(t.Background).Border(1, a.theme.SubtleBorder).Radius(t.Radius).Children(func() {
				components.Icon(c, lucide.TriangleAlert()).Size(13, 13).TextColor(t.Warning)
				components.Text(c, a.tr.Tf("review.store_error", p.ReviewStoreErr)).FontSize(12).TextColor(t.Warning).Grow(1).MinWidth(0)
			})
		}
		// 2. 渲染标题、状态徽章、进度、三态分段按钮与导出入口。
		a.renderReviewPanelHeader(c, p, &rev, eff, doneFiles, totalFiles, reviewer, canEdit)
		// 3. 若审核记录已过期则渲染对比横幅。
		if eff == review.EffectiveStale && recPtr != nil {
			a.renderReviewStaleBanner(c, p, &rev, recPtr)
		}
		ui.Box(c).FillWidth().Height(1).Background(a.theme.PanelDivider)
		// 4. 渲染审核备注输入框与保存按钮。
		a.renderReviewNoteRow(c, p, &rev, reviewer, canEdit)
	})
}

func (a *App) renderReviewPanelHeader(
	c *ui.Context,
	p *ProjectUIState,
	rev *jj.Revision,
	eff review.EffectiveStatus,
	doneFiles, totalFiles int,
	reviewer string,
	canEdit bool,
) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(t.Space(1.25)).AlignItems(ui.Center).Wrap().Children(func() {
		components.Icon(c, lucide.ShieldCheck()).Size(13, 13).TextColor(a.reviewStatusColor(eff))
		components.Text(c, a.tr.T("review.title")).Bold().FontSize(12)
		a.renderReviewBadge(c, "rev-panel-badge", eff)

		if totalFiles > 0 {
			components.Badge(c.Key("rev-files-progress"), a.tr.Tf("review.files_progress", doneFiles, totalFiles), components.BadgeOptions{
				Tone: components.BadgeNeutral,
			})
		}

		ui.Spacer(c)

		// 三态分段按钮：Unreviewed | Confirmed | Pending
		ui.Row(c.Key("rev-state-group")).Padding(2, 3).Gap(2).AlignItems(ui.Center).
			Background(t.Background).Border(1, a.theme.SubtleBorder).Radius(t.Radius).Children(func() {
			stateBtn := func(key string, st review.Status, activeMatch review.EffectiveStatus, label string) {
				variant := components.ButtonGhost
				if eff == activeMatch {
					variant = components.ButtonToolbar
				}
				if components.Button(c.Key(key), label, variant).Padding(t.Space(0.25), t.Space(1.25)).Radius(t.Radius).Disabled(!canEdit).Clicked() {
					a.saveRevisionReview(p, *rev, func(store *review.Store, resolved jj.Revision) error {
						return store.SetStatus(resolved, st, reviewer)
					}, nil)
				}
			}
			stateBtn("rev-btn-unreviewed", review.StatusUnreviewed, review.EffectiveUnreviewed, a.tr.T("review.action.unreviewed"))
			stateBtn("rev-btn-pending", review.StatusPending, review.EffectivePending, a.tr.T("review.action.pending"))
			stateBtn("rev-btn-confirmed", review.StatusConfirmed, review.EffectiveConfirmed, a.tr.T("review.action.confirmed"))
		})

		if components.Button(c.Key("rev-export-md"), "", components.ButtonGhost).
			Size(24, 24).Padding(0).Center().Radius(4).
			Label(a.tr.T("review.export_md")).
			Tooltip(a.tr.T("review.export_md")).
			Children(func() { components.Icon(c, lucide.Copy()).Size(12, 12).TextColor(t.TextMuted) }).
			Clicked() {
			md := review.ExportMarkdown(p.Name, p.Revisions, p.ReviewStore, a.cfg.SelfEmailAliases)
			c.WriteClipboard(md)
			msg := a.tr.T("toast.review_exported")
			p.ToastMsg = msg
			a.pushToast(components.ToastSuccess, msg)
		}
	})
}

func (a *App) renderReviewStaleBanner(c *ui.Context, p *ProjectUIState, rev *jj.Revision, recPtr *review.Record) {
	t := c.Theme()
	shortOld := recPtr.ReviewedCommitID
	if len(shortOld) > 8 {
		shortOld = shortOld[:8]
	}
	ui.Row(c).FillWidth().Padding(t.Space(1), t.Space(1.5)).Gap(t.Space(2)).AlignItems(ui.Center).
		Background(t.Background).Border(1, a.theme.ReviewStale).Radius(t.Radius).Children(func() {
		components.Icon(c, lucide.TriangleAlert()).Size(13, 13).TextColor(a.theme.ReviewStale)
		components.Text(c, a.tr.Tf("review.stale_banner", shortOld)).FontSize(12).TextColor(a.theme.ReviewStale).Grow(1).MinWidth(0)
		if components.Button(c.Key("rev-stale-cmp"), a.tr.T("review.stale_compare"), components.ButtonOutline).
			Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
			a.openCompare(p, recPtr.ReviewedCommitID, rev.CommitID)
		}
	})
}

func (a *App) renderReviewNoteRow(c *ui.Context, p *ProjectUIState, rev *jj.Revision, reviewer string, canEdit bool) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Key("rev-note-wrap").Grow(1).MinWidth(0).Children(func() {
			inp := components.TextBox(c, &p.ReviewNoteText, components.TextBoxOptions{Multiline: true}).
				Placeholder(a.tr.T("review.note_placeholder")).
				Lines(1, 3).
				FillWidth()
			if inp.Changed() {
				p.ReviewNoteDirty = true
			}
		})
		if components.Button(c.Key("rev-save-note"), a.tr.T("review.save_note"), components.ButtonSecondary).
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

func (a *App) renderReviewBadge(c *ui.Context, key string, eff review.EffectiveStatus) {
	label := a.reviewStatusLabel(eff)
	tone := components.BadgeNeutral
	switch eff {
	case review.EffectiveConfirmed:
		tone = components.BadgeSuccess
	case review.EffectivePending:
		tone = components.BadgeWarning
	case review.EffectiveStale:
		tone = components.BadgeDanger
	}
	if key != "" {
		components.Badge(c.Key(key), label, components.BadgeOptions{Tone: tone})
		return
	}
	components.Badge(c, label, components.BadgeOptions{Tone: tone})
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

func (a *App) reviewStatusColor(eff review.EffectiveStatus) ui.Color {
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

func (a *App) reviewBorderColor(eff review.EffectiveStatus) ui.Color {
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
