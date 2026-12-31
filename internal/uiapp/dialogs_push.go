package uiapp

import (
	"context"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/uikit"
)

type pushBookmarkItem struct {
	Name       string
	Deleted    bool
	Checked    bool
	checkedSig *ui.Signal[bool]
}

// PushDialogState 保存推送预览（jj git push --dry-run / push）的状态。
type PushDialogState struct {
	Open                  bool
	ProjectID             string
	Remote                string
	Scope                 string // "tracked"、"all"、"bookmarks"、"tags"、"deleted"
	Bookmarks             []pushBookmarkItem
	Tags                  []pushBookmarkItem
	AllowEmptyDescription bool
	AllowConflicts        bool
	AllowPrivate          bool
	SyncReviews           bool
	DryRunLoading         bool
	DryRunOut             string
	DryRunErr             string
	DryRunGen             uint64
	openSig               *ui.Signal[bool]
	remoteSig             *ui.Signal[string]
	scopeSig              *ui.Signal[string]
	allowEmptySig         *ui.Signal[bool]
	allowConflictsSig     *ui.Signal[bool]
	allowPrivateSig       *ui.Signal[bool]
	syncReviewsSig        *ui.Signal[bool]
	revSig                *ui.Signal[uint64]
	itemCheckSig          *ui.Signal[uint64]
}

func (a *App) ensurePushDialogSignals() {
	d := &a.pushDlg
	ensureSignal(&d.openSig, d.Open)
	ensureSignal(&d.remoteSig, d.Remote)
	ensureSignal(&d.scopeSig, d.Scope)
	ensureSignal(&d.allowEmptySig, d.AllowEmptyDescription)
	ensureSignal(&d.allowConflictsSig, d.AllowConflicts)
	ensureSignal(&d.allowPrivateSig, d.AllowPrivate)
	ensureSignal(&d.syncReviewsSig, d.SyncReviews)
	ensureSignal(&d.revSig, 0)
	ensureSignal(&d.itemCheckSig, 0)
}

func (a *App) closePushDialog() {
	a.ensurePushDialogSignals()
	a.pushDlg.Open = false
	a.pushDlg.openSig.Set(false)
	a.cancelPushDryRun()
}

func (a *App) openPushDialog(p *ProjectUIState, bookmarkName string) {
	a.openPushDialogWith(p, bookmarkName, "", false, true)
}

func (a *App) openPushTagDialog(p *ProjectUIState, tagName string) {
	a.openPushDialogWith(p, "", tagName, true, false)
}

func (a *App) openPushDialogWith(p *ProjectUIState, bookmarkName, tagName string, tagsMode, syncReviews bool) {
	if p == nil {
		return
	}
	remote := ""
	if len(p.Remotes) > 0 {
		remote = p.Remotes[0].Name
		for _, rm := range p.Remotes {
			if rm.Name == "origin" {
				remote = rm.Name
				break
			}
		}
	}
	var items []pushBookmarkItem
	for _, bm := range p.localBookmarks() {
		checked := !tagsMode && bookmarkName != "" && bm.Name == bookmarkName
		items = append(items, pushBookmarkItem{Name: bm.Name, Deleted: !bm.Present, Checked: checked, checkedSig: ui.NewSignal(checked)})
	}
	var tagItems []pushBookmarkItem
	for _, tg := range p.localTags() {
		checked := tagsMode && (tagName == "" || tg.Name == tagName)
		tagItems = append(tagItems, pushBookmarkItem{Name: tg.Name, Deleted: !tg.Present, Checked: checked, checkedSig: ui.NewSignal(checked)})
	}
	scope := "tracked"
	if tagsMode {
		scope = "tags"
	} else if bookmarkName != "" {
		scope = "bookmarks"
	}

	a.cancelPushDryRun()
	a.ensurePushDialogSignals()
	d := &a.pushDlg
	openSig, remoteSig, scopeSig := d.openSig, d.remoteSig, d.scopeSig
	allowEmptySig, allowConflictsSig, allowPrivateSig, syncReviewsSig := d.allowEmptySig, d.allowConflictsSig, d.allowPrivateSig, d.syncReviewsSig
	revSig, itemCheckSig := d.revSig, d.itemCheckSig
	a.pushDlg = PushDialogState{
		Open:              true,
		ProjectID:         p.ID,
		Remote:            remote,
		Scope:             scope,
		Bookmarks:         items,
		Tags:              tagItems,
		SyncReviews:       syncReviews,
		openSig:           openSig,
		remoteSig:         remoteSig,
		scopeSig:          scopeSig,
		allowEmptySig:     allowEmptySig,
		allowConflictsSig: allowConflictsSig,
		allowPrivateSig:   allowPrivateSig,
		syncReviewsSig:    syncReviewsSig,
		revSig:            revSig,
		itemCheckSig:      itemCheckSig,
	}
	remoteSig.Set(remote)
	scopeSig.Set(scope)
	allowEmptySig.Set(false)
	allowConflictsSig.Set(false)
	allowPrivateSig.Set(false)
	syncReviewsSig.Set(syncReviews)
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(true)
	a.runPushDryRun(p)
}

func (a *App) currentPushOptions(dryRun bool) jj.GitPushOptions {
	d := &a.pushDlg
	remote := d.Remote
	if d.remoteSig != nil {
		remote = d.remoteSig.Peek()
	}
	scope := d.Scope
	if d.scopeSig != nil {
		scope = d.scopeSig.Peek()
	}
	opts := jj.GitPushOptions{
		Remote:                remote,
		AllowEmptyDescription: d.AllowEmptyDescription,
		AllowConflicts:        d.AllowConflicts,
		AllowPrivate:          d.AllowPrivate,
		DryRun:                dryRun,
	}
	if d.allowEmptySig != nil {
		opts.AllowEmptyDescription = d.allowEmptySig.Peek()
	}
	if d.allowConflictsSig != nil {
		opts.AllowConflicts = d.allowConflictsSig.Peek()
	}
	if d.allowPrivateSig != nil {
		opts.AllowPrivate = d.allowPrivateSig.Peek()
	}
	switch scope {
	case "all":
		opts.All = true
	case "deleted":
		opts.Deleted = true
	case "bookmarks":
		for _, bm := range d.Bookmarks {
			checked := bm.Checked
			if bm.checkedSig != nil {
				checked = bm.checkedSig.Peek()
			}
			if checked {
				opts.Bookmarks = append(opts.Bookmarks, bm.Name)
			}
		}
	case "tags":
		for _, tg := range d.Tags {
			checked := tg.Checked
			if tg.checkedSig != nil {
				checked = tg.checkedSig.Peek()
			}
			if checked {
				opts.Tags = append(opts.Tags, tg.Name)
			}
		}
	default:
		opts.Tracked = true
	}
	return opts
}

func (a *App) currentPushOptionsTracked(dryRun bool) jj.GitPushOptions {
	d := &a.pushDlg
	opts := jj.GitPushOptions{
		Remote:                d.remoteSig.Get(),
		AllowEmptyDescription: d.allowEmptySig.Get(),
		AllowConflicts:        d.allowConflictsSig.Get(),
		AllowPrivate:          d.allowPrivateSig.Get(),
		DryRun:                dryRun,
	}
	_ = d.itemCheckSig.Get()
	switch d.scopeSig.Get() {
	case "all":
		opts.All = true
	case "deleted":
		opts.Deleted = true
	case "bookmarks":
		for i := range d.Bookmarks {
			if ensureItemChecked(&d.Bookmarks[i]).Get() {
				opts.Bookmarks = append(opts.Bookmarks, d.Bookmarks[i].Name)
			}
		}
	case "tags":
		for i := range d.Tags {
			if ensureItemChecked(&d.Tags[i]).Get() {
				opts.Tags = append(opts.Tags, d.Tags[i].Name)
			}
		}
	default:
		opts.Tracked = true
	}
	return opts
}

func ensureItemChecked(it *pushBookmarkItem) *ui.Signal[bool] {
	return ensureSignal(&it.checkedSig, it.Checked)
}

func (a *App) runPushDryRun(p *ProjectUIState) {
	if p == nil || p.Project == nil {
		return
	}
	a.ensurePushDialogSignals()
	a.cancelPushDryRun()
	a.pushDryRunSeq++
	gen := a.pushDryRunSeq
	a.pushDlg.DryRunGen = gen
	a.pushDlg.DryRunLoading = true
	a.pushDlg.DryRunErr = ""
	a.pushDlg.DryRunOut = ""
	bumpSignal(&a.pushDlg.revSig)
	opts := a.currentPushOptions(true)
	client, id := p.Project.Client, p.ID
	ctx, cancel := context.WithCancel(p.bgContext())
	a.pushDryRunCancel = cancel

	a.goBG(func() {
		defer cancel()
		out, err := client.GitPush(ctx, opts)
		a.postUI(func() {
			if a.projects[id] != p || gen != a.pushDlg.DryRunGen || !a.pushDlg.Open {
				return
			}
			a.pushDlg.DryRunLoading = false
			if err != nil {
				a.pushDlg.DryRunErr = a.localizeRemoteError(err)
			} else {
				a.pushDlg.DryRunOut = out
			}
			bumpSignal(&a.pushDlg.revSig)
		})
	})
}

func (a *App) renderPushDialog() {
	c := ui.Current()
	a.ensurePushDialogSignals()
	d := &a.pushDlg
	ui.Watch(d.openSig.Get, func(open, _ bool) { d.Open = open })
	ui.Watch(d.remoteSig.Get, func(v, _ string) { d.Remote = v })
	ui.Watch(d.scopeSig.Get, func(v, _ string) { d.Scope = v })
	ui.Watch(d.allowEmptySig.Get, func(v, _ bool) { d.AllowEmptyDescription = v })
	ui.Watch(d.allowConflictsSig.Get, func(v, _ bool) { d.AllowConflicts = v })
	ui.Watch(d.allowPrivateSig.Get, func(v, _ bool) { d.AllowPrivate = v })
	ui.Watch(d.syncReviewsSig.Get, func(v, _ bool) { d.SyncReviews = v })

	title := a.tr.T("dialog.push.title")
	uikit.Dialog(d.openSig, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Key("push-dialog").Style(style.Width(560))
		ui.Row().Style(
			style.Align(style.Center),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(2)) }),
		).Children(func() {
			uikit.Icon(icons.CloudUpload()).Style(style.Width(16), style.Height(16), style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }))
			uikit.Text(title).Style(style.FontWeight(style.Bold), style.FontSize(15))
		})

		p := a.dialogProjectForOpen(d.ProjectID, d.openSig)
		if p == nil {
			return
		}

		// 监听远端与推送范围变更，自动触发干跑预览（跳过挂载首帧）。
		type pushTriggerKey struct {
			remote string
			scope  string
		}
		firstTrigger := true
		ui.Watch(func() pushTriggerKey {
			return pushTriggerKey{remote: d.remoteSig.Get(), scope: d.scopeSig.Get()}
		}, func(_, _ pushTriggerKey) {
			if firstTrigger {
				firstTrigger = false
				return
			}
			a.runPushDryRun(p)
		})

		// 1. 渲染目标远端下拉框与“管理远端”入口。
		a.renderPushRemoteSelector(p)

		// 2. 渲染推送范围下拉框。
		a.renderPushScopeSelector(p)

		// 3. 按当前范围渲染书签或标签多选列表。
		ui.DynamicOn(d.scopeSig.Get, func(scope string) {
			switch scope {
			case "bookmarks":
				a.renderPushBookmarksPicker(p)
			case "tags":
				a.renderPushTagsPicker(p)
			}
		})

		// 4. 渲染推送选项复选框、dry-run 输出与命令预览。
		needsReviewRemote := func() bool {
			return d.syncReviewsSig.Get() && strings.TrimSpace(d.remoteSig.Get()) == ""
		}
		cmdPreview := func() string {
			return jj.FormatCommandPreview(jj.GitPushArgs(a.currentPushOptionsTracked(false))...)
		}
		a.renderPushOptionsAndPreview(p, cmdPreview, needsReviewRemote)

		// 5. 渲染取消与确认推送按钮（删除类操作触发二次确认）。
		a.renderPushDialogFooter(p, cmdPreview, needsReviewRemote)
	})
}

func (a *App) renderPushRemoteSelector(p *ProjectUIState) {
	c := ui.Current()
	d := &a.pushDlg
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		uikit.Text(a.tr.T("dialog.push.remote_label")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		ui.Spacer()
		uikit.Button(a.tr.T("remotes.manage"), uikit.ButtonOutline).
			Key("push-manage-remotes").
			Style(style.Dynamic(func() style.Attr {
				t := c.Theme()
				return style.Padding(t.Space(0.25), t.Space(1.5))
			})).
			OnClick(func() {
				a.closePushDialog()
				a.openRemotesDialog(p)
			})
	})
	remoteSelTrigger, remoteSel := uikit.Select(d.remoteSig)
	remoteSelTrigger.Key("push-remote-select").Style(style.Width(style.Fill)).Children(func() {
		uikit.Text(func() string {
			if v := d.remoteSig.Get(); v != "" {
				return v
			}
			return a.tr.T("dialog.push.remote_default")
		}).Style(style.SingleLine(true))
	})
	remoteSel.Popup(func(_ ui.Element) {
		remoteSel.Item("").Children(func() { uikit.Text(a.tr.T("dialog.push.remote_default")).Style(style.SingleLine(true)) })
		for _, rm := range p.Remotes {
			label := rm.Name + " (" + rm.URL + ")"
			remoteSel.Item(rm.Name).Children(func() { uikit.Text(label).Style(style.SingleLine(true), style.Ellipsis("…")) })
		}
	})
}

func (a *App) renderPushScopeSelector(p *ProjectUIState) {
	_ = p
	d := &a.pushDlg
	uikit.Text(a.tr.T("dialog.push.mode_label")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	scopeSelTrigger, scopeSel := uikit.Select(d.scopeSig)
	scopeLabel := func(sc string) string {
		switch sc {
		case "all":
			return a.tr.T("dialog.push.mode_all")
		case "bookmarks":
			return a.tr.T("dialog.push.mode_bookmarks")
		case "tags":
			return a.tr.T("dialog.push.mode_tags")
		case "deleted":
			return a.tr.T("dialog.push.mode_deleted")
		default:
			return a.tr.T("dialog.push.mode_tracked")
		}
	}
	scopeSelTrigger.Key("push-scope-select").Style(style.Width(style.Fill)).Children(func() {
		uikit.Text(func() string { return scopeLabel(d.scopeSig.Get()) }).Style(style.SingleLine(true))
	})
	scopeSel.Popup(func(_ ui.Element) {
		for _, sc := range []string{"tracked", "all", "bookmarks", "tags", "deleted"} {
			sc := sc
			scopeSel.Item(sc).Children(func() { uikit.Text(scopeLabel(sc)).Style(style.SingleLine(true)) })
		}
	})
}

func (a *App) renderPushBookmarksPicker(p *ProjectUIState) {
	c := ui.Current()
	d := &a.pushDlg
	uikit.Text(a.tr.T("dialog.push.bookmarks_label")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	ui.ScrollView().Style(
		style.Width(style.Fill),
		style.Height(96),
		style.Background(style.Palette.Surface),
		style.BorderWidth(1),
		style.BorderColor(style.Palette.Border),
		style.Dynamic(func() style.Attr {
			t := c.Theme()
			return style.Of(style.Padding(t.Space(1.5)), style.Gap(t.Space(1)), style.Radius(t.Radius))
		}),
	).Children(func() {
		for i := range d.Bookmarks {
			item := &d.Bookmarks[i]
			sig := ensureItemChecked(item)
			label := item.Name
			if item.Deleted {
				label += " (" + a.tr.T("refs.deleted_local") + ")"
			}
			firstCheck := true
			ui.Watch(sig.Get, func(v, _ bool) {
				if firstCheck {
					firstCheck = false
					return
				}
				item.Checked = v
				bumpSignal(&d.itemCheckSig)
				a.runPushDryRun(p)
			})
			uikit.Checkbox(sig, label).Key("push-bm-" + item.Name)
		}
	})
}

func (a *App) renderPushTagsPicker(p *ProjectUIState) {
	c := ui.Current()
	d := &a.pushDlg
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
	).Children(func() {
		uikit.Text(a.tr.T("dialog.push.tags_label")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Grow(1))
		if len(d.Tags) > 1 {
			btnPad := style.Dynamic(func() style.Attr {
				t := c.Theme()
				return style.Padding(t.Space(0.25), t.Space(1))
			})
			uikit.Button(a.tr.T("wc.select_all"), uikit.ButtonGhost).Key("push-tags-sel-all").Style(btnPad).OnClick(func() {
				for i := range d.Tags {
					d.Tags[i].Checked = true
					ensureItemChecked(&d.Tags[i]).Set(true)
				}
				bumpSignal(&d.itemCheckSig)
				a.runPushDryRun(p)
			})
			uikit.Button(a.tr.T("wc.select_none"), uikit.ButtonGhost).Key("push-tags-sel-none").Style(btnPad).OnClick(func() {
				for i := range d.Tags {
					d.Tags[i].Checked = false
					ensureItemChecked(&d.Tags[i]).Set(false)
				}
				bumpSignal(&d.itemCheckSig)
				a.runPushDryRun(p)
			})
		}
	})
	ui.ScrollView().Style(
		style.Width(style.Fill),
		style.Height(96),
		style.Background(style.Palette.Surface),
		style.BorderWidth(1),
		style.BorderColor(style.Palette.Border),
		style.Dynamic(func() style.Attr {
			t := c.Theme()
			return style.Of(style.Padding(t.Space(1.5)), style.Gap(t.Space(1)), style.Radius(t.Radius))
		}),
	).Children(func() {
		if len(d.Tags) == 0 {
			uikit.Text(a.tr.T("dialog.push.tags_empty")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			return
		}
		for i := range d.Tags {
			item := &d.Tags[i]
			sig := ensureItemChecked(item)
			label := item.Name
			if item.Deleted {
				label += " (" + a.tr.T("refs.deleted_local") + ")"
			}
			firstCheck := true
			ui.Watch(sig.Get, func(v, _ bool) {
				if firstCheck {
					firstCheck = false
					return
				}
				item.Checked = v
				bumpSignal(&d.itemCheckSig)
				a.runPushDryRun(p)
			})
			uikit.Checkbox(sig, label).Key("push-tag-" + item.Name)
		}
	})
}

func (a *App) renderPushOptionsAndPreview(p *ProjectUIState, cmdPreview func() string, needsReviewRemote func() bool) {
	c := ui.Current()
	d := &a.pushDlg
	mono := func() string { return a.currentTheme().MonoFont.Family }

	uikit.Checkbox(d.allowEmptySig, a.tr.T("dialog.push.allow_empty_desc")).Key("push-allow-empty")
	uikit.Checkbox(d.allowConflictsSig, a.tr.T("dialog.push.allow_conflicts")).Key("push-allow-conflicts")
	uikit.Checkbox(d.allowPrivateSig, a.tr.T("dialog.push.allow_private")).Key("push-allow-private")
	uikit.Checkbox(d.syncReviewsSig, a.tr.T("dialog.push.sync_reviews")).Key("push-sync-reviews")
	ui.Show(needsReviewRemote, func() {
		uikit.Text(a.tr.T("dialog.push.review_remote_required")).Style(style.FontSize(12), style.TextColor(style.Palette.Warning), style.Width(style.Fill))
	})

	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		uikit.Text(a.tr.T("dialog.push.preview_label")).Style(style.FontWeight(style.Bold), style.FontSize(12))
		ui.Spacer()
		uikit.Button(a.tr.T("dialog.push.refresh_preview"), uikit.ButtonOutline).
			Key("push-refresh-preview").
			Style(style.Dynamic(func() style.Attr {
				t := c.Theme()
				return style.Padding(t.Space(0.5), t.Space(2))
			})).
			Disabled(func() bool { _ = d.revSig.Get(); return d.DryRunLoading }).
			OnClick(func() { a.runPushDryRun(p) })
	})
	ui.ScrollView().Style(
		style.Width(style.Fill),
		style.Height(120),
		style.BorderWidth(1),
		style.BorderColor(style.Palette.Border),
		style.Dynamic(func() style.Attr {
			t := c.Theme()
			return style.Of(
				style.Padding(t.Space(2)),
				style.Background(a.currentTheme().ConsoleBg),
				style.Radius(t.Radius),
			)
		}),
	).Children(func() {
		ui.DynamicOn(d.revSig.Get, func(_ uint64) {
			switch {
			case d.DryRunLoading:
				uikit.Text(a.tr.T("dialog.push.preview_loading")).Style(style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }))
			case d.DryRunErr != "":
				uikit.Text(d.DryRunErr).Style(style.Font(mono), style.FontSize(12), style.TextColor(style.Palette.Danger))
			case strings.TrimSpace(d.DryRunOut) == "":
				uikit.Text(a.tr.T("dialog.push.preview_empty")).Style(style.TextColor(style.Palette.TextMuted))
			default:
				uikit.Text(d.DryRunOut).Style(style.Font(mono), style.FontSize(12))
			}
		})
	})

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
}

func (a *App) renderPushDialogFooter(p *ProjectUIState, cmdPreview func() string, needsReviewRemote func() bool) {
	c := ui.Current()
	d := &a.pushDlg
	ui.Row().Style(
		style.Width(style.Fill),
		style.Justify(style.End),
		style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(2)) }),
	).Children(func() {
		uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).OnClick(func() {
			a.closePushDialog()
		})
		canPush := func() bool {
			_ = d.revSig.Get()
			execOpts := a.currentPushOptionsTracked(false)
			scope := d.scopeSig.Get()
			return !p.isLoadingValue() && !p.ReviewBusy && !d.DryRunLoading && !needsReviewRemote() &&
				(scope != "bookmarks" || len(execOpts.Bookmarks) > 0) &&
				(scope != "tags" || len(execOpts.Tags) > 0)
		}
		uikit.Button(a.tr.T("dialog.push.confirm"), uikit.ButtonPrimary).
			Key("push-confirm-btn").
			Disabled(func() bool { return !canPush() }).
			OnClick(func() {
				if !canPush() {
					return
				}
				execOpts := a.currentPushOptions(false)
				syncRev := d.syncReviewsSig.Peek()
				preview := jj.FormatCommandPreview(jj.GitPushArgs(execOpts)...)
				hasDeletion := execOpts.Deleted || strings.Contains(d.DryRunOut, "Delete ") || strings.Contains(strings.ToLower(d.DryRunOut), "delete")
				if hasDeletion {
					affected := append(append([]string(nil), execOpts.Bookmarks...), execOpts.Tags...)
					a.openConfirmDialog(ConfirmDialogState{
						Open:           true,
						ProjectID:      p.ID,
						Title:          a.tr.T("dialog.danger.push_deleted_title"),
						Message:        a.tr.T("dialog.danger.push_deleted_msg"),
						Affected:       affected,
						CommandPreview: preview,
						OnConfirm: func() {
							a.closePushDialog()
							if a.projects[p.ID] != p {
								return
							}
							a.execPush(p, execOpts, syncRev)
						},
					})
					return
				}
				a.closePushDialog()
				a.execPush(p, execOpts, syncRev)
			})
	})
}
