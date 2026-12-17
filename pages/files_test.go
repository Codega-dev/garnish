package pages

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"example.com/garnish/app/localfs"
	"example.com/garnish/app/notify"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/editors/docx"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/gpu"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// TestFiles_DoubleClickGoFileAddsTab is the regression guard for the
// "double-click a .go file in the Files tab and nothing happens" bug.
// The test stands up a real Files page over a temp dir with a real .go
// file, then drives the FileExplorer's OnDoubleClick handler as the
// dispatcher would. After the call the TabView must contain a tab and
// the openEditors map must hold the path.
func TestFiles_DoubleClickGoFileAddsTab(t *testing.T) {
	root := t.TempDir()
	goPath := filepath.Join(root, "sample.go")
	if err := os.WriteFile(goPath, []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Files.Wire reads the working directory, not an arg, so chdir into
	// the fixture before wiring.
	prev, _ := os.Getwd()
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(prev) })

	f := NewFiles()
	f.UseFS(localfs.New(), filepath.ToSlash(root))
	f.Wire(nil)
	feW := core.FindByID(f, "files-page-explorer")
	fe, ok := feW.(*files.FileExplorer)
	if !ok {
		t.Fatalf("files-page-explorer not found / wrong type")
	}
	tabsW := core.FindByID(f, "files-editors-tabs")
	tabs := tabsW.(*inputs.TabView)

	// Lay out at a real size so RowH / row offsets are non-zero.
	f.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	// Locate the row index of sample.go in the visible-rows list, then
	// translate to a click position the dispatcher would synthesise.
	visible := fe.VisibleNodes()
	rowIdx := -1
	for i, n := range visible {
		if n.Label == "sample.go" {
			rowIdx = i
			break
		}
	}
	if rowIdx < 0 {
		t.Fatalf("sample.go not in visible rows; got %d rows", len(visible))
	}
	pos := render.Point{
		X: fe.Bounds().X + 100,
		Y: fe.Bounds().Y + fe.RowOffset + rowIdx*fe.RowHeightPx() + 5,
	}
	fe.OnDoubleClick(&core.MouseEvent{Pos: pos, Button: core.MouseButtonLeft})

	if got := tabs.Stack().Count(); got != 1 {
		t.Fatalf("expected 1 tab after double-click; got %d", got)
	}

	// Re-layout (AddTab may have grown the tab strip / moved the pane)
	// and draw so any post-add panic surfaces.
	f.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	img := ebiten.NewImage(800, 600)
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Draw panicked after AddTab: %v", r)
		}
	}()
	f.Draw(gpu.NewEbitenSurface(img))
}

// TestFiles_DocxOpenAndSaveRoundTrip guards the garnish↔glimmer .docx
// boundary: opening builds a docx-flavored editor tab from archive bytes,
// and persistEditor writes a readable archive back (not the markdown
// Source proxy).
func TestFiles_DocxOpenAndSaveRoundTrip(t *testing.T) {
	root := t.TempDir()
	fl := docx.DocxFlavor{}
	data, err := fl.SaveDocx(fl.Parse("# Hello\n\nWorld **bold**"))
	if err != nil {
		t.Fatalf("SaveDocx: %v", err)
	}
	docPath := filepath.Join(root, "hello.docx")
	if err := os.WriteFile(docPath, data, 0o644); err != nil {
		t.Fatal(err)
	}

	f := NewFiles()
	f.UseFS(localfs.New(), filepath.ToSlash(root))
	var notes []notify.Note
	f.Wire(notify.Func(func(n notify.Note) { notes = append(notes, n) }))

	view, ed, err := f.buildDocxEditorTab(docPath, data)
	if err != nil {
		t.Fatalf("buildDocxEditorTab: %v", err)
	}
	if view == nil || ed == nil {
		t.Fatal("buildDocxEditorTab returned nil view/editor")
	}
	if got := ed.Source(); got != "# Hello\n\nWorld **bold**" {
		t.Fatalf("opened Source = %q", got)
	}
	if kind := ed.FlavorKind(); kind != editors.FlavorKindDocx {
		t.Fatalf("FlavorKind = %d, want Docx", int(kind))
	}

	// Corrupt archives surface as open errors, not empty docs.
	if _, _, err := f.buildDocxEditorTab(docPath, []byte("garbage")); err == nil {
		t.Error("buildDocxEditorTab(garbage) should fail")
	}

	// Save writes a re-readable archive and clears dirty.
	f.editorByPath[docPath] = ed
	f.persistEditor(docPath, ed.Source())
	if len(notes) == 0 {
		t.Fatal("persistEditor reported no note")
	}
	if last := notes[len(notes)-1]; last.Kind != notify.Success ||
		last.Topic != "save:"+docPath || last.Text != "Saved "+docPath {
		t.Fatalf("last note = %+v, want Success on save:%s", last, docPath)
	}
	if ed.IsDirty() {
		t.Error("editor still dirty after save")
	}
	back, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	_, doc2, err := docx.OpenDocx(back)
	if err != nil {
		t.Fatalf("saved file does not reopen: %v", err)
	}
	if got := (editors.MarkdownFlavor{}).Serialize(doc2); got != ed.Source() {
		t.Errorf("reopened Source = %q, want %q", got, ed.Source())
	}
}

// TestFiles_DocxLiveFenceRoundTrip: a graph fence in a .docx opens as a
// live embed (not a code block) and survives a save with its body
// intact — the binding Word cannot show is still there for garnish.
// The save-time preview drawing is best-effort (headless render may fall
// back to code alone); the test pins liveness + body, not pixels.
func TestFiles_DocxLiveFenceRoundTrip(t *testing.T) {
	root := t.TempDir()
	src := "# Report\n\n```mermaid\ngraph TD\n  A-->B\n```\n"
	seed := docx.DocxFlavor{}
	data, err := seed.SaveDocx(seed.Parse(src))
	if err != nil {
		t.Fatalf("seed SaveDocx: %v", err)
	}
	docPath := filepath.Join(root, "graph.docx")
	if err := os.WriteFile(docPath, data, 0o644); err != nil {
		t.Fatal(err)
	}

	f := NewFiles()
	f.UseFS(localfs.New(), filepath.ToSlash(root))
	f.Wire(nil)

	_, ed, err := f.buildDocxEditorTab(docPath, data)
	if err != nil {
		t.Fatalf("buildDocxEditorTab: %v", err)
	}
	liveFenceBody := func(doc editors.Node) (string, bool) {
		for _, leaf := range editors.LeavesInOrder(doc) {
			eb, ok := leaf.(*editors.EmbedNode)
			if !ok || eb.Kind() != "fence" || eb.Renderer == nil {
				continue
			}
			if info, _ := eb.Attr("info").(string); info == "mermaid" {
				body, _ := eb.Attr("body").(string)
				return body, true
			}
		}
		return "", false
	}
	body, ok := liveFenceBody(ed.Doc)
	if !ok {
		t.Fatal("mermaid fence did not open live (no live fence embed)")
	}
	if body != "graph TD\n  A-->B" {
		t.Fatalf("fence body = %q", body)
	}

	// Save (snapshot provider runs headlessly; fallback is fine) and
	// reopen: the fence is live again with the same body.
	f.editorByPath[docPath] = ed
	f.persistEditor(docPath, ed.Source())
	back, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	_, ed2, err := f.buildDocxEditorTab(docPath, back)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	body2, ok := liveFenceBody(ed2.Doc)
	if !ok {
		t.Fatal("mermaid fence did not reopen live")
	}
	if body2 != body {
		t.Errorf("reopened body = %q, want %q", body2, body)
	}
}

// TestFiles_DocxFenceSnapshotEdges: the save-time preview provider is
// total — nil editors, fenceless docs, and body mismatches yield nil
// (code fallback), never a panic — and a live graph widget headlessly
// renders to bounded pixels.
func TestFiles_DocxFenceSnapshotEdges(t *testing.T) {
	if got := docxFenceSnapshot(nil, "mermaid", "x"); got != nil {
		t.Error("nil editor should snapshot nil")
	}
	empty := editors.NewEditor("snap-empty", docx.DocxFlavor{})
	empty.Doc = editors.NewDocNode()
	if got := docxFenceSnapshot(empty, "mermaid", "x"); got != nil {
		t.Error("fenceless doc should snapshot nil")
	}

	root := t.TempDir()
	src := "```mermaid\ngraph TD\n  A-->B\n```\n"
	seed := docx.DocxFlavor{}
	data, err := seed.SaveDocx(seed.Parse(src))
	if err != nil {
		t.Fatalf("seed SaveDocx: %v", err)
	}
	docPath := filepath.Join(root, "snap.docx")
	f := NewFiles()
	f.UseFS(localfs.New(), filepath.ToSlash(root))
	f.Wire(nil)
	_, ed, err := f.buildDocxEditorTab(docPath, data)
	if err != nil {
		t.Fatalf("buildDocxEditorTab: %v", err)
	}

	if got := docxFenceSnapshot(ed, "mermaid", "wrong body"); got != nil {
		t.Error("body mismatch should snapshot nil")
	}
	if got := docxFenceSnapshot(ed, "graph", "graph TD\n  A-->B"); got != nil {
		t.Error("info mismatch should snapshot nil")
	}
	img := docxFenceSnapshot(ed, "mermaid", "graph TD\n  A-->B")
	if img == nil {
		t.Fatal("live graph widget should render a headless preview (got code-only fallback)")
	}
	if w, h := img.Bounds().Dx(), img.Bounds().Dy(); w <= 0 || h <= 0 || w > 800 || h > 900 {
		t.Errorf("preview bounds = %dx%d, want within 800x900", w, h)
	}
}
