package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// cardRadioCanvas builds a canvas with a single Card-variant RadioButton under
// the root and returns the canvas, its live widget, and the node ID. After the
// Reset sweep the radio carries one per-option Container node.
func cardRadioCanvas(t *testing.T, opts []string) (*Canvas, *inputs.RadioButton, string) {
	t.Helper()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "RadioButton",
		ID:   "radio",
		Props: map[string]interface{}{
			"Options": toIface(opts),
			"Variant": "RadioCard",
		},
	})
	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 600})
	rb, ok := c.FindCanvasNode("radio").Widget.(*inputs.RadioButton)
	if !ok {
		t.Fatalf("radio widget is %T, want *inputs.RadioButton", c.FindCanvasNode("radio").Widget)
	}
	if rb.Variant() != inputs.RadioCard {
		t.Fatalf("radio should be Card variant, got %v", rb.Variant())
	}
	return c, rb, "radio"
}

func toIface(ss []string) []interface{} {
	out := make([]interface{}, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

// findCardContainer returns the radio's child Container node bound to option i.
func findCardContainer(t *testing.T, node *models.NodeJSON, i int) *models.NodeJSON {
	t.Helper()
	for k := range node.Children {
		if cardIndexOf(node.Children[k]) == i {
			return &node.Children[k]
		}
	}
	t.Fatalf("no card container for option %d among %d children", i, len(node.Children))
	return nil
}

// pointOverCard scans the laid-out radio for a screen point inside option i's
// tile (its label area) — used to click a card's label for renaming.
func pointOverCard(t *testing.T, rb *inputs.RadioButton, i int) render.Point {
	t.Helper()
	b := rb.Bounds()
	for y := b.Y; y < b.Y+b.H; y++ {
		if rb.CardOptionAt(b.X+8, y) == i {
			return render.Point{X: b.X + 8, Y: y}
		}
	}
	t.Fatalf("no point maps to card %d within %+v", i, b)
	return render.Point{}
}

// TestCanvas_CardRadioGetsPerOptionContainers: a Card radio on the canvas gets
// one real Container node per option (dense, cardIndex-keyed), each starting
// empty so it renders the standard droppable placeholder — "each card is a
// container."
func TestCanvas_CardRadioGetsPerOptionContainers(t *testing.T) {
	c, _, id := cardRadioCanvas(t, []string{"Table", "View", "Query"})
	node := c.doc.FindByID(id)
	if len(node.Children) != 3 {
		t.Fatalf("Card radio should have one Container per option, got %d", len(node.Children))
	}
	seen := map[int]bool{}
	for k := range node.Children {
		ch := node.Children[k]
		if ch.Type != "Container" {
			t.Errorf("card child type = %s, want Container", ch.Type)
		}
		seen[cardIndexOf(ch)] = true
		cn := c.FindCanvasNode(ch.ID)
		if cn == nil {
			t.Fatalf("card container %s has no canvas node", ch.ID)
		}
		if !cn.emptyContainer() {
			t.Errorf("a fresh card container should be an empty droppable placeholder")
		}
	}
	for i := 0; i < 3; i++ {
		if !seen[i] {
			t.Errorf("missing container for option %d", i)
		}
	}
}

// TestCanvas_CardContainerAcceptsDrop: dropping a widget onto a card lands it
// inside that card's Container node — droppable like any other container, with
// the radio itself falling through (never a direct target).
func TestCanvas_CardContainerAcceptsDrop(t *testing.T) {
	c, _, id := cardRadioCanvas(t, []string{"Table", "View", "Query"})
	node := c.doc.FindByID(id)
	card1 := findCardContainer(t, node, 1)
	cb := c.FindCanvasNode(card1.ID).Bounds()
	if cb.W == 0 || cb.H == 0 {
		t.Fatalf("card 1 container has no bounds: %+v", cb)
	}
	pos := render.Point{X: cb.X + cb.W/2, Y: cb.Y + cb.H/2}
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "ComboBox", Pos: pos}) {
		t.Fatal("drop into card 1's container was rejected")
	}
	got := c.doc.FindByID(card1.ID)
	if len(got.Children) != 1 || got.Children[0].Type != "ComboBox" {
		t.Errorf("drop should add a ComboBox to card 1's container, got %+v", got.Children)
	}
	// The other cards stay empty.
	if other := findCardContainer(t, c.doc.FindByID(id), 0); len(other.Children) != 0 {
		t.Errorf("card 0 should stay empty, got %+v", other.Children)
	}
}

// TestCanvas_CardRadioLabelDoubleClickEdits: double-clicking a card enters
// in-place edit for that option's label and commits back to Props["Options"] —
// labels editable like other labels, in Card mode.
func TestCanvas_CardRadioLabelDoubleClickEdits(t *testing.T) {
	c, rb, id := cardRadioCanvas(t, []string{"Table", "View", "Query"})
	cn := c.FindCanvasNode(id)
	if cn.onDoubleClick == nil {
		t.Fatal("Card radio should have a double-click edit handler installed")
	}

	pos := pointOverCard(t, rb, 1)
	cn.OnMouseDown(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: pos}) // primes the click position
	rb.CancelEdit()                                                          // isolate the double-click path
	cn.onDoubleClick(id)
	if !rb.IsEditing() || rb.EditingIndex() != 1 {
		t.Fatalf("double-click over card 1 should edit option 1, editing=%v idx=%d", rb.IsEditing(), rb.EditingIndex())
	}

	for _, ch := range "Named" {
		rb.OnTextInput(ch)
	}
	rb.CommitEdit()
	opts := nodeops.AsInterfaceSlice(c.doc.FindByID(id).Props["Options"])
	if len(opts) != 3 || opts[1] != "Named" {
		t.Errorf("Options after edit = %v, want [Table Named Query]", opts)
	}
}

// TestCanvas_CardRadioMaterializesContent: loading a document whose Card radio
// already carries a per-option Container (with content) rebuilds it live and
// back-fills the other options' empty inputs.
func TestCanvas_CardRadioMaterializesContent(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "RadioButton",
		ID:   "radio",
		Props: map[string]interface{}{
			"Options": toIface([]string{"a", "b", "c"}),
			"Variant": "RadioCard",
		},
	})
	doc.AddChild("radio", models.NodeJSON{
		Type:  "Container",
		ID:    "card2",
		Props: map[string]interface{}{"cardIndex": 2},
	})
	doc.AddChild("card2", models.NodeJSON{Type: "ComboBox", ID: "picker"})

	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 600})

	node := c.doc.FindByID("radio")
	if len(node.Children) != 3 {
		t.Fatalf("radio should have 3 per-option containers after back-fill, got %d", len(node.Children))
	}
	card2 := findCardContainer(t, node, 2)
	if len(card2.Children) != 1 || card2.Children[0].ID != "picker" {
		t.Errorf("card 2 should still hold the materialized ComboBox, got %+v", card2.Children)
	}
	if c.FindCanvasNode("picker") == nil {
		t.Error("embedded combo should have its own selectable canvas node")
	}
}

// TestCanvas_RingRadioHasNoContainers: a Ring-variant radio is a plain leaf —
// no per-option containers, and not a drop target.
func TestCanvas_RingRadioHasNoContainers(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type:  "RadioButton",
		ID:    "radio",
		Props: map[string]interface{}{"Options": toIface([]string{"a", "b"})}, // no Variant → Ring
	})
	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 400})

	if node := c.doc.FindByID("radio"); len(node.Children) != 0 {
		t.Errorf("Ring radio must not gain per-option containers, got %d", len(node.Children))
	}
	rb := c.FindCanvasNode("radio").Widget.(*inputs.RadioButton)
	b := rb.Bounds()
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "ComboBox", Pos: render.Point{X: b.X + 8, Y: b.Y + 8}})
	if node := c.doc.FindByID("radio"); len(node.Children) != 0 {
		t.Errorf("Ring radio must not receive nested children, got %d", len(node.Children))
	}
}
