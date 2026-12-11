package widgets

import (
	"testing"

	"github.com/ricochet2200/glimmer/render"
)

// TestCanvas_PlainVariantShrinksContainer reproduces the reported bug: a
// Container nested in a layout, switched from a padded variant (Default) to
// the chrome-free Plain variant, should lose its 32px (2×SpacingLg) padding
// and shrink — but in the designer it stays the same size. Drives the actual
// inspector path: mutate node.Props["Variant"] then RefreshSelectedWidget.
func TestCanvas_PlainVariantShrinksContainer(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	outer := c.instantiate("Container", map[string]interface{}{"layout": "Vertical", "spacing": 8}, c.doc.Root.ID, -1)
	if outer == nil {
		t.Fatal("outer container not created")
	}
	inner := c.instantiate("Container", map[string]interface{}{"layout": "Horizontal", "spacing": 8, "Variant": "ContainerOutlined"}, outer.NodeID, -1)
	if inner == nil {
		t.Fatal("inner container not created")
	}
	if c.instantiate("Button", map[string]interface{}{"Text": "Hi"}, inner.NodeID, -1) == nil {
		t.Fatal("button not created")
	}

	c.relayout()
	hDefault := c.FindCanvasNode(inner.NodeID).Bounds().H
	if hDefault <= 0 {
		t.Fatalf("inner container has no height after layout: %d", hDefault)
	}

	// Inspector path: change the inner container's Variant to Plain.
	innerNode := c.doc.FindByID(inner.NodeID)
	if innerNode == nil {
		t.Fatal("inner doc node missing")
	}
	innerNode.Props["Variant"] = "ContainerPlain"
	c.SelectNode(inner.NodeID)
	c.RefreshSelectedWidget()

	hPlain := c.FindCanvasNode(inner.NodeID).Bounds().H

	// The bug: a blanket SetMinSize(160,80) on every Container floored the
	// height, so Plain (no padding) stayed at the padded height. After the
	// fix the container sizes to content, so dropping 2×SpacingLg of padding
	// shrinks it.
	if hPlain >= hDefault {
		t.Errorf("Plain variant did not shrink the container: Default H=%d, Plain H=%d (the padding should have dropped)", hDefault, hPlain)
	}
}
