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
	Open              bool
	ProjectID         string
	Mode              bookmarkDialogMode
	OldName           string
	Name              string
	TargetCommitID    string
	TargetLabel       string
	AllowBackwards    bool
	openSig           *ui.Signal[bool]
	nameSig           *ui.Signal[string]
	allowBackwardsSig *ui.Signal[bool]
	revSig            *ui.Signal[uint64]
}

func (a *App) setBookmarkDialog(st BookmarkDialogState) {
	openSig := ensureSignal(&a.bookmarkDlg.openSig, false)
	nameSig := ensureSignal(&a.bookmarkDlg.nameSig, "")
	backSig := ensureSignal(&a.bookmarkDlg.allowBackwardsSig, false)
	revSig := ensureSignal(&a.bookmarkDlg.revSig, 0)
	st.openSig = openSig
	st.nameSig = nameSig
	st.allowBackwardsSig = backSig
	st.revSig = revSig
	a.bookmarkDlg = st
	nameSig.Set(st.Name)
	backSig.Set(st.AllowBackwards)
	revSig.Set(revSig.Peek() + 1)
	openSig.Set(st.Open)
}

func (a *App) closeBookmarkDialog() {
	openSig := ensureSignal(&a.bookmarkDlg.openSig, false)
	a.bookmarkDlg.Open = false
	openSig.Set(false)
}

func (a *App) openBookmarkCreateDialog(p *ProjectUIState, commitID string) {
	if p == nil {
		return
	}
	if commitID == "" && p.WorkingCopy != nil {
		commitID = p.WorkingCopy.CommitID
	}
	a.setBookmarkDialog(BookmarkDialogState{
		Open:           true,
		ProjectID:      p.ID,
		Mode:           bookmarkModeCreate,
		TargetCommitID: commitID,
		TargetLabel:    p.revisionLabel(commitID),
	})
}

func (a *App) openBookmarkSetDialog(p *ProjectUIState, name, commitID string) {
	if p == nil {
		return
	}
	a.setBookmarkDialog(BookmarkDialogState{
		Open:           true,
		ProjectID:      p.ID,
		Mode:           bookmarkModeSet,
		Name:           name,
		TargetCommitID: commitID,
		TargetLabel:    p.revisionLabel(commitID),
	})
}

func (a *App) openBookmarkRenameDialog(p *ProjectUIState, oldName string) {
	if p == nil {
		return
	}
	a.setBookmarkDialog(BookmarkDialogState{
		Open:      true,
		ProjectID: p.ID,
		Mode:      bookmarkModeRename,
		OldName:   oldName,
		Name:      oldName,
	})
}

func (a *App) renderBookmarkDialog() {
	c := ui.Current()
	openSig := ensureSignal(&a.bookmarkDlg.openSig, a.bookmarkDlg.Open)
	nameSig := ensureSignal(&a.bookmarkDlg.nameSig, a.bookmarkDlg.Name)
	backSig := ensureSignal(&a.bookmarkDlg.allowBackwardsSig, a.bookmarkDlg.AllowBackwards)
	revSig := ensureSignal(&a.bookmarkDlg.revSig, 0)
	ui.Watch(openSig.Get, func(open, _ bool) { a.bookmarkDlg.Open = open })
	ui.Watch(nameSig.Get, func(v, _ string) { a.bookmarkDlg.Name = v })
	ui.Watch(backSig.Get, func(v, _ bool) { a.bookmarkDlg.AllowBackwards = v })

	titleFn := func() string {
		_ = revSig.Get()
		switch a.bookmarkDlg.Mode {
		case bookmarkModeSet:
			return a.tr.T("dialog.bookmark.set_title")
		case bookmarkModeRename:
			return a.tr.T("dialog.bookmark.rename_title")
		default:
			return a.tr.T("dialog.bookmark.create_title")
		}
	}

	uikit.Dialog(openSig, uikit.DialogOptions{
		Label: a.tr.T("dialog.bookmark.create_title"),
	}, func(panel ui.Element) {
		panel.Key("bookmark-dialog")
		ui.DynamicOn(revSig.Get, func(_ uint64) {
			dlg := a.bookmarkDlg
			title := titleFn()
			panel.Label(title)
			mono := func() string { return a.currentTheme().MonoFont.Family }

			ui.Row().Style(
				s.Align(s.Center),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
			).Children(func() {
				uikit.Icon(icons.Bookmark()).Style(s.Width(16), s.Height(16), s.TextColor(func() s.Color { return a.currentTheme().Bookmark }))
				uikit.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(15))
			})

			if dlg.Mode != bookmarkModeRename {
				uikit.Text(a.tr.T("dialog.bookmark.target_label")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				uikit.Text(dlg.TargetLabel).Style(s.Font(mono), s.SingleLine(true), s.Ellipsis("…"))
			} else {
				uikit.Text(dlg.OldName + " →").Style(s.Font(mono), s.TextColor(s.Palette.TextMuted))
			}

			uikit.Text(a.tr.T("dialog.bookmark.name_label")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Column().Key("bm-dlg-name-wrap").Style(s.Width(s.Fill)).Children(func() {
				uikit.TextInput(nameSig).
					Placeholder(a.tr.T("dialog.bookmark.name_placeholder")).
					Style(s.Width(s.Fill)).
					AutoFocus()
			})

			if dlg.Mode == bookmarkModeSet {
				uikit.Checkbox(backSig, a.tr.T("dialog.bookmark.allow_backwards")).Key("bm-dlg-backwards")
			}

			cmdPreview := func() string {
				name := strings.TrimSpace(nameSig.Get())
				if name == "" {
					name = "<name>"
				}
				switch dlg.Mode {
				case bookmarkModeCreate:
					return jj.FormatCommandPreview("bookmark", "create", name, "-r", dlg.TargetCommitID)
				case bookmarkModeSet:
					args := []string{"bookmark", "set", name, "-r", dlg.TargetCommitID}
					if backSig.Get() {
						args = append(args, "-B")
					}
					return jj.FormatCommandPreview(args...)
				default:
					return jj.FormatCommandPreview("bookmark", "rename", dlg.OldName, name)
				}
			}
			ui.Column().Style(
				s.Width(s.Fill),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
				s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Of(
						s.Padding(t.Space(1.5)),
						s.Background(a.currentTheme().ConsoleBg),
						s.Radius(t.Radius),
					)
				}),
			).Children(func() {
				uikit.Text(cmdPreview).Style(s.Font(mono), s.FontSize(12), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }))
			})

			ui.Row().Style(
				s.Width(s.Fill),
				s.Justify(s.End),
				s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(2)) }),
			).Children(func() {
				uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).OnClick(func() {
					a.closeBookmarkDialog()
				})
				p := a.dialogProjectForOpen(dlg.ProjectID, openSig)
				disabled := func() bool {
					return p == nil || p.isLoadingValue() || strings.TrimSpace(nameSig.Get()) == ""
				}
				uikit.Button(a.tr.T("dialog.save"), uikit.ButtonPrimary).Disabled(disabled).OnClick(func() {
					if disabled() {
						return
					}
					name := nameSig.Peek()
					allowBack := backSig.Peek()
					a.closeBookmarkDialog()
					switch dlg.Mode {
					case bookmarkModeCreate:
						a.runWriteOp(p, "toast.bookmark_created", func(ctx context.Context, client *jj.Client) error {
							return client.BookmarkCreate(ctx, name, dlg.TargetCommitID)
						})
					case bookmarkModeSet:
						a.runWriteOp(p, "toast.bookmark_set", func(ctx context.Context, client *jj.Client) error {
							return client.BookmarkSet(ctx, name, dlg.TargetCommitID, allowBack)
						})
					case bookmarkModeRename:
						a.runWriteOp(p, "toast.bookmark_renamed", func(ctx context.Context, client *jj.Client) error {
							return client.BookmarkRename(ctx, dlg.OldName, name)
						})
					}
				})
			})
		})
	})
}
