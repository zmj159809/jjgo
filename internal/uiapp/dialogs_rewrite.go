package uiapp

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/jj"
)

// SquashDialogState 保存 jj squash 的状态。
type SquashDialogState struct {
	Open           bool
	ProjectID      string
	FromCommitID   string
	FromLabel      string
	IntoCommitID   string // "" 表示直接父提交（-r）
	Paths          []string
	UseDestMessage bool
	Message        string
	KeepEmptied    bool
}

type splitFileItem struct {
	Path    string
	Checked bool
}

// SplitDialogState 保存非交互式基于文件的 jj split 状态。
type SplitDialogState struct {
	Open        bool
	ProjectID   string
	CommitID    string
	SourceLabel string
	Files       []splitFileItem
	Message     string
	Parallel    bool
}

// RebaseDialogState 保存 jj rebase 的状态。
type RebaseDialogState struct {
	Open            bool
	ProjectID       string
	TargetCommitID  string
	TargetLabel     string
	Mode            string // "revision"、"source"、"branch"
	DestMode        string // "onto"、"after"、"before"
	DestRev         string
	SkipEmptied     bool
	SimplifyParents bool
}

// DuplicateDialogState 保存 jj duplicate 目标选择弹窗的状态。
type DuplicateDialogState struct {
	Open        bool
	ProjectID   string
	CommitID    string
	SourceLabel string
	DestMode    string // "onto"、"after"、"before"
	DestRev     string
}

// MergeDialogState 保存创建多父合并修订（jj new <p1> <p2> ...）的状态。
type MergeDialogState struct {
	Open         bool
	ProjectID    string
	TargetRev    string
	SourceRev    string
	ExtraSources []string
	Description  string
}

func (a *App) openSquashDialog(p *ProjectUIState, rev jj.Revision, paths []string) {
	if p == nil {
		return
	}
	a.squashDlg = SquashDialogState{
		Open:           true,
		ProjectID:      p.ID,
		FromCommitID:   rev.CommitID,
		FromLabel:      p.revisionLabel(rev.CommitID),
		IntoCommitID:   "",
		Paths:          append([]string(nil), paths...),
		UseDestMessage: true,
		Message:        "",
	}
}

func (a *App) renderSquashDialog(c *ui.Context) {
	t := c.Theme()
	title := a.tr.T("dialog.squash.title")
	components.Dialog(c.Key("squash-dialog"), &a.squashDlg.Open, components.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Width(520)
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.Layers()).Size(16, 16).TextColor(a.theme.SelectedAccent)
			components.Text(c, title).Bold().FontSize(15)
		})

		components.Text(c, a.tr.T("dialog.squash.from_label")).FontSize(12).TextColor(t.TextMuted)
		components.Text(c, a.squashDlg.FromLabel).Font(a.theme.MonoFont.Family).SingleLine().Ellipsis("…")

		p := a.dialogProject(a.squashDlg.ProjectID, &a.squashDlg.Open)
		if p == nil {
			return
		}

		components.Text(c, a.tr.T("dialog.squash.into_label")).FontSize(12).TextColor(t.TextMuted)
		destLabel := a.tr.T("dialog.squash.parent_default")
		if a.squashDlg.IntoCommitID != "" && p != nil {
			destLabel = p.revisionLabel(a.squashDlg.IntoCommitID)
		}
		sel := components.Select(c.Key("squash-dest-select"), &a.squashDlg.IntoCommitID)
		sel.Trigger.FillWidth().Children(func() {
			components.Text(c, destLabel).SingleLine().Ellipsis("…")
		})
		sel.Popup(func(_ ui.Element) {
			parentOpt := sel.Item("")
			parentOpt.Children(func() {
				components.Text(c, a.tr.T("dialog.squash.parent_default")).SingleLine()
			})
			if p != nil {
				for _, cand := range p.mutableDestCandidates(a.squashDlg.FromCommitID) {
					item := sel.Item(cand.CommitID)
					label := p.revisionLabel(cand.CommitID)
					item.Children(func() {
						components.Text(c, label).SingleLine().Ellipsis("…")
					})
				}
			}
		})

		scopeText := a.tr.T("dialog.squash.scope_all")
		if len(a.squashDlg.Paths) > 0 {
			scopeText = a.tr.Tf("dialog.squash.scope_files", len(a.squashDlg.Paths))
		}
		components.Text(c, scopeText).FontSize(12).TextColor(a.theme.SelectedAccent)

		components.Checkbox(c.Key("squash-use-dest"), &a.squashDlg.UseDestMessage, a.tr.T("dialog.squash.use_dest_msg"))
		if !a.squashDlg.UseDestMessage {
			components.Text(c, a.tr.T("dialog.squash.msg_label")).FontSize(12).TextColor(t.TextMuted)
			ui.Column(c).Key("squash-msg-wrap").FillWidth().Children(func() {
				components.TextBox(c, &a.squashDlg.Message, components.TextBoxOptions{Multiline: true}).
					Placeholder(a.tr.T("dialog.squash.msg_placeholder")).
					Lines(3, 5).FillWidth()
			})
		}
		components.Checkbox(c.Key("squash-keep-emptied"), &a.squashDlg.KeepEmptied, a.tr.T("dialog.squash.keep_emptied"))

		opts := jj.SquashOptions{
			FromCommitID:   a.squashDlg.FromCommitID,
			IntoCommitID:   a.squashDlg.IntoCommitID,
			Paths:          a.squashDlg.Paths,
			Message:        a.squashDlg.Message,
			UseDestMessage: a.squashDlg.UseDestMessage,
			KeepEmptied:    a.squashDlg.KeepEmptied,
		}
		ui.Column(c).FillWidth().Padding(t.Space(1.5)).Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Text(c, jj.FormatCommandPreview(jj.SquashArgs(opts)...)).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(a.theme.SelectedAccent)
		})

		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(2)).Children(func() {
			if components.Button(c, a.tr.T("dialog.cancel"), components.ButtonSecondary).Clicked() {
				a.squashDlg.Open = false
			}
			blocked := p == nil || p.Loading
			if components.Button(c, a.tr.T("dialog.squash.confirm"), components.ButtonPrimary).Disabled(blocked).Clicked() && !blocked {
				a.squashDlg.Open = false
				if p != nil {
					a.guardNonSelfRewrite(p, squashAffectedRevset(p, opts.FromCommitID, opts.IntoCommitID), func() {
						a.execSquash(p, opts)
					})
				}
			}
		})
	})
}

func (a *App) openSplitDialog(p *ProjectUIState, rev jj.Revision, prechecked []string) {
	if p == nil {
		return
	}
	checkedSet := make(map[string]bool, len(prechecked))
	for _, path := range prechecked {
		checkedSet[path] = true
	}

	var items []splitFileItem
	if p.WorkingCopy != nil && p.WorkingCopy.CommitID == rev.CommitID && len(p.WCFiles) > 0 {
		for _, f := range p.WCFiles {
			items = append(items, splitFileItem{Path: f.Path, Checked: checkedSet[f.Path]})
		}
	} else if rev.CommitID == p.SelectedCommitID && len(p.Files) > 0 {
		for _, f := range p.Files {
			items = append(items, splitFileItem{Path: f.Path, Checked: checkedSet[f.Path]})
		}
	}

	msg := strings.TrimRight(rev.Description, "\r\n")
	if msg == "" {
		msg = "split change"
	}

	a.splitDlg = SplitDialogState{
		Open:        true,
		ProjectID:   p.ID,
		CommitID:    rev.CommitID,
		SourceLabel: p.revisionLabel(rev.CommitID),
		Files:       items,
		Message:     msg,
	}

	// 若从 Log 对话框打开尚未加载文件的修订，则重新拉取其文件列表。
	if len(items) == 0 && p.Project != nil && p.OpID != "" {
		client := p.Project.Client
		opID := p.OpID
		cid := rev.CommitID
		a.goBG(func() {
			files, err := client.RevisionFiles(context.Background(), opID, cid)
			if err != nil {
				return
			}
			a.postUI(func() {
				if !a.splitDlg.Open || a.splitDlg.CommitID != cid {
					return
				}
				var loaded []splitFileItem
				for _, f := range files {
					loaded = append(loaded, splitFileItem{Path: f.Path, Checked: checkedSet[f.Path]})
				}
				a.splitDlg.Files = loaded
			})
		})
	}
}

func (a *App) renderSplitDialog(c *ui.Context) {
	t := c.Theme()
	title := a.tr.T("dialog.split.title")
	components.Dialog(c.Key("split-dialog"), &a.splitDlg.Open, components.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Width(540)
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.Scissors()).Size(16, 16).TextColor(a.theme.SelectedAccent)
			components.Text(c, title).Bold().FontSize(15)
		})

		components.Text(c, a.tr.T("dialog.split.source_label")).FontSize(12).TextColor(t.TextMuted)
		components.Text(c, a.splitDlg.SourceLabel).Font(a.theme.MonoFont.Family).SingleLine().Ellipsis("…")

		components.Text(c, a.tr.T("dialog.split.files_label")).FontSize(12).TextColor(t.TextMuted)
		ui.Scroll(c).FillWidth().Height(150).Padding(t.Space(1.5)).Gap(t.Space(1)).
			Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Children(func() {
			for i := range a.splitDlg.Files {
				item := &a.splitDlg.Files[i]
				components.Checkbox(c.Key("split-file-"+item.Path), &item.Checked, item.Path)
			}
		})

		var selectedPaths []string
		for _, item := range a.splitDlg.Files {
			if item.Checked {
				selectedPaths = append(selectedPaths, item.Path)
			}
		}
		if len(selectedPaths) == 0 {
			components.Text(c, a.tr.T("dialog.split.need_files")).FontSize(12).TextColor(t.Warning)
		}

		components.Text(c, a.tr.T("dialog.split.msg_label")).FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Key("split-msg-wrap").FillWidth().Children(func() {
			components.TextBox(c, &a.splitDlg.Message, components.TextBoxOptions{Multiline: true}).
				Placeholder(a.tr.T("dialog.split.msg_placeholder")).
				Lines(2, 4).FillWidth()
		})

		components.Checkbox(c.Key("split-parallel"), &a.splitDlg.Parallel, a.tr.T("dialog.split.parallel"))

		opts := jj.SplitOptions{
			CommitID: a.splitDlg.CommitID,
			Paths:    selectedPaths,
			Message:  a.splitDlg.Message,
			Parallel: a.splitDlg.Parallel,
		}
		ui.Column(c).FillWidth().Padding(t.Space(1.5)).Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Text(c, jj.FormatCommandPreview(jj.SplitArgs(opts)...)).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(a.theme.SelectedAccent)
		})

		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(2)).Children(func() {
			if components.Button(c, a.tr.T("dialog.cancel"), components.ButtonSecondary).Clicked() {
				a.splitDlg.Open = false
			}
			p := a.dialogProject(a.splitDlg.ProjectID, &a.splitDlg.Open)
			valid := p != nil && !p.Loading && len(selectedPaths) != 0
			if components.Button(c, a.tr.T("dialog.split.confirm"), components.ButtonPrimary).
				Disabled(!valid).Clicked() && valid {
				a.splitDlg.Open = false
				if p != nil {
					a.execSplit(p, opts)
				}
			}
		})
	})
}

func (a *App) openRebaseDialog(p *ProjectUIState, rev jj.Revision) {
	if p == nil {
		return
	}
	defaultDest := ""
	for _, bm := range p.localBookmarks() {
		if bm.TargetCommitID != "" && bm.TargetCommitID != rev.CommitID {
			defaultDest = bm.Name
			break
		}
	}
	a.rebaseDlg = RebaseDialogState{
		Open:           true,
		ProjectID:      p.ID,
		TargetCommitID: rev.CommitID,
		TargetLabel:    p.revisionLabel(rev.CommitID),
		Mode:           "revision",
		DestMode:       "onto",
		DestRev:        defaultDest,
	}
}

func (a *App) renderRebaseDialog(c *ui.Context) {
	t := c.Theme()
	title := a.tr.T("dialog.rebase.title")
	components.Dialog(c.Key("rebase-dialog"), &a.rebaseDlg.Open, components.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Width(540)
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.GitBranch()).Size(16, 16).TextColor(a.theme.SelectedAccent)
			components.Text(c, title).Bold().FontSize(15)
		})

		// 1. 渲染目标修订信息与变基模式/目标方式选择器。
		components.Text(c, a.tr.T("dialog.rebase.target_label")).FontSize(12).TextColor(t.TextMuted)
		components.Text(c, a.rebaseDlg.TargetLabel).Font(a.theme.MonoFont.Family).SingleLine().Ellipsis("…")
		a.renderRebaseModeSelectors(c)

		// 2. 渲染目标修订输入框与快捷书签芯片。
		components.Text(c, a.tr.T("dialog.rebase.dest_label")).FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Key("rebase-dest-wrap").FillWidth().Children(func() {
			components.TextBox(c, &a.rebaseDlg.DestRev, components.TextBoxOptions{}).
				Placeholder(a.tr.T("dialog.rebase.dest_placeholder")).
				FillWidth().AutoFocus()
		})
		p := a.dialogProject(a.rebaseDlg.ProjectID, &a.rebaseDlg.Open)
		if p == nil {
			return
		}
		a.renderQuickBookmarkChips(c, p, "rebase-pick-", 6, func(name string) {
			a.rebaseDlg.DestRev = name
		})

		// 3. 渲染附加选项、命令预览及底部操作按钮。
		components.Checkbox(c.Key("rebase-skip-emptied"), &a.rebaseDlg.SkipEmptied, a.tr.T("dialog.rebase.skip_emptied"))
		components.Checkbox(c.Key("rebase-simplify"), &a.rebaseDlg.SimplifyParents, a.tr.T("dialog.rebase.simplify_parents"))

		opts := jj.RebaseOptions{
			Mode:            a.rebaseDlg.Mode,
			TargetCommitID:  a.rebaseDlg.TargetCommitID,
			DestMode:        a.rebaseDlg.DestMode,
			DestRev:         a.rebaseDlg.DestRev,
			SkipEmptied:     a.rebaseDlg.SkipEmptied,
			SimplifyParents: a.rebaseDlg.SimplifyParents,
		}
		ui.Column(c).FillWidth().Padding(t.Space(1.5)).Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Text(c, jj.FormatCommandPreview(jj.RebaseArgs(opts)...)).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(a.theme.SelectedAccent)
		})

		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(2)).Children(func() {
			if components.Button(c, a.tr.T("dialog.cancel"), components.ButtonSecondary).Clicked() {
				a.rebaseDlg.Open = false
			}
			valid := !p.Loading && strings.TrimSpace(a.rebaseDlg.DestRev) != ""
			if components.Button(c, a.tr.T("dialog.rebase.confirm"), components.ButtonPrimary).
				Disabled(!valid).Clicked() && valid {
				a.rebaseDlg.Open = false
				a.guardNonSelfRewrite(p, rebaseAffectedRevset(opts.Mode, opts.DestMode, opts.TargetCommitID, opts.DestRev), func() {
					a.execRebase(p, opts)
				})
			}
		})
	})
}

func (a *App) renderRebaseModeSelectors(c *ui.Context) {
	t := c.Theme()
	components.Text(c, a.tr.T("dialog.rebase.mode_label")).FontSize(12).TextColor(t.TextMuted)
	modeSel := components.Select(c.Key("rebase-mode-select"), &a.rebaseDlg.Mode)
	modeLabel := func(m string) string {
		switch m {
		case "source":
			return a.tr.T("dialog.rebase.mode_source")
		case "branch":
			return a.tr.T("dialog.rebase.mode_branch")
		default:
			return a.tr.T("dialog.rebase.mode_revision")
		}
	}
	modeSel.Trigger.FillWidth().Children(func() {
		components.Text(c, modeLabel(a.rebaseDlg.Mode)).SingleLine()
	})
	modeSel.Popup(func(_ ui.Element) {
		for _, m := range []string{"revision", "source", "branch"} {
			item := modeSel.Item(m)
			item.Children(func() { components.Text(c, modeLabel(m)).SingleLine() })
		}
	})

	components.Text(c, a.tr.T("dialog.rebase.dest_mode_label")).FontSize(12).TextColor(t.TextMuted)
	destModeSel := components.Select(c.Key("rebase-destmode-select"), &a.rebaseDlg.DestMode)
	destModeLabel := func(m string) string {
		switch m {
		case "after":
			return a.tr.T("dialog.rebase.dest_after")
		case "before":
			return a.tr.T("dialog.rebase.dest_before")
		default:
			return a.tr.T("dialog.rebase.dest_onto")
		}
	}
	destModeSel.Trigger.FillWidth().Children(func() {
		components.Text(c, destModeLabel(a.rebaseDlg.DestMode)).SingleLine()
	})
	destModeSel.Popup(func(_ ui.Element) {
		for _, m := range []string{"onto", "after", "before"} {
			item := destModeSel.Item(m)
			item.Children(func() { components.Text(c, destModeLabel(m)).SingleLine() })
		}
	})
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

func (a *App) renderMergeDialog(c *ui.Context) {
	t := c.Theme()
	title := a.tr.T("dialog.merge.title")
	components.Dialog(c.Key("merge-dialog"), &a.mergeDlg.Open, components.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Width(540)
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.GitMerge()).Size(16, 16).TextColor(a.theme.SelectedAccent)
			components.Text(c, title).Bold().FontSize(15)
		})

		p := a.dialogProject(a.mergeDlg.ProjectID, &a.mergeDlg.Open)
		if p == nil {
			return
		}

		// 1. 渲染目标修订输入与快捷书签芯片。
		components.Text(c, a.tr.T("dialog.merge.target")).FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Key("merge-target-wrap").FillWidth().Children(func() {
			components.TextBox(c, &a.mergeDlg.TargetRev, components.TextBoxOptions{}).FillWidth()
		})
		a.renderQuickBookmarkChips(c, p, "merge-tgt-", 5, func(name string) {
			a.mergeDlg.TargetRev = name
		})

		// 2. 渲染来源修订输入与快捷书签芯片。
		components.Text(c, a.tr.T("dialog.merge.source")).FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Key("merge-source-wrap").FillWidth().Children(func() {
			components.TextBox(c, &a.mergeDlg.SourceRev, components.TextBoxOptions{}).FillWidth().AutoFocus()
		})
		a.renderQuickBookmarkChips(c, p, "merge-src-", 5, func(name string) {
			a.mergeDlg.SourceRev = name
		})

		// 3. 渲染附加父提交列表（删除操作延迟至循环外执行）。
		a.renderMergeExtraSources(c, p)

		// 4. 渲染合并描述、命令预览与底部操作按钮。
		components.Text(c, a.tr.T("dialog.merge.desc")).FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Key("merge-desc-wrap").FillWidth().Children(func() {
			components.TextBox(c, &a.mergeDlg.Description, components.TextBoxOptions{}).
				Placeholder(a.tr.T("dialog.merge.desc_placeholder")).FillWidth()
		})

		parents := mergeDialogParents(a.mergeDlg)
		cmdPreview := jj.FormatCommandPreview(jj.MergeParentsArgs(parents, "")...)
		ui.Column(c).FillWidth().Padding(t.Space(1.5)).Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Text(c, cmdPreview).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(a.theme.SelectedAccent)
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
				a.runMergeWithGuard(p, parents, desc)
			}
		})
	})
}

func (a *App) renderMergeExtraSources(c *ui.Context, p *ProjectUIState) {
	if len(a.mergeDlg.ExtraSources) == 0 {
		return
	}
	t := c.Theme()
	removeIdx := -1
	ui.Scroll(c.Key("merge-extra-list")).FillWidth().MaxHeight(140).Gap(t.Space(1)).Children(func() {
		for i, id := range a.mergeDlg.ExtraSources {
			idx := i
			commitID := id
			label := p.revisionLabel(commitID)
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

func (a *App) openDuplicateDialog(p *ProjectUIState, rev jj.Revision) {
	if p == nil || rev.CommitID == "" {
		return
	}
	a.duplicateDlg = DuplicateDialogState{
		Open:        true,
		ProjectID:   p.ID,
		CommitID:    rev.CommitID,
		SourceLabel: p.revisionLabel(rev.CommitID),
		DestMode:    "onto",
		DestRev:     "@-",
	}
}

func (a *App) renderDuplicateDialog(c *ui.Context) {
	t := c.Theme()
	title := a.tr.T("dialog.duplicate.title")
	components.Dialog(c.Key("duplicate-dialog"), &a.duplicateDlg.Open, components.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Width(540)
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.Copy()).Size(16, 16).TextColor(a.theme.SelectedAccent)
			components.Text(c, title).Bold().FontSize(15)
		})

		components.Text(c, a.tr.T("dialog.duplicate.source_label")).FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).FillWidth().Padding(t.Space(1.25), t.Space(2)).Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Text(c, a.duplicateDlg.SourceLabel).Font(a.theme.MonoFont.Family).FontSize(12.5).SingleLine().Ellipsis("…")
		})

		a.renderDuplicateDestModeSelector(c)

		components.Text(c, a.tr.T("dialog.duplicate.dest_label")).FontSize(12).TextColor(t.TextMuted)
		p := a.dialogProject(a.duplicateDlg.ProjectID, &a.duplicateDlg.Open)
		if p == nil {
			return
		}
		submitted := false
		ui.Column(c).Key("duplicate-dest-wrap").FillWidth().Children(func() {
			inp := components.TextBox(c, &a.duplicateDlg.DestRev, components.TextBoxOptions{}).
				Placeholder(a.tr.T("dialog.duplicate.dest_placeholder")).
				FillWidth().AutoFocus()
			if inp.Submitted() {
				submitted = true
			}
		})

		a.renderDuplicateQuickChips(c, p)
		components.Text(c, a.tr.T("dialog.duplicate.dest_hint")).FontSize(11.5).TextColor(t.TextMuted)

		target := p.changeTarget(a.duplicateDlg.CommitID)
		previewArgs := jj.DuplicateArgs(target, a.duplicateDlg.DestMode, a.duplicateDlg.DestRev)
		ui.Column(c).FillWidth().Padding(t.Space(1.5)).Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Text(c, jj.FormatCommandPreview(previewArgs...)).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(a.theme.SelectedAccent)
		})

		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(2)).Children(func() {
			if components.Button(c, a.tr.T("dialog.cancel"), components.ButtonSecondary).Clicked() {
				a.duplicateDlg.Open = false
			}
			valid := !p.Loading && a.duplicateDlg.CommitID != ""
			confirmClicked := components.Button(c, a.tr.T("dialog.duplicate.confirm"), components.ButtonPrimary).
				Disabled(!valid).Clicked()
			if (confirmClicked || submitted) && valid {
				commitID := a.duplicateDlg.CommitID
				destMode := a.duplicateDlg.DestMode
				destRev := strings.TrimSpace(a.duplicateDlg.DestRev)
				a.duplicateDlg.Open = false
				a.execDuplicate(p, commitID, destMode, destRev)
			}
		})
	})
}

func (a *App) renderDuplicateDestModeSelector(c *ui.Context) {
	t := c.Theme()
	components.Text(c, a.tr.T("dialog.duplicate.dest_mode_label")).FontSize(12).TextColor(t.TextMuted)
	destModeSel := components.Select(c.Key("duplicate-destmode-select"), &a.duplicateDlg.DestMode)
	destModeLabel := func(m string) string {
		switch m {
		case "after":
			return a.tr.T("dialog.duplicate.dest_after")
		case "before":
			return a.tr.T("dialog.duplicate.dest_before")
		default:
			return a.tr.T("dialog.duplicate.dest_onto")
		}
	}
	destModeSel.Trigger.FillWidth().Children(func() {
		components.Text(c, destModeLabel(a.duplicateDlg.DestMode)).SingleLine()
	})
	destModeSel.Popup(func(_ ui.Element) {
		for _, m := range []string{"onto", "after", "before"} {
			item := destModeSel.Item(m)
			item.Children(func() { components.Text(c, destModeLabel(m)).SingleLine() })
		}
	})
}

func (a *App) renderDuplicateQuickChips(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	cur := strings.TrimSpace(a.duplicateDlg.DestRev)
	ui.Row(c).FillWidth().Gap(t.Space(1)).Wrap().Children(func() {
		for _, rev := range []string{"@-", "@"} {
			variant := components.ButtonOutline
			if cur == rev {
				variant = components.ButtonSecondary
			}
			if components.Button(c.Key("duplicate-pick-"+rev), rev, variant).
				Padding(t.Space(0.25), t.Space(1.5)).Clicked() {
				a.duplicateDlg.DestRev = rev
			}
		}
		for i, bm := range p.localBookmarks() {
			if i >= 6 {
				break
			}
			name := bm.Name
			variant := components.ButtonOutline
			if cur == name {
				variant = components.ButtonSecondary
			}
			if components.Button(c.Key("duplicate-pick-bm-"+name), name, variant).
				Padding(t.Space(0.25), t.Space(1.5)).Clicked() {
				a.duplicateDlg.DestRev = name
			}
		}
	})
}

func (a *App) renderQuickBookmarkChips(c *ui.Context, p *ProjectUIState, keyPrefix string, maxCount int, onPick func(string)) {
	bms := p.localBookmarks()
	if len(bms) == 0 {
		return
	}
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(t.Space(1)).Wrap().Children(func() {
		for i, bm := range bms {
			if i >= maxCount {
				break
			}
			name := bm.Name
			if components.Button(c.Key(keyPrefix+name), name, components.ButtonOutline).
				Padding(t.Space(0.25), t.Space(1.5)).Clicked() {
				onPick(name)
			}
		}
	})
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
