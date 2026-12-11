package pages

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/render"
)

// opaqueRootDoc is a stand-in for opening a garnish widget's own .glimmer.go:
// the document root carries the project-widget type (registered as an opaque
// atom, AcceptsChildren=false) and the real child tree hangs off it.
func opaqueRootDoc() *models.Document {
	doc := models.New()
	doc.Root.ID = "bug"
	doc.Root.Type = "CreateTicket"
	doc.Root.Props = map[string]interface{}{"layout": "vertical"}
	doc.Root.Children = []models.NodeJSON{
		{ID: "summary", Type: "TextInput", Props: map[string]interface{}{}},
		{ID: "notes", Type: "TextInput", Props: map[string]interface{}{}},
	}
	return doc
}

// A click on a child of the document root must select that child — including
// after an inspector edit rebuilt the root's live widget.
//
// The rebuild re-attaches the child CanvasNodes and then re-installs the
// designer hooks. The root of a garnish widget's own file is registered as an
// opaque atom (AcceptsChildren=false), so those hooks treated it as a leaf and
// marked its whole subtree hit-transparent — every child included. Clicks then
// fell through to the root and selection stuck there, with no way back to a
// field. It survived first paint only because the children didn't exist yet
// when the hooks ran at build time; the rebuild is where the order flips.
func TestCanvas_RootRebuild_KeepsChildrenSelectable(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := opaqueRootDoc()
	c := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	child := c.FindCanvasNode("notes")
	if child == nil {
		t.Fatal("child node was never materialised on the canvas")
	}

	script := dispatch.NewScriptInput()
	prevInput := dispatch.SetInputSource(script)
	defer dispatch.SetInputSource(prevInput)
	d := dispatch.NewDispatcher()
	prevDispatcher := dispatch.SetActiveDispatcher(d)
	defer dispatch.SetActiveDispatcher(prevDispatcher)

	clickChild := func() string {
		b := c.FindCanvasNode("notes").Bounds()
		script.MoveTo(b.X+b.W/2, b.Y+b.H/2)
		script.SetButton(core.MouseButtonLeft, true)
		d.DispatchFrame(c)
		script.NextFrame()
		script.SetButton(core.MouseButtonLeft, false)
		d.DispatchFrame(c)
		script.NextFrame()
		return c.Selected()
	}

	if got := clickChild(); got != "notes" {
		t.Fatalf("before any edit: clicking the child selected %q, want %q", got, "notes")
	}

	// What every inspector edit made with the root selected does — binding a
	// record is just the first one a detail form reaches for.
	c.SelectNode("bug")
	c.RefreshSelectedWidget()
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	if got := clickChild(); got != "notes" {
		t.Fatalf("after a root rebuild: clicking the child selected %q, want %q — the child is unreachable", got, "notes")
	}
}

// The same rule one level down: rebuilding a nested container must not swallow
// its children either. The root is where it was found, but nothing about the
// defect was root-specific — any node the catalog calls a leaf while the
// document gives it children hits it.
func TestCanvas_NestedRebuild_KeepsGrandchildrenSelectable(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := models.New()
	doc.Root.Props = map[string]interface{}{"layout": "vertical"}
	doc.AddChild(doc.Root.ID, models.NodeJSON{Type: "CreateTicket", ID: "bug-card"})
	doc.AddChild("bug-card", models.NodeJSON{Type: "TextInput", ID: "inner"})
	c := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	c.SelectNode("bug-card")
	c.RefreshSelectedWidget()
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	cn := c.FindCanvasNode("inner")
	if cn == nil {
		t.Fatal("nested child vanished from the canvas on rebuild")
	}
	if cn.Base().Inert {
		t.Error("rebuilding the parent made its child hit-transparent")
	}
}

// The counterweight: the fix must not make a composite leaf's own internals
// clickable. A ComboBox's inner TextInput has to stay hit-transparent or a
// click on the design surface lands in the text field instead of selecting the
// node — the behaviour setSubtreeInert exists for.
func TestCanvas_CompositeLeafInternalsStayInert(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := models.New()
	doc.Root.Props = map[string]interface{}{"layout": "vertical"}
	doc.AddChild(doc.Root.ID, models.NodeJSON{Type: "ComboBox", ID: "picker"})
	c := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	c.SelectNode("picker")
	c.RefreshSelectedWidget()
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	cn := c.FindCanvasNode("picker")
	if cn == nil {
		t.Fatal("no canvas node for the ComboBox")
	}
	var walk func(w core.Widget, depth int)
	walk = func(w core.Widget, depth int) {
		if depth > 0 && !w.Base().Inert {
			t.Errorf("%T %q inside the leaf is not inert — it will swallow the selection click", w, w.ID())
		}
		for _, ch := range w.Children() {
			if _, nested := ch.(*widgets.CanvasNode); nested {
				continue
			}
			walk(ch, depth+1)
		}
	}
	walk(cn.Widget, 0)
	if !cn.Widget.Base().Inert {
		t.Error("the leaf's own widget must be inert so the click reaches the CanvasNode")
	}
}

// An edit is not a one-shot: the inspector rebuilds the selected node on every
// change, so the root has to survive being rebuilt repeatedly. A fix that
// restores the root's fill once but not on the next pass would pass the test
// above and still collapse on the user's second keystroke.
func TestCanvas_RepeatedRootRebuildsKeepTheRootFilling(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := opaqueRootDoc()
	c := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	area := render.Rect{X: 0, Y: 0, W: 800, H: 600}
	c.Layout(area)

	first := c.FindCanvasNode("bug").Bounds()
	c.SelectNode("bug")
	for i := 0; i < 5; i++ {
		c.RefreshSelectedWidget()
		c.Layout(area)
	}
	if got := c.FindCanvasNode("bug").Bounds(); got != first {
		t.Errorf("root bounds drifted over repeated rebuilds: %v → %v", first, got)
	}
	if got := c.Selected(); got != "bug" {
		t.Errorf("selection was lost across rebuilds: %q", got)
	}
}

// The hit-transparency a leaf node needs must stop at the next design node
// down: a nested CanvasNode is a separate selectable widget, never part of its
// parent's internals. Pinned separately from the click test above so the rule
// is stated where it can't be re-broken by a different rebuild path.
func TestCanvas_RootRebuild_ChildNodesStayHitTestable(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := opaqueRootDoc()
	c := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	c.SelectNode("bug")
	c.RefreshSelectedWidget()
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	for _, id := range []string{"summary", "notes"} {
		cn := c.FindCanvasNode(id)
		if cn == nil {
			t.Fatalf("%s: no canvas node after the rebuild", id)
		}
		if cn.Base().Inert {
			t.Errorf("%s: canvas node was marked inert by the root's rebuild — it can never be clicked", id)
		}
		b := cn.Bounds()
		p := render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
		hit := dispatch.HitTest(c, p)
		reached := false
		for w := hit; w != nil; w = w.Parent() {
			if w == core.Widget(cn) {
				reached = true
				break
			}
		}
		if !reached {
			t.Errorf("%s: hit-test at %v resolved to %v, not into the node", id, p, hit)
		}
	}
}
