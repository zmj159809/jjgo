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
	dataRevSig := ensureSignal(&p.DataRevSig, 0)
	type reviewPanelState struct {
		errMsg           string
		eff              review.EffectiveStatus
		doneFiles        int
		totalFiles       int
		canEdit          bool
		hasRec           bool
		reviewedCommitID string
	}
	readEffAndRec := func() (review.EffectiveStatus, review.Record, bool) {
		_ = dataRevSig.Get()
		var rec review.Record
		var recPtr *review.Record
		hasRec := false
		if r, ok := p.ReviewStore.Get(rev.ChangeID); ok {
			rec = r
			recPtr = &rec
			hasRec = true
		}
		_, eff := review.Evaluate(rev, recPtr, a.cfg.SelfEmailAliases)
		return eff, rec, hasRec
	}
	readState := func() reviewPanelState {
		eff, rec, hasRec := readEffAndRec()
		doneFiles, totalFiles := p.ReviewStore.ReviewedFileCount(rev.ChangeID, p.Files)
		return reviewPanelState{
			errMsg:           p.ReviewStoreErr,
			eff:              eff,
			doneFiles:        doneFiles,
			totalFiles:       totalFiles,
			canEdit:          p.GitRefBackend != nil && !p.ReviewBusy,
			hasRec:           hasRec,
			reviewedCommitID: rec.ReviewedCommitID,
		}
	}
	readCanEdit := func() bool {
		_ = dataRevSig.Get()
		return p.GitRefBackend != nil && !p.ReviewBusy
	}

	ui.Column().Key("review-panel").Style(
		style.Width(style.Fill),
		style.Background(style.Palette.Surface),
		style.BorderWidth(1),
		style.Dynamic(func() style.Attr {
			t := c.Theme()
			eff, _, _ := readEffAndRec()
			return style.Of(
				style.Padding(t.Space(1.5)),
				style.Gap(t.Space(1)),
				style.BorderColor(a.reviewBorderColor(eff)),
				style.Radius(t.Radius),
			)
		}),
	).Children(func() {
		ui.DynamicOn(readState, func(st reviewPanelState) {
			// 1. 若审核存储异常则显示警告条。
			if st.errMsg != "" {
				ui.Row().Style(
					style.Width(style.Fill),
					style.Align(style.Center),
					style.Background(style.Palette.Background),
					style.BorderWidth(1),
					style.Dynamic(func() style.Attr {
						t := c.Theme()
						return style.Of(
							style.Padding(t.Space(1), t.Space(1.5)),
							style.Gap(t.Space(2)),
							style.BorderColor(a.currentTheme().SubtleBorder),
							style.Radius(t.Radius),
						)
					}),
				).Children(func() {
					uikit.Icon(icons.TriangleAlert()).Style(style.Width(13), style.Height(13), style.TextColor(style.Palette.Warning))
					uikit.Text(a.tr.Tf("review.store_error", st.errMsg)).Style(style.FontSize(12), style.TextColor(style.Palette.Warning), style.Grow(1), style.MinWidth(0))
				})
			}
			// 2. 渲染标题、状态徽章、进度、三态分段按钮与导出入口。
			a.renderReviewPanelHeader(p, &rev, st.eff, st.doneFiles, st.totalFiles, st.canEdit)
			// 3. 若审核记录已过期则渲染对比横幅。
			if st.eff == review.EffectiveStale && st.hasRec {
				rec := review.Record{ReviewedCommitID: st.reviewedCommitID}
				a.renderReviewStaleBanner(p, &rev, &rec)
			}
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(func() style.Color { return a.currentTheme().PanelDivider }))
		// 4. 渲染审核备注输入框与保存按钮（保持在 DynamicOn 外，避免状态更新打断输入焦点）。
		a.renderReviewNoteRow(p, &rev, readCanEdit)
	})
}

func (a *App) renderReviewPanelHeader(
	p *ProjectUIState,
	rev *jj.Revision,
	eff review.EffectiveStatus,
	doneFiles, totalFiles int,
	canEdit bool,
) {
	c := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Wrap(true),
		style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1.25)) }),
	).Children(func() {
		uikit.Icon(icons.ShieldCheck()).Style(style.Width(13), style.Height(13), style.TextColor(func() style.Color { return a.reviewStatusColor(eff) }))
		uikit.Text(a.tr.T("review.title")).Style(style.FontWeight(style.Bold), style.FontSize(12))
		a.renderReviewBadge("rev-panel-badge", eff)

		if totalFiles > 0 {
			uikit.Badge(a.tr.Tf("review.files_progress", doneFiles, totalFiles), uikit.BadgeOptions{
				Tone: uikit.BadgeNeutral,
			}).Key("rev-files-progress")
		}

		ui.Spacer()

		// 三态分段按钮：Unreviewed | Confirmed | Pending
		ui.Row().Key("rev-state-group").Style(
			style.Padding(2, 3),
			style.Gap(2),
			style.Align(style.Center),
			style.Background(style.Palette.Background),
			style.BorderWidth(1),
			style.Dynamic(func() style.Attr {
				t := c.Theme()
				return style.Of(
					style.BorderColor(a.currentTheme().SubtleBorder),
					style.Radius(t.Radius),
				)
			}),
		).Children(func() {
			stateBtn := func(key string, st review.Status, activeMatch review.EffectiveStatus, label string) {
				variant := uikit.ButtonGhost
				if eff == activeMatch {
					variant = uikit.ButtonToolbar
				}
				uikit.Button(label, variant).
					Key(key).
					Style(style.Dynamic(func() style.Attr {
						t := c.Theme()
						return style.Of(style.Padding(t.Space(0.25), t.Space(1.25)), style.Radius(t.Radius))
					})).
					Disabled(!canEdit).
					OnClick(func() {
						reviewer := a.currentReviewerIdentity(p)
						a.saveRevisionReview(p, *rev, func(store *review.Store, resolved jj.Revision) error {
							return store.SetStatus(resolved, st, reviewer)
						}, nil)
					})
			}
			stateBtn("rev-btn-unreviewed", review.StatusUnreviewed, review.EffectiveUnreviewed, a.tr.T("review.action.unreviewed"))
			stateBtn("rev-btn-pending", review.StatusPending, review.EffectivePending, a.tr.T("review.action.pending"))
			stateBtn("rev-btn-confirmed", review.StatusConfirmed, review.EffectiveConfirmed, a.tr.T("review.action.confirmed"))
		})

		uikit.Button("", uikit.ButtonGhost).
			Key("rev-export-md").
			Style(style.Width(24), style.Height(24), style.Padding(0), style.Align(style.Center), style.Justify(style.Center), style.Radius(4)).
			Label(a.tr.T("review.export_md")).
			Tooltip(a.tr.T("review.export_md")).
			Children(func() {
				uikit.Icon(icons.Copy()).Style(style.Width(12), style.Height(12), style.TextColor(style.Palette.TextMuted))
			}).
			OnClick(func() {
				md := review.ExportMarkdown(p.Name, p.Revisions, p.ReviewStore, a.cfg.SelfEmailAliases)
				c.WriteClipboard(md)
				msg := a.tr.T("toast.review_exported")
				p.ToastMsg = msg
				a.pushToast(uikit.ToastSuccess, msg)
			})
	})
}

func (a *App) renderReviewStaleBanner(p *ProjectUIState, rev *jj.Revision, recPtr *review.Record) {
	c := ui.Current()
	shortOld := recPtr.ReviewedCommitID
	if len(shortOld) > 8 {
		shortOld = shortOld[:8]
	}
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Background(style.Palette.Background),
		style.BorderWidth(1),
		style.Dynamic(func() style.Attr {
			t := c.Theme()
			return style.Of(
				style.Padding(t.Space(1), t.Space(1.5)),
				style.Gap(t.Space(2)),
				style.BorderColor(a.currentTheme().ReviewStale),
				style.Radius(t.Radius),
			)
		}),
	).Children(func() {
		uikit.Icon(icons.TriangleAlert()).Style(style.Width(13), style.Height(13), style.TextColor(func() style.Color { return a.currentTheme().ReviewStale }))
		uikit.Text(a.tr.Tf("review.stale_banner", shortOld)).Style(style.FontSize(12), style.TextColor(func() style.Color { return a.currentTheme().ReviewStale }), style.Grow(1), style.MinWidth(0))
		uikit.Button(a.tr.T("review.stale_compare"), uikit.ButtonOutline).
			Key("rev-stale-cmp").
			Style(style.Dynamic(func() style.Attr {
				t := c.Theme()
				return style.Padding(t.Space(0.5), t.Space(1.5))
			})).
			OnClick(func() {
				a.openCompare(p, recPtr.ReviewedCommitID, rev.CommitID)
			})
	})
}

func (a *App) renderReviewNoteRow(p *ProjectUIState, rev *jj.Revision, canEdit func() bool) {
	c := ui.Current()
	noteSig := ensureSignal(&p.reviewNoteTextSig, p.ReviewNoteText)
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Start),
		style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1.5)) }),
	).Children(func() {
		ui.Column().Key("rev-note-wrap").Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			uikit.TextArea(noteSig).
				Placeholder(a.tr.T("review.note_placeholder")).
				Lines(1, 3).
				Style(style.Width(style.Fill)).
				OnChange(func() {
					p.ReviewNoteText = noteSig.Peek()
					p.ReviewNoteDirty = true
				})
		})
		uikit.Button(a.tr.T("review.save_note"), uikit.ButtonSecondary).
			Key("rev-save-note").
			Style(style.Dynamic(func() style.Attr {
				t := c.Theme()
				return style.Padding(t.Space(0.5), t.Space(1.5))
			})).
			Disabled(func() bool { return !canEdit() }).
			OnClick(func() {
				note := noteSig.Peek()
				p.ReviewNoteText = note
				changeID := rev.ChangeID
				reviewer := a.currentReviewerIdentity(p)
				a.saveRevisionReview(p, *rev, func(store *review.Store, resolved jj.Revision) error {
					return store.SetNote(resolved, note, reviewer)
				}, func() {
					if p.ReviewNoteChangeID == changeID && p.ReviewNoteText == note {
						p.ReviewNoteDirty = false
						p.syncReviewNoteFromStore(p.selectedRevision())
						noteSig.Set(p.ReviewNoteText)
					}
				})
			})
	})
}

func (a *App) renderReviewBadge(key string, eff review.EffectiveStatus) {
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
	b := uikit.Badge(label, uikit.BadgeOptions{Tone: tone})
	if key != "" {
		b.Key(key)
	}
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
	t := a.currentTheme()
	switch eff {
	case review.EffectiveConfirmed:
		return t.ReviewConfirmed
	case review.EffectivePending:
		return t.ReviewPending
	case review.EffectiveStale:
		return t.ReviewStale
	default:
		return t.ReviewUnreviewed
	}
}

func (a *App) reviewBorderColor(eff review.EffectiveStatus) style.Color {
	t := a.currentTheme()
	if eff == review.EffectiveStale {
		return t.ReviewStale
	}
	return t.SubtleBorder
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
		author = fmt.Sprintf("%s <%s>", author, issue.Revision.AuthorEmail)
	}
	return fmt.Sprintf("%s  %s  %s", issue.Revision.DisplayChangeID(), summary, author)
}
