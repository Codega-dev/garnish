package pages

import (
	"testing"
	"path/filepath"

	"example.com/garnish/app/designs"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

func TestDebugOverlayHit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pages", "home.glimmer.go")
	seedGlimmerFile(t, path)
	fc := &fakeLinkClient{rows: []designs.FileDesign{{ID: "d-1", Name: "Home", State: "review"}}}
	sc := &fakeSendClient{bundle: designs.Bundle{TicketID: "d-1", Name: "Home", State: "review"}}
	d := sendDesigner(t, dir, fc, sc)
	d.OpenCanvasTab(path)
	waitLink(t, d, "design named", func() bool { return linkText(t, d) == "Design: Home · review" })
	waitSendShown(t, d, "send row shown", true)
	d.canvas.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"})
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	ov := d.canvas.Overlay()
	d.canvas.SetOverlayTool(inputs.ToolPen)
	hit := dispatch.HitTest(d.canvas, render.Point{X: 200, Y: 200})
	t.Logf("hit=%T %v (overlay=%v)", hit, hit, ov)
	for w := core.Widget(hit); w != nil; w = w.Parent() {
		t.Logf("  chain: %T id=%s handled=%v", w, w.ID(), w.Base().OnMouseDown != nil)
	}
}
