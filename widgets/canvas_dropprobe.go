package widgets

import "github.com/ricochet2200/glimmer/render"

// ProbeDrop reports where a palette drag carrying widgetType, released at pos
// (canvas-local), would land: the parent container's node ID and the sibling
// index within that parent. The third return is retained for the heatmap
// tool's signature but is always false — the drop model no longer escapes one
// level out of the innermost container (see resolveDrop / drop-region doc §4.4).
//
// It is the read-only twin of the live drop path: it shares resolveDrop with
// OnDragOver / moveDragOver / OnDrop, so it mutates no drag, ghost, or layout
// state and can be sampled many times against a single laid-out canvas — which
// is what the drop-region heatmap tool (cmd/dnd-region-shots) does.
//
// **invariant:** for any pos, ProbeDrop returns the same (parentID, index) that
// the live drop path resolves for a drag at pos — guaranteed by sharing
// resolveDrop rather than duplicating the hit-test.
func (c *Canvas) ProbeDrop(pos render.Point, widgetType string) (parentID string, index int, escalated bool) {
	parentID, index = c.resolveDrop(pos, "")
	return parentID, index, false
}

// ProbeMoveDrop is the canvas-move twin of ProbeDrop: where a drag of the
// existing node excludeID, released at pos, would land. The moved node is
// excluded from the hit-test and the slot scan, so the result is in
// post-removal (destination) space — the same space commitMoveDrag acts in.
//
// It shares resolveDrop with the live move path, so the canvas-move column
// of the drop-region heatmaps shows what moveDragOver resolves, not a
// re-description of it.
func (c *Canvas) ProbeMoveDrop(pos render.Point, widgetType, excludeID string) (parentID string, index int, escalated bool) {
	parentID, index = c.resolveDrop(pos, excludeID)
	return parentID, index, false
}
