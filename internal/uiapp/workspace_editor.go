package uiapp

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

type workspaceFileDocument struct {
	Editor       editor.State
	ReadOnlyNote string
	Original     string
}

func (a *App) loadWorkspaceFileTree(p *ProjectUIState, force bool) {
	if p == nil || p.Path == "" || p.FileTreeLoading {
		return
	}
	if !force && p.FileTreeGen != 0 {
		return
	}
	p.FileTreeGen++
	gen := p.FileTreeGen
	p.FileTreeLoading = true
	p.FileTreeFolderLoading = false
	p.FileTreeErr = ""
	root := p.Path
	ctx, runner := p.bgContext(), a.runner
	a.goBG(func() {
		tree, err := listWorkspaceFiles(root, ".")
		if err == nil {
			tree.tracking = runner.WorkspaceTracking(ctx, root)
			tree.statuses = tree.tracking.Statuses(ctx, tree.roots)
		}
		a.postUI(func() {
			if gen != p.FileTreeGen || a.isProjectClosed(p) {
				return
			}
			p.FileTreeLoading = false
			if err != nil {
				p.FileTreeErr = err.Error()
				p.bumpData()
				return
			}
			p.BrowserTreeData = tree
			p.BrowserSelectedRow = -1
			p.bumpData()
			a.loadWorkspaceFolder(p)
		})
	})
}

func (a *App) loadWorkspaceFolder(p *ProjectUIState) {
	if p.FileTreeLoading || p.FileTreeFolderLoading {
		return
	}
	openSet := ensureSet(&p.BrowserTreeOpen)
	var folder string
	for _, open := range openSet.PeekKeys() {
		if children, ok := p.BrowserTreeData.children[open]; ok && children == nil {
			folder = open
			break
		}
	}
	if folder == "" {
		return
	}
	p.FileTreeFolderLoading = true
	gen, root := p.FileTreeGen, p.Path
	ctx, tracking := p.bgContext(), p.BrowserTreeData.tracking
	a.goBG(func() {
		tree, err := listWorkspaceFiles(root, folder)
		if err == nil {
			tree.statuses = tracking.Statuses(ctx, tree.roots)
		}
		a.postUI(func() {
			if gen != p.FileTreeGen || a.isProjectClosed(p) {
				return
			}
			p.FileTreeFolderLoading = false
			if err != nil {
				p.FileTreeErr = err.Error()
				tree.roots = []string{}
			}
			p.BrowserTreeData.children[folder] = tree.roots
			maps.Copy(p.BrowserTreeData.children, tree.children)
			maps.Copy(p.BrowserTreeData.byPath, tree.byPath)
			maps.Copy(p.BrowserTreeData.statuses, tree.statuses)
			p.bumpData()
			a.loadWorkspaceFolder(p)
		})
	})
}

func (a *App) requestWorkspaceFile(p *ProjectUIState, rel string) {
	if p == nil || rel == "" || p.FileActivePath == rel {
		return
	}
	if doc := p.FileDocuments[p.FileActivePath]; doc != nil && doc.Editor.Buffer != nil && doc.Editor.Buffer.Modified() {
		p.FileEditorErr = ""
		p.FilePromptTarget = p.FileActivePath
		p.FilePendingPath = rel
		p.FileCloseAfterPrompt = false
		p.FilePromptOpen = true
		if p.FilePromptOpenSig != nil {
			p.FilePromptOpenSig.Set(true)
		}
		p.bumpData()
		return
	}
	a.openWorkspaceFile(p, rel)
}

func (a *App) openWorkspaceFile(p *ProjectUIState, rel string) {
	if p == nil || p.Path == "" || rel == "" {
		return
	}
	rel = filepath.ToSlash(rel)
	if doc := p.FileDocuments[rel]; doc != nil {
		p.FileActivePath = rel
		p.FileEditorErr = ""
		p.bumpData()
		return
	}
	p.FileEditorGen++
	gen := p.FileEditorGen
	p.FileEditorBusy = true
	p.FileEditorErr = ""
	root, id := p.Path, p.ID
	a.goBG(func() {
		text, readOnlyNote, err := readWorkspaceTextFile(root, rel)
		a.postUI(func() {
			if p.Path != root || (id != "" && p.Project != nil && a.projects[id] != p) {
				return
			}
			if gen != p.FileEditorGen {
				return
			}
			p.FileEditorBusy = false
			if err != nil {
				p.FileEditorErr = err.Error()
				p.bumpData()
				return
			}
			if existing := p.FileDocuments[rel]; existing != nil {
				p.FileActivePath = rel
				p.FileEditorErr = ""
				p.bumpData()
				return
			}
			doc := &workspaceFileDocument{ReadOnlyNote: readOnlyNote, Original: text}
			doc.Editor.Buffer = editor.NewBuffer(text)
			doc.Editor.ReadOnly = readOnlyNote != ""
			doc.Editor.LineNumbers = editor.LineNumbersRelative
			if lang := editor.LanguageFor(rel); lang != nil {
				doc.Editor.Buffer.SetLanguage(lang)
			}
			if p.FileDocuments == nil {
				p.FileDocuments = make(map[string]*workspaceFileDocument)
			}
			p.FileDocuments[rel] = doc
			p.FileTabs = append(p.FileTabs, rel)
			p.FileActivePath = rel
			p.FileEditorErr = ""
			p.bumpData()
		})
	})
}

func workspaceBufferText(buf *editor.Buffer) (string, error) {
	var out strings.Builder
	out.Grow(buf.Len())
	if _, err := buf.WriteTo(&out); err != nil {
		return "", err
	}
	return out.String(), nil
}

type stringEqWriter struct {
	want string
	off  int
}

func (w *stringEqWriter) Write(p []byte) (int, error) {
	end := w.off + len(p)
	if end > len(w.want) || string(p) != w.want[w.off:end] {
		return 0, io.ErrShortWrite
	}
	w.off = end
	return len(p), nil
}

func workspaceBufferEquals(buf *editor.Buffer, want string) bool {
	if buf.Len() != len(want) {
		return false
	}
	w := stringEqWriter{want: want}
	_, err := buf.WriteTo(&w)
	return err == nil && w.off == len(want)
}

func (a *App) saveWorkspaceFile(p *ProjectUIState, rel string, onSaved func()) {
	if p == nil || p.FileEditorBusy {
		return
	}
	doc := p.FileDocuments[rel]
	if doc == nil || doc.Editor.Buffer == nil {
		p.FileEditorErr = fmt.Errorf("file is not open").Error()
		return
	}
	if doc.Editor.ReadOnly {
		p.FileEditorErr = doc.ReadOnlyNote
		return
	}
	savedVersion := doc.Editor.Buffer.Version()
	text, err := workspaceBufferText(doc.Editor.Buffer)
	if err != nil {
		p.FileEditorErr = err.Error()
		return
	}
	expectedOriginal := doc.Original
	root, id := p.Path, p.ID
	p.FileEditorBusy = true
	p.FileEditorErr = ""
	a.goBG(func() {
		err := writeWorkspaceTextFile(root, rel, text, expectedOriginal)
		a.postUI(func() {
			if p.Path != root || (id != "" && p.Project != nil && a.projects[id] != p) {
				return
			}
			p.FileEditorBusy = false
			if err != nil {
				p.FileEditorErr = err.Error()
				p.bumpData()
				return
			}
			doc.Original = text
			if doc.Editor.Buffer.Version() == savedVersion || workspaceBufferEquals(doc.Editor.Buffer, text) {
				doc.Editor.Buffer.MarkSaved()
			}
			p.FileEditorErr = ""
			p.bumpData()
			a.RefreshProject(p, true)
			if onSaved != nil {
				onSaved()
			}
		})
	})
}

func (a *App) closeWorkspaceFileTab(p *ProjectUIState, rel string) {
	if p == nil || p.FileDocuments[rel] == nil {
		return
	}
	doc := p.FileDocuments[rel]
	if doc.Editor.Buffer != nil && doc.Editor.Buffer.Modified() {
		p.FileEditorErr = ""
		p.FilePromptTarget = rel
		p.FilePendingPath = ""
		if rel == p.FileActivePath {
			for i := len(p.FileTabs) - 1; i >= 0; i-- {
				if p.FileTabs[i] != rel {
					p.FilePendingPath = p.FileTabs[i]
					break
				}
			}
		}
		p.FileCloseAfterPrompt = true
		p.FilePromptOpen = true
		if p.FilePromptOpenSig != nil {
			p.FilePromptOpenSig.Set(true)
		}
		p.bumpData()
		return
	}
	a.removeWorkspaceFileTab(p, rel)
}

func (a *App) removeWorkspaceFileTab(p *ProjectUIState, rel string) {
	delete(p.FileDocuments, rel)
	for i, path := range p.FileTabs {
		if path == rel {
			p.FileTabs = append(p.FileTabs[:i], p.FileTabs[i+1:]...)
			break
		}
	}
	if p.FileActivePath == rel {
		p.FileActivePath = ""
		if len(p.FileTabs) > 0 {
			p.FileActivePath = p.FileTabs[len(p.FileTabs)-1]
		}
	}
	p.bumpData()
}

func (a *App) finishWorkspaceFilePrompt(p *ProjectUIState, target string, doc *workspaceFileDocument, pending string, closeTarget bool) {
	p.FilePromptOpen = false
	if p.FilePromptOpenSig != nil {
		p.FilePromptOpenSig.Set(false)
	}
	p.FilePendingPath = ""
	p.FilePromptTarget = ""
	p.FileCloseAfterPrompt = false
	if closeTarget {
		a.removeWorkspaceFileTab(p, target)
	}
	if pending != "" {
		a.openWorkspaceFile(p, pending)
	} else if !closeTarget && doc != nil {
		p.FileActivePath = target
	}
	p.bumpData()
}

func (a *App) resolveWorkspaceFilePrompt(p *ProjectUIState, action string) {
	if p == nil || !p.FilePromptOpen || p.FileEditorBusy {
		return
	}
	target := p.FilePromptTarget
	doc := p.FileDocuments[target]
	pending := p.FilePendingPath
	closeTarget := p.FileCloseAfterPrompt
	switch action {
	case "cancel":
		p.BrowserSelectedRow = -1
		if p.BrowserSelectedPathSig != nil {
			p.BrowserSelectedPathSig.Set(p.FileActivePath)
		}
		p.FilePromptOpen = false
		if p.FilePromptOpenSig != nil {
			p.FilePromptOpenSig.Set(false)
		}
		p.FilePendingPath = ""
		p.FilePromptTarget = ""
		p.FileCloseAfterPrompt = false
		p.bumpData()
		return
	case "save":
		a.saveWorkspaceFile(p, target, func() {
			a.finishWorkspaceFilePrompt(p, target, doc, pending, closeTarget)
		})
		return
	case "discard":
		if doc != nil && !closeTarget {
			root, id := p.Path, p.ID
			p.FileEditorBusy = true
			p.FileEditorErr = ""
			a.goBG(func() {
				text, readOnlyNote, err := readWorkspaceTextFile(root, target)
				a.postUI(func() {
					if p.Path != root || (id != "" && p.Project != nil && a.projects[id] != p) {
						return
					}
					p.FileEditorBusy = false
					if errors.Is(err, fs.ErrNotExist) {
						p.FileEditorErr = ""
						a.finishWorkspaceFilePrompt(p, target, doc, pending, true)
						return
					}
					if err != nil {
						p.FileEditorErr = err.Error()
						return
					}
					doc.ReadOnlyNote = readOnlyNote
					doc.Original = text
					doc.Editor.ReadOnly = readOnlyNote != ""
					doc.Editor.Buffer.Reset(text)
					p.FileEditorErr = ""
					a.finishWorkspaceFilePrompt(p, target, doc, pending, closeTarget)
				})
			})
			return
		}
		a.finishWorkspaceFilePrompt(p, target, doc, pending, closeTarget)
		return
	default:
		return
	}
}

func workspaceFileDisplayName(rel string, modified bool) string {
	label := filepath.Base(rel)
	if modified {
		label += " •"
	}
	return label
}
