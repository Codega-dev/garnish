package pages

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/graphs"
	"github.com/ricochet2200/glimmer/render"
)

// Edge-waypoint persistence for the UML diagram. Graph EdgeIDs are
// re-seeded fresh on every document load, so waypoints persist under a
// semantic key — the same (from, to, anchor) triple the binder seeds
// each edge with — and are re-applied after seeding. The full lifecycle:
//
//   - seed: applyEdgeWaypoints runs at the end of seedFromDocument,
//     restoring each live edge's points silently (no publish, so the
//     restore never trips the persistence subscriber into a
//     load→save loop) and recording the EdgeID→key map. Entries
//     whose edge no longer exists are ignored, never an error.
//   - edit: SubscribeEdgeWaypointsChanged upserts (or drops, when the
//     points come back empty) the entry by semantic key and mutates.
//   - edge removal: the edgeWayKeys map resolves the doomed EdgeID back
//     to its key so the entry dies with the edge.
//   - full auto-arrange: the graph clears every edge's waypoints and
//     publishes per edge, which flows through the edit path and drops
//     the persisted entries too — a fresh layout owns its routes.
//     (The visible-only reflow keeps them; tidying a filter must not
//     nuke hand-tuned edges.)

// waypointKey identifies one waypointed edge the way the binder seeds
// it: endpoints plus the source anchor, which disambiguates several FK
// columns linking the same pair (owner_user_id vs assignee_id).
type waypointKey struct {
	from, to, anchor string
}

func waypointKeyOf(e *graphs.GraphEdge) waypointKey {
	return waypointKey{from: e.FromID, to: e.ToID, anchor: e.FromAnchor}
}

// applyEdgeWaypoints restores persisted waypoint lists onto the freshly
// seeded graph edges. Silent (SetEdgeWaypoints publishes nothing) and
// tolerant: stale entries simply match no live edge.
func (b *UMLBinder) applyEdgeWaypoints() {
	b.edgeWayKeys = map[string]waypointKey{}
	if len(b.doc.EdgeWaypoints) == 0 {
		return
	}
	byKey := make(map[waypointKey][]render.Point, len(b.doc.EdgeWaypoints))
	// First entry wins on duplicate keys — a hand-edited file with two
	// rows for one edge keeps the first rather than flapping.
	for _, w := range b.doc.EdgeWaypoints {
		k := waypointKey{from: w.FromNodeID, to: w.ToNodeID, anchor: w.FromAnchor}
		if _, ok := byKey[k]; ok {
			continue
		}
		pts := make([]render.Point, 0, len(w.Points))
		for _, p := range w.Points {
			pts = append(pts, render.Point{X: p.X, Y: p.Y})
		}
		byKey[k] = pts
	}
	g := b.diagram.Graph()
	for _, e := range g.Edges() {
		k := waypointKeyOf(e)
		pts, ok := byKey[k]
		if !ok || len(pts) == 0 {
			continue
		}
		b.edgeWayKeys[e.EdgeID] = k
		g.SetEdgeWaypoints(e.EdgeID, pts)
	}
}

// syncEdgeWaypoints writes one waypoint event back to the document:
// upsert by semantic key, or drop the entry when the points come back
// empty (back to automatic routing). Unknown edge IDs (a subscriber
// firing after a reseed replaced the edge) are ignored.
func (b *UMLBinder) syncEdgeWaypoints(ev graphs.EdgeWaypointsEvent) {
	var e *graphs.GraphEdge
	for _, cand := range b.diagram.Graph().Edges() {
		if cand.EdgeID == ev.EdgeID {
			e = cand
			break
		}
	}
	if e == nil {
		return
	}
	k := waypointKeyOf(e)
	b.edgeWayKeys[e.EdgeID] = k
	if len(ev.Points) == 0 {
		b.dropEdgeWaypoints(k)
	} else {
		pts := make([]models.NodePosition, 0, len(ev.Points))
		for _, p := range ev.Points {
			pts = append(pts, models.NodePosition{X: p.X, Y: p.Y})
		}
		for i := range b.doc.EdgeWaypoints {
			w := &b.doc.EdgeWaypoints[i]
			if w.FromNodeID == k.from && w.ToNodeID == k.to && w.FromAnchor == k.anchor {
				w.Points = pts
				b.mutated()
				return
			}
		}
		b.doc.EdgeWaypoints = append(b.doc.EdgeWaypoints, models.EdgeWaypoints{
			FromNodeID: k.from, ToNodeID: k.to, FromAnchor: k.anchor, Points: pts,
		})
	}
	b.mutated()
}

// dropEdgeWaypoints removes the persisted entry for k, if any. No
// mutated() here — callers removing for their own reasons (edge
// deletion cascades, seed rebuilds) save through their own path;
// syncEdgeWaypoints (user edits) mutates itself.
func (b *UMLBinder) dropEdgeWaypoints(k waypointKey) {
	for i := range b.doc.EdgeWaypoints {
		w := &b.doc.EdgeWaypoints[i]
		if w.FromNodeID == k.from && w.ToNodeID == k.to && w.FromAnchor == k.anchor {
			b.doc.EdgeWaypoints = append(b.doc.EdgeWaypoints[:i], b.doc.EdgeWaypoints[i+1:]...)
			return
		}
	}
}

// forgetEdgeWaypoints drops the persisted entry for a removed edge,
// resolved through the EdgeID→key map recorded at seed/edit time.
// The surrounding delete already mutates (see deleteNode), so no
// mutated() here — same split as dropEdgeWaypoints.
func (b *UMLBinder) forgetEdgeWaypoints(edgeID string) {
	k, ok := b.edgeWayKeys[edgeID]
	if !ok {
		return
	}
	delete(b.edgeWayKeys, edgeID)
	b.dropEdgeWaypoints(k)
}

// filterWaypointsOut drops waypoint entries touching nodeID. Used by
// removeFromDoc so a deleted table takes its hand-tuned edges with it
// instead of lingering as stale file content.
func filterWaypointsOut(in []models.EdgeWaypoints, id string) []models.EdgeWaypoints {
	out := in[:0]
	for _, w := range in {
		if w.FromNodeID != id && w.ToNodeID != id {
			out = append(out, w)
		}
	}
	return out
}
