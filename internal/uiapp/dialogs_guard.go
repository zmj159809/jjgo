package uiapp

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/jj"
	"jjgo/internal/review"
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

func (a *App) renderMergeGuardDialog(c *ui.Context) {
	t := c.Theme()
	title := a.tr.T("dialog.guard.title")
	components.Dialog(c.Key("merge-guard-dialog"), &a.guardDlg.Open, components.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Width(600)
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.ShieldAlert()).Size(18, 18).TextColor(t.Warning)
			components.Text(c, title).Bold().FontSize(15)
		})

		res := a.guardDlg.Result
		components.Text(c, a.tr.Tf("dialog.guard.summary", len(res.Issues), res.UnreviewedCount, res.PendingCount, res.StaleCount)).
			TextColor(t.TextMuted)
		if res.Truncated {
			components.Text(c, a.tr.T("dialog.guard.truncated")).FontSize(12).TextColor(t.Warning)
		}

		p := a.dialogProject(a.guardDlg.ProjectID, &a.guardDlg.Open)
		if p == nil {
			return
		}

		ui.Scroll(c).FillWidth().MaxHeight(220).Padding(t.Space(1.5)).Gap(t.Space(1.5)).
			Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(t.Radius).Children(func() {
			for _, iss := range res.Issues {
				issue := iss
				ui.Row(c.Key("guard-issue-"+issue.Revision.CommitID)).FillWidth().Padding(t.Space(1), t.Space(1.5)).
					Gap(t.Space(2)).AlignItems(ui.Center).Background(t.Background).Border(1, a.theme.SubtleBorder).Radius(t.Radius).Children(func() {
					a.renderReviewBadge(c, "", issue.Effective)
					components.Text(c, formatReviewIssueLine(issue)).Font(a.theme.MonoFont.Family).FontSize(12).
						SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
					if components.Button(c.Key("guard-jump-"+issue.Revision.CommitID), a.tr.T("dialog.guard.jump"), components.ButtonOutline).
						Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
						a.guardDlg.Open = false
						if p != nil {
							a.jumpToCommit(p, issue.Revision.CommitID, "")
						}
					}
				})
			}
		})

		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(1.5)).Wrap().Children(func() {
			if components.Button(c.Key("guard-cancel-btn"), a.tr.T("dialog.cancel"), components.ButtonSecondary).AutoFocus().Clicked() {
				a.guardDlg.Open = false
			}
			if components.Button(c.Key("guard-ignore-btn"), a.tr.T("dialog.guard.ignore_continue"), components.ButtonOutline).
				TextColor(t.Warning).Clicked() {
				fn := a.guardDlg.OnContinue
				a.guardDlg.Open = false
				if fn != nil {
					fn()
				}
			}
			if components.Button(c.Key("guard-confirm-all-btn"), a.tr.T("dialog.guard.confirm_all"), components.ButtonPrimary).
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
//（未显式指定 --into 时为其父提交）。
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
