package cards

import (
	"encoding/json"
	"errors"
	"testing"

	"example.com/garnish/app/pagedesign"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

const fileNotesFile = "pages/home.glimmer.go"

// fileNotesFixture builds a FileNotes over a laid-out tree with three
// leaf widgets (a, b, c) stacked under a container root, so a stroke
// can resolve to one node or to several.
func fileNotesFixture(t *testing.T, file string) (*FileNotes, *fakePoster) {
	t.Helper()
	root := inputs.NewContainer("root")
	root.SetLayout(layout.NewVerticalLayout(8))
	for _, id := range []string{"a", "b", "c"} {
		root.AddChild(inputs.NewLabel(id, id))
	}
	ov := inputs.NewDrawOverlay("test-overlay")
	ov.SetContent(root)
	ov.Layout(render.Rect{X: 0, Y: 0, W: 200, H: 200})
	fn := NewFileNotes(file, ov)
	fake := &fakePoster{}
	fn.SetPoster(fake)
	fn.SetTicket("d-1", "review", nil)
	return fn, fake
}

func leafBounds(t *testing.T, ov *inputs.DrawOverlay, id string) render.Rect {
	t.Helper()
	var found core.Widget
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if w.ID() == id {
			found = w
			return
		}
		for _, ch := range w.Children() {
			walk(ch)
		}
	}
	walk(ov.Content())
	if found == nil {
		t.Fatalf("leaf %q not in tree", id)
	}
	return found.Bounds()
}

func normPoint(ov *inputs.DrawOverlay, b render.Rect) inputs.Point {
	cr := ov.ContentRect()
	return inputs.Point{
		X: (float64(b.X+b.W/2) - float64(cr.X)) / float64(cr.W),
		Y: (float64(b.Y+b.H/2) - float64(cr.Y)) / float64(cr.H),
	}
}

func TestFileNotes_StrokeOverOneNodePostsWidgetScope(t *testing.T) {
	fn, fake := fileNotesFixture(t, fileNotesFile)
	ov := fn.Overlay()
	mark := fn.CommitStroke(inputs.ToolPen, []inputs.Point{normPoint(ov, leafBounds(t, ov, "b"))})
	if mark <= 0 {
		t.Fatal("CommitStroke returned no mark")
	}
	waitPump(t, fn.Update, func() bool { return fake.postCount() == 1 })
	got := fake.lastPost()
	scope, _ := got.data["scope"].(map[string]any)
	if scope["kind"] != "widget" || scope["alt"] != fileNotesFile || scope["target"] != "b" {
		t.Fatalf("scope = %v, want widget/%s/b", scope, fileNotesFile)
	}
	ids, _ := got.data["widget_ids"].([]string)
	if len(ids) != 1 || ids[0] != "b" {
		t.Fatalf("widget_ids = %v, want [b]", got.data["widget_ids"])
	}
	if !fn.OpenNote(mark) {
		t.Fatal("the stored mark opened no note box")
	}
	if got := fn.NoteCard().Caption(); got != "Note 1 · b" {
		t.Fatalf("caption = %q, want %q", got, "Note 1 · b")
	}
}

func TestFileNotes_BoxOverThreeNodesPostsPreviewScope(t *testing.T) {
	fn, fake := fileNotesFixture(t, fileNotesFile)
	mark := fn.CommitStroke(inputs.ToolBox, []inputs.Point{
		{X: 0.05, Y: 0.05}, {X: 0.95, Y: 0.95},
	})
	if mark <= 0 {
		t.Fatal("CommitStroke returned no mark")
	}
	waitPump(t, fn.Update, func() bool { return fake.postCount() == 1 })
	scope, _ := fake.lastPost().data["scope"].(map[string]any)
	if scope["kind"] != "preview" || scope["alt"] != fileNotesFile || scope["target"] != fileNotesFile {
		t.Fatalf("scope = %v, want preview/%s/%s", scope, fileNotesFile, fileNotesFile)
	}
	if !fn.OpenNote(mark) {
		t.Fatal("the stored mark opened no note box")
	}
	if got := fn.NoteCard().Caption(); got != "Note 1 · whole file" {
		t.Fatalf("caption = %q, want %q", got, "Note 1 · whole file")
	}
}

func TestFileNotes_CloseWithTextSaves_EmptyOrEscapeDiscards(t *testing.T) {
	fn, fake := fileNotesFixture(t, fileNotesFile)
	ov := fn.Overlay()
	mark := fn.CommitStroke(inputs.ToolPen, []inputs.Point{normPoint(ov, leafBounds(t, ov, "a"))})
	waitPump(t, fn.Update, func() bool { return fake.postCount() == 1 })
	if !fn.OpenNote(mark) {
		t.Fatal("note box did not open")
	}
	fn.SetNoteText("make this bigger")
	fn.SaveNote()
	waitPump(t, fn.Update, func() bool { return fake.updateCount() == 1 })
	if fake.updates[0] != "c-1|make this bigger" {
		t.Fatalf("update = %q, want c-1|make this bigger", fake.updates[0])
	}
	// Escape discards a stored note's edit.
	if !fn.OpenNote(mark) {
		t.Fatal("note box did not reopen")
	}
	fn.SetNoteText("changed my mind")
	fn.DiscardNote()
	if fake.updateCount() != 1 {
		t.Fatal("Escape posted an update")
	}
	// A new mark closed empty posts nothing further; the mark itself
	// already posted once at draw time.
	mark2 := fn.CommitStroke(inputs.ToolPen, []inputs.Point{normPoint(ov, leafBounds(t, ov, "c"))})
	waitPump(t, fn.Update, func() bool { return fake.postCount() == 2 })
	if !fn.OpenNote(mark2) {
		t.Fatal("second mark opened no box")
	}
	fn.CloseNote()
	if fake.postCount() != 2 {
		t.Fatal("closing an empty new mark posted again")
	}
}

func TestFileNotes_RemoveAndEraseResolveAndTakeMarkOff(t *testing.T) {
	fn, fake := fileNotesFixture(t, fileNotesFile)
	ov := fn.Overlay()
	m1 := fn.CommitStroke(inputs.ToolPen, []inputs.Point{normPoint(ov, leafBounds(t, ov, "a"))})
	waitPump(t, fn.Update, func() bool { return fake.postCount() == 1 })
	if !fn.OpenNote(m1) {
		t.Fatal("note box did not open")
	}
	fn.RemoveNote()
	waitPump(t, fn.Update, func() bool { return fake.resolveCount() == 1 })
	if len(ov.Strokes()) != 0 {
		t.Fatalf("strokes = %+v, want the mark off", ov.Strokes())
	}
	m2 := fn.CommitStroke(inputs.ToolPen, []inputs.Point{normPoint(ov, leafBounds(t, ov, "b"))})
	waitPump(t, fn.Update, func() bool { return fake.postCount() == 2 })
	fn.EraseMark(m2)
	waitPump(t, fn.Update, func() bool { return fake.resolveCount() == 2 })
	if len(ov.Strokes()) != 0 {
		t.Fatalf("strokes = %+v, want the erased mark off", ov.Strokes())
	}
}

func TestFileNotes_FailedRemoveRestoresMarkWithStatus(t *testing.T) {
	fn, fake := fileNotesFixture(t, fileNotesFile)
	ov := fn.Overlay()
	mark := fn.CommitStroke(inputs.ToolPen, []inputs.Point{normPoint(ov, leafBounds(t, ov, "a"))})
	waitPump(t, fn.Update, func() bool { return fake.postCount() == 1 })
	fake.resolveErr = errors.New("boom")
	if !fn.OpenNote(mark) {
		t.Fatal("note box did not open")
	}
	fn.RemoveNote()
	waitPump(t, fn.Update, func() bool { return len(ov.Strokes()) == 1 })
	if fn.Status() == "" {
		t.Fatal("a failed remove showed no status")
	}
}

func fileNoteAnn(id, body string, scope AnnotationScope, mark int) pagedesign.Annotation {
	flat := [][]float64{{0.1, 0.1}, {0.2, 0.2}}
	anchor := scope.anchorMap()
	anchor["stroke"] = encodeStroke("pen", mark, flat)
	raw, err := json.Marshal(map[string]any{"scope": anchor, "widget_ids": []string{scope.Target}})
	if err != nil {
		panic(err)
	}
	return pagedesign.Annotation{ID: id, Author: "amy", Body: body, Data: raw}
}

func TestFileNotes_RestoreOnlyFileAnnotations(t *testing.T) {
	fn, _ := fileNotesFixture(t, fileNotesFile)
	anns := []pagedesign.Annotation{
		fileNoteAnn("c-1", "on a", AnnotationScope{Kind: "widget", Alt: fileNotesFile, Target: "a"}, 1),
		fileNoteAnn("c-2", "on board", AnnotationScope{Kind: "board", Alt: "board-1", Target: "board-1"}, 2),
		fileNoteAnn("c-3", "whole file", AnnotationScope{Kind: "preview", Alt: fileNotesFile, Target: fileNotesFile}, 3),
	}
	fn.SetTicket("d-1", "review", anns)
	strokes := fn.Overlay().Strokes()
	if len(strokes) != 2 {
		t.Fatalf("strokes = %+v, want the two file notes only", strokes)
	}
	rows := fn.OpenNotes()
	if len(rows) != 2 || rows[0].Alt != fileNotesFile || rows[0].Where != "a" || rows[1].Where != "Whole file" {
		t.Fatalf("rows = %+v, want file notes with Where a / Whole file", rows)
	}
	if !fn.ShowNote(1) {
		t.Fatal("ShowNote(1) did not open the mark's box")
	}
	if fn.ShowNote(2) {
		t.Fatal("ShowNote(2) opened a board note's box")
	}
}
