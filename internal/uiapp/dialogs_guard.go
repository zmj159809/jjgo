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
	openSig    *ui.Signal[bool]
	revSig     *ui.Signal[uint64]
}

func (a *App) openMergeGuardDialog(st MergeGuardDialogState) {
	openSig := ensureSignal(&a.guardDlg.openSig, false)
	revSig := ensureSignal(&a.guardDlg.revSig, 0)
	st.openSig = openSig
	st.revSig = revSig
	a.guardDlg = st
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(st.Open)
}

func (a *App) closeMergeGuardDialog() {
	openSig := ensureSignal(&a.guardDlg.openSig, false)
	a.guardDlg.Open = false
	openSig.Set(false)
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
			a.openMergeGuardDialog(MergeGuardDialogState{
				Open:       true,
				ProjectID:  p.ID,
				Result:     res,
				OnContinue: proceed,
			})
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
			a.openMergeGuardDialog(MergeGuardDialogState{
				Open:       true,
				ProjectID:  p.ID,
				Result:     res,
				OnContinue: onProceed,
			})
		})
	})
}

func (a *App) renderMergeGuardDialog() {
	c := ui.Current()
	title := a.tr.T("dialog.guard.title")
	openSig := ensureSignal(&a.guardDlg.openSig, a.guardDlg.Open)
	revSig := ensureSignal(&a.guardDlg.revSig, 0)
	ui.Watch(openSig.Get, func(open, _ bool) { a.guardDlg.Open = open })

	uikit.Dialog(openSig, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Key("merge-guard-dialog").Style(style.Width(600))
		ui.DynamicOn(revSig.Get, func(_ uint64) {
			dlg := a.guardDlg
			res := dlg.Result
			mono := func() string { return a.currentTheme().MonoFont.Family }

			ui.Row().Style(
				style.Align(style.Center),
				style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(2)) }),
			).Children(func() {
				uikit.Icon(icons.ShieldAlert()).Style(style.Width(18), style.Height(18), style.TextColor(style.Palette.Warning))
				uikit.Text(title).Style(style.FontWeight(style.Bold), style.FontSize(15))
			})

			uikit.Text(a.tr.Tf("dialog.guard.summary", len(res.Issues), res.UnreviewedCount, res.PendingCount, res.StaleCount)).
				Style(style.TextColor(style.Palette.TextMuted))
			if res.Truncated {
				uikit.Text(a.tr.T("dialog.guard.truncated")).Style(style.FontSize(12), style.TextColor(style.Palette.Warning))
			}

			p := a.dialogProjectForOpen(dlg.ProjectID, openSig)
			if p == nil {
				return
			}

			ui.ScrollView().Style(
				style.Width(style.Fill),
				style.MaxHeight(220),
				style.Background(style.Palette.Surface),
				style.BorderWidth(1),
				style.Dynamic(func() style.Attr {
					t := c.Theme()
					return style.Of(
						style.Padding(t.Space(1.5)),
						style.Gap(t.Space(1.5)),
						style.BorderColor(a.currentTheme().SubtleBorder),
						style.Radius(t.Radius),
					)
				}),
			).Children(func() {
				for _, iss := range res.Issues {
					issue := iss
					ui.Row().Key("guard-issue-"+issue.Revision.CommitID).Style(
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
						a.renderReviewBadge("", issue.Effective)
						uikit.Text(formatReviewIssueLine(issue)).Style(
							style.Font(mono),
							style.FontSize(12),
							style.SingleLine(true),
							style.Ellipsis("…"),
							style.Grow(1),
							style.MinWidth(0),
						)
						uikit.Button(a.tr.T("dialog.guard.jump"), uikit.ButtonOutline).
							Key("guard-jump-"+issue.Revision.CommitID).
							Style(style.Dynamic(func() style.Attr {
								t := c.Theme()
								return style.Padding(t.Space(0.5), t.Space(1.5))
							})).
							OnClick(func() {
								a.closeMergeGuardDialog()
								a.jumpToCommit(p, issue.Revision.CommitID, "")
							})
					})
				}
			})

			ui.Row().Style(
				style.Width(style.Fill),
				style.Justify(style.End),
				style.Wrap(true),
				style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1.5)) }),
			).Children(func() {
				uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).Key("guard-cancel-btn").AutoFocus().OnClick(func() {
					a.closeMergeGuardDialog()
				})
				uikit.Button(a.tr.T("dialog.guard.ignore_continue"), uikit.ButtonOutline).
					Key("guard-ignore-btn").
					Style(style.TextColor(style.Palette.Warning)).
					OnClick(func() {
						fn := a.guardDlg.OnContinue
						a.closeMergeGuardDialog()
						if fn != nil {
							fn()
						}
					})
				uikit.Button(a.tr.T("dialog.guard.confirm_all"), uikit.ButtonPrimary).
					Key("guard-confirm-all-btn").
					Disabled(func() bool {
						return p.isLoadingValue() || p.GitRefBackend == nil || p.ReviewBusy
					}).
					OnClick(func() {
						fn := a.guardDlg.OnContinue
						a.closeMergeGuardDialog()
						revs := make([]jj.Revision, 0, len(res.Issues))
						for _, iss := range res.Issues {
							revs = append(revs, iss.Revision)
						}
						reviewer := a.currentReviewerIdentity(p)
						a.saveReview(p, func(store *review.Store) error {
							return store.BatchConfirm(revs, reviewer)
						}, fn)
					})
			})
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
