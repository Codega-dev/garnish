package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/datetime"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// TestTier2VariantsLiveOnCanvas: the Tier-2 variants take effect on a dropped
// widget — a ButtonGroup set to Split with three members wears the Split look,
// a DateRangePicker set to Toolbar presents as a button, a Timeline set to
// Feed builds.
func TestTier2VariantsLiveOnCanvas(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	root := c.Doc().Root.ID

	member := func(l string) map[string]interface{} { return map[string]interface{}{"Label": l} }
	bg := c.Instantiate("ButtonGroup", map[string]interface{}{
		"VariantName": "Split",
		"members":     []interface{}{member("Save"), member("Save and close"), member("Save as draft")},
	}, root, 0)
	if bg == nil {
		t.Fatal("instantiate ButtonGroup returned nil")
	}
	g, ok := bg.Widget.(*inputs.ButtonGroup)
	if !ok {
		t.Fatalf("ButtonGroup widget = %T", bg.Widget)
	}
	if g.Look != inputs.ButtonGroupSplit {
		t.Errorf("Look = %v, want ButtonGroupSplit", g.Look)
	}
	if n := len(g.Children()); n != 3 {
		t.Errorf("members = %d, want 3", n)
	}

	dr := c.Instantiate("DateRangePicker", map[string]interface{}{"VariantName": "Toolbar"}, root, 1)
	if dr == nil {
		t.Fatal("instantiate DateRangePicker returned nil")
	}
	p, ok := dr.Widget.(*datetime.DateRangePicker)
	if !ok {
		t.Fatalf("DateRangePicker widget = %T", dr.Widget)
	}
	if p.PickerMode() != datetime.Toolbar {
		t.Errorf("PickerMode = %v, want Toolbar", p.PickerMode())
	}

	tl := c.Instantiate("Timeline", map[string]interface{}{"VariantName": "Feed"}, root, 2)
	if tl == nil {
		t.Fatal("instantiate Timeline returned nil")
	}
	if v, ok := tl.Widget.(*inputs.Timeline); !ok || v.Variant() != inputs.TimelineFeed {
		t.Errorf("Timeline widget = %T, want Feed variant", tl.Widget)
	}
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
}
