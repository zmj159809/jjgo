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

	ui.Column(c).Key("review-panel").FillWidth().Padding(t.Space(2)).Gap(t.Space(1.5)).
		Background(t.Surface).Border(1, a.reviewBorderColor(eff, t)).Radius(t.Radius).Children(func() {
		if p.ReviewStoreErr != "" {
			ui.Row(c).FillWidth().Padding(t.Space(1), t.Space(1.5)).Gap(t.Space(2)).AlignItems(ui.Center).
				Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
				components.Icon(c, lucide.TriangleAlert()).Size(13, 13).TextColor(t.Warning)
				components.Text(c, a.tr.Tf("review.store_error", p.ReviewStoreErr)).FontSize(12).TextColor(t.Warning).Grow(1).MinWidth(0)
			})
		}
		ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Wrap().Children(func() {
			components.Icon(c, lucide.ShieldCheck()).Size(14, 14).TextColor(a.reviewStatusColor(eff))
			components.Text(c, a.tr.T("review.title")).Bold().FontSize(12)
			a.renderReviewBadge(c, "rev-panel-badge", eff)

			if totalFiles > 0 {
				components.Badge(c.Key("rev-files-progress"), a.tr.Tf("review.files_progress", doneFiles, totalFiles), components.BadgeOptions{
					Tone: components.BadgeNeutral,
				})
			}

			ui.Spacer(c)

			// 3-state buttons: Unreviewed | Confirmed | Pending
			stateBtn := func(key string, st review.Status, activeMatch review.EffectiveStatus, label string) {
				variant := components.ButtonOutline
				if eff == activeMatch {
					variant = components.ButtonSecondary
				}
				if components.Button(c.Key(key), label, variant).Padding(t.Space(0.5), t.Space(1.5)).Disabled(!canEdit).Clicked() {
					a.saveReview(p, func(store *review.Store) error {
						return store.SetStatus(rev, st, reviewer)
					}, nil)
				}
			}
			stateBtn("rev-btn-unreviewed", review.StatusUnreviewed, review.EffectiveUnreviewed, a.tr.T("review.action.unreviewed"))
			stateBtn("rev-btn-confirmed", review.StatusConfirmed, review.EffectiveConfirmed, a.tr.T("review.action.confirmed"))
			stateBtn("rev-btn-pending", review.StatusPending, review.EffectivePending, a.tr.T("review.action.pending"))

			if components.Button(c.Key("rev-export-md"), a.tr.T("review.export_md"), components.ButtonGhost).
				Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
				md := review.ExportMarkdown(p.Name, p.Revisions, p.ReviewStore, a.cfg.SelfEmailAliases)
				c.WriteClipboard(md)
				p.ToastMsg = a.tr.T("toast.review_exported")
			}
		})

		if eff == review.EffectiveStale && recPtr != nil {
			shortOld := recPtr.ReviewedCommitID
			if len(shortOld) > 8 {
				shortOld = shortOld[:8]
			}
			ui.Row(c).FillWidth().Padding(t.Space(1), t.Space(1.5)).Gap(t.Space(2)).AlignItems(ui.Center).
				Background(a.theme.ConsoleBg).Border(1, a.theme.ReviewStale).Radius(t.Radius).Children(func() {
				components.Icon(c, lucide.TriangleAlert()).Size(13, 13).TextColor(a.theme.ReviewStale)
				components.Text(c, a.tr.Tf("review.stale_banner", shortOld)).FontSize(12).TextColor(a.theme.ReviewStale).Grow(1).MinWidth(0)
				if components.Button(c.Key("rev-stale-cmp"), a.tr.T("review.stale_compare"), components.ButtonOutline).
					Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
					a.openCompare(p, recPtr.ReviewedCommitID, rev.CommitID)
				}
			})
		}

		ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Key("rev-note-wrap").Grow(1).MinWidth(0).Children(func() {
				inp := components.TextBox(c, &p.ReviewNoteText, components.TextBoxOptions{Multiline: true}).
					Placeholder(a.tr.T("review.note_placeholder")).
					Lines(2, 3).
					FillWidth()
				if inp.Changed() {
					p.ReviewNoteDirty = true
				}
			})
			if components.Button(c.Key("rev-save-note"), a.tr.T("review.save_note"), components.ButtonSecondary).
				Padding(t.Space(1), t.Space(2)).Disabled(!canEdit).Clicked() {
				note := p.ReviewNoteText
				a.saveReview(p, func(store *review.Store) error {
					return store.SetNote(rev, note, reviewer)
				}, func() {
					if p.ReviewNoteChangeID == rev.ChangeID && p.ReviewNoteText == note {
						p.ReviewNoteDirty = false
						p.syncReviewNoteFromStore(p.selectedRevision())
					}
				})
			}
		})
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

func (a *App) reviewBorderColor(eff review.EffectiveStatus, t *ui.Theme) ui.Color {
	if eff == review.EffectiveStale {
		return a.theme.ReviewStale
	}
	return t.Border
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
