package uiapp

import (
	"context"
	"slices"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/jj"
	uquery "jjgo/internal/uiapp/query"
	"jjgo/internal/uikit"
)

const historyLimit = 200

func (a *App) fileHistoryMenu(m *ui.Menu, p *ProjectUIState, commitID, path string) {
	disabled := p.OpID == "" || commitID == ""
	m.Item(a.tr.T("history.file")).Disabled(disabled).OnClick(func() {
		a.openFileHistory(p, commitID, path, false)
	})
	m.Item(a.tr.T("history.blame")).Disabled(disabled).OnClick(func() {
		a.openFileHistory(p, commitID, path, true)
	})
}

type historyQuery struct {
	opID     string
	commitID string
	filePath string
}

type historyDialogState struct {
	open                bool
	project             *ProjectUIState
	query               historyQuery
	ctx                 context.Context
	cancel              context.CancelFunc
	loading             bool
	err                 error
	rows                []jj.EvolutionEntry
	rowPaths            map[string]string
	limit               int
	hasMore             bool
	row                 int
	blame               bool
	base                string
	detail              *historyDetail
	openSig             *ui.Signal[bool]
	selectedCommitIDSig *ui.Signal[string]
	baseSig             *ui.Signal[string]
	revSig              *ui.Signal[uint64]
	detailRevSig        *ui.Signal[uint64]
}

type historyDetail struct {
	cancel        context.CancelFunc
	commitID      string
	loading       bool
	err           error
	patch         jj.DiffResult
	patches       []editor.FilePatch
	patchIndex    int
	patchIndexSig *ui.Signal[int]
	diff          editor.DiffState
	attribution   jj.FileAttribution
}

func (s *historyDialogState) ensureSignals() {
	ensureSignal(&s.openSig, s.open)
	ensureSignal(&s.selectedCommitIDSig, "")
	ensureSignal(&s.baseSig, s.base)
	ensureSignal(&s.revSig, 0)
	ensureSignal(&s.detailRevSig, 0)
}

func (a *App) openFileHistory(p *ProjectUIState, commitID, path string, blame bool) {
	if path != "" {
		a.openHistoryDialog(p, commitID, path, blame)
	}
}

func (a *App) openHistoryDialog(p *ProjectUIState, commitID, filePath string, blame bool) {
	if a.isProjectClosed(p) || p.Project == nil || p.OpID == "" || commitID == "" {
		return
	}
	a.closeHistoryDialog()
	s := &a.historyDlg
	s.ensureSignals()
	openSig, selSig, baseSig, revSig, detailRevSig := s.openSig, s.selectedCommitIDSig, s.baseSig, s.revSig, s.detailRevSig
	ctx, cancel := context.WithCancel(p.bgContext())
	query := historyQuery{opID: p.OpID, commitID: commitID, filePath: filePath}
	a.historyDlg = historyDialogState{
		open:                true,
		project:             p,
		query:               query,
		ctx:                 ctx,
		cancel:              cancel,
		loading:             true,
		limit:               historyLimit,
		rowPaths:            make(map[string]string),
		row:                 -1,
		blame:               blame,
		openSig:             openSig,
		selectedCommitIDSig: selSig,
		baseSig:             baseSig,
		revSig:              revSig,
		detailRevSig:        detailRevSig,
	}
	selSig.Set("")
	baseSig.Set("")
	revSig.Set(revSig.Peek() + 1)
	detailRevSig.Set(detailRevSig.Peek() + 1)
	openSig.Set(true)
	a.reloadHistoryEntries(true)
	if blame {
		a.loadHistoryDetail()
	}
}

func (a *App) reloadHistoryEntries(initial bool) {
	s := &a.historyDlg
	if !s.open || s.ctx == nil || s.project == nil || s.project.Project == nil {
		return
	}
	ctx := s.ctx
	query := s.query
	p := s.project
	limit := s.limit
	if limit <= 0 {
		limit = historyLimit
	}
	prevCommit := ""
	if s.row >= 0 && s.row < len(s.rows) {
		prevCommit = s.rows[s.row].CommitID
	} else if s.detail != nil {
		prevCommit = s.detail.commitID
	}
	s.loading = true
	s.err = nil
	bumpSignal(&s.revSig)
	client := p.Project.Client
	a.goBG(func() {
		var rows []jj.EvolutionEntry
		var rowPaths map[string]string
		var err error
		if query.filePath == "" {
			rows, err = client.Evolution(ctx, query.opID, query.commitID, limit+1)
		} else {
			var entries []jj.FileHistoryEntry
			entries, err = client.FileHistoryWithRenames(ctx, query.opID, query.commitID, query.filePath, limit+1)
			rowPaths = make(map[string]string, len(entries))
			for _, entry := range entries {
				rows = append(rows, jj.EvolutionEntry{Revision: entry.Revision, Time: uquery.ShortTime(entry.AuthorTime)})
				rowPaths[entry.CommitID] = entry.Path
			}
		}
		hasMore := len(rows) > limit
		if hasMore {
			rows = rows[:limit]
		}
		a.postUI(func() {
			state := &a.historyDlg
			if state.ctx != ctx || !state.open || a.isProjectClosed(p) {
				return
			}
			state.loading, state.rows, state.rowPaths, state.hasMore, state.err = false, rows, rowPaths, hasMore, err
			if prevCommit != "" {
				state.row = slices.IndexFunc(rows, func(row jj.EvolutionEntry) bool {
					return row.CommitID == prevCommit
				})
			}
			if initial && state.row < 0 && len(rows) != 0 && !state.blame {
				state.row = 0
				state.selectedCommitIDSig.Set(rows[0].CommitID)
				a.selectHistoryRevision()
			} else if initial && state.row < 0 && state.detail != nil && state.blame {
				state.row = slices.IndexFunc(rows, func(row jj.EvolutionEntry) bool {
					return row.CommitID == state.detail.commitID
				})
				if state.row >= 0 {
					state.selectedCommitIDSig.Set(rows[state.row].CommitID)
				}
			} else if state.row >= 0 && state.row < len(rows) {
				state.selectedCommitIDSig.Set(rows[state.row].CommitID)
			}
			bumpSignal(&state.revSig)
		})
	})
}

func (a *App) closeHistoryForProject(p *ProjectUIState) {
	if a.historyDlg.project == p {
		a.closeHistoryDialog()
	}
}

func (a *App) closeHistoryDialog() {
	s := &a.historyDlg
	s.ensureSignals()
	openSig, selSig, baseSig, revSig, detailRevSig := s.openSig, s.selectedCommitIDSig, s.baseSig, s.revSig, s.detailRevSig
	if s.cancel != nil {
		s.cancel()
	}
	a.historyDlg = historyDialogState{
		openSig:             openSig,
		selectedCommitIDSig: selSig,
		baseSig:             baseSig,
		revSig:              revSig,
		detailRevSig:        detailRevSig,
	}
	openSig.Set(false)
	selSig.Set("")
	baseSig.Set("")
	revSig.Set(revSig.Peek() + 1)
	detailRevSig.Set(detailRevSig.Peek() + 1)
}

func (a *App) selectHistoryRevision() {
	s := &a.historyDlg
	s.base = ""
	if s.row >= 0 && s.row < len(s.rows) && len(s.rows[s.row].Predecessors) > 0 {
		s.base = s.rows[s.row].Predecessors[0]
	}
	if s.baseSig != nil {
		s.baseSig.Set(s.base)
	}
	a.loadHistoryDetail()
}

func (a *App) loadHistoryDetail() {
	s := &a.historyDlg
	if !s.open || s.ctx == nil {
		return
	}
	if s.detail != nil {
		s.detail.cancel()
	}
	ctx, cancel := context.WithCancel(s.ctx)
	query, p, blame, base := s.query, s.project, s.blame, s.base
	if s.row >= 0 && s.row < len(s.rows) {
		query.commitID = s.rows[s.row].CommitID
		if hp := s.rowPaths[query.commitID]; hp != "" {
			query.filePath = hp
		}
	}
	detail := &historyDetail{cancel: cancel, commitID: query.commitID, patchIndexSig: ui.NewSignal(0)}
	s.detail = detail
	if query.filePath == "" && base == "" {
		bumpSignal(&s.detailRevSig)
		return
	}
	detail.loading = true
	bumpSignal(&s.detailRevSig)
	client, limit := p.Project.Client, a.cfg.MaxPreviewBytes
	a.goBG(func() {
		var patch jj.DiffResult
		var patches []editor.FilePatch
		var attribution jj.FileAttribution
		var err error
		switch {
		case blame:
			attribution, err = client.AnnotatedFile(ctx, query.opID, query.commitID, query.filePath, limit)
		case base != "":
			patch, err = client.Interdiff(ctx, query.opID, base, query.commitID, limit)
		default:
			patch, err = client.DiffSingleFileGit(ctx, query.opID, query.commitID, query.filePath, limit)
		}
		if err == nil && patch.Patch != "" {
			patches, err = editor.ParsePatch(patch.Patch)
		}
		a.postUI(func() {
			if a.historyDlg.detail != detail || !a.historyDlg.open || a.isProjectClosed(p) {
				return
			}
			detail.loading, detail.err = false, err
			detail.patch, detail.patches, detail.attribution = patch, patches, attribution
			if len(patches) != 0 {
				detail.diff.SetPatch(patches[0])
			}
			bumpSignal(&a.historyDlg.detailRevSig)
		})
	})
}

func (a *App) renderHistoryDialog() {
	c := ui.Current()
	s := &a.historyDlg
	s.ensureSignals()
	ui.Watch(s.openSig.Get, func(open, prev bool) {
		s.open = open
		if prev && !open && s.cancel != nil {
			a.closeHistoryDialog()
		}
	})

	uikit.Dialog(s.openSig, uikit.DialogOptions{Label: a.tr.T("history.evolution")}, func(panel ui.Element) {
		panel.Key("history-dialog").Style(style.Width(960), style.Height(610))
		mono := func() string { return a.currentTheme().MonoFont.Family }

		title := func() string {
			_ = s.revSig.Get()
			if s.query.filePath != "" {
				return a.tr.T("history.file")
			}
			return a.tr.T("history.evolution")
		}
		panel.Label(title)
		ui.Row().Key("history-header").Style(
			style.Width(style.Fill),
			style.Align(style.Center),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(2)) }),
		).Children(func() {
			uikit.Text(title).Style(style.FontWeight(style.Bold), style.FontSize(16), style.NoShrink(true))
			uikit.Text(func() string {
				_ = s.revSig.Get()
				if s.query.filePath != "" {
					return s.query.filePath
				}
				return historyChangeLabel(s, s.query.commitID)
			}).Style(style.Font(mono), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
			uikit.Button(a.tr.T("dialog.close"), uikit.ButtonSecondary).Key("history-close").OnClick(a.closeHistoryDialog)
		})

		ui.Row().Key("history-body").Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.MinHeight(0),
			style.Dynamic(func() style.Attr { return style.Gap(c.Theme().Space(2)) }),
		).Children(func() {
			ui.Column().Key("history-entries").Style(
				style.Width(280),
				style.MinHeight(0),
				style.Height(style.Fill),
				style.Background(style.Palette.Surface),
				style.BorderWidth(1),
				style.BorderColor(style.Palette.Border),
				style.Overflow(style.Clip),
				style.Dynamic(func() style.Attr { return style.Radius(c.Theme().Radius) }),
			).Children(func() {
				a.renderHistoryEntries(s)
			})
			ui.Column().Key("history-detail").Style(
				style.Grow(1),
				style.Height(style.Fill),
				style.MinWidth(0),
				style.MinHeight(0),
				style.Background(style.Palette.Surface),
				style.BorderWidth(1),
				style.BorderColor(style.Palette.Border),
				style.Overflow(style.Clip),
				style.Dynamic(func() style.Attr {
					t := c.Theme()
					return style.Of(style.Gap(t.Space(1)), style.Radius(t.Radius))
				}),
			).Children(func() {
				a.renderHistoryDetail(s)
			})
		})
	})
}

func (a *App) renderHistoryEntries(s *historyDialogState) {
	c := ui.Current()
	mono := func() string { return a.currentTheme().MonoFont.Family }

	ui.DynamicOn(s.revSig.Get, func(_ uint64) {
		switch {
		case s.loading:
			uikit.Text(a.tr.T("status.loading")).Style(
				style.TextColor(style.Palette.TextMuted),
				style.Dynamic(func() style.Attr { return style.Padding(c.Theme().Space(2)) }),
			)
			return
		case s.err != nil:
			uikit.Text(s.err.Error()).Style(
				style.TextColor(style.Palette.Danger),
				style.Dynamic(func() style.Attr { return style.Padding(c.Theme().Space(2)) }),
			)
			return
		case len(s.rows) == 0:
			uikit.Text(a.tr.T("history.none")).Style(
				style.TextColor(style.Palette.TextMuted),
				style.Dynamic(func() style.Attr { return style.Padding(c.Theme().Space(2)) }),
			)
			return
		}
		if s.hasMore {
			uikit.Text(a.tr.TfCount("history.limited", len(s.rows))).Style(
				style.TextColor(style.Palette.TextMuted),
				style.Dynamic(func() style.Attr {
					t := c.Theme()
					return style.Padding(t.Space(1), t.Space(2))
				}),
			)
		}
		rows := slices.Clone(s.rows)
		list := ui.List(rows, func(e jj.EvolutionEntry) string { return e.CommitID }, func(entry jj.EvolutionEntry, _ ui.ListRow) {
			summary := entry.Summary()
			if summary == "" {
				summary = a.tr.T("log.no_description")
			}
			meta := historyMetadata(entry)
			if s.query.filePath != "" {
				if hp := s.rowPaths[entry.CommitID]; hp != "" && hp != s.query.filePath {
					if meta != "" {
						meta += " · " + hp
					} else {
						meta = hp
					}
				}
			}
			ui.Column().Style(
				style.Width(style.Fill),
				style.Dynamic(func() style.Attr {
					t := c.Theme()
					return style.Of(style.Padding(t.Space(0.5), t.Space(1)), style.Gap(t.Space(0.3)))
				}),
			).Children(func() {
				uikit.Text(summary).Style(style.FontWeight(style.Bold), style.SingleLine(true), style.Ellipsis("…")).Tooltip(summary)
				uikit.Text(entry.DisplayChangeID()+"  "+entry.Time).Style(style.Font(mono), style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
				uikit.Text(meta).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
			})
		}).Select(s.selectedCommitIDSig).RowHeight(60).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
		list.Key("history-revisions")

		ui.Watch(s.selectedCommitIDSig.Get, func(cid, _ string) {
			if !s.open || cid == "" {
				return
			}
			idx := slices.IndexFunc(s.rows, func(e jj.EvolutionEntry) bool { return e.CommitID == cid })
			if idx >= 0 && idx != s.row {
				s.row = idx
				a.selectHistoryRevision()
			}
		})

		if s.hasMore {
			ui.Row().Key("history-load-more-wrap").Style(
				style.Width(style.Fill),
				style.Justify(style.Center),
				style.Dynamic(func() style.Attr { return style.Padding(c.Theme().Space(1)) }),
			).Children(func() {
				uikit.Button(a.tr.Tf("history.load_more", historyLimit), uikit.ButtonOutline).
					Key("history-load-more").
					Disabled(s.loading).
					OnClick(func() {
						s.limit += historyLimit
						a.reloadHistoryEntries(false)
					})
			})
		}
	})
}

func historyMetadata(entry jj.EvolutionEntry) string {
	if entry.Operation != "" {
		return entry.Operation
	}
	if entry.AuthorName != "" {
		return entry.AuthorName
	}
	return entry.AuthorEmail
}

func (a *App) renderHistoryDetail(s *historyDialogState) {
	c := ui.Current()
	mono := func() string { return a.currentTheme().MonoFont.Family }

	ui.DynamicOn(s.detailRevSig.Get, func(_ uint64) {
		d := s.detail
		if s.query.filePath != "" && (s.row >= 0 || s.blame) {
			ui.Row().Key("history-file-modes").Style(
				style.Width(style.Fill),
				style.Align(style.Center),
				style.Dynamic(func() style.Attr {
					pad := c.Theme().Space(1)
					return style.Of(style.Padding(pad), style.Gap(pad))
				}),
			).Children(func() {
				uikit.Button(a.tr.T("history.diff"), uikit.ButtonOutline).Key("history-diff-mode").
					Disabled(!s.blame).OnClick(func() { s.blame = false; a.loadHistoryDetail() })
				uikit.Button(a.tr.T("history.blame"), uikit.ButtonOutline).Key("history-blame-mode").
					Disabled(s.blame).OnClick(func() { s.blame = true; a.loadHistoryDetail() })
				if d != nil {
					uikit.Text(historyChangeLabel(s, d.commitID)).Style(style.Font(mono), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
				}
			})
		} else if s.row >= 0 && s.row < len(s.rows) && (s.base != "" || len(s.rows) > 1) {
			a.renderHistoryPredecessor(s)
		}
		if d == nil {
			return
		}
		pad2 := style.Dynamic(func() style.Attr { return style.Padding(c.Theme().Space(2)) })
		switch {
		case d.loading:
			uikit.Text(a.tr.T("status.loading")).Style(style.TextColor(style.Palette.TextMuted), pad2)
		case d.err != nil:
			ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), pad2).Children(func() {
				uikit.Text(d.err.Error()).Style(style.TextColor(style.Palette.Danger))
			})
		case s.blame:
			a.renderHistoryAttribution(d)
		case s.query.filePath == "" && s.base == "":
			uikit.Text(a.tr.T("history.first_version")).Style(style.TextColor(style.Palette.TextMuted), pad2)
		case d.patch.Truncated:
			uikit.Text(a.tr.T("history.too_large")).Style(style.TextColor(style.Palette.TextMuted), pad2)
		case len(d.patches) == 0:
			uikit.Text(a.tr.T("diff.empty_patch")).Style(style.TextColor(style.Palette.TextMuted), pad2)
		default:
			a.renderHistoryPatch(d)
		}
	})
}

func (a *App) renderHistoryPredecessor(s *historyDialogState) {
	c := ui.Current()
	mono := func() string { return a.currentTheme().MonoFont.Family }
	if s.row < 0 || s.row >= len(s.rows) {
		return
	}
	cur := s.rows[s.row]
	seen := make(map[string]bool)
	var options []string
	for _, pred := range cur.Predecessors {
		if pred != "" && pred != cur.CommitID && !seen[pred] {
			seen[pred] = true
			options = append(options, pred)
		}
	}
	for _, entry := range s.rows {
		if entry.CommitID != "" && entry.CommitID != cur.CommitID && !seen[entry.CommitID] {
			seen[entry.CommitID] = true
			options = append(options, entry.CommitID)
		}
	}
	if len(options) == 0 {
		return
	}
	ui.Row().Key("history-predecessor").Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Dynamic(func() style.Attr {
			pad := c.Theme().Space(1)
			return style.Of(style.Padding(pad), style.Gap(pad))
		}),
	).Children(func() {
		uikit.Text(a.tr.T("history.predecessor")).Style(style.TextColor(style.Palette.TextMuted))
		if len(options) == 1 {
			if s.base == "" {
				uikit.Button(historyChangeLabel(s, options[0]), uikit.ButtonOutline).Key("history-select-single").
					OnClick(func() {
						s.base = options[0]
						s.baseSig.Set(options[0])
						a.loadHistoryDetail()
					})
				return
			}
			uikit.Text(historyChangeLabel(s, s.base)).Style(style.Font(mono))
			return
		}
		pickerTrigger, picker := uikit.Select(s.baseSig)
		pickerTrigger.Key("history-predecessor-select").Children(func() {
			uikit.Text(func() string {
				b := s.baseSig.Get()
				if b != "" {
					return historyChangeLabel(s, b)
				}
				return a.tr.T("history.select_target")
			}).Style(style.Font(mono))
		})
		picker.Popup(func(_ ui.Element) {
			for _, candidate := range options {
				candidate := candidate
				label := historyChangeLabel(s, candidate)
				if slices.Contains(cur.Predecessors, candidate) {
					label += " (" + a.tr.T("history.direct_pred") + ")"
				}
				picker.Item(candidate).Children(func() {
					uikit.Text(label).Style(style.Font(mono))
				})
			}
		})
		ui.Watch(s.baseSig.Get, func(b, _ string) {
			if b != s.base {
				s.base = b
				a.loadHistoryDetail()
			}
		})
	})
}

func (a *App) renderHistoryPatch(d *historyDetail) {
	c := ui.Current()
	pad2 := style.Dynamic(func() style.Attr { return style.Padding(c.Theme().Space(2)) })
	idxSig := ensureSignal(&d.patchIndexSig, d.patchIndex)
	if len(d.patches) > 1 {
		pickerTrigger, picker := uikit.Select(idxSig)
		pickerTrigger.Key("history-patch-select").Style(style.Width(style.Fill)).Children(func() {
			uikit.Text(func() string {
				idx := idxSig.Get()
				if idx < 0 || idx >= len(d.patches) {
					idx = 0
				}
				return a.historyPatchLabel(d.patches[idx])
			}).Style(style.SingleLine(true), style.Ellipsis("…"))
		})
		picker.Popup(func(_ ui.Element) {
			for i, option := range d.patches {
				i := i
				option := option
				picker.Item(i).Children(func() {
					uikit.Text(a.historyPatchLabel(option)).Style(style.SingleLine(true), style.Ellipsis("…"))
				})
			}
		})
		ui.Watch(idxSig.Get, func(idx, _ int) {
			if idx >= 0 && idx < len(d.patches) && idx != d.patchIndex {
				d.patchIndex = idx
				d.diff.SetPatch(d.patches[idx])
				d.diff.Refresh()
			}
		})
	}
	ui.DynamicOn(idxSig.Get, func(idx int) {
		if idx < 0 || idx >= len(d.patches) {
			idx = 0
		}
		patch := d.patches[idx]
		switch {
		case patch.Binary:
			uikit.Text(a.tr.T("diff.binary_notice")).Style(style.TextColor(style.Palette.TextMuted), pad2)
		case len(patch.Hunks) == 0:
			uikit.Text(a.historyPatchLabel(patch)).Style(style.TextColor(style.Palette.TextMuted), pad2)
		default:
			d.diff.Layout = editor.DiffUnified
			ui.Watch(c.Theme, func(_, _ *ui.Theme) {
				curTheme := a.currentTheme()
				d.diff.Theme = curTheme.Editor
				d.diff.Font = curTheme.MonoFont
				d.diff.Refresh()
			})
			editor.DiffView(&d.diff).Key("history-patch").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
		}
	})
}

func (a *App) historyPatchLabel(patch editor.FilePatch) string {
	if patch.NewName == "JJ-COMMIT-DESCRIPTION" {
		return a.tr.T("history.description")
	}
	if patch.OldName != "" && patch.NewName != "" && patch.OldName != patch.NewName {
		return patch.OldName + " → " + patch.NewName
	}
	if patch.NewName != "" {
		return patch.NewName
	}
	return patch.OldName
}

func (a *App) renderHistoryAttribution(d *historyDetail) {
	c := ui.Current()
	mono := func() string { return a.currentTheme().MonoFont.Family }
	data := d.attribution
	message := ""
	switch {
	case data.Missing:
		message = "history.file_missing"
	case data.Binary:
		message = "diff.binary_notice"
	case data.Truncated:
		message = "history.too_large"
	case len(data.Lines) == 0:
		message = "history.no_lines"
	}
	if message != "" {
		uikit.Text(a.tr.T(message)).Style(
			style.TextColor(style.Palette.TextMuted),
			style.Dynamic(func() style.Attr { return style.Padding(c.Theme().Space(2)) }),
		)
		return
	}
	columns := []ui.TableColumn{
		{ID: "line", Title: a.tr.T("history.line"), Width: 54, MinWidth: 40},
		{ID: "change", Title: a.tr.T("log.col.change"), Width: 80, MinWidth: 50},
		{ID: "author", Title: a.tr.T("log.col.author"), Width: 94, MinWidth: 60},
		{ID: "time", Title: a.tr.T("log.col.time"), Width: 118, MinWidth: 80},
		{ID: "text", Title: a.tr.T("history.content")},
	}
	tbl := ui.Table(data.Lines, func(line jj.AttributedLine) int { return line.Line }, columns, func(line jj.AttributedLine, col int) {
		value := ""
		switch col {
		case 0:
			value = strconv.Itoa(line.Line)
		case 1:
			value = line.ChangeID
		case 2:
			value = line.DisplayAuthor()
		case 3:
			value = line.Time
		case 4:
			value = line.Text
		}
		if col == 1 && (line.ChangeID != "" || line.CommitID != "") {
			proj := a.historyDlg.project
			commitID, changeID := line.CommitID, line.ChangeID
			ui.Box().Key("attr-chg").Style(style.Width(style.Fill), style.Cursor(style.CursorPointer)).Tooltip(value).OnClick(func() {
				a.closeHistoryDialog()
				a.jumpToRevisionByID(proj, commitID, changeID)
			}).Children(func() {
				uikit.Text(value).Style(style.Font(mono), style.TextColor(func() style.Color { return a.currentTheme().SelectedAccent }), style.SingleLine(true), style.Ellipsis("…"))
			})
			return
		}
		uikit.Text(value).Style(style.Font(mono), style.SingleLine(true), style.Ellipsis("…")).Tooltip(value)
	}).RowHeight(24).Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0))
	tbl.Key("history-attribution")
}

func historyChangeLabel(s *historyDialogState, commitID string) string {
	for _, entry := range s.rows {
		if entry.CommitID == commitID {
			return entry.DisplayChangeID()
		}
		for i, predecessor := range entry.Predecessors {
			if predecessor == commitID && i < len(entry.PredecessorChangeIDs) {
				id := entry.PredecessorChangeIDs[i]
				if len(id) > 8 {
					id = id[:8]
				}
				return id
			}
		}
	}
	if s.project != nil {
		if rev := s.project.findRevisionByCommitID(commitID); rev != nil {
			return rev.DisplayChangeID()
		}
	}
	return ""
}
