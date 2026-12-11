package widgets

import (
	"strings"

	"github.com/ricochet2200/glimmer/core"
)

// Non-sweep helpers kept from the retired per-type sweeps (the scene matrix
// in canvas_dnd_matrix_test.go now drives every promise per type × state).
// forEachDropTarget, sweepPayloads and the three sweep tests were replaced:
// they staged one shape (a host alone in a Vertical root) and Skipf'd
// anything else, which let scrolled, collapsed, inactive and nested hosts
// — and the canvas move through the real dispatcher — leave coverage.

// renderedChildIDs returns the ids in want in the order the host actually
// holds them. An id the host does not hold at all is left out, so the caller
// sees a length mismatch rather than a misleading ordering.
//
// Unlike liveChildIDs it descends: a container can keep the children it was
// handed one level down inside chrome of its own (a Dialog's body host, a
// Stepper's page stack), where a direct-child scan finds nothing.
func renderedChildIDs(c *Canvas, host core.Widget, want []string) []string {
	byWidget := map[core.Widget]string{}
	for _, id := range want {
		if cn := c.FindCanvasNode(id); cn != nil {
			byWidget[core.Widget(cn)] = id
		}
	}
	var out []string
	var walk func(core.Widget, int)
	walk = func(w core.Widget, depth int) {
		if depth > 8 {
			return
		}
		for _, k := range allChildrenOf(w) {
			if id, ok := byWidget[k]; ok {
				out = append(out, id)
				continue
			}
			walk(k, depth+1)
		}
	}
	walk(host, 0)
	return out
}

// allChildrenOf prefers AllChildren so a one-page-at-a-time host reports the
// pages it is hiding alongside the one it shows. Child *order* is the question
// here, and a hidden page still occupies a slot.
func allChildrenOf(w core.Widget) []core.Widget {
	if all, ok := w.(interface{ AllChildren() []core.Widget }); ok {
		return all.AllChildren()
	}
	return w.Children()
}

// describeTree renders a widget subtree as a stable string of ids and nesting,
// so "did this drag change the tree?" collapses to one comparison.
func describeTree(w core.Widget, depth int) string {
	if w == nil || depth > 8 {
		return ""
	}
	var b strings.Builder
	b.WriteString(w.ID())
	b.WriteByte('(')
	for i, k := range allChildrenOf(w) {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(describeTree(k, depth+1))
	}
	b.WriteByte(')')
	return b.String()
}
