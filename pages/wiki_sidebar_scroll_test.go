package pages

import (
	"fmt"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// TestWikiSidebar_TreeIsWrappedInScrollingContainer guards the fix for the
// clipped, unscrollable sidebar. The page tree must live inside a
// vertically-scrolling container, not bare in the page's horizontal layout: a
// bare inputs.Tree does not scroll itself (Tree.Draw clips rows to its body and
// nothing in Tree mutates ScrollY), so rows past the fold would be unreachable.
// If Build() is ever regenerated without the SidebarScroll wrapper, this fails.
func TestWikiSidebar_TreeIsWrappedInScrollingContainer(t *testing.T) {
	w := NewWiki()

	sidebar, ok := core.FindByID(w, "SidebarScroll").(*inputs.Container)
	if !ok {
		t.Fatalf("wiki page has no SidebarScroll container wrapping the nav tree")
	}
	if sidebar.OverflowY != inputs.OverflowAuto {
		t.Fatalf("sidebar container OverflowY = %v, want OverflowAuto so a tall tree scrolls", sidebar.OverflowY)
	}
	tree, ok := core.FindByID(sidebar, "wikiTree").(*inputs.Tree)
	if !ok {
		t.Fatalf("wikiTree is not inside SidebarScroll - the nav tree must be a child of the scrolling container")
	}

	// A tree taller than the rail must expose a scrollable range, so the rows
	// past the fold are reachable.
	root := &inputs.TreeNode{Label: "root", Expanded: true}
	for i := 0; i < 40; i++ {
		root.Children = append(root.Children, &inputs.TreeNode{Label: fmt.Sprintf("page-%02d", i)})
	}
	tree.SetRoot(root)

	sidebar.Layout(render.Rect{X: 0, Y: 0, W: 240, H: 200})
	sidebar.ScrollTo(0, 1_000_000) // clamps to the maximum scrollable offset
	if _, y := sidebar.ScrollOffset(); y <= 0 {
		t.Fatalf("sidebar has no scrollable range for a 40-row tree in a 200px rail; rows past the fold are unreachable")
	}
}
