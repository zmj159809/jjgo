package uiapp

import (
	"path"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/jj"
	"jjgo/internal/uikit"
)

func (a *App) renderWorkspaceAddMenu(m *uikit.Menu, p *ProjectUIState) {
	if m.Item(a.tr.T("files.action.new_file")).Chosen() {
		a.promptWorkspaceCreate(p, ".", false)
	}
	if m.Item(a.tr.T("files.action.new_folder")).Chosen() {
		a.promptWorkspaceCreate(p, ".", true)
	}
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
func (a *App) attachWorkspaceFileMenu(services ui.Services, target ui.Element, p *ProjectUIState, item string, isDir bool) {
	target.ContextMenu(func(m *ui.Menu) {
		s := &p.FileActions
		locked := s.busy || p.FileTreeLoading
		if isDir {
			m.Item(a.tr.T("files.action.new_file")).Disabled(locked || p.Loading).OnClick(func() {
				a.promptWorkspaceCreate(p, item, false)
			})
			m.Item(a.tr.T("files.action.new_folder")).Disabled(locked || p.Loading).OnClick(func() {
				a.promptWorkspaceCreate(p, item, true)
			})
		}
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if item != "." && m.Item(a.tr.T("files.action.copy")).Disabled(locked).Chosen() {
			s.copied, s.problem = item, ""
		}
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if isDir && m.Item(a.tr.T("files.action.paste")).Disabled(locked || p.Loading || s.copied == "").Chosen() {
			copied := s.copied
			a.runWorkspaceFileAction(p, true, func(root string) error { return copyWorkspaceEntry(root, copied, item) }, nil)
		}
		m.Separator()
		m.Item(a.tr.T("files.action.copy_path")).Disabled(locked).OnClick(func() {
			var absolute string
			a.runWorkspaceFileAction(p, false, func(root string) error {
				file, _, err := workspaceActionPath(root, item)
				absolute = file
				return err
			}, func() { services.WriteClipboard(absolute) })
		})
		m.Item(a.tr.T("files.action.reveal")).Disabled(locked).OnClick(func() {
			a.launchWorkspaceFile(p, item, false)
		})
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if !isDir && m.Item(a.tr.T("files.action.edit")).Disabled(locked).Chosen() {
			a.launchWorkspaceFile(p, item, true)
		}
		if item != "." {
			m.Separator()
			busy := locked || p.Loading || p.FileEditorBusy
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
		} else if !untrack && tracking.Tracked(item) {
			a.pushToast(uikit.ToastSuccess, a.tr.T("files.action.ignore_tracked"))
		}
	})
}

func (a *App) promptWorkspaceCreate(p *ProjectUIState, parent string, folder bool) {
	s := &p.FileActions
	if s.busy || p.Loading || p.FileTreeLoading {
		return
	}
	s.open, s.folder, s.parent, s.name, s.problem = true, folder, parent, "", ""
}

func (a *App) renderWorkspaceCreate(p *ProjectUIState) {
	c := ui.Current()
	s := &p.FileActions
	key := "files.action.new_file"
	if s.folder {
		key = "files.action.new_folder"
	}
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	uikit.Dialog(c.Key("workspace-create-dialog"), &s.open, uikit.DialogOptions{Label: a.tr.T(key)}, func(_ ui.Element) {
		t := c.Theme()
		uikit.Text(a.tr.Tf("files.action.create_in", s.parent)).TextColor(style.Palette.TextMuted)
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep s.name in a *ui.Signal and pass it
		ui.TextInput(&s.name).ReadOnly(s.busy).Key("workspace-create-name").Label(a.tr.T("files.action.name")).Style(style.Width(style.Fill)).AutoFocus()
		if s.problem != "" {
			uikit.Text(s.problem).TextColor(style.Palette.Danger)
		}
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(t.Space(1))).Children(func() {
			uikit.Button(c.Key("workspace-create-cancel"), a.tr.T("files.unsaved.cancel"), uikit.ButtonSecondary).Disabled(s.busy).OnClick(func() { s.open, s.problem = false, "" })
			uikit.Button(c.Key("workspace-create-confirm"), a.tr.T("files.action.create"), uikit.ButtonPrimary).Disabled(s.name == "" || s.busy || p.Loading).OnClick(func() {
				parent, name, folder := s.parent, s.name, s.folder
				a.runWorkspaceFileAction(p, true, func(root string) error { return createWorkspaceEntry(root, parent, name, folder) }, func() { s.open = false })
			})
		})
	})
}

func (a *App) renderWorkspaceFileActionStatus(p *ProjectUIState) {
	s := &p.FileActions
	if s.problem != "" && !s.open {
		uikit.Text(s.problem).TextColor(style.Palette.Danger)
	} else if s.copied != "" {
		uikit.Text(a.tr.Tf("files.action.copied", path.Base(s.copied))).TextColor(style.Palette.TextMuted)
	}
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
	if s.busy || p.Path == "" || (mutate && (p.Loading || p.FileTreeLoading)) {
		return
	}
	projectWrite := mutate && p.Project != nil
	if projectWrite && !p.beginWrite(a.tr.T("status.loading")) {
		return
	}
	s.busy, s.problem = true, ""
	root := p.Path
	a.goBG(func() {
		err := fn(root)
		a.postUI(func() {
			s.busy = false
			if projectWrite {
				p.endWrite()
			}
			if p.Path != root || (p.Project != nil && a.projects[p.ID] != p) {
				return
			}
			if err != nil {
				s.problem = err.Error()
				return
			}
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
