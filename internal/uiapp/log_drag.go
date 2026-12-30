package uiapp

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/uikit"
)

type logRowDrag struct {
	ProjectID string
	CommitIDs []string // 按行索引排序（在日志中最新优先）
}

type dropAction string

const (
	dropRebaseOnto   dropAction = "rebase_onto"
	dropRebaseSource dropAction = "rebase_source"
	dropInsertAfter  dropAction = "insert_after"
	dropInsertBefore dropAction = "insert_before"
	dropSquash       dropAction = "squash"
	dropMerge        dropAction = "merge"
)

var allDropActions = []dropAction{
	dropRebaseOnto,
	dropRebaseSource,
	dropInsertAfter,
	dropInsertBefore,
	dropSquash,
	dropMerge,
}

// DropActionDialogState 保存将日志行拖放到目标节点后选择操作的状态。
type DropActionDialogState struct {
	Open              bool
	ProjectID         string
	SourceIDs         []string
	TargetID          string
	Action            dropAction
	SkipEmptied       bool
	UseDestMessage    bool
	Message           string
	MergeDesc         string
	openSig           *ui.Signal[bool]
	actionSig         *ui.Signal[dropAction]
	skipEmptiedSig    *ui.Signal[bool]
	useDestMessageSig *ui.Signal[bool]
	messageSig        *ui.Signal[string]
	mergeDescSig      *ui.Signal[string]
	revSig            *ui.Signal[uint64]
}

func (a *App) ensureDropDialogSignals() {
	d := &a.dropDlg
	ensureSignal(&d.openSig, d.Open)
	ensureSignal(&d.actionSig, d.Action)
	ensureSignal(&d.skipEmptiedSig, d.SkipEmptied)
	ensureSignal(&d.useDestMessageSig, d.UseDestMessage)
	ensureSignal(&d.messageSig, d.Message)
	ensureSignal(&d.mergeDescSig, d.MergeDesc)
	ensureSignal(&d.revSig, 0)
}

func (a *App) closeDropActionDialog() {
	a.ensureDropDialogSignals()
	a.dropDlg.Open = false
	a.dropDlg.ProjectID = ""
	a.dropDlg.openSig.Set(false)
}

func srcRevset(ids []string) string {
	switch len(ids) {
	case 0:
		return ""
	case 1:
		return ids[0]
	default:
		return strings.Join(ids, " | ")
	}
}

func dropActionEnabled(action dropAction, srcs []jj.Revision, target jj.Revision) bool {
	if len(srcs) == 0 || target.Root || strings.TrimSpace(target.CommitID) == "" {
		return false
	}
	for _, s := range srcs {
		if s.Root || s.Immutable || s.CommitID == "" || s.CommitID == target.CommitID {
			return false
		}
	}
	switch action {
	case dropRebaseOnto, dropRebaseSource, dropInsertAfter, dropMerge:
		return true
	case dropInsertBefore, dropSquash:
		return !target.Immutable
	default:
		return false
	}
}

func mergeParents(st DropActionDialogState) []string {
	parents := make([]string, 0, 1+len(st.SourceIDs))
	if t := strings.TrimSpace(st.TargetID); t != "" {
		parents = append(parents, t)
	}
	for i := len(st.SourceIDs) - 1; i >= 0; i-- {
		if id := strings.TrimSpace(st.SourceIDs[i]); id != "" {
			parents = append(parents, id)
		}
	}
	return parents
}

func dropActionArgs(st DropActionDialogState) []string {
	src := srcRevset(st.SourceIDs)
	switch st.Action {
	case dropRebaseOnto:
		return jj.RebaseArgs(jj.RebaseOptions{
			Mode:           "revision",
			TargetCommitID: src,
			DestMode:       "onto",
			DestRev:        st.TargetID,
			SkipEmptied:    st.SkipEmptied,
		})
	case dropRebaseSource:
		return jj.RebaseArgs(jj.RebaseOptions{
			Mode:           "source",
			TargetCommitID: src,
			DestMode:       "onto",
			DestRev:        st.TargetID,
			SkipEmptied:    st.SkipEmptied,
		})
	case dropInsertAfter:
		return jj.RebaseArgs(jj.RebaseOptions{
			Mode:           "revision",
			TargetCommitID: src,
			DestMode:       "after",
			DestRev:        st.TargetID,
			SkipEmptied:    st.SkipEmptied,
		})
	case dropInsertBefore:
		return jj.RebaseArgs(jj.RebaseOptions{
			Mode:           "revision",
			TargetCommitID: src,
			DestMode:       "before",
			DestRev:        st.TargetID,
			SkipEmptied:    st.SkipEmptied,
		})
	case dropSquash:
		return jj.SquashArgs(jj.SquashOptions{
			FromCommitID:   src,
			IntoCommitID:   st.TargetID,
			UseDestMessage: st.UseDestMessage,
			Message:        st.Message,
		})
	case dropMerge:
		return jj.MergeParentsArgs(mergeParents(st), st.MergeDesc)
	default:
		return nil
	}
}

func (a *App) configureLogDrag(p *ProjectUIState, tbl *ui.TableElement[jj.Revision, string], revs func() []jj.Revision) {
	tbl.DragRows(func(rows []int) any {
		if p.Loading || len(rows) == 0 {
			return nil
		}
		visRevs := revs()
		ids := make([]string, 0, len(rows))
		for _, row := range rows {
			if row < 0 || row >= len(visRevs) {
				return nil
			}
			r := visRevs[row]
			if r.Root || r.Immutable || r.CommitID == "" {
				return nil
			}
			ids = append(ids, r.CommitID)
		}
		return &logRowDrag{
			ProjectID: p.ID,
			CommitIDs: ids,
		}
	})
	tbl.DragLabel(func(rows []int) string {
		if len(rows) == 0 {
			return ""
		}
		visRevs := revs()
		row := rows[0]
		if row < 0 || row >= len(visRevs) {
			return ""
		}
		r := visRevs[row]
		summary := r.Summary()
		if summary == "" {
			summary = a.tr.T("log.no_description")
		}
		return a.tr.Tf("drag.label", r.DisplayChangeID(), summary)
	})
}

func resolveDropSources(p *ProjectUIState, ids []string) ([]jj.Revision, bool) {
	if p == nil || len(ids) == 0 {
		return nil, false
	}
	srcs := make([]jj.Revision, 0, len(ids))
	for _, id := range ids {
		rev := p.findRevisionByCommitID(id)
		if rev == nil {
			return nil, false
		}
		srcs = append(srcs, *rev)
	}
	return srcs, true
}

func (a *App) dropTargetValid(p *ProjectUIState, d *logRowDrag, target jj.Revision) bool {
	if p == nil || d == nil || d.ProjectID != p.ID || p.Loading {
		return false
	}
	srcs, ok := resolveDropSources(p, d.CommitIDs)
	if !ok {
		return false
	}
	for _, act := range allDropActions {
		if dropActionEnabled(act, srcs, target) {
			return true
		}
	}
	return false
}

func (a *App) openDropActionDialog(p *ProjectUIState, d *logRowDrag, target jj.Revision) {
	if !a.dropTargetValid(p, d, target) {
		return
	}
	srcs, ok := resolveDropSources(p, d.CommitIDs)
	if !ok {
		return
	}
	act := a.lastDropAction
	if act == "" {
		act = dropRebaseOnto
	}
	if !dropActionEnabled(act, srcs, target) {
		for _, cand := range allDropActions {
			if dropActionEnabled(cand, srcs, target) {
				act = cand
				break
			}
		}
	}
	a.ensureDropDialogSignals()
	dlg := &a.dropDlg
	openSig, actionSig, skipSig, useDestSig, msgSig, mergeSig, revSig := dlg.openSig, dlg.actionSig, dlg.skipEmptiedSig, dlg.useDestMessageSig, dlg.messageSig, dlg.mergeDescSig, dlg.revSig
	a.dropDlg = DropActionDialogState{
		Open:              true,
		ProjectID:         p.ID,
		SourceIDs:         slices.Clone(d.CommitIDs),
		TargetID:          target.CommitID,
		Action:            act,
		UseDestMessage:    true,
		openSig:           openSig,
		actionSig:         actionSig,
		skipEmptiedSig:    skipSig,
		useDestMessageSig: useDestSig,
		messageSig:        msgSig,
		mergeDescSig:      mergeSig,
		revSig:            revSig,
	}
	actionSig.Set(act)
	skipSig.Set(false)
	useDestSig.Set(true)
	msgSig.Set("")
	mergeSig.Set("")
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(true)
}

func isRebaseDropAction(act dropAction) bool {
	switch act {
	case dropRebaseOnto, dropRebaseSource, dropInsertAfter, dropInsertBefore:
		return true
	default:
		return false
	}
}

func (a *App) currentDropDialogState() DropActionDialogState {
	st := a.dropDlg
	if st.actionSig != nil {
		st.Action = st.actionSig.Get()
	}
	if st.skipEmptiedSig != nil {
		st.SkipEmptied = st.skipEmptiedSig.Get()
	}
	if st.useDestMessageSig != nil {
		st.UseDestMessage = st.useDestMessageSig.Get()
	}
	if st.messageSig != nil {
		st.Message = st.messageSig.Get()
	}
	if st.mergeDescSig != nil {
		st.MergeDesc = st.mergeDescSig.Get()
	}
	return st
}

func (a *App) renderDropActionDialog() {
	a.ensureDropDialogSignals()
	d := &a.dropDlg
	ui.Watch(d.openSig.Get, func(open, _ bool) {
		a.dropDlg.Open = open
	})
	ui.Watch(d.actionSig.Get, func(act, _ dropAction) {
		a.dropDlg.Action = act
	})
	ui.Watch(d.skipEmptiedSig.Get, func(v, _ bool) {
		a.dropDlg.SkipEmptied = v
	})
	ui.Watch(d.useDestMessageSig.Get, func(v, _ bool) {
		a.dropDlg.UseDestMessage = v
	})
	ui.Watch(d.messageSig.Get, func(v, _ string) {
		a.dropDlg.Message = v
	})
	ui.Watch(d.mergeDescSig.Get, func(v, _ string) {
		a.dropDlg.MergeDesc = v
	})

	c := ui.Current()
	title := a.tr.T("drop.title")
	uikit.Dialog(d.openSig, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Key("drop-action-dialog").Style(style.Width(560))
		ui.Row().Style(
			style.Align(style.Center),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(2)) }),
		).Children(func() {
			uikit.Icon(icons.GitBranch()).Style(style.Width(16), style.Height(16), style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }))
			uikit.Text(title).Style(style.FontWeight(style.Bold), style.FontSize(15))
		})

		ui.DynamicOn(d.revSig.Get, func(_ uint64) {
			p := a.dialogProjectForOpen(a.dropDlg.ProjectID, d.openSig)
			if p == nil {
				return
			}

			srcs, srcOK := resolveDropSources(p, a.dropDlg.SourceIDs)
			targetRev := p.findRevisionByCommitID(a.dropDlg.TargetID)

			ui.ScrollView().Key("drop-action-body").Style(
				style.Width(style.Fill),
				style.Shrink(1),
				style.MinHeight(0),
				style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(2)) }),
			).Children(func() {
				// 1. 渲染源修订列表与目标修订摘要。
				a.renderDropSummary(p)
				// 2. 渲染可选的拖放操作列表。
				a.renderDropActionOptions(srcs, srcOK, targetRev)
				// 3. 按当前所选操作渲染对应参数控件。
				a.renderDropActionFields()
			})

			// 4. 渲染命令预览与确认/取消底部按钮。
			ui.Column().Style(
				style.Width(style.Fill),
				style.BorderWidth(1),
				style.BorderColor(style.Palette.Border),
				style.Dynamic(func() style.Attr {
					t := c.Theme()
					return style.Of(
						style.Padding(t.Space(1.5)),
						style.Background(a.currentTheme().ConsoleBg),
						style.Radius(t.Radius),
					)
				}),
			).Children(func() {
				ui.DynamicOn(func() string {
					return jj.FormatCommandPreview(dropActionArgs(a.currentDropDialogState())...)
				}, func(preview string) {
					uikit.Text(preview).Style(
						style.Font(func() string { return a.currentTheme().MonoFont.Family }),
						style.FontSize(12),
						style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }),
					)
				})
			})

			ui.Row().Style(
				style.Width(style.Fill),
				style.Justify(style.End),
				style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(2)) }),
			).Children(func() {
				uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).OnClick(func() {
					a.closeDropActionDialog()
				})
				ui.DynamicOn(func() bool {
					st := a.currentDropDialogState()
					selectedEnabled := srcOK && targetRev != nil && dropActionEnabled(st.Action, srcs, *targetRev)
					missingSquashMsg := st.Action == dropSquash && !st.UseDestMessage && strings.TrimSpace(st.Message) == ""
					return !selectedEnabled || missingSquashMsg
				}, func(disabled bool) {
					uikit.Button(a.tr.T("drop.confirm"), uikit.ButtonPrimary).
						Key("drop-confirm-btn").
						Disabled(disabled).
						OnClick(func() {
							st := a.dropDlg
							st.Action = d.actionSig.Peek()
							st.SkipEmptied = d.skipEmptiedSig.Peek()
							st.UseDestMessage = d.useDestMessageSig.Peek()
							st.Message = d.messageSig.Peek()
							st.MergeDesc = d.mergeDescSig.Peek()
							a.lastDropAction = st.Action
							a.closeDropActionDialog()
							a.executeDropAction(p, st)
						})
				})
			})
		})
	})
}

func (a *App) renderDropSummary(p *ProjectUIState) {
	c := ui.Current()
	uikit.Text(a.tr.Tf("drop.sources", len(a.dropDlg.SourceIDs))).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	ui.Column().Style(
		style.Width(style.Fill),
		style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(0.5)) }),
	).Children(func() {
		limit := min(len(a.dropDlg.SourceIDs), 5)
		for i := 0; i < limit; i++ {
			id := a.dropDlg.SourceIDs[i]
			uikit.Text(p.revisionLabel(id)).Style(
				style.Font(func() string { return a.currentTheme().MonoFont.Family }),
				style.FontSize(12),
				style.SingleLine(true),
				style.Ellipsis("…"),
			)
		}
		if extra := len(a.dropDlg.SourceIDs) - limit; extra > 0 {
			uikit.Text(fmt.Sprintf("…+%d", extra)).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		}
	})

	uikit.Text(a.tr.T("drop.target")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	uikit.Text(p.revisionLabel(a.dropDlg.TargetID)).Style(
		style.Font(func() string { return a.currentTheme().MonoFont.Family }),
		style.FontSize(12),
		style.SingleLine(true),
		style.Ellipsis("…"),
	)
}

func (a *App) renderDropActionOptions(srcs []jj.Revision, srcOK bool, targetRev *jj.Revision) {
	c := ui.Current()
	d := &a.dropDlg
	ui.Column().Key("drop-actions-list").Style(
		style.Width(style.Fill),
		style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
	).Children(func() {
		for _, act := range allDropActions {
			action := act
			enabled := srcOK && targetRev != nil && dropActionEnabled(action, srcs, *targetRev)
			actTitle := a.tr.T("drop.act." + string(action))
			actHint := a.tr.T("drop.act." + string(action) + ".hint")
			ui.DynamicOn(func() bool {
				return d.actionSig.Get() == action
			}, func(selected bool) {
				variant := uikit.ButtonOutline
				if selected {
					variant = uikit.ButtonPrimary
				}
				uikit.Button("", variant).
					Key("drop-act-"+string(action)).
					Style(
						style.Width(style.Fill),
						style.Justify(style.Start),
						style.Dynamic(func() style.Attr {
							t := c.Theme()
							return style.Padding(t.Space(1), t.Space(2))
						}),
					).
					Label(actTitle).
					Disabled(!enabled).
					OnClick(func() {
						d.actionSig.Set(action)
					}).
					Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
							uikit.Text(actTitle).Style(style.FontWeight(style.Bold), style.FontSize(13), style.SingleLine(true), style.Ellipsis("…"))
							uikit.Text(actHint).Style(
								style.FontSize(11),
								style.SingleLine(true),
								style.Ellipsis("…"),
								style.Dynamic(func() style.Attr {
									hintClr := c.Theme().TextMuted
									if selected {
										hintClr = c.Theme().AccentText.Alpha(0.85)
									}
									return style.TextColor(hintClr)
								}),
							)
						})
					})
			})
		}
	})
}

func (a *App) renderDropActionFields() {
	d := &a.dropDlg
	ui.Show(func() bool {
		return isRebaseDropAction(d.actionSig.Get())
	}, func() {
		uikit.Checkbox(d.skipEmptiedSig, a.tr.T("drop.skip_emptied")).Key("drop-skip-emptied")
	})
	ui.Show(func() bool {
		return d.actionSig.Get() == dropSquash
	}, func() {
		uikit.Checkbox(d.useDestMessageSig, a.tr.T("drop.use_dest_msg")).Key("drop-use-dest")
		ui.Show(func() bool {
			return !d.useDestMessageSig.Get()
		}, func() {
			ui.Column().Key("drop-squash-msg-wrap").Style(style.Width(style.Fill)).Children(func() {
				uikit.TextArea(d.messageSig).
					Placeholder(a.tr.T("dialog.squash.msg_placeholder")).
					Lines(3, 5).
					Style(style.Width(style.Fill))
			})
		})
	})
	ui.Show(func() bool {
		return d.actionSig.Get() == dropMerge
	}, func() {
		uikit.Text(a.tr.T("drop.merge_desc")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		ui.Column().Key("drop-merge-desc-wrap").Style(style.Width(style.Fill)).Children(func() {
			uikit.TextInput(d.mergeDescSig).
				Placeholder(a.tr.T("dialog.merge.desc_placeholder")).
				Style(style.Width(style.Fill))
		})
	})
}

func (a *App) executeDropAction(p *ProjectUIState, st DropActionDialogState) {
	if p == nil || a.activeProject() != p || p.Loading {
		a.setError(a.tr.T("node.changed"))
		return
	}
	if a.blockIfDirtyDraft(p) {
		return
	}
	srcs, ok := resolveDropSources(p, st.SourceIDs)
	targetRev := p.findRevisionByCommitID(st.TargetID)
	if !ok || targetRev == nil || !dropActionEnabled(st.Action, srcs, *targetRev) {
		a.setError(a.tr.T("node.changed"))
		return
	}

	srcExpr := srcRevset(st.SourceIDs)
	switch {
	case isRebaseDropAction(st.Action):
		mode := "revision"
		if st.Action == dropRebaseSource {
			mode = "source"
		}
		destMode := "onto"
		switch st.Action {
		case dropInsertAfter:
			destMode = "after"
		case dropInsertBefore:
			destMode = "before"
		}
		opts := jj.RebaseOptions{
			Mode:           mode,
			TargetCommitID: srcExpr,
			DestMode:       destMode,
			DestRev:        st.TargetID,
			SkipEmptied:    st.SkipEmptied,
		}
		a.guardNonSelfRewrite(p, rebaseAffectedRevset(opts.Mode, opts.DestMode, opts.TargetCommitID, opts.DestRev), func() {
			a.execRebase(p, opts)
		})
	case st.Action == dropSquash:
		opts := jj.SquashOptions{
			FromCommitID:   srcExpr,
			IntoCommitID:   st.TargetID,
			UseDestMessage: st.UseDestMessage,
			Message:        st.Message,
		}
		a.guardNonSelfRewrite(p, squashAffectedRevset(p, opts.FromCommitID, opts.IntoCommitID), func() {
			a.execSquash(p, opts)
		})
	case st.Action == dropMerge:
		a.runMergeWithGuard(p, mergeParents(st), st.MergeDesc)
	}
}
