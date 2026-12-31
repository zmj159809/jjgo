package uiapp

import (
	"path"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/jj"
	"jjgo/internal/uikit"
)

func (s *workspaceFileActions) ensureSignals() {
	ensureSignal(&s.openSig, s.open)
	ensureSignal(&s.nameSig, s.name)
	ensureSignal(&s.revSig, 0)
}

func (a *App) renderWorkspaceAddMenu(m *uikit.Menu, p *ProjectUIState) {
	m.Item(a.tr.T("files.action.new_file")).OnClick(func() {
		a.promptWorkspaceCreate(p, ".", false)
	})
	m.Item(a.tr.T("files.action.new_folder")).OnClick(func() {
		a.promptWorkspaceCreate(p, ".", true)
	})
}

func (a *App) attachWorkspaceFileMenu(target ui.Element, p *ProjectUIState, item string, isDir bool) {
	c := ui.Current()
	target.ContextMenu(func(m *ui.Menu) {
		s := &p.FileActions
		locked := s.busy || p.FileTreeLoading
		if isDir {
			m.Item(a.tr.T("files.action.new_file")).Disabled(locked || p.isLoadingValue()).OnClick(func() {
				a.promptWorkspaceCreate(p, item, false)
			})
			m.Item(a.tr.T("files.action.new_folder")).Disabled(locked || p.isLoadingValue()).OnClick(func() {
				a.promptWorkspaceCreate(p, item, true)
			})
		}
		if item != "." {
			m.Item(a.tr.T("files.action.copy")).Disabled(locked).OnClick(func() {
				s.copied, s.problem = item, ""
				bumpSignal(&s.revSig)
			})
		}
		if isDir {
			m.Item(a.tr.T("files.action.paste")).Disabled(locked || p.isLoadingValue() || s.copied == "").OnClick(func() {
				copied := s.copied
				a.runWorkspaceFileAction(p, true, func(root string) error { return copyWorkspaceEntry(root, copied, item) }, nil)
			})
		}
		m.Separator()
		m.Item(a.tr.T("files.action.copy_path")).Disabled(locked).OnClick(func() {
			var absolute string
			a.runWorkspaceFileAction(p, false, func(root string) error {
				file, _, err := workspaceActionPath(root, item)
				absolute = file
				return err
			}, func() { c.WriteClipboard(absolute) })
		})
		m.Item(a.tr.T("files.action.reveal")).Disabled(locked).OnClick(func() {
			a.launchWorkspaceFile(p, item, false)
		})
		if !isDir {
			m.Item(a.tr.T("files.action.edit")).Disabled(locked).OnClick(func() {
				a.launchWorkspaceFile(p, item, true)
			})
		}
		if item != "." {
			m.Separator()
			busy := locked || p.isLoadingValue() || p.FileEditorBusy
			m.Item(a.tr.T("files.action.ignore")).Disabled(busy || p.BrowserTreeData.statuses[item] == jj.WorkspaceIgnored).OnClick(func() {
				a.changeWorkspaceTracking(p, item, false)
			})
			m.Item(a.tr.T("files.action.untrack")).Disabled(busy || !p.BrowserTreeData.tracking.Tracked(item)).OnClick(func() {
				a.changeWorkspaceTracking(p, item, true)
			})
		}
		if !isDir && p.WorkingCopy != nil {
			m.Separator()
			a.fileHistoryMenu(m, p, p.WorkingCopy.CommitID, item)
		}
	})
}

func (a *App) changeWorkspaceTracking(project *ProjectUIState, item string, untrack bool) {
	const ignoreFile = ".gitignore"
	if doc := project.FileDocuments[ignoreFile]; doc != nil && doc.Editor.Buffer.Modified() {
		project.FileActions.problem = a.tr.T("files.action.ignore_dirty")
		bumpSignal(&project.FileActions.revSig)
		return
	}
	ctx, tracking := project.bgContext(), project.BrowserTreeData.tracking
	var updated string
	var untrackErr error
	a.runWorkspaceFileAction(project, true, func(root string) error {
		_, directory, err := workspaceActionPath(root, item)
		if err != nil {
			return err
		}
		addRule, err := tracking.NeedsIgnoreRule(ctx, item, untrack)
		if err != nil {
			return err
		}
		if addRule {
			updated, err = addWorkspaceIgnoreRule(root, item, directory)
			if err != nil {
				return err
			}
		}
		if untrack {
			untrackErr = tracking.Untrack(ctx, item)
		}
		return nil
	}, func() {
		if doc := project.FileDocuments[ignoreFile]; updated != "" && doc != nil && !doc.Editor.Buffer.Modified() {
			doc.Editor.Buffer.Reset(updated)
			doc.Original = updated
		}
		if untrackErr != nil {
			project.FileActions.problem = untrackErr.Error()
			bumpSignal(&project.FileActions.revSig)
		} else if !untrack && tracking.Tracked(item) {
			a.pushToast(uikit.ToastSuccess, a.tr.T("files.action.ignore_tracked"))
		}
	})
}

func (a *App) promptWorkspaceCreate(p *ProjectUIState, parent string, folder bool) {
	s := &p.FileActions
	s.ensureSignals()
	if s.busy || p.Loading || p.FileTreeLoading {
		return
	}
	s.open, s.folder, s.parent, s.name, s.problem = true, folder, parent, "", ""
	s.nameSig.Set("")
	s.revSig.Set(s.revSig.Peek() + 1)
	s.openSig.Set(true)
}

func (a *App) renderWorkspaceCreate(p *ProjectUIState) {
	c := ui.Current()
	s := &p.FileActions
	s.ensureSignals()
	ui.Watch(s.openSig.Get, func(open, _ bool) { s.open = open })
	ui.Watch(s.nameSig.Get, func(v, _ string) { s.name = v })

	label := func() string {
		_ = s.revSig.Get()
		if s.folder {
			return a.tr.T("files.action.new_folder")
		}
		return a.tr.T("files.action.new_file")
	}
	uikit.Dialog(s.openSig, uikit.DialogOptions{Label: a.tr.T("files.action.new_file")}, func(panel ui.Element) {
		panel.Key("workspace-create-dialog").Label(label)
		uikit.Text(func() string {
			_ = s.revSig.Get()
			return a.tr.Tf("files.action.create_in", s.parent)
		}).Style(style.TextColor(style.Palette.TextMuted))
		busy := func() bool { _ = s.revSig.Get(); return s.busy }
		ui.TextInput(s.nameSig).ReadOnly(busy).Key("workspace-create-name").
			Label(a.tr.T("files.action.name")).Style(style.Width(style.Fill)).AutoFocus()
		ui.Show(func() bool { _ = s.revSig.Get(); return s.problem != "" }, func() {
			uikit.Text(func() string { _ = s.revSig.Get(); return s.problem }).Style(style.TextColor(style.Palette.Danger))
		})
		ui.Row().Style(
			style.Width(style.Fill),
			style.Justify(style.End),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(1)) }),
		).Children(func() {
			uikit.Button(a.tr.T("files.unsaved.cancel"), uikit.ButtonSecondary).
				Key("workspace-create-cancel").
				Disabled(busy).
				OnClick(func() {
					s.open, s.problem = false, ""
					s.openSig.Set(false)
					bumpSignal(&s.revSig)
				})
			uikit.Button(a.tr.T("files.action.create"), uikit.ButtonPrimary).
				Key("workspace-create-confirm").
				Disabled(func() bool { return s.nameSig.Get() == "" || busy() || p.isLoadingValue() }).
				OnClick(func() {
					parent, name, folder := s.parent, s.nameSig.Peek(), s.folder
					a.runWorkspaceFileAction(p, true, func(root string) error { return createWorkspaceEntry(root, parent, name, folder) }, func() {
						s.open = false
						s.openSig.Set(false)
					})
				})
		})
	})
}

func (a *App) renderWorkspaceFileActionStatus(p *ProjectUIState) {
	s := &p.FileActions
	s.ensureSignals()
	ui.DynamicOn(s.revSig.Get, func(_ uint64) {
		if s.problem != "" && !s.open {
			uikit.Text(s.problem).Style(style.TextColor(style.Palette.Danger))
		} else if s.copied != "" {
			uikit.Text(a.tr.Tf("files.action.copied", path.Base(s.copied))).Style(style.TextColor(style.Palette.TextMuted))
		}
	})
}

func (a *App) launchWorkspaceFile(p *ProjectUIState, item string, edit bool) {
	a.runWorkspaceFileAction(p, false, func(root string) error {
		absolute, directory, err := workspaceActionPath(root, item)
		if err != nil {
			return err
		}
		return a.execLaunchPath(absolute, directory, edit)
	}, nil)
}

func (a *App) runWorkspaceFileAction(p *ProjectUIState, mutate bool, fn func(root string) error, done func()) {
	s := &p.FileActions
	s.ensureSignals()
	if s.busy || p.Path == "" || (mutate && (p.Loading || p.FileTreeLoading)) {
		return
	}
	projectWrite := mutate && p.Project != nil
	if projectWrite && !p.beginWrite(a.tr.T("status.loading")) {
		return
	}
	s.busy, s.problem = true, ""
	bumpSignal(&s.revSig)
	root := p.Path
	a.goBG(func() {
		err := fn(root)
		a.postUI(func() {
			s.busy = false
			if projectWrite {
				p.endWrite()
			}
			if p.Path != root || (p.ID != "" && p.Project != nil && a.projects[p.ID] != p) {
				return
			}
			if err != nil {
				s.problem = err.Error()
				bumpSignal(&s.revSig)
				return
			}
			bumpSignal(&s.revSig)
			if done != nil {
				done()
			}
			if mutate {
				a.loadWorkspaceFileTree(p, true)
				a.RefreshProject(p, true)
			}
		})
	})
}
