package uiapp

import (
	"context"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/jj"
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

func (a *App) renderPushDialog(c *ui.Context) {
	t := c.Theme()
	title := a.tr.T("dialog.push.title")
	components.Dialog(c.Key("push-dialog"), &a.pushDlg.Open, components.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Width(560)
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.CloudUpload()).Size(16, 16).TextColor(a.theme.SelectedAccent)
			components.Text(c, title).Bold().FontSize(15)
		})

		p := a.dialogProject(a.pushDlg.ProjectID, &a.pushDlg.Open)
		if p == nil {
			return
		}

		// 1. 渲染目标远端下拉框与“管理远端”入口。
		a.renderPushRemoteSelector(c, p)

		// 2. 渲染推送范围下拉框。
		a.renderPushScopeSelector(c, p)

		// 3. 按当前范围渲染书签或标签多选列表。
		if a.pushDlg.Scope == "bookmarks" {
			a.renderPushBookmarksPicker(c, p)
		} else if a.pushDlg.Scope == "tags" {
			a.renderPushTagsPicker(c, p)
		}

		// 4. 渲染推送选项复选框、dry-run 输出与命令预览。
		execOpts := a.currentPushOptions(false)
		cmdPreview := jj.FormatCommandPreview(jj.GitPushArgs(execOpts)...)
		needsReviewRemote := a.pushDlg.SyncReviews && strings.TrimSpace(a.pushDlg.Remote) == ""
		a.renderPushOptionsAndPreview(c, p, cmdPreview, needsReviewRemote)

		// 5. 渲染取消与确认推送按钮（删除类操作触发二次确认）。
		a.renderPushDialogFooter(c, p, execOpts, cmdPreview, needsReviewRemote)
	})
}

func (a *App) renderPushRemoteSelector(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		components.Text(c, a.tr.T("dialog.push.remote_label")).FontSize(12).TextColor(t.TextMuted)
		ui.Spacer(c)
		if components.Button(c.Key("push-manage-remotes"), a.tr.T("remotes.manage"), components.ButtonOutline).
			Padding(t.Space(0.25), t.Space(1.5)).Clicked() {
			a.pushDlg.Open = false
			a.openRemotesDialog(p)
		}
	})
	remoteSel := components.Select(c.Key("push-remote-select"), &a.pushDlg.Remote)
	remoteLabel := a.pushDlg.Remote
	if remoteLabel == "" {
		remoteLabel = a.tr.T("dialog.push.remote_default")
	}
	remoteSel.Trigger.FillWidth().Children(func() {
		components.Text(c, remoteLabel).SingleLine()
	})
	remoteSel.Popup(func(_ ui.Element) {
		defItem := remoteSel.Item("")
		defItem.Children(func() { components.Text(c, a.tr.T("dialog.push.remote_default")).SingleLine() })
		for _, rm := range p.Remotes {
			item := remoteSel.Item(rm.Name)
			label := rm.Name + " (" + rm.URL + ")"
			item.Children(func() { components.Text(c, label).SingleLine().Ellipsis("…") })
		}
	})
	if remoteSel.Trigger.Changed() {
		a.runPushDryRun(p)
	}
}

func (a *App) renderPushScopeSelector(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	components.Text(c, a.tr.T("dialog.push.mode_label")).FontSize(12).TextColor(t.TextMuted)
	scopeSel := components.Select(c.Key("push-scope-select"), &a.pushDlg.Scope)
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
	scopeSel.Trigger.FillWidth().Children(func() {
		components.Text(c, scopeLabel(a.pushDlg.Scope)).SingleLine()
	})
	scopeSel.Popup(func(_ ui.Element) {
		for _, sc := range []string{"tracked", "all", "bookmarks", "tags", "deleted"} {
			item := scopeSel.Item(sc)
			item.Children(func() { components.Text(c, scopeLabel(sc)).SingleLine() })
		}
	})
	if scopeSel.Trigger.Changed() {
		a.runPushDryRun(p)
	}
}

func (a *App) renderPushBookmarksPicker(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	components.Text(c, a.tr.T("dialog.push.bookmarks_label")).FontSize(12).TextColor(t.TextMuted)
	ui.Scroll(c).FillWidth().Height(96).Padding(t.Space(1.5)).Gap(t.Space(1)).
		Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Children(func() {
		for i := range a.pushDlg.Bookmarks {
			item := &a.pushDlg.Bookmarks[i]
			label := item.Name
			if item.Deleted {
				label += " (" + a.tr.T("refs.deleted_local") + ")"
			}
			if components.Checkbox(c.Key("push-bm-"+item.Name), &item.Checked, label).Changed() {
				a.runPushDryRun(p)
			}
		}
	})
}

func (a *App) renderPushTagsPicker(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(1)).Children(func() {
		components.Text(c, a.tr.T("dialog.push.tags_label")).FontSize(12).TextColor(t.TextMuted).Grow(1)
		if len(a.pushDlg.Tags) > 1 {
			if components.Button(c.Key("push-tags-sel-all"), a.tr.T("wc.select_all"), components.ButtonGhost).
				Padding(t.Space(0.25), t.Space(1)).Clicked() {
				for i := range a.pushDlg.Tags {
					a.pushDlg.Tags[i].Checked = true
				}
				a.runPushDryRun(p)
			}
			if components.Button(c.Key("push-tags-sel-none"), a.tr.T("wc.select_none"), components.ButtonGhost).
				Padding(t.Space(0.25), t.Space(1)).Clicked() {
				for i := range a.pushDlg.Tags {
					a.pushDlg.Tags[i].Checked = false
				}
				a.runPushDryRun(p)
			}
		}
	})
	ui.Scroll(c).FillWidth().Height(96).Padding(t.Space(1.5)).Gap(t.Space(1)).
		Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Children(func() {
		if len(a.pushDlg.Tags) == 0 {
			components.Text(c, a.tr.T("dialog.push.tags_empty")).FontSize(12).TextColor(t.TextMuted)
			return
		}
		for i := range a.pushDlg.Tags {
			item := &a.pushDlg.Tags[i]
			label := item.Name
			if item.Deleted {
				label += " (" + a.tr.T("refs.deleted_local") + ")"
			}
			if components.Checkbox(c.Key("push-tag-"+item.Name), &item.Checked, label).Changed() {
				a.runPushDryRun(p)
			}
		}
	})
}

func (a *App) renderPushOptionsAndPreview(c *ui.Context, p *ProjectUIState, cmdPreview string, needsReviewRemote bool) {
	t := c.Theme()
	components.Checkbox(c.Key("push-allow-empty"), &a.pushDlg.AllowEmptyDescription, a.tr.T("dialog.push.allow_empty_desc"))
	components.Checkbox(c.Key("push-allow-conflicts"), &a.pushDlg.AllowConflicts, a.tr.T("dialog.push.allow_conflicts"))
	components.Checkbox(c.Key("push-allow-private"), &a.pushDlg.AllowPrivate, a.tr.T("dialog.push.allow_private"))
	components.Checkbox(c.Key("push-sync-reviews"), &a.pushDlg.SyncReviews, a.tr.T("dialog.push.sync_reviews"))
	if needsReviewRemote {
		components.Text(c, a.tr.T("dialog.push.review_remote_required")).FontSize(12).TextColor(t.Warning).FillWidth()
	}

	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		components.Text(c, a.tr.T("dialog.push.preview_label")).Bold().FontSize(12)
		ui.Spacer(c)
		if components.Button(c.Key("push-refresh-preview"), a.tr.T("dialog.push.refresh_preview"), components.ButtonOutline).
			Padding(t.Space(0.5), t.Space(2)).Disabled(a.pushDlg.DryRunLoading).Clicked() {
			a.runPushDryRun(p)
		}
	})
	ui.Scroll(c).FillWidth().Height(120).Padding(t.Space(2)).Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
		switch {
		case a.pushDlg.DryRunLoading:
			components.Text(c, a.tr.T("dialog.push.preview_loading")).TextColor(a.theme.SelectedAccent)
		case a.pushDlg.DryRunErr != "":
			components.Text(c, a.pushDlg.DryRunErr).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(t.Danger)
		case strings.TrimSpace(a.pushDlg.DryRunOut) == "":
			components.Text(c, a.tr.T("dialog.push.preview_empty")).TextColor(t.TextMuted)
		default:
			components.Text(c, a.pushDlg.DryRunOut).Font(a.theme.MonoFont.Family).FontSize(12)
		}
	})

	ui.Column(c).FillWidth().Padding(t.Space(1.5)).Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
		components.Text(c, cmdPreview).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(a.theme.SelectedAccent)
	})
}

func (a *App) renderPushDialogFooter(c *ui.Context, p *ProjectUIState, execOpts jj.GitPushOptions, cmdPreview string, needsReviewRemote bool) {
	t := c.Theme()
	ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(2)).Children(func() {
		if components.Button(c, a.tr.T("dialog.cancel"), components.ButtonSecondary).Clicked() {
			a.pushDlg.Open = false
			a.cancelPushDryRun()
		}
		canPush := !p.Loading && !p.ReviewBusy && !a.pushDlg.DryRunLoading && !needsReviewRemote &&
			(a.pushDlg.Scope != "bookmarks" || len(execOpts.Bookmarks) > 0) &&
			(a.pushDlg.Scope != "tags" || len(execOpts.Tags) > 0)
		if components.Button(c.Key("push-confirm-btn"), a.tr.T("dialog.push.confirm"), components.ButtonPrimary).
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
