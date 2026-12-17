package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/render"
)

func TestCanvasStackSelectsTopmostAndReorders(t *testing.T) {
	c := newTestCanvas(t)
	c.doc.Root.Children = []models.NodeJSON{{
		Type:  "Container",
		ID:    "stack",
		Props: map[string]interface{}{"layout": "Stack"},
		Children: []models.NodeJSON{
			{Type: "Label", ID: "a"},
			{Type: "Label", ID: "b"},
		},
	}}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	cn := c.FindCanvasNode("stack")
	bnds := cn.Bounds()
	pos := render.Point{X: bnds.X + bnds.W/2, Y: bnds.Y + bnds.H/2}

	hit := dispatch.HitTest(c, pos)
	if hit == nil {
		t.Fatal("no hit at overlap")
	}
	nc, ok := hit.(*CanvasNode)
	if !ok {
		t.Fatalf("hit is %T, want *CanvasNode", hit)
	}
	nc.OnMouseDown(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: pos})
	c.commitClickSelection()
	if got := c.Selected(); got != "b" {
		t.Fatalf("first click selected %q, want b (topmost)", got)
	}

	if !c.SendBack("b") {
		t.Fatal("SendBack(b) returned false")
	}
	// click again at same point -> other child
	hit = dispatch.HitTest(c, pos)
	if hit == nil {
		t.Fatal("no hit after reorder")
	}
	nc, ok = hit.(*CanvasNode)
	if !ok {
		t.Fatalf("hit is %T, want *CanvasNode", hit)
	}
	nc.OnMouseDown(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: pos})
	c.commitClickSelection()
	if got := c.Selected(); got != "a" {
		t.Fatalf("after SendBack click selected %q, want a", got)
	}

	if !c.Undo() {
		t.Fatal("Undo returned false")
	}
	stack := c.doc.FindByID("stack")
	if stack == nil || len(stack.Children) != 2 {
		t.Fatalf("stack children after undo = %v", stack)
	}
	if stack.Children[0].ID != "a" || stack.Children[1].ID != "b" {
		t.Errorf("after undo order = [%s, %s], want [a, b]", stack.Children[0].ID, stack.Children[1].ID)
	}

	// emit + parse keeps order
	reg := catalog.New()
	src, err := gowrite.EmitFile(reg, c.doc, "pages", "Root")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	parsed, err := goread.ParseSource("page.glimmer.go", src, reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	ps := parsed.FindByID("stack")
	if ps == nil || len(ps.Children) != 2 {
		t.Fatalf("parsed stack children = %v", ps)
	}
	if ps.Children[0].ID != "a" || ps.Children[1].ID != "b" {
		t.Errorf("parsed order = [%s, %s], want [a, b]", ps.Children[0].ID, ps.Children[1].ID)
	}
}

func TestCanvasStackMenuHidesDeadItems(t *testing.T) {
	c := newTestCanvas(t)
	c.doc.Root.Children = []models.NodeJSON{{
		Type:  "Container",
		ID:    "stack",
		Props: map[string]interface{}{"layout": "Stack"},
		Children: []models.NodeJSON{
			{Type: "Label", ID: "first"},
			{Type: "Label", ID: "last"},
		},
	}}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	hasLabel := func(id, label string) bool {
		c.handleContextMenu(id, render.Point{X: 10, Y: 10})
		if c.contextMenu == nil {
			return false
		}
		for _, it := range c.contextMenu.Items {
			if it.Label == label {
				return true
			}
		}
		return false
	}

	if hasLabel("last", "Bring forward") {
		t.Error("last sibling menu should not have Bring forward")
	}
	if !hasLabel("last", "Send back") {
		t.Error("last sibling menu should have Send back")
	}
	if hasLabel("first", "Send back") {
		t.Error("first sibling menu should not have Send back")
	}
	if !hasLabel("first", "Bring forward") {
		t.Error("first sibling menu should have Bring forward")
	}

	// Vertical container with a single child: neither.
	c2 := newTestCanvas(t)
	c2.doc.Root.Children = []models.NodeJSON{{
		Type:  "Container",
		ID:    "vert",
		Props: map[string]interface{}{"layout": "Vertical"},
		Children: []models.NodeJSON{
			{Type: "Label", ID: "only"},
		},
	}}
	c2.Reset(c2.doc)
	c2.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	hasLabel2 := func(label string) bool {
		c2.handleContextMenu("only", render.Point{X: 10, Y: 10})
		if c2.contextMenu == nil {
			return false
		}
		for _, it := range c2.contextMenu.Items {
			if it.Label == label {
				return true
			}
		}
		return false
	}
	if hasLabel2("Bring forward") {
		t.Error("single child should not have Bring forward")
	}
	if hasLabel2("Send back") {
		t.Error("single child should not have Send back")
	}
}
