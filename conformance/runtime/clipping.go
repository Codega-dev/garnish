package runtime

import (
	"fmt"

	"example.com/garnish/conformance"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/render"
)

// clipRects are the hostile layout shapes every widget is driven through:
// roomy, short-and-wide, tall-and-narrow, and small-square. Each rectangle
// is raised to the widget's own declared minimum before use, because a
// layout never gives a widget less than its Hints.Min. The non-zero
// origin catches children escaping toward negative coordinates, which a
// 0,0-origin walk cannot distinguish from the parent edge.
var clipRects = []render.Rect{
	{X: 10, Y: 10, W: 380, H: 280},
	{X: 10, Y: 10, W: 320, H: 48},
	{X: 10, Y: 10, W: 48, H: 240},
	{X: 10, Y: 10, W: 72, H: 72},
}

// raisedToMin returns r raised to the widget's own declared minimum: it
// measures the widget at r's size, then raises W to Hints.Min.W when that is
// larger and H to Hints.Min.H when that is larger. X and Y stay. A nil Base
// returns r unchanged.
func raisedToMin(w core.Widget, r render.Rect) render.Rect {
	safeRun(func() { w.Measure(render.Constraints{MaxW: r.W, MaxH: r.H}) })
	b := w.Base()
	if b == nil {
		return r
	}
	if b.Hints.Min.W > r.W {
		r.W = b.Hints.Min.W
	}
	if b.Hints.Min.H > r.H {
		r.H = b.Hints.Min.H
	}
	return r
}

// CheckClipping lays one constructed widget out at each hostile rect, raised
// to the widget's own declared minimum because a layout never gives a widget
// less, and walks its tree asserting every visible child's bounds stay inside
// its parent's on axes the parent does not scroll. A widget that still lets a
// child escape has no minimum or one too small for its content, and the fix
// is the widget's Hints.Min. A violation means the widget's Layout can paint
// children outside itself on a non-scrollable axis — the
// "clipped/overflowing content" bug class (and the hit-test stealing that
// comes with it). Reusable as an RL reward term on a single constructed
// widget.
//
// Content past a scrollable axis is reachable by scrolling, not clipped away
// (the same rule conformance/pagecheck applies to whole pages), so a scroll
// viewport holding larger content is the design, not a defect. Hidden children
// (collapsed, empty bounds) are skipped.
func CheckClipping(w core.Widget, name string) []conformance.Finding {
	// Populate data-driven widgets (Tree/Table/List) with sample rows so the
	// containment walk sees real content — an empty skeleton fits any box and
	// hides the row/cell overflow this rule exists to catch. No-op for widgets
	// that aren't Previewable, so the non-data baseline is unchanged.
	safeRun(func() { core.PreviewTree(w) })
	return checkClippingPreviewed(w, name)
}

// checkClippingPreviewed is CheckClipping for a widget whose preview content
// is already seeded (constructSafe runs core.PreviewTree), so the sweep does
// not seed it twice.
func checkClippingPreviewed(w core.Widget, name string) []conformance.Finding {
	var out []conformance.Finding
	for _, r := range clipRects {
		r = raisedToMin(w, r)
		var escaped string
		if _, panicked := safeRun(func() {
			w.Layout(r)
			escaped = firstEscape(w)
		}); panicked {
			continue // layout panics are field-fuzz/purity territory
		}
		if escaped != "" {
			out = append(out, conformance.Finding{
				Rule: conformance.RuleClipping, Severity: conformance.Advisory,
				Message: fmt.Sprintf("clipping: %s after Layout(%dx%d) in widget %s — children must stay inside their parent on axes the parent does not scroll",
					escaped, r.W, r.H, name),
			})
			break // one finding per widget; more sizes add noise, not signal
		}
	}
	return out
}

// CheckClippingAll runs the containment walk over every registered widget.
// Overlay widgets (menus, dialogs, tooltips) are skipped — they paint through
// the overlay pass outside their own bounds by design.
func CheckClippingAll(cfg conformance.Config) []conformance.Finding {
	loc := conformance.ConstructorLocations(cfg)
	var out []conformance.Finding
	for _, e := range glimcat.All() {
		if e.New == nil || e.Overlay || cfg.Exempt(conformance.RuleClipping, e.Name) {
			continue
		}
		w, ok, starterErr := constructSafe(e, "clipping-"+e.Name)
		if starterErr != nil {
			out = append(out, starterFinding(conformance.RuleClipping, conformance.Advisory, e, starterErr, loc)...)
			continue
		}
		if !ok {
			continue
		}
		out = append(out, stampLoc(checkClippingPreviewed(w, e.Name), e, loc)...)
	}
	return out
}

// scroller is any widget whose overflow is interactively scrollable per
// axis. *inputs.Container and *inputs.Tree implement it directly, and
// garnish widgets that embed a Container promote the methods, so one
// assertion covers all three. *editors.Editor does not implement the
// interface — it always scrolls vertically, with no overflow mode — so
// scrollsY special-cases it below.
type scroller interface {
	ScrollsX() bool
	ScrollsY() bool
}

// scrollsX reports whether horizontal overflow past parent is reachable by
// scrolling rather than clipped away.
func scrollsX(parent core.Widget) bool {
	if s, ok := parent.(scroller); ok {
		return s.ScrollsX()
	}
	return false
}

// scrollsY reports whether vertical overflow past parent is reachable by
// scrolling rather than clipped away. An Editor always scrolls vertically
// (scrollbar + wheel + drag over offsetY); it has no horizontal scroll, so
// scrollsX has no such carve-out.
func scrollsY(parent core.Widget) bool {
	if s, ok := parent.(scroller); ok {
		return s.ScrollsY()
	}
	if _, ok := parent.(*editors.Editor); ok {
		return true
	}
	return false
}

// firstEscape walks the tree and describes the first child whose bounds
// escape its parent on an axis the parent does not scroll, or "" when every
// visible child is contained or reachable by scrolling.
func firstEscape(parent core.Widget) string {
	pb := parent.Bounds()
	for _, child := range parent.Children() {
		cb := child.Bounds()
		if cb.W <= 0 || cb.H <= 0 {
			continue // hidden/collapsed
		}
		if pb.W > 0 && pb.H > 0 {
			escLeft := cb.X < pb.X
			escTop := cb.Y < pb.Y
			escRight := cb.X+cb.W > pb.X+pb.W
			escBottom := cb.Y+cb.H > pb.Y+pb.H
			// Content past a scrollable axis is reachable by scrolling, not
			// clipped away — a scroll viewport holding larger content is the
			// design, not a defect. Only an escape on a non-scrollable axis
			// is a violation.
			if (escLeft || escRight) && scrollsX(parent) {
				escLeft, escRight = false, false
			}
			if (escTop || escBottom) && scrollsY(parent) {
				escTop, escBottom = false, false
			}
			if escLeft || escTop || escRight || escBottom {
				return fmt.Sprintf("child %s (%d,%d %dx%d) escapes parent %s (%d,%d %dx%d)",
					child.ID(), cb.X, cb.Y, cb.W, cb.H, parent.ID(), pb.X, pb.Y, pb.W, pb.H)
			}
		}
		if msg := firstEscape(child); msg != "" {
			return msg
		}
	}
	return ""
}
