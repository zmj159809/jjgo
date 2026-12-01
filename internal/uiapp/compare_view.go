package uiapp

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

func (a *App) openCompare(p *ProjectUIState, fromRev, toRev string) {
	if p == nil {
		return
	}
	p.ActiveView = ViewCompare
	p.CompareFromInput = strings.TrimSpace(fromRev)
	p.CompareToInput = strings.TrimSpace(toRev)
	p.CompareFromRev = p.CompareFromInput
	p.CompareToRev = p.CompareToInput
	a.runCompare(p, p.CompareFromRev, p.CompareToRev)
}

func (a *App) runCompare(p *ProjectUIState, fromRev, toRev string) {
	if p == nil || p.Project == nil || p.OpID == "" {
		return
	}
	fromRev = strings.TrimSpace(fromRev)
	toRev = strings.TrimSpace(toRev)
	if fromRev == "" || toRev == "" {
		return
	}

	p.CompareGen++
	gen := p.CompareGen
	p.CompareFromRev = fromRev
	p.CompareToRev = toRev
	p.CompareFromInput = fromRev
	p.CompareToInput = toRev
	p.CompareLoading = true
	p.CompareErr = ""
	client := p.Project.Client
	opID := p.OpID

	a.goBG(func() {
		files, err := client.DiffRangeFiles(context.Background(), opID, fromRev, toRev)
		a.postUI(func() {
			if gen != p.CompareGen {
				return
			}
			p.CompareLoading = false
			if err != nil {
				p.CompareErr = err.Error()
				p.CompareFiles = nil
				p.CompareFileTreeData = buildFileTree(nil)
				p.CompareSelectedFile = ""
				p.DiffResult = nil
				p.Preview.resetContent()
				return
			}
			p.CompareFiles = files
			p.CompareFileTreeData = buildFileTree(files)
			openAllTreeDirs(&p.CompareFileTree, p.CompareFileTreeData)
			p.CompareFileSelectedRow = -1

			if len(files) > 0 {
				target := p.CompareSelectedFile
				found := false
				for _, f := range files {
					if f.Path == target {
						found = true
						break
					}
				}
				if !found {
					target = files[0].Path
				}
				p.CompareSelectedFile = target
				a.selectOutlinePath(&p.CompareFileTree, &p.CompareFileSelectedRow, target)
				a.loadCompareFile(p, fromRev, toRev, target, false)
			} else {
				p.CompareSelectedFile = ""
				p.DiffResult = nil
				p.Preview.resetContent()
			}
		})
	})
}

func (a *App) loadCompareFile(p *ProjectUIState, fromRev, toRev, filePath string, force bool) {
	a.loadRangeSingleFileDiff(p, fromRev, toRev, filePath, force)
	if p.Preview.Mode != PreviewDiff {
		a.loadPreviewContent(p, fromRev, toRev, filePath, force)
	} else {
		p.Preview.BeforeRev = fromRev
		p.Preview.AfterRev = toRev
		p.Preview.FilePath = filePath
	}
}

func (a *App) renderCompareView(c *ui.Context, p *ProjectUIState) {
	t := c.Theme()
	ui.Column(c).Key("compare-view").Fill().Gap(t.Space(2)).Children(func() {
		// Compare control bar
		ui.Row(c).FillWidth().Padding(t.Space(2)).Gap(t.Space(2)).AlignItems(ui.Center).Wrap().
			Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Icon(c, lucide.ArrowLeftRight()).Size(15, 15).TextColor(t.Accent)
			components.Text(c, a.tr.T("compare.from")).Bold().FontSize(12)
			ui.Column(c).Key("cmp-from-wrap").Width(220).Children(func() {
				inp := components.TextBox(c, &p.CompareFromInput, components.TextBoxOptions{}).
					Placeholder(a.tr.T("compare.from_placeholder")).FillWidth()
				if inp.Submitted() {
					a.runCompare(p, p.CompareFromInput, p.CompareToInput)
				}
			})
			a.renderComparePickerMenu(c, p, "cmp-pick-from", func(rev string) {
				p.CompareFromInput = rev
				if p.CompareToInput != "" {
					a.runCompare(p, p.CompareFromInput, p.CompareToInput)
				}
			})

			if components.Button(c.Key("cmp-swap-btn"), a.tr.T("compare.swap"), components.ButtonOutline).
				Padding(t.Space(0.75), t.Space(1.75)).Clicked() {
				p.CompareFromInput, p.CompareToInput = p.CompareToInput, p.CompareFromInput
				if p.CompareFromInput != "" && p.CompareToInput != "" {
					a.runCompare(p, p.CompareFromInput, p.CompareToInput)
				}
			}

			components.Text(c, a.tr.T("compare.to")).Bold().FontSize(12)
			ui.Column(c).Key("cmp-to-wrap").Width(220).Children(func() {
				inp := components.TextBox(c, &p.CompareToInput, components.TextBoxOptions{}).
					Placeholder(a.tr.T("compare.to_placeholder")).FillWidth()
				if inp.Submitted() {
					a.runCompare(p, p.CompareFromInput, p.CompareToInput)
				}
			})
			a.renderComparePickerMenu(c, p, "cmp-pick-to", func(rev string) {
				p.CompareToInput = rev
				if p.CompareFromInput != "" {
					a.runCompare(p, p.CompareFromInput, p.CompareToInput)
				}
			})

			if components.Button(c.Key("cmp-run-btn"), a.tr.T("compare.run"), components.ButtonPrimary).
				Padding(t.Space(0.75), t.Space(2)).
				Disabled(strings.TrimSpace(p.CompareFromInput) == "" || strings.TrimSpace(p.CompareToInput) == "" || p.CompareLoading).
				Clicked() {
				a.runCompare(p, p.CompareFromInput, p.CompareToInput)
			}
		})

		if p.CompareFromRev == "" || p.CompareToRev == "" {
			ui.Column(c).Fill().Center().Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Children(func() {
				components.Text(c, a.tr.T("compare.select_prompt")).TextColor(t.TextMuted)
			})
			return
		}

		ui.SplitPercent(c.Key("compare-main-split"), &p.CompareSplitRatio, func() {
			ui.Column(c).Key("compare-files-pane").Fill().Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Clip().Children(func() {
				ui.Row(c).FillWidth().Padding(t.Space(1.5), t.Space(2.5)).Background(t.Background).AlignItems(ui.Center).Children(func() {
					components.Text(c, a.tr.Tf("compare.files_header", len(p.CompareFiles))).Bold().FontSize(12)
				})
				ui.Box(c).FillWidth().Height(1).Background(t.Border)
				switch {
				case p.CompareLoading:
					ui.Column(c).Fill().Center().Children(func() {
						components.Text(c, a.tr.T("status.loading")).TextColor(t.TextMuted)
					})
				case p.CompareErr != "":
					ui.Column(c).Fill().Center().Padding(t.Space(3)).Children(func() {
						components.Text(c, p.CompareErr).TextColor(t.Danger)
					})
				case len(p.CompareFiles) == 0:
					ui.Column(c).Fill().Center().Children(func() {
						components.Text(c, a.tr.T("compare.empty")).TextColor(t.TextMuted)
					})
				default:
					a.renderChangedFileTree(c, &p.CompareFileTree, &p.CompareFileSelectedRow, p.CompareFileTreeData, nil, func(path string) {
						p.CompareSelectedFile = path
						a.loadCompareFile(p, p.CompareFromRev, p.CompareToRev, path, false)
					})
				}
			})
		}, func() {
			a.renderPreviewPane(c, p, p.CompareFromRev, p.CompareToRev, p.CompareSelectedFile, true)
		}).SplitReset(34).Fill()
	})
}

func (a *App) renderComparePickerMenu(c *ui.Context, p *ProjectUIState, key string, onPick func(string)) {
	t := c.Theme()
	btn := components.Button(c.Key(key), "", components.ButtonGhost).
		Padding(t.Space(0.75), t.Space(1)).
		Children(func() {
			components.Icon(c, lucide.ChevronDown()).Size(13, 13).TextColor(t.TextMuted)
		})
	components.MenuButton(c, btn, func(m *components.Menu) {
		if m.Item("@ (Working Copy)").Chosen() {
			onPick("@")
		}
		if p.WorkingCopy != nil {
			if m.Item("@- (Parent of @)").Chosen() {
				onPick("@-")
			}
		}
		if len(p.localBookmarks()) > 0 {
			m.Separator()
			for _, bm := range p.localBookmarks() {
				if m.Item(bm.Name).Chosen() {
					onPick(bm.Name)
				}
			}
		}
		if len(p.Revisions) > 0 {
			m.Separator()
			for i, rev := range p.Revisions {
				if i >= 8 {
					break
				}
				label := fmt.Sprintf("%s — %s", rev.DisplayChangeID(), rev.Summary())
				if m.Item(label).Chosen() {
					onPick(rev.CommitID)
				}
			}
		}
	})
}
