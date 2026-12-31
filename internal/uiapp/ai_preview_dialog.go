package uiapp

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/ai"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/uikit"
)

func formatAIDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d >= time.Minute {
		return fmt.Sprintf("%dm%ds", int(d/time.Minute), int(d.Seconds())%60)
	}
	secs := d.Seconds()
	if secs < 0.1 {
		secs = 0.1
	}
	return fmt.Sprintf("%.1fs", secs)
}

func countPartialSelection(changes []jj.PartialChange) (hunks, lines int, hasLineLevel bool) {
	for _, ch := range changes {
		sel, _ := jj.PartialChangeChunkCounts(ch)
		hunks += sel
		for i, hunk := range ch.Patch.Hunks {
			hunkFull := i < len(ch.Selected) && ch.Selected[i]
			hasFlags := i < len(ch.SelectedLines) && len(ch.SelectedLines[i]) == len(hunk.Lines)
			if hunkFull {
				for _, line := range hunk.Lines {
					if strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-") {
						lines++
					}
				}
				continue
			}
			if !hasFlags {
				continue
			}
			anyOn, anyOff := false, false
			for j, line := range hunk.Lines {
				if !strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "-") {
					continue
				}
				if ch.SelectedLines[i][j] {
					lines++
					anyOn = true
				} else {
					anyOff = true
				}
			}
			if anyOn && anyOff {
				hasLineLevel = true
			}
		}
	}
	return hunks, lines, hasLineLevel
}

func (a *App) formatWCAIScopeLabel(p *ProjectUIState) (label string, isSubset, isInvalid, isEmpty bool) {
	if p == nil || p.WorkingCopy == nil {
		return "", false, false, true
	}
	if len(p.WCFiles) == 0 {
		return a.tr.T("ai.scope.empty"), false, false, true
	}
	if p.WCSelectionMode == WCSelectionInvalidated {
		return a.tr.T("ai.scope.invalidated"), false, true, false
	}
	sel := a.wcSelectionSummary(p)
	if p.WCSelectionMode == WCSelectionAll || len(sel.fullPaths)+len(sel.partialChanges) == 0 {
		return a.tr.TfCount("ai.scope.all", len(p.WCFiles)), false, false, false
	}
	if len(sel.fullPaths) > 0 && len(sel.partialChanges) > 0 {
		return a.tr.Tf("ai.scope.mixed", len(sel.fullPaths), len(sel.partialChanges)), true, false, false
	}
	if len(sel.fullPaths) > 0 {
		return a.tr.TfCount("ai.scope.files", len(sel.fullPaths)), true, false, false
	}
	selHunks, selLines, hasLineLevel := countPartialSelection(sel.partialChanges)
	if hasLineLevel && selLines > 0 {
		return a.tr.TfCount("ai.scope.lines", selLines), true, false, false
	}
	return a.tr.TfCount("ai.scope.hunks", selHunks), true, false, false
}

func (a *App) aiStaleBannerText(reason string) string {
	switch reason {
	case "selection_invalidated":
		return a.tr.T("ai.scope.invalidated")
	case "target_changed":
		return a.tr.T("ai.scope.stale_target_changed")
	case "scope_changed":
		return a.tr.T("ai.scope.scope_changed")
	case "config_changed":
		return a.tr.T("ai.preview.stale_notice")
	default:
		return a.tr.T("ai.scope.stale_draft")
	}
}

func (a *App) aiPreviewStaleText(reason string) string {
	switch reason {
	case "selection_invalidated":
		return a.tr.T("ai.scope.invalidated")
	case "target_changed":
		return a.tr.T("ai.scope.stale_target_changed")
	case "scope_changed":
		return a.tr.T("ai.scope.scope_changed")
	default:
		return a.tr.T("ai.preview.stale_notice")
	}
}

func (a *App) aiPreviewScopeText(snap aiPreviewState) string {
	if snap.TargetKind == aiTargetDescribeDialog {
		target := snap.ChangeID
		if target == "" {
			target = snap.CommitID
		}
		return a.tr.Tf("ai.scope.describe_target", target)
	}
	if p := a.projects[snap.ProjectID]; p != nil {
		label, _, _, _ := a.formatWCAIScopeLabel(p)
		if label != "" {
			return label
		}
	}
	if snap.ScopeMode == jj.ChangeScopeSubset {
		return a.tr.TfCount("ai.scope.files", snap.Request.Stats.TotalFiles)
	}
	return a.tr.TfCount("ai.scope.all", snap.Request.Stats.TotalFiles)
}

func (a *App) aiOmitReasonText(reason string) string {
	switch reason {
	case "subset_scope":
		return a.tr.T("ai.stats.existing_omitted_subset")
	case ai.SkipReasonSensitive:
		return a.tr.T("ai.stats.reason.sensitive")
	case ai.SkipReasonBinary:
		return a.tr.T("ai.stats.reason.binary")
	case ai.SkipReasonLockfile:
		return a.tr.T("ai.stats.reason.lockfile")
	case ai.SkipReasonGenerated:
		return a.tr.T("ai.stats.reason.generated")
	case ai.SkipReasonPrivacyOmitted, ai.SkipReasonPrivacyDegraded:
		return a.tr.T("ai.stats.reason.unverifiable")
	default:
		return reason
	}
}

func (a *App) describeTargetChanged(p *ProjectUIState, commitID, changeID string) bool {
	if p == nil || commitID == "" {
		return false
	}
	if p.findRevisionByCommitID(commitID) != nil {
		return false
	}
	if p.WorkingCopy != nil && p.WorkingCopy.CommitID == commitID {
		return false
	}
	if changeID != "" {
		for i := range p.Revisions {
			r := &p.Revisions[i]
			if r.CommitID != commitID && (r.DisplayChangeID() == changeID || r.ChangeID == changeID) {
				return true
			}
		}
		if p.WorkingCopy != nil && p.WorkingCopy.CommitID != commitID &&
			(p.WorkingCopy.DisplayChangeID() == changeID || p.WorkingCopy.ChangeID == changeID) {
			return true
		}
	}
	return false
}

func (a *App) aiCanOpenSettingsForError(st *aiDraftState) bool {
	if !a.cfg.EffectiveAI().Enabled {
		return true
	}
	if st == nil || st.ErrorKind == nil {
		return false
	}
	msg := st.ErrorText
	return msg == a.tr.T("ai.err.disabled") ||
		msg == a.tr.T("ai.err.invalid_config") ||
		msg == a.tr.T("ai.err.missing_api_key") ||
		msg == a.tr.T("ai.err.invalid_api_key") ||
		msg == a.tr.T("ai.err.target_mismatch") ||
		msg == a.tr.T("ai.err.cred_locked") ||
		msg == a.tr.T("ai.err.cred_unavailable") ||
		msg == a.tr.T("ai.err.cred_corrupted")
}

func (a *App) renderAIStatsChips(stats ai.PrepStats, showDetails bool) {
	c := ui.Current()
	skipped := stats.SkippedTotal()
	redacted := stats.RedactedCount + stats.PrivateKeyLinesRemoved
	omittedPatch := stats.OmittedPatchBudgetFiles + stats.OmittedPatchLimitFiles
	privacyOmitted := stats.OmittedPrivacyFiles + stats.DegradedPrivacyFiles
	hasAny := skipped > 0 || redacted > 0 || stats.TruncatedPatchFiles > 0 ||
		omittedPatch > 0 || stats.OmittedSummaryFiles > 0 || privacyOmitted > 0 ||
		stats.ExistingDescriptionOmittedReason != "" || stats.RecentSubjectsOmittedReason != ""
	if !hasAny {
		return
	}
	ui.Row().Style(
		s.Wrap(true),
		s.Align(s.Center),
		s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) }),
	).Children(func() {
		if skipped > 0 {
			uikit.Badge(a.tr.Tf("ai.stats.skipped", skipped), uikit.BadgeOptions{Tone: uikit.BadgeNeutral})
		}
		if redacted > 0 {
			uikit.Badge(a.tr.Tf("ai.stats.redacted", redacted), uikit.BadgeOptions{Tone: uikit.BadgeWarning})
		}
		if stats.TruncatedPatchFiles > 0 {
			uikit.Badge(a.tr.Tf("ai.stats.truncated", stats.TruncatedPatchFiles), uikit.BadgeOptions{Tone: uikit.BadgeWarning})
		}
		if omittedPatch > 0 {
			uikit.Badge(a.tr.Tf("ai.stats.omitted_patch", omittedPatch), uikit.BadgeOptions{Tone: uikit.BadgeNeutral})
		}
		if stats.OmittedSummaryFiles > 0 {
			uikit.Badge(a.tr.Tf("ai.stats.omitted_summary", stats.OmittedSummaryFiles), uikit.BadgeOptions{Tone: uikit.BadgeNeutral})
		}
		if privacyOmitted > 0 {
			uikit.Badge(fmt.Sprintf("%s %d", a.tr.T("ai.stats.reason.unverifiable"), privacyOmitted), uikit.BadgeOptions{Tone: uikit.BadgeWarning})
		}
		if showDetails {
			if stats.SkippedSensitiveFiles > 0 {
				uikit.Badge(fmt.Sprintf("%s %d", a.tr.T("ai.stats.reason.sensitive"), stats.SkippedSensitiveFiles), uikit.BadgeOptions{Tone: uikit.BadgeWarning})
			}
			if stats.SkippedBinaryFiles > 0 {
				uikit.Badge(fmt.Sprintf("%s %d", a.tr.T("ai.stats.reason.binary"), stats.SkippedBinaryFiles), uikit.BadgeOptions{Tone: uikit.BadgeNeutral})
			}
			if stats.SkippedLockFiles > 0 {
				uikit.Badge(fmt.Sprintf("%s %d", a.tr.T("ai.stats.reason.lockfile"), stats.SkippedLockFiles), uikit.BadgeOptions{Tone: uikit.BadgeNeutral})
			}
			if stats.SkippedGeneratedFiles > 0 {
				uikit.Badge(fmt.Sprintf("%s %d", a.tr.T("ai.stats.reason.generated"), stats.SkippedGeneratedFiles), uikit.BadgeOptions{Tone: uikit.BadgeNeutral})
			}
		}
	})
	if showDetails && (stats.ExistingDescriptionOmittedReason != "" || stats.RecentSubjectsOmittedReason != "") {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(0.5)) }),
		).Children(func() {
			if stats.ExistingDescriptionOmittedReason != "" {
				uikit.Text("• "+a.aiOmitReasonText(stats.ExistingDescriptionOmittedReason)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			}
			if stats.RecentSubjectsOmittedReason != "" {
				uikit.Text("• "+a.aiOmitReasonText(stats.RecentSubjectsOmittedReason)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			}
		})
	}
}

type aiInlineActionsOpts struct {
	keyPrefix  string
	state      *aiDraftState
	disabled   bool
	onGenerate func()
	onPreview  func()
	onCancel   func()
	onRevert   func()
}

func (a *App) renderAIInlineActionButtons(opts aiInlineActionsOpts) {
	c := ui.Current()
	st := opts.state
	btnPad := s.Dynamic(func() s.Attr {
		t := c.Theme()
		return s.Padding(t.Space(0.5), t.Space(1.5))
	})
	busy := st != nil && st.isBusy()
	hasDraft := st != nil && st.Draft != nil
	enabled := a.cfg.EffectiveAI().Enabled

	ui.Row().Style(
		s.Align(s.Center),
		s.Wrap(true),
		s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) }),
	).Children(func() {
		if !enabled {
			uikit.Button("", uikit.ButtonGhost).
				Key(opts.keyPrefix + "-settings").
				Style(btnPad).
				Label(a.tr.T("ai.action.open_settings")).
				OnClick(func() { a.openSettingsDialog(SettingsTabIntegrations) }).
				Children(func() {
					uikit.Icon(icons.Sparkles()).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
					uikit.Text(a.tr.T("ai.action.open_settings")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				})
			return
		}
		if busy {
			uikit.Button("", uikit.ButtonOutline).
				Key(opts.keyPrefix + "-cancel").
				Style(btnPad).
				Label(a.tr.T("ai.action.cancel")).
				OnClick(opts.onCancel).
				Children(func() {
					uikit.Icon(icons.X()).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.Danger))
					uikit.Text(a.tr.T("ai.action.cancel")).Style(s.FontSize(11), s.TextColor(s.Palette.Danger), s.SingleLine(true))
				})
			return
		}
		genLabel := a.tr.T("ai.action.generate")
		if hasDraft {
			genLabel = a.tr.T("ai.action.regenerate")
		}
		uikit.Button("", uikit.ButtonOutline).
			Key(opts.keyPrefix + "-generate").
			Style(btnPad).
			Disabled(opts.disabled).
			Label(genLabel).
			OnClick(opts.onGenerate).
			Children(func() {
				uikit.Icon(icons.Sparkles()).Style(s.Width(12), s.Height(12), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }))
				uikit.Text(genLabel).Style(s.FontSize(11), s.SingleLine(true))
			})
		uikit.Button("", uikit.ButtonGhost).
			Key(opts.keyPrefix + "-preview").
			Style(btnPad).
			Disabled(opts.disabled).
			Label(a.tr.T("ai.action.preview")).
			OnClick(opts.onPreview).
			Children(func() {
				uikit.Icon(icons.Eye()).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
				uikit.Text(a.tr.T("ai.action.preview")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
		if hasDraft {
			uikit.Button("", uikit.ButtonGhost).
				Key(opts.keyPrefix + "-revert").
				Style(btnPad).
				Label(a.tr.T("ai.action.revert")).
				OnClick(opts.onRevert).
				Children(func() {
					uikit.Icon(icons.RotateCcw()).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
					uikit.Text(a.tr.T("ai.action.revert")).Style(s.FontSize(11), s.SingleLine(true))
				})
		}
	})
}

func (a *App) renderAIDraftNoticeRow(tone uikit.BadgeTone, icon *ui.SVG, text string, actionLabel string, actionKey string, onAction func()) {
	c := ui.Current()
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Wrap(true),
		s.BorderWidth(1),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			bg, border, fg := s.Transparent, t.Border, t.TextMuted
			switch tone {
			case uikit.BadgeWarning:
				bg, border, fg = t.Warning.Alpha(0.10), t.Warning.Alpha(0.35), t.Warning
			case uikit.BadgeDanger:
				bg, border, fg = t.Danger.Alpha(0.10), t.Danger.Alpha(0.35), t.Danger
			case uikit.BadgeAccent:
				bg, border, fg = t.Accent.Alpha(0.08), t.Accent.Alpha(0.28), t.Accent
			default:
				bg, border, fg = t.SurfaceHover.Alpha(0.55), t.Border.Alpha(0.7), t.TextMuted
			}
			if !t.Dark && tone != uikit.BadgeNeutral {
				fg = fg.Mix(t.Text, 0.22)
			}
			return s.Of(
				s.Padding(t.Space(1), t.Space(2)),
				s.Gap(t.Space(1.5)),
				s.Background(bg),
				s.BorderColor(border),
				s.Radius(t.Radius),
				s.TextColor(fg),
			)
		}),
	).Children(func() {
		if icon != nil {
			uikit.Icon(icon).Style(s.Width(12), s.Height(12), s.NoShrink(true))
		}
		uikit.Text(text).Style(s.FontSize(11), s.Grow(1), s.MinWidth(0))
		if actionLabel != "" && onAction != nil {
			uikit.Button(actionLabel, uikit.ButtonGhost).
				Key(actionKey).
				Style(s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Padding(t.Space(0.5), t.Space(1.5))
				})).
				OnClick(onAction)
		}
	})
}

func (a *App) renderAIDraftMetaStrip(keyPrefix string, st *aiDraftState, scopeLabel string, isSubset, isInvalid, isEmpty bool, onUseAll func()) {
	c := ui.Current()
	ui.Column().Key(keyPrefix + "-meta").Style(
		s.Width(s.Fill),
		s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) }),
	).Children(func() {
		// 范围与快照提示行。
		if scopeLabel != "" {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Wrap(true),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) }),
			).Children(func() {
				tone := uikit.BadgeNeutral
				var icon *ui.SVG
				if isInvalid {
					tone = uikit.BadgeWarning
					icon = icons.TriangleAlert()
				} else if isSubset {
					tone = uikit.BadgeAccent
				} else if !isEmpty {
					icon = icons.Info()
				}
				uikit.Badge(scopeLabel, uikit.BadgeOptions{Tone: tone, Icon: icon}).Key(keyPrefix + "-scope-badge")
				if !isEmpty && !isInvalid {
					uikit.Text(a.tr.T("ai.scope.snapshot_hint")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				}
				if isInvalid && onUseAll != nil {
					uikit.Button(a.tr.T("ai.scope.use_all"), uikit.ButtonOutline).
						Key(keyPrefix + "-use-all").
						Style(s.Dynamic(func() s.Attr {
							t := c.Theme()
							return s.Padding(t.Space(0.5), t.Space(1.5))
						})).
						OnClick(onUseAll)
				}
			})
		}

		// 子集持续提示。
		if isSubset {
			a.renderAIDraftNoticeRow(uikit.BadgeAccent, icons.Info(), a.tr.T("ai.scope.subset_warning"), "", "", nil)
		}

		if st == nil {
			return
		}

		// 进行中 / 准备中状态。
		switch st.Phase {
		case aiPhasePreparing:
			a.renderAIDraftNoticeRow(uikit.BadgeAccent, icons.Sparkles(), a.tr.T("ai.action.preparing"), "", "", nil)
		case aiPhaseGenerating:
			msg := a.tr.T("ai.action.generating")
			if !st.PhaseStartedAt.IsZero() {
				msg = a.tr.Tf("ai.action.generating_elapsed", formatAIDuration(time.Since(st.PhaseStartedAt)))
			}
			a.renderAIDraftNoticeRow(uikit.BadgeAccent, icons.Sparkles(), msg, "", "", nil)
		}

		if st.PausedBusy && st.ErrorText == "" {
			a.renderAIDraftNoticeRow(uikit.BadgeWarning, icons.TriangleAlert(), a.tr.T("ai.scope.paused_busy"), "", "", nil)
		}

		// 错误提示。
		if st.ErrorText != "" {
			actionLabel := ""
			if a.aiCanOpenSettingsForError(st) {
				actionLabel = a.tr.T("ai.action.open_settings")
			}
			a.renderAIDraftNoticeRow(uikit.BadgeDanger, icons.TriangleAlert(), st.ErrorText, actionLabel, keyPrefix+"-error-settings", func() {
				a.openSettingsDialog(SettingsTabIntegrations)
			})
		}

		// 当前草稿的过期提示、仅摘要提示、耗时与隐私统计。
		if d := st.Draft; d != nil {
			if d.Stale {
				a.renderAIDraftNoticeRow(uikit.BadgeWarning, icons.TriangleAlert(), a.aiStaleBannerText(d.StaleReason), "", "", nil)
			} else if d.ScopeChanged {
				a.renderAIDraftNoticeRow(uikit.BadgeWarning, icons.TriangleAlert(), a.tr.T("ai.scope.scope_changed"), "", "", nil)
			}
			if d.SummaryOnly {
				a.renderAIDraftNoticeRow(uikit.BadgeNeutral, icons.Info(), a.tr.T("ai.scope.summary_only"), "", "", nil)
			}
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Wrap(true),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) }),
			).Children(func() {
				if d.Elapsed > 0 {
					uikit.Text(a.tr.Tf("ai.action.generated_elapsed", formatAIDuration(d.Elapsed))).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				}
				a.renderAIStatsChips(d.Stats, false)
			})
		}
	})
}

type aiPreviewRenderKey struct {
	open      bool
	gen       uint64
	stale     bool
	reason    string
	errText   string
	target    aiTargetKind
	projectID string
	descRev   uint64
	projRev   uint64
	statusRev uint64
}

func (a *App) renderAIPreviewDialog() {
	c := ui.Current()
	descRevSig := ensureSignal(&a.describeDlg.revSig, 0)
	activeIDSig := ensureSignal(&a.activeProjectIDSig, a.activeProjectID)
	statusRevSig := ensureSignal(&a.statusRevSig, 0)

	readKey := func() aiPreviewRenderKey {
		descRev := descRevSig.Get()
		activeID := activeIDSig.Get()
		statusRev := statusRevSig.Get()
		var projRev uint64
		if pid := a.aiPreview.ProjectID; pid != "" {
			if p := a.projects[pid]; p != nil && p.DataRevSig != nil {
				projRev = p.DataRevSig.Get()
			}
		} else if activeID != "" {
			if p := a.projects[activeID]; p != nil && p.DataRevSig != nil {
				projRev = p.DataRevSig.Get()
			}
		}
		return aiPreviewRenderKey{
			open:      a.aiPreview.Open,
			gen:       a.aiPreview.Gen,
			stale:     a.aiPreview.Stale,
			reason:    a.aiPreview.StaleReason,
			errText:   a.aiPreview.ErrorText,
			target:    a.aiPreview.TargetKind,
			projectID: a.aiPreview.ProjectID,
			descRev:   descRev,
			projRev:   projRev,
			statusRev: statusRev,
		}
	}

	ui.Show(func() bool {
		return readKey().open
	}, func() {
		ui.Overlay(func() {
			backdrop := ui.Column().Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Background(s.RGBA(0, 0, 0, 0.42)),
				s.Dynamic(func() s.Attr {
					return s.Padding(c.Theme().Space(4))
				}),
			).Modal().OnClick(func() {
				a.closeAIPreview()
			})

			backdrop.Children(func() {
				panel := ui.Column().Key("ai-preview-dialog").Role(ui.RoleDialog).Label(a.tr.T("ai.preview.title")).Style(
					s.Width(s.Percent(82)),
					s.MaxWidth(760),
					s.MaxHeight(s.Percent(90)),
					s.Background(s.Palette.Background),
					s.BorderWidth(1),
					s.BorderColor(s.Palette.Border),
					s.Shadow(s.BoxShadow{Y: 18, Blur: 48, Color: s.RGBA(0, 0, 0, 0.36)}),
					s.Dynamic(func() s.Attr {
						t := c.Theme()
						return s.Of(
							s.Radius(min(t.Radius+4, 14)),
							s.Padding(t.Space(4)),
							s.Gap(t.Space(2.5)),
						)
					}),
				)
				panel.OnPointer(func(ui.PointerEvent) {})
				panel.OverlayShortcut(0, ui.KeyEscape, func() {
					a.closeAIPreview()
				})

				panel.Children(func() {
					ui.DynamicOn(readKey, func(_ aiPreviewRenderKey) {
						snap := a.aiPreview
						mono := func() string { return a.currentTheme().MonoFont.Family }
						maxBytes := snap.MaxDiffBytes
						if maxBytes <= 0 {
							maxBytes = snap.Request.MaxDiffBytes
						}
						targetLabel := snap.ChangeID
						if targetLabel == "" {
							targetLabel = snap.CommitID
						}

						// 标题栏。
						ui.Row().Style(
							s.Width(s.Fill),
							s.Align(s.Center),
							s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
						).Children(func() {
							uikit.Icon(icons.Eye()).Style(s.Width(16), s.Height(16), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }))
							uikit.Text(a.tr.T("ai.preview.title")).Style(s.FontWeight(s.Bold), s.FontSize(15))
							if targetLabel != "" {
								uikit.Badge(a.tr.Tf("ai.preview.target", targetLabel), uikit.BadgeOptions{Tone: uikit.BadgeAccent}).Key("ai-preview-target-badge")
							}
							ui.Spacer()
							uikit.Button("", uikit.ButtonGhost).Key("ai-preview-close-x").Label(a.tr.T("ai.preview.close")).OnClick(func() {
								a.closeAIPreview()
							}).Children(func() {
								uikit.Icon(icons.X()).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
							})
						})

						// 失效 / 错误警示。
						if snap.Stale {
							a.renderAIDraftNoticeRow(uikit.BadgeWarning, icons.TriangleAlert(), a.aiPreviewStaleText(snap.StaleReason), "", "", nil)
						} else if snap.ErrorText != "" {
							a.renderAIDraftNoticeRow(uikit.BadgeDanger, icons.TriangleAlert(), snap.ErrorText, "", "", nil)
						}

						// 元信息卡片（端点、模型、范围、大小）。
						ui.Column().Style(
							s.Width(s.Fill),
							s.Background(s.Palette.Surface),
							s.BorderWidth(1),
							s.BorderColor(s.Palette.Border),
							s.Dynamic(func() s.Attr {
								t := c.Theme()
								return s.Of(s.Padding(t.Space(2)), s.Gap(t.Space(1)), s.Radius(t.Radius))
							}),
						).Children(func() {
							metaRow := func(label, val string, useMono bool) {
								ui.Row().Style(
									s.Width(s.Fill),
									s.Align(s.Center),
									s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
								).Children(func() {
									uikit.Text(label).Style(s.Width(84), s.NoShrink(true), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
									txt := uikit.Text(val).Style(s.FontSize(12), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
									if useMono {
										txt.Style(s.Font(mono))
									}
								})
							}
							metaRow(a.tr.T("ai.preview.endpoint"), snap.Endpoint, true)
							metaRow(a.tr.T("ai.preview.model"), snap.Model, true)
							metaRow(a.tr.T("ai.preview.scope"), a.aiPreviewScopeText(snap), false)
							if maxBytes > 0 {
								ui.Row().Style(
									s.Width(s.Fill),
									s.Align(s.Center),
								).Children(func() {
									uikit.Text(a.tr.Tf("ai.preview.bytes", snap.Request.Stats.PromptBytes, maxBytes)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
								})
							}
						})

						// 仅摘要提示与统计详情。
						if snap.Request.Stats.SummaryOnly {
							a.renderAIDraftNoticeRow(uikit.BadgeNeutral, icons.Info(), a.tr.T("ai.preview.summary_only_banner"), "", "", nil)
						}
						a.renderAIStatsChips(snap.Request.Stats, true)

						// 可滚动的 System / User 文本区。
						ui.ScrollView().Style(
							s.Width(s.Fill),
							s.Grow(1),
							s.MinHeight(120),
							s.MaxHeight(420),
						).Children(func() {
							ui.Column().Style(
								s.Width(s.Fill),
								s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
							).Children(func() {
								renderSection := func(key, title, body string) {
									ui.Column().Key(key).Style(
										s.Width(s.Fill),
										s.BorderWidth(1),
										s.BorderColor(s.Palette.Border),
										s.Dynamic(func() s.Attr {
											t := c.Theme()
											return s.Of(
												s.Background(a.currentTheme().ConsoleBg),
												s.Padding(t.Space(2)),
												s.Gap(t.Space(1)),
												s.Radius(t.Radius),
											)
										}),
									).Children(func() {
										uikit.Text(title).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
										display := body
										if strings.TrimSpace(display) == "" {
											display = a.tr.T("ai.preview.empty_section")
										}
										uikit.Text(display).Style(s.Font(mono), s.FontSize(12))
									})
								}
								renderSection("ai-preview-system", a.tr.T("ai.preview.system_section"), snap.Request.System)
								renderSection("ai-preview-user", a.tr.T("ai.preview.user_section"), snap.Request.User)
							})
						})

						// 隐私说明。
						ui.Row().Style(
							s.Width(s.Fill),
							s.Align(s.Start),
							s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) }),
						).Children(func() {
							uikit.Icon(icons.Info()).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
							uikit.Text(a.tr.T("ai.preview.privacy_note")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0))
						})

						// 底部按钮。
						canSend := snap.canSend()
						ui.Row().Style(
							s.Width(s.Fill),
							s.Justify(s.End),
							s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
						).Children(func() {
							uikit.Button(a.tr.T("ai.preview.cancel"), uikit.ButtonSecondary).Key("ai-preview-cancel").OnClick(func() {
								a.closeAIPreview()
							})
							uikit.Button("", uikit.ButtonPrimary).
								Key("ai-preview-send").
								Disabled(!canSend).
								Label(a.tr.T("ai.preview.send")).
								OnClick(func() {
									if !a.aiPreview.canSend() {
										return
									}
									a.confirmAIPreviewSend()
								}).
								Children(func() {
									uikit.Icon(icons.Sparkles()).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.AccentText))
									uikit.Text(a.tr.T("ai.preview.send")).Style(s.SingleLine(true), s.TextColor(s.Palette.AccentText))
								})
						})
					})
				})
			})
		})
	})
}
