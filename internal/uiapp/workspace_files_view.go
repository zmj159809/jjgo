package uiapp

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

func (a *App) renderWorkspaceFilesView(c *ui.Context, p *ProjectUIState) {
	if p == nil {
		return
	}
	a.loadWorkspaceFileTree(p, false)
	t := c.Theme()
	a.renderRepositorySidebarLayout(c, p, true, func() {
		ui.Column(c).Key("workspace-files-editor-pane").Fill().Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Clip().Children(func() {
			ui.Row(c).Key("workspace-file-tabs").FillWidth().Padding(t.Space(1), t.Space(1.5)).Gap(t.Space(0.5)).Wrap().Background(t.Background).Children(func() {
				for _, path := range p.FileTabs {
					doc := p.FileDocuments[path]
					if doc == nil {
						continue
					}
					style := components.ButtonGhost
					if path == p.FileActivePath {
						style = components.ButtonToolbar
					}
					components.Button(c.Key("workspace-file-tab-"+path), workspaceFileDisplayName(path, doc.Editor.Buffer.Modified()), style).OnClick(func() { a.requestWorkspaceFile(p, path) })
					components.Button(c.Key("workspace-file-close-"+path), "×", components.ButtonGhost).Padding(t.Space(0.5), t.Space(0.75)).OnClick(func() { a.closeWorkspaceFileTab(p, path) })
				}
				ui.Spacer(c)
				doc := p.FileDocuments[p.FileActivePath]
				if doc != nil && components.Button(c.Key("workspace-file-save"), a.tr.T("files.save"), components.ButtonSecondary).
					Disabled(doc.Editor.ReadOnly || !doc.Editor.Buffer.Modified()).Clicked() {
					if err := a.saveWorkspaceFile(p, p.FileActivePath); err != nil {
						p.FileEditorErr = err.Error()
					} else {
						p.FileEditorErr = ""
					}
				}
			})
			ui.Box(c).FillWidth().Height(1).Background(t.Border)
			if p.FileEditorErr != "" {
				components.Text(c, p.FileEditorErr).TextColor(t.Danger).Padding(t.Space(1), t.Space(2))
			}
			if doc := p.FileDocuments[p.FileActivePath]; doc != nil {
				if doc.ReadOnlyNote != "" {
					components.Text(c, doc.ReadOnlyNote).TextColor(t.Warning).Padding(t.Space(1), t.Space(2))
				}
				ui.Box(c).Fill().Padding(t.Space(1)).Children(func() {
					editor.View(c.Key("editor-"+p.FileActivePath), &doc.Editor).Fill()
				})
			} else {
				ui.Column(c).Fill().Center().Children(func() {
					components.Text(c, a.tr.T("files.select")).TextColor(t.TextMuted)
				})
			}
		})
	})

	if p.FilePromptOpen {
		a.renderWorkspaceFilePrompt(c, p)
	}
}

func (a *App) renderWorkspaceFileSidebar(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	ui.Column(c).Key("workspace-files-tree-pane").Fill().Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Clip().Children(func() {
		ui.Row(c).FillWidth().Padding(t.Space(1.5), t.Space(2)).Gap(t.Space(1)).AlignItems(ui.Center).Background(t.Background).Children(func() {
			components.Text(c, a.tr.T("files.heading")).Bold().FontSize(13).Grow(1)
			if components.Button(c.Key("workspace-files-refresh"), a.tr.T("files.refresh"), components.ButtonGhost).Clicked() {
				a.loadWorkspaceFileTree(p, true)
			}
		})
		if p.FileTreeErr != "" {
			components.Text(c, p.FileTreeErr).TextColor(t.Danger)
		}
		if p.FileTreeLoading {
			components.Text(c, a.tr.T("files.loading")).TextColor(t.TextMuted)
			return
		}
		if len(p.BrowserTreeData.roots) == 0 {
			components.Text(c, a.tr.T("files.empty")).TextColor(t.TextMuted)
			return
		}
		a.renderWorkspaceFileTree(c, p)
	})
}

func (a *App) renderWorkspaceFileTree(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	p.BrowserTree.List.RowHeight = 24
	p.BrowserTree.List.Selected = &p.BrowserSelectedRow
	out := ui.Outline(c, &p.BrowserTree, p.BrowserTreeData.roots, p.BrowserTreeData.childrenOf, func(item string) {
		if p.BrowserTreeData.isDir(item) {
			ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
				components.Icon(c, lucide.FolderOpen()).Size(13, 13).TextColor(t.TextMuted)
				components.Text(c, p.BrowserTreeData.baseName(item)).SingleLine().Ellipsis("…")
			})
			return
		}
		ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.FileText()).Size(13, 13).TextColor(t.TextMuted)
			components.Text(c, p.BrowserTreeData.baseName(item)).SingleLine().Ellipsis("…")
		})
	}).Fill()
	if out.Changed() && p.BrowserSelectedRow >= 0 && p.BrowserSelectedRow < p.BrowserTree.Rows() {
		item := p.BrowserTree.Item(p.BrowserSelectedRow)
		if !p.BrowserTreeData.isDir(item) {
			a.requestWorkspaceFile(p, item)
		}
	}
}

func (a *App) renderWorkspaceFilePrompt(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	components.Dialog(c.Key("workspace-file-unsaved-dialog"), &p.FilePromptOpen, components.DialogOptions{
		Label: a.tr.T("files.unsaved.title"),
	}, func(_ ui.Element) {
		components.Text(c, a.tr.Tf("files.unsaved.message", p.FilePromptTarget)).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(1)).Children(func() {
			if components.Button(c.Key("workspace-file-cancel"), a.tr.T("files.unsaved.cancel"), components.ButtonSecondary).AutoFocus().Clicked() {
				a.resolveWorkspaceFilePrompt(p, "cancel")
			}
			if components.Button(c.Key("workspace-file-discard"), a.tr.T("files.unsaved.discard"), components.ButtonOutline).Clicked() {
				a.resolveWorkspaceFilePrompt(p, "discard")
			}
			if components.Button(c.Key("workspace-file-save-continue"), a.tr.T("files.unsaved.save"), components.ButtonPrimary).Clicked() {
				a.resolveWorkspaceFilePrompt(p, "save")
			}
		})
	})
}
