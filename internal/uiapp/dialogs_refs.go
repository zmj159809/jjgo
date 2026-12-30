package uiapp

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/uikit"
)

type bookmarkDialogMode uint8

const (
	bookmarkModeCreate bookmarkDialogMode = iota
	bookmarkModeSet
	bookmarkModeRename
)

// BookmarkDialogState 保存创建、移动或重命名书签的状态。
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

func (a *App) renderBookmarkDialog() {
	c := ui.Current()
	t := c.Theme()
	titleKey := "dialog.bookmark.create_title"
	switch a.bookmarkDlg.Mode {
	case bookmarkModeSet:
		titleKey = "dialog.bookmark.set_title"
	case bookmarkModeRename:
		titleKey = "dialog.bookmark.rename_title"
	}
	title := a.tr.T(titleKey)

	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	uikit.Dialog(c.Key("bookmark-dialog"), &a.bookmarkDlg.Open, uikit.DialogOptions{
		Label: title,
	}, func(_ ui.Element) {
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			uikit.Icon(icons.Bookmark()).Size(16, 16).TextColor(a.theme.Bookmark)
			uikit.Text(title).Bold().FontSize(15)
		})

		if a.bookmarkDlg.Mode != bookmarkModeRename {
			uikit.Text(a.tr.T("dialog.bookmark.target_label")).FontSize(12).TextColor(s.Palette.TextMuted)
			uikit.Text(a.bookmarkDlg.TargetLabel).Font(a.theme.MonoFont.Family).SingleLine().Ellipsis("…")
		} else {
			uikit.Text(a.bookmarkDlg.OldName + " →").Font(a.theme.MonoFont.Family).TextColor(s.Palette.TextMuted)
		}

		uikit.Text(a.tr.T("dialog.bookmark.name_label")).FontSize(12).TextColor(s.Palette.TextMuted)
		ui.Column().Key("bm-dlg-name-wrap").Style(s.Width(s.Fill)).Children(func() {
			uikit.TextBox(&a.bookmarkDlg.Name, uikit.TextBoxOptions{}).
				Placeholder(a.tr.T("dialog.bookmark.name_placeholder")).
				FillWidth().
				AutoFocus()
		})

		if a.bookmarkDlg.Mode == bookmarkModeSet {
			uikit.Checkbox(c.Key("bm-dlg-backwards"), &a.bookmarkDlg.AllowBackwards, a.tr.T("dialog.bookmark.allow_backwards"))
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
		// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(a.theme.ConsoleBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(1.5)), s.Background(a.theme.ConsoleBg), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(t.Radius)).Children(func() {
			uikit.Text(cmdPreview).Font(a.theme.MonoFont.Family).FontSize(12).TextColor(a.theme.SelectedAccent)
		})

		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(t.Space(2))).Children(func() {
			if uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).Clicked() {
				a.bookmarkDlg.Open = false
			}
			p := a.dialogProject(a.bookmarkDlg.ProjectID, &a.bookmarkDlg.Open)
			valid := p != nil && !p.Loading && strings.TrimSpace(a.bookmarkDlg.Name) != ""
			if uikit.Button(a.tr.T("dialog.save"), uikit.ButtonPrimary).Disabled(!valid).Clicked() && valid {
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
