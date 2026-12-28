package uiapp

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/jj"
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
	Open           bool
	ProjectID      string
	SourceIDs      []string
	TargetID       string
	Action         dropAction
	SkipEmptied    bool
	UseDestMessage bool
	Message        string
	MergeDesc      string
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

func (a *App) configureLogDrag(p *ProjectUIState, visRevs []jj.Revision) {
	p.LogList.DragRows = func(rows []int) any {
		if p.Loading || len(rows) == 0 {
			return nil
		}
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
	}
	p.LogList.DragLabel = func(rows []int) string {
		if len(rows) == 0 {
			return ""
		}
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
	}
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
	a.dropDlg = DropActionDialogState{
		Open:           true,
		ProjectID:      p.ID,
		SourceIDs:      slices.Clone(d.CommitIDs),
		TargetID:       target.CommitID,
		Action:         act,
		UseDestMessage: true,
	}
}

func isRebaseDropAction(act dropAction) bool {
	switch act {
	case dropRebaseOnto, dropRebaseSource, dropInsertAfter, dropInsertBefore:
		return true
	default:
		return false
	}
}

func (a *App) renderDropActionDialog(c *ui.Context) {
	t := c.Theme()
	title := a.tr.T("drop.title")
	components.Dialog(c.Key("drop-action-dialog"), &a.dropDlg.Open, components.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Width(560)
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.GitBranch()).Size(16, 16).TextColor(a.theme.SelectedAccent)
			components.Text(c, title).Bold().FontSize(15)
		})

		p := a.dialogProject(a.dropDlg.ProjectID, &a.dropDlg.Open)
		if p == nil {
			return
		}

		srcs, srcOK := resolveDropSources(p, a.dropDlg.SourceIDs)
		targetRev := p.findRevisionByCommitID(a.dropDlg.TargetID)

		ui.Scroll(c.Key("drop-action-body")).FillWidth().Shrink(1).MinHeight(0).Gap(t.Space(2)).Children(func() {
			// 1. 渲染源修订列表与目标修订摘要。
			a.renderDropSummary(c, p)
			// 2. 渲染可选的拖放操作列表。
			a.renderDropActionOptions(c, srcs, srcOK, targetRev)
			// 3. 按当前所选操作渲染对应参数控件。
			a.renderDropActionFields(c)
		})

		// 4. 渲染命令预览与确认/取消底部按钮。
		preview := jj.FormatCommandPreview(dropActionArgs(a.dropDlg)...)
		ui.Column(c).FillWidth().Padding(t.Space(1.5)).Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Text(c, preview).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(a.theme.SelectedAccent)
		})

		selectedEnabled := srcOK && targetRev != nil && dropActionEnabled(a.dropDlg.Action, srcs, *targetRev)
		missingSquashMsg := a.dropDlg.Action == dropSquash && !a.dropDlg.UseDestMessage && strings.TrimSpace(a.dropDlg.Message) == ""
		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(2)).Children(func() {
			if components.Button(c, a.tr.T("dialog.cancel"), components.ButtonSecondary).Clicked() {
				a.dropDlg.Open = false
			}
			if components.Button(c.Key("drop-confirm-btn"), a.tr.T("drop.confirm"), components.ButtonPrimary).
				Disabled(!selectedEnabled || missingSquashMsg).Clicked() {
				st := a.dropDlg
				a.lastDropAction = st.Action
				a.dropDlg.Open = false
				a.executeDropAction(p, st)
			}
		})
	})
}

func (a *App) renderDropSummary(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	components.Text(c, a.tr.Tf("drop.sources", len(a.dropDlg.SourceIDs))).FontSize(12).TextColor(t.TextMuted)
	ui.Column(c).FillWidth().Gap(t.Space(0.5)).Children(func() {
		limit := min(len(a.dropDlg.SourceIDs), 5)
		for i := 0; i < limit; i++ {
			id := a.dropDlg.SourceIDs[i]
			components.Text(c, p.revisionLabel(id)).Font(a.theme.MonoFont.Family).FontSize(12).SingleLine().Ellipsis("…")
		}
		if extra := len(a.dropDlg.SourceIDs) - limit; extra > 0 {
			components.Text(c, fmt.Sprintf("…+%d", extra)).FontSize(12).TextColor(t.TextMuted)
		}
	})

	components.Text(c, a.tr.T("drop.target")).FontSize(12).TextColor(t.TextMuted)
	components.Text(c, p.revisionLabel(a.dropDlg.TargetID)).Font(a.theme.MonoFont.Family).FontSize(12).SingleLine().Ellipsis("…")
}

func (a *App) renderDropActionOptions(c *ui.Context, srcs []jj.Revision, srcOK bool, targetRev *jj.Revision) {
	t := c.Theme()
	ui.Column(c.Key("drop-actions-list")).FillWidth().Gap(t.Space(1)).Children(func() {
		for _, act := range allDropActions {
			action := act
			enabled := srcOK && targetRev != nil && dropActionEnabled(action, srcs, *targetRev)
			selected := a.dropDlg.Action == action
			variant := components.ButtonOutline
			if selected {
				variant = components.ButtonPrimary
			}
			actTitle := a.tr.T("drop.act." + string(action))
			actHint := a.tr.T("drop.act." + string(action) + ".hint")
			hintClr := t.TextMuted
			if selected {
				hintClr = t.AccentText.Alpha(0.85)
			}
			btn := components.Button(c.Key("drop-act-"+string(action)), "", variant).
				Label(actTitle).
				FillWidth().
				Justify(ui.Start).
				Padding(t.Space(1), t.Space(2)).
				Disabled(!enabled).
				OnClick(func() {
					a.dropDlg.Action = action
				})
			btn.Children(func() {
				ui.Column(c).FillWidth().Gap(2).Children(func() {
					components.Text(c, actTitle).Bold().FontSize(13).SingleLine().Ellipsis("…")
					components.Text(c, actHint).FontSize(11).TextColor(hintClr).SingleLine().Ellipsis("…")
				})
			})
		}
	})
}

func (a *App) renderDropActionFields(c *ui.Context) {
	t := c.Theme()
	switch {
	case isRebaseDropAction(a.dropDlg.Action):
		components.Checkbox(c.Key("drop-skip-emptied"), &a.dropDlg.SkipEmptied, a.tr.T("drop.skip_emptied"))
	case a.dropDlg.Action == dropSquash:
		components.Checkbox(c.Key("drop-use-dest"), &a.dropDlg.UseDestMessage, a.tr.T("drop.use_dest_msg"))
		if !a.dropDlg.UseDestMessage {
			ui.Column(c).Key("drop-squash-msg-wrap").FillWidth().Children(func() {
				components.TextBox(c, &a.dropDlg.Message, components.TextBoxOptions{Multiline: true}).
					Placeholder(a.tr.T("dialog.squash.msg_placeholder")).
					Lines(3, 5).FillWidth()
			})
		}
	case a.dropDlg.Action == dropMerge:
		components.Text(c, a.tr.T("drop.merge_desc")).FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Key("drop-merge-desc-wrap").FillWidth().Children(func() {
			components.TextBox(c, &a.dropDlg.MergeDesc, components.TextBoxOptions{}).
				Placeholder(a.tr.T("dialog.merge.desc_placeholder")).FillWidth()
		})
	}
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
