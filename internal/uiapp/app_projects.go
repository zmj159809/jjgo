package uiapp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/config"
	"jjgo/internal/jj"
	"jjgo/internal/review"
	"jjgo/internal/uikit"
	"jjgo/internal/workspace"
)

func (a *App) activeProject() *ProjectUIState {
	if a.activeProjectID == "" {
		return nil
	}
	return a.projects[a.activeProjectID]
}

func (a *App) activeProjectReactive() *ProjectUIState {
	id := a.activeProjectID
	if a.activeProjectIDSig != nil {
		id = a.activeProjectIDSig.Get()
	}
	if id == "" {
		return nil
	}
	return a.projects[id]
}

// ReopenLastProject 恢复上次打开的项目（为保持兼容性保留）。
func (a *App) ReopenLastProject() {
	a.ReopenLastProjects()
}

// ReopenLastProjects 从配置恢复已打开的项目标签并激活上次选中的标签。
func (a *App) ReopenLastProjects() {
	ids := slices.Clone(a.cfg.OpenProjectIDs)
	if len(ids) == 0 && a.cfg.ActiveProjectID != "" {
		ids = []string{a.cfg.ActiveProjectID}
	}
	targetActive := a.cfg.ActiveProjectID
	var validIDs []string
	var validPaths []string
	for _, id := range ids {
		entry, ok := a.cfg.FindProject(id)
		if !ok || entry.Path == "" {
			continue
		}
		if info, err := os.Stat(entry.Path); err != nil || !info.IsDir() {
			continue
		}
		validIDs = append(validIDs, entry.ID)
		validPaths = append(validPaths, entry.Path)
	}
	if len(validPaths) == 0 {
		return
	}
	a.restoreOrder = validIDs
	a.restoreActive = targetActive
	for _, path := range validPaths {
		a.openDirectoryInternal(path, true)
	}
}

// OpenDirectory 检查 dir 并将其作为 JJ 仓库打开（在新建或已有标签页中），或提示执行 Git colocate 初始化。
func (a *App) OpenDirectory(dir string) {
	a.openDirectoryInternal(dir, false)
}

func (a *App) promptOpenDirectory() {
	a.goBG(func() {
		dir, err := a.openDirDialog()
		a.postUI(func() {
			if err != nil {
				a.setError(a.tr.Tf("err.open_dir", err))
				return
			}
			if strings.TrimSpace(dir) != "" {
				a.OpenDirectory(dir)
			}
		})
	})
}

func (a *App) openDirectoryInternal(dir string, restoring bool) {
	clean := filepath.Clean(dir)
	a.pendingOpens++
	a.globalLoading = true
	a.globalBusyMsg = a.tr.T("status.loading")
	if !restoring {
		a.globalErr = ""
		a.globalToast = ""
	}
	a.bumpStatus()

	a.goBG(func() {
		kind, root, err := jj.DetectRepo(context.Background(), a.runner, clean)
		a.postUI(func() {
			if a.pendingOpens > 0 {
				a.pendingOpens--
			}
			if a.pendingOpens == 0 {
				a.globalLoading = false
				a.globalBusyMsg = ""
				a.bumpStatus()
			}
			if err != nil {
				if !restoring {
					a.setError(a.tr.Tf("err.open_dir", err))
				}
			} else {
				switch kind {
				case jj.RepoKindJJ:
					a.activateRepoInternal(root, restoring)
				case jj.RepoKindGit:
					if !restoring && !a.colocateDlg.Open {
						a.setColocateDialog(ColocateDialogState{
							Open: true,
							Dir:  root,
						})
					}
				default:
					if !restoring {
						a.setError(a.tr.T("err.not_a_repo"))
					}
				}
			}
			if restoring && a.pendingOpens == 0 {
				if a.restoreActive != "" && a.projects[a.restoreActive] != nil {
					a.setActiveProjectID(a.restoreActive)
					a.wsMgr.SetActive(a.restoreActive)
				}
				a.restoreOrder = nil
				a.restoreActive = ""
			}
		})
	})
}

func (a *App) insertRestoredProjectOrder(id string) {
	if slices.Contains(a.projectOrder, id) {
		return
	}
	wantPos := slices.Index(a.restoreOrder, id)
	if wantPos < 0 {
		a.setProjectOrder(append(slices.Clone(a.projectOrder), id))
		return
	}
	insertAt := len(a.projectOrder)
	for i, existingID := range a.projectOrder {
		existingPos := slices.Index(a.restoreOrder, existingID)
		if existingPos < 0 || existingPos > wantPos {
			insertAt = i
			break
		}
	}
	a.setProjectOrder(slices.Insert(slices.Clone(a.projectOrder), insertAt, id))
}

func (a *App) activateRepo(root string) {
	a.activateRepoInternal(root, false)
}

func (a *App) activateRepoInternal(root string, restoring bool) {
	var entry config.ProjectEntry
	if restoring {
		savedOpen := slices.Clone(a.cfg.OpenProjectIDs)
		savedActive := a.cfg.ActiveProjectID
		entry = a.cfg.UpsertProject(root, time.Now())
		a.cfg.OpenProjectIDs = savedOpen
		if savedActive != "" {
			a.cfg.ActiveProjectID = savedActive
		}
	} else {
		now := time.Now()
		entry = a.cfg.UpsertProject(root, now)
		a.commitProjectHistory(func(latest *config.Config) (bool, error) {
			latest.UpsertProject(root, now)
			return true, nil
		})
	}

	proj, added := a.wsMgr.Open(entry, a.runner, func(observed *workspace.Project, newOpID string) {
		a.postUI(func() {
			if p := a.projects[observed.ID]; p != nil && p.Project == observed {
				a.refreshProjectAtOp(p, newOpID)
			}
		})
	})

	if existing, ok := a.projects[entry.ID]; ok && !added {
		if !restoring {
			a.setActiveProjectID(existing.ID)
			a.wsMgr.SetActive(existing.ID)
		}
		existing.OpenErrorDialogOnFailure = true
		a.RefreshProject(existing, true)
		return
	}

	diffLayout := editor.DiffSplit
	if entry.DiffLayout == "unified" || (entry.DiffLayout == "" && a.cfg.DefaultDiffLayout == "unified") {
		diffLayout = editor.DiffUnified
	}
	activeView := ViewLog
	switch entry.ActiveView {
	case "working":
		activeView = ViewWorkingCopy
	case "compare":
		activeView = ViewCompare
	case "ops":
		activeView = ViewOperations
	case "files":
		activeView = ViewFiles
	}

	p := newProjectUIState(proj, review.EmptyStore(root), diffLayout, activeView, entry.RevsetPreset)
	p.applySavedSplitRatios(entry.SplitRatios)
	p.OpenErrorDialogOnFailure = true
	if restoring {
		a.insertRestoredProjectOrder(p.ID)
	} else if !slices.Contains(a.projectOrder, p.ID) {
		a.setProjectOrder(append(slices.Clone(a.projectOrder), p.ID))
	}
	a.projects[p.ID] = p
	a.initGitRefBackend(p)
	a.checkDoctor(p)
	if restoring {
		if a.restoreActive == p.ID || a.activeProjectID == "" {
			a.setActiveProjectID(p.ID)
			a.wsMgr.SetActive(p.ID)
		}
	} else {
		a.setActiveProjectID(p.ID)
	}
	a.RefreshProject(p, true)
}

func (a *App) switchProject(id string) {
	if _, ok := a.projects[id]; !ok {
		return
	}
	a.setActiveProjectID(id)
	a.wsMgr.SetActive(id)
	a.cfg.ActiveProjectID = id
	a.commitProjectHistory(func(latest *config.Config) (bool, error) {
		if latest.ActiveProjectID == id {
			return false, nil
		}
		latest.ActiveProjectID = id
		return true, nil
	})
}

func (a *App) closeProject(id string) bool {
	p := a.projects[id]
	if p == nil {
		return true
	}
	if p.ConflictUI.busy || p.ConflictUI.doc.dirty() {
		a.switchProject(id)
		p.setActiveViewValue(ViewConflict)
		if !p.ConflictUI.busy {
			p.ConflictUI.err = a.tr.T("conflict.draft")
		}
		return false
	}
	for _, path := range p.FileTabs {
		if doc := p.FileDocuments[path]; doc != nil && doc.Editor.Buffer != nil && doc.Editor.Buffer.Modified() {
			a.switchProject(id)
			a.setActiveView(p, ViewFiles)
			p.FileActivePath = path
			a.closeWorkspaceFileTab(p, path)
			return false
		}
	}
	p.cancelJobs()
	p.resetDiffAnnotations()
	a.closeProjectDialogs(id)
	nextID := a.wsMgr.Close(id)
	delete(a.projects, id)
	if idx := slices.Index(a.projectOrder, id); idx >= 0 {
		order := slices.Clone(a.projectOrder)
		a.setProjectOrder(append(order[:idx], order[idx+1:]...))
	}
	a.setActiveProjectID(nextID)
	if a.activeProject() == nil {
		a.closeDiffPopout()
	}
	a.cfg.RemoveOpenProject(id)
	a.commitProjectHistory(func(latest *config.Config) (bool, error) {
		latest.RemoveOpenProject(id)
		return true, nil
	})
	return true
}

func (a *App) removeRecentProject(id string) bool {
	if id == "" || a.projects[id] != nil {
		return false
	}
	entry, ok := a.cfg.FindProject(id)
	if !ok {
		return false
	}
	name := strings.TrimSpace(entry.Name)
	if name == "" {
		name = filepath.Base(entry.Path)
	}

	next := a.cfg.Clone()
	if !next.RemoveProject(id) {
		return false
	}
	if a.cfgPath != "" {
		res := a.commitProjectHistory(func(latest *config.Config) (bool, error) {
			return latest.RemoveProject(id), nil
		})
		if res.Status != config.PublishPublished {
			a.pushToast(uikit.ToastError, a.tr.Tf("toast.recent_remove_failed", res.Err))
			return false
		}
		next.Revision = res.Revision
	}
	a.cfg = next
	a.pushToast(uikit.ToastSuccess, a.tr.Tf("toast.recent_removed", name))
	return true
}

func (a *App) initRepoInDirectory() {
	a.goBG(func() {
		dir, err := a.openDirDialog()
		a.postUI(func() {
			if err != nil {
				a.setError(a.tr.Tf("err.open_dir", err))
				return
			}
			clean := filepath.Clean(strings.TrimSpace(dir))
			if clean == "" || clean == "." {
				return
			}
			a.globalLoading = true
			a.globalBusyMsg = a.tr.T("status.loading")
			a.globalErr = ""
			a.bumpStatus()
			a.goBG(func() {
				err := jj.InitGitRepo(context.Background(), a.runner, clean)
				a.postUI(func() {
					a.globalLoading = false
					a.globalBusyMsg = ""
					if err != nil {
						a.setError(err.Error())
						return
					}
					msg := a.tr.T("toast.repo_initialized")
					a.globalToast = msg
					a.bumpStatus()
					a.pushToast(uikit.ToastSuccess, msg)
					a.activateRepo(clean)
				})
			})
		})
	})
}

func (a *App) recordProjectOpenError(p *ProjectUIState, err error) {
	p.StatusErr = err.Error()
	if !p.OpenErrorDialogOnFailure {
		return
	}
	kind := openRepoIssueError
	if errors.Is(err, jj.ErrStaleWorkingCopy) {
		kind = openRepoIssueStaleWorkspace
	}
	p.setOpenIssue(openRepoIssue{Kind: kind, Message: err.Error(), Open: true})
}

func (a *App) renderWorkspaceOpenIssueDialog() {
	c := ui.Current()
	ui.DynamicOn(a.activeProjectIDSig.Get, func(id string) {
		p := a.projects[id]
		if p == nil || p.OpenIssueOpenSig == nil {
			return
		}
		uikit.Dialog(p.OpenIssueOpenSig, uikit.DialogOptions{
			Label: a.tr.T("workspace.open_issue.title"),
		}, func(panel ui.Element) {
			panel.Key("workspace-open-issue-dialog")
			issue := func() openRepoIssue { return p.OpenIssueSig.Get() }
			mono := func() string { return a.currentTheme().MonoFont.Family }
			uikit.Text(a.tr.T("workspace.open_issue.message")).Style(s.TextColor(s.Palette.TextMuted))
			uikit.Text(func() string { return issue().Message }).Style(s.Font(mono), s.TextColor(s.Palette.Danger))
			ui.Show(func() bool { return issue().Kind == openRepoIssueStaleWorkspace }, func() {
				uikit.Text(a.tr.T("workspace.open_issue.stale_hint")).Style(s.TextColor(s.Palette.TextMuted))
				uikit.Text("jj workspace update-stale").Style(s.Font(mono), s.TextColor(s.Palette.Warning))
			})
			ui.Row().Style(
				s.Width(s.Fill),
				s.Justify(s.End),
				s.Gap(func() float32 { return c.Theme().Space(1.5) }),
			).Children(func() {
				uikit.Button(a.tr.T("workspace.open_issue.close"), uikit.ButtonSecondary).
					OnClick(func() {
						cur := p.OpenIssue
						cur.Open = false
						p.setOpenIssue(cur)
					})
				ui.Show(func() bool { return issue().Kind == openRepoIssueStaleWorkspace }, func() {
					uikit.Button(a.tr.T("workspace.open_issue.repair"), uikit.ButtonPrimary).
						Disabled(p.LoadingSig).OnClick(func() { a.updateStaleWorkspace(p) })
				})
			})
		})
	})
}

func (a *App) updateStaleWorkspace(p *ProjectUIState) {
	if p == nil || p.Project == nil || p.Loading || p.OpenIssue.Kind != openRepoIssueStaleWorkspace {
		return
	}
	if !p.beginWrite(a.tr.T("workspace.open_issue.repairing")) {
		return
	}
	client := p.Project.Client
	ctx := p.bgContext()
	a.goBG(func() {
		err := client.UpdateStaleWorkspace(ctx)
		a.postUI(func() {
			p.endWrite()
			if a.isProjectClosed(p) {
				return
			}
			if err != nil {
				p.StatusErr = err.Error()
				cur := p.OpenIssue
				cur.Message = err.Error()
				cur.Open = true
				p.setOpenIssue(cur)
				return
			}
			p.setOpenIssue(openRepoIssue{})
			a.RefreshProject(p, true)
		})
	})
}
