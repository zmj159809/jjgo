package uiapp

import (
	"context"
	"slices"
	"strconv"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/oneo-me/onevra/source/components"
	"jjgo/internal/jj"
	uquery "jjgo/internal/uiapp/query"
)

const historyLimit = 200

func (a *App) fileHistoryMenu(m *ui.Menu, p *ProjectUIState, commitID, path string) {
	disabled := p.OpID == "" || commitID == ""
	if m.Item(a.tr.T("history.file")).Disabled(disabled).Chosen() {
		a.openFileHistory(p, commitID, path, false)
	}
	if m.Item(a.tr.T("history.blame")).Disabled(disabled).Chosen() {
		a.openFileHistory(p, commitID, path, true)
	}
}

type historyQuery struct {
	opID     string
	commitID string
	filePath string
}

type historyDialogState struct {
	open     bool
	project  *ProjectUIState
	query    historyQuery
	ctx      context.Context
	cancel   context.CancelFunc
	loading  bool
	err      error
	rows     []jj.EvolutionEntry
	rowPaths map[string]string
	limit    int
	hasMore  bool
	list     ui.ListState
	row      int
	blame    bool
	base     string
	detail   *historyDetail
}

type historyDetail struct {
	cancel      context.CancelFunc
	commitID    string
	loading     bool
	err         error
	patch       jj.DiffResult
	patches     []editor.FilePatch
	patchIndex  int
	diff        editor.DiffState
	attribution jj.FileAttribution
	lines       ui.ListState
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
	ctx, cancel := context.WithCancel(p.bgContext())
	query := historyQuery{opID: p.OpID, commitID: commitID, filePath: filePath}
	a.historyDlg = historyDialogState{
		open:     true,
		project:  p,
		query:    query,
		ctx:      ctx,
		cancel:   cancel,
		loading:  true,
		limit:    historyLimit,
		rowPaths: make(map[string]string),
		row:      -1,
		blame:    blame,
	}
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
				a.selectHistoryRevision()
			} else if initial && state.row < 0 && state.detail != nil && state.blame {
				state.row = slices.IndexFunc(rows, func(row jj.EvolutionEntry) bool {
					return row.CommitID == state.detail.commitID
				})
			}
		})
	})
}

func (a *App) closeHistoryForProject(p *ProjectUIState) {
	if a.historyDlg.project == p {
		a.closeHistoryDialog()
	}
}

func (a *App) closeHistoryDialog() {
	if a.historyDlg.cancel != nil {
		a.historyDlg.cancel()
	}
	a.historyDlg = historyDialogState{}
}

func (a *App) selectHistoryRevision() {
	s := &a.historyDlg
	s.base = ""
	if s.row >= 0 && len(s.rows[s.row].Predecessors) > 0 {
		s.base = s.rows[s.row].Predecessors[0]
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
	detail := &historyDetail{cancel: cancel, commitID: query.commitID}
	s.detail = detail
	if query.filePath == "" && base == "" {
		return
	}
	detail.loading = true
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
		})
	})
}

func (a *App) renderHistoryDialog(c *ui.Context) {
	s := &a.historyDlg
	t := c.Theme()
	title := a.tr.T("history.evolution")
	if s.query.filePath != "" {
		title = a.tr.T("history.file")
	}
	components.Dialog(c.Key("history-dialog"), &s.open, components.DialogOptions{Label: title}, func(panel ui.Element) {
		panel.Width(960).Height(610)
		ui.Row(c.Key("history-header")).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			components.Text(c, title).Bold().FontSize(16).Shrink(0)
			target := s.query.filePath
			if target == "" {
				target = historyChangeLabel(s, s.query.commitID)
			}
			components.Text(c, target).Font(a.theme.MonoFont.Family).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			components.Button(c.Key("history-close"), a.tr.T("dialog.close"), components.ButtonSecondary).OnClick(func() {
				a.closeHistoryDialog()
			})
		})
		ui.Row(c.Key("history-body")).Fill().MinHeight(0).Gap(t.Space(2)).Children(func() {
			ui.Column(c.Key("history-entries")).Width(280).MinHeight(0).FillHeight().Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Clip().Children(func() {
				a.renderHistoryEntries(c, s)
			})
			ui.Column(c.Key("history-detail")).Grow(1).FillHeight().MinWidth(0).MinHeight(0).Gap(t.Space(1)).Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Clip().Children(func() {
				a.renderHistoryDetail(c, s)
			})
		})
	})
	if !s.open && s.cancel != nil {
		a.closeHistoryDialog()
	}
}

func (a *App) renderHistoryEntries(c *ui.Context, s *historyDialogState) {
	t := c.Theme()
	switch {
	case s.loading:
		components.Text(c, a.tr.T("status.loading")).TextColor(t.TextMuted).Padding(t.Space(2))
		return
	case s.err != nil:
		components.Text(c, s.err.Error()).TextColor(t.Danger).Padding(t.Space(2))
		return
	case len(s.rows) == 0:
		components.Text(c, a.tr.T("history.none")).TextColor(t.TextMuted).Padding(t.Space(2))
		return
	}
	count := len(s.rows)
	if s.hasMore {
		components.Text(c, a.tr.Tf("history.limited", count)).TextColor(t.TextMuted).Padding(t.Space(1), t.Space(2))
	}
	s.list.Selected, s.list.RowHeight, s.list.SelectionColor = &s.row, 60, t.Selection
	list := ui.List(c.Key("history-revisions"), &s.list, count).FillWidth().Grow(1).MinHeight(0).
		ItemKey(func(i int) any { return s.rows[i].CommitID }).Rows(func(row ui.ListRow) {
		entry := s.rows[row.Index]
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
		ui.Column(c).FillWidth().Padding(t.Space(0.5), t.Space(1)).Gap(t.Space(0.3)).Children(func() {
			components.Text(c, summary).Bold().SingleLine().Ellipsis("…").Tooltip(summary)
			components.Text(c, entry.DisplayChangeID()+"  "+entry.Time).
				Font(a.theme.MonoFont.Family).FontSize(11).TextColor(t.TextMuted).SingleLine()
			components.Text(c, meta).FontSize(11).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
		})
	})
	list.OnChange(func() {
		if s.open && s.row >= 0 && s.row < count {
			a.selectHistoryRevision()
		}
	})
	if s.hasMore {
		ui.Row(c.Key("history-load-more-wrap")).FillWidth().Padding(t.Space(1)).Justify(ui.Center).Children(func() {
			components.Button(c.Key("history-load-more"), a.tr.Tf("history.load_more", historyLimit), components.ButtonOutline).
				Disabled(s.loading).OnClick(func() {
				s.limit += historyLimit
				a.reloadHistoryEntries(false)
			})
		})
	}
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

func (a *App) renderHistoryDetail(c *ui.Context, s *historyDialogState) {
	t := c.Theme()
	d := s.detail
	if s.query.filePath != "" && (s.row >= 0 || s.blame) {
		ui.Row(c.Key("history-file-modes")).FillWidth().Padding(t.Space(1)).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
			components.Button(c.Key("history-diff-mode"), a.tr.T("history.diff"), components.ButtonOutline).
				Disabled(!s.blame).OnClick(func() { s.blame = false; a.loadHistoryDetail() })
			components.Button(c.Key("history-blame-mode"), a.tr.T("history.blame"), components.ButtonOutline).
				Disabled(s.blame).OnClick(func() { s.blame = true; a.loadHistoryDetail() })
			if d != nil {
				components.Text(c, historyChangeLabel(s, d.commitID)).Font(a.theme.MonoFont.Family).TextColor(t.TextMuted).SingleLine()
			}
		})
	} else if s.row >= 0 && s.row < len(s.rows) && (s.base != "" || len(s.rows) > 1) {
		a.renderHistoryPredecessor(c, s)
	}
	if d == nil {
		return
	}
	switch {
	case d.loading:
		components.Text(c, a.tr.T("status.loading")).TextColor(t.TextMuted).Padding(t.Space(2))
	case d.err != nil:
		ui.Scroll(c).Fill().Padding(t.Space(2)).Children(func() {
			components.Text(c, d.err.Error()).TextColor(t.Danger)
		})
	case s.blame:
		a.renderHistoryAttribution(c, d)
	case s.query.filePath == "" && s.base == "":
		components.Text(c, a.tr.T("history.first_version")).TextColor(t.TextMuted).Padding(t.Space(2))
	case d.patch.Truncated:
		components.Text(c, a.tr.T("history.too_large")).TextColor(t.TextMuted).Padding(t.Space(2))
	case len(d.patches) == 0:
		components.Text(c, a.tr.T("diff.empty_patch")).TextColor(t.TextMuted).Padding(t.Space(2))
	default:
		a.renderHistoryPatch(c, d)
	}
}

func (a *App) renderHistoryPredecessor(c *ui.Context, s *historyDialogState) {
	if s.row < 0 || s.row >= len(s.rows) {
		return
	}
	t := c.Theme()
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
	ui.Row(c.Key("history-predecessor")).FillWidth().Padding(t.Space(1)).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
		components.Text(c, a.tr.T("history.predecessor")).TextColor(t.TextMuted)
		if len(options) == 1 {
			if s.base == "" {
				components.Button(c.Key("history-select-single"), historyChangeLabel(s, options[0]), components.ButtonOutline).
					OnClick(func() { s.base = options[0]; a.loadHistoryDetail() })
				return
			}
			components.Text(c, historyChangeLabel(s, s.base)).Font(a.theme.MonoFont.Family)
			return
		}
		picker := components.Select(c.Key("history-predecessor-select"), &s.base)
		triggerLabel := a.tr.T("history.select_target")
		if s.base != "" {
			triggerLabel = historyChangeLabel(s, s.base)
		}
		picker.Trigger.Children(func() {
			components.Text(c, triggerLabel).Font(a.theme.MonoFont.Family)
		})
		picker.Popup(func(_ ui.Element) {
			for _, candidate := range options {
				label := historyChangeLabel(s, candidate)
				if slices.Contains(cur.Predecessors, candidate) {
					label += " (" + a.tr.T("history.direct_pred") + ")"
				}
				picker.Item(candidate).Children(func() {
					components.Text(c, label).Font(a.theme.MonoFont.Family)
				})
			}
		})
		picker.Trigger.OnChange(func() { a.loadHistoryDetail() })
	})
}

func (a *App) renderHistoryPatch(c *ui.Context, d *historyDetail) {
	t := c.Theme()
	patch := d.patches[d.patchIndex]
	if len(d.patches) > 1 {
		picker := components.Select(c.Key("history-patch-select"), &d.patchIndex)
		picker.Trigger.FillWidth().Children(func() {
			components.Text(c, a.historyPatchLabel(patch)).SingleLine().Ellipsis("…")
		})
		picker.Popup(func(_ ui.Element) {
			for i, option := range d.patches {
				picker.Item(i).Children(func() {
					components.Text(c, a.historyPatchLabel(option)).SingleLine().Ellipsis("…")
				})
			}
		})
		picker.Trigger.OnChange(func() { d.diff.SetPatch(d.patches[d.patchIndex]) })
	}
	switch {
	case patch.Binary:
		components.Text(c, a.tr.T("diff.binary_notice")).TextColor(t.TextMuted).Padding(t.Space(2))
	case len(patch.Hunks) == 0:
		components.Text(c, a.historyPatchLabel(patch)).TextColor(t.TextMuted).Padding(t.Space(2))
	default:
		d.diff.Layout, d.diff.Theme, d.diff.Font = editor.DiffUnified, a.theme.Editor, a.theme.MonoFont
		editor.DiffView(c.Key("history-patch"), &d.diff).Fill().MinHeight(0)
	}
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

func (a *App) renderHistoryAttribution(c *ui.Context, d *historyDetail) {
	t := c.Theme()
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
		components.Text(c, a.tr.T(message)).TextColor(t.TextMuted).Padding(t.Space(2))
		return
	}
	d.lines.RowHeight = 24
	columns := []ui.TableColumn{
		{ID: "line", Title: a.tr.T("history.line"), Width: 54, MinWidth: 40},
		{ID: "change", Title: a.tr.T("log.col.change"), Width: 80, MinWidth: 50},
		{ID: "author", Title: a.tr.T("log.col.author"), Width: 94, MinWidth: 60},
		{ID: "time", Title: a.tr.T("log.col.time"), Width: 118, MinWidth: 80},
		{ID: "text", Title: a.tr.T("history.content")},
	}
	ui.Table(c.Key("history-attribution"), &d.lines, columns, len(data.Lines), func(row, col int) {
		line := data.Lines[row]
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
			ui.Box(c.Key("attr-chg")).FillWidth().Cursor(ui.CursorPointer).Tooltip(value).OnClick(func() {
				a.closeHistoryDialog()
				a.jumpToRevisionByID(proj, commitID, changeID)
			}).Children(func() {
				components.Text(c, value).Font(a.theme.MonoFont.Family).TextColor(a.theme.SelectedAccent).SingleLine().Ellipsis("…")
			})
			return
		}
		components.Text(c, value).Font(a.theme.MonoFont.Family).SingleLine().Ellipsis("…").Tooltip(value)
	}).Fill().MinHeight(0)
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
