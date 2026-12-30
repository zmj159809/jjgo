package uiapp

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/uikit"
)

func (a *App) renderWorkspaceFilesView(p *ProjectUIState) {
	c := ui.Current()
	if p == nil {
		return
	}
	a.loadWorkspaceFileTree(p, false)
	t := c.Theme()
	// TODO(mygo 1.0): ui.SplitPercent takes a signal in 1.0, not a pointer: keep p.FileSplitRatio in a *ui.Signal and pass it
	// TODO(mygo 1.0): SplitReset is a split's .Reset in 1.0, called before Style
	ui.SplitPercent(&p.FileSplitRatio, func() {
		a.renderWorkspaceFileSidebar(p)
	}, func() {
		// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("workspace-files-editor-pane").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(a.theme.SubtleBorder), s.Radius(panelRadius), s.Overflow(s.Clip)).Children(func() {
			// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("workspace-file-tabs").Style(s.Width(s.Fill), s.Padding(t.Space(1), t.Space(1.5)), s.Gap(t.Space(1)), s.Wrap(true), s.Align(s.Center), s.Background(s.Palette.Background)).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for _, path := range append([]string(nil), p.FileTabs...) {
					doc := p.FileDocuments[path]
					if doc == nil {
						continue
					}
					active := path == p.FileActivePath
					bg := s.Palette.Surface
					border := a.theme.SubtleBorder
					if active {
						bg = s.Palette.Background
						border = s.Palette.Accent
					}
					// TODO(mygo 1.0): .Border(border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Key("workspace-file-pill-"+path).Style(s.Padding(1, 4), s.Gap(2), s.Align(s.Center), s.Background(bg), s.BorderWidth(1), s.BorderColor(border), s.Radius(t.Radius)).Children(func() {
						// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
						uikit.Button(c.Key("workspace-file-tab-"+path), workspaceFileDisplayName(path, doc.Editor.Buffer.Modified()), uikit.ButtonGhost).
							Padding(t.Space(0.4), t.Space(1.25)).OnClick(func() { a.requestWorkspaceFile(p, path) })
						uikit.Button(c.Key("workspace-file-close-"+path), "", uikit.ButtonGhost).
							Size(18, 18).Padding(0).Center().Radius(9).
							Children(func() { uikit.Icon(icons.X()).Size(11, 11).TextColor(s.Palette.TextMuted) }).
							OnClick(func() { a.closeWorkspaceFileTab(p, path) })
					})
				}
				ui.Spacer()
				doc := p.FileDocuments[p.FileActivePath]
				if doc != nil && uikit.Button(c.Key("workspace-file-save"), a.tr.T("files.save"), uikit.ButtonSecondary).
					Disabled(p.FileEditorBusy || doc.Editor.ReadOnly || !doc.Editor.Buffer.Modified()).Clicked() {
					a.saveWorkspaceFile(p, p.FileActivePath, nil)
				}
			})
			// TODO(mygo 1.0): .Background(a.theme.PanelDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.theme.PanelDivider))
			if p.FileEditorErr != "" {
				uikit.Text(p.FileEditorErr).TextColor(s.Palette.Danger).Padding(t.Space(1), t.Space(2))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if doc := p.FileDocuments[p.FileActivePath]; doc != nil {
				doc.Editor.Theme = a.theme.Editor
				doc.Editor.Font = a.theme.MonoFont
				if doc.ReadOnlyNote != "" {
					uikit.Text(doc.ReadOnlyNote).TextColor(s.Palette.Warning).Padding(t.Space(1), t.Space(2))
				}
				// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(t.Space(1))).Children(func() {
					editor.View(c.Key("editor-"+p.FileActivePath), &doc.Editor).Fill()
				})
			} else {
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					uikit.Text(a.tr.T("files.select")).TextColor(s.Palette.TextMuted)
				})
			}
		})
	}).Key("workspace-files-split").
		SplitReset(25).Style(s.Width(s.Fill), s.Height(s.Fill))

	if p.FilePromptOpen {
		a.renderWorkspaceFilePrompt(p)
	}
	if p.FileActions.open {
		a.renderWorkspaceCreate(p)
	}
}

func (a *App) renderWorkspaceFileSidebar(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	services := c.Services()
	// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	pane := ui.Column().Key("workspace-files-tree-pane").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.BorderWidth(1), s.BorderColor(a.theme.SubtleBorder), s.Radius(panelRadius), s.Overflow(s.Clip))
	a.applyGlassPanel(pane, s.Palette.Surface)
	a.attachWorkspaceFileMenu(services, pane, p, ".", true)
	pane.Children(func() {
		// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		hdr := ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(1.5), t.Space(2)), s.Gap(t.Space(1)), s.Align(s.Center), s.Wrap(true))
		if !a.glassChrome() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			hdr.Background(s.Palette.Background)
		}
		hdr.Children(func() {
			uikit.Text(a.tr.T("files.heading")).Bold().FontSize(13).Grow(1)
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			add := uikit.Button(c.Key("workspace-add"), a.tr.T("files.action.add"), uikit.ButtonGhost).Disabled(p.FileActions.busy || p.FileTreeLoading || p.Loading)
			uikit.MenuButton(add, func(m *uikit.Menu) { a.renderWorkspaceAddMenu(m, p) })
			if uikit.Button(c.Key("workspace-files-refresh"), a.tr.T("files.refresh"), uikit.ButtonGhost).Disabled(p.FileActions.busy).Clicked() {
				a.loadWorkspaceFileTree(p, true)
			}
		})
		a.renderWorkspaceFileActionStatus(p)
		if p.FileTreeErr != "" {
			uikit.Text(p.FileTreeErr).TextColor(s.Palette.Danger)
		}
		if p.FileTreeLoading {
			uikit.Text(a.tr.T("files.loading")).TextColor(s.Palette.TextMuted)
			return
		}
		if len(p.BrowserTreeData.roots) == 0 {
			uikit.Text(a.tr.T("files.empty")).TextColor(s.Palette.TextMuted)
			return
		}
		a.renderWorkspaceFileTree(p)
	})
}

func (a *App) renderWorkspaceFileTree(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	p.BrowserTree.List.RowHeight = 24
	p.BrowserTree.List.Selected = &p.BrowserSelectedRow
	p.BrowserTree.List.SelectionColor = s.Palette.Selection
	// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	services := c.Services()
	// TODO(mygo 1.0): ui.Outline is ui.Tree in 1.0: ui.Tree(roots, key, children, func(it T, r ui.TreeRow) { … }); what is open is .Expanded(set), a *ui.Set of keys
	out := ui.Outline(&p.BrowserTree, p.BrowserTreeData.roots, func(item string) []string {
		if children, ok := p.BrowserTreeData.children[item]; ok && children == nil {
			return []string{}
		}
		return p.BrowserTreeData.childrenOf(item)
	}, func(item string) {
		isDir := p.BrowserTreeData.isDir(item)
		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		row := ui.Row().Key("workspace-entry-"+item).Style(s.Width(s.Fill), s.Gap(t.Space(1.5)), s.Align(s.Center))
		a.attachWorkspaceFileMenu(services, row, p, item, isDir)
		row.Children(func() {
			if isDir {
				uikit.Icon(icons.FolderOpen()).Size(13, 13).TextColor(s.Palette.TextMuted)
			} else {
				uikit.Icon(icons.FileText()).Size(13, 13).TextColor(s.Palette.TextMuted)
			}
			label := uikit.Text(p.BrowserTreeData.baseName(item)).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			var status string
			tone := s.Palette.TextMuted
			switch p.BrowserTreeData.statuses[item] {
			case jj.WorkspaceUntracked:
				status, tone = a.tr.T("files.untracked"), t.Danger.Mix(t.Text, 0.15)
			case jj.WorkspaceIgnored:
				status = a.tr.T("files.ignored")
			}
			if status != "" {
				label.TextColor(tone)
				uikit.Text(status).SingleLine().Shrink(0).FontSize(11).Padding(1, 5).Radius(4).
					TextColor(tone.Mix(t.Text, 0.3)).Background(t.Surface.Mix(tone, 0.14))
			}
		})
	}).Key("workspace-file-outline").
		Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
	a.loadWorkspaceFolder(p)
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if out.Changed() && p.BrowserSelectedRow >= 0 && p.BrowserSelectedRow < p.BrowserTree.Rows() {
		item := p.BrowserTree.Item(p.BrowserSelectedRow)
		if !p.BrowserTreeData.isDir(item) {
			a.requestWorkspaceFile(p, item)
		}
	}
}

func (a *App) renderWorkspaceFilePrompt(p *ProjectUIState) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	uikit.Dialog(c.Key("workspace-file-unsaved-dialog"), &p.FilePromptOpen, uikit.DialogOptions{
		Label: a.tr.T("files.unsaved.title"),
	}, func(_ ui.Element) {
		uikit.Text(a.tr.Tf("files.unsaved.message", p.FilePromptTarget)).TextColor(s.Palette.TextMuted)
		if p.FileEditorErr != "" {
			uikit.Text(p.FileEditorErr).TextColor(s.Palette.Danger)
		}
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(t.Space(1))).Children(func() {
			if uikit.Button(c.Key("workspace-file-cancel"), a.tr.T("files.unsaved.cancel"), uikit.ButtonSecondary).Disabled(p.FileEditorBusy).AutoFocus().Clicked() {
				a.resolveWorkspaceFilePrompt(p, "cancel")
			}
			if uikit.Button(c.Key("workspace-file-discard"), a.tr.T("files.unsaved.discard"), uikit.ButtonOutline).Disabled(p.FileEditorBusy).Clicked() {
				a.resolveWorkspaceFilePrompt(p, "discard")
			}
			if uikit.Button(c.Key("workspace-file-save-continue"), a.tr.T("files.unsaved.save"), uikit.ButtonPrimary).Disabled(p.FileEditorBusy).Clicked() {
				a.resolveWorkspaceFilePrompt(p, "save")
			}
		})
	})
}
