package pages

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/localfs"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestFilesEditorOpensIntoDeclaredTree pins the declared-editor reuse: both
// opens land in files-editor-document-editor with the flavor switched per
// extension, and the declared comment rail toggles between the Discussion
// (Markdown) and the note (plain text).
func TestFilesEditorOpensIntoDeclaredTree(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("# A"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("plain\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	fe := unmountAtEnd(t, NewFilesEditor())
	fe.UseFS(localfs.New(), filepath.ToSlash(dir))
	fe.Wire(nil)

	note, ok := core.FindByID(fe, "files-editor-comments-note").(*inputs.Label)
	if !ok || note == nil {
		t.Fatal("files-editor-comments-note not found")
	}
	disc, ok := core.FindByID(fe, "files-editor-comments").(*inputs.Discussion)
	if !ok || disc == nil {
		t.Fatal("files-editor-comments not found")
	}
	if note.IsVisible() {
		t.Error("comments note should start hidden")
	}
	if disc.IsVisible() {
		t.Error("comments Discussion should start hidden")
	}

	fe.openPath(filepath.ToSlash(filepath.Join(dir, "a.md")))

	declared, ok := core.FindByID(fe, "files-editor-document-editor").(*editors.Editor)
	if !ok || declared == nil {
		t.Fatal("files-editor-document-editor not found")
	}
	if fe.ed != declared {
		t.Error("a.md should open into the declared editor")
	}
	if _, ok := fe.ed.Flavor.(editors.MarkdownFlavor); !ok {
		t.Errorf("a.md flavor = %T, want editors.MarkdownFlavor", fe.ed.Flavor)
	}
	if !disc.IsVisible() {
		t.Error("Discussion should be visible for Markdown")
	}
	if note.IsVisible() {
		t.Error("comments note should be hidden for Markdown")
	}
	if card2, ok := core.FindByID(fe, "files-editor-card-2").(*inputs.Card); !ok || card2 == nil {
		t.Error("files-editor-card-2 missing")
	} else if card2.IsVisible() {
		t.Error("files-editor-card-2 should be hidden once a document is open")
	}

	first := fe.ed
	fe.openPath(filepath.ToSlash(filepath.Join(dir, "b.txt")))
	if fe.ed != first {
		t.Error("b.txt should reuse the same declared editor")
	}
	if got := fe.ed.Source(); got != "plain\n" {
		t.Errorf("b.txt Source = %q, want %q", got, "plain\n")
	}
	if !note.IsVisible() {
		t.Error("comments note should be visible for plain text")
	}
	if disc.IsVisible() {
		t.Error("Discussion should be hidden for plain text")
	}

	card, ok := core.FindByID(fe, "files-editor-card").(*inputs.Card)
	if !ok || card == nil {
		t.Fatal("files-editor-card not found")
	}
	found := false
	for _, child := range card.Body().Children() {
		if child == core.Widget(declared) {
			found = true
			break
		}
	}
	if !found {
		t.Error("files-editor-card should hold the declared editor")
	}
	if w := core.FindByID(fe, "files-editor-doc"); w != nil {
		t.Errorf("files-editor-doc must not resolve, found %T", w)
	}
}
