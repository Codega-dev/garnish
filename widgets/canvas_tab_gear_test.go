package widgets

import (
	"testing"

	"example.com/garnish/app/nodeops"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestCanvas_GearAddedTabRebuilds is the live-rebuild half of the header-gear
// tab editor (moved from tab_collection_test.go which now lives in cards):
// a doc edit in the adapter's shape (new child + tabLabels entry, as the gear
// writes it, minted by the canvas allocator) followed by refreshNodeWidget
// rebuilds the live TabView with the new tab — proving the adapter writes
// what ApplyTabsInOrder reads. It lives here (not in cards) because it needs
// a live Canvas, which would be an import cycle from cards.
func TestCanvas_GearAddedTabRebuilds(t *testing.T) {
	c, _ := tabDropCanvas(t)
	node := c.doc.FindByID("tabs")
	if node == nil {
		t.Fatal("tabs node missing")
	}
	minted := c.NewChildNode("Container")
	node.Children = append(node.Children, minted)
	labels := nodeops.GetTabLabels(node)
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	node.Props["tabLabels"] = append(labels, "Tab 3")
	c.refreshNodeWidget("tabs")
	cn := c.FindCanvasNode("tabs")
	tv, ok := cn.Widget.(*inputs.TabView)
	if !ok {
		t.Fatal("tabs node is not a *TabView after refresh")
	}
	if tv.RailLen() != 3 {
		t.Fatalf("live TabView has %d tabs after a gear Add, want 3", tv.RailLen())
	}
	if got := nodeops.GetTabLabels(c.doc.FindByID("tabs")); len(got) != 3 || got[2] != "Tab 3" {
		t.Fatalf("tabLabels = %v, want [One Two Tab 3]", got)
	}
}
