package pagecheck

import (
	"fmt"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// This file walks a laid-out page through its hidden UI states so the page
// rules judge every tab and section, not just the one showing on load.
// CheckDocument's TabView.Children() exposes the tab rail and the stack,
// whose visible child is the active tab only — a page with seven tabs
// passed with six of them never judged. eachState selects every hidden
// destination in turn (and expands every collapsed section), relaid out,
// so checkTree sees each state at real bounds.

// eachState runs fn once for the tree's current state (label "") and then
// once per hidden UI state: every non-active TabView tab that is neither a
// spacer nor an action pseudo-tab (tv.Select(i), relayout, fn(tab label)),
// then every collapsed *inputs.Accordion section (SetExpanded(true),
// relayout, fn(section title)). One TabView varies at a time — the walk
// never builds a cartesian product — and each TabView's original selection
// (and each section's collapsed state) is restored with a relayout before
// moving on, so the tree ends exactly where it started.
func eachState(root core.Widget, relayout func(), fn func(label string)) {
	fn("")
	for _, tv := range collectTabViews(root) {
		orig := tv.Active()
		for i := 0; i < tv.RailLen(); i++ {
			if i == orig || tv.IsSpacer(i) || tv.IsAction(i) {
				continue
			}
			label := tabLabel(tv, i)
			if !guard(func() { tv.Select(i) }) {
				continue
			}
			relayout()
			fn(label)
		}
		if tv.Active() != orig {
			guard(func() { tv.Select(orig) })
		}
		relayout()
	}
	// Accordion exposes expand/collapse (SetExpanded over the Expanded
	// flag), so collapsed sections are visited the same way tabs are. The
	// upfront snapshot covers exclusive groups: expanding one section may
	// collapse another, and the final sweep puts every section back.
	expandedAtEntry := map[*inputs.Accordion]bool{}
	var collapsed []*inputs.Accordion
	walkAll(root, func(w core.Widget) {
		a, ok := w.(*inputs.Accordion)
		if !ok {
			return
		}
		expandedAtEntry[a] = a.Expanded
		if !a.Expanded {
			collapsed = append(collapsed, a)
		}
	})
	for _, a := range collapsed {
		title := a.Title
		if title == "" {
			title = a.ID()
		}
		if !guard(func() { a.SetExpanded(true) }) {
			continue
		}
		relayout()
		fn(title)
		guard(func() { a.SetExpanded(false) })
		relayout()
	}
	for a, was := range expandedAtEntry {
		if a.Expanded != was {
			guard(func() { a.SetExpanded(was) })
		}
	}
	relayout()
}

// collectTabViews returns every TabView in the tree in walk order, reaching
// hidden pages through AllChildren where the widget provides it (a TabView
// hides inactive stack pages from Children; an Accordion hides a collapsed
// body the same way) and falling back to Children otherwise.
func collectTabViews(root core.Widget) []*inputs.TabView {
	var out []*inputs.TabView
	walkAll(root, func(w core.Widget) {
		if tv, ok := w.(*inputs.TabView); ok {
			out = append(out, tv)
		}
	})
	return out
}

// walkAll visits w and every descendant depth-first, following AllChildren
// where the widget provides it so hidden subtrees (inactive tab pages,
// collapsed accordion bodies) are reached, and Children otherwise.
func walkAll(w core.Widget, visit func(core.Widget)) {
	if w == nil {
		return
	}
	visit(w)
	for _, c := range fullChildren(w) {
		walkAll(c, visit)
	}
}

// fullChildren returns every child a widget owns across all of its child
// sets, including the ones Children hides (inactive pages). Widgets that
// hold children outside AddChild implement core.AllChildrenOwner for
// exactly this; the rest expose their children through Children.
func fullChildren(w core.Widget) []core.Widget {
	if owner, ok := w.(core.AllChildrenOwner); ok {
		return owner.AllChildren()
	}
	return w.Children()
}

// tabLabel names rail entry idx for a state tag: the header button's text,
// falling back to the rail index when the button hides its label (vertical
// IconOnly) or is missing.
func tabLabel(tv *inputs.TabView, idx int) string {
	if btn := tv.HeaderButton(idx); btn != nil && btn.Text != "" {
		return btn.Text
	}
	return fmt.Sprintf("tab %d", idx)
}
