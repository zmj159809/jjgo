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
	Name    string
	Deleted bool
	Checked bool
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
		items = append(items, pushBookmarkItem{Name: bm.Name, Deleted: !bm.Present, Checked: checked})
	}
	var tagItems []pushBookmarkItem
	for _, tg := range p.localTags() {
		checked := tagsMode && (tagName == "" || tg.Name == tagName)
		tagItems = append(tagItems, pushBookmarkItem{Name: tg.Name, Deleted: !tg.Present, Checked: checked})
	}
	scope := "tracked"
	if tagsMode {
		scope = "tags"
	} else if bookmarkName != "" {
		scope = "bookmarks"
	}

	a.cancelPushDryRun()
	a.pushDlg = PushDialogState{
		Open:        true,
		ProjectID:   p.ID,
		Remote:      remote,
		Scope:       scope,
		Bookmarks:   items,
		Tags:        tagItems,
		SyncReviews: syncReviews,
	}
	a.runPushDryRun(p)
}

func (a *App) currentPushOptions(dryRun bool) jj.GitPushOptions {
	opts := jj.GitPushOptions{
		Remote:                a.pushDlg.Remote,
		AllowEmptyDescription: a.pushDlg.AllowEmptyDescription,
		AllowConflicts:        a.pushDlg.AllowConflicts,
		AllowPrivate:          a.pushDlg.AllowPrivate,
		DryRun:                dryRun,
	}
	switch a.pushDlg.Scope {
	case "all":
		opts.All = true
	case "deleted":
		opts.Deleted = true
	case "bookmarks":
		for _, bm := range a.pushDlg.Bookmarks {
			if bm.Checked {
				opts.Bookmarks = append(opts.Bookmarks, bm.Name)
			}
		}
	case "tags":
		for _, tg := range a.pushDlg.Tags {
			if tg.Checked {
				opts.Tags = append(opts.Tags, tg.Name)
			}
		}
	default:
		opts.Tracked = true
	}
	return opts
}

func (a *App) runPushDryRun(p *ProjectUIState) {
	if p == nil || p.Project == nil {
		return
	}
	a.cancelPushDryRun()
	a.pushDryRunSeq++
	gen := a.pushDryRunSeq
	a.pushDlg.DryRunGen = gen
	a.pushDlg.DryRunLoading = true
	a.pushDlg.DryRunErr = ""
	a.pushDlg.DryRunOut = ""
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
				return
			}
			a.pushDlg.DryRunOut = out
		})
	})
}

func (a *App) renderPushDialog() {
	c := ui.Current()
	t := c.Theme()
	title := a.tr.T("dialog.push.title")
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	uikit.Dialog(c.Key("push-dialog"), &a.pushDlg.Open, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Width(560)
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Gap(t.Space(2)), style.Align(style.Center)).Children(func() {
			uikit.Icon(icons.CloudUpload()).Size(16, 16).TextColor(a.theme.SelectedAccent)
			uikit.Text(title).Bold().FontSize(15)
		})

		p := a.dialogProject(a.pushDlg.ProjectID, &a.pushDlg.Open)
		if p == nil {
			return
		}

		// 1. 渲染目标远端下拉框与“管理远端”入口。
		a.renderPushRemoteSelector(p)

		// 2. 渲染推送范围下拉框。
		a.renderPushScopeSelector(p)

		// 3. 按当前范围渲染书签或标签多选列表。
		if a.pushDlg.Scope == "bookmarks" {
			a.renderPushBookmarksPicker(p)
		} else if a.pushDlg.Scope == "tags" {
			a.renderPushTagsPicker(p)
		}

		// 4. 渲染推送选项复选框、dry-run 输出与命令预览。
		execOpts := a.currentPushOptions(false)
		cmdPreview := jj.FormatCommandPreview(jj.GitPushArgs(execOpts)...)
		needsReviewRemote := a.pushDlg.SyncReviews && strings.TrimSpace(a.pushDlg.Remote) == ""
		a.renderPushOptionsAndPreview(p, cmdPreview, needsReviewRemote)

		// 5. 渲染取消与确认推送按钮（删除类操作触发二次确认）。
		a.renderPushDialogFooter(p, execOpts, cmdPreview, needsReviewRemote)
	})
}

func (a *App) renderPushRemoteSelector(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		uikit.Text(a.tr.T("dialog.push.remote_label")).FontSize(12).TextColor(style.Palette.TextMuted)
		ui.Spacer()
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		if uikit.Button(c.Key("push-manage-remotes"), a.tr.T("remotes.manage"), uikit.ButtonOutline).
			Padding(t.Space(0.25), t.Space(1.5)).Clicked() {
			a.pushDlg.Open = false
			a.openRemotesDialog(p)
		}
	})
	remoteSelTrigger, remoteSel := uikit.Select(c.Key("push-remote-select"), &a.pushDlg.Remote)
	remoteLabel := a.pushDlg.Remote
	if remoteLabel == "" {
		remoteLabel = a.tr.T("dialog.push.remote_default")
	}
	remoteSelTrigger.FillWidth().Children(func() {
		uikit.Text(remoteLabel).SingleLine()
	})
	remoteSel.Popup(func(_ ui.Element) {
		defItem := remoteSel.Item("")
		defItem.Children(func() { uikit.Text(a.tr.T("dialog.push.remote_default")).SingleLine() })
		for _, rm := range p.Remotes {
			item := remoteSel.Item(rm.Name)
			label := rm.Name + " (" + rm.URL + ")"
			item.Children(func() { uikit.Text(label).SingleLine().Ellipsis("…") })
		}
	})
	if remoteSelTrigger.Changed() {
		a.runPushDryRun(p)
	}
}

func (a *App) renderPushScopeSelector(p *ProjectUIState) {
	c := ui.Current()
	uikit.Text(a.tr.T("dialog.push.mode_label")).FontSize(12).TextColor(style.Palette.TextMuted)
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	scopeSelTrigger, scopeSel := uikit.Select(c.Key("push-scope-select"), &a.pushDlg.Scope)
	scopeLabel := func(s string) string {
		switch s {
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
	scopeSelTrigger.FillWidth().Children(func() {
		uikit.Text(scopeLabel(a.pushDlg.Scope)).SingleLine()
	})
	scopeSel.Popup(func(_ ui.Element) {
		for _, sc := range []string{"tracked", "all", "bookmarks", "tags", "deleted"} {
			item := scopeSel.Item(sc)
			item.Children(func() { uikit.Text(scopeLabel(sc)).SingleLine() })
		}
	})
	if scopeSelTrigger.Changed() {
		a.runPushDryRun(p)
	}
}

func (a *App) renderPushBookmarksPicker(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	uikit.Text(a.tr.T("dialog.push.bookmarks_label")).FontSize(12).TextColor(style.Palette.TextMuted)
	// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.ScrollView().Style(style.Width(style.Fill), style.Height(96), style.Padding(t.Space(1.5)), style.Gap(t.Space(1)), style.Background(style.Palette.
		Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border), style.Radius(t.Radius)).Children(func() {
		for i := range a.pushDlg.Bookmarks {
			item := &a.pushDlg.Bookmarks[i]
			label := item.Name
			if item.Deleted {
				label += " (" + a.tr.T("refs.deleted_local") + ")"
			}
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			if uikit.Checkbox(c.Key("push-bm-"+item.Name), &item.Checked, label).Changed() {
				a.runPushDryRun(p)
			}
		}
	})
}

func (a *App) renderPushTagsPicker(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
		uikit.Text(a.tr.T("dialog.push.tags_label")).FontSize(12).TextColor(style.Palette.TextMuted).Grow(1)
		if len(a.pushDlg.Tags) > 1 {
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			if uikit.Button(c.Key("push-tags-sel-all"), a.tr.T("wc.select_all"), uikit.ButtonGhost).
				Padding(t.Space(0.25), t.Space(1)).Clicked() {
				for i := range a.pushDlg.Tags {
					a.pushDlg.Tags[i].Checked = true
				}
				a.runPushDryRun(p)
			}
			if uikit.Button(c.Key("push-tags-sel-none"), a.tr.T("wc.select_none"), uikit.ButtonGhost).
				Padding(t.Space(0.25), t.Space(1)).Clicked() {
				for i := range a.pushDlg.Tags {
					a.pushDlg.Tags[i].Checked = false
				}
				a.runPushDryRun(p)
			}
		}
	})
	// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.ScrollView().Style(style.Width(style.Fill), style.Height(96), style.Padding(t.Space(1.5)), style.Gap(t.Space(1)), style.Background(style.Palette.
		Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border), style.Radius(t.Radius)).Children(func() {
		if len(a.pushDlg.Tags) == 0 {
			uikit.Text(a.tr.T("dialog.push.tags_empty")).FontSize(12).TextColor(style.Palette.TextMuted)
			return
		}
		for i := range a.pushDlg.Tags {
			item := &a.pushDlg.Tags[i]
			label := item.Name
			if item.Deleted {
				label += " (" + a.tr.T("refs.deleted_local") + ")"
			}
			if uikit.Checkbox(c.Key("push-tag-"+item.Name), &item.Checked, label).Changed() {
				a.runPushDryRun(p)
			}
		}
	})
}

func (a *App) renderPushOptionsAndPreview(p *ProjectUIState, cmdPreview string, needsReviewRemote bool) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	uikit.Checkbox(c.Key("push-allow-empty"), &a.pushDlg.AllowEmptyDescription, a.tr.T("dialog.push.allow_empty_desc"))
	uikit.Checkbox(c.Key("push-allow-conflicts"), &a.pushDlg.AllowConflicts, a.tr.T("dialog.push.allow_conflicts"))
	uikit.Checkbox(c.Key("push-allow-private"), &a.pushDlg.AllowPrivate, a.tr.T("dialog.push.allow_private"))
	uikit.Checkbox(c.Key("push-sync-reviews"), &a.pushDlg.SyncReviews, a.tr.T("dialog.push.sync_reviews"))
	if needsReviewRemote {
		uikit.Text(a.tr.T("dialog.push.review_remote_required")).FontSize(12).TextColor(style.Palette.Warning).FillWidth()
	}

	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		uikit.Text(a.tr.T("dialog.push.preview_label")).Bold().FontSize(12)
		ui.Spacer()
		if uikit.Button(c.Key("push-refresh-preview"), a.tr.T("dialog.push.refresh_preview"), uikit.ButtonOutline).
			Padding(t.Space(0.5), t.Space(2)).Disabled(a.pushDlg.DryRunLoading).Clicked() {
			a.runPushDryRun(p)
		}
	})
	// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(a.theme.ConsoleBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.ScrollView().Style(style.Width(style.Fill), style.Height(120), style.Padding(t.Space(2)), style.Background(a.theme.ConsoleBg), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(t.Radius)).Children(func() {
		switch {
		case a.pushDlg.DryRunLoading:
			uikit.Text(a.tr.T("dialog.push.preview_loading")).TextColor(a.theme.SelectedAccent)
		case a.pushDlg.DryRunErr != "":
			uikit.Text(a.pushDlg.DryRunErr).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(style.Palette.Danger)
		case strings.TrimSpace(a.pushDlg.DryRunOut) == "":
			uikit.Text(a.tr.T("dialog.push.preview_empty")).TextColor(style.Palette.TextMuted)
		default:
			uikit.Text(a.pushDlg.DryRunOut).Font(a.theme.MonoFont.Family).FontSize(12)
		}
	})

	// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(a.theme.ConsoleBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(1.5)), style.Background(a.theme.ConsoleBg), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(t.Radius)).Children(func() {
		uikit.Text(cmdPreview).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(a.theme.SelectedAccent)
	})
}

func (a *App) renderPushDialogFooter(p *ProjectUIState, execOpts jj.GitPushOptions, cmdPreview string, needsReviewRemote bool) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(t.Space(2))).Children(func() {
		if uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).Clicked() {
			a.pushDlg.Open = false
			a.cancelPushDryRun()
		}
		canPush := !p.Loading && !p.ReviewBusy && !a.pushDlg.DryRunLoading && !needsReviewRemote &&
			(a.pushDlg.Scope != "bookmarks" || len(execOpts.Bookmarks) > 0) &&
			(a.pushDlg.Scope != "tags" || len(execOpts.Tags) > 0)
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		if uikit.Button(c.Key("push-confirm-btn"), a.tr.T("dialog.push.confirm"), uikit.ButtonPrimary).
			Disabled(!canPush).Clicked() && canPush {
			syncRev := a.pushDlg.SyncReviews
			hasDeletion := execOpts.Deleted || strings.Contains(a.pushDlg.DryRunOut, "Delete ") || strings.Contains(strings.ToLower(a.pushDlg.DryRunOut), "delete")
			if hasDeletion {
				affected := append(append([]string(nil), execOpts.Bookmarks...), execOpts.Tags...)
				a.confirmDlg = ConfirmDialogState{
					Open:           true,
					ProjectID:      p.ID,
					Title:          a.tr.T("dialog.danger.push_deleted_title"),
					Message:        a.tr.T("dialog.danger.push_deleted_msg"),
					Affected:       affected,
					CommandPreview: cmdPreview,
					OnConfirm: func() {
						a.pushDlg.Open = false
						a.cancelPushDryRun()
						if a.projects[p.ID] != p {
							return
						}
						a.execPush(p, execOpts, syncRev)
					},
				}
				return
			}
			a.pushDlg.Open = false
			a.cancelPushDryRun()
			a.execPush(p, execOpts, syncRev)
		}
	})
}
