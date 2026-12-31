package uiapp

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/uiapp/query"
	"jjgo/internal/uikit"
	"jjgo/internal/uikit/command"
)

type comparePickerBuilder struct {
	items       []command.Item
	lookup      map[string]string
	revByCommit map[string]jj.Revision
}

func (b *comparePickerBuilder) add(item command.Item, target string) {
	if _, exists := b.lookup[item.ID]; exists {
		return
	}
	b.lookup[item.ID] = target
	b.items = append(b.items, item)
}

func (b *comparePickerBuilder) lookupRev(commitID string) (jj.Revision, bool) {
	if commitID == "" {
		return jj.Revision{}, false
	}
	r, ok := b.revByCommit[commitID]
	return r, ok
}

func (a *App) ensureCompareAllRevisions(p *ProjectUIState) {
	if p == nil || p.Project == nil || p.OpID == "" {
		return
	}
	if p.CompareAllRevsOpID == p.OpID && (p.CompareAllRevsLoading || len(p.CompareAllRevs) > 0) {
		return
	}
	p.CompareAllRevsGen++
	gen := p.CompareAllRevsGen
	opID := p.OpID
	client := p.Project.Client
	id, ctx := p.ID, p.bgContext()
	limit := max(a.cfg.LogLimit*4, 1000)
	p.CompareAllRevsLoading = true
	p.CompareAllRevsErr = ""
	p.CompareAllRevsOpID = opID
	p.bumpData()

	a.goBG(func() {
		revs, err := client.LogLite(ctx, opID, "all()", limit)
		a.postUI(func() {
			if a.projects[id] != p || gen != p.CompareAllRevsGen {
				return
			}
			p.CompareAllRevsLoading = false
			if err != nil {
				p.CompareAllRevsErr = err.Error()
				p.CompareAllRevsOpID = ""
			} else {
				p.CompareAllRevs = revs
			}
			p.bumpData()
		})
	})
}

func (a *App) openCompare(p *ProjectUIState, fromRev, toRev string) {
	if p == nil {
		return
	}
	p.setActiveViewValue(ViewCompare)
	a.ensureCompareAllRevisions(p)
	a.runCompare(p, fromRev, toRev)
}

func (a *App) runCompare(p *ProjectUIState, fromRev, toRev string) {
	if p == nil {
		return
	}
	fromRev = strings.TrimSpace(fromRev)
	toRev = strings.TrimSpace(toRev)
	gen, fromMeta, toMeta := resetCompareState(p, fromRev, toRev)

	if fromRev == "" || toRev == "" || p.Project == nil || p.OpID == "" {
		p.CompareSelectedFile = ""
		if p.CompareSelectedFileSig != nil {
			p.CompareSelectedFileSig.Set("")
		}
		p.bumpData()
		return
	}
	p.CompareLoading = true
	p.bumpData()
	client := p.Project.Client
	opID := p.OpID
	ctx := p.bgContext()

	a.goBG(func() {
		files, resolvedFrom, resolvedTo, err := fetchCompareRange(ctx, client, opID, fromRev, toRev, fromMeta, toMeta)
		a.postUI(func() {
			a.applyCompareRangeResult(p, gen, opID, fromRev, toRev, files, resolvedFrom, resolvedTo, err)
		})
	})
}

func resetCompareState(p *ProjectUIState, fromRev, toRev string) (uint64, *jj.Revision, *jj.Revision) {
	p.CompareGen++
	fromMeta := p.findRevisionByExpr(fromRev)
	toMeta := p.findRevisionByExpr(toRev)
	p.CompareFromRev = fromRev
	p.CompareToRev = toRev
	p.CompareFromInput = formatCompareInput(fromRev, fromMeta)
	p.CompareToInput = formatCompareInput(toRev, toMeta)
	if p.CompareFromInputSig != nil {
		p.CompareFromInputSig.Set(p.CompareFromInput)
	}
	if p.CompareToInputSig != nil {
		p.CompareToInputSig.Set(p.CompareToInput)
	}
	p.CompareFromMeta = fromMeta
	p.CompareToMeta = toMeta
	p.clearLoadedDiff()
	p.Preview.resetContent()
	p.CompareFiles = nil
	p.CompareFileTreeData = buildFileTree(nil)
	p.CompareFileSelectedRow = -1
	p.CompareLoading = false
	p.CompareErr = ""
	return p.CompareGen, fromMeta, toMeta
}

func fetchCompareRange(
	ctx context.Context,
	client *jj.Client,
	opID, fromRev, toRev string,
	fromMeta, toMeta *jj.Revision,
) ([]jj.ChangedFile, *jj.Revision, *jj.Revision, error) {
	files, err := client.DiffRangeFiles(ctx, opID, fromRev, toRev)
	if err != nil {
		return nil, fromMeta, toMeta, err
	}
	if fromMeta == nil {
		if revs, lerr := client.LogLite(ctx, opID, fromRev, 1); lerr == nil && len(revs) > 0 {
			r := revs[0]
			fromMeta = &r
		}
	}
	if toMeta == nil {
		if revs, lerr := client.LogLite(ctx, opID, toRev, 1); lerr == nil && len(revs) > 0 {
			r := revs[0]
			toMeta = &r
		}
	}
	return files, fromMeta, toMeta, nil
}

func (a *App) applyCompareRangeResult(
	p *ProjectUIState,
	gen uint64,
	opID, fromRev, toRev string,
	files []jj.ChangedFile,
	fromMeta, toMeta *jj.Revision,
	err error,
) {
	if a.isProjectClosed(p) || gen != p.CompareGen || opID != p.OpID {
		return
	}
	p.CompareLoading = false
	if err != nil {
		p.CompareErr = err.Error()
		p.CompareFromMeta = nil
		p.CompareToMeta = nil
		p.CompareFiles = nil
		p.CompareFileTreeData = buildFileTree(nil)
		p.CompareSelectedFile = ""
		if p.CompareSelectedFileSig != nil {
			p.CompareSelectedFileSig.Set("")
		}
		p.clearLoadedDiff()
		p.Preview.resetContent()
		p.bumpData()
		return
	}
	p.CompareFromMeta = fromMeta
	p.CompareToMeta = toMeta
	if strings.TrimSpace(p.CompareFromInput) == fromRev {
		p.CompareFromInput = formatCompareInput(fromRev, fromMeta)
		if p.CompareFromInputSig != nil {
			p.CompareFromInputSig.Set(p.CompareFromInput)
		}
	}
	if strings.TrimSpace(p.CompareToInput) == toRev {
		p.CompareToInput = formatCompareInput(toRev, toMeta)
		if p.CompareToInputSig != nil {
			p.CompareToInputSig.Set(p.CompareToInput)
		}
	}
	p.CompareFiles = files
	p.CompareFileTreeData = buildFileTree(files)
	openAllTreeDirs(ensureSet(&p.CompareFileTreeOpen), p.CompareFileTreeData)
	p.CompareFileSelectedRow = -1

	if len(files) == 0 {
		p.CompareSelectedFile = ""
		if p.CompareSelectedFileSig != nil {
			p.CompareSelectedFileSig.Set("")
		}
		p.clearLoadedDiff()
		p.Preview.resetContent()
		p.bumpData()
		return
	}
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
	if p.CompareSelectedFileSig != nil {
		p.CompareSelectedFileSig.Set(target)
	}
	a.loadCompareFile(p, fromRev, toRev, target, false)
	p.bumpData()
}

func (p *ProjectUIState) filteredCompareFileTree() (fileTreeData, int) {
	query := strings.ToLower(strings.TrimSpace(p.CompareFileFilter))
	status := p.CompareFileStatus
	if query == "" && status == "" {
		return p.CompareFileTreeData, len(p.CompareFiles)
	}
	ck := &p.compareFilterKey
	if ck.valid && len(ck.source) == len(p.CompareFiles) &&
		(len(p.CompareFiles) == 0 || &ck.source[0] == &p.CompareFiles[0]) &&
		ck.query == query && ck.status == status {
		return p.CompareFilteredTree, ck.matches
	}
	filtered := make([]jj.ChangedFile, 0, len(p.CompareFiles))
	for _, f := range p.CompareFiles {
		if status != "" {
			if status == "R" {
				if f.Status != jj.FileRenamed && f.Status != jj.FileCopied {
					continue
				}
			} else if string(f.Status) != status {
				continue
			}
		}
		if query != "" && !strings.Contains(strings.ToLower(f.Path), query) && !strings.Contains(strings.ToLower(f.OldPath), query) {
			continue
		}
		filtered = append(filtered, f)
	}
	tree := buildFileTree(filtered)
	p.CompareFilteredTree = tree
	*ck = compareFilterCacheKey{
		valid:   true,
		source:  p.CompareFiles,
		query:   query,
		status:  status,
		matches: len(filtered),
	}
	return tree, len(filtered)
}

func (a *App) loadCompareFile(p *ProjectUIState, fromRev, toRev, filePath string, force bool) {
	a.loadRangeSingleFileDiff(p, fromRev, toRev, filePath, force)
	a.updatePreviewTarget(p, fromRev, toRev, filePath, force)
}

func (p *ProjectUIState) findCompareRevisionByCommitID(commitID string) *jj.Revision {
	if p == nil || commitID == "" {
		return nil
	}
	if rev := p.findRevisionByCommitID(commitID); rev != nil {
		cp := *rev
		return &cp
	}
	if p.WorkingCopy != nil && p.WorkingCopy.CommitID == commitID {
		cp := *p.WorkingCopy
		return &cp
	}
	for i := range p.Divergent {
		if p.Divergent[i].CommitID == commitID {
			cp := p.Divergent[i]
			return &cp
		}
	}
	for i := range p.CompareAllRevs {
		if p.CompareAllRevs[i].CommitID == commitID {
			cp := p.CompareAllRevs[i]
			return &cp
		}
	}
	return nil
}

func (p *ProjectUIState) findRevisionByExpr(expr string) *jj.Revision {
	if p == nil {
		return nil
	}
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil
	}
	if rev := p.findCompareRevisionByCommitID(expr); rev != nil {
		return rev
	}
	if expr == "@" && p.WorkingCopy != nil {
		r := *p.WorkingCopy
		return &r
	}
	if expr == "@-" && p.WorkingCopy != nil && len(p.WorkingCopy.Parents) == 1 {
		if rev := p.findCompareRevisionByCommitID(p.WorkingCopy.Parents[0]); rev != nil {
			return rev
		}
	}
	for _, bm := range p.localBookmarks() {
		if bm.Name == expr && bm.TargetCommitID != "" {
			if rev := p.findCompareRevisionByCommitID(bm.TargetCommitID); rev != nil {
				return rev
			}
		}
	}
	source := p.Revisions
	if len(p.CompareAllRevs) > 0 {
		source = p.CompareAllRevs
	}
	var match *jj.Revision
	for i := range source {
		r := source[i]
		if r.ChangeID == expr || r.DisplayChangeID() == expr {
			if match != nil && match.CommitID != r.CommitID {
				return nil
			}
			cp := r
			match = &cp
		}
	}
	return match
}

func (p *ProjectUIState) displayChangeIDForRev(expr string) string {
	if p == nil {
		return ""
	}
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return ""
	}
	if expr == p.CompareFromRev && p.CompareFromMeta != nil {
		return p.CompareFromMeta.DisplayChangeID()
	}
	if expr == p.CompareToRev && p.CompareToMeta != nil {
		return p.CompareToMeta.DisplayChangeID()
	}
	if rev := p.findRevisionByExpr(expr); rev != nil {
		return rev.DisplayChangeID()
	}
	return ""
}

func (p *ProjectUIState) ensureCompareSignals() {
	ensureSignal(&p.CompareFromInputSig, p.CompareFromInput)
	ensureSignal(&p.CompareToInputSig, p.CompareToInput)
	ensureSignal(&p.CompareFromPickerSig, p.CompareFromPickerOpen)
	ensureSignal(&p.CompareToPickerSig, p.CompareToPickerOpen)
	ensureSignal(&p.CompareFileFilterSig, p.CompareFileFilter)
	ensureSignal(&p.CompareFileStatusSig, p.CompareFileStatus)
	ensureSignal(&p.CompareSelectedFileSig, p.CompareSelectedFile)
	ensureSet(&p.CompareFileTreeOpen)
	if p.CompareFromPickerState == nil {
		p.CompareFromPickerState = command.NewState()
	}
	if p.CompareToPickerState == nil {
		p.CompareToPickerState = command.NewState()
	}
}

func (a *App) renderCompareView(p *ProjectUIState) {
	c := ui.Current()
	p.ensureCompareSignals()
	ui.Watch(p.CompareFromInputSig.Get, func(v, _ string) { p.CompareFromInput = v })
	ui.Watch(p.CompareToInputSig.Get, func(v, _ string) { p.CompareToInput = v })
	ui.Watch(p.CompareFromPickerSig.Get, func(v, _ bool) { p.CompareFromPickerOpen = v })
	ui.Watch(p.CompareToPickerSig.Get, func(v, _ bool) { p.CompareToPickerOpen = v })
	ui.Watch(p.CompareFileFilterSig.Get, func(v, _ string) { p.CompareFileFilter = v })
	ui.Watch(p.CompareFileStatusSig.Get, func(v, _ string) { p.CompareFileStatus = v })

	ui.Column().Key("compare-view").Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
	).Children(func() {
		a.renderCompareControlBar(p)

		ui.Show(func() bool {
			_ = p.DataRevSig.Get()
			return p.CompareFromRev == "" || p.CompareToRev == ""
		}, func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Grow(1),
				s.MinHeight(0),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Background(s.Palette.Surface),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
				s.Radius(panelRadius),
			).Children(func() {
				uikit.Text(a.tr.T("compare.select_prompt")).Style(s.TextColor(s.Palette.TextMuted))
			})
		}, func() {
			ui.DynamicOn(p.DataRevSig.Get, func(_ uint64) {
				fromMeta := p.CompareFromMeta
				if fromMeta == nil {
					fromMeta = p.findRevisionByExpr(p.CompareFromRev)
				}
				toMeta := p.CompareToMeta
				if toMeta == nil {
					toMeta = p.findRevisionByExpr(p.CompareToRev)
				}
				if fromMeta != nil || toMeta != nil {
					a.renderCompareRevisionBar(p.CompareFromRev, p.CompareToRev, fromMeta, toMeta)
				}
			})

			ui.SplitPercent(p.SplitSignals.Compare, func() {
				a.renderCompareFilesPane(p)
			}, func() {
				type comparePreviewKey struct {
					rev  uint64
					from string
					to   string
					file string
				}
				ui.DynamicOn(func() comparePreviewKey {
					return comparePreviewKey{
						rev:  ensureSignal(&p.DataRevSig, 0).Get(),
						from: p.CompareFromRev,
						to:   p.CompareToRev,
						file: p.CompareSelectedFileSig.Get(),
					}
				}, func(k comparePreviewKey) {
					a.renderPreviewPane(p, k.from, k.to, k.file, true)
				})
			}).Reset(34).Key("compare-main-split").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
		})
	})
}

func (a *App) renderCompareControlBar(p *ProjectUIState) {
	c := ui.Current()
	btnPad := s.Dynamic(func() s.Attr {
		t := c.Theme()
		return s.Padding(t.Space(0.75), t.Space(1.75))
	})
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Wrap(true),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Radius(panelRadius),
		s.Dynamic(func() s.Attr {
			pad := c.Theme().Space(2)
			return s.Of(s.Padding(pad), s.Gap(pad))
		}),
	).Children(func() {
		uikit.Icon(icons.ArrowLeftRight()).Style(s.Width(15), s.Height(15), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }))
		uikit.Text(a.tr.T("compare.from")).Style(s.FontWeight(s.Bold), s.FontSize(12))
		a.renderCompareRevCombobox(p, "cmp-from-wrap", p.CompareFromInputSig, a.tr.T("compare.from_placeholder"),
			"cmp-pick-from", a.tr.T("compare.pick_from"),
			p.CompareFromPickerSig, p.CompareToPickerSig, p.CompareFromPickerState, func(rev string) {
				toTarget := resolveCompareSubmitExpr(p.CompareToInputSig.Peek(), p.CompareToRev, p.CompareToMeta)
				a.runCompare(p, rev, toTarget)
			})

		uikit.Button(a.tr.T("compare.swap"), uikit.ButtonOutline).Key("cmp-swap-btn").Style(btnPad).OnClick(func() {
			fromTarget := resolveCompareSubmitExpr(p.CompareFromInputSig.Peek(), p.CompareFromRev, p.CompareFromMeta)
			toTarget := resolveCompareSubmitExpr(p.CompareToInputSig.Peek(), p.CompareToRev, p.CompareToMeta)
			a.runCompare(p, toTarget, fromTarget)
		})

		uikit.Text(a.tr.T("compare.to")).Style(s.FontWeight(s.Bold), s.FontSize(12))
		a.renderCompareRevCombobox(p, "cmp-to-wrap", p.CompareToInputSig, a.tr.T("compare.to_placeholder"),
			"cmp-pick-to", a.tr.T("compare.pick_to"),
			p.CompareToPickerSig, p.CompareFromPickerSig, p.CompareToPickerState, func(rev string) {
				fromTarget := resolveCompareSubmitExpr(p.CompareFromInputSig.Peek(), p.CompareFromRev, p.CompareFromMeta)
				a.runCompare(p, fromTarget, rev)
			})

		uikit.Button(a.tr.T("compare.run"), uikit.ButtonPrimary).Key("cmp-run-btn").
			Style(s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Padding(t.Space(0.75), t.Space(2))
			})).
			Disabled(func() bool {
				_ = p.DataRevSig.Get()
				return strings.TrimSpace(p.CompareFromInputSig.Get()) == "" ||
					strings.TrimSpace(p.CompareToInputSig.Get()) == "" ||
					p.CompareLoading
			}).
			OnClick(func() {
				fromTarget := resolveCompareSubmitExpr(p.CompareFromInputSig.Peek(), p.CompareFromRev, p.CompareFromMeta)
				toTarget := resolveCompareSubmitExpr(p.CompareToInputSig.Peek(), p.CompareToRev, p.CompareToMeta)
				a.runCompare(p, fromTarget, toTarget)
			})
	})
}

func (a *App) renderCompareFilesPane(p *ProjectUIState) {
	c := ui.Current()
	ui.Column().Key("compare-files-pane").Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Radius(panelRadius),
		s.Overflow(s.Clip),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Background(s.Palette.Background),
			s.Align(s.Center),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Padding(t.Space(1.5), t.Space(2.5))
			}),
		).Children(func() {
			uikit.Text(func() string {
				_ = p.DataRevSig.Get()
				p.CompareFileFilter = p.CompareFileFilterSig.Get()
				p.CompareFileStatus = p.CompareFileStatusSig.Get()
				_, matchCount := p.filteredCompareFileTree()
				if strings.TrimSpace(p.CompareFileFilter) != "" || p.CompareFileStatus != "" {
					return a.tr.Tf("compare.files_header_filtered", matchCount, len(p.CompareFiles))
				}
				return a.tr.Tf("compare.files_header", len(p.CompareFiles))
			}).Style(s.FontWeight(s.Bold), s.FontSize(12))
		})

		ui.Show(func() bool { _ = p.DataRevSig.Get(); return len(p.CompareFiles) > 0 }, func() {
			ui.Column().Key("compare-files-filter-bar").Style(
				s.Width(s.Fill),
				s.Background(s.Palette.Background),
				s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Of(s.Padding(t.Space(1), t.Space(2)), s.Gap(t.Space(1)))
				}),
			).Children(func() {
				inp := uikit.TextInput(p.CompareFileFilterSig, uikit.TextInputOptions{
					LeadingIcon: icons.Search(),
				})
				a.compareFilterEl = inp
				inp.Key("compare-file-filter-input").
					Placeholder(a.tr.T("compare.filter_placeholder")).
					Style(s.Width(s.Fill))
				ui.Row().Style(
					s.Width(s.Fill),
					s.Wrap(true),
					s.Align(s.Center),
					s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(0.75)) }),
				).Children(func() {
					for _, st := range []struct {
						code  string
						label string
					}{
						{"", a.tr.T("compare.status.all")},
						{"M", "M"},
						{"A", "A"},
						{"D", "D"},
						{"R", "R/C"},
					} {
						st := st
						ui.DynamicOn(func() bool { return p.CompareFileStatusSig.Get() == st.code }, func(active bool) {
							variant := uikit.ButtonGhost
							if active {
								variant = uikit.ButtonSecondary
							}
							uikit.Button(st.label, variant).
								Key("cmp-st-"+st.code).
								Style(
									s.FontSize(11),
									s.Dynamic(func() s.Attr {
										t := c.Theme()
										return s.Padding(t.Space(0.3), t.Space(1.25))
									}),
								).
								OnClick(func() {
									p.CompareFileStatus = st.code
									p.CompareFileStatusSig.Set(st.code)
									p.CompareFileSelectedRow = -1
								})
						})
					}
				})
			})
		})

		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))

		type treeModeKey struct {
			rev    uint64
			filter string
			status string
		}
		ui.DynamicOn(func() treeModeKey {
			return treeModeKey{
				rev:    p.DataRevSig.Get(),
				filter: p.CompareFileFilterSig.Get(),
				status: p.CompareFileStatusSig.Get(),
			}
		}, func(k treeModeKey) {
			p.CompareFileFilter = k.filter
			p.CompareFileStatus = k.status
			treeData, matchCount := p.filteredCompareFileTree()
			needsExpand := true
			ui.AfterFrame(func() {
				if !needsExpand {
					return
				}
				needsExpand = false
				openAllTreeDirs(ensureSet(&p.CompareFileTreeOpen), treeData)
			})
			switch {
			case p.CompareLoading:
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					uikit.Text(a.tr.T("status.loading")).Style(s.TextColor(s.Palette.TextMuted))
				})
			case p.CompareErr != "":
				ui.Column().Style(
					s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
					s.Align(s.Center), s.Justify(s.Center),
					s.Dynamic(func() s.Attr { return s.Padding(c.Theme().Space(3)) }),
				).Children(func() {
					uikit.Text(p.CompareErr).Style(s.TextColor(s.Palette.Danger))
				})
			case len(p.CompareFiles) == 0:
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					uikit.Text(a.tr.T("compare.empty")).Style(s.TextColor(s.Palette.TextMuted))
				})
			case matchCount == 0:
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					uikit.Text(a.tr.T("compare.filter_empty")).Style(s.TextColor(s.Palette.TextMuted))
				})
			default:
				a.renderChangedFileTree(ensureSet(&p.CompareFileTreeOpen), p.CompareSelectedFileSig, treeData, nil, func(path string) {
					p.CompareSelectedFile = path
					p.CompareSelectedFileSig.Set(path)
					a.loadCompareFile(p, p.CompareFromRev, p.CompareToRev, path, false)
				})
			}
		})
	})
}

func (a *App) renderCompareRevisionBar(fromExpr, toExpr string, fromMeta, toMeta *jj.Revision) {
	c := ui.Current()
	ui.Row().Key("compare-rev-summary").Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.Radius(panelRadius),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(
				s.Padding(t.Space(1.25), t.Space(2)),
				s.Gap(t.Space(2)),
				s.BorderColor(func() s.Color { return a.currentTheme().SubtleBorder }),
			)
		}),
	).Children(func() {
		a.renderCompareRevBadge("cmp-from-meta", a.tr.T("compare.from"), fromMeta, fromExpr)
		uikit.Icon(icons.ArrowRight()).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
		a.renderCompareRevBadge("cmp-to-meta", a.tr.T("compare.to"), toMeta, toExpr)
	})
}

func (a *App) renderCompareRevBadge(key, roleLabel string, rev *jj.Revision, fallbackExpr string) {
	c := ui.Current()
	mono := func() string { return a.currentTheme().MonoFont.Family }
	ui.Row().Key(key).Style(
		s.Grow(1),
		s.MinWidth(0),
		s.Align(s.Center),
		s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) }),
	).Children(func() {
		uikit.Text(roleLabel).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		if rev == nil {
			uikit.Text(fallbackExpr).Style(s.Font(mono), s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
			return
		}
		changeID := rev.DisplayChangeID()
		uikit.Badge(changeID, uikit.BadgeOptions{Tone: uikit.BadgeAccent}).Key(key + "-change")
		uikit.Button("", uikit.ButtonGhost).
			Key(key+"-copy").
			Style(s.Width(20), s.Height(20), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.Radius(4)).
			Label(a.tr.T("detail.copy_change") + " " + roleLabel).
			Tooltip(a.tr.T("detail.copy_change")).
			Children(func() {
				uikit.Icon(icons.Copy()).Style(s.Width(11), s.Height(11), s.TextColor(s.Palette.TextMuted))
			}).
			OnClick(func() {
				c.WriteClipboard(changeID)
				a.pushToast(uikit.ToastSuccess, a.tr.T("toast.copied"))
			})
		summary := rev.Summary()
		if summary == "" {
			if rev.Root {
				summary = "(root)"
			} else {
				summary = a.tr.T("log.no_description")
			}
		}
		uikit.Text(summary).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
	})
}

func (a *App) renderCompareRevCombobox(p *ProjectUIState, wrapKey string, valueSig *ui.Signal[string], placeholder, pickerKey, pickerLabel string, openSig, otherOpenSig *ui.Signal[bool], state *command.State, onPick func(string)) {
	c := ui.Current()
	wrap := ui.Row().Key(wrapKey).Style(
		s.Width(228),
		s.Align(s.Center),
		s.Background(s.Palette.Background),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.FocusWithin(s.BorderWidth(1.5), s.BorderColor(s.Palette.Focus)),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			attrs := []s.Attr{
				s.Padding(0, t.Space(1), 0, t.Space(2.5)),
				s.Gap(t.Space(1)),
				s.Radius(t.Radius),
			}
			if openSig.Get() {
				attrs = append(attrs, s.BorderWidth(1.5), s.BorderColor(t.Focus))
			}
			return s.Of(attrs...)
		}),
	)
	wrap.Children(func() {
		inp := ui.TextInputBase(valueSig).
			Placeholder(placeholder).
			OnSubmit(func() {
				fromTarget := resolveCompareSubmitExpr(p.CompareFromInputSig.Peek(), p.CompareFromRev, p.CompareFromMeta)
				toTarget := resolveCompareSubmitExpr(p.CompareToInputSig.Peek(), p.CompareToRev, p.CompareToMeta)
				a.runCompare(p, fromTarget, toTarget)
			}).
			Key("input").
			FocusRing(false)
		inp.Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Dynamic(func() s.Attr { return s.Padding(c.Theme().Space(1.5), 0) }),
		)
		uikit.Button("", uikit.ButtonGhost).
			Key(pickerKey).
			Style(
				s.Width(24),
				s.Height(24),
				s.Padding(0),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Dynamic(func() s.Attr { return s.Radius(max(c.Theme().Radius-4, 4)) }),
			).
			Label(pickerLabel).
			Tooltip(pickerLabel).
			Children(func() {
				uikit.Icon(icons.ChevronDown()).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
			}).
			OnClick(func() {
				next := !openSig.Peek()
				openSig.Set(next)
				if next {
					if otherOpenSig != nil {
						otherOpenSig.Set(false)
					}
					state.Query.Set("")
					state.Focus()
					a.ensureCompareAllRevisions(p)
				}
			})
	})

	uikit.Popover(wrap, openSig, func(panel ui.Element) {
		panel.Key(pickerKey+"-popover").Style(s.Width(460), s.Height(380), s.Padding(0), s.Gap(0), s.Overflow(s.Clip))
		var lookup map[string]string
		itemsFn := func() []command.Item {
			if p.DataRevSig != nil {
				_ = p.DataRevSig.Get()
			}
			items, lk := a.buildComparePickerItems(p)
			lookup = lk
			return items
		}
		command.CommandView(state, itemsFn, command.Options{
			SearchLabel: a.tr.T("compare.picker_search"),
			Placeholder: a.tr.T("compare.picker_placeholder"),
			LoadingFunc: func() bool {
				if p.DataRevSig != nil {
					_ = p.DataRevSig.Get()
				}
				return p.CompareAllRevsLoading && len(p.CompareAllRevs) == 0
			},
			ErrorFunc: func() string {
				if p.DataRevSig != nil {
					_ = p.DataRevSig.Get()
				}
				return p.CompareAllRevsErr
			},
			LoadingText: a.tr.T("status.loading"),
			EmptyText:   a.tr.T("compare.picker_empty"),
			OnActivate: func(id string) {
				openSig.Set(false)
				if rev, ok := lookup[id]; ok {
					onPick(rev)
				}
			},
		})
	})
}

func (a *App) buildComparePickerItems(p *ProjectUIState) ([]command.Item, map[string]string) {
	wcCommit := ""
	if p.WorkingCopy != nil {
		wcCommit = p.WorkingCopy.CommitID
	}
	cacheKey := comparePickerCacheKey{
		opID:     p.OpID,
		revs:     len(p.Revisions),
		allRevs:  len(p.CompareAllRevs),
		bms:      len(p.Bookmarks),
		tags:     len(p.Tags),
		hideGit:  a.cfg.HideGitTrackingRefs,
		locale:   a.tr.Locale(),
		wcCommit: wcCommit,
	}
	if p.comparePickerItems != nil && p.comparePickerKey == cacheKey {
		return p.comparePickerItems, p.comparePickerLookup
	}

	b := comparePickerBuilder{
		items:       make([]command.Item, 0, len(p.CompareAllRevs)+len(p.Bookmarks)+len(p.Tags)+2),
		lookup:      make(map[string]string),
		revByCommit: indexComparePickerRevisions(p),
	}

	a.appendCompareQuickItems(p, &b)
	a.appendCompareBookmarkItems(p, &b)
	a.appendCompareTagItems(p, &b)
	a.appendCompareRevisionItems(p, &b)

	p.comparePickerKey = cacheKey
	p.comparePickerItems = b.items
	p.comparePickerLookup = b.lookup
	return b.items, b.lookup
}

func indexComparePickerRevisions(p *ProjectUIState) map[string]jj.Revision {
	revByCommit := make(map[string]jj.Revision, len(p.CompareAllRevs)+len(p.Revisions)+len(p.Divergent))
	for _, r := range p.CompareAllRevs {
		revByCommit[r.CommitID] = r
	}
	for _, r := range p.Divergent {
		revByCommit[r.CommitID] = r
	}
	for _, r := range p.Revisions {
		revByCommit[r.CommitID] = r
	}
	return revByCommit
}

func (a *App) appendCompareQuickItems(p *ProjectUIState, b *comparePickerBuilder) {
	quickGroup := a.tr.T("compare.picker_group.quick")
	wcTitle := "@ (Working Copy)"
	var wcDesc, wcShortcut string
	wcKeywords := []string{"@", "working", "copy"}
	if p.WorkingCopy != nil {
		wc := p.WorkingCopy
		wcTitle = fmt.Sprintf("@ — %s (Working Copy)", wc.DisplayChangeID())
		wcDesc = wc.Summary()
		wcShortcut = wc.DisplayChangeID()
		wcKeywords = append(wcKeywords, wc.ChangeID, wc.DisplayChangeID(), wc.CommitID, wc.ShortCommitID(), wc.Description)
	}
	b.add(command.Item{
		ID:          "sym:@",
		Title:       wcTitle,
		Description: wcDesc,
		Group:       quickGroup,
		Shortcut:    wcShortcut,
		Icon:        icons.GitBranch(),
		Keywords:    wcKeywords,
	}, "@")

	if p.WorkingCopy == nil {
		return
	}
	parentTitle := "@- (Parent of @)"
	var parentDesc, parentShortcut string
	parentKeywords := []string{"@-", "parent"}
	if parent := p.findRevisionByExpr("@-"); parent != nil {
		parentTitle = fmt.Sprintf("@- — %s (Parent of @)", parent.DisplayChangeID())
		parentDesc = parent.Summary()
		parentShortcut = parent.DisplayChangeID()
		parentKeywords = append(parentKeywords, parent.ChangeID, parent.DisplayChangeID(), parent.CommitID, parent.ShortCommitID(), parent.Description)
	}
	b.add(command.Item{
		ID:          "sym:@-",
		Title:       parentTitle,
		Description: parentDesc,
		Group:       quickGroup,
		Shortcut:    parentShortcut,
		Icon:        icons.GitBranch(),
		Keywords:    parentKeywords,
	}, "@-")
}

func (a *App) appendCompareBookmarkItems(p *ProjectUIState, b *comparePickerBuilder) {
	bmGroup := a.tr.T("compare.picker_group.bookmarks")
	appendOne := func(bm jj.Bookmark, icon *ui.SVG) {
		if !bm.Present && bm.TargetCommitID == "" {
			return
		}
		full := bm.FullName()
		targetExpr := bm.TargetCommitID
		if targetExpr == "" {
			targetExpr = full
		}
		var desc, shortcut string
		keywords := []string{bm.Name, full, bm.Remote, bm.TargetCommitID}
		if rev, ok := b.lookupRev(bm.TargetCommitID); ok {
			shortcut = rev.DisplayChangeID()
			desc = rev.Summary()
			keywords = append(keywords, rev.ChangeID, rev.DisplayChangeID(), rev.ShortCommitID(), rev.Description)
		}
		b.add(command.Item{
			ID:          "bm:" + full,
			Title:       full,
			Description: desc,
			Group:       bmGroup,
			Shortcut:    shortcut,
			Icon:        icon,
			Keywords:    keywords,
		}, targetExpr)
	}
	for _, bm := range p.localBookmarks() {
		appendOne(bm, icons.Bookmark())
	}
	for _, bm := range p.visibleRemoteBookmarks(a.cfg.HideGitTrackingRefs) {
		appendOne(bm, icons.Globe())
	}
}

func (a *App) appendCompareTagItems(p *ProjectUIState, b *comparePickerBuilder) {
	tagGroup := a.tr.T("compare.picker_group.tags")
	for _, tg := range p.visibleTags(a.cfg.HideGitTrackingRefs) {
		if !tg.Present && tg.TargetCommitID == "" {
			continue
		}
		full := tg.FullName()
		targetExpr := tg.TargetCommitID
		if targetExpr == "" {
			targetExpr = tg.Name
		}
		var desc, shortcut string
		keywords := []string{tg.Name, full, tg.TargetCommitID}
		if rev, ok := b.lookupRev(tg.TargetCommitID); ok {
			shortcut = rev.DisplayChangeID()
			desc = rev.Summary()
			keywords = append(keywords, rev.ChangeID, rev.DisplayChangeID(), rev.ShortCommitID(), rev.Description)
		}
		b.add(command.Item{
			ID:          "tag:" + full,
			Title:       full,
			Description: desc,
			Group:       tagGroup,
			Shortcut:    shortcut,
			Icon:        icons.Tag(),
			Keywords:    keywords,
		}, targetExpr)
	}
}

func (a *App) appendCompareRevisionItems(p *ProjectUIState, b *comparePickerBuilder) {
	revs := p.CompareAllRevs
	if len(revs) == 0 {
		revs = p.Revisions
	}
	revGroup := a.tr.Tf("compare.picker_group.revisions", len(revs))
	for _, rev := range revs {
		summary := rev.Summary()
		if summary == "" {
			if rev.Root {
				summary = "(root)"
			} else {
				summary = a.tr.T("log.no_description")
			}
		}
		var descParts []string
		for _, bm := range rev.LocalBookmarks {
			descParts = append(descParts, bm)
		}
		for _, rbm := range rev.RemoteBookmarks {
			if a.cfg.HideGitTrackingRefs && isGitTrackingRef(rbm) {
				continue
			}
			descParts = append(descParts, rbm)
		}
		for _, tg := range rev.Tags {
			if a.cfg.HideGitTrackingRefs && isGitTrackingRef(tg) {
				continue
			}
			descParts = append(descParts, tg)
		}
		if rev.AuthorName != "" {
			descParts = append(descParts, rev.AuthorName)
		} else if rev.AuthorEmail != "" {
			descParts = append(descParts, rev.AuthorEmail)
		}
		if t := query.ShortTime(rev.AuthorTime); t != "" {
			descParts = append(descParts, t)
		}

		icon := icons.GitBranch()
		if rev.Immutable || rev.Root {
			icon = icons.Lock()
		}
		keywords := make([]string, 0, 8+len(rev.LocalBookmarks)+len(rev.RemoteBookmarks)+len(rev.Tags))
		keywords = append(keywords, rev.ChangeID, rev.DisplayChangeID(), rev.CommitID, rev.ShortCommitID(), rev.Description, rev.AuthorName, rev.AuthorEmail)
		keywords = append(keywords, rev.LocalBookmarks...)
		keywords = append(keywords, rev.RemoteBookmarks...)
		keywords = append(keywords, rev.Tags...)

		b.add(command.Item{
			ID:          "rev:" + rev.CommitID,
			Title:       fmt.Sprintf("%s  %s", rev.DisplayChangeID(), summary),
			Description: strings.Join(descParts, " · "),
			Group:       revGroup,
			Shortcut:    rev.DisplayChangeID(),
			Icon:        icon,
			Keywords:    keywords,
		}, rev.CommitID)
	}
}

func formatCompareInput(revExpr string, meta *jj.Revision) string {
	revExpr = strings.TrimSpace(revExpr)
	if meta != nil && (revExpr == meta.CommitID || (len(revExpr) >= 12 && strings.HasPrefix(meta.CommitID, revExpr))) {
		if cid := meta.DisplayChangeID(); cid != "" {
			return cid
		}
	}
	return revExpr
}

func resolveCompareSubmitExpr(input, currentRev string, meta *jj.Revision) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return ""
	}
	if meta != nil && currentRev != "" && input == meta.DisplayChangeID() {
		return currentRev
	}
	return input
}
