package uiapp

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/jj"
	"jjgo/internal/review"
)

// MergeDialogState holds state for creating a multi-parent merge revision (jj new <p1> <p2> ...).
type MergeDialogState struct {
	Open         bool
	ProjectID    string
	TargetRev    string
	SourceRev    string
	ExtraSources []string
	Description  string
}

// MergeGuardDialogState warns the user when unreviewed/pending/stale non-self changes are about to be integrated.
type MergeGuardDialogState struct {
	Open       bool
	ProjectID  string
	Result     review.MergeCheckResult
	OnContinue func()
}

func (a *App) openMergeDialog(p *ProjectUIState, targetRev, sourceRev string) {
	if p == nil {
		return
	}
	if strings.TrimSpace(targetRev) == "" {
		targetRev = "@"
		for _, bm := range p.localBookmarks() {
			if bm.Name == "main" {
				targetRev = "main"
				break
			}
		}
	}
	if strings.TrimSpace(sourceRev) == "" && p.SelectedCommitID != "" {
		sourceRev = p.SelectedCommitID
	}
	a.mergeDlg = MergeDialogState{
		Open:      true,
		ProjectID: p.ID,
		TargetRev: targetRev,
		SourceRev: sourceRev,
	}
}

func (a *App) openMergeDialogParents(p *ProjectUIState, parents []string) {
	if p == nil {
		return
	}
	cleaned := make([]string, 0, len(parents))
	for _, rev := range parents {
		if s := strings.TrimSpace(rev); s != "" {
			cleaned = append(cleaned, s)
		}
	}
	if len(cleaned) < 2 {
		var t, s string
		if len(cleaned) == 1 {
			t = cleaned[0]
		}
		a.openMergeDialog(p, t, s)
		return
	}
	a.mergeDlg = MergeDialogState{
		Open:         true,
		ProjectID:    p.ID,
		TargetRev:    cleaned[0],
		SourceRev:    cleaned[1],
		ExtraSources: slices.Clone(cleaned[2:]),
	}
}

func mergeDialogParents(st MergeDialogState) []string {
	parents := make([]string, 0, 2+len(st.ExtraSources))
	if t := strings.TrimSpace(st.TargetRev); t != "" {
		parents = append(parents, t)
	}
	if s := strings.TrimSpace(st.SourceRev); s != "" {
		parents = append(parents, s)
	}
	for _, ex := range st.ExtraSources {
		if s := strings.TrimSpace(ex); s != "" {
			parents = append(parents, s)
		}
	}
	return parents
}

func (a *App) renderMergeDialog(c *ui.Context) {
	t := c.Theme()
	title := a.tr.T("dialog.merge.title")
	components.Dialog(c.Key("merge-dialog"), &a.mergeDlg.Open, components.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Width(540)
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.GitMerge()).Size(16, 16).TextColor(t.Accent)
			components.Text(c, title).Bold().FontSize(15)
		})

		p := a.dialogProject(a.mergeDlg.ProjectID, &a.mergeDlg.Open)
		if p == nil {
			return
		}

		components.Text(c, a.tr.T("dialog.merge.target")).FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Key("merge-target-wrap").FillWidth().Children(func() {
			components.TextBox(c, &a.mergeDlg.TargetRev, components.TextBoxOptions{}).FillWidth()
		})
		if p != nil && len(p.localBookmarks()) > 0 {
			ui.Row(c).FillWidth().Gap(t.Space(1)).Wrap().Children(func() {
				for i, bm := range p.localBookmarks() {
					if i >= 5 {
						break
					}
					name := bm.Name
					if components.Button(c.Key("merge-tgt-"+name), name, components.ButtonOutline).
						Padding(t.Space(0.25), t.Space(1.5)).Clicked() {
						a.mergeDlg.TargetRev = name
					}
				}
			})
		}

		components.Text(c, a.tr.T("dialog.merge.source")).FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Key("merge-source-wrap").FillWidth().Children(func() {
			components.TextBox(c, &a.mergeDlg.SourceRev, components.TextBoxOptions{}).FillWidth().AutoFocus()
		})
		if p != nil && len(p.localBookmarks()) > 0 {
			ui.Row(c).FillWidth().Gap(t.Space(1)).Wrap().Children(func() {
				for i, bm := range p.localBookmarks() {
					if i >= 5 {
						break
					}
					name := bm.Name
					if components.Button(c.Key("merge-src-"+name), name, components.ButtonOutline).
						Padding(t.Space(0.25), t.Space(1.5)).Clicked() {
						a.mergeDlg.SourceRev = name
					}
				}
			})
		}

		if len(a.mergeDlg.ExtraSources) > 0 {
			removeIdx := -1
			ui.Scroll(c.Key("merge-extra-list")).FillWidth().MaxHeight(140).Gap(t.Space(1)).Children(func() {
				for i, id := range a.mergeDlg.ExtraSources {
					idx := i
					commitID := id
					label := commitID
					if p != nil {
						label = p.revisionLabel(commitID)
					}
					ui.Row(c.Key(fmt.Sprintf("merge-extra-row-%d-%s", idx, commitID))).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
						components.Text(c, label).Font(a.theme.MonoFont.Family).FontSize(12).
							SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
						if components.Button(c.Key(fmt.Sprintf("merge-extra-rm-%d-%s", idx, commitID)), "×", components.ButtonGhost).
							Padding(t.Space(0.25), t.Space(1)).Clicked() {
							removeIdx = idx
						}
					})
				}
			})
			if removeIdx >= 0 && removeIdx < len(a.mergeDlg.ExtraSources) {
				a.mergeDlg.ExtraSources = slices.Delete(a.mergeDlg.ExtraSources, removeIdx, removeIdx+1)
			}
		}

		components.Text(c, a.tr.T("dialog.merge.desc")).FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Key("merge-desc-wrap").FillWidth().Children(func() {
			components.TextBox(c, &a.mergeDlg.Description, components.TextBoxOptions{}).
				Placeholder(a.tr.T("dialog.merge.desc_placeholder")).FillWidth()
		})

		parents := mergeDialogParents(a.mergeDlg)
		cmdPreview := jj.FormatCommandPreview(jj.MergeParentsArgs(parents, "")...)
		ui.Column(c).FillWidth().Padding(t.Space(1.5)).Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Text(c, cmdPreview).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(t.Accent)
		})

		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(2)).Children(func() {
			if components.Button(c, a.tr.T("dialog.cancel"), components.ButtonSecondary).Clicked() {
				a.mergeDlg.Open = false
			}
			valid := !p.Loading && strings.TrimSpace(a.mergeDlg.TargetRev) != "" && strings.TrimSpace(a.mergeDlg.SourceRev) != "" && len(parents) >= 2
			if components.Button(c.Key("merge-confirm-btn"), a.tr.T("dialog.merge.confirm"), components.ButtonPrimary).
				Disabled(!valid).Clicked() && valid {
				desc := a.mergeDlg.Description
				a.mergeDlg.Open = false
				if p != nil {
					a.runMergeWithGuard(p, parents, desc)
				}
			}
		})
	})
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

// guardNonSelfRewrite warns when a rewrite (rebase/squash) would affect non-self revisions that are
// unreviewed, pending, or stale. revset selects the affected revisions, e.g. "<target>::" for a
// rebase (target plus its descendants) or "<from> | <into>" for a squash.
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

// rebaseAffectedRevset returns the revset of revisions rewritten by a rebase.
//   - -r/-s: the target commit and all of its descendants;
//   - -b: the branch commits relative to the destination's ancestors (`target ~ ::dest`)
//     and their descendants, which can include ancestors of the target;
//   - -B (insert before): also includes dest and its descendants (`dest::`);
//   - -A (insert after): also includes dest's strict descendants (`dest:: ~ dest`).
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

// squashAffectedRevset returns the revset of revisions rewritten by a squash: the source plus the
// destination (its parent when no explicit --into is given).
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
