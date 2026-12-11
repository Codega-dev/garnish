package views

import (
	"example.com/garnish/app/models"
)

// Doc is one plugin-served glimmer file: layout plus the data half of its
// bindings, ready for the renderer to materialize and bind. See package doc.
type Doc struct {
	// Root is the layout tree. Types must name catalog entries on the
	// client; unknown types degrade to notes, never blanks or panics.
	Root models.NodeJSON
	// Datasets drive list widgets (Tree et al.) from table queries.
	Datasets []DocDataset
	// Records scope containers to one row each.
	Records []DocRecord
	// Series bind chart nodes to series queries plus an optional goal line.
	Series []DocSeries
	// Funnels bind chart nodes to the ticket funnel: one bar per
	// workflow stage in workflow order, with current inventory and mean
	// dwell. The bottleneck face of a turnaround objective.
	Funnels []DocFunnel
	// Wires connect widget signals to controller commands.
	Wires []DocWire
}

// DocDataset is the data half of a models.Dataset: a table list query bound
// to a widget target. v1 carries no filters — filtered lists stay compiled
// until constant-filter operands land here.
type DocDataset struct {
	Name    string
	Target  string
	Table   string
	Columns []string
}

// DocRecord is the data half of a models.RecordBinding: one row of Table
// scoped to Target, with child fields bound to columns. An empty Table is
// a push-only scope: the host hands it rows and it never fetches.
type DocRecord struct {
	Target string
	Table  string
	Fields []DocField
}

// DocField binds one descendant widget of the scope to a record column,
// mirroring models.RecordFieldBinding minus Options (relation option lists
// stay compiled for now; the field still shows the raw id).
type DocField struct {
	Target  string
	Column  string
	Display string

	// Func, when non-nil, replaces Column as the value source: the named
	// registry value function is applied to its arg columns and the result
	// populates the field. Column must then be empty — a field has one
	// value source, and the projection carries the args instead (see
	// models.FuncCall). The function must return a string, which feeds
	// Label, TextInput, and Editor fields; any other shape keeps its
	// content. Unknown functions fail closed at registration, never blank
	// on screen.
	Func *models.FuncCall
}

// DocFunnel binds one chart node to omni's ticketFunnel: a Sankey of
// the window's state→state moves, with per-stage inventory (countNow)
// and mean dwell on hover. Window and population are consts — a
// funnel is a windowed aggregate, not a per-row slice, so unlike
// DocSeries it takes no scope and reads no row. JSON-safe like the rest
// of the doc.
type DocFunnel struct {
	// Target is the chart widget id.
	Target string
	// TicketKind scopes the population, e.g. "bugs". Empty means all kinds.
	TicketKind string
	// StateIDs selects workflow states; empty means all. State IDs (not
	// names) so template-owned states are reachable.
	StateIDs []string
	// From/To bound the dwell window (RFC3339). Empty means the server
	// default (trailing 30 days).
	From string
	To   string
}

// DocSeries binds one chart node to a series query plus an optional goal
// line — the served half of a chart binding. Row-driven knobs (filter,
// goal, title, span) resolve against the Scope record's row each time it
// arrives, so one served doc renders per-row charts; const knobs hold
// still across rows. Row columns a series names ride the scope's fetch
// projection exactly like bound columns, so a series never reads a column
// the query didn't fetch. JSON-safe like the rest of the doc.
type DocSeries struct {
	// Target is the chart widget id.
	Target string
	// Scope is the record scope id whose row drives the row knobs. Empty
	// means consts only: no row knob may be set.
	Scope string
	// QueryField is the series field, e.g. "objectiveSamplesSeries".
	QueryField string
	// FilterColumn is the series-side filter column, e.g. "objectiveId".
	// Empty means no filter — the whole series draws.
	FilterColumn string
	// FilterValue is the const filter value. Exactly one of FilterValue
	// and FilterFrom may drive a set FilterColumn.
	FilterValue string
	// FilterFrom is the row column supplying the filter value.
	FilterFrom string
	// FilterExpr is a const multi-condition filter as a canonical
	// predicate, for charts whose slice needs more than one equality
	// (the rule editor's All/Any/None tree). Exactly one filter shape
	// may drive a chart: FilterExpr, or the FilterColumn pair above.
	FilterExpr string
	// SpanDays is the const trailing window in days; <=0 means 7.
	SpanDays int
	// Span is the const trailing window expression ("7d", "6h"), winning
	// over SpanDays when set and parseable. It carries the authored
	// relative range verbatim so a projection never truncates it.
	Span string
	// SpanFrom is the row column holding spans like "7d", overriding Span
	// and SpanDays when it parses.
	SpanFrom string
	// BucketHours is the aggregation bucket in hours; <=0 means 24.
	BucketHours int
	// Bucket is the const bucket expression ("24h", "5m"), winning over
	// BucketHours when set and parseable.
	Bucket string
	// Aggregate is avg|sum|min|max|first|last|count; "" means avg.
	Aggregate string
	// GoalValue is the const goal line; nil means none unless GoalFrom
	// is set. A goal of zero is a goal — nil is the only absent.
	GoalValue *float64
	// GoalFrom is the row column holding the goal (e.g. "target").
	GoalFrom string
	// Title is the const chart title.
	Title string
	// TitleFrom is the row column holding the title (e.g. "metric").
	TitleFrom string
}

// Wire signals the renderer installs. Only the allowlisted shapes resolve:
// Button/Clicked (nullary), Card/Clicked (nullary, on a Selectable card),
// and Tree/RowClicked + Tree/Activated (row payloads). Any other sender or
// signal is skipped at install — the doc renders, the connection doesn't.
type DocWire struct {
	SenderID string
	Signal   string
	Command  string
	Args     []DocArg
}

// DocArg is one controller-call argument: either a constant literal or a
// projection of the row payload. Key passes the row's key; Column passes
// one record column as a string.
type DocArg struct {
	Value   string
	FromKey bool
	Column  string
}

// PrefixIDs returns a copy of doc with every widget id, dataset target, and
// wire endpoint prefixed — mounting one served doc beside compiled siblings
// without id collisions. Pure: doc is never mutated.
func PrefixIDs(doc *Doc, prefix string) *Doc {
	if doc == nil {
		return nil
	}
	if prefix == "" {
		return doc
	}
	out := *doc
	out.Root = prefixNode(doc.Root, prefix)
	out.Datasets = append([]DocDataset(nil), doc.Datasets...)
	for i := range out.Datasets {
		out.Datasets[i].Target = prefix + out.Datasets[i].Target
	}
	out.Records = append([]DocRecord(nil), doc.Records...)
	for i := range out.Records {
		out.Records[i].Target = prefix + out.Records[i].Target
		out.Records[i].Fields = append([]DocField(nil), doc.Records[i].Fields...)
		for j := range out.Records[i].Fields {
			out.Records[i].Fields[j].Target = prefix + out.Records[i].Fields[j].Target
		}
	}
	out.Series = append([]DocSeries(nil), doc.Series...)
	for i := range out.Series {
		out.Series[i].Target = prefix + out.Series[i].Target
		if out.Series[i].Scope != "" {
			out.Series[i].Scope = prefix + out.Series[i].Scope
		}
	}
	out.Funnels = append([]DocFunnel(nil), doc.Funnels...)
	for i := range out.Funnels {
		out.Funnels[i].Target = prefix + out.Funnels[i].Target
	}
	out.Wires = append([]DocWire(nil), doc.Wires...)
	for i := range out.Wires {
		out.Wires[i].SenderID = prefix + out.Wires[i].SenderID
	}
	return &out
}

func prefixNode(n models.NodeJSON, prefix string) models.NodeJSON {
	n.ID = prefix + n.ID
	children := make([]models.NodeJSON, len(n.Children))
	for i := range n.Children {
		children[i] = prefixNode(n.Children[i], prefix)
	}
	n.Children = children
	return n
}
