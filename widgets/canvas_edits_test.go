package widgets

import (
	"errors"
	"reflect"
	"testing"

	"example.com/garnish/app/canvasedit"
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	_ "github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

func TestCanvasNodeAt(t *testing.T) {
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{{
		Type:  "Container",
		ID:    "row",
		Props: map[string]interface{}{"layout": "Horizontal", "spacing": 8},
		Children: []models.NodeJSON{
			{Type: "TextInput", ID: "a"},
			{Type: "TextInput", ID: "b"},
		},
	}}
	c.Reset(c.doc)
	relayout := func() { c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 300}) }
	relayout()

	a := c.FindCanvasNode("a").Bounds()
	id, ok := c.NodeAt(render.Point{X: a.X + a.W/2, Y: a.Y + a.H/2})
	if !ok || id != "a" {
		t.Fatalf("NodeAt inside child = %q, %v; want a", id, ok)
	}
	if _, ok := c.NodeAt(render.Point{X: -1000, Y: -1000}); ok {
		t.Fatal("NodeAt outside returned true")
	}
}

func TestApplyEditsInsertIsOneUndoStep(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	mutates := 0
	c := NewCanvas(reg, doc, func(string) {}, func() {})
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 400})
	c.mutated.Subscribe(func(struct{}) { mutates++ })

	pre := c.Doc().Clone()
	edits := []canvasedit.Edit{{
		Op:      canvasedit.OpInsert,
		Widget:  "Button",
		Variant: "Outlined",
		Parent:  "root",
		Index:   0,
		Fields:  []canvasedit.FieldValue{{Field: "Text", Value: "Hi"}},
	}}
	applied, err := c.ApplyEdits(edits, "Add button")
	if err != nil {
		t.Fatal(err)
	}
	if len(applied.Inserted) != 1 {
		t.Fatalf("inserted = %v", applied.Inserted)
	}
	if len(c.Doc().Root.Children) != 1 {
		t.Fatalf("children = %d", len(c.Doc().Root.Children))
	}
	child := c.Doc().Root.Children[0]
	if child.Type != "Button" || child.Props["VariantName"] != "Outlined" || child.Props["Text"] != "Hi" {
		t.Fatalf("child = %+v", child)
	}
	if !c.History().CanUndo() {
		t.Fatal("no undo entry")
	}
	op, ok := c.History().PeekUndo().(*models.OpReplaceTree)
	if !ok || op.LabelText != "Add button" {
		t.Fatalf("label = %q", op.LabelText)
	}
	if mutates != 1 {
		t.Fatalf("mutates = %d", mutates)
	}
	c.Undo()
	if !reflect.DeepEqual(c.Doc(), pre) {
		t.Fatal("undo did not restore document")
	}
}

func TestApplyEditsSeveralEditsAreOneUndoStep(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	doc.Root.Children = []models.NodeJSON{{Type: "Button", ID: "a"}, {Type: "Button", ID: "b"}}
	mutates := 0
	c := NewCanvas(reg, doc, func(string) {}, func() {})
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 400})
	c.mutated.Subscribe(func(struct{}) { mutates++ })

	pre := c.Doc().Clone()
	edits := []canvasedit.Edit{
		{Op: canvasedit.OpInsert, Widget: "Button", Parent: "root", Index: 0},
		{Op: canvasedit.OpSetField, Node: "b", Field: "Text", Value: "Hi"},
		{Op: canvasedit.OpMove, Node: "a", Parent: "root", Index: 2},
	}
	_, err := c.ApplyEdits(edits, "Several")
	if err != nil {
		t.Fatal(err)
	}
	if !c.History().CanUndo() {
		t.Fatal("no undo entry")
	}
	c.Undo()
	if !reflect.DeepEqual(c.Doc(), pre) {
		t.Fatal("single undo did not restore document")
	}
}

func TestApplyEditsFailureChangesNothing(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	doc.Root.Children = []models.NodeJSON{{Type: "Button", ID: "a"}}
	mutates := 0
	c := NewCanvas(reg, doc, func(string) {}, func() {})
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 400})
	c.mutated.Subscribe(func(struct{}) { mutates++ })

	pre := c.Doc().Clone()
	hadUndo := c.History().CanUndo()
	edits := []canvasedit.Edit{
		{Op: canvasedit.OpInsert, Widget: "Button", Parent: "root", Index: 0},
		{Op: canvasedit.OpSetField, Node: "root", Field: "NopeField", Value: "x"},
	}
	_, err := c.ApplyEdits(edits, "Fail")
	if err == nil {
		t.Fatal("expected error")
	}
	if !reflect.DeepEqual(c.Doc(), pre) {
		t.Fatal("document changed on failure")
	}
	if c.History().CanUndo() != hadUndo {
		t.Fatal("history changed on failure")
	}
	if mutates != 0 {
		t.Fatalf("mutates = %d", mutates)
	}
}

func TestApplyEditsSetFieldBecomesVariant(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	doc.Root.Children = []models.NodeJSON{{Type: "Button", ID: "a"}}
	c := NewCanvas(reg, doc, func(string) {}, func() {})
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 400})

	_, err := c.ApplyEdits([]canvasedit.Edit{
		{Op: canvasedit.OpSetField, Node: "a", Field: "Variant", Value: "Close"},
	}, "Variant")
	if err != nil {
		t.Fatal(err)
	}
	node := c.Doc().FindByID("a")
	if node.Props["VariantName"] != "Close" {
		t.Fatalf("VariantName = %v", node.Props["VariantName"])
	}
	if _, ok := node.Props["Variant"]; ok {
		t.Fatal("repeated own value remains")
	}
}

func TestApplyEditsStyleFieldNeedsVariant(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	c := NewCanvas(reg, doc, func(string) {}, func() {})
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 400})

	pre := c.Doc().Clone()
	_, err := c.ApplyEdits([]canvasedit.Edit{
		{Op: canvasedit.OpSetField, Node: "root", Field: "Fill", Value: ""},
	}, "Style")
	if err == nil {
		t.Fatal("expected error")
	}
	var target canvasedit.ErrNeedsVariant
	if !errors.As(err, &target) {
		t.Fatalf("not ErrNeedsVariant: %v", err)
	}
	if !reflect.DeepEqual(c.Doc(), pre) {
		t.Fatal("document changed")
	}
}

func TestApplyEditsDelete(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	doc.Root.Children = []models.NodeJSON{{Type: "Button", ID: "a"}}
	mutates := 0
	c := NewCanvas(reg, doc, func(string) {}, func() {})
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 400})
	c.mutated.Subscribe(func(struct{}) { mutates++ })

	pre := c.Doc().Clone()
	_, err := c.ApplyEdits([]canvasedit.Edit{
		{Op: canvasedit.OpDelete, Node: "a"},
	}, "Delete")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Doc().Root.Children) != 0 {
		t.Fatalf("children = %d", len(c.Doc().Root.Children))
	}
	if mutates != 1 {
		t.Fatalf("mutates = %d", mutates)
	}
	c.Undo()
	if !reflect.DeepEqual(c.Doc(), pre) {
		t.Fatal("undo did not restore")
	}

	// deleting root is refused
	_, err = c.ApplyEdits([]canvasedit.Edit{
		{Op: canvasedit.OpDelete, Node: "root"},
	}, "Delete root")
	if err == nil {
		t.Fatal("expected error deleting root")
	}
}

var _ = core.BaseWidget{}
