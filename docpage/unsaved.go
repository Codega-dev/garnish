package docpage

import (
	"path"
	"sort"

	"github.com/ricochet2200/glimmer/editors/docx"
	"github.com/ricochet2200/glimmer/files"
)

// This file is the page's half of the unsaved-changes flow: what is dirty. The
// prompt a dirty tab shows when it closes is confirmCloseEditorTab. A host that
// guards its window adds HasUnsavedChanges and DirtyEditorPaths to its own. One whose
// person goes without being asked keeps UnsavedTexts for them, and has BringBack show
// them again.

// HasUnsavedChanges reports whether any open file editor has unsaved edits, or a
// comment or suggestion, of a closed tab too, is not stored yet.
func (p *Page) HasUnsavedChanges() bool {
	if len(p.unstored()) > 0 {
		return true
	}
	for path := range p.editorByPath {
		if p.unsaved(path) {
			return true
		}
	}
	return false
}

// unsaved reports whether the document open on path has edits that are not saved. What is
// typed in its source view and not in the document yet is one.
func (p *Page) unsaved(path string) bool {
	ed, v := p.editorByPath[path], p.paneOf(path)
	return ed != nil && (ed.IsDirty() || v != nil && v.sourceWaiting())
}

// takeSource puts what is typed in the source view of path into the document, before that
// is saved. It reports false when that cannot be: the view says why.
func (p *Page) takeSource(path string) bool {
	v := p.paneOf(path)
	return v == nil || v.commitSource()
}

// DirtyEditorPaths returns the paths of every open editor whose text has unsaved edits, in
// pathname order for a stable prompt. Empty when everything is saved.
func (p *Page) DirtyEditorPaths() []string {
	var out []string
	for path := range p.editorByPath {
		if p.unsaved(path) {
			out = append(out, path)
		}
	}
	sort.Strings(out)
	return out
}

// UnsavedText is the text of a document that is not saved.
type UnsavedText struct {
	Path string
	Base string // the text that was loaded or saved last
	Mine string // the text with the edits
}

// UnsavedTexts returns the text of every tab that is not saved, in the order of
// DirtyEditorPaths. Suggestions that are not stored are not in it.
func (p *Page) UnsavedTexts() []UnsavedText {
	var out []UnsavedText
	for _, file := range p.DirtyEditorPaths() {
		ed := p.editorByPath[file]
		var mine string
		if p.takeSource(file) {
			mine = ed.Source()
		} else {
			mine = p.paneOf(file).SourceEditor().Source()
		}
		if mine != ed.SavedSource() {
			out = append(out, UnsavedText{file, ed.SavedSource(), mine})
		}
	}
	return out
}

// BringBack opens the document of u and puts u's edits into it, not saved: they are one
// step to undo. Where somebody else has changed the same place meanwhile, both show as a
// suggestion, by the person. done runs once the edits are in the tab.
//
// **On error:** done gets it, and the edits are in no tab: whoever has u keeps it.
func (p *Page) BringBack(u UnsavedText, done func(error)) {
	p.openWith(files.FileEntry{Path: u.Path, Name: path.Base(u.Path)}, func(err error) {
		if err == nil {
			err = p.putBack(u)
		}
		done(err)
	})
}

func (p *Page) putBack(u UnsavedText) error {
	ed := p.editorByPath[u.Path]
	was, dirty := ed.SavedSource(), ed.IsDirty()
	_, err := ed.ApplyIncoming(u.Base, u.Mine, ed.Author)
	if _, binary := ed.Flavor.(*docx.DocxFlavor); err == nil || binary || dirty {
		return err
	}
	// The two cannot be shown in one text, so the tab has the person's.
	if live := p.collabSessions[u.Path]; live != nil {
		live.Close()
		delete(p.collabSessions, u.Path)
	}
	p.reloadWith(u.Path, ed, u.Mine, nil)
	ed.MarkSavedAs(was)
	if was != u.Base {
		p.notify.Warning(openTopic+u.Path, u.Path+" was changed by somebody else before your text was saved. The tab has your text only: compare the two before you save.")
	}
	return nil
}
