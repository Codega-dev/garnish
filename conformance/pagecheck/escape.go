package pagecheck

import (
	"fmt"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// Escape is one containment violation with the rectangles that prove it: a
// child laid out partly or wholly outside the parent that is supposed to
// contain it on an axis the parent does not scroll. The framework clips a
// child to its parent when drawing (core.DrawChildrenClipped), so an escape
// on a non-scrollable axis is exactly the content a user never sees;
// content past a scrollable axis is reachable by scrolling and is not an
// escape.
type Escape struct {
	ChildID, ParentID string
	Child, Parent     render.Rect
}

// scroller is any widget whose overflow is interactively scrollable per
// axis. *inputs.Container and *inputs.Tree implement it directly, and
// garnish widgets that embed a Container (ReviewPanel, Inspector, …)
// promote the methods, so one assertion covers all three. *editors.Editor
// does not implement the interface — it always scrolls vertically, with no
// overflow mode — so scrollsY special-cases it below.
type scroller interface {
	ScrollsX() bool
	ScrollsY() bool
}

func scrollsX(parent core.Widget) bool {
	if s, ok := parent.(scroller); ok {
		return s.ScrollsX()
	}
	return false
}

func scrollsY(parent core.Widget) bool {
	if s, ok := parent.(scroller); ok {
		return s.ScrollsY()
	}
	// An Editor always scrolls vertically (scrollbar + wheel + drag over
	// offsetY): a taller document is reachable by scrolling, never clipped
	// away. It has no horizontal scroll, so scrollsX has no such carve-out —
	// a wide embed past the editor's edge stays a violation.
	if _, ok := parent.(*editors.Editor); ok {
		return true
	}
	return false
}

// pannableStripTabs returns the header buttons of parent when it is a
// TabView whose strip currently overflows — the tabs its strip pans rather
// than clips — or nil. The stack page and any other child keep the normal
// containment rule: only the strip scrolls.
func pannableStripTabs(parent core.Widget) map[core.Widget]bool {
	tv, ok := parent.(*inputs.TabView)
	if !ok || !tv.StripOverflows() {
		return nil
	}
	out := map[core.Widget]bool{}
	for i := 0; i < tv.RailLen(); i++ {
		if b := tv.HeaderButton(i); b != nil {
			out[b] = true
		}
	}
	return out
}

// Describe is the one-line prose form used in findings and ticket text.
func (e Escape) Describe() string {
	return fmt.Sprintf("child %s (%d,%d %dx%d) escapes parent %s (%d,%d %dx%d)",
		e.ChildID, e.Child.X, e.Child.Y, e.Child.W, e.Child.H,
		e.ParentID, e.Parent.X, e.Parent.Y, e.Parent.W, e.Parent.H)
}

// Escapes walks a laid-out tree and returns every containment violation, in
// tree order. Callers that only want to know whether the page is clean can test
// the length; callers drawing the defect need the rectangles, which is why this
// keeps them rather than rendering straight to prose.
//
// A zero-area child is skipped: hidden and collapsed widgets are parked at a
// zero rect by design, and reporting them would bury the real violations.
func Escapes(root core.Widget) []Escape {
	var out []Escape
	collectEscapes(root, &out)
	return out
}

func collectEscapes(parent core.Widget, out *[]Escape) {
	pb := parent.Bounds()
	// An overflowing tab strip holds its tabs at natural width and pans them
	// (wheel + edge arrows): a tab laid past the strip edge is reachable,
	// not clipped. A fitting strip does not scroll, so a tab past its edge
	// can never be seen or clicked — that one stays a violation.
	pannable := pannableStripTabs(parent)
	for _, child := range parent.Children() {
		cb := child.Bounds()
		if cb.W <= 0 || cb.H <= 0 {
			continue // hidden/collapsed
		}
		if pannable[child] {
			continue
		}
		if pb.W > 0 && pb.H > 0 {
			escLeft := cb.X < pb.X
			escTop := cb.Y < pb.Y
			escRight := cb.X+cb.W > pb.X+pb.W
			escBottom := cb.Y+cb.H > pb.Y+pb.H
			// Content past a scrollable axis is reachable by scrolling, not
			// clipped away — a scrollable parent holding taller/wider content
			// is the design, not a defect. Only an escape on a
			// non-scrollable axis is a violation.
			if (escLeft || escRight) && scrollsX(parent) {
				escLeft, escRight = false, false
			}
			if (escTop || escBottom) && scrollsY(parent) {
				escTop, escBottom = false, false
			}
			if escLeft || escTop || escRight || escBottom {
				*out = append(*out, Escape{
					ChildID: child.ID(), ParentID: parent.ID(), Child: cb, Parent: pb,
				})
			}
		}
		collectEscapes(child, out)
	}
}
