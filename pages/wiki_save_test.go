package pages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// dirtyWikiViewer reloads the viewer and types one character, so the editor
// is dirty the way a user edit leaves it.
func dirtyWikiViewer(t *testing.T, w *Wiki, src string) *editors.Editor {
	t.Helper()
	raw := core.FindByID(w, "wiki-viewer")
	ed, ok := raw.(*editors.Editor)
	if !ok || ed == nil {
		t.Fatalf("wiki tree has no wiki-viewer editor")
	}
	ed.Reload(src)
	leaves := editors.LeavesInOrder(ed.Doc)
	if len(leaves) == 0 {
		t.Fatalf("viewer doc has no leaves to edit")
	}
	ed.InsertText(editors.Position{NodeID: leaves[0].NodeID(), Offset: 0}, "X")
	if !ed.IsDirty() {
		t.Fatalf("viewer should be dirty after InsertText")
	}
	return ed
}

func wikiSaveButton(t *testing.T, w *Wiki) *inputs.Button {
	t.Helper()
	raw := core.FindByID(w, "wiki-save")
	b, ok := raw.(*inputs.Button)
	if !ok || b == nil {
		t.Fatalf("wiki tree has no wiki-save button")
	}
	return b
}

func wikiStatusText(w *Wiki) string {
	raw := core.FindByID(w, "wiki-pdf-status")
	if l, ok := raw.(*inputs.Label); ok && l != nil {
		return l.Text
	}
	return ""
}

// TestWikiSaveEnvOverrideRoundTrip covers the scripted save: the current
// slug's body lands in the file, dirty clears, and the status reports it.
func TestWikiSaveEnvOverrideRoundTrip(t *testing.T) {
	w := NewWiki()
	w.curSlug = "notes/todo"
	ed := dirtyWikiViewer(t, w, "# Todo\n\n- [ ] write\n")
	w.ensureWikiPDFToolbar()
	w.wireWikiSave(ed)

	out := filepath.Join(t.TempDir(), "todo.md")
	t.Setenv(wikiSaveEnv, out)
	w.persistWikiPage("", ed.Source())

	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	if string(raw) != ed.Source() {
		t.Errorf("saved body = %q, want viewer source", raw)
	}
	if ed.IsDirty() {
		t.Errorf("editor still dirty after successful save")
	}
	if got := wikiStatusText(w); got != "Saved notes/todo." {
		t.Errorf("status = %q, want Saved notes/todo.", got)
	}
	if b := wikiSaveButton(t, w); b.Enabled {
		t.Errorf("save button still enabled after successful save")
	}
}

// TestWikiSaveDisconnectedKeepsDirty covers the failure rule: with no
// plugin client and no override, the edit stays dirty and the failure
// surfaces in the status line.
func TestWikiSaveDisconnectedKeepsDirty(t *testing.T) {
	w := NewWiki()
	w.curSlug = "notes/todo"
	ed := dirtyWikiViewer(t, w, "# Todo\n")
	w.ensureWikiPDFToolbar()
	w.wireWikiSave(ed)
	t.Setenv(wikiSaveEnv, "")

	w.persistWikiPage("", ed.Source())

	if !ed.IsDirty() {
		t.Errorf("editor clean after failed save: edits would be silently dropped")
	}
	if got := wikiStatusText(w); !strings.Contains(got, "not connected") {
		t.Errorf("status = %q, want the not-connected failure", got)
	}
	if b := wikiSaveButton(t, w); !b.Enabled {
		t.Errorf("save button disabled while edits are unsaved")
	}
}

// TestWikiSaveEmptySlugIsNoop covers the no-page state: nothing to save,
// nothing written, editor untouched.
func TestWikiSaveEmptySlugIsNoop(t *testing.T) {
	w := NewWiki()
	w.curSlug = ""
	ed := dirtyWikiViewer(t, w, "# Untitled\n")
	w.ensureWikiPDFToolbar()
	w.wireWikiSave(ed)
	out := filepath.Join(t.TempDir(), "noop.md")
	t.Setenv(wikiSaveEnv, out)

	w.persistWikiPage("", ed.Source())

	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("save with empty slug wrote %s", out)
	}
	if got := wikiStatusText(w); got != "Nothing to save." {
		t.Errorf("status = %q, want Nothing to save.", got)
	}
	if !ed.IsDirty() {
		t.Errorf("empty-slug save cleared dirty")
	}
}

// TestWikiSave_EnvSaveDoesNotRide is the regression test for scripted
// saves leaking into drafts: the file override bypasses the plugin, so it
// must leave the editor's draft riding exactly as it was.
func TestWikiSave_EnvSaveDoesNotRide(t *testing.T) {
	w := NewWiki()
	w.curSlug = "notes/todo"
	w.worktree = "wt-keep"
	ed := dirtyWikiViewer(t, w, "# Todo\n")
	w.ensureWikiPDFToolbar()
	w.wireWikiSave(ed)
	out := filepath.Join(t.TempDir(), "todo.md")
	t.Setenv(wikiSaveEnv, out)

	w.persistWikiPage("", ed.Source())

	if w.worktree != "wt-keep" {
		t.Errorf("worktree = %q after scripted save, want wt-keep", w.worktree)
	}
	if got := wikiStatusText(w); got != "Saved notes/todo." {
		t.Errorf("status = %q, want Saved notes/todo.", got)
	}
}

// TestWikiSaveButtonFollowsDirty covers the button contract: live only
// with unsaved edits, announcing them in the status line.
func TestWikiSaveButtonFollowsDirty(t *testing.T) {
	w := NewWiki()
	ed := dirtyWikiViewer(t, w, "# Title\n\nBody.\n")
	w.ensureWikiPDFToolbar()
	w.wireWikiSave(ed)

	// wireWikiSave ran after the edit, so drive one more transition.
	ed.MarkSaved()
	if b := wikiSaveButton(t, w); b.Enabled {
		t.Errorf("save button enabled on a clean editor")
	}
	leaves := editors.LeavesInOrder(ed.Doc)
	ed.InsertText(editors.Position{NodeID: leaves[0].NodeID(), Offset: 0}, "Y")
	if b := wikiSaveButton(t, w); !b.Enabled {
		t.Errorf("save button disabled with unsaved edits")
	}
	if got := wikiStatusText(w); got != "Unsaved changes." {
		t.Errorf("status = %q, want Unsaved changes.", got)
	}
}
