package uiapp

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/config"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/uiapp/oslaunch"
	"jjgo/internal/uikit"
)

// WorkspaceCreateDialogState 保存通过 jj workspace add 创建新工作区的状态。
type WorkspaceCreateDialogState struct {
	Open          bool
	ProjectID     string
	SourceChoice  string
	Revision      string
	SourceLabel   string
	InitialSource string
	Name          string
	Dest          string
	DestDirty     bool
	OpenAfter     bool
}

// WorkspaceForgetNoticeState 在 jj workspace forget 回退后提示用户手动删除目录。
type WorkspaceForgetNoticeState struct {
	Open          bool
	WorkspaceName string
	Root          string
}

func canDeleteWorkspace(ws jj.Workspace) bool {
	return ws.Name != "" && ws.Name != "default" && !ws.Current
}

func sanitizeWorkspaceName(raw string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.TrimSpace(raw) {
		switch r {
		case '/', '\\', ' ', '\t', ':', '@':
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		default:
			b.WriteRune(r)
			lastDash = r == '-'
		}
	}
	return strings.Trim(b.String(), "-")
}

func defaultWorkspaceDest(repoPath, name string) string {
	cleanRepo := filepath.Clean(repoPath)
	cleanName := sanitizeWorkspaceName(name)
	if cleanName == "" {
		cleanName = "ws"
	}
	return filepath.Join(filepath.Dir(cleanRepo), filepath.Base(cleanRepo)+"-"+cleanName)
}

func sameWorkspacePath(a, b string) bool {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == "" || b == "" {
		return false
	}
	return config.SameProjectPath(a, b)
}

func uniqueWorkspaceName(existing []jj.Workspace, base string) string {
	base = sanitizeWorkspaceName(base)
	if base == "" || base == "default" {
		base = "ws-new"
	}
	taken := make(map[string]bool, len(existing)+1)
	taken["default"] = true
	for _, ws := range existing {
		taken[ws.Name] = true
	}
	if !taken[base] {
		return base
	}
	for i := 2; ; i++ {
		cand := base + "-" + strconv.Itoa(i)
		if !taken[cand] {
			return cand
		}
	}
}

func (a *App) closeOtherTabForWorkspaceRoot(root, skipProjectID string) bool {
	if strings.TrimSpace(root) == "" {
		return true
	}
	for _, id := range append([]string(nil), a.projectOrder...) {
		if id == skipProjectID {
			continue
		}
		other := a.projects[id]
		if other != nil && sameWorkspacePath(other.Path, root) {
			if !a.closeProject(id) {
				return false
			}
			if skipProjectID != "" && a.projects[skipProjectID] != nil {
				a.switchProject(skipProjectID)
			}
		}
	}
	return true
}

func (a *App) openWorkspaceCreateDialog(p *ProjectUIState, revision, sourceLabel, suggestedName string) {
	if p == nil {
		return
	}
	revision = strings.TrimSpace(revision)
	name := uniqueWorkspaceName(p.Workspaces, suggestedName)
	a.wsCreateDlg = WorkspaceCreateDialogState{
		Open:          true,
		ProjectID:     p.ID,
		SourceChoice:  revision,
		Revision:      revision,
		SourceLabel:   sourceLabel,
		InitialSource: revision,
		Name:          name,
		Dest:          defaultWorkspaceDest(p.Path, name),
		OpenAfter:     true,
	}
}

type workspaceSourceOption struct {
	value         string
	label         string
	suggestedName string
}

func (a *App) renderWorkspaceCreateDialog() {
	c := ui.Current()
	t := c.Theme()
	title := a.tr.T("dialog.workspace.create_title")

	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	uikit.Dialog(c.Key("ws-create-dialog"), &a.wsCreateDlg.Open, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Width(520)
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			uikit.Icon(icons.Layers()).Size(16, 16).TextColor(a.theme.Workspace)
			uikit.Text(title).Bold().FontSize(15)
		})

		p := a.dialogProject(a.wsCreateDlg.ProjectID, &a.wsCreateDlg.Open)
		if p == nil {
			return
		}

		// 1. 收集来源修订选项并校正当前下拉选中值。
		var opts []workspaceSourceOption
		seen := make(map[string]bool)
		addOpt := func(val, label, suggested string) {
			val = strings.TrimSpace(val)
			if val == "" || seen[val] {
				return
			}
			seen[val] = true
			opts = append(opts, workspaceSourceOption{value: val, label: label, suggestedName: suggested})
		}
		if a.wsCreateDlg.InitialSource != "" {
			lbl := a.wsCreateDlg.SourceLabel
			if lbl == "" {
				lbl = a.wsCreateDlg.InitialSource
			}
			addOpt(a.wsCreateDlg.InitialSource, lbl, "")
		}
		for _, bm := range p.localBookmarks() {
			if bm.Present && bm.TargetCommitID != "" {
				addOpt(bm.TargetCommitID, "bookmark: "+bm.Name+" ("+bm.ShortChangeID()+")", bm.Name)
			}
		}
		for _, bm := range p.visibleRemoteBookmarks(a.cfg.HideGitTrackingRefs) {
			if bm.Present && bm.TargetCommitID != "" {
				addOpt(bm.TargetCommitID, "remote: "+bm.FullName()+" ("+bm.ShortChangeID()+")", bm.Name)
			}
		}
		if p.WorkingCopy != nil {
			addOpt("@", "@ ("+p.WorkingCopy.DisplayChangeID()+")", "")
		}
		if p.SelectedCommitID != "" {
			addOpt(p.SelectedCommitID, p.revisionLabel(p.SelectedCommitID), "")
		}
		if !seen[strings.TrimSpace(a.wsCreateDlg.Revision)] && !seen[a.wsCreateDlg.SourceChoice] {
			a.wsCreateDlg.SourceChoice = ""
		}

		// 2. 渲染来源修订下拉框与自定义表达式输入框。
		a.renderWorkspaceSourcePicker(p, opts, seen)

		// 3. 校验工作区名称与目标路径并构造提交回调。
		name := strings.TrimSpace(a.wsCreateDlg.Name)
		dest := strings.TrimSpace(a.wsCreateDlg.Dest)
		nameBlockedDefault, nameDuplicate, destDuplicate := validateWorkspaceCreateInput(p, name, dest)
		canCreate := !p.Loading && dest != "" && !nameBlockedDefault && !nameDuplicate && !destDuplicate
		submit := func() {
			a.submitWorkspaceCreate(p, canCreate)
		}

		// 4. 渲染名称、目标路径（含浏览按钮）、创建后打开选项及命令预览。
		a.renderWorkspaceCreateForm(p, name, dest, nameBlockedDefault, nameDuplicate, destDuplicate, submit)

		// 5. 渲染取消与创建底部操作按钮。
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(t.Space(2))).Children(func() {
			if uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).Clicked() {
				a.wsCreateDlg.Open = false
			}
			if uikit.Button(c.Key("ws-create-confirm"), a.tr.T("dialog.workspace.confirm_create"), uikit.ButtonPrimary).
				Disabled(!canCreate).Clicked() {
				submit()
			}
		})
	})
}

func (a *App) renderWorkspaceSourcePicker(p *ProjectUIState, opts []workspaceSourceOption, seen map[string]bool) {
	c := ui.Current()
	uikit.Text(a.tr.T("dialog.workspace.source_label")).FontSize(12).TextColor(s.Palette.TextMuted)
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	sourceSelTrigger, sourceSel := uikit.Select(c.Key("ws-create-source-select"), &a.wsCreateDlg.SourceChoice)
	triggerLabel := a.tr.T("dialog.workspace.source_custom")
	for _, opt := range opts {
		if opt.value == a.wsCreateDlg.SourceChoice {
			triggerLabel = opt.label
			break
		}
	}
	sourceSelTrigger.FillWidth().Children(func() {
		uikit.Text(triggerLabel).SingleLine().Ellipsis("…")
	})
	sourceSel.Popup(func(_ ui.Element) {
		for _, opt := range opts {
			item := sourceSel.Item(opt.value)
			lbl := opt.label
			item.Children(func() { uikit.Text(lbl).SingleLine().Ellipsis("…") })
		}
		customItem := sourceSel.Item("")
		customItem.Children(func() { uikit.Text(a.tr.T("dialog.workspace.source_custom")).SingleLine() })
	})
	if sourceSelTrigger.Changed() && a.wsCreateDlg.SourceChoice != "" {
		a.wsCreateDlg.Revision = a.wsCreateDlg.SourceChoice
		for _, opt := range opts {
			if opt.value == a.wsCreateDlg.SourceChoice && opt.suggestedName != "" && strings.TrimSpace(a.wsCreateDlg.Name) == "" {
				a.wsCreateDlg.Name = uniqueWorkspaceName(p.Workspaces, opt.suggestedName)
				if !a.wsCreateDlg.DestDirty {
					a.wsCreateDlg.Dest = defaultWorkspaceDest(p.Path, a.wsCreateDlg.Name)
				}
				break
			}
		}
	}

	ui.Column().Key("ws-create-rev-wrap").Style(s.Width(s.Fill)).Children(func() {
		revInp := uikit.TextBox(c.Key("ws-create-rev"), &a.wsCreateDlg.Revision, uikit.TextBoxOptions{}).
			Placeholder(a.tr.T("dialog.workspace.source_placeholder")).
			FillWidth()
		if revInp.Changed() {
			if seen[strings.TrimSpace(a.wsCreateDlg.Revision)] {
				a.wsCreateDlg.SourceChoice = strings.TrimSpace(a.wsCreateDlg.Revision)
			} else {
				a.wsCreateDlg.SourceChoice = ""
			}
		}
	})
}

func validateWorkspaceCreateInput(p *ProjectUIState, name, dest string) (nameBlockedDefault, nameDuplicate, destDuplicate bool) {
	nameBlockedDefault = name == "default"
	destDuplicate = sameWorkspacePath(p.Path, dest)
	for _, ws := range p.Workspaces {
		if name != "" && ws.Name == name {
			nameDuplicate = true
		}
		if dest != "" && sameWorkspacePath(ws.Root, dest) {
			destDuplicate = true
		}
	}
	return nameBlockedDefault, nameDuplicate, destDuplicate
}

func (a *App) submitWorkspaceCreate(p *ProjectUIState, canCreate bool) {
	if !canCreate || !p.beginWrite(a.tr.T("status.loading")) {
		return
	}
	dlg := a.wsCreateDlg
	a.wsCreateDlg.Open = false
	client := p.Project.Client
	projID, ctx := p.ID, p.bgContext()
	cleanDest := filepath.Clean(strings.TrimSpace(dlg.Dest))
	cleanName := strings.TrimSpace(dlg.Name)
	cleanRev := strings.TrimSpace(dlg.Revision)

	a.goBG(func() {
		err := client.WorkspaceAdd(ctx, cleanDest, cleanName, cleanRev)
		a.postUI(func() {
			p.endWrite()
			if a.projects[projID] != p {
				return
			}
			if err != nil {
				p.StatusErr = err.Error()
				return
			}
			msg := a.tr.T("toast.workspace_created")
			p.ToastMsg = msg
			a.pushToast(uikit.ToastSuccess, msg)
			a.RefreshProject(p, true)
			if dlg.OpenAfter {
				a.OpenDirectory(cleanDest)
			}
		})
	})
}

func (a *App) renderWorkspaceCreateForm(

	p *ProjectUIState,
	name, dest string,
	nameBlockedDefault, nameDuplicate, destDuplicate bool,
	submit func(),
) {
	c := ui.Current()
	t := c.Theme()
	uikit.Text(a.tr.T("dialog.workspace.name_label")).FontSize(12).TextColor(s.Palette.TextMuted)
	ui.Column().Key("ws-create-name-wrap").Style(s.Width(s.Fill)).Children(func() {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		nameInp := uikit.TextBox(c.Key("ws-create-name"), &a.wsCreateDlg.Name, uikit.TextBoxOptions{}).
			Placeholder(a.tr.T("dialog.workspace.name_placeholder")).
			FillWidth().
			AutoFocus()
		if nameInp.Changed() && !a.wsCreateDlg.DestDirty {
			a.wsCreateDlg.Dest = defaultWorkspaceDest(p.Path, a.wsCreateDlg.Name)
		}
		if nameInp.Submitted() {
			submit()
		}
	})
	if nameBlockedDefault {
		uikit.Text(a.tr.T("dialog.workspace.name_default_blocked")).FontSize(12).TextColor(s.Palette.Danger)
	} else if nameDuplicate {
		uikit.Text(a.tr.T("dialog.workspace.name_exists")).FontSize(12).TextColor(s.Palette.Warning)
	}

	uikit.Text(a.tr.T("dialog.workspace.dest_label")).FontSize(12).TextColor(s.Palette.TextMuted)
	// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("ws-create-dest-row").Style(s.Width(s.Fill), s.Gap(t.Space(1.5)), s.Align(s.Center)).Children(func() {
		ui.Column().Key("ws-create-dest-wrap").Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			destInp := uikit.TextBox(c.Key("ws-create-dest"), &a.wsCreateDlg.Dest, uikit.TextBoxOptions{}).
				Placeholder(a.tr.T("dialog.workspace.dest_placeholder")).
				FillWidth()
			if destInp.Changed() {
				a.wsCreateDlg.DestDirty = true
			}
			if destInp.Submitted() {
				submit()
			}
		})
		if uikit.Button(c.Key("ws-create-browse"), a.tr.T("dialog.workspace.browse"), uikit.ButtonOutline).
			Padding(t.Space(1), t.Space(2)).Clicked() {
			a.goBG(func() {
				dir, err := a.openDirDialog()
				a.postUI(func() {
					if err != nil || strings.TrimSpace(dir) == "" || !a.wsCreateDlg.Open {
						return
					}
					chosen := filepath.Clean(strings.TrimSpace(dir))
					if entries, readErr := os.ReadDir(chosen); readErr == nil && len(entries) > 0 {
						if sub := sanitizeWorkspaceName(a.wsCreateDlg.Name); sub != "" {
							chosen = filepath.Join(chosen, sub)
						}
					}
					a.wsCreateDlg.Dest = chosen
					a.wsCreateDlg.DestDirty = true
				})
			})
		}
	})
	if destDuplicate {
		uikit.Text(a.tr.T("dialog.workspace.dest_exists")).FontSize(12).TextColor(s.Palette.Danger)
	}

	uikit.Checkbox(c.Key("ws-create-open-after"), &a.wsCreateDlg.OpenAfter, a.tr.T("dialog.workspace.open_after"))

	previewDest := dest
	if previewDest == "" {
		previewDest = "<destination>"
	}
	cmdPreview := jj.FormatCommandPreview(jj.WorkspaceAddArgs(previewDest, name, strings.TrimSpace(a.wsCreateDlg.Revision))...)
	// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(a.theme.ConsoleBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(1.5)), s.Background(a.theme.ConsoleBg), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(t.Radius)).Children(func() {
		uikit.Text(cmdPreview).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(a.theme.SelectedAccent)
	})
}

func (a *App) promptWorkspaceDelete(p *ProjectUIState, ws jj.Workspace) {
	if p == nil || p.Project == nil || !canDeleteWorkspace(ws) {
		return
	}
	affected := []string{ws.Name}
	if ws.Root != "" {
		affected = append(affected, ws.Root)
	}
	a.confirmDlg = ConfirmDialogState{
		Open:           true,
		ProjectID:      p.ID,
		Title:          a.tr.T("dialog.workspace.delete_title"),
		Message:        a.tr.T("dialog.workspace.delete_msg"),
		Affected:       affected,
		CommandPreview: jj.FormatCommandPreview(jj.WorkspaceRemoveArgs(ws.Name)...),
		OnConfirm: func() {
			if a.projects[p.ID] != p {
				return
			}
			if !a.closeOtherTabForWorkspaceRoot(ws.Root, p.ID) {
				return
			}
			if !p.beginWrite(a.tr.T("status.loading")) {
				return
			}
			client := p.Project.Client
			projID, ctx := p.ID, p.bgContext()
			wsName := ws.Name
			wsRoot := ws.Root

			a.goBG(func() {
				res, err := client.WorkspaceRemove(ctx, wsName, wsRoot)
				a.postUI(func() {
					p.endWrite()
					if a.projects[projID] != p {
						return
					}
					if err != nil {
						p.StatusErr = err.Error()
						return
					}
					a.RefreshProject(p, true)
					if res.UsedForget {
						msg := a.tr.T("toast.workspace_forgotten")
						p.ToastMsg = msg
						a.pushToast(uikit.ToastWarning, msg)
						a.wsForgetNotice = WorkspaceForgetNoticeState{
							Open:          true,
							WorkspaceName: wsName,
							Root:          res.Root,
						}
					} else {
						msg := a.tr.T("toast.workspace_removed")
						p.ToastMsg = msg
						a.pushToast(uikit.ToastSuccess, msg)
					}
				})
			})
		},
	}
}

func (a *App) renderWorkspaceForgetNoticeDialog() {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	services := c.Services()
	title := a.tr.T("dialog.workspace.forget_notice_title")

	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	uikit.Dialog(c.Key("ws-forget-notice-dialog"), &a.wsForgetNotice.Open, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Width(500)
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			uikit.Icon(icons.TriangleAlert()).Size(18, 18).TextColor(s.Palette.Warning)
			uikit.Text(title).Bold().FontSize(15)
		})

		uikit.Text(a.tr.T("dialog.workspace.forget_notice_msg")).TextColor(s.Palette.TextMuted)

		root := strings.TrimSpace(a.wsForgetNotice.Root)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if root != "" {
			// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(a.theme.ConsoleBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(1.5), t.Space(2)), s.Gap(t.Space(1.5)), s.Align(s.Center), s.Background(a.theme.ConsoleBg), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(t.Radius)).Children(func() {
				uikit.Text(root).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(s.Palette.Warning).Grow(1).MinWidth(0)
				if uikit.Button(c.Key("ws-forget-copy-path"), "", uikit.ButtonGhost).
					Size(24, 24).Padding(0).Center().Radius(4).
					Label(a.tr.T("refs.workspace_copy_path")).
					Tooltip(a.tr.T("refs.workspace_copy_path")).
					Children(func() { uikit.Icon(icons.Copy()).Size(13, 13).TextColor(s.Palette.TextMuted) }).
					Clicked() {
					services.WriteClipboard(root)
					a.pushToast(uikit.ToastSuccess, a.tr.T("toast.copied"))
				}
			})
		}

		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(t.Space(2))).Children(func() {
			if root != "" {
				if uikit.Button(c.Key("ws-forget-open-dir"), a.tr.T("dialog.workspace.forget_notice_open_dir"), uikit.ButtonOutline).Clicked() {
					target := root
					a.goBG(func() {
						_ = oslaunch.LaunchWorkspacePath(target, true, false)
					})
				}
			}
			if uikit.Button(c.Key("ws-forget-ok"), a.tr.T("dialog.workspace.forget_notice_ok"), uikit.ButtonPrimary).AutoFocus().Clicked() {
				a.wsForgetNotice.Open = false
			}
		})
	})
}
