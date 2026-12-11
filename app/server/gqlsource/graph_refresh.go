package gqlsource

import (
	"fmt"
	"log"

	"github.com/ricochet2200/ariadne/layered"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/graphs"
	"github.com/ricochet2200/glimmer/render"
)

// graphFetchCap is one fetch window when paging a snapshot. Refresh loops
// until a short page, so large graphs arrive whole — the cap bounds one
// round trip, never the graph.
const graphFetchCap = 200

// GraphEdgeFields names the record fields an edge row resolves through: the
// source and target node keys plus the midpoint label. Empty LabelField
// leaves edges unlabeled.
type GraphEdgeFields struct {
	FromField  string
	ToField    string
	LabelField string
}

// PinnedPoint is one author-captured node position: world coordinates the
// runtime restores after arranging, so placed nodes stay put while new nodes
// take layered spots.
type PinnedPoint struct {
	X int
	Y int
}

// PinnedFromRows projects omni-stored positions: node rows carrying numeric
// X/Y fields pin themselves by row key. Rows without both values don't pin —
// the static map still applies to them. Empty field names pin nothing.
func PinnedFromRows(rows []data.Row, xField, yField string) map[string]PinnedPoint {
	if xField == "" || yField == "" {
		return nil
	}
	var out map[string]PinnedPoint
	for _, r := range rows {
		key := string(r.Key)
		if key == "" || r.Record == nil {
			continue
		}
		x, ok := PinNumber(r.Record[xField])
		if !ok {
			continue
		}
		y, ok := PinNumber(r.Record[yField])
		if !ok {
			continue
		}
		if out == nil {
			out = map[string]PinnedPoint{}
		}
		out[key] = PinnedPoint{X: x, Y: y}
	}
	return out
}

// PinNumber coerces an omni numeric (int or decimal columns arrive as ints
// or floats) to world coordinates. Shared with the designer canvas, which
// restores omni-mapped pins over sample stamps.
func PinNumber(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int32:
		return int(n), true
	case int64:
		return int(n), true
	case float32:
		return int(n), true
	case float64:
		return int(n), true
	}
	return 0, false
}

// mergePinned overlays row pins over the static map: omni-stored positions
// win per node, designer-captured ones fill the gaps.
func mergePinned(static, dynamic map[string]PinnedPoint) map[string]PinnedPoint {
	if len(dynamic) == 0 {
		return static
	}
	out := make(map[string]PinnedPoint, len(static)+len(dynamic))
	for k, p := range static {
		out[k] = p
	}
	for k, p := range dynamic {
		out[k] = p
	}
	return out
}

// RefreshGraph reseeds a graph from row snapshots: every node row becomes a
// node via build, every edge row becomes an edge between stamped nodes, then
// the graph arranges with pinned positions restored over the layout. It is
// snapshot binding, not a live source — unpinned drags are transient by
// design (positions re-derive on every refresh), which is what lets an
// editor canvas take query data without fighting its own edits.
//
// nodes and edges are data.PagedSource[data.Row] so table queries and Go
// function sources bind identically; a nil edges reads edges off the node
// rows (self-edges). Rows with empty keys never become nodes, duplicate keys
// keep the first row, and edges naming unknown endpoints are skipped — each
// mirrors a board/rows invariant about routability rather than inventing a
// graph-specific rule.
//
// pinX/pinY name the node-row numeric fields positions persist in: rows
// carrying both pin themselves, winning over the static map per node. Empty
// names keep the static map behavior.
func RefreshGraph(g *graphs.Graph, nodes, edges data.PagedSource[data.Row], build func(data.Row) *graphs.GraphNode, edge GraphEdgeFields, pinned map[string]PinnedPoint, pinX, pinY string) {
	fetchAll(nodes, func(nodeRows []data.Row) {
		stamped := map[string]bool{}
		for _, r := range nodeRows {
			key := string(r.Key)
			if key == "" || stamped[key] {
				continue
			}
			stamped[key] = true
			n := build(r)
			if n == nil {
				continue
			}
			n.NodeID = key
			_ = g.AddNode(n)
		}
		arrange := func() {
			g.AutoArrange(layered.Options{})
			applyPinned(g, mergePinned(pinned, PinnedFromRows(nodeRows, pinX, pinY)))
		}
		if edges != nil {
			fetchAll(edges, func(edgeRows []data.Row) {
				connectEdges(g, edgeRows, stamped, edge)
				arrange()
			})
			return
		}
		connectEdges(g, nodeRows, stamped, edge)
		arrange()
	})
}

// applyPinned restores author-captured positions over the arranged layout.
// Unknown node keys are ignored (a stale pin for a node that no longer
// exists is harmless), matching SetNodePositions' own contract.
func applyPinned(g *graphs.Graph, pinned map[string]PinnedPoint) {
	if len(pinned) == 0 {
		return
	}
	pos := make(map[string]render.Point, len(pinned))
	for k, p := range pinned {
		pos[k] = render.Point{X: p.X, Y: p.Y}
	}
	g.SetNodePositions(pos)
}

// LiveGraph binds a refresh cycle to its sources: an initial refresh, then a
// re-refresh on every broadcast change from either source. Emitted bindings
// call this once; the sources' own Watch calls (emitted alongside) keep the
// change channel fed from table events. Pinned positions restore over every
// refresh, so placed nodes survive live updates.
func LiveGraph(g *graphs.Graph, nodes, edges data.PagedSource[data.Row], build func(data.Row) *graphs.GraphNode, edge GraphEdgeFields, pinned map[string]PinnedPoint, pinX, pinY string) {
	refresh := func() { RefreshGraph(g, nodes, edges, build, edge, pinned, pinX, pinY) }
	refresh()
	nodes.Changes().Subscribe(func(data.Change[data.Row]) { refresh() })
	if edges != nil {
		edges.Changes().Subscribe(func(data.Change[data.Row]) { refresh() })
	}
}

// PollGraph drains every snapshot source that delivers off background
// goroutines. Emitted bindings assign it to the target's OnUpdate; sources
// without a Poller (synchronous function sources) are skipped.
func PollGraph(srcs ...data.PagedSource[data.Row]) {
	for _, src := range srcs {
		if p, ok := src.(data.Poller); ok {
			p.Poll()
		}
	}
}

// fetchAll pages a snapshot source to exhaustion, then delivers every row at
// once. Page callbacks enqueue through the source's Poll pump, so delivery
// lands on the UI goroutine wherever the caller pumps it.
func fetchAll(src data.PagedSource[data.Row], done func([]data.Row)) {
	var acc []data.Row
	var page func(off int)
	page = func(off int) {
		src.Page("", off, graphFetchCap, func(p data.Page[data.Row], err error) {
			if err != nil {
				log.Printf("gqlsource: graph refresh: %v", err)
				done(acc)
				return
			}
			acc = append(acc, p.Items...)
			if len(p.Items) < graphFetchCap {
				done(acc)
				return
			}
			page(off + len(p.Items))
		})
	}
	page(0)
}

// connectEdges resolves edge rows into graph edges between stamped nodes.
// Unknown endpoints are skipped: an edge that names no stamped node is the
// graph twin of a card with an unknown lane — dropped data, not dropped
// structure.
func connectEdges(g *graphs.Graph, rows []data.Row, stamped map[string]bool, edge GraphEdgeFields) {
	for i, r := range rows {
		from := FormatRecordValue(r.Record, edge.FromField)
		to := FormatRecordValue(r.Record, edge.ToField)
		if from == "" || to == "" || !stamped[from] || !stamped[to] {
			continue
		}
		id := string(r.Key)
		if id == "" {
			id = fmt.Sprintf("%s>%s#%d", from, to, i)
		}
		_ = g.AddEdge(&graphs.GraphEdge{
			EdgeID: id, FromID: from, ToID: to,
			Label: FormatRecordValue(r.Record, edge.LabelField),
		})
	}
}
