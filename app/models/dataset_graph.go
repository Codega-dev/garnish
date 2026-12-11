package models

// EdgeSource is the edges half of a graph dataset: which rows connect which
// nodes. Nodes come from the dataset's own Op (one stamped node per row,
// exactly like a container's rows); edges come from here. An empty Table
// means self-edges — the from/to fields are read off the node rows
// themselves (an org chart's parent id), so no second query exists.
//
// It nests on Dataset rather than becoming a second dataset so one target
// keeps one binding, one wizard, and one validity check — edges are
// subordinate (no edges without nodes), not a peer binding.
//
// A non-nil but empty EdgeSource is a nodes-only graph: stamp and arrange,
// connect nothing. The wizard always authors the struct; nil reads as
// unconfigured (a Graph target without one is dropped by validity, since
// the rows flow would emit a SetSource the graph cannot take).
type EdgeSource struct {
	// Table is the edges query table. Empty reads edges off the node rows
	// (self-edges). Always a plain table fetch in v1 — there is no edges
	// filter UI, so there is no Op to carry.
	Table string
	// FromField names the record field carrying the edge's source node key,
	// ToField the target node key. Both required for an edges query; an
	// edge that names no endpoint is skipped at project time, but a spec
	// missing either is refused at emit time rather than emitting a graph
	// that can never connect.
	FromField string
	ToField   string
	// LabelField names the record field an edge's midpoint label reads.
	// Empty leaves edges unlabeled.
	LabelField string
	// Filter scopes the edges query to constant field=value conditions
	// (e.g. only human-actor transitions). Only constant operands apply —
	// dynamic operands are a live-widget concept the snapshot refresh has
	// no channel for, and are refused at emit. Pushed server-side through
	// the synthetic edges dataset.
	Filter map[string]Ref
	// SampleRows snapshots live edge rows for the wizard preview and the
	// canvas stamp, mirroring Dataset.SampleRows for node rows.
	SampleRows []map[string]any
}

// EdgeFields returns the record fields the edges query projects, deduped.
func (s EdgeSource) EdgeFields() []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range []string{s.FromField, s.ToField, s.LabelField} {
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	return out
}

// NodePosition pins one stamped node at world coordinates. Positions are
// view state the author captured (never inferred): the runtime arranges
// first, then overrides pinned nodes, so new nodes still get layered spots
// while placed ones stay put.
type NodePosition struct {
	X int
	Y int
}

// GraphPinFields names the node-row numeric fields a node's position reads
// from — omni-persisted pins. When set, refresh restores a node's position
// from its row (winning over GraphLayout per node); when empty, the
// designer-local GraphLayout map applies as before. Only offered for
// server-table origins: function and manual sources have nothing to persist
// to, so the wizard omits the Pins card for them.
type GraphPinFields struct {
	XField string
	YField string
}

// EffectiveFilter returns the clauses the edges query pushes down: entries
// with a field and a value. A freshly added clause starts blank — the
// designer's "field picked, value not yet typed" placeholder — which means
// no constraint, not "equals empty string".
func (s EdgeSource) EffectiveFilter() map[string]Ref {
	var out map[string]Ref
	for k, ref := range s.Filter {
		if k == "" || ref.Source == "" {
			continue
		}
		if out == nil {
			out = map[string]Ref{}
		}
		out[k] = ref
	}
	return out
}
