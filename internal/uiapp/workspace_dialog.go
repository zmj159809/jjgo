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
	openSig       *ui.Signal[bool]
	sourceSig     *ui.Signal[string]
	revTextSig    *ui.Signal[string]
	nameSig       *ui.Signal[string]
	destSig       *ui.Signal[string]
	openAfterSig  *ui.Signal[bool]
	revSig        *ui.Signal[uint64]
}

// WorkspaceForgetNoticeState 在 jj workspace forget 回退后提示用户手动删除目录。
type WorkspaceForgetNoticeState struct {
	Open          bool
	WorkspaceName string
	Root          string
	openSig       *ui.Signal[bool]
	revSig        *ui.Signal[uint64]
}

func (a *App) ensureWorkspaceCreateSignals() {
	d := &a.wsCreateDlg
	ensureSignal(&d.openSig, d.Open)
	ensureSignal(&d.sourceSig, d.SourceChoice)
	ensureSignal(&d.revTextSig, d.Revision)
	ensureSignal(&d.nameSig, d.Name)
	ensureSignal(&d.destSig, d.Dest)
	ensureSignal(&d.openAfterSig, d.OpenAfter)
	ensureSignal(&d.revSig, 0)
}

func (a *App) closeWorkspaceCreateDialog() {
	a.ensureWorkspaceCreateSignals()
	a.wsCreateDlg.Open = false
	a.wsCreateDlg.openSig.Set(false)
}

func (a *App) openWorkspaceForgetNotice(name, root string) {
	openSig := ensureSignal(&a.wsForgetNotice.openSig, false)
	revSig := ensureSignal(&a.wsForgetNotice.revSig, 0)
	a.wsForgetNotice = WorkspaceForgetNoticeState{
		Open:          true,
		WorkspaceName: name,
		Root:          root,
		openSig:       openSig,
		revSig:        revSig,
	}
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(true)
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
	dest := defaultWorkspaceDest(p.Path, name)
	a.ensureWorkspaceCreateSignals()
	d := &a.wsCreateDlg
	openSig, sourceSig, revTextSig := d.openSig, d.sourceSig, d.revTextSig
	nameSig, destSig, openAfterSig, revSig := d.nameSig, d.destSig, d.openAfterSig, d.revSig
	a.wsCreateDlg = WorkspaceCreateDialogState{
		Open:          true,
		ProjectID:     p.ID,
		SourceChoice:  revision,
		Revision:      revision,
		SourceLabel:   sourceLabel,
		InitialSource: revision,
		Name:          name,
		Dest:          dest,
		OpenAfter:     true,
		openSig:       openSig,
		sourceSig:     sourceSig,
		revTextSig:    revTextSig,
		nameSig:       nameSig,
		destSig:       destSig,
		openAfterSig:  openAfterSig,
		revSig:        revSig,
	}
	sourceSig.Set(revision)
	revTextSig.Set(revision)
	nameSig.Set(name)
	destSig.Set(dest)
	openAfterSig.Set(true)
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(true)
}

type workspaceSourceOption struct {
	value         string
	label         string
	suggestedName string
}

func (a *App) renderWorkspaceCreateDialog() {
	c := ui.Current()
	d := &a.wsCreateDlg
	a.ensureWorkspaceCreateSignals()
	ui.Watch(d.openSig.Get, func(open, _ bool) { d.Open = open })
	ui.Watch(d.sourceSig.Get, func(v, _ string) { d.SourceChoice = v })
	ui.Watch(d.revTextSig.Get, func(v, _ string) { d.Revision = v })
	ui.Watch(d.nameSig.Get, func(v, _ string) { d.Name = v })
	ui.Watch(d.destSig.Get, func(v, _ string) { d.Dest = v })
	ui.Watch(d.openAfterSig.Get, func(v, _ bool) { d.OpenAfter = v })

	title := a.tr.T("dialog.workspace.create_title")
	uikit.Dialog(d.openSig, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Key("ws-create-dialog").Style(s.Width(520))
		ui.Row().Style(
			s.Align(s.Center),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
		).Children(func() {
			uikit.Icon(icons.Layers()).Style(s.Width(16), s.Height(16), s.TextColor(func() s.Color { return a.currentTheme().Workspace }))
			uikit.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(15))
		})

		p := a.dialogProjectForOpen(d.ProjectID, d.openSig)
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
		if d.InitialSource != "" {
			lbl := d.SourceLabel
			if lbl == "" {
				lbl = d.InitialSource
			}
			addOpt(d.InitialSource, lbl, "")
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
		if !seen[strings.TrimSpace(d.revTextSig.Peek())] && !seen[d.sourceSig.Peek()] {
			d.SourceChoice = ""
			d.sourceSig.Set("")
		}

		// 2. 渲染来源修订下拉框与自定义表达式输入框。
		a.renderWorkspaceSourcePicker(p, opts, seen)

		// 3. 校验逻辑与提交回调。
		canCreate := func() bool {
			name := strings.TrimSpace(d.nameSig.Get())
			dest := strings.TrimSpace(d.destSig.Get())
			nameBlockedDefault, nameDuplicate, destDuplicate := validateWorkspaceCreateInput(p, name, dest)
			return !p.isLoadingValue() && dest != "" && !nameBlockedDefault && !nameDuplicate && !destDuplicate
		}
		submit := func() {
			a.submitWorkspaceCreate(p)
		}

		// 4. 渲染名称、目标路径（含浏览按钮）、创建后打开选项及命令预览。
		a.renderWorkspaceCreateForm(p, submit)

		// 5. 渲染取消与创建底部操作按钮。
		ui.Row().Style(
			s.Width(s.Fill),
			s.Justify(s.End),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
		).Children(func() {
			uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).OnClick(func() {
				a.closeWorkspaceCreateDialog()
			})
			uikit.Button(a.tr.T("dialog.workspace.confirm_create"), uikit.ButtonPrimary).
				Key("ws-create-confirm").
				Disabled(func() bool { return !canCreate() }).
				OnClick(submit)
		})
	})
}

func (a *App) renderWorkspaceSourcePicker(p *ProjectUIState, opts []workspaceSourceOption, seen map[string]bool) {
	d := &a.wsCreateDlg
	uikit.Text(a.tr.T("dialog.workspace.source_label")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	sourceSelTrigger, sourceSel := uikit.Select(d.sourceSig)
	sourceSelTrigger.Key("ws-create-source-select").Style(s.Width(s.Fill)).Children(func() {
		uikit.Text(func() string {
			choice := d.sourceSig.Get()
			for _, opt := range opts {
				if opt.value == choice {
					return opt.label
				}
			}
			return a.tr.T("dialog.workspace.source_custom")
		}).Style(s.SingleLine(true), s.Ellipsis("…"))
	})
	sourceSel.Popup(func(_ ui.Element) {
		for _, opt := range opts {
			opt := opt
			sourceSel.Item(opt.value).Children(func() { uikit.Text(opt.label).Style(s.SingleLine(true), s.Ellipsis("…")) })
		}
		sourceSel.Item("").Children(func() { uikit.Text(a.tr.T("dialog.workspace.source_custom")).Style(s.SingleLine(true)) })
	})
	ui.Watch(d.sourceSig.Get, func(choice, _ string) {
		if choice == "" {
			return
		}
		if d.revTextSig.Peek() != choice {
			d.revTextSig.Set(choice)
		}
		for _, opt := range opts {
			if opt.value == choice && opt.suggestedName != "" && strings.TrimSpace(d.nameSig.Peek()) == "" {
				suggested := uniqueWorkspaceName(p.Workspaces, opt.suggestedName)
				d.nameSig.Set(suggested)
				if !d.DestDirty {
					d.destSig.Set(defaultWorkspaceDest(p.Path, suggested))
				}
				break
			}
		}
	})

	ui.Column().Key("ws-create-rev-wrap").Style(s.Width(s.Fill)).Children(func() {
		uikit.TextInput(d.revTextSig).Key("ws-create-rev").
			Placeholder(a.tr.T("dialog.workspace.source_placeholder")).
			Style(s.Width(s.Fill)).
			OnChange(func() {
				rev := strings.TrimSpace(d.revTextSig.Peek())
				if seen[rev] {
					d.sourceSig.Set(rev)
				} else {
					d.sourceSig.Set("")
				}
			})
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

func (a *App) submitWorkspaceCreate(p *ProjectUIState) {
	d := &a.wsCreateDlg
	name := strings.TrimSpace(d.nameSig.Peek())
	dest := strings.TrimSpace(d.destSig.Peek())
	nameBlockedDefault, nameDuplicate, destDuplicate := validateWorkspaceCreateInput(p, name, dest)
	canCreate := !p.isLoadingValue() && dest != "" && !nameBlockedDefault && !nameDuplicate && !destDuplicate
	if !canCreate || !p.beginWrite(a.tr.T("status.loading")) {
		return
	}
	openAfter := d.openAfterSig.Peek()
	cleanDest := filepath.Clean(dest)
	cleanName := name
	cleanRev := strings.TrimSpace(d.revTextSig.Peek())
	a.closeWorkspaceCreateDialog()
	client := p.Project.Client
	projID, ctx := p.ID, p.bgContext()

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
			if openAfter {
				a.OpenDirectory(cleanDest)
			}
		})
	})
}

func (a *App) renderWorkspaceCreateForm(p *ProjectUIState, submit func()) {
	c := ui.Current()
	d := &a.wsCreateDlg
	mono := func() string { return a.currentTheme().MonoFont.Family }

	uikit.Text(a.tr.T("dialog.workspace.name_label")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	ui.Column().Key("ws-create-name-wrap").Style(s.Width(s.Fill)).Children(func() {
		uikit.TextInput(d.nameSig).
			Placeholder(a.tr.T("dialog.workspace.name_placeholder")).
			OnSubmit(submit).
			Key("ws-create-name").
			Style(s.Width(s.Fill)).
			AutoFocus().
			OnChange(func() {
				if !d.DestDirty {
					d.destSig.Set(defaultWorkspaceDest(p.Path, d.nameSig.Peek()))
				}
			})
	})
	nameIssue := func() string {
		name := strings.TrimSpace(d.nameSig.Get())
		blocked, dup, _ := validateWorkspaceCreateInput(p, name, "")
		if blocked {
			return "blocked"
		}
		if dup {
			return "dup"
		}
		return ""
	}
	ui.Show(func() bool { return nameIssue() == "blocked" }, func() {
		uikit.Text(a.tr.T("dialog.workspace.name_default_blocked")).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
	})
	ui.Show(func() bool { return nameIssue() == "dup" }, func() {
		uikit.Text(a.tr.T("dialog.workspace.name_exists")).Style(s.FontSize(12), s.TextColor(s.Palette.Warning))
	})

	uikit.Text(a.tr.T("dialog.workspace.dest_label")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	ui.Row().Key("ws-create-dest-row").Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) }),
	).Children(func() {
		ui.Column().Key("ws-create-dest-wrap").Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			uikit.TextInput(d.destSig).
				Placeholder(a.tr.T("dialog.workspace.dest_placeholder")).
				OnSubmit(submit).
				Key("ws-create-dest").
				Style(s.Width(s.Fill)).
				OnChange(func() { d.DestDirty = true })
		})
		uikit.Button(a.tr.T("dialog.workspace.browse"), uikit.ButtonOutline).
			Key("ws-create-browse").
			Style(s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Padding(t.Space(1), t.Space(2))
			})).
			OnClick(func() {
				a.goBG(func() {
					dir, err := a.openDirDialog()
					a.postUI(func() {
						if err != nil || strings.TrimSpace(dir) == "" || !a.wsCreateDlg.Open {
							return
						}
						chosen := filepath.Clean(strings.TrimSpace(dir))
						if entries, readErr := os.ReadDir(chosen); readErr == nil && len(entries) > 0 {
							if sub := sanitizeWorkspaceName(a.wsCreateDlg.nameSig.Peek()); sub != "" {
								chosen = filepath.Join(chosen, sub)
							}
						}
						a.wsCreateDlg.Dest = chosen
						a.wsCreateDlg.destSig.Set(chosen)
						a.wsCreateDlg.DestDirty = true
					})
				})
			})
	})
	ui.Show(func() bool {
		_, _, destDup := validateWorkspaceCreateInput(p, "", strings.TrimSpace(d.destSig.Get()))
		return destDup
	}, func() {
		uikit.Text(a.tr.T("dialog.workspace.dest_exists")).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
	})

	uikit.Checkbox(d.openAfterSig, a.tr.T("dialog.workspace.open_after")).Key("ws-create-open-after")

	cmdPreview := func() string {
		previewDest := strings.TrimSpace(d.destSig.Get())
		if previewDest == "" {
			previewDest = "<destination>"
		}
		return jj.FormatCommandPreview(jj.WorkspaceAddArgs(previewDest, strings.TrimSpace(d.nameSig.Get()), strings.TrimSpace(d.revTextSig.Get()))...)
	}
	ui.Column().Style(
		s.Width(s.Fill),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(
				s.Padding(t.Space(1.5)),
				s.Background(a.currentTheme().ConsoleBg),
				s.Radius(t.Radius),
			)
		}),
	).Children(func() {
		uikit.Text(cmdPreview).Style(s.Font(mono), s.FontSize(12), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }))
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
	a.openConfirmDialog(ConfirmDialogState{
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
						a.openWorkspaceForgetNotice(wsName, res.Root)
					} else {
						msg := a.tr.T("toast.workspace_removed")
						p.ToastMsg = msg
						a.pushToast(uikit.ToastSuccess, msg)
					}
				})
			})
		},
	})
}

func (a *App) renderWorkspaceForgetNoticeDialog() {
	c := ui.Current()
	openSig := ensureSignal(&a.wsForgetNotice.openSig, a.wsForgetNotice.Open)
	revSig := ensureSignal(&a.wsForgetNotice.revSig, 0)
	ui.Watch(openSig.Get, func(open, _ bool) { a.wsForgetNotice.Open = open })

	title := a.tr.T("dialog.workspace.forget_notice_title")
	uikit.Dialog(openSig, uikit.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Key("ws-forget-notice-dialog").Style(s.Width(500))
		ui.DynamicOn(revSig.Get, func(_ uint64) {
			mono := func() string { return a.currentTheme().MonoFont.Family }
			ui.Row().Style(
				s.Align(s.Center),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
			).Children(func() {
				uikit.Icon(icons.TriangleAlert()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Warning))
				uikit.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(15))
			})

			uikit.Text(a.tr.T("dialog.workspace.forget_notice_msg")).Style(s.TextColor(s.Palette.TextMuted))

			root := strings.TrimSpace(a.wsForgetNotice.Root)
			if root != "" {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.BorderWidth(1),
					s.BorderColor(s.Palette.Border),
					s.Dynamic(func() s.Attr {
						t := c.Theme()
						return s.Of(
							s.Padding(t.Space(1.5), t.Space(2)),
							s.Gap(t.Space(1.5)),
							s.Background(a.currentTheme().ConsoleBg),
							s.Radius(t.Radius),
						)
					}),
				).Children(func() {
					uikit.Text(root).Style(s.Font(mono), s.FontSize(12), s.TextColor(s.Palette.Warning), s.Grow(1), s.MinWidth(0))
					uikit.Button("", uikit.ButtonGhost).
						Key("ws-forget-copy-path").
						Style(s.Width(24), s.Height(24), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.Radius(4)).
						Label(a.tr.T("refs.workspace_copy_path")).
						Tooltip(a.tr.T("refs.workspace_copy_path")).
						Children(func() {
							uikit.Icon(icons.Copy()).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
						}).
						OnClick(func() {
							c.WriteClipboard(root)
							a.pushToast(uikit.ToastSuccess, a.tr.T("toast.copied"))
						})
				})
			}

			ui.Row().Style(
				s.Width(s.Fill),
				s.Justify(s.End),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
			).Children(func() {
				uikit.Button(a.tr.T("refs.workspace_reveal"), uikit.ButtonOutline).
					Key("ws-forget-reveal").
					Disabled(root == "").
					OnClick(func() {
						if err := a.execLaunchPath(root, true, false); err != nil {
							a.pushToast(uikit.ToastError, err.Error())
						}
					})
				uikit.Button(a.tr.T("dialog.workspace.forget_notice_ok"), uikit.ButtonPrimary).
					Key("ws-forget-close").
					AutoFocus().
					OnClick(func() {
						a.wsForgetNotice.Open = false
						openSig.Set(false)
					})
			})
		})
	})
}

func (a *App) launchWorkspaceReveal(p *ProjectUIState, root string) {
	if err := a.execLaunchPath(root, true, false); err != nil {
		if p != nil {
			p.StatusErr = err.Error()
		}
		a.pushToast(uikit.ToastError, err.Error())
		return
	}
	_ = oslaunch.LaunchWorkspacePath
}
