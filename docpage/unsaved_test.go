package docpage

import (
	"testing"

	"github.com/ricochet2200/glimmer/editors"
)

// TestFiles_HasUnsavedChangesTracksEditors guards the editor half of the
// close aggregate: an edit dirties the page, MarkSaved clears it, and the
// dirty path list names the file.
func TestFiles_HasUnsavedChangesTracksEditors(t *testing.T) {
	f := New()
	if f.HasUnsavedChanges() {
		t.Fatalf("files page with no editors should be clean")
	}
	const path = "notes.txt"
	_, ed, err := f.buildEditorTab(path, "hello")
	if err != nil {
		t.Fatalf("buildEditorTab: %v", err)
	}
	f.openEditors[path] = 0
	f.editorByPath[path] = ed

	ed.InsertText(editors.FirstPosition(ed.Doc), " world")
	if !f.HasUnsavedChanges() {
		t.Errorf("files page should report unsaved changes after an edit")
	}
	if got := f.DirtyEditorPaths(); len(got) != 1 || got[0] != path {
		t.Errorf("want dirty paths [%s], got %v", path, got)
	}
	ed.MarkSaved()
	if f.HasUnsavedChanges() {
		t.Errorf("files page should be clean after MarkSaved")
	}
}
