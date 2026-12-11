package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// growableHosts are the widgets a surface can grow by appending a child NODE
// rather than setting a prop. Their items are documents in their own right — a
// Stepper step and a StackedWidget page are both Containers the user then fills.
var growableHosts = []struct{ host, child string }{
	{"Stepper", "Container"},
	{"StackedWidget", "Container"},
}

// TestCanvas_RefreshMaterializesNewChildNodes is the regression for "I added a
// step and nothing appeared". Every rebuild path re-attaches the CanvasNodes it
// already has, so a child the document gained since the last build was skipped:
// the step existed in the saved file and never on screen.
//
// The second half is the same bug wearing a different hat. With no live node
// there is nothing to hit-test, so a drop aimed at the new step resolved
// somewhere else entirely — "the ghost preview shows but the drop doesn't work".
//
// This is deliberately not a test of the inspector's gear. Whatever surface
// grows the host — today's popover, tomorrow's affordance — appends a node and
// asks for a refresh; making the document real is what a refresh has to mean.
func TestCanvas_RefreshMaterializesNewChildNodes(t *testing.T) {
	for _, hc := range growableHosts {
		t.Run(hc.host, func(t *testing.T) {
			c, host := growableCanvas(t, hc.host)
			before := len(c.doc.FindByID(host.NodeID).Children)

			// What a growing surface does: append a child node, ask for a refresh.
			node := c.doc.FindByID(host.NodeID)
			node.Children = append(node.Children, c.NewChildNode(hc.child))
			added := node.Children[len(node.Children)-1].ID
			c.setSelected(host.NodeID)
			c.RefreshSelectedWidget()
			c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

			if n := len(c.doc.FindByID(host.NodeID).Children); n != before+1 {
				t.Fatalf("document holds %d children, want %d", n, before+1)
			}
			cn := c.FindCanvasNode(added)
			if cn == nil {
				t.Fatalf("%s: the added child has no CanvasNode after a refresh — it is in the document and on no screen, "+
					"and nothing can be dropped into it", hc.host)
			}
			live := c.FindCanvasNode(host.NodeID).Widget
			if !holdsChild(live, cn) {
				t.Fatalf("%s: the rebuilt host does not hold the added child — the refresh skipped it", hc.host)
			}
		})
	}
}

// TestCanvas_NewChildNodeIsDroppableInto covers the other half: once the new
// child is live, it behaves like any other container — the cursor resolves to
// it and a drop lands inside it.
func TestCanvas_NewChildNodeIsDroppableInto(t *testing.T) {
	c, host := growableCanvas(t, "Stepper")
	node := c.doc.FindByID(host.NodeID)
	node.Children = append(node.Children, c.NewChildNode("Container"))
	added := node.Children[len(node.Children)-1].ID
	c.setSelected(host.NodeID)
	c.RefreshSelectedWidget()

	// Show the new step, the way selecting it in the designer would.
	if sc, ok := c.FindCanvasNode(host.NodeID).Widget.(nodeops.StepContainer); ok {
		sc.SetActiveStep(len(node.Children) - 1)
	}
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	cn := c.FindCanvasNode(added)
	if cn == nil {
		t.Fatal("the added step has no CanvasNode")
	}
	b := cn.Bounds()
	if b.W <= 0 || b.H <= 0 {
		t.Fatalf("the added step has no footprint (%+v) — there is nothing to aim at", b)
	}
	pos := render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	if target, _ := c.resolveDrop(pos, ""); target != added {
		t.Fatalf("a drop over the added step resolves to %q, want the step itself (%q)", target, added)
	}
	c.dropTarget = added
	if !c.OnDrop(&core.DropEvent{Payload: "Button", Pos: pos}) {
		t.Fatal("OnDrop into the added step refused the drop")
	}
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	if n := len(c.doc.FindByID(added).Children); n != 1 {
		t.Errorf("the added step holds %d children after a drop, want 1", n)
	}
}

// TestCanvas_NewChildNodeCarriesTypeDefaults pins what makes an added child
// usable rather than merely present. A layout host stamped without its default
// "layout" has no engine: its own children can never be measured, so it renders
// as a thin strip and everything dropped into it disappears. A node built here
// must match what a palette drop of the same type produces.
func TestCanvas_NewChildNodeCarriesTypeDefaults(t *testing.T) {
	c, _ := growableCanvas(t, "Stepper")
	reg := catalog.New()
	for _, typ := range []string{"Container", "Dialog", "NotificationList"} {
		got := c.NewChildNode(typ)
		if got.Type != typ {
			t.Errorf("NewChildNode(%q).Type = %q", typ, got.Type)
		}
		if got.ID == "" {
			t.Errorf("NewChildNode(%q) minted no ID", typ)
		}
		for k, want := range reg.DefaultProps(typ) {
			if got.Props[k] != want {
				t.Errorf("NewChildNode(%q).Props[%q] = %v, want the catalog default %v — "+
					"an added child must be the same node a drop would create", typ, k, got.Props[k], want)
			}
		}
	}
}

// TestCanvas_InstantiateRefusesAnUnbuiltParent guards the failure mode that made
// the missing-CanvasNode bug so hard to see: the document write succeeded while
// the live attach silently found nothing, so the widget existed in the saved
// file and on no screen until the next reload. A drop the canvas cannot honour
// must be refused whole, not half-committed.
func TestCanvas_InstantiateRefusesAnUnbuiltParent(t *testing.T) {
	c, host := growableCanvas(t, "Stepper")
	node := c.doc.FindByID(host.NodeID)
	// A child node the live tree has never built — exactly what a growing
	// surface leaves behind before a refresh runs.
	node.Children = append(node.Children, c.NewChildNode("Container"))
	unbuilt := node.Children[len(node.Children)-1].ID
	if c.FindCanvasNode(unbuilt) != nil {
		t.Fatal("setup: the child should not be materialized yet")
	}

	if cn := c.Instantiate("Button", nil, unbuilt, 0); cn != nil {
		t.Error("Instantiate into a parent with no live node returned a node — the drop was half-committed")
	}
	if n := len(c.doc.FindByID(unbuilt).Children); n != 0 {
		t.Errorf("the refused drop left %d children in the document", n)
	}
}

// growableCanvas returns a laid-out canvas holding a "page" Container with one
// freshly-instantiated host inside it, plus that host's node.
func growableCanvas(t *testing.T, hostType string) (*Canvas, *CanvasNode) {
	t.Helper()
	reg := catalog.New()
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{{
		Type: "Container", ID: "page",
		Props: map[string]interface{}{"layout": "Vertical", "spacing": 8},
	}}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	host := c.Instantiate(hostType, reg.DefaultProps(hostType), "page", 0)
	if host == nil {
		t.Fatalf("could not instantiate a %s", hostType)
	}
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	return c, host
}

// holdsChild reports whether host reaches child through the children it holds —
// AllChildren where the host hides inactive ones, so a page that exists but is
// not currently shown still counts.
func holdsChild(host, child core.Widget) bool {
	for _, k := range allChildrenOf(host) {
		if k == child || holdsChild(k, child) {
			return true
		}
	}
	return false
}
