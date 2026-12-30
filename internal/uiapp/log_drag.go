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

func (a *App) renderDropActionDialog() {
	c := ui.Current()
	t := c.Theme()
	title := a.tr.T("drop.title")
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	uikit.Dialog(c.Key("drop-action-dialog"), &a.dropDlg.Open, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Width(560)
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Gap(t.Space(2)), style.Align(style.Center)).Children(func() {
			uikit.Icon(icons.GitBranch()).Size(16, 16).TextColor(a.theme.SelectedAccent)
			uikit.Text(title).Bold().FontSize(15)
		})

		p := a.dialogProject(a.dropDlg.ProjectID, &a.dropDlg.Open)
		if p == nil {
			return
		}

		srcs, srcOK := resolveDropSources(p, a.dropDlg.SourceIDs)
		targetRev := p.findRevisionByCommitID(a.dropDlg.TargetID)

		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.ScrollView().Key("drop-action-body").Style(style.Width(style.Fill), style.Shrink(1), style.MinHeight(0), style.Gap(t.Space(2))).Children(func() {
			// 1. 渲染源修订列表与目标修订摘要。
			a.renderDropSummary(p)
			// 2. 渲染可选的拖放操作列表。
			a.renderDropActionOptions(srcs, srcOK, targetRev)
			// 3. 按当前所选操作渲染对应参数控件。
			a.renderDropActionFields()
		})

		// 4. 渲染命令预览与确认/取消底部按钮。
		preview := jj.FormatCommandPreview(dropActionArgs(a.dropDlg)...)
		// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(a.theme.ConsoleBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(1.5)), style.Background(a.theme.ConsoleBg), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(t.Radius)).Children(func() {
			uikit.Text(preview).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(a.theme.SelectedAccent)
		})

		selectedEnabled := srcOK && targetRev != nil && dropActionEnabled(a.dropDlg.Action, srcs, *targetRev)
		missingSquashMsg := a.dropDlg.Action == dropSquash && !a.dropDlg.UseDestMessage && strings.TrimSpace(a.dropDlg.Message) == ""
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(t.Space(2))).Children(func() {
			if uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).Clicked() {
				a.dropDlg.Open = false
			}
			if uikit.Button(c.Key("drop-confirm-btn"), a.tr.T("drop.confirm"), uikit.ButtonPrimary).
				Disabled(!selectedEnabled || missingSquashMsg).Clicked() {
				st := a.dropDlg
				a.lastDropAction = st.Action
				a.dropDlg.Open = false
				a.executeDropAction(p, st)
			}
		})
	})
}

func (a *App) renderDropSummary(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	uikit.Text(a.tr.Tf("drop.sources", len(a.dropDlg.SourceIDs))).FontSize(12).TextColor(style.Palette.TextMuted)
	// TODO(mygo 1.0): .Gap(t.Space(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(0.5))).Children(func() {
		limit := min(len(a.dropDlg.SourceIDs), 5)
		for i := 0; i < limit; i++ {
			id := a.dropDlg.SourceIDs[i]
			uikit.Text(p.revisionLabel(id)).Font(a.theme.MonoFont.Family).FontSize(12).SingleLine().Ellipsis("…")
		}
		if extra := len(a.dropDlg.SourceIDs) - limit; extra > 0 {
			uikit.Text(fmt.Sprintf("…+%d", extra)).FontSize(12).TextColor(style.Palette.TextMuted)
		}
	})

	uikit.Text(a.tr.T("drop.target")).FontSize(12).TextColor(style.Palette.TextMuted)
	uikit.Text(p.revisionLabel(a.dropDlg.TargetID)).Font(a.theme.MonoFont.Family).FontSize(12).SingleLine().Ellipsis("…")
}

func (a *App) renderDropActionOptions(srcs []jj.Revision, srcOK bool, targetRev *jj.Revision) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("drop-actions-list").Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, act := range allDropActions {
			action := act
			enabled := srcOK && targetRev != nil && dropActionEnabled(action, srcs, *targetRev)
			selected := a.dropDlg.Action == action
			variant := uikit.ButtonOutline
			if selected {
				variant = uikit.ButtonPrimary
			}
			actTitle := a.tr.T("drop.act." + string(action))
			actHint := a.tr.T("drop.act." + string(action) + ".hint")
			hintClr := style.Palette.TextMuted
			if selected {
				hintClr = style.Palette.AccentText.Alpha(0.85)
			}
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			btn := uikit.Button(c.Key("drop-act-"+string(action)), "", variant).
				Label(actTitle).
				FillWidth().
				Justify(style.Start).
				Padding(t.Space(1), t.Space(2)).
				Disabled(!enabled).
				OnClick(func() {
					a.dropDlg.Action = action
				})
			btn.Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
					uikit.Text(actTitle).Bold().FontSize(13).SingleLine().Ellipsis("…")
					uikit.Text(actHint).FontSize(11).TextColor(hintClr).SingleLine().Ellipsis("…")
				})
			})
		}
	})
}

func (a *App) renderDropActionFields() {
	c := ui.Current()
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case isRebaseDropAction(a.dropDlg.Action):
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		uikit.Checkbox(c.Key("drop-skip-emptied"), &a.dropDlg.SkipEmptied, a.tr.T("drop.skip_emptied"))
	case a.dropDlg.Action == dropSquash:
		uikit.Checkbox(c.Key("drop-use-dest"), &a.dropDlg.UseDestMessage, a.tr.T("drop.use_dest_msg"))
		if !a.dropDlg.UseDestMessage {
			ui.Column().Key("drop-squash-msg-wrap").Style(style.Width(style.Fill)).Children(func() {
				uikit.TextBox(&a.dropDlg.Message, uikit.TextBoxOptions{Multiline: true}).
					Placeholder(a.tr.T("dialog.squash.msg_placeholder")).
					Lines(3, 5).FillWidth()
			})
		}
	case a.dropDlg.Action == dropMerge:
		uikit.Text(a.tr.T("drop.merge_desc")).FontSize(12).TextColor(style.Palette.TextMuted)
		ui.Column().Key("drop-merge-desc-wrap").Style(style.Width(style.Fill)).Children(func() {
			uikit.TextBox(&a.dropDlg.MergeDesc, uikit.TextBoxOptions{}).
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
