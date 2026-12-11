package pages

import (
	"testing"

	"example.com/garnish/app/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// TestRefreshInspector_RailClickSyncsChrome is the regression for stale
// inspector chrome after a rail click: the tab-entry body rendered into
// the custom-fields slot, but the persistent chrome (header, gear,
// variant combo, Fields trees) kept showing the previous selection until
// an unrelated rebuild. Selecting a NotificationList (rich variants) and then a
// tab rail entry must move the Variant combo onto the TabView.
func TestRefreshInspector_RailClickSyncsChrome(t *testing.T) {
	if len(catalog.VariantsInfo("NotificationList")) == 0 {
		t.Fatal("setup: NotificationList should carry catalog variants")
	}
	d := newTestDesigner(t)
	c := d.ActiveCanvas()
	if c == nil {
		t.Fatal("setup: designer has no active canvas")
	}
	if d.inspectorChrome == nil {
		t.Fatal("setup: designer has no inspector chrome")
	}
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "NotificationList"}) {
		t.Fatal("setup: OnDrop should have accepted NotificationList")
	}
	alertID := c.Doc().Root.Children[0].ID
	c.SelectNode(alertID)
	d.RefreshInspector()

	combo, ok := core.FindByID(d.inspectorChrome, "ed_fld_Variant").(*inputs.ComboBox)
	if !ok || combo == nil {
		t.Fatal("setup: inspector has no ed_fld_Variant combo")
	}
	if !combo.Base().IsVisible() {
		t.Fatal("setup: combo should be visible for NotificationList (it has variants)")
	}
	alertOpts := append([]string(nil), combo.Options()...)

	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "TabView"}) {
		t.Fatal("setup: OnDrop should have accepted TabView")
	}
	tabID := ""
	for i := range c.Doc().Root.Children {
		if c.Doc().Root.Children[i].Type == "TabView" {
			tabID = c.Doc().Root.Children[i].ID
		}
	}
	if tabID == "" {
		t.Fatal("setup: TabView drop left no TabView child")
	}
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	cn := c.FindCanvasNode(tabID)
	if cn == nil {
		t.Fatal("setup: no canvas node for the TabView")
	}
	tv, ok := cn.Widget.(*inputs.TabView)
	if !ok {
		t.Fatalf("setup: TabView node is %T", cn.Widget)
	}
	btn := tv.HeaderButton(0)
	if btn == nil || btn.Bounds().IsEmpty() {
		t.Fatal("setup: tab 0 header button has no bounds")
	}
	mid := render.Point{X: btn.Bounds().X + btn.Bounds().W/2, Y: btn.Bounds().Y + btn.Bounds().H/2}
	cn.OnMouseDown(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: mid})
	if _, _, ok := c.SelectedTabHeader(); !ok {
		t.Fatalf("setup: header click did not arm a rail selection (selected=%q)", c.Selected())
	}
	d.RefreshInspector()

	tabVariants := catalog.VariantsInfo("TabView")
	if len(tabVariants) == 0 {
		if combo.Base().IsVisible() {
			t.Errorf("stale chrome: Variant combo still shows %v after a rail click (TabView has no variants)", alertOpts)
		}
		return
	}
	got := combo.Options()
	if len(got) != len(tabVariants) {
		t.Errorf("combo options = %v, want the TabView variants", got)
	}
}
