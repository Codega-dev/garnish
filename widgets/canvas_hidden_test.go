package widgets

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// TestCanvas_HiddenWidgetRevealedButPropPreserved is the regression for
// "a widget closed via Open=false vanishes and can't be re-selected." The
// designer must force-reveal the live instance (so it keeps a selectable
// slot) while leaving the doc prop closed so save/codegen/inspector still
// reflect the user's choice.
func TestCanvas_HiddenWidgetRevealedButPropPreserved(t *testing.T) {
	c := newTestCanvas(t)
	c.doc.Root.Children = []models.NodeJSON{
		{Type: "NotificationList", ID: "al", Props: map[string]interface{}{"Open": false}},
	}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	cn := c.FindCanvasNode("al")
	if cn == nil {
		t.Fatalf("no canvas node for the alert")
	}

	// The live instance is force-opened so it still occupies a slot.
	al, ok := cn.Widget.(*inputs.NotificationList)
	if !ok {
		t.Fatalf("alert widget is %T, want *inputs.NotificationList", cn.Widget)
	}
	if !al.Open {
		t.Errorf("live NotificationList.Open = false; designer should force-reveal a hidden widget")
	}
	if b := cn.Bounds(); b.W <= 0 || b.H <= 0 {
		t.Errorf("revealed NotificationList has empty bounds %+v; it must stay selectable", b)
	}

	// The doc prop is untouched — save / codegen / inspector keep showing the
	// user's "hidden" choice.
	if open, _ := c.doc.FindByID("al").Props["Open"].(bool); open {
		t.Errorf("doc Props[Open] = true; the designer reveal must not mutate the doc")
	}
	if !c.nodeHiddenByOpenProp("al") {
		t.Errorf("nodeHiddenByOpenProp = false; the affordance pass would skip the hidden node")
	}
}

// TestCanvas_VisibleWidgetNotFlaggedHidden guards against the affordance
// firing for a normal (open) widget.
func TestCanvas_VisibleWidgetNotFlaggedHidden(t *testing.T) {
	c := newTestCanvas(t)
	c.doc.Root.Children = []models.NodeJSON{
		{Type: "NotificationList", ID: "al", Props: map[string]interface{}{"Open": true}},
	}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	if c.nodeHiddenByOpenProp("al") {
		t.Errorf("open NotificationList flagged as hidden")
	}
}

// TestCanvas_ClosedDrawerRevealedWithNavSelectable pins the shell-editing
// contract: a temporary drawer the user left closed still reveals its live
// instance in the designer (so its nav buttons keep a selectable slot),
// while the doc prop stays closed so save/codegen keep the user's choice.
func TestCanvas_ClosedDrawerRevealedWithNavSelectable(t *testing.T) {
	c := newTestCanvas(t)
	c.doc.Root.Children = []models.NodeJSON{
		{Type: "Drawer", ID: "dr", Props: map[string]interface{}{"Open": false}, Children: []models.NodeJSON{
			{Type: "Button", ID: "nav0", Props: map[string]interface{}{"text": "Home"}},
		}},
	}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	cn := c.FindCanvasNode("dr")
	if cn == nil {
		t.Fatal("no canvas node for the drawer")
	}
	dr, ok := cn.Widget.(*inputs.Drawer)
	if !ok {
		t.Fatalf("drawer widget is %T, want *inputs.Drawer", cn.Widget)
	}
	if !dr.Open {
		t.Errorf("live Drawer.Open = false; designer should force-reveal a closed drawer")
	}
	nav := c.FindCanvasNode("nav0")
	if nav == nil {
		t.Fatal("no canvas node for the drawer's nav button")
	}
	if b := nav.Bounds(); b.W <= 0 || b.H <= 0 {
		t.Errorf("revealed nav button has empty bounds %+v; it must stay selectable", b)
	}
	if open, _ := c.doc.FindByID("dr").Props["Open"].(bool); open {
		t.Errorf("doc Props[Open] = true; the designer reveal must not mutate the doc")
	}
}
