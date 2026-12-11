package widgets

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// tabDropCanvas builds a laid-out canvas holding a TabView with two Container
// tab pages; page0 (active) carries one Label so its content area is populated
// — the shape that triggered the bug. Returns the canvas plus the active tab's
// content bounds.
func tabDropCanvas(t *testing.T) (*Canvas, render.Rect) {
	t.Helper()
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{{
		Type:  "TabView",
		ID:    "tabs",
		Props: map[string]interface{}{"tabLabels": []interface{}{"One", "Two"}},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "page0", Props: map[string]interface{}{"layout": "Vertical", "spacing": 8},
				Children: []models.NodeJSON{{Type: "Label", ID: "lbl0", Props: map[string]interface{}{"Text": "Page 0"}}}},
			{Type: "Container", ID: "page1", Props: map[string]interface{}{"layout": "Vertical"}},
		},
	}}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	return c, c.FindCanvasNode("page0").Bounds()
}

// TestCanvas_DropIntoTabContentStaysInPage is the regression for the
// user-reported "the tab widget isn't accepting the drop." A tab host
// (TabView / SidebarTabs) is not a direct drop target (isDropTarget excludes
// it): its direct children are tab PAGES, so a content drop must resolve into
// the active page, never into the TabView (which would spawn a new tab).
func TestCanvas_DropIntoTabContentStaysInPage(t *testing.T) {
	// Every interior point of the active page must drop into page0, never add a
	// tab — including right at the page's top/bottom edge and on its existing
	// child.
	cases := map[string]func(pb render.Rect) render.Point{
		"center":          func(pb render.Rect) render.Point { return render.Point{X: pb.X + pb.W/2, Y: pb.Y + pb.H/2} },
		"on existing lbl": func(pb render.Rect) render.Point { return render.Point{X: pb.X + pb.W/2, Y: pb.Y + 4} },
		"top edge band":   func(pb render.Rect) render.Point { return render.Point{X: pb.X + pb.W/2, Y: pb.Y + 2} },
		"bottom edge band": func(pb render.Rect) render.Point {
			return render.Point{X: pb.X + pb.W/2, Y: pb.Y + pb.H - 2}
		},
	}
	for name, posFn := range cases {
		t.Run(name, func(t *testing.T) {
			c, pb := tabDropCanvas(t)
			beforeTabs := len(c.doc.FindByID("tabs").Children)
			beforePage := len(c.doc.FindByID("page0").Children)

			paletteDrop(c, "Button", posFn(pb))

			if got := len(c.doc.FindByID("tabs").Children); got != beforeTabs {
				t.Errorf("TabView child (tab) count changed %d→%d — the drop spawned a new tab instead of landing in the page", beforeTabs, got)
			}
			if got := len(c.doc.FindByID("page0").Children); got != beforePage+1 {
				t.Errorf("page0 child count = %d, want %d (the dropped Button should land in the active page)", got, beforePage+1)
			}
		})
	}
}

// TestCanvas_DropTargetsActiveTabNotLast is the regression for "dropping onto
// tabs always lands on the last tab instead of the selected one." A tab host
// only lays out its active page, so once a tab has been visited its page keeps
// stale bounds covering the content area; the flat hit-test then picked the
// last such page. The drop must land in the *currently active* page.
func TestCanvas_DropTargetsActiveTabNotLast(t *testing.T) {
	c, _ := tabDropCanvas(t)
	tv, ok := c.FindCanvasNode("tabs").Widget.(interface {
		Select(int)
		Active() int
	})
	if !ok {
		t.Fatal("TabView does not expose Select/Active")
	}
	// Visit tab 1 (lays out page1, giving it bounds), then return to tab 0.
	// page1 now retains stale bounds over the content while page0 is shown.
	tv.Select(1)
	tv.Select(0)
	if tv.Active() != 0 {
		t.Fatalf("active tab = %d, want 0", tv.Active())
	}

	pb := c.FindCanvasNode("page0").Bounds()
	paletteDrop(c, "Button", render.Point{X: pb.X + pb.W/2, Y: pb.Y + pb.H/2})

	if got := len(c.doc.FindByID("page0").Children); got != 2 {
		t.Errorf("page0 children = %d, want 2 (Label + the dropped Button) — the drop must land in the active tab", got)
	}
	if got := len(c.doc.FindByID("page1").Children); got != 0 {
		t.Errorf("page1 children = %d, want 0 — the drop must not land in the inactive (last) tab", got)
	}
}

// TestCanvas_RefreshPreservesActiveTab is the regression for "editing a tab
// label snaps the canvas back to the first tab." A tab-header property edit in
// the inspector calls RefreshSelectedWidget → refreshNodeWidget, which rebuilds
// the TabView from Props; a freshly-constructed TabView defaults to tab 0, so
// the previously-shown tab must be restored across the rebuild.
func TestCanvas_RefreshPreservesActiveTab(t *testing.T) {
	c, _ := tabDropCanvas(t)
	tv, ok := c.FindCanvasNode("tabs").Widget.(*inputs.TabView)
	if !ok {
		t.Fatal("tabs node is not a *TabView")
	}
	tv.Select(1)
	if tv.Active() != 1 {
		t.Fatalf("setup: active tab = %d, want 1", tv.Active())
	}

	c.refreshNodeWidget("tabs") // what an inspector tab-header edit triggers

	tv2, ok := c.FindCanvasNode("tabs").Widget.(*inputs.TabView)
	if !ok {
		t.Fatal("tabs node is not a *TabView after refresh")
	}
	if tv2.Active() != 1 {
		t.Errorf("after refresh active tab = %d, want 1 — the rebuild snapped back to the first tab", tv2.Active())
	}
}

// TestCanvas_TabHeaderDoubleClickEditsLabel covers the inline tab-rename:
// double-clicking a selected tab header enters the header button's in-place
// editor, and committing writes the new label back to both the node's
// tabLabels prop and the live widget.
func TestCanvas_TabHeaderDoubleClickEditsLabel(t *testing.T) {
	c, _ := tabDropCanvas(t)
	cn := c.FindCanvasNode("tabs")
	tv, ok := cn.Widget.(*inputs.TabView)
	if !ok {
		t.Fatal("tabs node is not a *TabView")
	}
	if cn.onDoubleClick == nil {
		t.Fatal("tab rename hook not installed (cn.onDoubleClick is nil)")
	}
	// The first click of the double-click selects the tab header at idx 1.
	c.selectTabHeader("tabs", 1)
	cn.onDoubleClick("tabs")

	btn := tv.HeaderButton(1)
	if btn == nil || !btn.IsEditing() {
		t.Fatalf("double-click did not begin editing tab 1's header button")
	}

	c.commitTabRename("tabs", tv, 1, "Renamed")
	if got := nodeops.GetTabLabels(c.doc.FindByID("tabs")); len(got) < 2 || got[1] != "Renamed" {
		t.Errorf("tabLabels = %v, want index 1 == \"Renamed\"", got)
	}
}

// TestCanvas_DragOverTabContentTargetsPage locks the OnDragOver resolution that
// the drop depends on: hovering the active page resolves dropTarget to the
// page, not the TabView, so the inline preview appears inside the tab.
func TestCanvas_DragOverTabContentTargetsPage(t *testing.T) {
	c, pb := tabDropCanvas(t)
	pos := render.Point{X: pb.X + pb.W/2, Y: pb.Y + 4} // on the existing label, in the top band
	c.OnDragEnter(&core.DragEvent{PayloadType: PaletteMime, Payload: "Button"})
	ev := &core.DragEvent{PayloadType: PaletteMime, Payload: "Button", Pos: pos}
	c.OnDragOver(ev)
	if c.dropTarget != "page0" {
		t.Errorf("dropTarget = %q, want \"page0\" (a drop over tab content must target the page, not the TabView)", c.dropTarget)
	}
	if !ev.PreviewPainted {
		t.Error("no inline preview painted inside the tab page")
	}
}
