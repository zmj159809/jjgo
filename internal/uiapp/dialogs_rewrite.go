package uiapp

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/uikit"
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
	openSig        *ui.Signal[bool]
	intoSig        *ui.Signal[string]
	useDestSig     *ui.Signal[bool]
	msgSig         *ui.Signal[string]
	keepEmptiedSig *ui.Signal[bool]
	revSig         *ui.Signal[uint64]
}

type splitFileItem struct {
	Path       string
	Checked    bool
	checkedSig *ui.Signal[bool]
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
	openSig     *ui.Signal[bool]
	msgSig      *ui.Signal[string]
	parallelSig *ui.Signal[bool]
	revSig      *ui.Signal[uint64]
	checkSig    *ui.Signal[uint64]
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
	openSig         *ui.Signal[bool]
	modeSig         *ui.Signal[string]
	destModeSig     *ui.Signal[string]
	destRevSig      *ui.Signal[string]
	skipEmptiedSig  *ui.Signal[bool]
	simplifySig     *ui.Signal[bool]
	revSig          *ui.Signal[uint64]
}

// DuplicateDialogState 保存 jj duplicate 目标选择弹窗的状态。
type DuplicateDialogState struct {
	Open        bool
	ProjectID   string
	CommitID    string
	SourceLabel string
	DestMode    string // "onto"、"after"、"before"
	DestRev     string
	openSig     *ui.Signal[bool]
	destModeSig *ui.Signal[string]
	destRevSig  *ui.Signal[string]
	revSig      *ui.Signal[uint64]
}

// MergeDialogState 保存创建多父合并修订（jj new <p1> <p2> ...）的状态。
type MergeDialogState struct {
	Open         bool
	ProjectID    string
	TargetRev    string
	SourceRev    string
	ExtraSources []string
	Description  string
	openSig      *ui.Signal[bool]
	targetSig    *ui.Signal[string]
	sourceSig    *ui.Signal[string]
	descSig      *ui.Signal[string]
	revSig       *ui.Signal[uint64]
}

func (a *App) ensureSquashSignals() {
	d := &a.squashDlg
	ensureSignal(&d.openSig, d.Open)
	ensureSignal(&d.intoSig, d.IntoCommitID)
	ensureSignal(&d.useDestSig, d.UseDestMessage)
	ensureSignal(&d.msgSig, d.Message)
	ensureSignal(&d.keepEmptiedSig, d.KeepEmptied)
	ensureSignal(&d.revSig, 0)
}

func (a *App) closeSquashDialog() {
	a.ensureSquashSignals()
	a.squashDlg.Open = false
	a.squashDlg.openSig.Set(false)
}

func (a *App) openSquashDialog(p *ProjectUIState, rev jj.Revision, paths []string) {
	if p == nil {
		return
	}
	a.ensureSquashSignals()
	d := &a.squashDlg
	openSig, intoSig, useDestSig := d.openSig, d.intoSig, d.useDestSig
	msgSig, keepEmptiedSig, revSig := d.msgSig, d.keepEmptiedSig, d.revSig
	a.squashDlg = SquashDialogState{
		Open:           true,
		ProjectID:      p.ID,
		FromCommitID:   rev.CommitID,
		FromLabel:      p.revisionLabel(rev.CommitID),
		IntoCommitID:   "",
		Paths:          append([]string(nil), paths...),
		UseDestMessage: true,
		Message:        "",
		openSig:        openSig,
		intoSig:        intoSig,
		useDestSig:     useDestSig,
		msgSig:         msgSig,
		keepEmptiedSig: keepEmptiedSig,
		revSig:         revSig,
	}
	intoSig.Set("")
	useDestSig.Set(true)
	msgSig.Set("")
	keepEmptiedSig.Set(false)
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(true)
}

func (a *App) renderSquashDialog() {
	c := ui.Current()
	a.ensureSquashSignals()
	d := &a.squashDlg
	ui.Watch(d.openSig.Get, func(open, _ bool) { d.Open = open })
	ui.Watch(d.intoSig.Get, func(v, _ string) { d.IntoCommitID = v })
	ui.Watch(d.useDestSig.Get, func(v, _ bool) { d.UseDestMessage = v })
	ui.Watch(d.msgSig.Get, func(v, _ string) { d.Message = v })
	ui.Watch(d.keepEmptiedSig.Get, func(v, _ bool) { d.KeepEmptied = v })

	title := a.tr.T("dialog.squash.title")
	uikit.Dialog(d.openSig, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Key("squash-dialog").Style(style.Width(520))
		mono := func() string { return a.currentTheme().MonoFont.Family }

		ui.Row().Style(
			style.Align(style.Center),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(2)) }),
		).Children(func() {
			uikit.Icon(icons.Layers()).Style(style.Width(16), style.Height(16), style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }))
			uikit.Text(title).Style(style.FontWeight(style.Bold), style.FontSize(15))
		})

		uikit.Text(a.tr.T("dialog.squash.from_label")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		uikit.Text(func() string { _ = d.revSig.Get(); return d.FromLabel }).Style(style.Font(mono), style.SingleLine(true), style.Ellipsis("…"))

		p := a.dialogProjectForOpen(d.ProjectID, d.openSig)
		if p == nil {
			return
		}

		uikit.Text(a.tr.T("dialog.squash.into_label")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		selTrigger, sel := uikit.Select(d.intoSig)
		selTrigger.Key("squash-dest-select").Style(style.Width(style.Fill)).Children(func() {
			uikit.Text(func() string {
				into := d.intoSig.Get()
				if into != "" {
					return p.revisionLabel(into)
				}
				return a.tr.T("dialog.squash.parent_default")
			}).Style(style.SingleLine(true), style.Ellipsis("…"))
		})
		sel.Popup(func(_ ui.Element) {
			sel.Item("").Children(func() {
				uikit.Text(a.tr.T("dialog.squash.parent_default")).Style(style.SingleLine(true))
			})
			for _, cand := range p.mutableDestCandidates(d.FromCommitID) {
				label := p.revisionLabel(cand.CommitID)
				sel.Item(cand.CommitID).Children(func() {
					uikit.Text(label).Style(style.SingleLine(true), style.Ellipsis("…"))
				})
			}
		})

		uikit.Text(func() string {
			_ = d.revSig.Get()
			if len(d.Paths) > 0 {
				return a.tr.Tf("dialog.squash.scope_files", len(d.Paths))
			}
			return a.tr.T("dialog.squash.scope_all")
		}).Style(style.FontSize(12), style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }))

		uikit.Checkbox(d.useDestSig, a.tr.T("dialog.squash.use_dest_msg")).Key("squash-use-dest")
		ui.Show(func() bool { return !d.useDestSig.Get() }, func() {
			uikit.Text(a.tr.T("dialog.squash.msg_label")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			ui.Column().Key("squash-msg-wrap").Style(style.Width(style.Fill)).Children(func() {
				uikit.TextArea(d.msgSig).
					Placeholder(a.tr.T("dialog.squash.msg_placeholder")).
					Lines(3, 5).Style(style.Width(style.Fill))
			})
		})
		uikit.Checkbox(d.keepEmptiedSig, a.tr.T("dialog.squash.keep_emptied")).Key("squash-keep-emptied")

		cmdPreview := func() string {
			_ = d.revSig.Get()
			opts := jj.SquashOptions{
				FromCommitID:   d.FromCommitID,
				IntoCommitID:   d.intoSig.Get(),
				Paths:          d.Paths,
				Message:        d.msgSig.Get(),
				UseDestMessage: d.useDestSig.Get(),
				KeepEmptied:    d.keepEmptiedSig.Get(),
			}
			return jj.FormatCommandPreview(jj.SquashArgs(opts)...)
		}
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
			uikit.Text(cmdPreview).Style(style.Font(mono), style.FontSize(12), style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }))
		})

		ui.Row().Style(
			style.Width(style.Fill),
			style.Justify(style.End),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(2)) }),
		).Children(func() {
			uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).OnClick(a.closeSquashDialog)
			uikit.Button(a.tr.T("dialog.squash.confirm"), uikit.ButtonPrimary).
				Disabled(p.isLoadingValue).
				OnClick(func() {
					if p.isLoadingValue() {
						return
					}
					opts := jj.SquashOptions{
						FromCommitID:   d.FromCommitID,
						IntoCommitID:   d.intoSig.Peek(),
						Paths:          slices.Clone(d.Paths),
						Message:        d.msgSig.Peek(),
						UseDestMessage: d.useDestSig.Peek(),
						KeepEmptied:    d.keepEmptiedSig.Peek(),
					}
					a.closeSquashDialog()
					a.guardNonSelfRewrite(p, squashAffectedRevset(p, opts.FromCommitID, opts.IntoCommitID), func() {
						a.execSquash(p, opts)
					})
				})
		})
	})
}

func (a *App) ensureSplitSignals() {
	d := &a.splitDlg
	ensureSignal(&d.openSig, d.Open)
	ensureSignal(&d.msgSig, d.Message)
	ensureSignal(&d.parallelSig, d.Parallel)
	ensureSignal(&d.revSig, 0)
	ensureSignal(&d.checkSig, 0)
}

func (a *App) closeSplitDialog() {
	a.ensureSplitSignals()
	a.splitDlg.Open = false
	a.splitDlg.openSig.Set(false)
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
			c := checkedSet[f.Path]
			items = append(items, splitFileItem{Path: f.Path, Checked: c, checkedSig: ui.NewSignal(c)})
		}
	} else if rev.CommitID == p.SelectedCommitID && len(p.Files) > 0 {
		for _, f := range p.Files {
			c := checkedSet[f.Path]
			items = append(items, splitFileItem{Path: f.Path, Checked: c, checkedSig: ui.NewSignal(c)})
		}
	}

	msg := strings.TrimRight(rev.Description, "\r\n")
	if msg == "" {
		msg = "split change"
	}

	a.ensureSplitSignals()
	d := &a.splitDlg
	openSig, msgSig, parallelSig, revSig, checkSig := d.openSig, d.msgSig, d.parallelSig, d.revSig, d.checkSig
	a.splitDlg = SplitDialogState{
		Open:        true,
		ProjectID:   p.ID,
		CommitID:    rev.CommitID,
		SourceLabel: p.revisionLabel(rev.CommitID),
		Files:       items,
		Message:     msg,
		openSig:     openSig,
		msgSig:      msgSig,
		parallelSig: parallelSig,
		revSig:      revSig,
		checkSig:    checkSig,
	}
	msgSig.Set(msg)
	parallelSig.Set(false)
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(true)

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
					c := checkedSet[f.Path]
					loaded = append(loaded, splitFileItem{Path: f.Path, Checked: c, checkedSig: ui.NewSignal(c)})
				}
				a.splitDlg.Files = loaded
				bumpSignal(&a.splitDlg.revSig)
			})
		})
	}
}

func (a *App) splitSelectedPaths(tracked bool) []string {
	d := &a.splitDlg
	if tracked {
		_ = d.revSig.Get()
		_ = d.checkSig.Get()
	}
	var out []string
	for i := range d.Files {
		checked := d.Files[i].Checked
		if tracked {
			checked = ensureSignal(&d.Files[i].checkedSig, d.Files[i].Checked).Get()
		} else if d.Files[i].checkedSig != nil {
			checked = d.Files[i].checkedSig.Peek()
		}
		if checked {
			out = append(out, d.Files[i].Path)
		}
	}
	return out
}

func (a *App) renderSplitDialog() {
	c := ui.Current()
	a.ensureSplitSignals()
	d := &a.splitDlg
	ui.Watch(d.openSig.Get, func(open, _ bool) { d.Open = open })
	ui.Watch(d.msgSig.Get, func(v, _ string) { d.Message = v })
	ui.Watch(d.parallelSig.Get, func(v, _ bool) { d.Parallel = v })

	title := a.tr.T("dialog.split.title")
	uikit.Dialog(d.openSig, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Key("split-dialog").Style(style.Width(540))
		mono := func() string { return a.currentTheme().MonoFont.Family }

		ui.Row().Style(
			style.Align(style.Center),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(2)) }),
		).Children(func() {
			uikit.Icon(icons.Scissors()).Style(style.Width(16), style.Height(16), style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }))
			uikit.Text(title).Style(style.FontWeight(style.Bold), style.FontSize(15))
		})

		uikit.Text(a.tr.T("dialog.split.source_label")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		uikit.Text(func() string { _ = d.revSig.Get(); return d.SourceLabel }).Style(style.Font(mono), style.SingleLine(true), style.Ellipsis("…"))

		uikit.Text(a.tr.T("dialog.split.files_label")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		ui.ScrollView().Style(
			style.Width(style.Fill),
			style.Height(150),
			style.Background(style.Palette.Surface),
			style.BorderWidth(1),
			style.BorderColor(style.Palette.Border),
			style.Dynamic(func() style.Attr {
				t := c.Theme()
				return style.Of(style.Padding(t.Space(1.5)), style.Gap(t.Space(1)), style.Radius(t.Radius))
			}),
		).Children(func() {
			ui.DynamicOn(d.revSig.Get, func(_ uint64) {
				for i := range d.Files {
					item := &d.Files[i]
					sig := ensureSignal(&item.checkedSig, item.Checked)
					ui.Watch(sig.Get, func(v, _ bool) {
						item.Checked = v
						bumpSignal(&d.checkSig)
					})
					uikit.Checkbox(sig, item.Path).Key("split-file-" + item.Path)
				}
			})
		})

		ui.Show(func() bool { return len(a.splitSelectedPaths(true)) == 0 }, func() {
			uikit.Text(a.tr.T("dialog.split.need_files")).Style(style.FontSize(12), style.TextColor(style.Palette.Warning))
		})

		uikit.Text(a.tr.T("dialog.split.msg_label")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		ui.Column().Key("split-msg-wrap").Style(style.Width(style.Fill)).Children(func() {
			uikit.TextArea(d.msgSig).
				Placeholder(a.tr.T("dialog.split.msg_placeholder")).
				Lines(2, 4).Style(style.Width(style.Fill))
		})

		uikit.Checkbox(d.parallelSig, a.tr.T("dialog.split.parallel")).Key("split-parallel")

		cmdPreview := func() string {
			opts := jj.SplitOptions{
				CommitID: d.CommitID,
				Paths:    a.splitSelectedPaths(true),
				Message:  d.msgSig.Get(),
				Parallel: d.parallelSig.Get(),
			}
			return jj.FormatCommandPreview(jj.SplitArgs(opts)...)
		}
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
			uikit.Text(cmdPreview).Style(style.Font(mono), style.FontSize(12), style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }))
		})

		ui.Row().Style(
			style.Width(style.Fill),
			style.Justify(style.End),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(2)) }),
		).Children(func() {
			uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).OnClick(a.closeSplitDialog)
			p := a.dialogProjectForOpen(d.ProjectID, d.openSig)
			valid := func() bool {
				return p != nil && !p.isLoadingValue() && len(a.splitSelectedPaths(true)) != 0
			}
			uikit.Button(a.tr.T("dialog.split.confirm"), uikit.ButtonPrimary).
				Disabled(func() bool { return !valid() }).
				OnClick(func() {
					paths := a.splitSelectedPaths(false)
					if p == nil || p.isLoadingValue() || len(paths) == 0 {
						return
					}
					opts := jj.SplitOptions{
						CommitID: d.CommitID,
						Paths:    paths,
						Message:  d.msgSig.Peek(),
						Parallel: d.parallelSig.Peek(),
					}
					a.closeSplitDialog()
					a.execSplit(p, opts)
				})
		})
	})
}

func (a *App) ensureRebaseSignals() {
	d := &a.rebaseDlg
	ensureSignal(&d.openSig, d.Open)
	ensureSignal(&d.modeSig, d.Mode)
	ensureSignal(&d.destModeSig, d.DestMode)
	ensureSignal(&d.destRevSig, d.DestRev)
	ensureSignal(&d.skipEmptiedSig, d.SkipEmptied)
	ensureSignal(&d.simplifySig, d.SimplifyParents)
	ensureSignal(&d.revSig, 0)
}

func (a *App) closeRebaseDialog() {
	a.ensureRebaseSignals()
	a.rebaseDlg.Open = false
	a.rebaseDlg.openSig.Set(false)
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
	a.ensureRebaseSignals()
	d := &a.rebaseDlg
	openSig, modeSig, destModeSig := d.openSig, d.modeSig, d.destModeSig
	destRevSig, skipEmptiedSig, simplifySig, revSig := d.destRevSig, d.skipEmptiedSig, d.simplifySig, d.revSig
	a.rebaseDlg = RebaseDialogState{
		Open:           true,
		ProjectID:      p.ID,
		TargetCommitID: rev.CommitID,
		TargetLabel:    p.revisionLabel(rev.CommitID),
		Mode:           "revision",
		DestMode:       "onto",
		DestRev:        defaultDest,
		openSig:        openSig,
		modeSig:        modeSig,
		destModeSig:    destModeSig,
		destRevSig:     destRevSig,
		skipEmptiedSig: skipEmptiedSig,
		simplifySig:    simplifySig,
		revSig:         revSig,
	}
	modeSig.Set("revision")
	destModeSig.Set("onto")
	destRevSig.Set(defaultDest)
	skipEmptiedSig.Set(false)
	simplifySig.Set(false)
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(true)
}

func (a *App) renderRebaseDialog() {
	c := ui.Current()
	a.ensureRebaseSignals()
	d := &a.rebaseDlg
	ui.Watch(d.openSig.Get, func(open, _ bool) { d.Open = open })
	ui.Watch(d.modeSig.Get, func(v, _ string) { d.Mode = v })
	ui.Watch(d.destModeSig.Get, func(v, _ string) { d.DestMode = v })
	ui.Watch(d.destRevSig.Get, func(v, _ string) { d.DestRev = v })
	ui.Watch(d.skipEmptiedSig.Get, func(v, _ bool) { d.SkipEmptied = v })
	ui.Watch(d.simplifySig.Get, func(v, _ bool) { d.SimplifyParents = v })

	title := a.tr.T("dialog.rebase.title")
	uikit.Dialog(d.openSig, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Key("rebase-dialog").Style(style.Width(540))
		mono := func() string { return a.currentTheme().MonoFont.Family }

		ui.Row().Style(
			style.Align(style.Center),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(2)) }),
		).Children(func() {
			uikit.Icon(icons.GitBranch()).Style(style.Width(16), style.Height(16), style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }))
			uikit.Text(title).Style(style.FontWeight(style.Bold), style.FontSize(15))
		})

		uikit.Text(a.tr.T("dialog.rebase.target_label")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		uikit.Text(func() string { _ = d.revSig.Get(); return d.TargetLabel }).Style(style.Font(mono), style.SingleLine(true), style.Ellipsis("…"))
		a.renderRebaseModeSelectors()

		uikit.Text(a.tr.T("dialog.rebase.dest_label")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		ui.Column().Key("rebase-dest-wrap").Style(style.Width(style.Fill)).Children(func() {
			uikit.TextInput(d.destRevSig).
				Placeholder(a.tr.T("dialog.rebase.dest_placeholder")).
				Style(style.Width(style.Fill)).AutoFocus()
		})
		p := a.dialogProjectForOpen(d.ProjectID, d.openSig)
		if p == nil {
			return
		}
		a.renderQuickBookmarkChips(p, "rebase-pick-", 6, func(name string) {
			d.DestRev = name
			d.destRevSig.Set(name)
		})

		uikit.Checkbox(d.skipEmptiedSig, a.tr.T("dialog.rebase.skip_emptied")).Key("rebase-skip-emptied")
		uikit.Checkbox(d.simplifySig, a.tr.T("dialog.rebase.simplify_parents")).Key("rebase-simplify")

		cmdPreview := func() string {
			_ = d.revSig.Get()
			opts := jj.RebaseOptions{
				Mode:            d.modeSig.Get(),
				TargetCommitID:  d.TargetCommitID,
				DestMode:        d.destModeSig.Get(),
				DestRev:         d.destRevSig.Get(),
				SkipEmptied:     d.skipEmptiedSig.Get(),
				SimplifyParents: d.simplifySig.Get(),
			}
			return jj.FormatCommandPreview(jj.RebaseArgs(opts)...)
		}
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
			uikit.Text(cmdPreview).Style(style.Font(mono), style.FontSize(12), style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }))
		})

		ui.Row().Style(
			style.Width(style.Fill),
			style.Justify(style.End),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(2)) }),
		).Children(func() {
			uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).OnClick(a.closeRebaseDialog)
			valid := func() bool {
				return !p.isLoadingValue() && strings.TrimSpace(d.destRevSig.Get()) != ""
			}
			uikit.Button(a.tr.T("dialog.rebase.confirm"), uikit.ButtonPrimary).
				Disabled(func() bool { return !valid() }).
				OnClick(func() {
					dest := strings.TrimSpace(d.destRevSig.Peek())
					if p.isLoadingValue() || dest == "" {
						return
					}
					opts := jj.RebaseOptions{
						Mode:            d.modeSig.Peek(),
						TargetCommitID:  d.TargetCommitID,
						DestMode:        d.destModeSig.Peek(),
						DestRev:         dest,
						SkipEmptied:     d.skipEmptiedSig.Peek(),
						SimplifyParents: d.simplifySig.Peek(),
					}
					a.closeRebaseDialog()
					a.guardNonSelfRewrite(p, rebaseAffectedRevset(opts.Mode, opts.DestMode, opts.TargetCommitID, opts.DestRev), func() {
						a.execRebase(p, opts)
					})
				})
		})
	})
}

func (a *App) renderRebaseModeSelectors() {
	d := &a.rebaseDlg
	uikit.Text(a.tr.T("dialog.rebase.mode_label")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	modeSelTrigger, modeSel := uikit.Select(d.modeSig)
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
	modeSelTrigger.Key("rebase-mode-select").Style(style.Width(style.Fill)).Children(func() {
		uikit.Text(func() string { return modeLabel(d.modeSig.Get()) }).Style(style.SingleLine(true))
	})
	modeSel.Popup(func(_ ui.Element) {
		for _, m := range []string{"revision", "source", "branch"} {
			m := m
			modeSel.Item(m).Children(func() { uikit.Text(modeLabel(m)).Style(style.SingleLine(true)) })
		}
	})

	uikit.Text(a.tr.T("dialog.rebase.dest_mode_label")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	destModeSelTrigger, destModeSel := uikit.Select(d.destModeSig)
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
	destModeSelTrigger.Key("rebase-destmode-select").Style(style.Width(style.Fill)).Children(func() {
		uikit.Text(func() string { return destModeLabel(d.destModeSig.Get()) }).Style(style.SingleLine(true))
	})
	destModeSel.Popup(func(_ ui.Element) {
		for _, m := range []string{"onto", "after", "before"} {
			m := m
			destModeSel.Item(m).Children(func() { uikit.Text(destModeLabel(m)).Style(style.SingleLine(true)) })
		}
	})
}

func (a *App) ensureMergeSignals() {
	d := &a.mergeDlg
	ensureSignal(&d.openSig, d.Open)
	ensureSignal(&d.targetSig, d.TargetRev)
	ensureSignal(&d.sourceSig, d.SourceRev)
	ensureSignal(&d.descSig, d.Description)
	ensureSignal(&d.revSig, 0)
}

func (a *App) closeMergeDialog() {
	a.ensureMergeSignals()
	a.mergeDlg.Open = false
	a.mergeDlg.openSig.Set(false)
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
	a.ensureMergeSignals()
	d := &a.mergeDlg
	openSig, targetSig, sourceSig, descSig, revSig := d.openSig, d.targetSig, d.sourceSig, d.descSig, d.revSig
	a.mergeDlg = MergeDialogState{
		Open:      true,
		ProjectID: p.ID,
		TargetRev: targetRev,
		SourceRev: sourceRev,
		openSig:   openSig,
		targetSig: targetSig,
		sourceSig: sourceSig,
		descSig:   descSig,
		revSig:    revSig,
	}
	targetSig.Set(targetRev)
	sourceSig.Set(sourceRev)
	descSig.Set("")
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(true)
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
	a.ensureMergeSignals()
	d := &a.mergeDlg
	openSig, targetSig, sourceSig, descSig, revSig := d.openSig, d.targetSig, d.sourceSig, d.descSig, d.revSig
	a.mergeDlg = MergeDialogState{
		Open:         true,
		ProjectID:    p.ID,
		TargetRev:    cleaned[0],
		SourceRev:    cleaned[1],
		ExtraSources: slices.Clone(cleaned[2:]),
		openSig:      openSig,
		targetSig:    targetSig,
		sourceSig:    sourceSig,
		descSig:      descSig,
		revSig:       revSig,
	}
	targetSig.Set(cleaned[0])
	sourceSig.Set(cleaned[1])
	descSig.Set("")
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(true)
}

func (a *App) renderMergeDialog() {
	c := ui.Current()
	a.ensureMergeSignals()
	d := &a.mergeDlg
	ui.Watch(d.openSig.Get, func(open, _ bool) { d.Open = open })
	ui.Watch(d.targetSig.Get, func(v, _ string) { d.TargetRev = v })
	ui.Watch(d.sourceSig.Get, func(v, _ string) { d.SourceRev = v })
	ui.Watch(d.descSig.Get, func(v, _ string) { d.Description = v })

	title := a.tr.T("dialog.merge.title")
	uikit.Dialog(d.openSig, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Key("merge-dialog").Style(style.Width(540))
		mono := func() string { return a.currentTheme().MonoFont.Family }

		ui.Row().Style(
			style.Align(style.Center),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(2)) }),
		).Children(func() {
			uikit.Icon(icons.GitMerge()).Style(style.Width(16), style.Height(16), style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }))
			uikit.Text(title).Style(style.FontWeight(style.Bold), style.FontSize(15))
		})

		p := a.dialogProjectForOpen(d.ProjectID, d.openSig)
		if p == nil {
			return
		}

		uikit.Text(a.tr.T("dialog.merge.target")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		ui.Column().Key("merge-target-wrap").Style(style.Width(style.Fill)).Children(func() {
			uikit.TextInput(d.targetSig).Style(style.Width(style.Fill))
		})
		a.renderQuickBookmarkChips(p, "merge-tgt-", 5, func(name string) {
			d.TargetRev = name
			d.targetSig.Set(name)
		})

		uikit.Text(a.tr.T("dialog.merge.source")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		ui.Column().Key("merge-source-wrap").Style(style.Width(style.Fill)).Children(func() {
			uikit.TextInput(d.sourceSig).Style(style.Width(style.Fill)).AutoFocus()
		})
		a.renderQuickBookmarkChips(p, "merge-src-", 5, func(name string) {
			d.SourceRev = name
			d.sourceSig.Set(name)
		})

		ui.DynamicOn(d.revSig.Get, func(_ uint64) {
			a.renderMergeExtraSources(p)
		})

		uikit.Text(a.tr.T("dialog.merge.desc")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		ui.Column().Key("merge-desc-wrap").Style(style.Width(style.Fill)).Children(func() {
			uikit.TextInput(d.descSig).
				Placeholder(a.tr.T("dialog.merge.desc_placeholder")).Style(style.Width(style.Fill))
		})

		parentsTracked := func() []string {
			_ = d.revSig.Get()
			st := *d
			st.TargetRev = d.targetSig.Get()
			st.SourceRev = d.sourceSig.Get()
			return mergeDialogParents(st)
		}
		cmdPreview := func() string {
			return jj.FormatCommandPreview(jj.MergeParentsArgs(parentsTracked(), "")...)
		}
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
			uikit.Text(cmdPreview).Style(style.Font(mono), style.FontSize(12), style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }))
		})

		ui.Row().Style(
			style.Width(style.Fill),
			style.Justify(style.End),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(2)) }),
		).Children(func() {
			uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).OnClick(a.closeMergeDialog)
			valid := func() bool {
				return !p.isLoadingValue() && strings.TrimSpace(d.targetSig.Get()) != "" &&
					strings.TrimSpace(d.sourceSig.Get()) != "" && len(parentsTracked()) >= 2
			}
			uikit.Button(a.tr.T("dialog.merge.confirm"), uikit.ButtonPrimary).
				Key("merge-confirm-btn").
				Disabled(func() bool { return !valid() }).
				OnClick(func() {
					st := *d
					st.TargetRev = d.targetSig.Peek()
					st.SourceRev = d.sourceSig.Peek()
					parents := mergeDialogParents(st)
					if p.isLoadingValue() || strings.TrimSpace(st.TargetRev) == "" || strings.TrimSpace(st.SourceRev) == "" || len(parents) < 2 {
						return
					}
					desc := d.descSig.Peek()
					a.closeMergeDialog()
					a.runMergeWithGuard(p, parents, desc)
				})
		})
	})
}

func (a *App) renderMergeExtraSources(p *ProjectUIState) {
	c := ui.Current()
	d := &a.mergeDlg
	if len(d.ExtraSources) == 0 {
		return
	}
	mono := func() string { return a.currentTheme().MonoFont.Family }
	ui.ScrollView().Key("merge-extra-list").Style(
		style.Width(style.Fill),
		style.MaxHeight(140),
		style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
	).Children(func() {
		for i, id := range d.ExtraSources {
			idx := i
			commitID := id
			label := p.revisionLabel(commitID)
			ui.Row().Key(fmt.Sprintf("merge-extra-row-%d-%s", idx, commitID)).Style(
				style.Width(style.Fill),
				style.Align(style.Center),
				style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
			).Children(func() {
				uikit.Text(label).Style(style.Font(mono), style.FontSize(12), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
				uikit.Button("×", uikit.ButtonGhost).
					Key(fmt.Sprintf("merge-extra-rm-%d-%s", idx, commitID)).
					Style(style.Dynamic(func() style.Attr {
						t := c.Theme()
						return style.Padding(t.Space(0.25), t.Space(1))
					})).
					OnClick(func() {
						if idx >= 0 && idx < len(d.ExtraSources) {
							d.ExtraSources = slices.Delete(d.ExtraSources, idx, idx+1)
							bumpSignal(&d.revSig)
						}
					})
			})
		}
	})
}

func (a *App) ensureDuplicateSignals() {
	d := &a.duplicateDlg
	ensureSignal(&d.openSig, d.Open)
	ensureSignal(&d.destModeSig, d.DestMode)
	ensureSignal(&d.destRevSig, d.DestRev)
	ensureSignal(&d.revSig, 0)
}

func (a *App) closeDuplicateDialog() {
	a.ensureDuplicateSignals()
	a.duplicateDlg.Open = false
	a.duplicateDlg.openSig.Set(false)
}

func (a *App) openDuplicateDialog(p *ProjectUIState, rev jj.Revision) {
	if p == nil || rev.CommitID == "" {
		return
	}
	a.ensureDuplicateSignals()
	d := &a.duplicateDlg
	openSig, destModeSig, destRevSig, revSig := d.openSig, d.destModeSig, d.destRevSig, d.revSig
	a.duplicateDlg = DuplicateDialogState{
		Open:        true,
		ProjectID:   p.ID,
		CommitID:    rev.CommitID,
		SourceLabel: p.revisionLabel(rev.CommitID),
		DestMode:    "onto",
		DestRev:     "@-",
		openSig:     openSig,
		destModeSig: destModeSig,
		destRevSig:  destRevSig,
		revSig:      revSig,
	}
	destModeSig.Set("onto")
	destRevSig.Set("@-")
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(true)
}

func (a *App) renderDuplicateDialog() {
	c := ui.Current()
	a.ensureDuplicateSignals()
	d := &a.duplicateDlg
	ui.Watch(d.openSig.Get, func(open, _ bool) { d.Open = open })
	ui.Watch(d.destModeSig.Get, func(v, _ string) { d.DestMode = v })
	ui.Watch(d.destRevSig.Get, func(v, _ string) { d.DestRev = v })

	title := a.tr.T("dialog.duplicate.title")
	uikit.Dialog(d.openSig, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Key("duplicate-dialog").Style(style.Width(540))
		mono := func() string { return a.currentTheme().MonoFont.Family }

		ui.Row().Style(
			style.Align(style.Center),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(2)) }),
		).Children(func() {
			uikit.Icon(icons.Copy()).Style(style.Width(16), style.Height(16), style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }))
			uikit.Text(title).Style(style.FontWeight(style.Bold), style.FontSize(15))
		})

		uikit.Text(a.tr.T("dialog.duplicate.source_label")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		ui.Column().Style(
			style.Width(style.Fill),
			style.BorderWidth(1),
			style.BorderColor(style.Palette.Border),
			style.Dynamic(func() style.Attr {
				t := c.Theme()
				return style.Of(
					style.Padding(t.Space(1.25), t.Space(2)),
					style.Background(a.currentTheme().ConsoleBg),
					style.Radius(t.Radius),
				)
			}),
		).Children(func() {
			uikit.Text(func() string { _ = d.revSig.Get(); return d.SourceLabel }).
				Style(style.Font(mono), style.FontSize(12.5), style.SingleLine(true), style.Ellipsis("…"))
		})

		a.renderDuplicateDestModeSelector()

		uikit.Text(a.tr.T("dialog.duplicate.dest_label")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		p := a.dialogProjectForOpen(d.ProjectID, d.openSig)
		if p == nil {
			return
		}
		submit := func() {
			if p.isLoadingValue() || d.CommitID == "" {
				return
			}
			commitID := d.CommitID
			destMode := d.destModeSig.Peek()
			destRev := strings.TrimSpace(d.destRevSig.Peek())
			a.closeDuplicateDialog()
			a.execDuplicate(p, commitID, destMode, destRev)
		}
		ui.Column().Key("duplicate-dest-wrap").Style(style.Width(style.Fill)).Children(func() {
			uikit.TextInput(d.destRevSig).
				Placeholder(a.tr.T("dialog.duplicate.dest_placeholder")).
				OnSubmit(submit).
				Style(style.Width(style.Fill)).AutoFocus()
		})

		a.renderDuplicateQuickChips(p)
		uikit.Text(a.tr.T("dialog.duplicate.dest_hint")).Style(style.FontSize(11.5), style.TextColor(style.Palette.TextMuted))

		cmdPreview := func() string {
			_ = d.revSig.Get()
			target := p.changeTarget(d.CommitID)
			return jj.FormatCommandPreview(jj.DuplicateArgs(target, d.destModeSig.Get(), d.destRevSig.Get())...)
		}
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
			uikit.Text(cmdPreview).Style(style.Font(mono), style.FontSize(12), style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }))
		})

		ui.Row().Style(
			style.Width(style.Fill),
			style.Justify(style.End),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(2)) }),
		).Children(func() {
			uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).OnClick(a.closeDuplicateDialog)
			valid := func() bool {
				_ = d.revSig.Get()
				return !p.isLoadingValue() && d.CommitID != ""
			}
			uikit.Button(a.tr.T("dialog.duplicate.confirm"), uikit.ButtonPrimary).
				Disabled(func() bool { return !valid() }).
				OnClick(submit)
		})
	})
}

func (a *App) renderDuplicateDestModeSelector() {
	d := &a.duplicateDlg
	uikit.Text(a.tr.T("dialog.duplicate.dest_mode_label")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	destModeSelTrigger, destModeSel := uikit.Select(d.destModeSig)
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
	destModeSelTrigger.Key("duplicate-destmode-select").Style(style.Width(style.Fill)).Children(func() {
		uikit.Text(func() string { return destModeLabel(d.destModeSig.Get()) }).Style(style.SingleLine(true))
	})
	destModeSel.Popup(func(_ ui.Element) {
		for _, m := range []string{"onto", "after", "before"} {
			m := m
			destModeSel.Item(m).Children(func() { uikit.Text(destModeLabel(m)).Style(style.SingleLine(true)) })
		}
	})
}

func (a *App) renderDuplicateQuickChips(p *ProjectUIState) {
	c := ui.Current()
	d := &a.duplicateDlg
	chipPad := style.Dynamic(func() style.Attr {
		t := c.Theme()
		return style.Padding(t.Space(0.25), t.Space(1.5))
	})
	ui.Row().Style(
		style.Width(style.Fill),
		style.Wrap(true),
		style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
	).Children(func() {
		for _, rev := range []string{"@-", "@"} {
			rev := rev
			ui.DynamicOn(func() bool { return strings.TrimSpace(d.destRevSig.Get()) == rev }, func(active bool) {
				variant := uikit.ButtonOutline
				if active {
					variant = uikit.ButtonSecondary
				}
				uikit.Button(rev, variant).Key("duplicate-pick-" + rev).Style(chipPad).OnClick(func() {
					d.DestRev = rev
					d.destRevSig.Set(rev)
				})
			})
		}
		for i, bm := range p.localBookmarks() {
			if i >= 6 {
				break
			}
			name := bm.Name
			ui.DynamicOn(func() bool { return strings.TrimSpace(d.destRevSig.Get()) == name }, func(active bool) {
				variant := uikit.ButtonOutline
				if active {
					variant = uikit.ButtonSecondary
				}
				uikit.Button(name, variant).Key("duplicate-pick-bm-" + name).Style(chipPad).OnClick(func() {
					d.DestRev = name
					d.destRevSig.Set(name)
				})
			})
		}
	})
}

func (a *App) renderQuickBookmarkChips(p *ProjectUIState, keyPrefix string, maxCount int, onPick func(string)) {
	c := ui.Current()
	bms := p.localBookmarks()
	if len(bms) == 0 {
		return
	}
	chipPad := style.Dynamic(func() style.Attr {
		t := c.Theme()
		return style.Padding(t.Space(0.25), t.Space(1.5))
	})
	ui.Row().Style(
		style.Width(style.Fill),
		style.Wrap(true),
		style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
	).Children(func() {
		for i, bm := range bms {
			if i >= maxCount {
				break
			}
			name := bm.Name
			uikit.Button(name, uikit.ButtonOutline).Key(keyPrefix + name).Style(chipPad).OnClick(func() {
				onPick(name)
			})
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
