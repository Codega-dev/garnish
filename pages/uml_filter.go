package pages

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ricochet2200/ariadne/layered"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Group filter for the UML page: a chip row toggles table groups derived per
// import (fragments + FK anchors, see uml_groups.go). Filtering hides cards
// through the graph's Hidden flag — positions, widget state, and edge routes
// are preserved, so toggling is O(1) plus a repaint and edges into hidden
// tables render as ghost stubs (see glimmer/graphs/ghost.go).

// buildGroupRow caches the chip row Build declares beneath the toolbar. The
// row itself is designer-owned — uml.glimmer.go declares it hidden until the
// first import derives groups — so there is nothing to create here; the
// method only remembers the lookup for rebuildGroupChips.
func (u *Uml) buildGroupRow() {
	u.groupRow, _ = core.FindByID(u, "uml-groups").(*inputs.Container)
}

// rebuildGroupChips stamps one chip per group through the declared row's
// SetSource: one row per group in u.groups order, the item template handing
// out the next group's chip. Filled reads as visible, outlined as filtered
// out (MUI filter-chip selected idiom). Called after every successful
// import, when group membership is recomputed.
func (u *Uml) rebuildGroupChips() {
	row := u.groupRow
	if row == nil {
		row, _ = core.FindByID(u, "uml-groups").(*inputs.Container)
		u.groupRow = row
	}
	if row == nil {
		return
	}
	if len(u.groups) == 0 {
		row.SetSource(nil, nil)
		row.SetVisible(false)
		return
	}
	ids := make([]string, 0, len(u.groups))
	for _, g := range u.groups {
		ids = append(ids, g.id)
	}
	next := 0
	row.SetSource(data.NewStringsRows(data.NewStrings(ids...)), func() (core.Widget, func(data.Row)) {
		if next >= len(u.groups) {
			return nil, nil
		}
		g := u.groups[next]
		next++
		chip := inputs.NewChip("uml-group-"+g.id, chipLabel(g))
		chip.Clickable = true
		if u.hiddenGroups[g.id] {
			chip.ChipVariant = inputs.ChipOutlined
		} else {
			chip.ChipVariant = inputs.ChipFilled
		}
		chip.SubscribeClicked(func() { u.setGroupHidden(g.id, !u.hiddenGroups[g.id]) })
		return chip, nil
	})
	row.SetVisible(true)
}

// rebuildGroupPanel rebuilds the floating filter panel: a header plus one
// checkbox per group, checked exactly for the visible ones. The panel lives
// in the diagram's top-left corner slot (see uml.Diagram.SetPanel), above
// the canvas, so the filter stays reachable while panning. Empty groups
// clear the panel.
func (u *Uml) rebuildGroupPanel() {
	if u.binder == nil {
		return
	}
	d := u.binder.diagram
	if len(u.groups) == 0 {
		d.SetPanel(nil)
		return
	}
	box := inputs.NewContainer("uml-filter-panel")
	box.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	box.AddChild(inputs.NewLabel("uml-filter-title", "Groups"))
	opts := make([]string, 0, len(u.groups))
	sel := map[int]bool{}
	for i, g := range u.groups {
		opts = append(opts, chipLabel(g))
		if !u.hiddenGroups[g.id] {
			sel[i] = true
		}
	}
	checks := inputs.NewCheckbox("uml-filter-checks", opts)
	checks.Selected = sel
	checks.SubscribeChanged(func(s []int) { u.setGroupsHiddenFromPanel(s) })
	box.AddChild(checks)
	d.SetPanel(box)
}

// chipLabel renders "name (n)" so a chip advertises how many tables it
// toggles. Member counts are static per import.
func chipLabel(g tableGroup) string {
	return g.label + " (" + strconv.Itoa(len(g.members)) + ")"
}

// setGroupHidden flips one group's filter, persists it to the document,
// and applies it. Invoked from chip clicks and ghost-pill reveals.
func (u *Uml) setGroupHidden(id string, hidden bool) {
	next := make(map[string]bool, len(u.hiddenGroups)+1)
	for k, v := range u.hiddenGroups {
		next[k] = v
	}
	if hidden {
		next[id] = true
	} else {
		delete(next, id)
	}
	if next[id] == u.hiddenGroups[id] && len(next) == len(u.hiddenGroups) {
		return
	}
	u.applyHiddenMap(next, true)
}

// setGroupsHiddenFromPanel applies the checkbox panel's selection: selected
// indices stay visible, everything else hides. One apply + one save for the
// whole gesture. The panel itself is not rebuilt — it already reflects the
// click that got us here.
func (u *Uml) setGroupsHiddenFromPanel(selected []int) {
	sel := make(map[int]bool, len(selected))
	for _, i := range selected {
		sel[i] = true
	}
	next := map[string]bool{}
	for i, g := range u.groups {
		if !sel[i] {
			next[g.id] = true
		}
	}
	u.applyHiddenMap(next, false)
}

// filterArrangeDebounce is how long the page waits after the last filter
// toggle before reflowing the visible diagram. Rapid (un)checks coalesce
// into one arrange; the arrange reads live state when it fires, so it can
// never lay out a stale filter. A package var (not const) so tests can
// shorten the wait.
var filterArrangeDebounce = 500 * time.Millisecond

// filterSaveDebounce is how long the page waits after the last filter toggle
// before persisting the project file. A save regenerates sources for the
// whole canvas (codegen + import cleanup, ~100ms and up), which blocks the
// UI thread — saving synchronously per toggle froze rapid clicks out of
// existence (presses landing inside the freeze never register). The document
// itself updates synchronously, so only the disk write waits; a crash in the
// window loses view state, never schema. Same test-shortening var pattern.
var filterSaveDebounce = time.Second

// applyHiddenMap is the one funnel for every filter change: persist to the
// document, refresh the chip row (and the panel unless it drove the change),
// apply, and re-arm the debounced reflow and save.
func (u *Uml) applyHiddenMap(hidden map[string]bool, rebuildPanel bool) {
	u.hiddenGroups = hidden
	u.syncDocHiddenGroups()
	u.rebuildGroupChips()
	if rebuildPanel {
		u.rebuildGroupPanel()
	}
	u.applyGroupFilter()
	u.requestFilteredArrange()
	u.requestFilterSave()
}

// requestFilterSave (re)arms the debounced project save for filter toggles.
// Each call pushes the save out by the full debounce, so a burst of toggles
// writes the file once.
func (u *Uml) requestFilterSave() {
	if u.saveTimer != nil {
		u.saveTimer.Stop()
	}
	save := u.onSave
	u.saveTimer = time.AfterFunc(filterSaveDebounce, func() {
		u.post(func() {
			if save != nil {
				save()
			}
		})
	})
}

// requestFilteredArrange (re)arms the debounced reflow of the visible
// diagram after a filter change. Each call pushes the arrange out by the
// full debounce, so checking several groups in quick succession lays out
// once. The timer marshals back through post so the arrange itself always
// runs on the UI thread.
func (u *Uml) requestFilteredArrange() {
	u.stopFilteredArrange()
	u.arrangeTimer = time.AfterFunc(filterArrangeDebounce, func() {
		u.post(func() { u.arrangeVisible() })
	})
}

// stopFilteredArrange disarms a pending reflow. Only re-arming uses it —
// fired arranges are idempotent and read live state, so a timer that
// outlives its toggle burst still lays out the right diagram.
func (u *Uml) stopFilteredArrange() {
	if u.arrangeTimer != nil {
		u.arrangeTimer.Stop()
		u.arrangeTimer = nil
	}
}

// arrangeVisible reflows the visible subgraph after filtering, so the
// remaining cards read as a diagram instead of holding the unfiltered
// layout with holes. Mirrors autoArrange (quiet save suppression, drift
// precedence) but only moves visible nodes — hidden cards keep their
// positions for when they are revealed.
//
// The reflow centres on the current viewport at the current zoom instead
// of fitting: a dozen wide cards need a world far larger than the screen,
// and fitting that would shrink everything past legibility. The user keeps
// their zoom and pans to explore.
func (u *Uml) arrangeVisible() {
	if u.doc == nil || u.binder == nil {
		return
	}
	g := u.binder.diagram.Graph()
	visible := 0
	for _, n := range g.Nodes() {
		if !n.Hidden {
			visible++
		}
	}
	if visible == 0 {
		u.setDSLStatus("All groups filtered out — nothing to arrange.")
		return
	}
	// Quiet: arranging moves every visible node, and each move would
	// otherwise be reported as a user edit and run a full project save.
	// Positions still reach u.doc — only the save is withheld.
	u.binder.Quiet(func() {
		g.AutoArrangeVisible(layered.Options{
			Direction:    layered.TopDown,
			ReverseEdges: true, // same orientation as the full auto-arrange
			Clusters:     u.visibleClusters(),
			Pinned:       u.pinnedSet(),
		})
		if u.graphMeasured() {
			vp := g.Bounds()
			g.CenterVisibleOn(g.ScreenToWorld(render.Point{X: vp.X + vp.W/2, Y: vp.Y + vp.H/2}))
		}
	})
	if !u.graphMeasured() {
		u.frameDiagram() // canvas not laid out yet; fit once it is
	}
	if u.driftReason != "" {
		u.setDSLStatus(u.driftReason) // a push-unsafe schema outranks a layout notice
		return
	}
	u.setDSLStatus(fmt.Sprintf("Auto-arranged %d visible table(s).", visible))
}

// visibleClusters returns the non-hidden filter groups' member NodeIDs
// for the layout: each group packs tightly even when the edges between
// groups run long. Hardcoded per the page's schema profile — the groups
// are already the user's own organization of the schema, so there is no
// UI and no auto-detection. Members sorted for a deterministic layout.
func (u *Uml) visibleClusters() [][]string {
	var out [][]string
	for _, grp := range u.groups {
		if u.hiddenGroups[grp.id] {
			continue
		}
		var members []string
		for id := range grp.members {
			members = append(members, id)
		}
		if len(members) > 0 {
			sort.Strings(members)
			out = append(out, members)
		}
	}
	return out
}

// revealGroups unhides every hidden group containing nodeID — the ghost
// pill's promise that the filtered-out table is one click away. Reports
// through the status line so a reveal with no visible change (all groups
// already shown) still answers the click.
func (u *Uml) revealGroups(nodeID string) {
	var shown []string
	for _, g := range u.groups {
		if g.members[nodeID] && u.hiddenGroups[g.id] {
			delete(u.hiddenGroups, g.id)
			shown = append(shown, g.label)
		}
	}
	if len(shown) == 0 {
		return
	}
	u.applyHiddenMap(u.hiddenGroups, true)
	u.setDSLStatus("Revealed " + strings.Join(shown, ", ") + ".")
}

// syncDocHiddenGroups writes the hidden set back to the document as a sorted
// slice, so the project file stays deterministic across saves.
func (u *Uml) syncDocHiddenGroups() {
	if u.doc == nil {
		return
	}
	var out []string
	for id := range u.hiddenGroups {
		out = append(out, id)
	}
	sort.Strings(out)
	u.doc.HiddenGroups = out
}

// applyGroupFilter hides every node no visible group claims. Tables the
// groups don't model (palette blobs/files/series/tenants, which never cross
// the schema import) always stay visible.
func (u *Uml) applyGroupFilter() {
	if u.binder == nil {
		return
	}
	g := u.binder.diagram.Graph()
	tableIDs := make(map[string]bool, len(u.doc.Tables))
	for i := range u.doc.Tables {
		tableIDs[u.doc.Tables[i].NodeID] = true
	}
	vis := visibleNodes(u.groups, u.hiddenGroups)
	for _, n := range g.Nodes() {
		if !tableIDs[n.NodeID] {
			g.SetNodeHidden(n.NodeID, false)
			continue
		}
		g.SetNodeHidden(n.NodeID, !vis[n.NodeID])
	}
}

// pruneHiddenGroups drops persisted hidden IDs no current group owns (a
// schema change retired the group). Without this a renamed fragment would
// hide nothing yet linger in the project file forever.
func (u *Uml) pruneHiddenGroups() {
	known := make(map[string]bool, len(u.groups))
	for _, g := range u.groups {
		known[g.id] = true
	}
	for id := range u.hiddenGroups {
		if !known[id] {
			delete(u.hiddenGroups, id)
		}
	}
}

// hiddenSet builds the hidden map from a persisted slice.
func hiddenSet(ids []string) map[string]bool {
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}
