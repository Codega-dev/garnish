package workflowgraph

import (
	"sort"

	"github.com/ricochet2200/glimmer/predicate"
)

// GuardSchema lists guard-namespace fields with labels, kinds and groups.
// One definition for the UI picker; the server validRef derives from the
// same namespace in omni/workflow.
func GuardSchema() predicate.Schema {
	return predicate.SliceSchema([]predicate.Field{
		{Ref: "ticket.status", Label: "Ticket status", Kind: predicate.KindChoice, Group: "Ticket"},
		{Ref: "ticket.owner", Label: "Ticket owner", Kind: predicate.KindText, Group: "Ticket"},
		{Ref: "ticket.priority", Label: "Priority", Kind: predicate.KindChoice, Group: "Ticket"},
		{Ref: "data.amount", Label: "Amount", Kind: predicate.KindNumber, Group: "Data"},
		{Ref: "actor.kind", Label: "Actor kind", Kind: predicate.KindChoice, Group: "Actor"},
		{Ref: "actor.id", Label: "Actor id", Kind: predicate.KindText, Group: "Actor"},
		{Ref: "actor.email", Label: "Actor email", Kind: predicate.KindText, Group: "Actor"},
		{Ref: "history.count", Label: "History count", Kind: predicate.KindNumber, Group: "History"},
		{Ref: "links.count", Label: "Links count", Kind: predicate.KindNumber, Group: "Links"},
	})
}

// GuardSchemaFor extends GuardSchema with every ref parsed from the
// given transitions' stored guards (as KindText unless already listed).
// Stored content must never false-positive as invalid: the ticket
// record namespace is open server-side (omni/workflow validRef owns
// it), so the panel seeds what storage already contains. Freshly typed
// refs outside the union still flag invalid, which catches typos.
func GuardSchemaFor(guards []string) predicate.Schema {
	base := GuardSchema().Fields()
	seen := map[string]bool{}
	for _, f := range base {
		seen[f.Ref] = true
	}
	for _, g := range guards {
		n, err := predicate.Parse(g, nil)
		if err != nil {
			continue
		}
		for _, ref := range collectRefs(n) {
			if ref == "" || seen[ref] {
				continue
			}
			seen[ref] = true
			base = append(base, predicate.Field{Ref: ref, Label: ref, Kind: predicate.KindText})
		}
	}
	sort.Slice(base, func(i, j int) bool { return base[i].Ref < base[j].Ref })
	return predicate.SliceSchema(base)
}

func collectRefs(n predicate.Node) []string {
	var out []string
	var walk func(e predicate.Node)
	walk = func(e predicate.Node) {
		switch e.Op {
		case predicate.OpAnd, predicate.OpOr:
			for _, a := range e.Args {
				walk(a)
			}
		case predicate.OpNot:
			if e.Arg != nil {
				walk(*e.Arg)
			}
		default:
			out = append(out, e.Ref)
		}
	}
	walk(n)
	return out
}

// RouteSchemaName is the registry name for RouteSchema: the routing rows'
// RuleEditor declared in cards/workflow_state_panel.glimmer.go names this
// schema, so every stamped row's editor resolves its fields through the
// registry instead of a hand-built schema argument.
const RouteSchemaName = "workflow-route"

func init() { predicate.RegisterSchema(RouteSchemaName, RouteSchema) }

// RouteSchema extends GuardSchema with result fields for routing rows.
func RouteSchema() predicate.Schema {
	fields := append([]predicate.Field(nil), GuardSchema().Fields()...)
	fields = append(fields,
		predicate.Field{Ref: "result.outcome", Label: "Result outcome", Kind: predicate.KindChoice, Group: "Result"},
		predicate.Field{Ref: "result.attempts", Label: "Attempts", Kind: predicate.KindNumber, Group: "Result"},
		predicate.Field{Ref: "result.error", Label: "Error", Kind: predicate.KindText, Group: "Result"},
	)
	return predicate.SliceSchema(fields)
}

// Route is one When → To row: when the canonical predicate holds after
// the handler, the move lands at To. First match wins; Fallback on the
// state always lands somewhere.
type Route struct {
	When string
	To   string
}

// OutcomeWhen builds the canonical predicate for one legacy outcome
// word: result.outcome is <word>.
func OutcomeWhen(word string) string {
	return predicate.Node{Op: predicate.OpEq, Ref: "result.outcome", Val: word}.Canonical()
}

// MigrateOutcomesToRoutes decodes a stored outcomes map to routes, one
// per key in stable (sorted) order with Fallback carried through. A
// stored map routes identically before and after: each key becomes
// `result.outcome is <key>`.
func MigrateOutcomesToRoutes(outcomes map[string]string, fallback string) ([]Route, string) {
	keys := make([]string, 0, len(outcomes))
	for k := range outcomes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	routes := make([]Route, 0, len(keys))
	for _, k := range keys {
		routes = append(routes, Route{When: OutcomeWhen(k), To: outcomes[k]})
	}
	return routes, fallback
}

// MirrorRoutesToOutcomes folds simple outcome routes back into the legacy
// map so diagram edges, badges, and the server keep working unchanged:
// routes shaped exactly `result.outcome is <word>` contribute word → To,
// richer conditions have no map form and ride Routes only.
func MirrorRoutesToOutcomes(routes []Route) map[string]string {
	out := map[string]string{}
	for _, r := range routes {
		n, err := predicate.Parse(r.When, nil)
		if err != nil {
			continue
		}
		leaves, ok := predicate.Flatten(n)
		if !ok || len(leaves) != 1 {
			continue
		}
		leaf := leaves[0]
		if leaf.Op != predicate.OpEq || leaf.Ref != "result.outcome" {
			continue
		}
		word, _ := leaf.Val.(string)
		if word == "" {
			continue
		}
		out[word] = r.To
	}
	return out
}

// RouteFor evaluates routes in order against resolve and returns the
// destination: first match wins, Fallback always returns something. An
// unparseable When never matches (fail closed, like guards).
func RouteFor(routes []Route, fallback string, resolve predicate.Resolver) string {
	for _, r := range routes {
		n, err := predicate.Parse(r.When, nil)
		if err != nil {
			continue
		}
		// Compile (UTC): matches the server, which reads zone-less
		// timestamps as UTC.
		prog, err := predicate.Compile(n)
		if err != nil {
			continue
		}
		if prog.Match(resolve) {
			return r.To
		}
	}
	return fallback
}
