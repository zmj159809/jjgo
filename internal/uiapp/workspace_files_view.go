package uiapp

import (
	"slices"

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
	ensureSet(&p.BrowserTreeOpen)
	ensureSignal(&p.BrowserSelectedPathSig, p.FileActivePath)
	ensureSignal(&p.FilePromptOpenSig, p.FilePromptOpen)
	p.FileActions.ensureSignals()
	ui.Watch(p.FilePromptOpenSig.Get, func(open, _ bool) { p.FilePromptOpen = open })
	firstOpen := true
	var prevOpen []string
	ui.Effect(func() {
		cur := p.BrowserTreeOpen.Keys()
		if firstOpen {
			firstOpen = false
			prevOpen = slices.Clone(cur)
			return
		}
		if !slices.Equal(cur, prevOpen) {
			prevOpen = slices.Clone(cur)
			a.loadWorkspaceFolder(p)
		}
	})
	a.loadWorkspaceFileTree(p, false)

	ui.SplitPercent(p.SplitSignals.Files, func() {
		a.renderWorkspaceFileSidebar(p)
	}, func() {
		ui.Column().Key("workspace-files-editor-pane").Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.Radius(panelRadius),
			s.Overflow(s.Clip),
			s.BorderColor(func() s.Color { return a.currentTheme().SubtleBorder }),
		).Children(func() {
			ui.DynamicOn(p.DataRevSig.Get, func(_ uint64) {
				ui.Row().Key("workspace-file-tabs").Style(
					s.Width(s.Fill),
					s.Wrap(true),
					s.Align(s.Center),
					s.Background(s.Palette.Background),
					s.Dynamic(func() s.Attr {
						t := c.Theme()
						return s.Of(s.Padding(t.Space(1), t.Space(1.5)), s.Gap(t.Space(1)))
					}),
				).Children(func() {
					for _, fpath := range append([]string(nil), p.FileTabs...) {
						fpath := fpath
						doc := p.FileDocuments[fpath]
						if doc == nil {
							continue
						}
						active := fpath == p.FileActivePath
						ui.Row().Key("workspace-file-pill-"+fpath).Style(
							s.Padding(1, 4),
							s.Gap(2),
							s.Align(s.Center),
							s.BorderWidth(1),
							s.Dynamic(func() s.Attr {
								t := c.Theme()
								bg := t.Surface
								border := a.currentTheme().SubtleBorder
								if active {
									bg = t.Background
									border = t.Accent
								}
								return s.Of(s.Background(bg), s.BorderColor(border), s.Radius(t.Radius))
							}),
						).Children(func() {
							uikit.Button(workspaceFileDisplayName(fpath, doc.Editor.Buffer.Modified()), uikit.ButtonGhost).
								Key("workspace-file-tab-"+fpath).
								Style(s.Dynamic(func() s.Attr {
									t := c.Theme()
									return s.Padding(t.Space(0.4), t.Space(1.25))
								})).
								OnClick(func() { a.requestWorkspaceFile(p, fpath) })
							uikit.Button("", uikit.ButtonGhost).
								Key("workspace-file-close-"+fpath).
								Style(s.Width(18), s.Height(18), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.Radius(9)).
								Children(func() {
									uikit.Icon(icons.X()).Style(s.Width(11), s.Height(11), s.TextColor(s.Palette.TextMuted))
								}).
								OnClick(func() { a.closeWorkspaceFileTab(p, fpath) })
						})
					}
					ui.Spacer()
					if doc := p.FileDocuments[p.FileActivePath]; doc != nil {
						uikit.Button(a.tr.T("files.save"), uikit.ButtonSecondary).
							Key("workspace-file-save").
							Disabled(p.FileEditorBusy || doc.Editor.ReadOnly || !doc.Editor.Buffer.Modified()).
							OnClick(func() { a.saveWorkspaceFile(p, p.FileActivePath, nil) })
					}
				})
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(func() s.Color { return a.currentTheme().PanelDivider }))
			ui.Show(func() bool { _ = p.DataRevSig.Get(); return p.FileEditorErr != "" }, func() {
				uikit.Text(func() string { _ = p.DataRevSig.Get(); return p.FileEditorErr }).Style(
					s.TextColor(s.Palette.Danger),
					s.Dynamic(func() s.Attr {
						t := c.Theme()
						return s.Padding(t.Space(1), t.Space(2))
					}),
				)
			})
			ui.DynamicOn(func() string {
				_ = p.DataRevSig.Get()
				return p.FileActivePath
			}, func(activePath string) {
				if doc := p.FileDocuments[activePath]; doc != nil {
					ui.Watch(c.Theme, func(_, _ *ui.Theme) {
						curTheme := a.currentTheme()
						doc.Editor.Theme = curTheme.Editor
						doc.Editor.Font = curTheme.MonoFont
						doc.Editor.Refresh()
					})
					if doc.ReadOnlyNote != "" {
						uikit.Text(doc.ReadOnlyNote).Style(
							s.TextColor(s.Palette.Warning),
							s.Dynamic(func() s.Attr {
								t := c.Theme()
								return s.Padding(t.Space(1), t.Space(2))
							}),
						)
					}
					ui.Box().Style(
						s.Width(s.Fill),
						s.Grow(1),
						s.MinHeight(0),
						s.Dynamic(func() s.Attr { return s.Padding(c.Theme().Space(1)) }),
					).Children(func() {
						editor.View(&doc.Editor).Key("editor-"+activePath).Style(s.Width(s.Fill), s.Height(s.Fill))
					})
				} else {
					ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						uikit.Text(a.tr.T("files.select")).Style(s.TextColor(s.Palette.TextMuted))
					})
				}
			})
		})
	}).Reset(25).Key("workspace-files-split").Style(s.Width(s.Fill), s.Height(s.Fill))

	a.renderWorkspaceFilePrompt(p)
	a.renderWorkspaceCreate(p)
}

func (a *App) renderWorkspaceFileSidebar(p *ProjectUIState) {
	c := ui.Current()
	pane := ui.Column().Key("workspace-files-tree-pane").Style(
		s.Width(s.Fill),
		s.Grow(1),
		s.MinHeight(0),
		s.BorderWidth(1),
		s.Radius(panelRadius),
		s.Overflow(s.Clip),
		s.BorderColor(func() s.Color { return a.currentTheme().SubtleBorder }),
	)
	a.applyGlassPanel(pane, func() s.Color { return s.Palette.Surface })
	a.attachWorkspaceFileMenu(pane, p, ".", true)
	pane.Children(func() {
		hdr := ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Wrap(true),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				attrs := []s.Attr{s.Padding(t.Space(1.5), t.Space(2)), s.Gap(t.Space(1))}
				if !a.glassChrome() {
					attrs = append(attrs, s.Background(t.Background))
				}
				return s.Of(attrs...)
			}),
		)
		hdr.Children(func() {
			uikit.Text(a.tr.T("files.heading")).Style(s.FontWeight(s.Bold), s.FontSize(13), s.Grow(1))
			add := uikit.Button(a.tr.T("files.action.add"), uikit.ButtonGhost).
				Key("workspace-add").
				Disabled(func() bool {
					_ = p.DataRevSig.Get()
					_ = p.FileActions.revSig.Get()
					return p.FileActions.busy || p.FileTreeLoading || p.isLoadingValue()
				})
			uikit.MenuButton(add, func(m *uikit.Menu) { a.renderWorkspaceAddMenu(m, p) })
			uikit.Button(a.tr.T("files.refresh"), uikit.ButtonGhost).
				Key("workspace-files-refresh").
				Disabled(func() bool { _ = p.FileActions.revSig.Get(); return p.FileActions.busy }).
				OnClick(func() { a.loadWorkspaceFileTree(p, true) })
		})
		a.renderWorkspaceFileActionStatus(p)
		ui.Show(func() bool { _ = p.DataRevSig.Get(); return p.FileTreeErr != "" }, func() {
			uikit.Text(func() string { _ = p.DataRevSig.Get(); return p.FileTreeErr }).Style(s.TextColor(s.Palette.Danger))
		})
		ui.DynamicOn(func() string {
			_ = p.DataRevSig.Get()
			if p.FileTreeLoading {
				return "loading"
			}
			if len(p.BrowserTreeData.roots) == 0 {
				return "empty"
			}
			return "tree"
		}, func(mode string) {
			switch mode {
			case "loading":
				uikit.Text(a.tr.T("files.loading")).Style(s.TextColor(s.Palette.TextMuted))
			case "empty":
				uikit.Text(a.tr.T("files.empty")).Style(s.TextColor(s.Palette.TextMuted))
			default:
				a.renderWorkspaceFileTree(p)
			}
		})
	})
}

func (a *App) renderWorkspaceFileTree(p *ProjectUIState) {
	c := ui.Current()
	roots := func() []string {
		_ = p.DataRevSig.Get()
		return p.BrowserTreeData.roots
	}
	tree := ui.Tree(roots, func(item string) string { return item }, func(item string) []string {
		if children, ok := p.BrowserTreeData.children[item]; ok && children == nil {
			return []string{}
		}
		return p.BrowserTreeData.childrenOf(item)
	}, func(item string, _ ui.TreeRow) {
		isDir := p.BrowserTreeData.isDir(item)
		row := ui.Row().Key("workspace-entry-"+item).Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1.5)) }),
		)
		a.attachWorkspaceFileMenu(row, p, item, isDir)
		row.Children(func() {
			if isDir {
				uikit.Icon(icons.FolderOpen()).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
			} else {
				uikit.Icon(icons.FileText()).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
			}
			statusKind := func() jj.WorkspacePathStatus {
				_ = p.DataRevSig.Get()
				return p.BrowserTreeData.statuses[item]
			}
			uikit.Text(p.BrowserTreeData.baseName(item)).Style(
				s.SingleLine(true),
				s.Ellipsis("…"),
				s.Grow(1),
				s.MinWidth(0),
				s.Dynamic(func() s.Attr {
					t := c.Theme()
					switch statusKind() {
					case jj.WorkspaceUntracked:
						return s.TextColor(t.Danger.Mix(t.Text, 0.15))
					case jj.WorkspaceIgnored:
						return s.TextColor(t.TextMuted)
					default:
						return s.Attr{}
					}
				}),
			)
			ui.DynamicOn(statusKind, func(kind jj.WorkspacePathStatus) {
				statusLabel := ""
				switch kind {
				case jj.WorkspaceUntracked:
					statusLabel = a.tr.T("files.untracked")
				case jj.WorkspaceIgnored:
					statusLabel = a.tr.T("files.ignored")
				}
				if statusLabel == "" {
					return
				}
				uikit.Text(statusLabel).Style(
					s.SingleLine(true),
					s.NoShrink(true),
					s.FontSize(11),
					s.Padding(1, 5),
					s.Radius(4),
					s.Dynamic(func() s.Attr {
						t := c.Theme()
						tone := t.TextMuted
						if kind == jj.WorkspaceUntracked {
							tone = t.Danger.Mix(t.Text, 0.15)
						}
						return s.Of(
							s.TextColor(tone.Mix(t.Text, 0.3)),
							s.Background(t.Surface.Mix(tone, 0.14)),
						)
					}),
				)
			})
		})
	}).Expanded(ensureSet(&p.BrowserTreeOpen)).
		Select(p.BrowserSelectedPathSig).
		RowHeight(24).
		Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
	tree.Key("workspace-file-outline")
	ui.Watch(p.BrowserSelectedPathSig.Get, func(item, _ string) {
		if item != "" && !p.BrowserTreeData.isDir(item) {
			a.requestWorkspaceFile(p, item)
		}
	})
}

func (a *App) renderWorkspaceFilePrompt(p *ProjectUIState) {
	c := ui.Current()
	openSig := ensureSignal(&p.FilePromptOpenSig, p.FilePromptOpen)
	firstOpen := true
	ui.Watch(openSig.Get, func(open, _ bool) {
		if firstOpen {
			firstOpen = false
			return
		}
		if !open && p.FilePromptOpen {
			a.resolveWorkspaceFilePrompt(p, "cancel")
		}
	})
	uikit.Dialog(openSig, uikit.DialogOptions{
		Label: a.tr.T("files.unsaved.title"),
	}, func(panel ui.Element) {
		panel.Key("workspace-file-unsaved-dialog")
		uikit.Text(func() string {
			_ = p.DataRevSig.Get()
			return a.tr.Tf("files.unsaved.message", p.FilePromptTarget)
		}).Style(s.TextColor(s.Palette.TextMuted))
		ui.Show(func() bool { _ = p.DataRevSig.Get(); return p.FileEditorErr != "" }, func() {
			uikit.Text(func() string { _ = p.DataRevSig.Get(); return p.FileEditorErr }).Style(s.TextColor(s.Palette.Danger))
		})
		busy := func() bool { _ = p.DataRevSig.Get(); return p.FileEditorBusy }
		ui.Row().Style(
			s.Width(s.Fill),
			s.Justify(s.End),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) }),
		).Children(func() {
			uikit.Button(a.tr.T("files.unsaved.cancel"), uikit.ButtonSecondary).
				Key("workspace-file-cancel").
				Disabled(busy).AutoFocus().
				OnClick(func() { a.resolveWorkspaceFilePrompt(p, "cancel") })
			uikit.Button(a.tr.T("files.unsaved.discard"), uikit.ButtonOutline).
				Key("workspace-file-discard").
				Disabled(busy).
				OnClick(func() { a.resolveWorkspaceFilePrompt(p, "discard") })
			uikit.Button(a.tr.T("files.unsaved.save"), uikit.ButtonPrimary).
				Key("workspace-file-save-continue").
				Disabled(busy).
				OnClick(func() { a.resolveWorkspaceFilePrompt(p, "save") })
		})
	})
}
