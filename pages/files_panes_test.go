package pages

import (
	"testing"

	"example.com/garnish/docpage"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
)

// TestFilesOpenersMountDeclaredPanes checks the two openers garnish adds: each
// mounts an *EditorTabPane (toolbar + editor) whose child ids derive from the
// tab id, and the returned editor round-trips its source. Its docpage half is
// TestFilesTabPanesAreDeclared.
func TestFilesOpenersMountDeclaredPanes(t *testing.T) {
	f := unmountAtEnd(t, NewFiles())
	const src = "x\n"
	// GlimmerDoc, like Markdown, treats the trailing newline as a line
	// ending rather than an empty paragraph, so its Serialize drops it;
	// the content itself survives the pane wiring.
	paneCases := []struct{ ext, path, wantSrc string }{
		{".go", "a.go", "x\n"},
		{".gdoc", "c.gdoc", "x"},
	}
	for _, tc := range paneCases {
		open := f.docs.Options.Openers[tc.ext]
		if open == nil {
			t.Fatalf("%s: garnish registers no opener", tc.ext)
		}
		var view core.Widget
		var ed *editors.Editor
		view, ed = open(f.docs, "editor-"+tc.path, tc.path, src)
		defer ed.Close()
		p, ok := view.(*docpage.EditorTabPane)
		if !ok {
			t.Fatalf("%s: view is %T, want *EditorTabPane", tc.path, view)
		}
		want := []string{"editor-" + tc.path + "-toolbar", "editor-" + tc.path + "-doc"}
		if got := childIDs(p); !equalStrings(got, want) {
			t.Errorf("%s: children = %v, want %v", tc.path, got, want)
		}
		if p.Editor() != ed {
			t.Errorf("%s: pane editor is not the returned editor", tc.path)
		}
		if got := ed.Source(); got != tc.wantSrc {
			t.Errorf("%s: Source() = %q, want %q", tc.path, got, tc.wantSrc)
		}
	}
}
