package pages

import (
	"testing"

	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestDesigner_PanelsDeclaredInSlots pins the Part 1 declarations: the
// inspector, connector, variants and palette side cards are declared in
// their slots' .glimmer.go Build (one child each), and the canvas slot
// holds the tab strip and the (initially hidden) placeholder label.
func TestDesigner_PanelsDeclaredInSlots(t *testing.T) {
	d := newTestDesigner(t)

	slotChild := func(id string) []core.Widget {
		slot := core.FindByID(d, id)
		if slot == nil {
			t.Fatalf("missing slot %q", id)
		}
		return slot.Children()
	}

	// inspector-slot: exactly the declared inspector card.
	ch := slotChild("inspector-slot")
	if len(ch) != 1 || ch[0] != d.inspectorChrome {
		t.Fatalf("inspector-slot children = %v, want [d.inspectorChrome]", ch)
	}
	// connector-slot: exactly the declared signal connector.
	sc := slotChild("connector-slot")
	if len(sc) != 1 || sc[0] != d.signalConnector {
		t.Fatalf("connector-slot children = %v, want [d.signalConnector]", sc)
	}
	// variants-slot: exactly the declared variants panel.
	vp := slotChild("variants-slot")
	if len(vp) != 1 || vp[0] != d.variantsPanel {
		t.Fatalf("variants-slot children = %v, want [d.variantsPanel]", vp)
	}
	// palette-slot: exactly the declared palette card.
	pc := slotChild("palette-slot")
	if len(pc) != 1 {
		t.Fatalf("palette-slot children = %v, want exactly one", pc)
	}
	if _, ok := pc[0].(*cards.Palette); !ok {
		t.Fatalf("palette-slot child is %T, want *cards.Palette", pc[0])
	}
	// canvas-slot: the tab strip, the placeholder label, what is
	// shown with the note tools, the send row, and the file↔design link bar at the bottom.
	cc := slotChild("canvas-slot")
	if len(cc) != 5 {
		t.Fatalf("canvas-slot children = %d, want 5", len(cc))
	}
	var tabStrip *inputs.TabView
	var placeholder *inputs.Label
	for _, c := range cc {
		switch c.ID() {
		case "designer-canvas-tabs":
			if v, ok := c.(*inputs.TabView); ok {
				tabStrip = v
			}
		case "designer-placeholder":
			if v, ok := c.(*inputs.Label); ok {
				placeholder = v
			}
		}
	}
	if tabStrip == nil || placeholder == nil {
		t.Fatalf("canvas-slot children = %v, want the tab strip, the placeholder label and the link bar", cc)
	}
	if cc[3].ID() != "designer-send" || cc[4].ID() != "designer-link" {
		t.Fatalf("last two canvas-slot children = %q, %q, want designer-send then designer-link", cc[3].ID(), cc[4].ID())
	}

	// Tab rows: the placeholder is hidden while any tab is open.
	if d.canvasPlaceholder == nil || d.canvasPlaceholder.IsVisible() {
		t.Fatalf("placeholder = %v, want hidden while a tab is open", d.canvasPlaceholder)
	}
	d.OpenCanvasTab("")
	d.OpenCanvasTab("")
	if got := d.canvasTabs.Stack().Count(); got != 3 {
		t.Fatalf("after two more opens, tab count = %d, want 3", got)
	}
	if d.canvasPlaceholder.IsVisible() {
		t.Error("placeholder should be hidden while tabs are open")
	}
	d.removeCanvasTab(0)
	if got := d.canvasTabs.Stack().Count(); got != 2 {
		t.Fatalf("after closing one tab, count = %d, want 2", got)
	}
	if d.canvasPlaceholder.IsVisible() {
		t.Error("placeholder should stay hidden while a tab remains open")
	}
	for d.canvasTabs.Stack().Count() > 0 {
		d.removeCanvasTab(0)
	}
	if d.canvasTabs.Stack().Count() != 0 {
		t.Fatalf("tab count = %d, want 0", d.canvasTabs.Stack().Count())
	}
	if d.canvasPlaceholder == nil || !d.canvasPlaceholder.IsVisible() {
		t.Error("placeholder should be visible with no open tabs")
	}
}
