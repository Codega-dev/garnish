package pages

import (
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

// wireNodePins attaches the right-click Pin/Unpin menu to diagram cards.
// Set once in Wire beside the SubscribeNodeActivated reveal — the diagram (and so its graph)
// survives SetDocument, which only re-seeds it.
func (u *Uml) wireNodePins() {
	if u.binder == nil {
		return
	}
	u.binder.diagram.Graph().SubscribeNodeContextMenu(func(e graphs.NodeContextMenuEvent) {
		nodeID, ev := e.NodeID, e.Event
		if u.doc == nil {
			return
		}
		label := "Pin position"
		if u.isPinned(nodeID) {
			label = "Unpin position"
		}
		m := inputs.NewMenu("uml-node-menu", []menus.MenuItem{
			{Label: label, OnClick: func() { u.togglePin(nodeID) }},
		})
		if ev != nil {
			m.Show(ev.Pos)
			return
		}
		m.ShowAnchored(u.binder.diagram.Graph())
	})
}
