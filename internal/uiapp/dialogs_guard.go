package uiapp

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/review"
	"jjgo/internal/uikit"
)

// MergeGuardDialogState 在即将合并未审核/待处理/过期的非本人变更时向用户发出警告。
type MergeGuardDialogState struct {
	Open       bool
	ProjectID  string
	Result     review.MergeCheckResult
	OnContinue func()
}

func (a *App) runMergeWithGuard(p *ProjectUIState, parents []string, description string) {
	if p == nil || p.Project == nil || p.writing || p.guardOps > 0 || p.Loading {
		return
	}
	cleaned := make([]string, 0, len(parents))
	for _, rev := range parents {
		if s := strings.TrimSpace(rev); s != "" {
			cleaned = append(cleaned, s)
		}
	}
	if len(cleaned) < 2 {
		return
	}
	proceed := func() {
		a.execMerge(p, cleaned, description)
	}
	if !a.cfg.ReviewGuardEnabled || p.OpID == "" {
		proceed()
		return
	}

	targetRev := cleaned[0]
	sourceRev := cleaned[1]
	if len(cleaned) > 2 {
		sourceRev = "(" + strings.Join(cleaned[1:], " | ") + ")"
	}

	if !p.beginGuard(a.tr.T("status.loading")) {
		return
	}
	client := p.Project.Client
	opID := p.OpID
	store := p.ReviewStore
	aliases := append([]string(nil), a.cfg.SelfEmailAliases...)
	id, ctx := p.ID, p.bgContext()

	a.goBG(func() {
		res, err := review.CheckMerge(ctx, client, opID, targetRev, sourceRev, store, aliases)
		a.postUI(func() {
			p.endGuard()
			if a.projects[id] != p {
				return
			}
			if err != nil {
				p.StatusErr = err.Error()
				return
			}
			if !res.HasBlocking() {
				proceed()
				return
			}
			a.guardDlg = MergeGuardDialogState{
				Open:       true,
				ProjectID:  p.ID,
				Result:     res,
				OnContinue: proceed,
			}
		})
	})
}

// guardNonSelfRewrite 在重写操作（rebase/squash）会影响未审核、待处理或过期的非本人修订时发出警告。
// revset 选择受影响的修订，例如 rebase 使用 "<target>::"（目标及其后代），squash 使用 "<from> | <into>"。
func (a *App) guardNonSelfRewrite(p *ProjectUIState, revset string, onProceed func()) {
	if p == nil || p.Project == nil || p.writing || p.guardOps > 0 || p.Loading {
		return
	}
	if !a.cfg.ReviewGuardEnabled || p.OpID == "" {
		onProceed()
		return
	}
	revset = strings.TrimSpace(revset)
	if revset == "" {
		onProceed()
		return
	}

	if !p.beginGuard(a.tr.T("status.loading")) {
		return
	}
	client := p.Project.Client
	opID := p.OpID
	store := p.ReviewStore
	aliases := append([]string(nil), a.cfg.SelfEmailAliases...)
	id, ctx := p.ID, p.bgContext()

	const checkLimit = 500
	a.goBG(func() {
		revs, err := client.Log(ctx, opID, revset, checkLimit+1)
		a.postUI(func() {
			p.endGuard()
			if a.projects[id] != p {
				return
			}
			if err != nil {
				p.StatusErr = err.Error()
				return
			}
			truncated := len(revs) > checkLimit
			if truncated {
				revs = revs[:checkLimit]
			}
			res := review.CheckRevisions(revs, store, aliases)
			res.Truncated = truncated
			if !res.HasBlocking() {
				onProceed()
				return
			}
			a.guardDlg = MergeGuardDialogState{
				Open:       true,
				ProjectID:  p.ID,
				Result:     res,
				OnContinue: onProceed,
			}
		})
	})
}

func (a *App) renderMergeGuardDialog() {
	c := ui.Current()
	t := c.Theme()
	title := a.tr.T("dialog.guard.title")
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	uikit.Dialog(c.Key("merge-guard-dialog"), &a.guardDlg.Open, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Width(600)
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Gap(t.Space(2)), style.Align(style.Center)).Children(func() {
			uikit.Icon(icons.ShieldAlert()).Size(18, 18).TextColor(style.Palette.Warning)
			uikit.Text(title).Bold().FontSize(15)
		})

		res := a.guardDlg.Result
		uikit.Text(a.tr.Tf("dialog.guard.summary", len(res.Issues), res.UnreviewedCount, res.PendingCount, res.StaleCount)).
			TextColor(style.Palette.TextMuted)
		if res.Truncated {
			uikit.Text(a.tr.T("dialog.guard.truncated")).FontSize(12).TextColor(style.Palette.Warning)
		}

		p := a.dialogProject(a.guardDlg.ProjectID, &a.guardDlg.Open)
		if p == nil {
			return
		}

		// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.ScrollView().Style(style.Width(style.Fill), style.MaxHeight(220), style.Padding(t.Space(1.5)), style.Gap(t.Space(1.5)), style.Background(style.Palette.
			Surface), style.BorderWidth(1), style.BorderColor(a.theme.SubtleBorder), style.Radius(t.Radius)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, iss := range res.Issues {
				issue := iss
				// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Key("guard-issue-"+issue.Revision.CommitID).Style(style.Width(style.Fill), style.Padding(t.Space(1), t.Space(1.5)), style.Gap(t.Space(2)), style.Align(style.Center), style.Background(style.Palette.
					Background), style.BorderWidth(1), style.BorderColor(a.theme.SubtleBorder), style.Radius(t.Radius)).Children(func() {
					a.renderReviewBadge("", issue.Effective)
					uikit.Text(formatReviewIssueLine(issue)).Font(a.theme.MonoFont.Family).FontSize(12).
						SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
					if uikit.Button(c.Key("guard-jump-"+issue.Revision.CommitID), a.tr.T("dialog.guard.jump"), uikit.ButtonOutline).
						Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
						a.guardDlg.Open = false
						if p != nil {
							a.jumpToCommit(p, issue.Revision.CommitID, "")
						}
					}
				})
			}
		})

		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(t.Space(1.5)), style.Wrap(true)).Children(func() {
			if uikit.Button(c.Key("guard-cancel-btn"), a.tr.T("dialog.cancel"), uikit.ButtonSecondary).AutoFocus().Clicked() {
				a.guardDlg.Open = false
			}
			if uikit.Button(c.Key("guard-ignore-btn"), a.tr.T("dialog.guard.ignore_continue"), uikit.ButtonOutline).
				TextColor(style.Palette.Warning).Clicked() {
				fn := a.guardDlg.OnContinue
				a.guardDlg.Open = false
				if fn != nil {
					fn()
				}
			}
			if uikit.Button(c.Key("guard-confirm-all-btn"), a.tr.T("dialog.guard.confirm_all"), uikit.ButtonPrimary).
				Disabled(p == nil || p.Loading || p.GitRefBackend == nil || p.ReviewBusy).Clicked() {
				fn := a.guardDlg.OnContinue
				a.guardDlg.Open = false
				revs := make([]jj.Revision, 0, len(res.Issues))
				for _, iss := range res.Issues {
					revs = append(revs, iss.Revision)
				}
				reviewer := a.currentReviewerIdentity(p)
				a.saveReview(p, func(store *review.Store) error {
					return store.BatchConfirm(revs, reviewer)
				}, fn)
			}
		})
	})
}

// rebaseAffectedRevset 返回会被 rebase 重写的修订 revset。
//   - -r/-s：目标提交及其所有后代；
//   - -b：相对于目标祖先的分支提交（`target ~ ::dest`）及其后代，可能包含目标的祖先；
//   - -B（插入到之前）：还包含 dest 及其后代（`dest::`）；
//   - -A（插入到之后）：还包含 dest 的严格后代（`dest:: ~ dest`）。
func rebaseAffectedRevset(mode, destMode, targetCommitID, destRev string) string {
	target := strings.TrimSpace(targetCommitID)
	if target == "" {
		return ""
	}
	dest := strings.TrimSpace(destRev)
	base := "(" + target + ")::"
	if mode == "branch" && dest != "" {
		base = "((" + target + ") ~ ::(" + dest + "))::"
	}
	if dest == "" {
		return base
	}
	switch destMode {
	case "before":
		return base + " | (" + dest + ")::"
	case "after":
		return base + " | ((" + dest + "):: ~ (" + dest + "))"
	default:
		return base
	}
}

// squashAffectedRevset 返回会被 squash 重写的修订 revset：源提交与目标提交
// （未显式指定 --into 时为其父提交）。
func squashAffectedRevset(p *ProjectUIState, fromCommitID, intoCommitID string) string {
	from := strings.TrimSpace(fromCommitID)
	into := strings.TrimSpace(intoCommitID)
	if into == "" && p != nil {
		into = p.parentCommitOf(from)
	}
	switch {
	case from != "" && into != "":
		return "(" + from + " | " + into + ")"
	case from != "":
		return from
	case into != "":
		return into
	default:
		return ""
	}
}
