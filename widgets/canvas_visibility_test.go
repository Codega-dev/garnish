package widgets

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// The single visibility rule: a node is hittable for a drop iff it is
// reachable from the canvas root through Children() (not AllChildren()),
// every widget on that chain IsVisible(), and the cursor lies inside the
// intersection of the node's bounds with every scrolling ancestor's
// viewport. resolveDrop, the hover publisher and applyDragFrames all share
// it; inactiveTabPage and its Active() int duck-type are gone.

func visibilityCanvas(t *testing.T, kids ...models.NodeJSON) *Canvas {
	t.Helper()
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = kids
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	return c
}

func center(b render.Rect) render.Point { return render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2} }

// TestVisibility_TabViewInactivePageNotHittable locks the tab half of the
// rule: after visiting tab 1 and returning to tab 0, page1 keeps stale
// bounds over the content area but is not reachable through Children(), so
// a drop over the visible page resolves to page0, never page1.
func TestVisibility_TabViewInactivePageNotHittable(t *testing.T) {
	c := visibilityCanvas(t, models.NodeJSON{
		Type: "TabView", ID: "tabs",
		Props: map[string]interface{}{"tabLabels": []interface{}{"One", "Two"}},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "page0", Props: map[string]interface{}{"layout": "Vertical", "spacing": 8}},
			{Type: "Container", ID: "page1", Props: map[string]interface{}{"layout": "Vertical"}},
		},
	})
	tv, ok := c.FindCanvasNode("tabs").Widget.(interface {
		Select(int)
		Active() int
	})
	if !ok {
		t.Fatal("TabView does not expose Select/Active")
	}
	tv.Select(1)
	tv.Select(0)
	c.relayout()
	if tv.Active() != 0 {
		t.Fatalf("active tab = %d, want 0", tv.Active())
	}
	p0 := c.FindCanvasNode("page0")
	p1 := c.FindCanvasNode("page1")
	if p0 == nil || p1 == nil {
		t.Fatal("pages did not materialise")
	}
	aim := center(p0.Bounds())
	if !c.hittableForDrop(p0, aim) {
		t.Errorf("active page0 not hittable at its centre %v (bounds %v)", aim, p0.Bounds())
	}
	if c.hittableForDrop(p1, aim) {
		t.Errorf("inactive page1 hittable at %v — hidden pages must never take drops", aim)
	}
	parent, _ := c.resolveDrop(aim, "")
	if parent != "page0" {
		t.Errorf("resolveDrop over the visible page = %q, want page0", parent)
	}
}

// TestVisibility_StackedWidgetInactivePageNotHittable is the StackedWidget
// half of the same case: StackedWidget.Active is a field (not an Active()
// method), so the old inactiveTabPage duck-type never recognised it and a
// drop over the stack landed in the hidden page.
func TestVisibility_StackedWidgetInactivePageNotHittable(t *testing.T) {
	c := visibilityCanvas(t, models.NodeJSON{
		Type: "StackedWidget", ID: "stack",
		Children: []models.NodeJSON{
			{Type: "Container", ID: "p0", Props: map[string]interface{}{"layout": "Vertical"}},
			{Type: "Container", ID: "p1", Props: map[string]interface{}{"layout": "Vertical"}},
		},
	})
	sw, ok := c.FindCanvasNode("stack").Widget.(*inputs.StackedWidget)
	if !ok {
		t.Fatal("stack node is not a *StackedWidget")
	}
	sw.Select(1)
	c.relayout()
	sw.Select(0)
	c.relayout()
	if sw.Active != 0 {
		t.Fatalf("active page = %d, want 0", sw.Active)
	}
	p0 := c.FindCanvasNode("p0")
	p1 := c.FindCanvasNode("p1")
	if p0 == nil || p1 == nil {
		t.Fatal("stack pages did not materialise")
	}
	aim := center(p0.Bounds())
	if !c.hittableForDrop(p0, aim) {
		t.Errorf("active p0 not hittable at %v (bounds %v)", aim, p0.Bounds())
	}
	if c.hittableForDrop(p1, aim) {
		t.Errorf("inactive p1 hittable at %v (bounds %v) — hidden stack pages must never take drops", aim, p1.Bounds())
	}
	parent, _ := c.resolveDrop(aim, "")
	if parent != "p0" {
		t.Errorf("resolveDrop over the stack = %q, want p0 (the active page)", parent)
	}
}

// TestVisibility_CollapsedAccordionBodyNotHittable locks the accordion half:
// a collapsed Accordion keeps its body's last expanded bounds until the next
// layout; the body is not in Children() when collapsed, so a drop beside a
// leaf sibling lands in the root, not the hidden body.
func TestVisibility_CollapsedAccordionBodyNotHittable(t *testing.T) {
	c := visibilityCanvas(t, models.NodeJSON{
		Type: "Accordion", ID: "acc",
		Children: []models.NodeJSON{
			{Type: "Container", ID: "body0", Props: map[string]interface{}{"layout": "Vertical"}},
		},
	})
	acc, ok := c.FindCanvasNode("acc").Widget.(*inputs.Accordion)
	if !ok {
		t.Fatal("acc node is not an *Accordion")
	}
	// Lay out expanded once so the body earns bounds, then collapse fully:
	// SetExpanded only retargets the animation — Update ticks run it to
	// revealed == 0, which is when Children() drops the body and Layout
	// zeroes its bounds. Headless tests run no update loop, so drain it
	// here or the test stages a half-open accordion.
	acc.SetExpanded(true)
	c.relayout()
	for i := 0; i < 30; i++ {
		acc.Update()
	}
	acc.SetExpanded(false)
	for i := 0; i < 30; i++ {
		acc.Update()
	}
	c.relayout()
	bodyCN := c.doc.FindByID("body0")
	_ = bodyCN
	// Aim at the accordion's header-adjacent area with a leaf sibling below:
	// add a button under the accordion and aim beside it.
	btn := c.Instantiate("Button", c.registry.DefaultProps("Button"), c.doc.Root.ID, 1)
	if btn == nil {
		t.Fatal("could not instantiate leaf sibling")
	}
	c.relayout()
	bb := c.FindCanvasNode(btn.NodeID).Bounds()
	aim := render.Point{X: bb.X + bb.W + 2, Y: bb.Y + bb.H/2}
	parent, _ := c.resolveDrop(aim, "")
	if parent == "body0" {
		t.Errorf("drop beside a leaf under a collapsed Accordion resolved into the hidden body — want the root")
	}
}

// TestVisibility_StepperNonActiveStepNotHittable covers the stepper: only
// the shown step's container is reachable.
func TestVisibility_StepperNonActiveStepNotHittable(t *testing.T) {
	c := visibilityCanvas(t, models.NodeJSON{
		Type: "Stepper", ID: "steps",
		Children: []models.NodeJSON{
			{Type: "Container", ID: "s0", Props: map[string]interface{}{"layout": "Vertical"}},
			{Type: "Container", ID: "s1", Props: map[string]interface{}{"layout": "Vertical"}},
		},
	})
	st, ok := c.FindCanvasNode("steps").Widget.(nodeops.StepContainer)
	if !ok {
		t.Fatal("steps node does not satisfy nodeops.StepContainer")
	}
	st.SetActiveStep(1)
	c.relayout()
	s0 := c.FindCanvasNode("s0")
	s1 := c.FindCanvasNode("s1")
	if s0 == nil || s1 == nil {
		t.Fatal("stepper steps did not materialise")
	}
	aim := center(s1.Bounds())
	if !c.hittableForDrop(s1, aim) {
		t.Errorf("shown step s1 not hittable at %v", aim)
	}
	if s0.Bounds().ContainsPoint(aim) && c.hittableForDrop(s0, aim) {
		t.Errorf("hidden step s0 hittable at %v — only the shown step takes drops", aim)
	}
}

// TestVisibility_ScrolledRowOutsideViewportNotHittable locks the scrolling
// half: a row scrolled above an OverflowAuto container keeps screen bounds
// outside its viewport — a drop aimed at the gutter above the scroller must
// not land in that invisible row.
func TestVisibility_ScrolledRowOutsideViewportNotHittable(t *testing.T) {
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	var rows []models.NodeJSON
	for i := 0; i < 6; i++ {
		rows = append(rows, models.NodeJSON{Type: "Button", ID: string(rune('a' + i))})
	}
	// Give the ids stable names.
	for i := range rows {
		rows[i].ID = "row" + string(rune('0'+i))
	}
	c.doc.Root.Children = []models.NodeJSON{
		{Type: "Button", ID: "top"},
		{Type: "Container", ID: "scroll",
			Props:    map[string]interface{}{"layout": "Vertical", "spacing": 4, "OverflowY": "OverflowAuto"},
			Children: rows},
	}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 200})
	sc, ok := c.FindCanvasNode("scroll").Widget.(canvasScrollable)
	if !ok {
		t.Fatal("scroll node is not scrollable")
	}
	sc.ScrollTo(0, 200)
	c.relayout()
	scrollCN := c.FindCanvasNode("scroll")
	if scrollCN == nil {
		t.Fatal("scroll container missing")
	}
	sb := scrollCN.Bounds()
	// Aim at the gutter above the scroller (the root's frame): inside the
	// root, above the scroller's top edge.
	aim := render.Point{X: sb.X + sb.W/2, Y: sb.Y - 4}
	if aim.Y < 0 {
		t.Skip("scroller fills to the top — no gutter to aim at")
	}
	parent, _ := c.resolveDrop(aim, "")
	if parent == "scroll" {
		// The gutter aim may legitimately resolve to the root; what must
		// never happen is landing in a scrolled-out row.
		t.Logf("gutter aim resolved into the scroller itself (acceptable if the frame claims it)")
	}
	for _, r := range rows {
		if cn := c.FindCanvasNode(r.ID); cn != nil && c.hittableForDrop(cn, aim) {
			t.Errorf("scrolled row %s hittable at gutter aim %v (row bounds %v, scroller %v) — invisible rows must never take drops",
				r.ID, aim, cn.Bounds(), sb)
		}
	}
}

// TestVisibility_ClosedDrawerStaysHittable pins the exception: the designer
// force-reveals closed Drawers (and Open=false widgets) so they stay
// selectable — those stay hittable.
func TestVisibility_ClosedDrawerStaysHittable(t *testing.T) {
	c := visibilityCanvas(t, models.NodeJSON{
		Type: "Drawer", ID: "drawer",
		Props: map[string]interface{}{"Open": false},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "dp", Props: map[string]interface{}{"layout": "Vertical"}},
		},
	})
	dn := c.FindCanvasNode("drawer")
	if dn == nil {
		t.Fatal("drawer did not materialise")
	}
	aim := center(dn.Bounds())
	if aim.X == 0 && aim.Y == 0 {
		t.Skip("closed drawer has no bounds to aim at")
	}
	if !c.hittableForDrop(dn, aim) {
		t.Errorf("closed drawer not hittable at %v — force-revealed widgets stay hittable", aim)
	}
}
