package pages

import (
	"fmt"
	"sort"

	"github.com/ricochet2200/glimmer/graphs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
)

// Manual node placement on the UML diagram is two halves: dragging a card
// moves it (the binder's SubscribeNodeMoved handler persists the position
// into the document), and pinning it keeps the next auto-arrange from moving
// it back. Pins live on the document (models.Document.Pinned) so they ride
// the project file; positions stay where they already were (Table/Blob/
// File/Series/Tenant X/Y). Unpinning never moves the card — it just rejoins
// the next arrange.

// pinnedSet builds the layered Pinned set from the document, intersected
// with the live graph nodes. Persisted IDs whose node is gone (a renamed
// or removed table) are ignored, never an error.
func (u *Uml) pinnedSet() map[string]bool {
	if u.doc == nil || u.binder == nil || len(u.doc.Pinned) == 0 {
		return nil
	}
	live := make(map[string]bool, len(u.doc.Pinned))
	for _, n := range u.binder.diagram.Graph().Nodes() {
		live[n.NodeID] = true
	}
	var out map[string]bool
	for _, id := range u.doc.Pinned {
		if live[id] {
			if out == nil {
				out = map[string]bool{}
			}
			out[id] = true
		}
	}
	return out
}

// isPinned reports whether nodeID sits out the next auto-arrange.
func (u *Uml) isPinned(nodeID string) bool {
	if u.doc == nil {
		return false
	}
	for _, id := range u.doc.Pinned {
		if id == nodeID {
			return true
		}
	}
	return false
}

// togglePin pins (or unpins) a card in place and persists the choice through
// the debounced filter save — pins are view state, same as the group filter.
// Toggling never moves the card itself; a new pin takes effect on the next
// Auto arrange, and unpinning just rejoins the card to it.
func (u *Uml) togglePin(nodeID string) {
	if u.doc == nil {
		return
	}
	name := u.nodeDisplayName(nodeID)
	if u.isPinned(nodeID) {
		kept := make([]string, 0, len(u.doc.Pinned))
		for _, id := range u.doc.Pinned {
			if id != nodeID {
				kept = append(kept, id)
			}
		}
		u.doc.Pinned = kept
		u.setDSLStatus("Unpinned " + name + ".")
	} else {
		u.doc.Pinned = append(append([]string(nil), u.doc.Pinned...), nodeID)
		sort.Strings(u.doc.Pinned)
		u.setDSLStatus("Pinned " + name + " — it keeps its position on the next Auto arrange.")
	}
	u.requestFilterSave()
}

// nodeDisplayName resolves a graph node ID to its card title for status
// lines, falling back to the raw ID when the node left no named model
// behind (a stale pin, or a kind without a name).
func (u *Uml) nodeDisplayName(nodeID string) string {
	if u.doc != nil {
		for i := range u.doc.Tables {
			if u.doc.Tables[i].NodeID == nodeID && u.doc.Tables[i].Name != "" {
				return u.doc.Tables[i].Name
			}
		}
		for i := range u.doc.Blobs {
			if u.doc.Blobs[i].NodeID == nodeID && u.doc.Blobs[i].Name != "" {
				return u.doc.Blobs[i].Name
			}
		}
		for i := range u.doc.Files {
			if u.doc.Files[i].NodeID == nodeID && u.doc.Files[i].Name != "" {
				return u.doc.Files[i].Name
			}
		}
		for i := range u.doc.Series {
			if u.doc.Series[i].NodeID == nodeID && u.doc.Series[i].Name != "" {
				return u.doc.Series[i].Name
			}
		}
		for i := range u.doc.Tenants {
			if u.doc.Tenants[i].NodeID == nodeID && u.doc.Tenants[i].Name != "" {
				return u.doc.Tenants[i].Name
			}
		}
	}
	return nodeID
}

// isTableNode reports whether nodeID names a document table (the only
// cards the view actions below operate on — blobs/files/series/tenants
// are always visible and have no group membership).
func (u *Uml) isTableNode(nodeID string) bool {
	if u.doc == nil {
		return false
	}
	for i := range u.doc.Tables {
		if u.doc.Tables[i].NodeID == nodeID {
			return true
		}
	}
	return false
}

// claimedByShownGroup reports whether a shown group claims nodeID.
func (u *Uml) claimedByShownGroup(nodeID string) bool {
	for _, g := range u.groups {
		if u.shownGroups[g.id] && g.members[nodeID] {
			return true
		}
	}
	return false
}

// tableIsVisible reports whether a table card is in the view: claimed by
// a shown group or individually shown.
func (u *Uml) tableIsVisible(nodeID string) bool {
	return u.shownTables[nodeID] || u.claimedByShownGroup(nodeID)
}

// neighbourTables returns the sorted NodeIDs of the tables one reference
// away from nodeID, in either direction. Sources are unioned — the live
// graph edges (seeded from table fields and persisted references), the
// document's References, and table-field references — so a neighbour
// counts however it was recorded.
func (u *Uml) neighbourTables(nodeID string) []string {
	set := map[string]bool{}
	add := func(other string) {
		if other != "" && other != nodeID && u.isTableNode(other) {
			set[other] = true
		}
	}
	if u.binder != nil {
		for _, e := range u.binder.diagram.Graph().Edges() {
			if e.FromID == nodeID {
				add(e.ToID)
			}
			if e.ToID == nodeID {
				add(e.FromID)
			}
		}
	}
	if u.doc != nil {
		for _, r := range u.doc.References {
			if r.FromNodeID == nodeID {
				add(r.ToNodeID)
			}
			if r.ToNodeID == nodeID {
				add(r.FromNodeID)
			}
		}
		byName := make(map[string]string, len(u.doc.Tables))
		for i := range u.doc.Tables {
			byName[u.doc.Tables[i].Name] = u.doc.Tables[i].NodeID
		}
		for i := range u.doc.Tables {
			for _, f := range u.doc.Tables[i].Fields {
				if f.Reference == "" {
					continue
				}
				target := byName[f.Reference]
				if u.doc.Tables[i].NodeID == nodeID {
					add(target)
				}
				if target == nodeID {
					add(u.doc.Tables[i].NodeID)
				}
			}
		}
	}
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// showLinkedTables adds every table one reference away from nodeID to
// the individually shown set. Shown groups are untouched.
func (u *Uml) showLinkedTables(nodeID string) {
	if u.shownTables == nil {
		u.shownTables = map[string]bool{}
	}
	linked := u.neighbourTables(nodeID)
	for _, id := range linked {
		u.shownTables[id] = true
	}
	u.applyShownSets(true)
	u.setDSLStatus(fmt.Sprintf("Showed %d linked table(s) for %s.", len(linked), u.nodeDisplayName(nodeID)))
}

// focusTable replaces the view with nodeID and the tables one reference
// away: shown groups become empty (non-nil) and the shown tables are
// exactly that neighbourhood.
func (u *Uml) focusTable(nodeID string) {
	next := map[string]bool{nodeID: true}
	for _, id := range u.neighbourTables(nodeID) {
		next[id] = true
	}
	u.shownGroups = map[string]bool{}
	u.shownTables = next
	u.applyShownSets(true)
	u.setDSLStatus("Focused on " + u.nodeDisplayName(nodeID) + ".")
}

// removeFromView drops nodeID from the individually shown set. Only
// offered when no shown group claims the table — otherwise removing it
// would change nothing.
func (u *Uml) removeFromView(nodeID string) {
	delete(u.shownTables, nodeID)
	u.applyShownSets(true)
	u.setDSLStatus("Removed " + u.nodeDisplayName(nodeID) + " from view.")
}

// nodeMenuItems builds the card right-click menu: Pin/Unpin always, and
// for table cards the view actions that would do something. Items that
// would do nothing are omitted, not disabled: "Show linked tables" only
// when a neighbour is out of view, "Remove from view" only when this
// table is individually shown and no shown group claims it.
func (u *Uml) nodeMenuItems(nodeID string) []menus.MenuItem {
	label := "Pin position"
	if u.isPinned(nodeID) {
		label = "Unpin position"
	}
	items := []menus.MenuItem{
		{Label: label, OnClick: func() { u.togglePin(nodeID) }},
	}
	if !u.isTableNode(nodeID) {
		return items
	}
	hadHiddenNeighbour := false
	for _, id := range u.neighbourTables(nodeID) {
		if !u.tableIsVisible(id) {
			hadHiddenNeighbour = true
			break
		}
	}
	if hadHiddenNeighbour {
		items = append(items, menus.MenuItem{Label: "Show linked tables", OnClick: func() { u.showLinkedTables(nodeID) }})
	}
	items = append(items, menus.MenuItem{Label: "Focus on this table", OnClick: func() { u.focusTable(nodeID) }})
	if u.shownTables[nodeID] && !u.claimedByShownGroup(nodeID) {
		items = append(items, menus.MenuItem{Label: "Remove from view", OnClick: func() { u.removeFromView(nodeID) }})
	}
	return items
}

// wireNodePins attaches the right-click card menu to diagram cards.
// Set once in Wire beside the SubscribeNodeActivated handler — the diagram
// (and so its graph) survives SetDocument, which only re-seeds it.
func (u *Uml) wireNodePins() {
	if u.binder == nil {
		return
	}
	u.binder.diagram.Graph().SubscribeNodeContextMenu(func(e graphs.NodeContextMenuEvent) {
		nodeID, ev := e.NodeID, e.Event
		if u.doc == nil {
			return
		}
		m := inputs.NewMenu("uml-node-menu", u.nodeMenuItems(nodeID))
		if ev != nil {
			m.Show(ev.Pos)
			return
		}
		m.ShowAnchored(u.binder.diagram.Graph())
	})
}
