package pages

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/localfs"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// TestFilesTabPanesAreDeclared checks that openEditorForPath mounts the
// declared pane cards: an *EditorTabPane (toolbar + editor) for Go,
// rich-text and GlimmerDoc tabs, a *ProseTabPane (toolbar + canvas +
// editor + comments) for markdown, and the bare editor for plain text.
// Each pane's child ids derive from the card id, and every returned
// editor round-trips its source.
func TestFilesTabPanesAreDeclared(t *testing.T) {
	f := &Files{}
	const src = "x\n"
	// GlimmerDoc, like Markdown, treats the trailing newline as a line
	// ending rather than an empty paragraph, so its Serialize drops it;
	// the content itself survives the pane wiring.
	paneCases := []struct{ path, wantSrc string }{
		{"a.go", "x\n"},
		{"c.gdoc", "x"},
		{"d.rtxt", "x\n"},
	}
	for _, tc := range paneCases {
		view, ed := f.openEditorForPath(tc.path, src)
		defer ed.Close()
		p, ok := view.(*EditorTabPane)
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

	view, ed := f.openEditorForPath("b.md", src)
	defer ed.Close()
	p, ok := view.(*ProseTabPane)
	if !ok {
		t.Fatalf("b.md: view is %T, want *ProseTabPane", view)
	}
	row, ok := core.FindByID(p, "editor-b.md-row").(*core.BaseWidget)
	if !ok {
		t.Fatalf("b.md: no -row container in the pane")
	}
	want := []string{"editor-b.md-canvas", "editor-b.md-comments"}
	if got := childIDs(row); !equalStrings(got, want) {
		t.Errorf("b.md: row children = %v, want %v", got, want)
	}
	if f.commentSrcs["editor-b.md-comments"] == nil {
		t.Errorf("b.md: comment source not registered under editor-b.md-comments")
	}
	if p.Editor() != ed {
		t.Errorf("b.md: pane editor is not the returned editor")
	}
	// Markdown and GlimmerDoc treat the trailing newline as a line ending
	// rather than an empty paragraph, so their Serialize drops it; the
	// content itself survives the pane wiring.
	if got := ed.Source(); got != "x" {
		t.Errorf("b.md: Source() = %q, want %q", got, "x")
	}

	view, ed = f.openEditorForPath("e.txt", src)
	defer ed.Close()
	if view != core.Widget(ed) {
		t.Fatalf("e.txt: view is %T, want the editor itself", view)
	}
	if got := ed.Source(); got != src {
		t.Errorf("e.txt: Source() = %q, want %q", got, src)
	}
}

// TestFilesPromptHidesOnFirstOpen checks that the "Double-click a file…"
// prompt stays in the tree but hides once the first file opens: the tab
// count goes 1, 2, then 0 on close, and files-editors-title still
// resolves (hidden) after the first open. Markdown tabs open clean (the
// editor reloads its baseline), so closing needs no confirm dialog.
func TestFilesPromptHidesOnFirstOpen(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.md", "b.md"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	prev, _ := os.Getwd()
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(prev) })

	f := NewFiles()
	f.UseFS(localfs.New(), filepath.ToSlash(root))
	f.Wire(func(string) {})
	fe := core.FindByID(f, "files-page-explorer").(*files.FileExplorer)
	tabs := core.FindByID(f, "files-editors-tabs").(*inputs.TabView)
	f.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	dblClick := func(label string) {
		rowIdx := -1
		for i, n := range fe.VisibleNodes() {
			if n.Label == label {
				rowIdx = i
				break
			}
		}
		if rowIdx < 0 {
			t.Fatalf("%s not in visible rows", label)
		}
		pos := render.Point{
			X: fe.Bounds().X + 100,
			Y: fe.Bounds().Y + fe.RowOffset + rowIdx*fe.RowHeightPx() + 5,
		}
		fe.OnDoubleClick(&core.MouseEvent{Pos: pos, Button: core.MouseButtonLeft})
		f.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	}

	dblClick("a.md")
	if got := tabs.Stack().Count(); got != 1 {
		t.Fatalf("want 1 tab after first open, got %d", got)
	}
	title := core.FindByID(f, "files-editors-title")
	if title == nil {
		t.Fatal("files-editors-title must still resolve after the first open")
	}
	if title.Base().IsVisible() {
		t.Error("files-editors-title still visible after the first open")
	}

	dblClick("b.md")
	if got := tabs.Stack().Count(); got != 2 {
		t.Fatalf("want 2 tabs after second open, got %d", got)
	}

	f.closeEditorTab(0)
	f.closeEditorTab(0)
	if got := tabs.Stack().Count(); got != 0 {
		t.Fatalf("want 0 tabs after closing both, got %d", got)
	}
}