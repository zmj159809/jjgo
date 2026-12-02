package uiapp

import (
	"bytes"
	"fmt"
	"path/filepath"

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
	p.FileTreeErr = ""
	root := p.Path
	a.goBG(func() {
		tree, err := listWorkspaceFiles(root)
		a.postUI(func() {
			if gen != p.FileTreeGen {
				return
			}
			p.FileTreeLoading = false
			if err != nil {
				p.FileTreeErr = err.Error()
				return
			}
			p.BrowserTreeData = tree
			p.BrowserSelectedRow = -1
			openAllTreeDirs(&p.BrowserTree, tree)
		})
	})
}

func (a *App) requestWorkspaceFile(p *ProjectUIState, rel string) {
	if p == nil || rel == "" || p.FileActivePath == rel {
		return
	}
	if doc := p.FileDocuments[p.FileActivePath]; doc != nil && doc.Editor.Buffer != nil && doc.Editor.Buffer.Modified() {
		p.FilePromptTarget = p.FileActivePath
		p.FilePendingPath = rel
		p.FileCloseAfterPrompt = false
		p.FilePromptOpen = true
		return
	}
	a.openWorkspaceFile(p, rel)
}

func (a *App) openWorkspaceFile(p *ProjectUIState, rel string) {
	rel = filepath.ToSlash(rel)
	if doc := p.FileDocuments[rel]; doc != nil {
		p.FileActivePath = rel
		p.FileEditorErr = ""
		return
	}
	text, readOnlyNote, err := readWorkspaceTextFile(p.Path, rel)
	if err != nil {
		p.FileEditorErr = err.Error()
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
}

func (a *App) saveWorkspaceFile(p *ProjectUIState, rel string) error {
	doc := p.FileDocuments[rel]
	if doc == nil || doc.Editor.Buffer == nil {
		return fmt.Errorf("file is not open")
	}
	if doc.Editor.ReadOnly {
		return fmt.Errorf("%s", doc.ReadOnlyNote)
	}
	var out bytes.Buffer
	if _, err := doc.Editor.Buffer.WriteTo(&out); err != nil {
		return err
	}
	if err := writeWorkspaceTextFile(p.Path, rel, out.String(), doc.Original); err != nil {
		return err
	}
	doc.Original = out.String()
	doc.Editor.Buffer.MarkSaved()
	a.RefreshProject(p, true)
	return nil
}

func (a *App) closeWorkspaceFileTab(p *ProjectUIState, rel string) {
	if p == nil || p.FileDocuments[rel] == nil {
		return
	}
	doc := p.FileDocuments[rel]
	if doc.Editor.Buffer != nil && doc.Editor.Buffer.Modified() {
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
}

func (a *App) resolveWorkspaceFilePrompt(p *ProjectUIState, action string) {
	if p == nil || !p.FilePromptOpen {
		return
	}
	target := p.FilePromptTarget
	doc := p.FileDocuments[target]
	switch action {
	case "cancel":
		p.BrowserSelectedRow = -1
		a.selectOutlinePath(&p.BrowserTree, &p.BrowserSelectedRow, p.FileActivePath)
		p.FilePromptOpen = false
		p.FilePendingPath = ""
		p.FilePromptTarget = ""
		p.FileCloseAfterPrompt = false
		return
	case "save":
		if err := a.saveWorkspaceFile(p, target); err != nil {
			p.FileEditorErr = err.Error()
			return
		}
	case "discard":
		if doc != nil && !p.FileCloseAfterPrompt {
			text, readOnlyNote, err := readWorkspaceTextFile(p.Path, target)
			if err != nil {
				p.FileEditorErr = err.Error()
				return
			}
			doc.ReadOnlyNote = readOnlyNote
			doc.Original = text
			doc.Editor.ReadOnly = readOnlyNote != ""
			doc.Editor.Buffer.Reset(text)
		}
	default:
		return
	}
	pending := p.FilePendingPath
	closeTarget := p.FileCloseAfterPrompt
	p.FilePromptOpen = false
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
}

func workspaceFileDisplayName(rel string, modified bool) string {
	label := filepath.Base(rel)
	if modified {
		label += " •"
	}
	return label
}
