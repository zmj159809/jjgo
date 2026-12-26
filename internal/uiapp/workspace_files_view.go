package uiapp

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/jj"
)

func (a *App) renderWorkspaceFilesView(c *ui.Context, p *ProjectUIState) {
	if p == nil {
		return
	}
	a.loadWorkspaceFileTree(p, false)
	t := c.Theme()
	ui.SplitPercent(c.Key("workspace-files-split"), &p.FileSplitRatio, func() {
		a.renderWorkspaceFileSidebar(c, p)
	}, func() {
		ui.Column(c).Key("workspace-files-editor-pane").Fill().Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(panelRadius).Clip().Children(func() {
			ui.Row(c).Key("workspace-file-tabs").FillWidth().Padding(t.Space(1), t.Space(1.5)).Gap(t.Space(1)).Wrap().AlignItems(ui.Center).Background(t.Background).Children(func() {
				for _, path := range append([]string(nil), p.FileTabs...) {
					doc := p.FileDocuments[path]
					if doc == nil {
						continue
					}
					active := path == p.FileActivePath
					bg := t.Surface
					border := a.theme.SubtleBorder
					if active {
						bg = t.Background
						border = t.Accent
					}
					ui.Row(c.Key("workspace-file-pill-"+path)).Padding(1, 4).Gap(2).AlignItems(ui.Center).
						Background(bg).Border(1, border).Radius(t.Radius).Children(func() {
						components.Button(c.Key("workspace-file-tab-"+path), workspaceFileDisplayName(path, doc.Editor.Buffer.Modified()), components.ButtonGhost).
							Padding(t.Space(0.4), t.Space(1.25)).OnClick(func() { a.requestWorkspaceFile(p, path) })
						components.Button(c.Key("workspace-file-close-"+path), "", components.ButtonGhost).
							Size(18, 18).Padding(0).Center().Radius(9).
							Children(func() { components.Icon(c, lucide.X()).Size(11, 11).TextColor(t.TextMuted) }).
							OnClick(func() { a.closeWorkspaceFileTab(p, path) })
					})
				}
				ui.Spacer(c)
				doc := p.FileDocuments[p.FileActivePath]
				if doc != nil && components.Button(c.Key("workspace-file-save"), a.tr.T("files.save"), components.ButtonSecondary).
					Disabled(p.FileEditorBusy || doc.Editor.ReadOnly || !doc.Editor.Buffer.Modified()).Clicked() {
					a.saveWorkspaceFile(p, p.FileActivePath, nil)
				}
			})
			ui.Box(c).FillWidth().Height(1).Background(a.theme.PanelDivider)
			if p.FileEditorErr != "" {
				components.Text(c, p.FileEditorErr).TextColor(t.Danger).Padding(t.Space(1), t.Space(2))
			}
			if doc := p.FileDocuments[p.FileActivePath]; doc != nil {
				doc.Editor.Theme = a.theme.Editor
				doc.Editor.Font = a.theme.MonoFont
				if doc.ReadOnlyNote != "" {
					components.Text(c, doc.ReadOnlyNote).TextColor(t.Warning).Padding(t.Space(1), t.Space(2))
				}
				ui.Box(c).FillWidth().Grow(1).MinHeight(0).Padding(t.Space(1)).Children(func() {
					editor.View(c.Key("editor-"+p.FileActivePath), &doc.Editor).Fill()
				})
			} else {
				ui.Column(c).FillWidth().Grow(1).MinHeight(0).Center().Children(func() {
					components.Text(c, a.tr.T("files.select")).TextColor(t.TextMuted)
				})
			}
		})
	}).SplitReset(25).Fill()

	if p.FilePromptOpen {
		a.renderWorkspaceFilePrompt(c, p)
	}
	if p.FileActions.open {
		a.renderWorkspaceCreate(c, p)
	}
}

func (a *App) renderWorkspaceFileSidebar(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	services := c.Services()
	useBackdrop := a.UsesWindowBackdrop(c)
	pane := ui.Column(c).Key("workspace-files-tree-pane").FillWidth().Grow(1).MinHeight(0).Border(1, a.theme.SubtleBorder).Radius(panelRadius).Clip()
	if !useBackdrop {
		pane.Background(t.Surface)
	}
	a.attachWorkspaceFileMenu(services, pane, p, ".", true)
	pane.Children(func() {
		hdr := ui.Row(c).FillWidth().Padding(t.Space(1.5), t.Space(2)).Gap(t.Space(1)).AlignItems(ui.Center).Wrap()
		if !useBackdrop {
			hdr.Background(t.Background)
		}
		hdr.Children(func() {
			components.Text(c, a.tr.T("files.heading")).Bold().FontSize(13).Grow(1)
			add := components.Button(c.Key("workspace-add"), a.tr.T("files.action.add"), components.ButtonGhost).Disabled(p.FileActions.busy || p.FileTreeLoading || p.Loading)
			components.MenuButton(c, add, func(m *components.Menu) { a.renderWorkspaceAddMenu(m, p) })
			if components.Button(c.Key("workspace-files-refresh"), a.tr.T("files.refresh"), components.ButtonGhost).Disabled(p.FileActions.busy).Clicked() {
				a.loadWorkspaceFileTree(p, true)
			}
		})
		a.renderWorkspaceFileActionStatus(c, p)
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
	p.BrowserTree.List.SelectionColor = t.Selection
	services := c.Services()
	out := ui.Outline(c.Key("workspace-file-outline"), &p.BrowserTree, p.BrowserTreeData.roots, func(item string) []string {
		if children, ok := p.BrowserTreeData.children[item]; ok && children == nil {
			return []string{}
		}
		return p.BrowserTreeData.childrenOf(item)
	}, func(item string) {
		isDir := p.BrowserTreeData.isDir(item)
		row := ui.Row(c.Key("workspace-entry-" + item)).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center)
		a.attachWorkspaceFileMenu(services, row, p, item, isDir)
		row.Children(func() {
			if isDir {
				components.Icon(c, lucide.FolderOpen()).Size(13, 13).TextColor(t.TextMuted)
			} else {
				components.Icon(c, lucide.FileText()).Size(13, 13).TextColor(t.TextMuted)
			}
			label := components.Text(c, p.BrowserTreeData.baseName(item)).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			var status string
			tone := t.TextMuted
			switch p.BrowserTreeData.statuses[item] {
			case jj.WorkspaceUntracked:
				status, tone = a.tr.T("files.untracked"), t.Danger.Mix(t.Text, 0.15)
			case jj.WorkspaceIgnored:
				status = a.tr.T("files.ignored")
			}
			if status != "" {
				label.TextColor(tone)
				components.Text(c, status).SingleLine().Shrink(0).FontSize(11).Padding(1, 5).Radius(4).
					TextColor(tone.Mix(t.Text, 0.3)).Background(t.Surface.Mix(tone, 0.14))
			}
		})
	}).FillWidth().Grow(1).MinHeight(0)
	a.loadWorkspaceFolder(p)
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
		if p.FileEditorErr != "" {
			components.Text(c, p.FileEditorErr).TextColor(t.Danger)
		}
		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(1)).Children(func() {
			if components.Button(c.Key("workspace-file-cancel"), a.tr.T("files.unsaved.cancel"), components.ButtonSecondary).Disabled(p.FileEditorBusy).AutoFocus().Clicked() {
				a.resolveWorkspaceFilePrompt(p, "cancel")
			}
			if components.Button(c.Key("workspace-file-discard"), a.tr.T("files.unsaved.discard"), components.ButtonOutline).Disabled(p.FileEditorBusy).Clicked() {
				a.resolveWorkspaceFilePrompt(p, "discard")
			}
			if components.Button(c.Key("workspace-file-save-continue"), a.tr.T("files.unsaved.save"), components.ButtonPrimary).Disabled(p.FileEditorBusy).Clicked() {
				a.resolveWorkspaceFilePrompt(p, "save")
			}
		})
	})
}
