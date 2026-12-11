package widgets

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
)

// One visibility rule for the canvas hit-test.
//
// A node is hittable for a drop iff it is reachable from the canvas root
// through Children() (not AllChildren()), every widget on that chain
// IsVisible(), and the cursor lies inside the intersection of the node's
// bounds with every scrolling ancestor's viewport.
//
// This makes an inactive TabView page, an inactive StackedWidget page, a
// collapsed Accordion body, a Stepper step not shown, and a scrolled-out
// row all the same case: hidden content is not reachable through Children()
// (the one-page-at-a-time hosts expose only the shown page), or it fails
// the viewport intersection (scrolled content keeps stale screen bounds
// outside the scroller's viewport).
//
// The designer force-reveals closed Drawers and Open=false widgets so they
// stay selectable on the design surface (see revealHiddenForDesigner and
// nodeHiddenByOpenProp) — those stay hittable; keep that.
//
// **invariant:** hittableForDrop(n, pos) implies n.Bounds().ContainsPoint(pos)
// except for the document root, which is always hittable as the fallback
// drop target.
func (c *Canvas) hittableForDrop(n *CanvasNode, pos render.Point) bool {
	if n == nil {
		return false
	}
	// The open document's root is the implicit drop target — the gutter
	// fallback when the cursor is over no droppable container. It is
	// hittable by construction so every aim resolves somewhere.
	if n.NodeID == c.doc.Root.ID {
		return true
	}
	if !n.Bounds().ContainsPoint(pos) {
		return false
	}
	if !c.nodeReachable(n) {
		return false
	}
	return c.posInViewportChain(n, pos)
}

// nodeReachable reports whether n is reachable from the canvas root through
// Children() (not AllChildren()) with every widget on the chain visible.
//
// Hidden pages/bodies fail here: StackedWidget.Children() exposes only the
// active page, Accordion.Children() omits the body when collapsed
// (revealed == 0), Stepper's content stack shows one step, TabView routes
// through the same stack. Closed Drawers and Open=false widgets are
// force-revealed for the designer, so a visibility failure on a node the
// user closed is excused and the node stays reachable.
func (c *Canvas) nodeReachable(n *CanvasNode) bool {
	if n == nil {
		return false
	}
	cur := n
	for cur != nil {
		// Visibility of this level — excused when the designer
		// force-reveals a user-closed widget.
		if !c.nodeHiddenByOpenProp(cur.NodeID) {
			if b := cur.Widget.Base(); b != nil && !b.IsVisible() {
				return false
			}
			// The CanvasNode wrapper itself is never hidden, but check
			// it the same way for completeness.
			if cb := cur.Base(); cb != nil && !cb.IsVisible() {
				return false
			}
		}
		parentID := cur.ParentNodeID
		if parentID == "" {
			// Top-level node: attached directly under the canvas.
			return true
		}
		parent := c.FindCanvasNode(parentID)
		if parent == nil {
			return false
		}
		if !childReachableThrough(parent.Widget, cur) {
			return false
		}
		cur = parent
	}
	return true
}

// childReachableThrough reports whether child (a *CanvasNode) is reachable
// from host through Children() — descending through the host's internal
// chrome (a Dialog's body host, a Stepper's page stack, an Accordion's body
// container) but stopping at nested CanvasNodes, which are other design
// nodes' subtrees, not this host's internals.
func childReachableThrough(host core.Widget, child *CanvasNode) bool {
	if host == nil || child == nil {
		return false
	}
	var walk func(w core.Widget) bool
	walk = func(w core.Widget) bool {
		if w == nil {
			return false
		}
		for _, k := range w.Children() {
			if k == core.Widget(child) {
				return true
			}
			if _, nested := k.(*CanvasNode); nested {
				continue
			}
			if walk(k) {
				return true
			}
		}
		return false
	}
	return walk(host)
}

// DragFeedback reports the canvas move-drag cue for the gesture harness:
// active while a canvas move is in flight, visible while the user can see
// something (the inline preview live in the layout, or the parked preview
// at the slot rect). The harness checks this for *any* active drag — the
// drag layer and the captured widget — so an invisible move drag fails the
// same way an invisible palette drag does.
//
// **invariant:** when active is false, visible is false.
func (c *Canvas) DragFeedback() (active, visible bool) {
	if !c.moveActive {
		return false, false
	}
	if c.dragGhost != nil && c.dragGhostParentID != "" {
		if host := c.ghostHostWidget(c.dragGhostParentID); host != nil && ghostIsLive(host, c.dragGhost) {
			return true, true
		}
	}
	if !c.dropGhost.IsEmpty() {
		return true, true
	}
	// A move drag hands the dragged widget itself to the ghost: while the
	// preview is parked in the layout the widget is on screen even before
	// the slot rect is computed.
	if c.dragGhost != nil {
		return true, true
	}
	return true, false
}

// scrollingViewport is the small contract a scrollable container exposes.
// Container.ScrollsX/ScrollsY report interactive scrolling (Auto/Scroll);
// the viewport is the container's own bounds — content past it is clipped
// at draw time and reachable only by scrolling, not by aiming above it.
type scrollingViewport interface {
	ScrollsX() bool
	ScrollsY() bool
}

// posInViewportChain reports whether pos lies inside every scrolling
// ancestor's viewport. A row scrolled above an OverflowAuto container keeps
// screen bounds outside that viewport but still ContainsPoint a cursor aimed
// at the gutter above the scroller — the intersection rejects it, so drops
// aimed above a scrolled list never land in its invisible rows.
func (c *Canvas) posInViewportChain(n *CanvasNode, pos render.Point) bool {
	curID := n.ParentNodeID
	for curID != "" {
		parent := c.FindCanvasNode(curID)
		if parent == nil {
			return false
		}
		if sv, ok := parent.Widget.(scrollingViewport); ok && (sv.ScrollsX() || sv.ScrollsY()) {
			if b := parent.Bounds(); !b.ContainsPoint(pos) {
				return false
			}
		}
		curID = parent.ParentNodeID
	}
	return true
}
