package uiapp

import (
	"context"
	"fmt"
	"jjgo/internal/jj"
)

type conflictUIState struct {
	rev          jj.Revision
	head         jj.ConflictHead
	files        []jj.ConflictEntry
	selected     int
	block        int
	doc          *conflictDocument
	busy, loaded bool
	cancel       context.CancelFunc
	err, notice  string
}

func sameConflictHead(ctx context.Context, c *jj.Client, want jj.ConflictHead) error {
	got, err := c.ConflictHead(ctx)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("working copy changed; reopen the conflict view before editing")
	}
	return nil
}
func (a *App) openConflictView(p *ProjectUIState, rev jj.Revision) {
	if p == nil || p.Project == nil {
		return
	}
	p.ActiveView = ViewConflict
	s := &p.ConflictUI
	if s.busy {
		return
	}
	if s.doc.dirty() {
		s.err = a.tr.T("conflict.draft")
		return
	}
	*s = conflictUIState{rev: rev, selected: -1, busy: true}
	c, id, ctx := p.Project.Client, p.ID, p.bgContext()
	isWorkingCopy := rev.CurrentWorkingCopy || (p.WorkingCopy != nil && rev.CommitID != "" && p.WorkingCopy.CommitID == rev.CommitID)
	a.goBG(func() {
		head, err := c.ConflictHead(ctx)
		targetCommit := rev.CommitID
		if err == nil && isWorkingCopy && (rev.ChangeID == "" || head.Change == rev.ChangeID) {
			targetCommit = head.Commit
		}
		var files []jj.ConflictEntry
		if err == nil {
			files, err = c.ConflictEntries(ctx, targetCommit)
		}
		a.postUI(func() {
			if a.projects[id] != p {
				return
			}
			s.busy = false
			if err != nil {
				s.err = err.Error()
				return
			}
			s.head = head
			if targetCommit != "" {
				s.rev.CommitID = targetCommit
			}
			s.files = files
			s.loaded = true
			if len(files) > 0 {
				a.loadConflictFile(p, 0)
			}
		})
	})
}
func (a *App) loadConflictFile(p *ProjectUIState, index int) {
	s := &p.ConflictUI
	if s.busy || index < 0 || index >= len(s.files) {
		return
	}
	if s.doc.dirty() {
		s.err = a.tr.T("conflict.draft")
		return
	}
	f := s.files[index]
	s.selected = index
	s.block = 0
	s.doc = nil
	s.err = ""
	if s.rev.CommitID != s.head.Commit {
		return
	}
	if !f.Manual {
		s.err = a.tr.T("conflict.unsupported")
		return
	}
	s.busy = true
	c, root, head, id, ctx := p.Project.Client, p.Path, s.head, p.ID, p.bgContext()
	a.goBG(func() {
		d, err := loadConflictDocument(ctx, c, root, head, f.Path)
		a.postUI(func() {
			s.busy = false
			if a.projects[id] != p {
				return
			}
			if err != nil {
				s.err = err.Error()
				return
			}
			s.doc = d
		})
	})
}
func loadConflictDocument(ctx context.Context, c *jj.Client, root string, head jj.ConflictHead, path string) (*conflictDocument, error) {
	original, note, err := readWorkspaceTextFile(root, path)
	if err != nil {
		return nil, err
	}
	if note != "" {
		return nil, fmt.Errorf("%s", note)
	}
	if err = sameConflictHead(ctx, c, head); err != nil {
		return nil, err
	}
	text, err := c.ConflictSnapshot(ctx, head.Commit, path)
	if err != nil {
		return nil, err
	}
	d, err := parseConflictDocument(text)
	if err != nil {
		return nil, err
	}
	d.original = original
	return d, nil
}

// The button explicitly confirms changing @; simply opening a historical change never edits it.
func (a *App) editConflictRevision(p *ProjectUIState) {
	s := &p.ConflictUI
	if s.busy || !s.loaded || s.rev.Immutable || s.rev.CommitID == s.head.Commit {
		return
	}
	if !p.beginConflictWrite(a.tr.T("status.loading")) {
		return
	}
	head, rev, c, id, ctx := s.head, s.rev, p.Project.Client, p.ID, p.bgContext()
	s.busy = true
	a.goBG(func() {
		err := sameConflictHead(ctx, c, head)
		if err == nil {
			err = c.Edit(ctx, rev.CommitID+" & all() & conflicts()")
		}
		if err == nil {
			var h jj.ConflictHead
			h, err = c.ConflictHead(ctx)
			if err == nil && h.Commit != rev.CommitID {
				err = fmt.Errorf("selected revision is not the working copy")
			}
		}
		a.postUI(func() {
			s.busy = false
			p.endWrite()
			if a.projects[id] != p {
				return
			}
			if err != nil {
				s.err = err.Error()
				return
			}
			a.RefreshProject(p, true)
			a.openConflictView(p, rev)
		})
	})
}

// Verification snapshots the write and requires both logical change identity and removal of the exact path.
func verifyConflictResolved(ctx context.Context, c *jj.Client, head jj.ConflictHead, path string) (jj.ConflictHead, error) {
	h, err := c.ConflictHead(ctx)
	if err != nil {
		return h, err
	}
	if h.Change != head.Change {
		return h, fmt.Errorf("working-copy change switched; resolution not verified")
	}
	files, err := c.ConflictEntries(ctx, h.Commit)
	if err != nil {
		return h, err
	}
	for _, f := range files {
		if f.Path == path {
			return h, fmt.Errorf("JJ still reports a conflict at %s", path)
		}
	}
	return h, nil
}
func (a *App) finishConflictFile(p *ProjectUIState, tool string) {
	s := &p.ConflictUI
	if s.busy || s.selected < 0 || s.head.Commit != s.rev.CommitID {
		return
	}
	f := s.files[s.selected]
	var text, original string
	if tool == "manual" {
		if s.doc == nil {
			return
		}
		var err error
		text, err = s.doc.resultText()
		if err != nil {
			s.err = err.Error()
			return
		}
		original = s.doc.original
	} else if s.doc.dirty() {
		s.err = a.tr.T("conflict.draft")
		return
	}
	if !p.beginConflictWrite(a.tr.T("status.loading")) {
		return
	}
	c, root, head, id := p.Project.Client, p.Path, s.head, p.ID
	rev := s.rev
	ctx, cancel := context.WithCancel(p.bgContext())
	s.busy = true
	s.cancel = cancel
	s.err = ""
	a.goBG(func() {
		defer cancel()
		err := sameConflictHead(ctx, c, head)
		wroteManual := false
		if err == nil {
			if tool == "manual" {
				err = writeWorkspaceTextFile(root, f.Path, text, original)
				if err == nil {
					wroteManual = true
				}
			} else {
				err = c.ResolveConflictFile(ctx, head.Commit, f.Path, tool)
			}
		}
		var next jj.ConflictHead
		if err == nil {
			next, err = verifyConflictResolved(ctx, c, head, f.Path)
		}
		a.postUI(func() {
			s.busy = false
			s.cancel = nil
			p.endWrite()
			if a.projects[id] != p {
				return
			}
			a.RefreshProject(p, true)
			if err != nil {
				if wroteManual && next.Commit != "" && next.Change == head.Change {
					s.head = next
					s.rev.CommitID = next.Commit
					if s.doc != nil {
						s.doc.original = text
					}
				}
				s.err = err.Error()
				return
			}
			rev.CommitID = next.Commit
			s.doc = nil
			a.openConflictView(p, rev)
			s.notice = a.tr.Tf("conflict.verified", f.Path)
		})
	})
}
