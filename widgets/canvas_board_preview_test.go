package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestCanvas_BoardPreviewStampsSamples: a Kanban bound to a board dataset
// renders the authored lanes with the sample rows projected to cards — the
// canvas shows the populated state the runtime binding produces.
func TestCanvas_BoardPreviewStampsSamples(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Kanban", ID: "board"})
	doc.Datasets = []models.Dataset{{
		Name:   "board",
		Target: "board",
		Board: &models.BoardSpec{
			TitleField: "title", BadgeField: "priority", ColumnField: "state",
		},
		BoardLanes: []models.BoardLane{
			{Key: "todo", Title: "To Do"},
			{Key: "doing", Title: "Doing"},
		},
		SampleRows: []map[string]any{
			{"id": "t1", "title": "Fix login", "priority": "P1", "state": "todo"},
			{"id": "t2", "title": "Write docs", "priority": "P3", "state": "doing"},
		},
	}}

	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	cn := c.FindCanvasNode("board")
	if cn == nil {
		t.Fatal("board node not materialized")
	}
	kb, ok := cn.Widget.(*inputs.Kanban)
	if !ok {
		t.Fatalf("board widget is %T, want *inputs.Kanban", cn.Widget)
	}
	cols := kb.Columns()
	if len(cols) != 2 || cols[0].Key != "todo" || cols[1].Title != "Doing" {
		t.Fatalf("lanes = %+v, want todo/Doing", cols)
	}
	if m := kb.CardMapping(); m.TitleField != "title" || m.ColumnField != "state" {
		t.Fatalf("mapping = %+v, want title/state", m)
	}
	cards := kb.Cards()
	if len(cards) != 2 {
		t.Fatalf("cards = %d, want 2 stamped from samples", len(cards))
	}
	if cards[0].Title != "Fix login" || cards[0].Column != "todo" || cards[0].Badge != "P1" {
		t.Errorf("card[0] = %+v, want Fix login/P1 in todo", cards[0])
	}
}

// TestCanvas_UnboundBoardStaysEmpty: a Kanban with no board dataset keeps its
// authored (empty) state — the preview only stamps what a dataset describes.
func TestCanvas_UnboundBoardStaysEmpty(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Kanban", ID: "board"})

	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	kb, ok := c.FindCanvasNode("board").Widget.(*inputs.Kanban)
	if !ok {
		t.Fatalf("board widget is %T, want *inputs.Kanban", c.FindCanvasNode("board").Widget)
	}
	if len(kb.Cards()) != 0 || len(kb.Columns()) != 0 {
		t.Errorf("unbound board should stay empty, got %d cards %d lanes",
			len(kb.Cards()), len(kb.Columns()))
	}
}
