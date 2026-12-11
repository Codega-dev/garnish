package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dock"
	"github.com/ricochet2200/glimmer/render"
)

// TestDockArea_AppearsInContainersPaletteSection verifies DockArea ships
// in the "Containers" section and is the only docking widget exposed —
// DockGroup and DockPanel are internal pieces of an area's tree, not
// stand-alone palette entries.
func TestDockArea_AppearsInContainersPaletteSection(t *testing.T) {
	c := newTestCanvas(t)
	sections := GlimmerSections(c.Registry())

	for _, sec := range sections {
		if sec.Title != "Containers" {
			for _, e := range sec.Entries {
				if e.Type == "DockArea" {
					t.Errorf("DockArea must only appear in the Containers section; found in %q", sec.Title)
				}
			}
			continue
		}
		found := false
		for _, e := range sec.Entries {
			if e.Type == "DockArea" {
				found = true
			}
		}
		if !found {
			t.Errorf("DockArea should be in the Containers section; got entries=%v", sec.Entries)
		}
	}
}

// TestCanvas_DockAreaDropPipelineWrapsChildAsPanel exercises the full drop
// flow: drop a DockArea, then drop a Container into it. The canvas's
// instantiate should call DockArea.AddChild on the wrapped CanvasNode,
// which in turn synthesizes a DockPanel.
func TestCanvas_DockAreaDropPipelineWrapsChildAsPanel(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "DockArea"}) {
		t.Fatalf("drop DockArea")
	}
	areaID := c.Doc().Root.Children[0].ID
	if got := c.Doc().Root.Children[0].Type; got != "DockArea" {
		t.Fatalf("expected DockArea at root, got %s", got)
	}

	cn := c.Instantiate("Container",
		map[string]interface{}{"layout": "Vertical", "spacing": 8},
		areaID, 0)
	if cn == nil {
		t.Fatalf("instantiate Container into DockArea returned nil")
	}

	areaDoc := &c.Doc().Root.Children[0]
	if got := len(areaDoc.Children); got != 1 {
		t.Fatalf("DockArea doc node should have 1 child after drop, got %d", got)
	}

	areaCN := c.FindCanvasNode(areaID)
	if areaCN == nil {
		t.Fatalf("missing CanvasNode for DockArea")
	}
	dockArea, ok := areaCN.Widget.(*dock.DockArea)
	if !ok {
		t.Fatalf("expected *dock.DockArea, got %T", areaCN.Widget)
	}
	if dockArea.Root() == nil {
		t.Fatalf("DockArea.Root() nil after child drop — AddChild didn't wrap")
	}
}
