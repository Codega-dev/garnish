package models

import (
	"strings"

	"example.com/garnish/app/server/gql"
)

// RecordBinding scopes a container widget to a single row of a table — the
// "record form" pattern. Op names the table; Key resolves the row's id (from a
// master widget's selection, a page context value, or a constant); and Fields
// binds child widgets to the record's columns. It is the single-row sibling of
// Dataset: a Dataset drives a rows widget from a filtered list query, while a
// RecordBinding drives a container's child fields from one fetched row.
//
// The record scope is any container, not just a dialog — a card, panel, or
// dialog all host one. glimmer widgets stay unaware of records: the scope and
// its field wiring live entirely in garnish's binding layer.
//
// **invariant:** Target is the scope container's widget id, and Op is non-nil
// for any RecordBinding handed to the binding runtime.
// **invariant:** every RecordFieldBinding.Target is the scope container
// itself or a descendant of Target — the field widget lives inside the
// scope container, or IS the scope container (a scope feeding its own
// properties, e.g. a record-scoped Accordion titled by its row).
type RecordBinding struct {
	Op      gql.Operation        // the table Op; list queries implement gql.ListQuery
	Key     Ref                  // resolves the record id (Widget / Context / Constant)
	Fields  []RecordFieldBinding // child widget ↔ column bindings
	Target  string               // the scope container's widget id
	Refresh RefreshPolicy        // when to re-fetch (default: on mount)
}

// RecordFieldBinding binds one child widget to a column of the scope's record.
// The fetched value populates the widget through its catalog BindInput
// (reflection-free). A field the person can change writes back: the binding
// listens for the widget's change and commits that one field through the
// record source's Update, and the row's `_access` sets the widget's access
// (write when its write field is writable, read otherwise; a field with no
// write field is always read). A change the binding itself caused by
// applying a row writes nothing, and a refused write re-applies the stored
// row so the input shows the old value again.
type RecordFieldBinding struct {
	Target string // the field widget's id (the scope container or a descendant)
	Column string // the record column path this widget shows (e.g. "title")

	// Field, when non-empty, names the catalog FieldSpec the column feeds
	// (e.g. "Title", "IconName") instead of the target type's primary
	// input. The named property must sit in the type's Fields (data) list
	// — variants pin features and style, bindings feed fields. Empty is
	// legacy: the primary input, exactly today's behavior.
	Field string

	// TabIndex is the rail index of the tab whose badge this binding
	// feeds. It is read only when Field is "TabBadgeCount" (the target is
	// a TabView and the value feeds SetTabBadgeCount(TabIndex, n)); every
	// other binding leaves it 0 and ignores it.
	TabIndex int

	// Func, when non-nil, replaces Column as the value source: the named
	// registry function is applied to its arg columns and the result
	// populates the widget. Column must then be empty — a field has one
	// value source, and the projection carries the args instead. See
	// FuncCall; the container item-template twin reads identically, so one
	// registry serves record fields, item fields, and (via ColumnBinding)
	// tree cells alike.
	Func *FuncCall

	// Options, on a field bound to a FOREIGN-KEY column, says where that
	// field's choices come from: the related table, and the field each of its
	// rows is labelled by. The field then holds the id and shows the name — a
	// ComboBox on "assigneeId" reads "Ada" and commits the uuid.
	//
	// Without it such a field has an id and no list to resolve it against, so it
	// renders empty — a control that looks broken rather than unbound. Nil for a
	// plain column, and for a relationship PATH ("assignee.name"), which already
	// carries the name and needs no list.
	//
	// It is the record-field twin of ColumnBinding.FilterSource and shares its
	// type, because it is the same question — "which rows does this key point
	// at, and what are they called" — asked by a cell instead of a form field.
	Options *ColumnFilterSource

	// Display is the column path the field READS AS when its own value can't be
	// found in the option list. It exists for the transition picker: a workflow
	// state's legal moves never include the state it is already in, so a field
	// bound to "stateId" holds a value no option matches, and a control that
	// renders its selection would show nothing on every row.
	//
	// "state.name" — the row's current state, shown while the list offers what
	// it can become. The Tree's in-cell twin carries the same pair
	// (CellDropdown.Value + .Display). Empty for a field whose value IS in its
	// list, which is every other kind.
	Display string

	// Format says how the column's value becomes the text the field is given.
	// Empty is the default — coerce the scalar and set it — which is right for
	// a name or a count and wrong for a column holding structured data: a JSON
	// object coerces through Go's %v and lands in the widget as
	// `map[a:1 b:2]`, which is not a document, not editable, and not readable.
	//
	// "fence:<kind>" wraps the value in a fenced block of that kind, so an
	// editor bound to the column renders it through the embed registered for
	// that fence (editors.RegisterFenceEmbed) instead of printing it. The
	// column is then displayed by a widget rather than as text, and which
	// widget is a property of the DATA, declared here, not of the page.
	//
	// This is the record-field twin of a Tree column's CellType: both answer
	// "how is this value shown", one for a form field and one for a cell.
	Format string
}

// FuncCall names a pure function applied to row columns to produce a bound
// value — the formatted title from several columns, the state label from an
// id. Registry names resolve through datasetio (which owns the registry);
// the model carries only what persists: the name plus the arg column paths
// in order. Args ride the query projection exactly like bound columns, so a
// function never reads a column the query didn't fetch.
type FuncCall struct {
	Func string   // registry name, e.g. "configCardTitle"
	Args []string // record column paths, in function-arg order
}

// FenceKind returns the fence info string Format names, or "" when the field
// has no fence format.
func (f RecordFieldBinding) FenceKind() string {
	const prefix = "fence:"
	if strings.HasPrefix(f.Format, prefix) {
		return strings.TrimSpace(strings.TrimPrefix(f.Format, prefix))
	}
	return ""
}

// QueryField returns the table's list query field (e.g. "tickets") when Op is a
// list query, or "" otherwise. The single-row source derives "<field>ByID".
func (rb RecordBinding) QueryField() string {
	if lq, ok := rb.Op.(gql.ListQuery); ok {
		return lq.QueryField()
	}
	return ""
}

// Columns returns the record column paths the fields bind to — the projection
// the single-row query selects.
func (rb RecordBinding) Columns() []string {
	out := make([]string, 0, len(rb.Fields))
	seen := map[string]bool{}
	for _, f := range rb.Fields {
		if f.Column == "" || seen[f.Column] {
			continue
		}
		seen[f.Column] = true
		out = append(out, f.Column)
	}
	return out
}
