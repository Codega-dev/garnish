package docpage

import "sort"

// This file is the page's half of the unsaved-changes flow: what is dirty. The
// prompt a dirty tab shows when it closes is confirmCloseEditorTab. A host that
// guards its window adds HasUnsavedChanges and DirtyEditorPaths to its own.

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
