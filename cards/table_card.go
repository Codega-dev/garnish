package cards

import (
	"fmt"
	"strconv"
	"strings"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/uml"
)

// FieldChangePart identifies which sub-field of a TableField changed.
type FieldChangePart int

const (
	// FieldChangeName fires when the row's name cell commits.
	FieldChangeName FieldChangePart = iota
	// FieldChangeType fires when the type cell commits.
	FieldChangeType
	// FieldChangeModifier fires when a schema-modifier cell (nullable,
	// unique, filter, sort, hidden, default) commits.
	FieldChangeModifier
)

// FieldChange is the payload broadcast on every per-row commit. Field is
// the row's full state after the change — subscribers get a copy, not a
// pointer.
type FieldChange struct {
	Index int
	Field models.TableField
	What  FieldChangePart
}

// FieldReorder is the payload broadcast when the user drags a field to a
// new row index.
type FieldReorder struct {
	From int
	To   int
}

// tableState is a value-copy of the card's current data returned by Table().
type tableState struct {
	NodeID string
	Name   string
	Fields []models.TableField
}

// TableCard is the editable UML widget for one data table. It owns its
// fields slice and broadcasts add / remove / reorder / per-cell change
// events via core.Publisher so the surrounding shell can mirror the edits
// into its persisted document without holding pointers into card state.
//
// The visual chrome is defined in table_card.glimmer.go (Build). The
// dynamic field grid is rebuilt in rebuild() on every structural mutation
// so the card's identity — and any subscriptions registered on it —
// survives each field add/remove/reorder.
//
// **invariant:** every published event carries a copy of the affected
// field (or a stable index); subscribers never receive a pointer into
// the card's internal slice and the slice's backing array may move
// freely after publication.
type TableCard struct {
	*core.BaseWidget

	// OnRequestDelete fires when the user clicks the header's delete
	// affordance. When nil the delete icon is hidden ("no dead controls").
	OnRequestDelete func()

	readOnly bool
	nodeID   string
	name     string
	fields   []models.TableField
	tooltip  string

	tree *inputs.Tree

	fieldSrc *inputs.SliceSource[tableFieldItem]

	// host is the stamped card host declared in table_card.glimmer.go
	// Build(); rebuild reseeds cardSrc so the binding stamps one card
	// per table version instead of hand-mounting card.Build().
	host    *inputs.Container
	cardSrc *tableCardSource

	nameChanged    core.Publisher[string]
	fieldAdded     core.Publisher[models.TableField]
	fieldChanged   core.Publisher[FieldChange]
	fieldRemoved   core.Publisher[int]
	fieldReordered core.Publisher[FieldReorder]
}

// NewTableCard constructs an editor for initial. Subscribe to change
// events before adding the card to a parent to observe the first edit.
func NewTableCard(initial models.Table) *TableCard {
	tc := &TableCard{
		BaseWidget: core.NewBaseWidget("uml_tablecard_" + initial.NodeID),
		nodeID:     initial.NodeID,
		name:       initial.Name,
		fields:     copyFields(initial.Fields),
		tooltip:    "Table",
	}
	tc.Build()
	tc.rebuild()
	return tc
}

func copyFields(in []models.TableField) []models.TableField {
	if len(in) == 0 {
		return nil
	}
	out := make([]models.TableField, len(in))
	copy(out, in)
	return out
}

// AnchorY implements glimmer's graphs.RowAnchorer so a UML edge
// whose FromAnchor/ToAnchor is this table's column name can
// attach at that column's row instead of the card's vertical
// midpoint. Two FKs from one table to the same parent (e.g.
// Tickets.owner_user_id and Tickets.assignee_id both → Users)
// then originate from distinct rows and the arrows stop
// overlapping.
//
// Returns Y in this widget's local coordinate space (the
// graph layer lays node widgets out at (0, 0, nw, nh)
// internally, then composites to screen — see
// graphs.Graph.layoutFrame). The graph adds the node's world
// Y on top.
//
// Returns false when the column doesn't exist on this table or
// when layout hasn't run yet (the inner Tree's Bounds are zero
// before first layout). The graph router degrades to midpoint
// attachment on false.
//
// Anchor IDs are matched verbatim against TableField.Name. The
// host's special-case ToAnchor of "id" lands on the implicit
// PK row when the card surfaces one; otherwise it falls back
// to midpoint, which is the right behaviour because synthesized
// id columns aren't rendered as data rows.
func (tc *TableCard) AnchorY(anchorID string) (int, bool) {
	if tc.tree == nil {
		return 0, false
	}
	idx := tc.tree.RowIndexByLabel(anchorID)
	if idx < 0 {
		return 0, false
	}
	rowY, ok := tc.tree.RowCenterY(idx)
	if !ok {
		return 0, false
	}
	// tree.RowCenterY already includes the tree's own Bounds().Y.
	// Both Bounds() are in the same node-local space (the frame
	// lays the card root out at (0,0)), so subtracting the
	// card's own Y zeros out any container offset above the tree
	// and leaves the answer as offset from the card's top-left.
	return rowY - tc.Bounds().Y, true
}

// Table returns the card's current data by value. Safe to mutate without
// affecting the card.
func (tc *TableCard) Table() tableState {
	return tableState{
		NodeID: tc.nodeID,
		Name:   tc.name,
		Fields: copyFields(tc.fields),
	}
}

// SetName updates the table's name without publishing.
func (tc *TableCard) SetName(name string) {
	if tc.name == name {
		return
	}
	tc.name = name
	tc.rebuild()
}

// SetOnRequestDelete installs the header-delete callback and rebuilds so
// the trailing × icon appears or disappears.
func (tc *TableCard) SetOnRequestDelete(fn func()) {
	tc.OnRequestDelete = fn
	tc.rebuild()
}

// SetReadOnly marks the card as host-managed and rebuilds.
func (tc *TableCard) SetReadOnly(v bool) {
	if tc.readOnly == v {
		return
	}
	tc.readOnly = v
	tc.rebuild()
}

// ReadOnly reports whether the card is in host-managed mode.
func (tc *TableCard) ReadOnly() bool { return tc.readOnly }

// AddField appends f, fires SubscribeFieldAdded, and rebuilds.
func (tc *TableCard) AddField(f models.TableField) int {
	tc.fields = append(tc.fields, f)
	idx := len(tc.fields) - 1
	tc.fieldAdded.Publish(f)
	tc.rebuild()
	return idx
}

// RemoveField drops the field at idx, fires SubscribeFieldRemoved, and rebuilds.
func (tc *TableCard) RemoveField(idx int) {
	if idx < 0 || idx >= len(tc.fields) {
		return
	}
	tc.fields = append(tc.fields[:idx], tc.fields[idx+1:]...)
	tc.fieldRemoved.Publish(idx)
	tc.rebuild()
}

// ReorderField moves the field at from to to, fires SubscribeFieldReordered,
// and rebuilds.
func (tc *TableCard) ReorderField(from, to int) {
	n := len(tc.fields)
	if from < 0 || from >= n || from == to {
		return
	}
	if to < 0 {
		to = 0
	}
	if to >= n {
		to = n - 1
	}
	moved := tc.fields[from]
	rest := append(tc.fields[:from:from], tc.fields[from+1:]...)
	tc.fields = append(rest[:to:to], append([]models.TableField{moved}, rest[to:]...)...)
	tc.fieldReordered.Publish(FieldReorder{From: from, To: to})
	tc.rebuild()
}

// SubscribeNameChanged registers fn to fire on every header-name commit.
func (tc *TableCard) SubscribeNameChanged(fn func(string)) func() {
	return tc.nameChanged.Subscribe(fn)
}

// SubscribeFieldAdded registers fn to fire after AddField inserts a row.
func (tc *TableCard) SubscribeFieldAdded(fn func(models.TableField)) func() {
	return tc.fieldAdded.Subscribe(fn)
}

// SubscribeFieldChanged registers fn to fire on every per-cell commit.
func (tc *TableCard) SubscribeFieldChanged(fn func(FieldChange)) func() {
	return tc.fieldChanged.Subscribe(fn)
}

// SubscribeFieldRemoved registers fn to fire after RemoveField drops a row.
func (tc *TableCard) SubscribeFieldRemoved(fn func(int)) func() {
	return tc.fieldRemoved.Subscribe(fn)
}

// SubscribeFieldReordered registers fn to fire after ReorderField moves a row.
func (tc *TableCard) SubscribeFieldReordered(fn func(FieldReorder)) func() {
	return tc.fieldReordered.Subscribe(fn)
}

// rebuild reseeds the stamped card host so the binding stamps one card
// for the current table version. Subscriptions registered on *TableCard
// survive each rebuild because they live on the card itself, not on the
// inner tree; the host declared in Build() owns the child list.
func (tc *TableCard) rebuild() {
	if tc.host == nil {
		h, ok := core.FindByID(tc, tc.ID()+"-host").(*inputs.Container)
		if !ok || h == nil {
			return
		}
		tc.host = h
	}
	if tc.cardSrc == nil {
		tc.cardSrc = &tableCardSource{}
		tc.cardSrc.reseed()
		tc.host.SetSource(tc.cardSrc, tc.cardItem)
		return
	}
	tc.cardSrc.reseed()
}

// cardItem is the card-host item template: one stamped instance per
// table version, built from the card's current state. The binding owns
// the child list, so this owns no composition.
func (tc *TableCard) cardItem() (core.Widget, func(data.Row)) {
	return tc.buildCard(), nil
}

// buildCard returns the card chrome for the current table state and
// records its field grid for AnchorY. Pure construction — the stamped
// host mounts the result.
func (tc *TableCard) buildCard() core.Widget {
	tc.tree = tc.buildFieldTree()

	card := uml.Card{
		NodeID:   tc.nodeID,
		Header:   tc.name,
		IconName: theme.IconTableRows,
		Tooltip:  tc.tooltip,
		Sections: []uml.Section{
			{Title: "fields", Rows: []core.Widget{tc.tree}},
		},
	}
	if tc.readOnly {
		card.Badge = "Required"
		card.Tooltip = "Required by the host — managed automatically, cannot be deleted from the UI."
	} else {
		card.SubscribeHeaderCommit(func(s string) {
			tc.name = s
			tc.nameChanged.Publish(s)
		})
		if tc.OnRequestDelete != nil {
			card.Deletable = true
			card.SubscribeDeleted(tc.OnRequestDelete)
		}
	}
	return card.Build()
}

// tableCardItem is one stamped card-host row: a single table version
// tracked by a stable key so reseeds replace the card wholesale.
type tableCardItem struct {
	key data.Key
}

// tableCardSource is the synchronous in-memory source behind the
// stamped card host: every structural mutation reseeds it with a fresh
// key and it publishes Reload, so the binding stamps one card for the
// current table version.
type tableCardSource struct {
	items   []tableCardItem
	changes core.Publisher[data.Change[data.Row]]
	seq     int
}

// Changes is the broadcast point the binding subscribes to.
func (s *tableCardSource) Changes() *core.Publisher[data.Change[data.Row]] {
	return &s.changes
}

// Page windows the single-level list and invokes done synchronously,
// so a bound host populates during layout with no pump. Total is the
// full row count.
func (s *tableCardSource) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	if done == nil {
		return
	}
	total := len(s.items)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	rows := make([]data.Row, 0, end-offset)
	for _, it := range s.items[offset:end] {
		rows = append(rows, data.Row{Key: it.key, Label: "card"})
	}
	done(data.Page[data.Row]{Items: rows, Total: total}, nil)
}

// reseed replaces the item with a fresh key and reloads the binding:
// the host stamps one card for the current table version.
func (s *tableCardSource) reseed() {
	s.seq++
	s.items = []tableCardItem{{key: data.Key(fmt.Sprintf("tablecard-%d", s.seq))}}
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
}

// fieldGridColumns is the field grid's columns; a non-empty Values makes
// the column an enum (the DSL's rule).
func fieldGridColumns(readOnly bool, typeOptions []string) []inputs.TreeColumn {
	text := inputs.CellEditor{Kind: inputs.EditText}
	choice := inputs.CellEditor{Kind: inputs.EditChoice, Options: typeOptions}
	boolean := inputs.CellEditor{Kind: inputs.EditBool}
	if readOnly {
		text = inputs.CellEditor{}
		choice = inputs.CellEditor{}
		boolean = inputs.CellEditor{}
	}
	return []inputs.TreeColumn{
		{Title: "Name", Sizing: inputs.ColumnContent, MinWidth: 64, Resizable: true, Field: "name", Editor: text},
		{Title: "Type", Sizing: inputs.ColumnContent, MinWidth: 64, Resizable: true, Field: "type", Editor: choice},
		{Title: "Values", Sizing: inputs.ColumnContent, MinWidth: 64, Resizable: true, Field: "enumValues", Editor: text},
		{Title: "Null", Sizing: inputs.ColumnFixed, Width: 32, Field: "nullable", Editor: boolean},
		{Title: "Uniq", Sizing: inputs.ColumnFixed, Width: 32, Field: "unique", Editor: boolean},
		{Title: "Filter", Sizing: inputs.ColumnFixed, Width: 36, Field: "filter", Editor: boolean},
		{Title: "Sort", Sizing: inputs.ColumnFixed, Width: 32, Field: "sort", Editor: boolean},
		{Title: "Hide", Sizing: inputs.ColumnFixed, Width: 32, Field: "hidden", Editor: boolean},
		{Title: "Default", Sizing: inputs.ColumnContent, MinWidth: 64, Resizable: true, Field: "default", Editor: text},
	}
}

// tableFieldItem is one row of the field grid: f<i> for tc.fields[i], id
// for the synthetic primary key (locked).
type tableFieldItem struct {
	key    inputs.RowKey
	field  models.TableField
	locked bool
}

// tableFieldRow builds the Tree row for one grid item.
func tableFieldRow(it tableFieldItem) inputs.Row {
	f := it.field
	return inputs.Row{
		Key:      it.key,
		Label:    f.Name,
		Disabled: it.locked,
		NoDelete: it.locked,
		Record: map[string]any{
			"name":       f.Name,
			"type":       f.Type,
			"enumValues": strings.Join(f.EnumValues, ", "),
			"nullable":   f.Nullable,
			"unique":     f.Unique,
			"filter":     f.Filter,
			"sort":       f.Sort,
			"hidden":     f.Hidden,
			"default":    f.Default,
		},
	}
}

// fieldItems returns one row per field after the locked id row.
func (tc *TableCard) fieldItems() []tableFieldItem {
	items := []tableFieldItem{{
		key:    "id",
		field:  models.TableField{Name: "id", Type: "uuid.UUID", Unique: true, Default: "(auto)"},
		locked: true,
	}}
	for i := range tc.fields {
		items = append(items, tableFieldItem{key: inputs.RowKey(fmt.Sprintf("f%d", i)), field: tc.fields[i]})
	}
	return items
}

// fieldIndex parses f<i> (false for id and anything else).
func fieldIndex(key inputs.RowKey) (int, bool) {
	s, ok := strings.CutPrefix(string(key), "f")
	if !ok {
		return 0, false
	}
	i, err := strconv.Atoi(s)
	if err != nil || i < 0 {
		return 0, false
	}
	return i, true
}

// tableFieldWriter commits the grid's cell edits into tc.fields and
// publishes FieldChange; the locked id row refuses every edit.
//
// **invariant:** every accepted edit publishes exactly one FieldChange and
// republishes the row; a refused edit republishes the stored row so the
// cell shows it again.
type tableFieldWriter struct {
	tc *TableCard
}

// UpdateField commits one cell edit identified by the column's Field key.
func (w tableFieldWriter) UpdateField(node *inputs.TreeNode, field, text string) {
	key := w.tc.tree.RowKeyOf(node)
	i, ok := fieldIndex(key)
	if !ok || i >= len(w.tc.fields) {
		w.tc.fieldSrc.Reload()
		return
	}
	cp := w.tc.fields[i]
	if field == "enumValues" {
		cp.EnumValues = ParseEnumList(text)
	} else {
		if err := models.TableFieldSetField(&cp, field, text); err != nil {
			w.tc.fieldSrc.Reload()
			return
		}
		if field == "type" {
			cp.EnumValues = nil
		}
	}
	var what FieldChangePart
	switch field {
	case "name":
		what = FieldChangeName
	case "type", "enumValues":
		what = FieldChangeType
	default:
		what = FieldChangeModifier
	}
	w.tc.applyFieldEdit(i, what, func(f *models.TableField) { *f = cp })
	w.tc.fieldSrc.Update(key, tableFieldItem{key: key, field: w.tc.fields[i]})
}

// UpdateCell is a no-op (every column declares a Field, so the Tree always
// calls UpdateField).
func (w tableFieldWriter) UpdateCell(node *inputs.TreeNode, col int, text string) {}

// DeleteRow removes the field behind a deletable row.
func (w tableFieldWriter) DeleteRow(node *inputs.TreeNode) {
	i, ok := fieldIndex(w.tc.tree.RowKeyOf(node))
	if !ok {
		return
	}
	w.tc.RemoveField(i)
}

// InsertRow refuses direct inserts (the Add row goes through
// SubscribeAddRow, as today).
func (w tableFieldWriter) InsertRow(cells []string, done func(bool)) {
	if done != nil {
		done(false)
	}
}

// buildFieldTree builds the grid: one row per field after the locked id
// row; edits go through the column editors and tableFieldWriter.
func (tc *TableCard) buildFieldTree() *inputs.Tree {
	tree := inputs.NewTree("uml_" + tc.nodeID + "_fields")
	tree.SetColumns(fieldGridColumns(tc.readOnly, fieldTypeOptions(tc.fields)))
	tree.SuppressHierarchy = true
	tree.HideRoot = true
	tree.CellPad = theme.Active().Tokens.Space(1)
	tree.SetStretch(1, 0)
	tc.tree = tree
	tc.fieldSrc = &inputs.SliceSource[tableFieldItem]{
		Items: tc.fieldItems(),
		Key:   func(it tableFieldItem) inputs.RowKey { return it.key },
		Row:   tableFieldRow,
	}
	if !tc.readOnly {
		tree.Deletable = true
		tree.Mutator = tableFieldWriter{tc: tc}
		tree.SubscribeAddRow(func() {
			tc.AddField(models.TableField{Name: "field", Type: KnownGoTypes[0]})
		})
	}
	tree.SetSource(tc.fieldSrc)
	return tree
}

func (tc *TableCard) applyFieldEdit(i int, what FieldChangePart, mut func(*models.TableField)) {
	if i < 0 || i >= len(tc.fields) {
		return
	}
	mut(&tc.fields[i])
	tc.fieldChanged.Publish(FieldChange{Index: i, Field: tc.fields[i], What: what})
}
