package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
)

// TestCanvas_ResizeStretchPropagatesThroughCanvasNodeWrapper exercises the
// bug where CanvasNode wrapping a child Container hid the inner widget's
// Hints from the parent's layout: setting StretchV=1 on the middle child
// had no effect because the parent's VerticalLayout iterates over
// CanvasNodes and reads ch.Base().Hints (the wrapper's hints, always 0).
// After the fix, applyHintsProps mirrors hints onto the wrapper too.
func TestCanvas_ResizeStretchPropagatesThroughCanvasNodeWrapper(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Container"}) {
		t.Fatalf("drop parent")
	}
	parentID := c.Doc().Root.Children[0].ID

	for i, props := range []map[string]interface{}{
		{"layout": "Vertical", "spacing": 8},
		{"layout": "Vertical", "spacing": 8, hintsKey: map[string]interface{}{"stretchV": 1}},
		{"layout": "Vertical", "spacing": 8},
	} {
		if cn := c.Instantiate("Container", props, parentID, i); cn == nil {
			t.Fatalf("instantiate child %d", i)
		}
	}
	parentDoc := &c.Doc().Root.Children[0]
	parentDoc.Props[hintsKey] = map[string]interface{}{"fixedW": 500, "fixedH": 500}
	c.SetSelectedID(parentID)
	c.RefreshSelectedWidget()
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	mid := parentDoc.Children[1]
	midCN := c.FindCanvasNode(mid.ID)

	if got := midCN.Base().Hints.StretchV; got != 1 {
		t.Errorf("CanvasNode wrapper StretchV: want 1, got %d (wrapper hides hints from parent layout)", got)
	}

	if midCN.Bounds().H <= 80 {
		t.Errorf("middle didn't stretch vertically: H=%d (expected >> 80)", midCN.Bounds().H)
	}
}

// TestCanvas_FixedSizeMirroredToWrapper covers the second half of the bug:
// a fixed size in props must land on the CanvasNode wrapper (Min == Max), not
// just the inner widget — the parent layout reads the wrapper's hints. Without
// the mirror, a fixed size silently fails to take effect on parents whose own
// parent uses stretch/distribute logic to size them.
func TestCanvas_FixedSizeMirroredToWrapper(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Container"}) {
		t.Fatalf("drop")
	}
	id := c.Doc().Root.Children[0].ID

	doc := c.Doc().FindByID(id)
	doc.Props[hintsKey] = map[string]interface{}{"fixedW": 400, "fixedH": 300}
	c.SetSelectedID(id)
	c.RefreshSelectedWidget()

	cn := c.FindCanvasNode(id)
	h := cn.Base().Hints
	if h.Min.W != 400 || h.Max.W != 400 {
		t.Errorf("wrapper width: want Min==Max==400, got Min.W=%d Max.W=%d", h.Min.W, h.Max.W)
	}
	if h.Min.H != 300 || h.Max.H != 300 {
		t.Errorf("wrapper height: want Min==Max==300, got Min.H=%d Max.H=%d", h.Min.H, h.Max.H)
	}
}

// TestCanvas_InputFillsRowMatchingRuntime guards WYSIWYG: a TextInput /
// NumberInput on the canvas self-stretches to fill its row (the widget's
// SetStretch(1,0) default) exactly as it does in the running app — it is NOT
// force-capped to its character-capacity content width. The designer used to
// cap it, which diverged from runtime; the per-instance Fixed Width / Horizontal
// stretch inspector controls are how you opt out now.
func TestCanvas_InputFillsRowMatchingRuntime(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "NumberInput"}) {
		t.Fatalf("drop NumberInput")
	}
	cn := c.FindCanvasNode(c.Doc().Root.Children[0].ID)
	if cn == nil {
		t.Fatalf("canvas node for dropped NumberInput not found")
	}
	h := cn.Base().Hints
	if h.StretchH != 1 {
		t.Errorf("input should self-stretch to fill its row (StretchH=1), got %d", h.StretchH)
	}
	if h.Max.W != 0 {
		t.Errorf("input width must not be capped (Max.W=0 = unbounded), got %d", h.Max.W)
	}
}
