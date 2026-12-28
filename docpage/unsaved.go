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
	for _, ed := range p.editorByPath {
		if ed != nil && ed.IsDirty() {
			return true
		}
	}
	return false
}

// DirtyEditorPaths returns the paths of every open editor whose text has unsaved edits, in
// pathname order for a stable prompt. Empty when everything is saved.
func (p *Page) DirtyEditorPaths() []string {
	var out []string
	for path, ed := range p.editorByPath {
		if ed != nil && ed.IsDirty() {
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
		if ed := p.editorByPath[file]; ed.Source() != ed.SavedSource() {
			out = append(out, UnsavedText{file, ed.SavedSource(), ed.Source()})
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
