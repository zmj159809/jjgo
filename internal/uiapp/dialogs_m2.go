package uiapp

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/theme"
)

type bookmarkDialogMode uint8

const (
	bookmarkModeCreate bookmarkDialogMode = iota
	bookmarkModeSet
	bookmarkModeRename
)

// BookmarkDialogState holds state for creating, moving, or renaming a bookmark.
type BookmarkDialogState struct {
	Open           bool
	ProjectID      string
	Mode           bookmarkDialogMode
	OldName        string
	Name           string
	TargetCommitID string
	TargetLabel    string
	AllowBackwards bool
}

// SquashDialogState holds state for jj squash.
type SquashDialogState struct {
	Open           bool
	ProjectID      string
	FromCommitID   string
	FromLabel      string
	IntoCommitID   string // "" means direct parent (-r)
	Paths          []string
	UseDestMessage bool
	Message        string
	KeepEmptied    bool
}

type splitFileItem struct {
	Path    string
	Checked bool
}

// SplitDialogState holds state for non-interactive file-based jj split.
type SplitDialogState struct {
	Open        bool
	ProjectID   string
	CommitID    string
	SourceLabel string
	Files       []splitFileItem
	Message     string
	Parallel    bool
}

// RebaseDialogState holds state for jj rebase.
type RebaseDialogState struct {
	Open            bool
	ProjectID       string
	TargetCommitID  string
	TargetLabel     string
	Mode            string // "revision", "source", "branch"
	DestMode        string // "onto", "after", "before"
	DestRev         string
	SkipEmptied     bool
	SimplifyParents bool
}

type pushBookmarkItem struct {
	Name    string
	Checked bool
}

// PushDialogState holds state for Push Preview (jj git push --dry-run / push).
type PushDialogState struct {
	Open                  bool
	ProjectID             string
	Remote                string
	Scope                 string // "tracked", "all", "bookmarks", "deleted"
	Bookmarks             []pushBookmarkItem
	AllowEmptyDescription bool
	AllowConflicts        bool
	AllowPrivate          bool
	SyncReviews           bool
	DryRunLoading         bool
	DryRunOut             string
	DryRunErr             string
	DryRunGen             uint64
}

// SettingsDialogState holds editable application preferences.
type SettingsDialogState struct {
	Open                bool
	ThemeID             string
	Locale              string
	BookmarkMode        string
	JJBinary            string
	LogLimitText        string
	RemoteTimeoutTxt    string
	ReviewGuardEnabled  bool
	ReviewGitRefEnabled bool
	SelfEmailAliases    string
}

func (a *App) openBookmarkCreateDialog(p *ProjectUIState, commitID string) {
	if p == nil {
		return
	}
	if commitID == "" && p.WorkingCopy != nil {
		commitID = p.WorkingCopy.CommitID
	}
	a.bookmarkDlg = BookmarkDialogState{
		Open:           true,
		ProjectID:      p.ID,
		Mode:           bookmarkModeCreate,
		TargetCommitID: commitID,
		TargetLabel:    p.revisionLabel(commitID),
	}
}

func (a *App) openBookmarkSetDialog(p *ProjectUIState, name, commitID string) {
	if p == nil {
		return
	}
	a.bookmarkDlg = BookmarkDialogState{
		Open:           true,
		ProjectID:      p.ID,
		Mode:           bookmarkModeSet,
		Name:           name,
		TargetCommitID: commitID,
		TargetLabel:    p.revisionLabel(commitID),
	}
}

func (a *App) openBookmarkRenameDialog(p *ProjectUIState, oldName string) {
	if p == nil {
		return
	}
	a.bookmarkDlg = BookmarkDialogState{
		Open:      true,
		ProjectID: p.ID,
		Mode:      bookmarkModeRename,
		OldName:   oldName,
		Name:      oldName,
	}
}

func (a *App) renderBookmarkDialog(c *ui.Context) {
	t := c.Theme()
	titleKey := "dialog.bookmark.create_title"
	switch a.bookmarkDlg.Mode {
	case bookmarkModeSet:
		titleKey = "dialog.bookmark.set_title"
	case bookmarkModeRename:
		titleKey = "dialog.bookmark.rename_title"
	}
	title := a.tr.T(titleKey)

	components.Dialog(c.Key("bookmark-dialog"), &a.bookmarkDlg.Open, components.DialogOptions{
		Label: title,
	}, func(_ ui.Element) {
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.Bookmark()).Size(16, 16).TextColor(a.theme.Bookmark)
			components.Text(c, title).Bold().FontSize(15)
		})

		if a.bookmarkDlg.Mode != bookmarkModeRename {
			components.Text(c, a.tr.T("dialog.bookmark.target_label")).FontSize(12).TextColor(t.TextMuted)
			components.Text(c, a.bookmarkDlg.TargetLabel).Font(a.theme.MonoFont.Family).SingleLine().Ellipsis("…")
		} else {
			components.Text(c, a.bookmarkDlg.OldName+" →").Font(a.theme.MonoFont.Family).TextColor(t.TextMuted)
		}

		components.Text(c, a.tr.T("dialog.bookmark.name_label")).FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Key("bm-dlg-name-wrap").FillWidth().Children(func() {
			components.TextBox(c, &a.bookmarkDlg.Name, components.TextBoxOptions{}).
				Placeholder(a.tr.T("dialog.bookmark.name_placeholder")).
				FillWidth().
				AutoFocus()
		})

		if a.bookmarkDlg.Mode == bookmarkModeSet {
			components.Checkbox(c.Key("bm-dlg-backwards"), &a.bookmarkDlg.AllowBackwards, a.tr.T("dialog.bookmark.allow_backwards"))
		}

		var cmdPreview string
		name := strings.TrimSpace(a.bookmarkDlg.Name)
		if name == "" {
			name = "<name>"
		}
		switch a.bookmarkDlg.Mode {
		case bookmarkModeCreate:
			cmdPreview = jj.FormatCommandPreview("bookmark", "create", name, "-r", a.bookmarkDlg.TargetCommitID)
		case bookmarkModeSet:
			args := []string{"bookmark", "set", name, "-r", a.bookmarkDlg.TargetCommitID}
			if a.bookmarkDlg.AllowBackwards {
				args = append(args, "-B")
			}
			cmdPreview = jj.FormatCommandPreview(args...)
		case bookmarkModeRename:
			cmdPreview = jj.FormatCommandPreview("bookmark", "rename", a.bookmarkDlg.OldName, name)
		}
		ui.Column(c).FillWidth().Padding(t.Space(1.5)).Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Text(c, cmdPreview).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(t.Accent)
		})

		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(2)).Children(func() {
			if components.Button(c, a.tr.T("dialog.cancel"), components.ButtonSecondary).Clicked() {
				a.bookmarkDlg.Open = false
			}
			valid := strings.TrimSpace(a.bookmarkDlg.Name) != ""
			if components.Button(c, a.tr.T("dialog.save"), components.ButtonPrimary).Disabled(!valid).Clicked() {
				p := a.projects[a.bookmarkDlg.ProjectID]
				if p == nil {
					p = a.activeProject()
				}
				dlg := a.bookmarkDlg
				a.bookmarkDlg.Open = false
				if p != nil {
					switch dlg.Mode {
					case bookmarkModeCreate:
						a.runWriteOp(p, "toast.bookmark_created", func(ctx context.Context, client *jj.Client) error {
							return client.BookmarkCreate(ctx, dlg.Name, dlg.TargetCommitID)
						})
					case bookmarkModeSet:
						a.runWriteOp(p, "toast.bookmark_set", func(ctx context.Context, client *jj.Client) error {
							return client.BookmarkSet(ctx, dlg.Name, dlg.TargetCommitID, dlg.AllowBackwards)
						})
					case bookmarkModeRename:
						a.runWriteOp(p, "toast.bookmark_renamed", func(ctx context.Context, client *jj.Client) error {
							return client.BookmarkRename(ctx, dlg.OldName, dlg.Name)
						})
					}
				}
			}
		})
	})
}

func (a *App) openSquashDialog(p *ProjectUIState, rev jj.Revision, paths []string) {
	if p == nil {
		return
	}
	a.squashDlg = SquashDialogState{
		Open:           true,
		ProjectID:      p.ID,
		FromCommitID:   rev.CommitID,
		FromLabel:      p.revisionLabel(rev.CommitID),
		IntoCommitID:   "",
		Paths:          append([]string(nil), paths...),
		UseDestMessage: true,
		Message:        "",
	}
}

func (a *App) renderSquashDialog(c *ui.Context) {
	t := c.Theme()
	title := a.tr.T("dialog.squash.title")
	components.Dialog(c.Key("squash-dialog"), &a.squashDlg.Open, components.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Width(520)
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.Layers()).Size(16, 16).TextColor(t.Accent)
			components.Text(c, title).Bold().FontSize(15)
		})

		components.Text(c, a.tr.T("dialog.squash.from_label")).FontSize(12).TextColor(t.TextMuted)
		components.Text(c, a.squashDlg.FromLabel).Font(a.theme.MonoFont.Family).SingleLine().Ellipsis("…")

		p := a.projects[a.squashDlg.ProjectID]
		if p == nil {
			p = a.activeProject()
		}

		components.Text(c, a.tr.T("dialog.squash.into_label")).FontSize(12).TextColor(t.TextMuted)
		destLabel := a.tr.T("dialog.squash.parent_default")
		if a.squashDlg.IntoCommitID != "" && p != nil {
			destLabel = p.revisionLabel(a.squashDlg.IntoCommitID)
		}
		sel := components.Select(c.Key("squash-dest-select"), &a.squashDlg.IntoCommitID)
		sel.Trigger.FillWidth().Children(func() {
			components.Text(c, destLabel).SingleLine().Ellipsis("…")
		})
		sel.Popup(func(_ ui.Element) {
			parentOpt := sel.Item("")
			parentOpt.Children(func() {
				components.Text(c, a.tr.T("dialog.squash.parent_default")).SingleLine()
			})
			if p != nil {
				for _, cand := range p.mutableDestCandidates(a.squashDlg.FromCommitID) {
					item := sel.Item(cand.CommitID)
					label := p.revisionLabel(cand.CommitID)
					item.Children(func() {
						components.Text(c, label).SingleLine().Ellipsis("…")
					})
				}
			}
		})

		scopeText := a.tr.T("dialog.squash.scope_all")
		if len(a.squashDlg.Paths) > 0 {
			scopeText = a.tr.Tf("dialog.squash.scope_files", len(a.squashDlg.Paths))
		}
		components.Text(c, scopeText).FontSize(12).TextColor(t.Accent)

		components.Checkbox(c.Key("squash-use-dest"), &a.squashDlg.UseDestMessage, a.tr.T("dialog.squash.use_dest_msg"))
		if !a.squashDlg.UseDestMessage {
			components.Text(c, a.tr.T("dialog.squash.msg_label")).FontSize(12).TextColor(t.TextMuted)
			ui.Column(c).Key("squash-msg-wrap").FillWidth().Children(func() {
				components.TextBox(c, &a.squashDlg.Message, components.TextBoxOptions{Multiline: true}).
					Placeholder(a.tr.T("dialog.squash.msg_placeholder")).
					Lines(3, 5).FillWidth()
			})
		}
		components.Checkbox(c.Key("squash-keep-emptied"), &a.squashDlg.KeepEmptied, a.tr.T("dialog.squash.keep_emptied"))

		opts := jj.SquashOptions{
			FromCommitID:   a.squashDlg.FromCommitID,
			IntoCommitID:   a.squashDlg.IntoCommitID,
			Paths:          a.squashDlg.Paths,
			Message:        a.squashDlg.Message,
			UseDestMessage: a.squashDlg.UseDestMessage,
			KeepEmptied:    a.squashDlg.KeepEmptied,
		}
		ui.Column(c).FillWidth().Padding(t.Space(1.5)).Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Text(c, jj.FormatCommandPreview(jj.SquashArgs(opts)...)).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(t.Accent)
		})

		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(2)).Children(func() {
			if components.Button(c, a.tr.T("dialog.cancel"), components.ButtonSecondary).Clicked() {
				a.squashDlg.Open = false
			}
			if components.Button(c, a.tr.T("dialog.squash.confirm"), components.ButtonPrimary).Clicked() {
				a.squashDlg.Open = false
				if p != nil {
					a.guardNonSelfRewrite(p, squashAffectedRevset(p, opts.FromCommitID, opts.IntoCommitID), func() {
						a.execSquash(p, opts)
					})
				}
			}
		})
	})
}

func (a *App) openSplitDialog(p *ProjectUIState, rev jj.Revision, prechecked []string) {
	if p == nil {
		return
	}
	checkedSet := make(map[string]bool, len(prechecked))
	for _, path := range prechecked {
		checkedSet[path] = true
	}

	var items []splitFileItem
	if p.WorkingCopy != nil && p.WorkingCopy.CommitID == rev.CommitID && len(p.WCFiles) > 0 {
		for _, f := range p.WCFiles {
			items = append(items, splitFileItem{Path: f.Path, Checked: checkedSet[f.Path]})
		}
	} else if rev.CommitID == p.SelectedCommitID && len(p.Files) > 0 {
		for _, f := range p.Files {
			items = append(items, splitFileItem{Path: f.Path, Checked: checkedSet[f.Path]})
		}
	}

	msg := strings.TrimRight(rev.Description, "\r\n")
	if msg == "" {
		msg = "split change"
	}

	a.splitDlg = SplitDialogState{
		Open:        true,
		ProjectID:   p.ID,
		CommitID:    rev.CommitID,
		SourceLabel: p.revisionLabel(rev.CommitID),
		Files:       items,
		Message:     msg,
	}

	// If opened from Log for a revision whose files weren't loaded yet, fetch them cleanly.
	if len(items) == 0 && p.Project != nil && p.OpID != "" {
		client := p.Project.Client
		opID := p.OpID
		cid := rev.CommitID
		a.goBG(func() {
			files, err := client.RevisionFiles(context.Background(), opID, cid)
			if err != nil {
				return
			}
			a.postUI(func() {
				if !a.splitDlg.Open || a.splitDlg.CommitID != cid {
					return
				}
				var loaded []splitFileItem
				for _, f := range files {
					loaded = append(loaded, splitFileItem{Path: f.Path, Checked: checkedSet[f.Path]})
				}
				a.splitDlg.Files = loaded
			})
		})
	}
}

func (a *App) renderSplitDialog(c *ui.Context) {
	t := c.Theme()
	title := a.tr.T("dialog.split.title")
	components.Dialog(c.Key("split-dialog"), &a.splitDlg.Open, components.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Width(540)
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.Scissors()).Size(16, 16).TextColor(t.Accent)
			components.Text(c, title).Bold().FontSize(15)
		})

		components.Text(c, a.tr.T("dialog.split.source_label")).FontSize(12).TextColor(t.TextMuted)
		components.Text(c, a.splitDlg.SourceLabel).Font(a.theme.MonoFont.Family).SingleLine().Ellipsis("…")

		components.Text(c, a.tr.T("dialog.split.files_label")).FontSize(12).TextColor(t.TextMuted)
		ui.Scroll(c).FillWidth().Height(150).Padding(t.Space(1.5)).Gap(t.Space(1)).
			Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Children(func() {
			for i := range a.splitDlg.Files {
				item := &a.splitDlg.Files[i]
				components.Checkbox(c.Key("split-file-"+item.Path), &item.Checked, item.Path)
			}
		})

		var selectedPaths []string
		for _, item := range a.splitDlg.Files {
			if item.Checked {
				selectedPaths = append(selectedPaths, item.Path)
			}
		}
		if len(selectedPaths) == 0 {
			components.Text(c, a.tr.T("dialog.split.need_files")).FontSize(12).TextColor(t.Warning)
		}

		components.Text(c, a.tr.T("dialog.split.msg_label")).FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Key("split-msg-wrap").FillWidth().Children(func() {
			components.TextBox(c, &a.splitDlg.Message, components.TextBoxOptions{Multiline: true}).
				Placeholder(a.tr.T("dialog.split.msg_placeholder")).
				Lines(2, 4).FillWidth()
		})

		components.Checkbox(c.Key("split-parallel"), &a.splitDlg.Parallel, a.tr.T("dialog.split.parallel"))

		opts := jj.SplitOptions{
			CommitID: a.splitDlg.CommitID,
			Paths:    selectedPaths,
			Message:  a.splitDlg.Message,
			Parallel: a.splitDlg.Parallel,
		}
		ui.Column(c).FillWidth().Padding(t.Space(1.5)).Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Text(c, jj.FormatCommandPreview(jj.SplitArgs(opts)...)).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(t.Accent)
		})

		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(2)).Children(func() {
			if components.Button(c, a.tr.T("dialog.cancel"), components.ButtonSecondary).Clicked() {
				a.splitDlg.Open = false
			}
			if components.Button(c, a.tr.T("dialog.split.confirm"), components.ButtonPrimary).
				Disabled(len(selectedPaths) == 0).Clicked() {
				p := a.projects[a.splitDlg.ProjectID]
				if p == nil {
					p = a.activeProject()
				}
				a.splitDlg.Open = false
				if p != nil {
					a.execSplit(p, opts)
				}
			}
		})
	})
}

func (a *App) openRebaseDialog(p *ProjectUIState, rev jj.Revision) {
	if p == nil {
		return
	}
	defaultDest := ""
	for _, bm := range p.localBookmarks() {
		if bm.TargetCommitID != "" && bm.TargetCommitID != rev.CommitID {
			defaultDest = bm.Name
			break
		}
	}
	a.rebaseDlg = RebaseDialogState{
		Open:           true,
		ProjectID:      p.ID,
		TargetCommitID: rev.CommitID,
		TargetLabel:    p.revisionLabel(rev.CommitID),
		Mode:           "revision",
		DestMode:       "onto",
		DestRev:        defaultDest,
	}
}

func (a *App) renderRebaseDialog(c *ui.Context) {
	t := c.Theme()
	title := a.tr.T("dialog.rebase.title")
	components.Dialog(c.Key("rebase-dialog"), &a.rebaseDlg.Open, components.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Width(540)
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.GitBranch()).Size(16, 16).TextColor(t.Accent)
			components.Text(c, title).Bold().FontSize(15)
		})

		components.Text(c, a.tr.T("dialog.rebase.target_label")).FontSize(12).TextColor(t.TextMuted)
		components.Text(c, a.rebaseDlg.TargetLabel).Font(a.theme.MonoFont.Family).SingleLine().Ellipsis("…")

		components.Text(c, a.tr.T("dialog.rebase.mode_label")).FontSize(12).TextColor(t.TextMuted)
		modeSel := components.Select(c.Key("rebase-mode-select"), &a.rebaseDlg.Mode)
		modeLabel := func(m string) string {
			switch m {
			case "source":
				return a.tr.T("dialog.rebase.mode_source")
			case "branch":
				return a.tr.T("dialog.rebase.mode_branch")
			default:
				return a.tr.T("dialog.rebase.mode_revision")
			}
		}
		modeSel.Trigger.FillWidth().Children(func() {
			components.Text(c, modeLabel(a.rebaseDlg.Mode)).SingleLine()
		})
		modeSel.Popup(func(_ ui.Element) {
			for _, m := range []string{"revision", "source", "branch"} {
				item := modeSel.Item(m)
				item.Children(func() { components.Text(c, modeLabel(m)).SingleLine() })
			}
		})

		components.Text(c, a.tr.T("dialog.rebase.dest_mode_label")).FontSize(12).TextColor(t.TextMuted)
		destModeSel := components.Select(c.Key("rebase-destmode-select"), &a.rebaseDlg.DestMode)
		destModeLabel := func(m string) string {
			switch m {
			case "after":
				return a.tr.T("dialog.rebase.dest_after")
			case "before":
				return a.tr.T("dialog.rebase.dest_before")
			default:
				return a.tr.T("dialog.rebase.dest_onto")
			}
		}
		destModeSel.Trigger.FillWidth().Children(func() {
			components.Text(c, destModeLabel(a.rebaseDlg.DestMode)).SingleLine()
		})
		destModeSel.Popup(func(_ ui.Element) {
			for _, m := range []string{"onto", "after", "before"} {
				item := destModeSel.Item(m)
				item.Children(func() { components.Text(c, destModeLabel(m)).SingleLine() })
			}
		})

		components.Text(c, a.tr.T("dialog.rebase.dest_label")).FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Key("rebase-dest-wrap").FillWidth().Children(func() {
			components.TextBox(c, &a.rebaseDlg.DestRev, components.TextBoxOptions{}).
				Placeholder(a.tr.T("dialog.rebase.dest_placeholder")).
				FillWidth().AutoFocus()
		})

		p := a.projects[a.rebaseDlg.ProjectID]
		if p == nil {
			p = a.activeProject()
		}
		if p != nil && len(p.localBookmarks()) > 0 {
			ui.Row(c).FillWidth().Gap(t.Space(1)).Wrap().Children(func() {
				for i, bm := range p.localBookmarks() {
					if i >= 6 {
						break
					}
					name := bm.Name
					if components.Button(c.Key("rebase-pick-"+name), name, components.ButtonOutline).
						Padding(t.Space(0.25), t.Space(1.5)).Clicked() {
						a.rebaseDlg.DestRev = name
					}
				}
			})
		}

		components.Checkbox(c.Key("rebase-skip-emptied"), &a.rebaseDlg.SkipEmptied, a.tr.T("dialog.rebase.skip_emptied"))
		components.Checkbox(c.Key("rebase-simplify"), &a.rebaseDlg.SimplifyParents, a.tr.T("dialog.rebase.simplify_parents"))

		opts := jj.RebaseOptions{
			Mode:            a.rebaseDlg.Mode,
			TargetCommitID:  a.rebaseDlg.TargetCommitID,
			DestMode:        a.rebaseDlg.DestMode,
			DestRev:         a.rebaseDlg.DestRev,
			SkipEmptied:     a.rebaseDlg.SkipEmptied,
			SimplifyParents: a.rebaseDlg.SimplifyParents,
		}
		ui.Column(c).FillWidth().Padding(t.Space(1.5)).Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Text(c, jj.FormatCommandPreview(jj.RebaseArgs(opts)...)).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(t.Accent)
		})

		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(2)).Children(func() {
			if components.Button(c, a.tr.T("dialog.cancel"), components.ButtonSecondary).Clicked() {
				a.rebaseDlg.Open = false
			}
			if components.Button(c, a.tr.T("dialog.rebase.confirm"), components.ButtonPrimary).
				Disabled(strings.TrimSpace(a.rebaseDlg.DestRev) == "").Clicked() {
				a.rebaseDlg.Open = false
				if p != nil {
					a.guardNonSelfRewrite(p, rebaseAffectedRevset(opts.Mode, opts.TargetCommitID, opts.DestRev), func() {
						a.execRebase(p, opts)
					})
				}
			}
		})
	})
}

func (a *App) openPushDialog(p *ProjectUIState, bookmarkName string) {
	if p == nil {
		return
	}
	remote := ""
	if len(p.Remotes) > 0 {
		remote = p.Remotes[0].Name
	}
	scope := "tracked"
	var items []pushBookmarkItem
	for _, bm := range p.localBookmarks() {
		checked := bookmarkName != "" && bm.Name == bookmarkName
		items = append(items, pushBookmarkItem{Name: bm.Name, Checked: checked})
	}
	if bookmarkName != "" {
		scope = "bookmarks"
	}

	a.pushDlg = PushDialogState{
		Open:        true,
		ProjectID:   p.ID,
		Remote:      remote,
		Scope:       scope,
		Bookmarks:   items,
		SyncReviews: a.cfg.ReviewGitRefEnabled && a.cfg.ReviewGitRefAutoPush && p.GitRefBackend != nil,
	}
	a.runPushDryRun(p)
}

func (a *App) currentPushOptions(dryRun bool) jj.GitPushOptions {
	opts := jj.GitPushOptions{
		Remote:                a.pushDlg.Remote,
		AllowEmptyDescription: a.pushDlg.AllowEmptyDescription,
		AllowConflicts:        a.pushDlg.AllowConflicts,
		AllowPrivate:          a.pushDlg.AllowPrivate,
		DryRun:                dryRun,
	}
	switch a.pushDlg.Scope {
	case "all":
		opts.All = true
	case "deleted":
		opts.Deleted = true
	case "bookmarks":
		for _, bm := range a.pushDlg.Bookmarks {
			if bm.Checked {
				opts.Bookmarks = append(opts.Bookmarks, bm.Name)
			}
		}
	default:
		opts.Tracked = true
	}
	return opts
}

func (a *App) runPushDryRun(p *ProjectUIState) {
	if p == nil || p.Project == nil {
		return
	}
	a.pushDlg.DryRunGen++
	gen := a.pushDlg.DryRunGen
	a.pushDlg.DryRunLoading = true
	a.pushDlg.DryRunErr = ""
	a.pushDlg.DryRunOut = ""
	opts := a.currentPushOptions(true)
	client := p.Project.Client

	a.goBG(func() {
		out, err := client.GitPush(context.Background(), opts)
		a.postUI(func() {
			if gen != a.pushDlg.DryRunGen || !a.pushDlg.Open {
				return
			}
			a.pushDlg.DryRunLoading = false
			if err != nil {
				a.pushDlg.DryRunErr = a.localizeRemoteError(err)
				return
			}
			a.pushDlg.DryRunOut = out
		})
	})
}

func (a *App) renderPushDialog(c *ui.Context) {
	t := c.Theme()
	title := a.tr.T("dialog.push.title")
	components.Dialog(c.Key("push-dialog"), &a.pushDlg.Open, components.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Width(560)
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.CloudUpload()).Size(16, 16).TextColor(t.Accent)
			components.Text(c, title).Bold().FontSize(15)
		})

		p := a.projects[a.pushDlg.ProjectID]
		if p == nil {
			p = a.activeProject()
		}

		components.Text(c, a.tr.T("dialog.push.remote_label")).FontSize(12).TextColor(t.TextMuted)
		remoteSel := components.Select(c.Key("push-remote-select"), &a.pushDlg.Remote)
		remoteLabel := a.pushDlg.Remote
		if remoteLabel == "" {
			remoteLabel = a.tr.T("dialog.push.remote_default")
		}
		remoteSel.Trigger.FillWidth().Children(func() {
			components.Text(c, remoteLabel).SingleLine()
		})
		remoteSel.Popup(func(_ ui.Element) {
			defItem := remoteSel.Item("")
			defItem.Children(func() { components.Text(c, a.tr.T("dialog.push.remote_default")).SingleLine() })
			if p != nil {
				for _, rm := range p.Remotes {
					item := remoteSel.Item(rm.Name)
					label := rm.Name + " (" + rm.URL + ")"
					item.Children(func() { components.Text(c, label).SingleLine().Ellipsis("…") })
				}
			}
		})
		if remoteSel.Trigger.Changed() {
			a.runPushDryRun(p)
		}

		components.Text(c, a.tr.T("dialog.push.mode_label")).FontSize(12).TextColor(t.TextMuted)
		scopeSel := components.Select(c.Key("push-scope-select"), &a.pushDlg.Scope)
		scopeLabel := func(s string) string {
			switch s {
			case "all":
				return a.tr.T("dialog.push.mode_all")
			case "bookmarks":
				return a.tr.T("dialog.push.mode_bookmarks")
			case "deleted":
				return a.tr.T("dialog.push.mode_deleted")
			default:
				return a.tr.T("dialog.push.mode_tracked")
			}
		}
		scopeSel.Trigger.FillWidth().Children(func() {
			components.Text(c, scopeLabel(a.pushDlg.Scope)).SingleLine()
		})
		scopeSel.Popup(func(_ ui.Element) {
			for _, sc := range []string{"tracked", "all", "bookmarks", "deleted"} {
				item := scopeSel.Item(sc)
				item.Children(func() { components.Text(c, scopeLabel(sc)).SingleLine() })
			}
		})
		if scopeSel.Trigger.Changed() {
			a.runPushDryRun(p)
		}

		if a.pushDlg.Scope == "bookmarks" {
			components.Text(c, a.tr.T("dialog.push.bookmarks_label")).FontSize(12).TextColor(t.TextMuted)
			ui.Scroll(c).FillWidth().Height(96).Padding(t.Space(1.5)).Gap(t.Space(1)).
				Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Children(func() {
				for i := range a.pushDlg.Bookmarks {
					item := &a.pushDlg.Bookmarks[i]
					components.Checkbox(c.Key("push-bm-"+item.Name), &item.Checked, item.Name)
				}
			})
		}

		components.Checkbox(c.Key("push-allow-empty"), &a.pushDlg.AllowEmptyDescription, a.tr.T("dialog.push.allow_empty_desc"))
		components.Checkbox(c.Key("push-allow-conflicts"), &a.pushDlg.AllowConflicts, a.tr.T("dialog.push.allow_conflicts"))
		components.Checkbox(c.Key("push-allow-private"), &a.pushDlg.AllowPrivate, a.tr.T("dialog.push.allow_private"))
		if a.cfg.ReviewGitRefEnabled && p != nil && p.GitRefBackend != nil {
			components.Checkbox(c.Key("push-sync-reviews"), &a.pushDlg.SyncReviews, a.tr.T("dialog.push.sync_reviews"))
		}

		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			components.Text(c, a.tr.T("dialog.push.preview_label")).Bold().FontSize(12)
			ui.Spacer(c)
			if components.Button(c.Key("push-refresh-preview"), a.tr.T("dialog.push.refresh_preview"), components.ButtonOutline).
				Padding(t.Space(0.5), t.Space(2)).Disabled(a.pushDlg.DryRunLoading).Clicked() {
				a.runPushDryRun(p)
			}
		})
		ui.Scroll(c).FillWidth().Height(120).Padding(t.Space(2)).Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
			switch {
			case a.pushDlg.DryRunLoading:
				components.Text(c, a.tr.T("dialog.push.preview_loading")).TextColor(t.Accent)
			case a.pushDlg.DryRunErr != "":
				components.Text(c, a.pushDlg.DryRunErr).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(t.Danger)
			case strings.TrimSpace(a.pushDlg.DryRunOut) == "":
				components.Text(c, a.tr.T("dialog.push.preview_empty")).TextColor(t.TextMuted)
			default:
				components.Text(c, a.pushDlg.DryRunOut).Font(a.theme.MonoFont.Family).FontSize(12)
			}
		})

		execOpts := a.currentPushOptions(false)
		cmdPreview := jj.FormatCommandPreview(jj.GitPushArgs(execOpts)...)
		ui.Column(c).FillWidth().Padding(t.Space(1.5)).Background(a.theme.ConsoleBg).Border(1, t.Border).Radius(t.Radius).Children(func() {
			components.Text(c, cmdPreview).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(t.Accent)
		})

		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(2)).Children(func() {
			if components.Button(c, a.tr.T("dialog.cancel"), components.ButtonSecondary).Clicked() {
				a.pushDlg.Open = false
			}
			canPush := p != nil && !p.Loading && (a.pushDlg.Scope != "bookmarks" || len(execOpts.Bookmarks) > 0)
			if components.Button(c.Key("push-confirm-btn"), a.tr.T("dialog.push.confirm"), components.ButtonPrimary).
				Disabled(!canPush).Clicked() {
				hasDeletion := execOpts.Deleted || strings.Contains(a.pushDlg.DryRunOut, "Delete ") || strings.Contains(strings.ToLower(a.pushDlg.DryRunOut), "delete")
				if hasDeletion {
					a.confirmDlg = ConfirmDialogState{
						Open:           true,
						Title:          a.tr.T("dialog.danger.push_deleted_title"),
						Message:        a.tr.T("dialog.danger.push_deleted_msg"),
						Affected:       execOpts.Bookmarks,
						CommandPreview: cmdPreview,
						OnConfirm: func() {
							syncRev := a.pushDlg.SyncReviews
							a.pushDlg.Open = false
							a.execPush(p, execOpts, syncRev)
						},
					}
				} else {
					syncRev := a.pushDlg.SyncReviews
					a.pushDlg.Open = false
					a.execPush(p, execOpts, syncRev)
				}
			}
		})
	})
}

func (a *App) openSettingsDialog() {
	loc := a.cfg.Locale
	if loc != i18n.LocaleZhHans && loc != i18n.LocaleEn {
		loc = ""
	}
	a.settingsDlg = SettingsDialogState{
		Open:                true,
		ThemeID:             a.cfg.ThemeID,
		Locale:              loc,
		BookmarkMode:        a.cfg.BookmarkSwitchMode,
		JJBinary:            a.cfg.JJBinary,
		LogLimitText:        strconv.Itoa(a.cfg.LogLimit),
		RemoteTimeoutTxt:    strconv.Itoa(a.cfg.RemoteTimeoutSec),
		ReviewGuardEnabled:  a.cfg.ReviewGuardEnabled,
		ReviewGitRefEnabled: a.cfg.ReviewGitRefEnabled,
		SelfEmailAliases:    formatAliasesCSV(a.cfg.SelfEmailAliases),
	}
}

func (a *App) renderSettingsDialog(c *ui.Context) {
	t := c.Theme()
	title := a.tr.T("dialog.settings.title")
	components.Dialog(c.Key("settings-dialog"), &a.settingsDlg.Open, components.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Width(520)
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lucide.Settings()).Size(16, 16).TextColor(t.Accent)
			components.Text(c, title).Bold().FontSize(15)
		})

		components.Text(c, a.tr.T("dialog.settings.theme")).FontSize(12).TextColor(t.TextMuted)
		themeSel := components.Select(c.Key("settings-theme-select"), &a.settingsDlg.ThemeID)
		themeSel.Trigger.FillWidth().Children(func() {
			components.Text(c, a.tr.T("theme."+a.settingsDlg.ThemeID)).SingleLine()
		})
		themeSel.Popup(func(_ ui.Element) {
			for _, pr := range theme.Presets() {
				item := themeSel.Item(pr.ID)
				item.Children(func() { components.Text(c, a.tr.T(pr.LabelKey)).SingleLine() })
			}
		})
		if themeSel.Trigger.Changed() {
			a.setTheme(a.settingsDlg.ThemeID)
		}

		components.Text(c, a.tr.T("dialog.settings.locale")).FontSize(12).TextColor(t.TextMuted)
		locSel := components.Select(c.Key("settings-locale-select"), &a.settingsDlg.Locale)
		locLabel := func(v string) string {
			switch v {
			case i18n.LocaleZhHans:
				return a.tr.T("lang.zh-Hans")
			case i18n.LocaleEn:
				return a.tr.T("lang.en")
			default:
				return a.tr.T("dialog.settings.locale_system")
			}
		}
		locSel.Trigger.FillWidth().Children(func() {
			components.Text(c, locLabel(a.settingsDlg.Locale)).SingleLine()
		})
		locSel.Popup(func(_ ui.Element) {
			for _, v := range []string{"", i18n.LocaleZhHans, i18n.LocaleEn} {
				item := locSel.Item(v)
				item.Children(func() { components.Text(c, locLabel(v)).SingleLine() })
			}
		})

		components.Text(c, a.tr.T("dialog.settings.bm_mode")).FontSize(12).TextColor(t.TextMuted)
		bmSel := components.Select(c.Key("settings-bm-mode-select"), &a.settingsDlg.BookmarkMode)
		bmLabel := func(v string) string {
			if v == "edit" {
				return a.tr.T("dialog.settings.bm_mode_edit")
			}
			return a.tr.T("dialog.settings.bm_mode_new")
		}
		bmSel.Trigger.FillWidth().Children(func() {
			components.Text(c, bmLabel(a.settingsDlg.BookmarkMode)).SingleLine()
		})
		bmSel.Popup(func(_ ui.Element) {
			for _, v := range []string{"new", "edit"} {
				item := bmSel.Item(v)
				item.Children(func() { components.Text(c, bmLabel(v)).SingleLine() })
			}
		})

		components.Text(c, a.tr.T("dialog.settings.jj_binary")).FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Key("settings-jj-bin-wrap").FillWidth().Children(func() {
			components.TextBox(c, &a.settingsDlg.JJBinary, components.TextBoxOptions{}).FillWidth()
		})

		ui.Row(c).FillWidth().Gap(t.Space(2)).Children(func() {
			ui.Column(c).Key("settings-limit-wrap").Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, a.tr.T("dialog.settings.log_limit")).FontSize(12).TextColor(t.TextMuted)
				components.TextBox(c, &a.settingsDlg.LogLimitText, components.TextBoxOptions{}).FillWidth()
			})
			ui.Column(c).Key("settings-timeout-wrap").Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, a.tr.T("dialog.settings.remote_timeout")).FontSize(12).TextColor(t.TextMuted)
				components.TextBox(c, &a.settingsDlg.RemoteTimeoutTxt, components.TextBoxOptions{}).FillWidth()
			})
		})

		components.Checkbox(c.Key("settings-review-guard"), &a.settingsDlg.ReviewGuardEnabled, a.tr.T("dialog.settings.review_guard"))
		components.Checkbox(c.Key("settings-review-git-ref"), &a.settingsDlg.ReviewGitRefEnabled, a.tr.T("dialog.settings.review_git_ref"))
		components.Text(c, a.tr.T("dialog.settings.self_aliases")).FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Key("settings-aliases-wrap").FillWidth().Children(func() {
			components.TextBox(c, &a.settingsDlg.SelfEmailAliases, components.TextBoxOptions{}).
				Placeholder(a.tr.T("dialog.settings.self_aliases_placeholder")).FillWidth()
		})

		ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(2)).Children(func() {
			if components.Button(c, a.tr.T("dialog.cancel"), components.ButtonSecondary).Clicked() {
				a.settingsDlg.Open = false
			}
			if components.Button(c.Key("settings-save-btn"), a.tr.T("dialog.save"), components.ButtonPrimary).Clicked() {
				a.applySettings()
				a.settingsDlg.Open = false
			}
		})
	})
}

func (a *App) applySettings() {
	if a.settingsDlg.ThemeID != "" {
		a.cfg.ThemeID = a.settingsDlg.ThemeID
	}
	if a.settingsDlg.BookmarkMode == "edit" {
		a.cfg.BookmarkSwitchMode = "edit"
	} else {
		a.cfg.BookmarkSwitchMode = "new"
	}
	if bin := strings.TrimSpace(a.settingsDlg.JJBinary); bin != "" {
		a.cfg.JJBinary = bin
	}
	if n, err := strconv.Atoi(strings.TrimSpace(a.settingsDlg.LogLimitText)); err == nil && n > 0 {
		a.cfg.LogLimit = n
	}
	if sec, err := strconv.Atoi(strings.TrimSpace(a.settingsDlg.RemoteTimeoutTxt)); err == nil && sec > 0 {
		a.cfg.RemoteTimeoutSec = sec
	}
	prevGitRef := a.cfg.ReviewGitRefEnabled
	a.cfg.ReviewGuardEnabled = a.settingsDlg.ReviewGuardEnabled
	a.cfg.ReviewGitRefEnabled = a.settingsDlg.ReviewGitRefEnabled
	a.cfg.SelfEmailAliases = parseAliasesCSV(a.settingsDlg.SelfEmailAliases)

	if a.settingsDlg.Locale == "" {
		a.cfg.Locale = ""
		a.tr.SetLocale(i18n.ResolveLocale("", nil))
	} else {
		a.setLocale(a.settingsDlg.Locale)
	}
	a.runner.SetConfig(a.cfg.JJBinary, time.Duration(a.cfg.RemoteTimeoutSec)*time.Second)
	a.saveConfigQuietly()

	if p := a.activeProject(); p != nil {
		if !prevGitRef && a.cfg.ReviewGitRefEnabled {
			a.loadLocalGitRefReviews(p)
		}
		p.ToastMsg = a.tr.T("toast.settings_saved")
	} else {
		a.globalToast = fmt.Sprintf("%s", a.tr.T("toast.settings_saved"))
	}
}
