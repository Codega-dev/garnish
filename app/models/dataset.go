package models

import (
	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/inputs"
)

// RefKind identifies what a Ref's Source field points to.
type RefKind int

const (
	// RefKindWidget resolves to a named widget's attribute at runtime.
	RefKindWidget RefKind = iota
	// RefKindContext resolves to a value from the page's context map.
	RefKindContext
	// RefKindConstant is a literal string value known at declaration time.
	//
	// There is no kind for a table's own column filters: the bound Tree hands
	// those to its source directly (inputs.FilteringSource), so a dataset
	// clause for them would apply the same rule twice.
	RefKindConstant
	// RefKindDerived resolves to a value computed at runtime from server data,
	// never a design-time literal: the union of the bug-workflow state ids
	// named by Derived, each entry gated by a switch group (see StatePredicate). The
	// ids are per-environment data seeded by the ticket server, so baking them
	// into the dataset would break on every other server; the enum vocabulary
	// in each predicate (e.g. category=done) is the stable contract part and
	// stays literal. Source and Field are unused for this kind.
	RefKindDerived
	// RefKindRecord resolves to the row id held by an enclosing RECORD SCOPE.
	// Source is that scope widget's id; the operand reads whatever row the scope
	// is currently showing, and re-reads when it moves.
	//
	// It is what a query nested inside a record scope filters on — a comment list
	// under the bug it belongs to. A widget ref can't express it: the scope's id
	// is not a value any widget publishes, it lives in the binding attached to
	// the scope, and the accessor is therefore a free function over any widget
	// rather than a method on a particular one. That is deliberate — it lets the
	// designer offer EVERY project widget as a scope operand instead of only
	// those that already have a scope configured, which would force the author to
	// set the scope up first and hit an ordering rule nothing explains. A widget
	// with no scope reads empty, and OnEmpty decides what that means.
	RefKindRecord
)

// EmptyPolicy decides what an empty operand (nil or "") means for a filter
// Ref — the master-detail "nothing selected yet" case, made explicit per
// operand. The binding runtime applies it before the value reaches the query.
type EmptyPolicy int

const (
	// EmptyUseValue passes the empty value into the filter (default).
	EmptyUseValue EmptyPolicy = iota
	// EmptyDropClause omits this operand's key while it reads empty.
	EmptyDropClause
	// EmptySkipQuery suppresses the whole query while this operand is empty
	// (a detail that shows nothing until its master row is picked).
	EmptySkipQuery
)

// FilterOp is the comparison operator a filter clause applies — one of the
// engine's `<Table>Filter` per-column operators. The codegen filter input is
// nested by operator (`{name: {_eq: "Ada"}}`), so every clause carries one.
// The zero value means equality (_eq), the engine's default.
type FilterOp string

const (
	OpEq     FilterOp = "_eq"     // equals (default)
	OpNeq    FilterOp = "_neq"    // not equals
	OpSearch FilterOp = "_search" // case-insensitive substring (engine wraps %term%)
	OpILike  FilterOp = "_ilike"  // case-insensitive LIKE (caller supplies the % pattern)
	OpLike   FilterOp = "_like"   // case-sensitive LIKE
	OpGt     FilterOp = "_gt"     // greater than
	OpGte    FilterOp = "_gte"    // greater than or equal
	OpLt     FilterOp = "_lt"     // less than
	OpLte    FilterOp = "_lte"    // less than or equal
	OpNin    FilterOp = "_nin"    // not in a list (derived state-id exclusions)
	OpIn     FilterOp = "_in"     // in a list (derived state-id inclusions)
)

// StatePredicate names one workflow-state id set feeding a RefKindDerived
// clause: the ids of the dataset's ticket kind's states whose workflowStates
// column Field equals Value (e.g. category=done, kind=plugin). Gate names the
// Switch enabling this entry — when unchecked the entry contributes nothing;
// empty Gate means always included. The emitted binding unions the enabled
// entries' ids and drops the clause while the union is empty.
type StatePredicate struct {
	Gate  string // enabling switch-group widget id; "" = always included
	Field string // workflowStates column ("category" | "kind")
	Value string // enum value to match ("done" | "plugin" | "human")
}

// Ref names a value source for a Dataset filter or parameter. The binding
// runtime (Phase 4) resolves widget and context refs at runtime; constant
// refs are resolved by gqlsource.NewFromDataset immediately.
type Ref struct {
	Kind   RefKind
	Source string // widget id, context key, or constant value
	Field  string // attribute on the source, e.g. "value" or "selectedRow"

	// Derived, when Kind is RefKindDerived, names the workflow-state id sets
	// whose union is the clause value (see StatePredicate). Source and Field
	// are unused then; Op is applied to the union (OpNin excludes, OpIn includes).
	Derived []StatePredicate

	// Op is the comparison operator applied to this clause's column. The
	// zero value resolves to OpEq (see Operator).
	Op FilterOp

	// OnEmpty is the policy applied when this operand reads empty. The zero
	// value (EmptyUseValue) keeps existing behaviour for refs authored
	// before the policy existed.
	OnEmpty EmptyPolicy
}

// Operator returns the resolved GraphQL operator key for the clause, mapping
// the zero value to "_eq".
func (r Ref) Operator() string {
	if r.Op == "" {
		return string(OpEq)
	}
	return string(r.Op)
}

// RefWidget returns a Ref pointing to a named widget's field.
func RefWidget(widgetID, field string) Ref {
	return Ref{Kind: RefKindWidget, Source: widgetID, Field: field}
}

// IsZero reports whether the Ref names no value: no source, no field, no
// derived predicates. Kind/Op/OnEmpty zero values are meaningful defaults
// (widget / eq / use-value), not unset markers — and the struct holds a
// slice, so == against Ref{} does not compile. Callers testing "no key
// given" use this, not ==.
func (r Ref) IsZero() bool {
	return r.Source == "" && r.Field == "" && len(r.Derived) == 0
}

// Equal reports whether two Refs name the same value. Deep equality, not
// ==: Derived is a slice. Used for change detection (set only when the new
// key differs from the stored one).
func (r Ref) Equal(o Ref) bool {
	if r.Kind != o.Kind || r.Source != o.Source || r.Field != o.Field ||
		r.Op != o.Op || r.OnEmpty != o.OnEmpty || len(r.Derived) != len(o.Derived) {
		return false
	}
	for i := range r.Derived {
		if r.Derived[i] != o.Derived[i] {
			return false
		}
	}
	return true
}

// RefContext returns a Ref pointing to a context key's field.
func RefContext(key, field string) Ref {
	return Ref{Kind: RefKindContext, Source: key, Field: field}
}

// RefConstant returns a Ref with a literal string value.
func RefConstant(value string) Ref {
	return Ref{Kind: RefKindConstant, Source: value}
}

// RefRecord returns a Ref that resolves to the row id held by the record scope
// rooted at scopeID — the operand a query nested inside a record scope filters
// on. Document.RecordScopeOwner names the enclosing scope, so the designer
// derives this rather than asking for it.
func RefRecord(scopeID string) Ref {
	return Ref{Kind: RefKindRecord, Source: scopeID}
}

// OrderDir is the sort direction for a Dataset OrderClause.
type OrderDir string

const (
	// Asc sorts ascending (the engine default when Direction is omitted).
	Asc OrderDir = "ASC"
	// Desc sorts descending.
	Desc OrderDir = "DESC"
)

// OrderClause is one field + direction entry for a Dataset's orderBy.
type OrderClause struct {
	Field string
	Dir   OrderDir
}

// refreshKind classifies when a Dataset reloads.
type refreshKind int

const (
	refreshOnMount refreshKind = iota
	refreshManual
	refreshOnEvent
)

// RefreshPolicy describes when a Dataset reloads its data.
type RefreshPolicy struct {
	kind  refreshKind
	event string // non-empty when kind == refreshOnEvent
}

// RefreshOnMount makes the Dataset load once when the page mounts.
var RefreshOnMount = RefreshPolicy{kind: refreshOnMount}

// RefreshManual makes the Dataset load only when explicitly triggered.
var RefreshManual = RefreshPolicy{kind: refreshManual}

// RefreshOnEvent makes the Dataset reload on each named subscription event
// (e.g. "personsEvents").
func RefreshOnEvent(event string) RefreshPolicy {
	return RefreshPolicy{kind: refreshOnEvent, event: event}
}

// EventName returns the subscription event name for a RefreshOnEvent policy.
// It is empty for other policies.
func (p RefreshPolicy) EventName() string { return p.event }

// AggregateFunc names the scalar reduction a value-sink Dataset computes —
// the engine's `<table>Aggregate { aggregate { count | sum | avg } }` field.
type AggregateFunc string

const (
	// AggCount counts the matching rows. Column is ignored.
	AggCount AggregateFunc = "count"
	// AggSum sums Column over the matching rows.
	AggSum AggregateFunc = "sum"
	// AggAvg averages Column over the matching rows.
	AggAvg AggregateFunc = "avg"
)

// Aggregate marks a Dataset as a scalar (value-sink) query: it reduces the
// rows matching Filter to one number via Func over Column (Column is unused
// for count). The query field is the Dataset Op's QueryField + "Aggregate"
// (e.g. "tickets" → "ticketsAggregate"), matching the codegen engine. When
// Aggregate is non-nil the Dataset feeds a value-sink (Label/Badge); when nil
// it feeds a rows widget (Tree/Table/List).
type Aggregate struct {
	Func   AggregateFunc
	Column string // GraphQL field for sum/avg; ignored for count
	// Format is the value sink's number format: "" (none), "number", "currency"
	// or "percent" (the names numfmt.Kind.String gives).
	Format string
	// Decimals is the digits after the point (below 0 reads as 0).
	Decimals int
	// FromFraction multiplies a percent by 100.
	FromFraction bool
}

// LevelBinding is one depth of a chained-levels tree binding: which table
// feeds this depth, which field labels its rows, and (below the root) which
// field scopes rows to the parent row. Levels chain parent → child: the root
// page serves Levels[0]; expanding a level-d row serves Levels[d+1] filtered
// to that parent.
//
//   - Table is the GraphQL list field (e.g. "users"), the same vocabulary
//     ops.TableQuery uses.
//   - Label is the row's display field — plain or dotted ("group.name"),
//     resolved through the same relationship blocks the selection set
//     already builds.
//   - ParentField names this level's foreign-key column holding the parent
//     row's id (e.g. "userId"), in the camelCase form the engine's filter
//     input expects. Empty on Levels[0] (roots are unscoped); required
//     below it.
//   - ParentValue names the parent Record key supplying the id (usually
//     "id"). Empty reads as "id".
//   - Extra carries machine values the label doesn't show but children need
//     (e.g. a membership's "groupRoleId" for the role leaf) — the same
//     extra-fields path relation-dropdown FKs use. Selection dedups, so an
//     Extra entry a display field already selects costs nothing.
//   - Columns names this level's fields in column order (plain or dotted),
//     so each depth shows its own table's fields under the Tree's shared
//     headers: position i feeds column i. Empty keeps the default (Label
//     alone in column 0). Every entry must be a field of Table.
//   - ReadOnly makes the level display-only: the generated binding installs
//     no create/update/delete for it, so the Tree hides its Add
//     affordance there. The default (false) writes through the engine's
//     uniform create<T>/update<T>/delete<T> mutations.
//
// A Dataset with Levels drives its Tree through gqlsource.ChainFromLevels
// (one inputs.ChainedSource) instead of NewFromDataset; a Dataset without
// Levels keeps the flat path. See Dataset.Levels.
type LevelBinding struct {
	Table       string
	Label       string
	ParentField string
	ParentValue string
	Extra       []string
	Columns     []string
	ReadOnly    bool
}

// ColumnBinding is the per-column binding for a rows query: which GraphQL
// field the column displays, index-aligned with the bound widget's columns.
type ColumnBinding struct {
	Field string // camelCase GraphQL field shown in this column
	// Func, when non-nil, replaces Field as the column's value source: the
	// named registry function is applied to its arg columns and each row's
	// cell renders the result. Field must then be empty (like an action
	// column, a func column renders through the cell factory, never a
	// pre-populated text cell) and the args ride the projection via the
	// same extra-fields path relation-dropdown FKs use. Mutually exclusive
	// with Action, Dropdown, and FilterSource on the same column.
	Func *FuncCall
	// FilterSource, when non-nil, makes this column's filter funnel a value-
	// picker (autocomplete dropdown) instead of a free-text field. The designer
	// sets it from the schema when the column binds to an enum or foreign-key
	// field; a plain column leaves it nil. See ColumnFilterSource.
	FilterSource *ColumnFilterSource
	// Action, when non-nil, makes this an unbound action column (Field == ""):
	// every row renders a Button whose click fires the widget's RowAction
	// signal. The button's behaviour is NOT here — it is a models.Wire on that
	// signal scoped to this column (Wire.Case = the column index), emitted into
	// Build() with the page's other handlers. See ColumnAction.
	Action *ColumnAction
	// Dropdown, when non-empty, makes a bound column editable in place through a
	// compact in-cell dropdown that commits via the table's mutator: "options"
	// for an enum / foreign-key column (choices from FilterSource / ColumnOptions)
	// or "transitions" for a workflow-state column (per-row legal transitions).
	// Empty renders the column as a plain (read-only or text-editable) cell.
	Dropdown string
	// CellTemplate, when non-nil, renders every cell of the column through a
	// catalog widget bound to row fields (e.g. a ProgressBar bound to "pct")
	// instead of the CellType hook cell. The Display step authors it when the
	// cell type is "Widget"; the generated binding copies it onto the Tree's
	// column. Mutually exclusive with Dropdown on the same column (a template
	// owns its cell, so there is no hook cell to edit through).
	CellTemplate *inputs.CellTemplate
	// Values, when non-nil, records where this column's value list (its
	// ValueIcons, and the Choice editor's Options when it has one) came from.
	// Design-time only: the designer reads it to say "from schema" or
	// "confirmed from data on 2026-11-27" and to look for drift when the
	// binding dialog opens; glimmer and the generated code never read it.
	// Nil means the provenance is unknown.
	Values *ColumnValues
}

// ColumnAction is an action column's per-row Button — its presentation plus the
// handler its click runs. The handler reuses the connect-widget vocabulary (an
// existing method on a widget or the page, or opening a dialog) but persists
// with the column and is emitted by datasetio as a RowAction subscription
// guarded to this column, rather than as a free-standing Document wire.
//
// Kind selects the handler:
//   - "delete": call the table's own DeleteRow(row) — drop the clicked row.
//   - "method": call Receiver.Method(row) — Receiver "" is the page receiver;
//     the method takes the clicked row's inputs.RowActivated (or is nullary).
//   - "openDialog": open Dialog (a dialog-rooted project page) as an overlay;
//     pair with an actionRow record binding to populate it with the row.
//
// ColumnAction is the PRESENTATION of an action column's per-row button: its
// label and icon. What the button DOES is not here — the click publishes the
// widget's RowAction signal, and the behaviour is a models.Wire on that signal
// scoped to this column (Wire.Case = the column index), living in doc.Wires
// with every other handler. One mechanism, one place to see a page's wiring;
// the dataset carries only what the cell renders.
type ColumnAction struct {
	Label string // button text; defaults to the column Title when empty
	Icon  string // optional leading icon name
}

// ItemWire is one per-row behaviour on a stamping container's item template:
// when the template child's signal fires in a stamped instance, the page
// method runs with that row's context. It is the container twin of a
// ColumnAction + cased RowAction wire, following the same split — the
// template carries the presentation (the button, the accordion), the
// dataset carries which signal calls which method with which row values.
//
// Sender names a widget inside the item template (a descendant of the
// target's first authored child); ids are template-relative, so one wire
// serves every stamped instance. Signal is the catalog signal name (e.g.
// "Clicked", "Toggled"); its payloads are discarded unless PassPayload is
// set. Method is the page method called; Args are column paths passed
// as any after the key, PassKey prepends string(row key).
type ItemWire struct {
	Sender  string
	Signal  string
	Method  string
	Args    []string
	PassKey bool
	// PassPayload appends the signal's payload values, in the catalog's
	// declared order and types, after the key and Args — an editable
	// cell's new text or pick. A signal with no payload cannot pass one
	// (validation refuses it).
	PassPayload bool
}

// ColumnFilterSource tells the generated binding where a column's filter
// value-picker gets its options. Kind is "enum" (fixed schema values, captured
// in EnumValues at design time — a schema enum change takes effect on the next
// page save) or "relation" (a foreign-key column: the picker lists the related
// Table's rows, showing LabelField and filtering by id). It maps directly onto
// gqlsource.ColumnOptionSpec at emit time.
type ColumnFilterSource struct {
	Kind       string   // "enum" | "relation"
	EnumValues []string // Kind=="enum": the values, in schema order
	Table      string   // Kind=="relation": the related GraphQL table field (e.g. "groupRoles")
	LabelField string   // Kind=="relation": the related row's display field (e.g. "name")
	// LabelFallback is a second display field, used for a row whose LabelField is
	// null or empty. A conventional display column is often nullable — omni's
	// Users.name is "Display name" and unset for every account — and a picker
	// full of blank rows is unusable, so the label falls back rather than
	// rendering nothing. Empty when the related table offers no second candidate.
	LabelFallback string
	// OptionFilterField/OptionFilterValue restrict which related rows the picker
	// offers to those whose enum column equals a value — a Users table that holds
	// both people and service accounts offers only the people as an assignee.
	// Both empty offers every row.
	//
	// It is authored per column rather than inferred: which rows are eligible is a
	// product decision the schema can't answer (a plugin is a legitimate bug
	// owner but a nonsense assignee), and glimmer/garnish must not carry a
	// downstream schema's vocabulary. OptionFilterValue is the DSL enum value.
	OptionFilterField string
	OptionFilterValue string
	// FKField is the local foreign-key column the relation filters on (e.g.
	// "groupRoleId"). Kind=="relation" only. The funnel picks a related row but
	// filters by its id, so the generated binding pushes a `<FKField> _eq id`
	// predicate to the server and marks the column server-filtered — the picked
	// id must not be matched against the displayed name in memory.
	FKField string
}

// ColumnValues records where a column's value list (its ValueIcons, and the Choice editor's
// Options when it has one) came from. Design-time only: the designer reads it to say
// "from schema" or "confirmed from data on 2026-11-27" and to look for drift when the binding
// dialog opens; glimmer and the generated code never read it.
type ColumnValues struct {
	Source string // "schema" (an enum field's values) or "data" (distinct values the author confirmed)
	At     string // the confirm date as YYYY-MM-DD; empty for "schema"
	Rows   int    // "data": how many distinct values the scan returned (the list may be shorter after edits)
}

// DropdownKindFor reports the picker a bound value supports, from its option
// source: "transitions" for a workflow-state reference (only the legal moves out
// of the row's CURRENT state, which is a per-row list), "options" for any other
// enum or foreign key (one fixed list), "" for a plain column.
//
// The rule lives on the model because two surfaces ask it — a Tree's in-cell
// dropdown and a record scope's field — and a workflow-state column that was a
// transition picker in the table and a free choice of every state in the detail
// form would be two answers to one question. Recognising workflowStates by name
// is the convention omni's schema establishes; there is no flag on the column
// that says "this is a state machine".
func DropdownKindFor(fs *ColumnFilterSource) string {
	if fs == nil {
		return ""
	}
	if fs.Kind == "relation" && fs.Table == "workflowStates" {
		return "transitions"
	}
	if fs.Kind == "enum" || fs.Kind == "relation" {
		return "options"
	}
	return ""
}

// FuncSource marks a Dataset as fed by a Go function returning
// data.PagedSource[data.Row] rather than a server query. Recv is the receiver
// type the source method belongs to (e.g. "Variants") — empty for a package-
// level function; Name is the function/method name. When non-nil the Dataset's
// Op/Filter/Columns are ignored: the generated binding calls the function
// (recv.Name() or Name()) as the source instead of building a gqlsource. For a
// container target it stamps the authored item template (first child) through
// ItemBindings/ItemWires when either is declared; a function source with
// neither falls back to stamping each returned Row's Cells (the legacy
// go-built-cells form).
type FuncSource struct {
	Recv string // receiver type name; "" for a package-level function
	Name string // function/method name
}

// Dataset declares a named data query for a page. Datasets are defined as
// package-level vars in the page's .go file alongside the Build method;
// garnish reads them from the Go AST when the designer needs them.
//
// **invariant:** Name is non-empty and (Op is non-nil OR SourceFunc is non-nil)
// for any Dataset that drives a target; a query dataset's Op is passed to
// gqlsource.NewFromDataset, a function-source dataset's SourceFunc is called.
// **invariant:** when Aggregate is non-nil the Dataset is a value-sink
// (scalar) query; when nil it is a rows query.
type Dataset struct {
	Name      string         // identifier referenced from future bindings
	Op        gql.Operation  // the query Op; list queries implement gql.ListQuery
	Filter    map[string]Ref // filter keys → value source refs
	OrderBy   []OrderClause  // sort clauses
	Refresh   RefreshPolicy  // reload trigger
	Aggregate *Aggregate     // non-nil → scalar/value-sink query; nil → rows query

	// Columns is the per-column binding a rows query shows, in column order —
	// index-aligned with the bound Tree/Table/List columns. Each entry carries
	// the GraphQL field that column displays (and, in later phases, its filter
	// and cell type). Empty for a scalar (Aggregate) query, or a rows query
	// whose columns haven't been chosen yet (selects id only).
	Columns []ColumnBinding

	// Levels, when non-empty, makes this a chained-levels tree binding:
	// each depth queries its own table, scoped to the parent row (see
	// LevelBinding). The generated binding drives the Tree through
	// gqlsource.ChainFromLevels instead of NewFromDataset. Empty keeps the
	// flat single-table path. Only meaningful on a Tree target; the
	// Hierarchy step of the Configure-data wizard authors it, at most four
	// levels deep.
	Levels []LevelBinding

	// Target is the id of the widget this Dataset drives — a Tree/Table/List
	// or a container (widget-per-row stamping) for a rows query, a
	// Label/Badge for a scalar query. The Configure-data wizard keys a
	// widget's Dataset by Target; the binding runtime delivers results
	// there. Empty on hand-written datasets that wire their widget
	// separately.
	Target string

	// ItemBindings binds descendants of the target container's item template
	// (its first authored child) to row fields — the per-row mirror of
	// RecordBinding.Fields. Set for a rows dataset whose Target is a container
	// (query or function-backed source): the generated binding stamps one
	// template instance per row and each entry populates one widget inside the
	// instance from Row.Record. Tree/Table/List targets use Columns instead. A
	// binding may name a list-of-strings property (Options) fed from a column
	// whose value is a list.
	ItemBindings []RecordFieldBinding

	// ItemWires is the per-row behaviour twin of ItemBindings: each entry
	// subscribes one template descendant's signal inside every stamped
	// instance and calls a page method with that row's key/columns. The
	// container twin of a ColumnAction + cased RowAction wire — the
	// template carries the button, the dataset carries what its press
	// does. Only for container rows targets; the subscriptions install in
	// the item-template closure, where the instance (not the prototype)
	// exists to subscribe.
	ItemWires []ItemWire

	// SampleRows is a small snapshot of live rows the designer captured via
	// the binding wizard's "refresh samples" action. It is authored data:
	// baked into the binary as literals, committed with the page, and
	// hand-editable (e.g. to redact). The designer canvas and previews stamp
	// the item template from these rows; the runtime binding ignores them
	// and always queries the live source. Refreshed only on explicit user
	// action so saves stay deterministic.
	SampleRows []map[string]any

	// SourceFunc, when non-nil, marks this as a function-backed source: the
	// rows come from calling the named Go function (which returns
	// data.PagedSource[data.Row]) rather than a server query. For a container
	// target, a function source stamps the authored item template (first child)
	// through ItemBindings/ItemWires when it declares either; only a function
	// source with neither stamps each Row's Cells (the legacy go-built-cells
	// form). Op/Columns are unused in the template form. Set by the binding
	// wizard's "Function Call" source.
	SourceFunc *FuncSource

	// Create, when non-nil, authors an insert for a rows table: each
	// create-input field maps to a value source (a form widget or a constant),
	// the mirror of Filter for reads. The generated binding installs the
	// target's OnCreate to run the insert from these widgets and reload; a
	// Button's Clicked is wired to the target's Create() in the connection tab.
	Create *CreateSpec

	// StaticItems, when non-empty (and Op nil), makes this a static label list:
	// a shareable collection of strings baked into the binary rather than
	// queried. The generated binding constructs one data.NewStrings(...) from it
	// and calls SetSource on every widget in Targets — so N widgets that display
	// the same list observe one source instead of each owning a copy. This is
	// how the designer "promotes" a widget's literal option list to a shared,
	// named collection (extract-to-named-source).
	StaticItems []string

	// Targets lists the widget ids a StaticItems collection feeds (each gets a
	// SetSource call). It is the multi-consumer generalization of Target: a
	// query dataset drives one Target, a shared static list drives many. Unused
	// for a query dataset.
	Targets []string

	// Series, when non-nil, makes this a bucketed time-series query: a range,
	// a bucket width, one or more aggregates and optional grouping, answered
	// by the server's <series>Series field rather than a rows query. Charts
	// bind to it. Columns/ItemBindings are unused for a series dataset — a
	// chart maps frame columns to visual channels instead, which Chart
	// carries in its own layer spec.
	//
	// It lives on Dataset rather than in a parallel model so a chart binding
	// inherits the wizard, the filter refs, the refresh policy and the
	// serialization that already exist.
	Series *SeriesSpec

	// ChartLayers is the target chart's composition: which frame columns feed
	// which visual channel, through which mark and statistic. It is the
	// series-dataset counterpart of Columns — a chart maps columns to
	// channels where a table maps them to columns.
	ChartLayers []ChartLayer

	// Board, when non-nil, makes this a lane-grouped board query: rows
	// projected onto KanbanCards through the spec's slot mapping, grouped
	// by the lane-key field. Kanban targets bind to it. Columns/ItemBindings
	// are unused for a board dataset — a board maps fixed card slots, not
	// caller-authored columns.
	//
	// It lives on Dataset rather than in a parallel model so a board binding
	// inherits the wizard, the filter refs, the refresh policy and the
	// serialization that already exist.
	Board *BoardSpec

	// BoardLanes is the target board's lane set: the keys card values match
	// plus the titles and WIP caps the headers show. It is the board-dataset
	// counterpart of Columns — authored explicitly (derived from the
	// lane-key field's values, or hand-listed) rather than read from the
	// query, because lanes are states, not rows.
	BoardLanes []BoardLane

	// Timeline, when non-nil, makes this an event-feed query: rows
	// projected onto inputs.TimelineEvent through the spec's field
	// mapping, with the mark row picking each event's icon and tone from
	// the spec's value list. Timeline targets bind to it.
	// Columns/ItemBindings are unused for a timeline dataset — a timeline
	// maps fixed event slots, not caller-authored columns.
	//
	// It lives on Dataset rather than in a parallel model so a timeline
	// binding inherits the wizard, the filter refs, the refresh policy and
	// the serialization that already exist.
	Timeline *TimelineSpec

	// Edge, when non-nil, makes this a graph dataset: the Op's rows stamp
	// one node each (through ItemBindings, exactly like a container's rows),
	// and the edge source connects them. Graph targets bind to it.
	// Columns are unused for a graph dataset — a graph maps template
	// inputs, not caller-authored columns.
	Edge *EdgeSource

	// GraphLayout pins stamped nodes at author-captured world coordinates,
	// keyed by node key. Applied over the arranged layout: pinned nodes stay
	// put, new nodes take layered spots. Nil means arrange everything, every
	// refresh. Only meaningful beside Edge.
	GraphLayout map[string]NodePosition

	// GraphPins names the node-row numeric fields positions persist in —
	// omni-stored pins read from the rows on every refresh, winning over
	// GraphLayout per node. Nil keeps the designer-local map behavior.
	// Only meaningful beside Edge.
	GraphPins *GraphPinFields

	// UML, when non-nil, makes this a diagram dataset: the Op's rows become
	// classes through the spec's slot mapping, and the associations source
	// connects them with typed UML edges. Diagram targets bind to it.
	// Columns/ItemBindings are unused for a diagram dataset — a diagram maps
	// fixed class slots, not caller-authored columns or template widgets.
	UML *UMLSpec

	// UMLEdges carries the associations query for a diagram dataset: the
	// table plus the from/to/kind/label fields. Nil reads as classes
	// without associations.
	UMLEdges *UMLEdge

	// Schema, when non-nil, makes this a field-list dataset: the Op names the
	// table whose columns a condition-building widget compares against, and
	// the spec carries the chosen columns with their kinds and choice values.
	// No rows are read — the schema is metadata, emitted as a literal. See
	// SchemaSpec.
	Schema *SchemaSpec
}

// IsSchema reports whether ds supplies a widget's field list rather than rows.
func (d Dataset) IsSchema() bool { return d.Schema != nil }

// IsUML reports whether ds renders classes on a diagram. The wizard always
// authors UML; associations are optional beside it.
func (d Dataset) IsUML() bool { return d.UML != nil }

// IsGraph reports whether ds stamps graph nodes (its target is routed to
// the graph flow by widget type; see IsGraphTarget).
func (d Dataset) IsGraph() bool { return d.Edge != nil }

// IsBoard reports whether ds is a lane-grouped board query.
func (d Dataset) IsBoard() bool { return d.Board != nil }

// IsTimeline reports whether ds is an event-feed query.
func (d Dataset) IsTimeline() bool { return d.Timeline != nil }

// IsSeries reports whether ds is a bucketed time-series query.
func (d Dataset) IsSeries() bool { return d.Series != nil }

// IsStatic reports whether ds is a static label-list collection (StaticItems
// set, no query Op) — the shared-options shape whose binding is a
// data.NewStrings + per-target SetSource rather than a server source.
func (d Dataset) IsStatic() bool { return d.Op == nil && len(d.StaticItems) > 0 }

// Fields returns the per-column GraphQL field names in column order — the flat
// projection the rows query selects and the insert/update mutators key on. It
// replaces the former Display []string for code that needs the bare field list.
func (d Dataset) Fields() []string {
	out := make([]string, len(d.Columns))
	for i, c := range d.Columns {
		out[i] = c.Field
	}
	return out
}

// ItemFields returns the deduped item-binding column paths — the projection a
// container rows query selects. The mirror of RecordBinding.Columns for the
// widget-per-row path. Function args ride along: a func-bound field reads
// its args, never its (empty) Column.
func (d Dataset) ItemFields() []string {
	out := make([]string, 0, len(d.ItemBindings))
	seen := map[string]bool{}
	add := func(col string) {
		if col == "" || seen[col] {
			return
		}
		seen[col] = true
		out = append(out, col)
	}
	for _, b := range d.ItemBindings {
		if b.Func != nil {
			for _, a := range b.Func.Args {
				add(a)
			}
			continue
		}
		add(b.Column)
	}
	return out
}

// CreateSpec authors a rows table's insert: the create-input fields the form
// supplies, each mapped to a value source (widget value or constant). It is the
// write-path mirror of Dataset.Filter.
//
// **invariant:** every Ref in Fields is a Widget or Constant ref (a create
// operand is read once on submit, not subscribed like a filter operand).
type CreateSpec struct {
	Fields map[string]Ref // create-input field → value source
}
