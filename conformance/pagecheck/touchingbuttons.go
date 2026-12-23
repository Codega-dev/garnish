package pagecheck

import (
	"fmt"
	"strings"

	"example.com/garnish/conformance"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// touchTolerancePx is the largest gap that still reads as "touching": edge-
// adjacent bounds (gap 0) plus 1px of rounding slop. Larger gaps are spacing
// decisions for a person or the refine loop, not this autofix.
const touchTolerancePx = 1

// CheckTouchingButtons flags runs of two or more sibling buttons in a linear
// layout whose laid-out bounds abut (gap <= 1px). Standalone buttons that
// touch paint a double border and mismatched corners; the fix is a Gap-0
// connected ButtonGroup, which shares the border pixel and rounds only the
// outer corners. Buttons already inside a ButtonGroup are left alone, as are
// buttons separated by any other widget (a spacer-separated row is a spacing
// judgment, not this bug).
func CheckTouchingButtons(root core.Widget, name string) []conformance.Finding {
	var out []conformance.Finding
	walk(root, func(w core.Widget) {
		if _, isGroup := w.(*inputs.ButtonGroup); isGroup {
			return
		}
		vert, horiz := isVertical(w), isHorizontal(w)
		if !vert && !horiz {
			return
		}
		kids := core.VisibleChildren(w.Children())
		for _, run := range touchingRuns(kids, vert) {
			ids := make([]string, len(run))
			for i, b := range run {
				ids[i] = b.ID()
			}
			out = append(out, conformance.Finding{
				File: name, Rule: conformance.RuleTouchingButtons, Severity: conformance.Advisory,
				Message: fmt.Sprintf("buttons %s touch inside a linear layout — abutting standalone buttons paint a double border with mismatched corners; move them into a ButtonGroup (Gap 0, connected) so adjacent borders share a pixel and only outer corners round", strings.Join(ids, ", ")),
			})
		}
	})
	return out
}

// touchingRuns returns the maximal runs of >=2 consecutive *inputs.Button
// children whose adjacent bounds touch. A pair whose bounds are empty (never
// laid out) breaks the run: gap 0 on zero rects is absence of layout, not
// evidence of touching.
func touchingRuns(kids []core.Widget, vert bool) [][]core.Widget {
	var runs [][]core.Widget
	var cur []core.Widget
	flush := func() {
		if len(cur) >= 2 {
			runs = append(runs, cur)
		}
		cur = nil
	}
	for _, k := range kids {
		b, ok := k.(*inputs.Button)
		if !ok {
			flush()
			continue
		}
		if len(cur) > 0 {
			prev := cur[len(cur)-1]
			gap, ok := siblingGap(prev, b, vert)
			if !ok || gap > touchTolerancePx {
				flush()
			}
		}
		cur = append(cur, b)
	}
	flush()
	return runs
}

// siblingGap is the laid-out gap between adjacent siblings a (before) and b
// (after) along the layout axis. It reports false when either bound is empty.
func siblingGap(a, b core.Widget, vert bool) (int, bool) {
	ra, rb := a.Bounds(), b.Bounds()
	if ra.IsEmpty() || rb.IsEmpty() {
		return 0, false
	}
	if vert {
		return rb.Y - ra.Bottom(), true
	}
	return rb.X - ra.Right(), true
}

// childInserter is the mutation seam GroupTouchingButtons needs: InsertChild
// at an index. *core.BaseWidget provides it and *inputs.Container promotes
// it; asserting the narrow interface keeps this working for any host.
type childInserter interface {
	InsertChild(core.Widget, int)
}

// GroupTouchingButtons autofixes every touching-buttons run found by
// CheckTouchingButtons: it inserts a Gap-0 ButtonGroup at the run's position
// and reparents the run's buttons into it, preserving order. Per-button
// Variant/Size/Enabled are snapshotted and restored because the group's
// inherit-on-insert would otherwise stamp the group's props (and an enabled
// state) over the moved buttons. Callers must re-run Measure+Layout after;
// the return value is the number of groups created.
func GroupTouchingButtons(root core.Widget) int {
	var parents []core.Widget
	walk(root, func(w core.Widget) {
		if _, isGroup := w.(*inputs.ButtonGroup); isGroup {
			return
		}
		if isVertical(w) || isHorizontal(w) {
			parents = append(parents, w)
		}
	})
	fixed := 0
	for _, p := range parents {
		vert := isVertical(p)
		kids := core.VisibleChildren(p.Children())
		runs := touchingRuns(kids, vert)
		if len(runs) == 0 {
			continue
		}
		host, ok := p.(childInserter)
		if !ok {
			continue
		}
		indexOf := func(target core.Widget) int {
			for i, c := range p.Children() {
				if c == target {
					return i
				}
			}
			return -1
		}
		for ri, run := range runs {
			at := indexOf(run[0])
			if at < 0 {
				continue
			}
			variants := make([]theme.ButtonVariant, len(run))
			sizes := make([]theme.ButtonSize, len(run))
			enabled := make([]bool, len(run))
			for i, b := range run {
				btn := b.(*inputs.Button)
				variants[i] = btn.Variant
				sizes[i] = btn.Size
				enabled[i] = btn.Enabled
			}
			gid := fmt.Sprintf("%s-touchgroup", p.ID())
			if len(runs) > 1 {
				gid = fmt.Sprintf("%s-touchgroup-%d", p.ID(), ri)
			}
			group := inputs.NewButtonGroup(gid, variants[0])
			group.Gap = 0
			host.InsertChild(group, at)
			for _, b := range run {
				btn := b.(*inputs.Button)
				p.Base().DetachChild(btn)
				group.AddChild(btn)
			}
			for i, b := range run {
				btn := b.(*inputs.Button)
				btn.SetVariant(variants[i])
				btn.SetSize(sizes[i])
				btn.SetEnabled(enabled[i])
			}
			fixed++
		}
	}
	return fixed
}
