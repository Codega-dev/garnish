package docpage

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/localfs"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// TestFilesTabPanesAreDeclared checks that openEditorForPath mounts the
// declared pane cards: an *EditorTabPane (toolbar + editor) for
// rich-text tabs, a *ProseTabPane (toolbar + canvas +
// editor + comments) for markdown, and the bare editor for plain text.
// Each pane's child ids derive from the card id, and every returned
// editor round-trips its source.
func TestFilesTabPanesAreDeclared(t *testing.T) {
	f := &Page{}
	const src = "x\n"
	paneCases := []struct{ path, wantSrc string }{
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

	f := New()
	f.UseFS(localfs.New(), filepath.ToSlash(root))
	f.Wire(nil)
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

// laidOut runs frames of a pane w by h pixels until its layout has settled.
func laidOut(p *ProseTabPane, w, h int) {
	for range 4 {
		p.Measure(render.Constraints{MaxW: w, MaxH: h})
		p.Layout(render.Rect{W: w, H: h})
		p.OnUpdate()
	}
}

// The count beside the margin's filter is whole, however long it is.
func TestTheMarginsCountFits(t *testing.T) {
	f := &Page{}
	view, ed := f.openEditorForPath("b.md", "Some words here.")
	defer ed.Close()
	p := unmountAtEnd(t, view.(*ProseTabPane))
	for range 3 {
		ed.Comments.Add(editors.AnchorForDoc(ed.Doc), "u", "hi")
	}
	f.commentSrcs["editor-b.md-comments"].Reload()
	p.Comments().SetFilters([]inputs.ComboOption{{Label: "All"}, {Value: "c", Label: "Comments"}})
	p.Comments().Update()
	if !core.FindByID(p, "editor-b.md-comments.thread-bar").Base().IsVisible() {
		t.Fatal("the margin shows no filter")
	}
	count := core.FindByID(p, "editor-b.md-comments.thread-count").(*inputs.Label)
	for _, text := range []string{"3 comments", "3 comments, 3 suggestions", "128 comments, 256 suggestions"} {
		count.SetText(text)
		for _, w := range []int{500, 700, 860, 1600} {
			laidOut(p, w, 600)
			b, m := count.Bounds(), p.Comments().Bounds()
			if b.W <= 0 || b.X+b.W > m.X+m.W || b.H < count.Measure(render.Constraints{MaxW: b.W}).H {
				t.Errorf("%q in a pane of %d: the count has %v of the margin's %v", text, w, b, m)
			}
		}
	}
}

// With the front-matter panel open in a small window the document's foot can be
// scrolled to; with room for both, no scrollbar takes any.
func TestASmallPaneScrolls(t *testing.T) {
	f := &Page{}
	view, ed := f.openEditorForPath("b.md", "Text.")
	defer ed.Close()
	p := unmountAtEnd(t, view.(*ProseTabPane))
	canvas := core.FindByID(p, "editor-b.md-canvas").(*inputs.Container)
	p.Meta().SetVisible(true)
	p.Meta().Base().SetFixedSize(0, 300)
	if laidOut(p, 900, 360); !canvas.ScrollsY() {
		t.Error("the foot of the document is cut off")
	}
	if laidOut(p, 900, 900); canvas.ScrollsY() {
		t.Error("the pane scrolls with room for everything")
	}
	laidOut(p, 900, 360)
	p.Meta().SetVisible(false)
	if laidOut(p, 900, 360); canvas.ScrollsY() {
		t.Error("the pane scrolls without the panel")
	}
}

// A document in the editor's Page variant is the pane: no mat around it and no
// frame. In a Field, the default, it is a sheet on the mat.
func TestAPageFillsItsPane(t *testing.T) {
	for _, page := range []bool{false, true} {
		f := &Page{Options: Options{ConfigureMarkdown: func(m MarkdownSetup) {
			if page {
				m.Editor.SetVariant(theme.EditorPage)
			}
		}}}
		view, ed := f.openEditorForPath("b.md", "Text.")
		defer ed.Close()
		p := unmountAtEnd(t, view.(*ProseTabPane))
		laidOut(p, 900, 600)
		canvas := core.FindByID(p, "editor-b.md-canvas").(*inputs.Container)
		if got := ed.Bounds() == canvas.Bounds(); got != page {
			t.Errorf("page %v: the document is at %v in a pane at %v", page, ed.Bounds(), canvas.Bounds())
		}
	}
}

// Above a document that fills its pane the front matter is a strip from side to side
// with a line below it; above a sheet of paper it is a card, without the line.
func TestFrontMatterAboveAPage(t *testing.T) {
	for _, full := range []bool{true, false} {
		p, _, _ := memPage(t, map[string]string{"/a.md": "---\ntitle: One\n---\nBody"}, Options{
			ConfigureMarkdown: func(m MarkdownSetup) {
				if full {
					m.Editor.SetVariant(theme.EditorPage)
				}
				m.Meta.SetVisible(true)
			},
		})
		p.OpenPath("/a.md")
		pane := p.paneOf("/a.md")
		pane.Update()
		p.Layout(render.Rect{W: 1200, H: 700})
		canvas := core.FindByID(p, "editor-/a.md-canvas").Base().Bounds()
		if got := pane.Meta().Bounds().W == canvas.W; got != full {
			t.Errorf("filling the pane %v: the front matter is %d wide of %d", full, pane.Meta().Bounds().W, canvas.W)
		}
		if got := visible(p, "editor-/a.md-meta-rule"); got != full {
			t.Errorf("filling the pane %v: the line below it shows is %v", full, got)
		}
	}
}
