package pages

// Server-bound Table column edits from the design surface.
//
// People start mini databases in spreadsheets because adding a column is one
// click. omni's schema is data and hot-reloads, garnish already reads the
// live DSL into its column pickers, and the Tree already has an add-column
// header affordance. This file is the one click: a server-bound Table in the
// designer can add a column, rename one, delete one from the server, or
// create a server table — through plan and apply with the same preview and
// destructive gate the UML page uses (copied from uml.applySchema, not
// shared with it: the UML page keeps its own model-re-emit patching, while
// every edit here is textual through schemapatch so untouched bytes survive).
//
// This stays a table, not a spreadsheet: every column is typed, the row has
// a key, and the Table remains a view over a paged source. The three column
// actions appear only when the Table's Dataset is a server table whose block
// lives in a fragment the caller may alter (GET /schema/fragments,
// canAlter). On a core or plugin table, or without a data token, nothing is
// shown: no dead controls.
//
// The schema half of an edit is not undoable; the widget half is, through
// the existing commit. The confirm dialog says so for destructive steps.

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/models"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/server/schemaadmin"
	"example.com/garnish/app/server/schemapatch"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// ---- fragment resolution -------------------------------------------------

// fragTable is one queryable table's place in the fragment listing: the
// fragment whose DSL declares it, the DSL table name, and whether the caller
// may alter that fragment.
type fragTable struct {
	fragment string
	dslName  string
	canAlter bool
	dsl      string // the fragment's text, for FieldNames lookups
}

// schemaFragmentIndex maps every query field (lowerFirst DSL table name) to
// its owning fragment. A table the listing never declares maps nowhere —
// core tables the server owns outside fragments read as unalterable.
func (d *Designer) schemaFragmentIndex() map[string]fragTable {
	out := map[string]fragTable{}
	for _, frag := range d.schemaFragments() {
		for _, name := range schemapatch.Tables(frag.DSL) {
			q := lowerFirst(name)
			if _, taken := out[q]; taken {
				continue // a collision the server would also refuse — first wins
			}
			out[q] = fragTable{fragment: frag.Name, dslName: name, canAlter: frag.CanAlter, dsl: frag.DSL}
		}
	}
	return out
}

// schemaFragments returns the server's fragment listing (text plus
// per-caller alterability), cached until the schema caches are invalidated.
// Empty (offline, no token, any failure) reads as "no alterable table" —
// never a dead control.
func (d *Designer) schemaFragments() []schemaadmin.FragmentInfo {
	if d.schemaFragDone {
		return d.schemaFragCache
	}
	d.schemaFragDone = true
	cfg := appsettings.Load()
	if strings.TrimSpace(cfg.DataToken()) == "" {
		return nil
	}
	client, err := schemaadmin.New(cfg.ServerURL, cfg.DataToken())
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	frags, err := client.Fragments(ctx)
	if err != nil {
		return nil
	}
	d.schemaFragCache = frags
	return frags
}

// alterableFragment reports the fragment a server table lives in when the
// caller may alter it: a data token is set, the table's block sits in a
// fragment the listing marks canAlter, and core/plugin tables never qualify.
func (d *Designer) alterableFragment(table string) (fragTable, bool) {
	if table == "" {
		return fragTable{}, false
	}
	ft, ok := d.schemaFragmentIndex()[table]
	if !ok || !ft.canAlter {
		return fragTable{}, false
	}
	return ft, true
}

// anyAlterableFragment reports whether any fragment is alterable — the gate
// for the Source step's "New server table" action.
func (d *Designer) anyAlterableFragment() bool {
	for _, frag := range d.schemaFragments() {
		if frag.CanAlter {
			return true
		}
	}
	return false
}

// alterableFragmentNames lists every alterable fragment's name, sorted. The
// new-table action patches the first: deterministic, so the author can find
// the table again.
func (d *Designer) alterableFragmentNames() []string {
	var out []string
	for _, frag := range d.schemaFragments() {
		if frag.CanAlter {
			out = append(out, frag.Name)
		}
	}
	sort.Strings(out)
	return out
}

// referenceTableOptions lists the tables a reference column may point at:
// the tables of fragment plus the core tables, as query fields, sorted. A
// reference out of this set would join across an undeclared boundary, so the
// picker never offers it.
func (d *Designer) referenceTableOptions(fragment string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(dsl string) {
		for _, name := range schemapatch.Tables(dsl) {
			if q := lowerFirst(name); !seen[q] {
				seen[q] = true
				out = append(out, q)
			}
		}
	}
	for _, frag := range d.schemaFragments() {
		if frag.Name == fragment || frag.Kind == "core" {
			add(frag.DSL)
		}
	}
	sort.Strings(out)
	return out
}

// ---- the flow ------------------------------------------------------------

// schemaPatchOp is one server edit: the fragment it touches, the textual
// patch, and what the GUI does after a successful apply.
type schemaPatchOp struct {
	fragment string // fragment to patch
	query    string // list query field, for gqlsource invalidation
	table    string // DSL table name, for status messages
	patch    func(dsl string) (string, error)
	// confirmAlways shows the plan-steps confirm even for a clean plan
	// (the delete path: dropping a column always deserves a second look).
	confirmAlways bool
	confirmTitle  string
	// afterApply rewrites the document's widget half (bindings, authored
	// columns, filter keys). It reports whether it changed anything; nil
	// means there is no widget half (the new-table action).
	afterApply func(doc *models.Document) bool
	undoLabel  string
	// wizard, when non-nil, rebuilds after the apply so its column list
	// reads the fresh schema. refreshTables additionally reseeds the Source
	// step's table picker (the new-table action).
	wizard        *ConfigureBinding
	refreshTables bool
}

// applySchemaPatch runs one server edit: fetch the fragment text, patch it,
// plan it in the fragment, then no-op (wire the widget side and report),
// destructive-confirm, or apply. On success it invalidates the designer's
// two schema caches and the gqlsource schema cache for the query, then
// updates the Dataset and the widget in one undoable commit.
func (d *Designer) applySchemaPatch(op schemaPatchOp) {
	client, ok := d.schemaAdminClient()
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	topic := "schema:" + op.table
	base, err := client.FragmentDSL(ctx, op.fragment)
	if err != nil {
		d.statusChanged.Publish(notify.Note{Topic: topic, Kind: notify.Error, Text: "Schema edit failed: " + err.Error()})
		return
	}
	patched, err := op.patch(base)
	if err != nil {
		d.statusChanged.Publish(notify.Note{Topic: topic, Kind: notify.Error, Text: "Schema edit failed: " + err.Error()})
		return
	}
	plan, err := client.PlanInFragment(ctx, patched, op.fragment)
	if err != nil {
		d.statusChanged.Publish(notify.Note{Topic: topic, Kind: notify.Error, Text: "Schema preview failed: " + err.Error()})
		return
	}
	if plan.NoOp {
		// The server already serves the patched shape — still wire the
		// widget side so the Table catches up, and refresh the caches in
		// case they predate the server change.
		d.invalidateSchemaCaches()
		d.invalidateQuerySchema(op.query)
		d.commitSchemaWidgetEdit(op)
		d.statusChanged.Publish(notify.Note{Topic: topic, Kind: notify.Info, Text: "No changes — the server schema already matches."})
		return
	}
	proceed := func(allowDestructive bool) { d.doApplySchemaPatch(client, op, patched, allowDestructive) }
	if plan.Destructive || op.confirmAlways {
		title := op.confirmTitle
		if title == "" {
			title = "Destructive change"
		}
		label := "Apply anyway"
		if !plan.Destructive {
			label = "Delete column"
		}
		msg := "Planned steps:\n" + stepList(plan.Steps) + "\n\nThe schema change itself can't be undone."
		d.confirmSchemaDialog(title, msg, label, func() { proceed(plan.Destructive) })
		return
	}
	proceed(false)
}

// doApplySchemaPatch runs /schema/apply for an already-planned patch and,
// on success, invalidates the caches and commits the widget half.
// allowDestructive is true only after the caller confirmed the steps.
func (d *Designer) doApplySchemaPatch(client *schemaadmin.Client, op schemaPatchOp, patched string, allowDestructive bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	topic := "schema:" + op.table
	res, err := client.ApplyInFragment(ctx, patched, op.fragment, allowDestructive)
	if err != nil {
		d.statusChanged.Publish(notify.Note{Topic: topic, Kind: notify.Error, Text: "Apply failed: " + err.Error()})
		return
	}
	d.invalidateSchemaCaches()
	d.invalidateQuerySchema(op.query)
	d.commitSchemaWidgetEdit(op)
	msg, _ := applyMessage(res)
	d.statusChanged.Publish(notify.Note{Topic: topic, Kind: notify.Success, Text: msg})
}

// invalidateQuerySchema drops the gqlsource introspection for one list query
// so the next SupportsRule relearns the altered shape.
func (d *Designer) invalidateQuerySchema(query string) {
	if query == "" {
		return
	}
	cfg := appsettings.Load()
	gqlsource.InvalidateSchema(cfg.ServerURL, query)
}

// commitSchemaWidgetEdit runs the op's document rewrite in one undoable
// step, then re-stamps the canvas and rebuilds the wizard (if any) over the
// fresh schema. The schema half is already applied and is not undoable; the
// widget half is, through this commit.
func (d *Designer) commitSchemaWidgetEdit(op schemaPatchOp) {
	if d.canvas == nil || d.canvas.Doc() == nil {
		return
	}
	doc := d.canvas.Doc()
	if op.afterApply != nil {
		pre := doc.Clone()
		if !op.afterApply(doc) {
			return // nothing changed — no undo entry, no re-stamp
		}
		d.canvas.RecordSnapshot(pre, op.undoLabel)
		d.canvas.FireMutate()
		d.canvas.Reset(doc)
		d.ensureSchemaColumnHooks()
	}
	if op.wizard != nil {
		if op.refreshTables {
			op.wizard.refreshSourceTables(d)
		}
		op.wizard.Rebuild()
	}
}

// schemaAdminClient builds the schema-admin client from app settings,
// reporting a config problem through a shell toast. ok=false means the
// caller should bail.
func (d *Designer) schemaAdminClient() (*schemaadmin.Client, bool) {
	cfg := appsettings.Load()
	if strings.TrimSpace(cfg.DataToken()) == "" {
		d.statusChanged.Publish(notify.Note{Topic: "schema", Kind: notify.Warning, Text: "Schema edits need a data token — set one in Settings."})
		return nil, false
	}
	client, err := schemaadmin.New(cfg.ServerURL, cfg.DataToken())
	if err != nil {
		d.statusChanged.Publish(notify.Note{Topic: "schema", Kind: notify.Error, Text: "Invalid server URL: " + err.Error()})
		return nil, false
	}
	return client, true
}

// confirmSchemaDialog pops a modal confirmation over the designer; the
// confirm button lists the planned steps behind it. Mirrors the UML page's
// dialog (same M3 Error-tint convention) so a destructive action is hard to
// misclick in either place.
func (d *Designer) confirmSchemaDialog(title, message, confirmLabel string, onConfirm func()) {
	dlg := dialogs.NewDialog("schema-confirm")
	dlg.Title = title
	body := inputs.NewLabel("schema-confirm-msg", message)
	body.Wrap = true
	body.SetSelectable(true)
	body.SetMinSize(360, 0)
	dlg.SetContent(body)

	st := d.schemaHooks()
	st.confirmDlg = dlg
	closeFn := func() {
		dlg.Close()
		st.confirmDlg = nil
	}
	cancel := inputs.NewButton("schema-confirm-cancel", "Cancel")
	cancel.SetVariant(theme.ButtonText)
	cancel.SubscribeClicked(func() { closeFn() })

	confirm := inputs.NewButton("schema-confirm-ok", confirmLabel)
	errFG := theme.Active().Tokens.Error
	confirm.NormalStyle = &render.Style{TextColor: &errFG}
	confirm.SetVariant(theme.ButtonText)
	confirm.SubscribeClicked(func() {
		closeFn()
		onConfirm()
	})
	dlg.AddAction(cancel)
	dlg.AddAction(confirm)
	dlg.SetParent(d)
	w, h := pickerBounds(d)
	dlg.Show(w, h)
}

// ---- the three column actions --------------------------------------------

// dslBaseFromFieldLine reads the type token off a ColumnSchemaForm field line
// ("  priority  int  default(3)" → "int"). The line is the DSL the form
// authors, so its second whitespace-separated token is the column's base type;
// an enum's "enum(...)" or a reference's "uuid" simply never matches "int" or
// "decimal" downstream.
func dslBaseFromFieldLine(line string) string {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return ""
	}
	return fields[1]
}

// addSchemaColumn validates the column form and patches the fragment, then
// appends the ColumnBinding and the widget column in one undoable commit:
// the display widget follows the Display step's default for the type.
func (d *Designer) addSchemaColumn(nodeID string, form *cards.ColumnSchemaForm) {
	doc := d.canvas.Doc()
	if doc == nil {
		return
	}
	node := doc.FindByID(nodeID)
	ds := datasetForTarget(doc, nodeID)
	if node == nil || ds == nil {
		d.statusChanged.Publish(notify.Note{Topic: "schema", Kind: notify.Error, Text: "Schema edit failed: the widget has no dataset."})
		return
	}
	table := dataSourceField(doc, nodeID)
	ft, ok := d.alterableFragment(table)
	if !ok {
		d.statusChanged.Publish(notify.Note{Topic: "schema:" + table, Kind: notify.Error, Text: "Schema edit failed: this table is not alterable here."})
		return
	}
	line, err := form.FieldLine()
	if err != nil {
		d.statusChanged.Publish(notify.Note{Topic: "schema:" + table, Kind: notify.Error, Text: "Schema edit failed: " + err.Error()})
		return
	}
	gql := form.GraphQLField()
	base := dslBaseFromFieldLine(line)
	d.applySchemaPatch(schemaPatchOp{
		fragment: ft.fragment,
		query:    table,
		table:    ft.dslName,
		patch:    func(dsl string) (string, error) { return schemapatch.AddField(dsl, ft.dslName, line) },
		afterApply: func(doc *models.Document) bool {
			return appendSchemaColumn(doc, nodeID, table, gql, base, d.schemaFilterSource(table, gql))
		},
		undoLabel: "Add column",
	})
}

// appendSchemaColumn appends a ColumnBinding and grows the authored Columns
// prop to cover it, seeding the humanised header and — for an enum or
// foreign key — the value source plus the Display step's default cell
// (Dropdown), exactly like the wizard's add path. base is the new column's DSL
// base type; an "int" or "decimal" column is also seeded with ValueKind
// "number" so the table right-aligns it.
func appendSchemaColumn(doc *models.Document, nodeID, table, gql, base string, fs *models.ColumnFilterSource) bool {
	ds := datasetForTarget(doc, nodeID)
	node := doc.FindByID(nodeID)
	if ds == nil || node == nil || gql == "" {
		return false
	}
	for _, c := range ds.Columns {
		if c.Field == gql {
			return false
		}
	}
	binding := models.ColumnBinding{Field: gql, FilterSource: fs}
	if kind := models.DropdownKindFor(fs); kind != "" {
		binding.Dropdown = kind
	}
	ds.Columns = append(ds.Columns, binding)
	maps := colMaps(node)
	entry := map[string]interface{}{"Title": humanizeField(gql)}
	if binding.Dropdown != "" {
		entry["CellType"] = "Dropdown"
	}
	seedNumericValueKind(entry, base)
	maps = append(maps, entry)
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	node.Props["Columns"] = maps
	return true
}

// renameSchemaColumnFromHeader commits a header-title edit on an alterable
// table: the title through the one normaliser, patched into the fragment
// with a column-rename directive (a pure rename plans as one
// non-destructive op). A title that normalises onto the current identifier
// only relabels the header — no schema op per keystroke or per case tweak.
func (d *Designer) renameSchemaColumnFromHeader(nodeID string, col int, newTitle string) {
	doc := d.canvas.Doc()
	if doc == nil {
		return
	}
	ds := datasetForTarget(doc, nodeID)
	if ds == nil || col < 0 || col >= len(ds.Columns) {
		return
	}
	table := dataSourceField(doc, nodeID)
	ft, ok := d.alterableFragment(table)
	if !ok {
		d.statusChanged.Publish(notify.Note{Topic: "schema:" + table, Kind: notify.Error, Text: "Schema edit failed: this table is not alterable here."})
		return
	}
	oldField := ds.Columns[col].Field
	if oldField == "" {
		// An unbound (action) column carries no schema — relabel it in place.
		d.relabelColumn(nodeID, col, newTitle, "Rename column")
		return
	}
	oldDSL, ok := dslNameForField(ft, oldField)
	if !ok {
		d.statusChanged.Publish(notify.Note{Topic: "schema:" + table, Kind: notify.Error, Text: "Schema edit failed: the server no longer has this column — drop it and re-add it."})
		return
	}
	newDSL := schemapatch.ColumnIdent(newTitle)
	if newDSL == "" {
		d.statusChanged.Publish(notify.Note{Topic: "schema:" + table, Kind: notify.Error, Text: "Schema edit failed: the title holds no usable column name."})
		return
	}
	if newDSL == oldDSL {
		d.relabelColumn(nodeID, col, newTitle, "Rename column")
		return
	}
	newGQL := camelGQL(newDSL)
	d.applySchemaPatch(schemaPatchOp{
		fragment: ft.fragment,
		query:    table,
		table:    ft.dslName,
		patch:    func(dsl string) (string, error) { return schemapatch.RenameField(dsl, ft.dslName, oldDSL, newDSL) },
		afterApply: func(doc *models.Document) bool {
			return renameSchemaBinding(doc, nodeID, col, oldField, newGQL, newTitle)
		},
		undoLabel: "Rename column",
	})
}

// dslNameForField resolves a binding's camelCase field back to the DSL
// column name the patch functions need, by matching through the fragment's
// own block. It reports false when the server no longer declares the field
// — the drift a rename elsewhere (or a delete) leaves behind.
func dslNameForField(ft fragTable, field string) (string, bool) {
	fields, err := schemapatch.FieldNames(ft.dsl, ft.dslName)
	if err != nil {
		return "", false
	}
	for _, fn := range fields {
		if camelGQL(fn) == field {
			return fn, true
		}
	}
	return "", false
}

// renameSchemaBinding rewrites one binding to its new field: the column's
// own binding and title, the foreign-key fixup, every other column reading
// through the old head, and the filter/order keys naming it.
func renameSchemaBinding(doc *models.Document, nodeID string, col int, oldField, newField, newTitle string) bool {
	ds := datasetForTarget(doc, nodeID)
	node := doc.FindByID(nodeID)
	if ds == nil || node == nil || col < 0 || col >= len(ds.Columns) {
		return false
	}
	ds.Columns[col].Field = newField
	if fs := ds.Columns[col].FilterSource; fs != nil && fs.FKField == oldField {
		fs.FKField = newField
	}
	authoredMapAt(node, col)["Title"] = newTitle
	for i := range ds.Columns {
		if i == col {
			continue
		}
		if head, tail, ok := splitColumnHead(ds.Columns[i].Field, oldField); ok {
			ds.Columns[i].Field = newField + tail
			_ = head
		}
	}
	for key, ref := range ds.Filter {
		if key == oldField {
			ds.Filter[newField] = ref
			delete(ds.Filter, key)
		}
	}
	for i := range ds.OrderBy {
		if ds.OrderBy[i].Field == oldField {
			ds.OrderBy[i].Field = newField
		}
	}
	return true
}

// splitColumnHead splits a dotted relation path whose head is old
// ("assignee.name" with old "assigneeId" does NOT match — heads compare
// against the FK's own column name, which is what the binding stores).
func splitColumnHead(field, old string) (head, tail string, ok bool) {
	if i := strings.IndexByte(field, '.'); i >= 0 && field[:i] == old {
		return field[:i], field[i:], true
	}
	return "", "", false
}

// authoredMapAt returns the authored column map at idx, growing the prop to
// cover it like the wizard's alignColMaps does. The grown slice is stored
// back — appending inside a helper that only takes the slice header would
// drop the growth.
func authoredMapAt(node *models.NodeJSON, idx int) map[string]interface{} {
	maps := colMaps(node)
	for len(maps) <= idx {
		maps = append(maps, map[string]interface{}{})
	}
	m, ok := maps[idx].(map[string]interface{})
	if !ok {
		m = map[string]interface{}{}
		maps[idx] = m
	}
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	node.Props["Columns"] = maps
	return m
}

// relabelColumn rewrites a column's header title with no schema touch — the
// header-only rename for an unbound column or a title that normalises onto
// the current identifier.
func (d *Designer) relabelColumn(nodeID string, col int, title, undoLabel string) {
	if d.canvas == nil || d.canvas.Doc() == nil {
		return
	}
	doc := d.canvas.Doc()
	pre := doc.Clone()
	node := doc.FindByID(nodeID)
	if node == nil {
		return
	}
	authoredMapAt(node, col)["Title"] = title
	d.canvas.RecordSnapshot(pre, undoLabel)
	d.canvas.FireMutate()
	d.canvas.Reset(doc)
	d.ensureSchemaColumnHooks()
}

// removeSchemaColumn deletes a column from the server: the fragment loses
// the field line, the plan always confirms with its steps (like the UML
// page), and on apply the binding and the widget column go in one undoable
// commit.
func (d *Designer) removeSchemaColumn(nodeID string, col int) {
	doc := d.canvas.Doc()
	if doc == nil {
		return
	}
	ds := datasetForTarget(doc, nodeID)
	if ds == nil || col < 0 || col >= len(ds.Columns) {
		return
	}
	table := dataSourceField(doc, nodeID)
	ft, ok := d.alterableFragment(table)
	if !ok {
		d.statusChanged.Publish(notify.Note{Topic: "schema:" + table, Kind: notify.Error, Text: "Schema edit failed: this table is not alterable here."})
		return
	}
	field := ds.Columns[col].Field
	oldDSL, onServer := dslNameForField(ft, field)
	d.applySchemaPatch(schemaPatchOp{
		fragment: ft.fragment,
		query:    table,
		table:    ft.dslName,
		patch: func(dsl string) (string, error) {
			if field == "" || !onServer {
				return dsl, nil // already gone server-side — the NoOp path drops the widget half
			}
			return schemapatch.RemoveField(dsl, ft.dslName, oldDSL)
		},
		confirmAlways: true,
		confirmTitle:  "Delete column",
		afterApply: func(doc *models.Document) bool {
			return dropSchemaColumn(doc, nodeID, col)
		},
		undoLabel: "Delete column",
	})
}

// dropSchemaColumn removes the binding at idx and its index-aligned authored
// map, remapping action-wire cases past the gap — the same alignment the
// wizard's remove path keeps.
func dropSchemaColumn(doc *models.Document, nodeID string, idx int) bool {
	ds := datasetForTarget(doc, nodeID)
	if ds == nil || idx < 0 || idx >= len(ds.Columns) {
		return false
	}
	ds.Columns = append(ds.Columns[:idx], ds.Columns[idx+1:]...)
	if node := doc.FindByID(nodeID); node != nil {
		if maps := colMaps(node); idx < len(maps) {
			node.Props["Columns"] = append(maps[:idx], maps[idx+1:]...)
		}
	}
	remapColumnWireCases(doc, nodeID, remapAfterColumnRemoval(idx))
	return true
}

// remapColumnWireCases permutes the RowAction wire cases for nodeID past a
// column removal — wires on the dropped column die, higher ones shift down.
func remapColumnWireCases(doc *models.Document, nodeID string, remap func(int) (int, bool)) {
	kept := doc.Wires[:0]
	for _, w := range doc.Wires {
		if w.SenderID != nodeID || w.SignalName != "RowAction" || w.Case == "" {
			kept = append(kept, w)
			continue
		}
		old, err := strconv.Atoi(w.Case)
		if err != nil {
			kept = append(kept, w)
			continue
		}
		idx, keep := remap(old)
		if !keep {
			continue
		}
		w.Case = strconv.Itoa(idx)
		kept = append(kept, w)
	}
	doc.Wires = kept
}

// hideSchemaColumn removes the binding and the widget column with no schema
// touch at all — the "Hide column" menu item beside "Delete from server…".
func (d *Designer) hideSchemaColumn(nodeID string, col int) {
	if d.canvas == nil || d.canvas.Doc() == nil {
		return
	}
	doc := d.canvas.Doc()
	pre := doc.Clone()
	if !dropSchemaColumn(doc, nodeID, col) {
		return
	}
	d.canvas.RecordSnapshot(pre, "Hide column")
	d.canvas.FireMutate()
	d.canvas.Reset(doc)
	d.ensureSchemaColumnHooks()
	d.statusChanged.Publish(notify.Note{Topic: "column-hide", Kind: notify.Info, Text: "Column hidden — the server schema is untouched."})
}

// schemaFilterSource re-derives a bound field's value source from the live
// schema — enum values, or an FK relation — or nil for a plain column. New
// server columns are seeded like wizard-included ones so their filter funnel
// and in-cell dropdown light up at once.
func (d *Designer) schemaFilterSource(table, field string) *models.ColumnFilterSource {
	cols := d.schemaColumnsFor(table)
	var hit *schemaColumn
	for i := range cols {
		if cols[i].Name == field {
			hit = &cols[i]
			break
		}
	}
	if hit == nil {
		return nil
	}
	var related []schemaColumn
	if hit.FKTable != "" {
		related = d.schemaColumnsFor(hit.FKTable)
	}
	return columnFilterSource(*hit, related)
}

// ---- canvas wiring -------------------------------------------------------

// schemaTreeHook is the per-node hook set on a live canvas Tree: one rename
// subscription (the Tree exposes no HasSubscribers for it, so repeats would
// stack) plus the add-column subscription. ExtraColumnMenuItems is a plain
// field assignment and needs no tracking.
type schemaTreeHook struct {
	tree   *inputs.Tree
	unsubs []func()
}

// schemaHookState tracks the installed canvas hooks, keyed by node ID. A
// canvas rebuild materialises fresh Trees, so the state re-points (unsubbing
// the old) rather than stacking onto the new.
type schemaHookState struct {
	hooks map[string]*schemaTreeHook
	// confirmDlg is the open schema confirm dialog, kept referenced while
	// it shows (a modal is screen-rooted, so the tree under the Designer
	// cannot reach it — and neither could a test driving the confirm).
	confirmDlg *dialogs.Dialog
}

// schemaHooks returns the hook state, creating it on first use.
func (d *Designer) schemaHooks() *schemaHookState {
	if d.schemaHookState == nil {
		d.schemaHookState = &schemaHookState{hooks: map[string]*schemaTreeHook{}}
	}
	return d.schemaHookState
}

// ensureSchemaColumnHooks subscribes every alterable server-bound Table's
// live Tree: the header "+" publisher for the add-column dialog, the header
// title rename commits, and the Hide/Delete header menu items. Anything else
// (core/plugin tables, no token, non-tree targets) is left untouched and any
// hooks it used to carry are removed — no dead controls.
func (d *Designer) ensureSchemaColumnHooks() {
	if d.canvas == nil || d.canvas.Doc() == nil {
		return
	}
	doc := d.canvas.Doc()
	st := d.schemaHooks()
	for id, h := range st.hooks {
		if doc.FindByID(id) == nil {
			for _, unsub := range h.unsubs {
				unsub()
			}
			delete(st.hooks, id)
		}
	}
	for i := range doc.Datasets {
		ds := &doc.Datasets[i]
		if ds.Op == nil || ds.SourceFunc != nil {
			continue
		}
		lq, ok := ds.Op.(interface{ QueryField() string })
		if !ok || lq.QueryField() == "" {
			continue
		}
		cn := d.canvas.FindCanvasNode(ds.Target)
		if cn == nil {
			continue
		}
		tt := treeOf(cn.Widget)
		if tt == nil {
			continue
		}
		if _, ok := d.alterableFragment(lq.QueryField()); !ok {
			d.unhookSchemaTree(ds.Target, tt)
			continue
		}
		if h, ok := st.hooks[ds.Target]; ok && h.tree == tt {
			continue // already hooked
		}
		d.unhookSchemaTree(ds.Target, tt)
		nodeID := ds.Target
		var unsubs []func()
		unsubs = append(unsubs, tt.SubscribeAddColumn(func() { d.openAddSchemaColumnDialog(nodeID) }))
		unsubs = append(unsubs, tt.SubscribeDesignerColumnRename(func(ev inputs.DesignerColumnRenameEvent) {
			d.renameSchemaColumnFromHeader(nodeID, ev.Col, ev.Title)
		}))
		st.hooks[nodeID] = &schemaTreeHook{tree: tt, unsubs: unsubs}
		tt.Designer.ExtraColumnMenuItems = func(col int) []menus.MenuItem {
			return append(d.schemaColumnMenuItems(nodeID, col), d.canvas.ColumnEditingMenuItems(nodeID, col)...)
		}
	}
}

// unhookSchemaTree removes the schema hooks for nodeID and clears the menu
// items the hook installed.
func (d *Designer) unhookSchemaTree(nodeID string, tt *inputs.Tree) {
	st := d.schemaHooks()
	if h, ok := st.hooks[nodeID]; ok {
		for _, unsub := range h.unsubs {
			unsub()
		}
		delete(st.hooks, nodeID)
	}
	if tt != nil {
		// The canvas owns the Editing item; only the schema items go.
		tt.Designer.ExtraColumnMenuItems = nil
		if len(tt.Columns()) > 0 && d.canvas != nil {
			tt.Designer.ExtraColumnMenuItems = func(col int) []menus.MenuItem {
				return d.canvas.ColumnEditingMenuItems(nodeID, col)
			}
		}
	}
}

// schemaColumnMenuItems builds the header menu for an alterable table's
// column: "Hide column" touches binding and widget only, "Delete from
// server…" plans destructive and confirms with the plan steps.
func (d *Designer) schemaColumnMenuItems(nodeID string, col int) []menus.MenuItem {
	return []menus.MenuItem{
		{Label: "Hide column", OnClick: func() { d.hideSchemaColumn(nodeID, col) }},
		{Label: "Delete from server…", OnClick: func() { d.removeSchemaColumn(nodeID, col) }},
	}
}

// ---- dialogs -------------------------------------------------------------

// openAddSchemaColumnDialog opens the column form for an alterable table's
// header "+": name, type, and the rest of the DSL line, validated live. Add
// patches the fragment and appends the binding and widget column in one
// undoable commit.
func (d *Designer) openAddSchemaColumnDialog(nodeID string) {
	doc := d.canvas.Doc()
	if doc == nil {
		return
	}
	table := dataSourceField(doc, nodeID)
	ft, ok := d.alterableFragment(table)
	if !ok {
		d.statusChanged.Publish(notify.Note{Topic: "schema:" + table, Kind: notify.Error, Text: "Schema edit failed: this table is not alterable here."})
		return
	}
	form := cards.NewColumnSchemaForm()
	form.SetValues(cards.ColumnSchemaValues{ReferenceTables: d.referenceTableOptions(ft.fragment)})

	dlg := dialogs.NewDialog("schema-add-column")
	dlg.Title = "Add column to " + ft.dslName
	dlg.SetContent(form)
	closeFn := func() { dlg.Close() }
	cancel := inputs.NewButton("schema-add-cancel", "Cancel")
	cancel.SetVariant(theme.ButtonText)
	cancel.SubscribeClicked(func() { closeFn() })
	add := inputs.NewButton("schema-add-ok", "Add column")
	add.SetVariant(theme.ButtonFilled)
	add.SubscribeClicked(func() {
		closeFn()
		d.addSchemaColumn(nodeID, form)
	})
	dlg.AddAction(cancel)
	dlg.AddAction(add)
	refresh := func() {
		add.SetEnabled(form.Valid() == nil)
	}
	refresh()
	form.SubscribeChanged(func(cards.ColumnSchemaChange) { refresh() })
	dlg.SetParent(d)
	w, h := pickerBounds(d)
	dlg.Show(w, h)
}

// openNewServerTableDialog opens the column form in table mode for the
// Source step's "New server table" action: the name plus the fixed scaffold
// (id, group_id, @scoped, @timestamps). Create patches the first alterable
// fragment and reseeds the Source step's table picker.
func (d *Designer) openNewServerTableDialog(ct *ConfigureBinding) {
	names := d.alterableFragmentNames()
	if len(names) == 0 {
		return
	}
	fragment := names[0]
	form := cards.NewColumnSchemaForm()
	form.SetValues(cards.ColumnSchemaValues{Mode: cards.SchemaModeTable})

	dlg := dialogs.NewDialog("schema-new-table")
	dlg.Title = "New server table"
	dlg.SetContent(form)
	closeFn := func() { dlg.Close() }
	cancel := inputs.NewButton("schema-new-cancel", "Cancel")
	cancel.SetVariant(theme.ButtonText)
	cancel.SubscribeClicked(func() { closeFn() })
	create := inputs.NewButton("schema-new-ok", "Create table")
	create.SetVariant(theme.ButtonFilled)
	create.SubscribeClicked(func() {
		closeFn()
		d.createServerTable(ct, fragment, form)
	})
	dlg.AddAction(cancel)
	dlg.AddAction(create)
	refresh := func() {
		create.SetEnabled(form.Valid() == nil)
	}
	refresh()
	form.SubscribeChanged(func(cards.ColumnSchemaChange) { refresh() })
	dlg.SetParent(d)
	w, h := pickerBounds(d)
	dlg.Show(w, h)
}

// createServerTable patches the fragment with the form's scaffold and
// reseeds the wizard's table picker so the new table binds without
// restarting garnish. A new table plans clean, so no confirm stands between
// the click and the apply — the NoOp path simply rebuilds.
func (d *Designer) createServerTable(ct *ConfigureBinding, fragment string, form *cards.ColumnSchemaForm) {
	block, err := schemapatch.TableScaffold(form.TableName())
	if err != nil {
		d.statusChanged.Publish(notify.Note{Topic: "schema:" + form.TableName(), Kind: notify.Error, Text: "Schema edit failed: " + err.Error()})
		return
	}
	name, _ := schemapatchTableName(block)
	d.applySchemaPatch(schemaPatchOp{
		fragment:      fragment,
		query:         lowerFirst(name),
		table:         name,
		patch:         func(dsl string) (string, error) { return schemapatch.AddTable(dsl, block) },
		afterApply:    nil, // no widget half — the table binds from the Source step
		undoLabel:     "New server table",
		wizard:        ct,
		refreshTables: true,
	})
}

// schemapatchTableName reads the table name back out of a scaffold block the
// caller just built.
func schemapatchTableName(block string) (string, error) {
	names := schemapatch.Tables(block)
	if len(names) == 0 {
		return "", fmt.Errorf("scaffold names no table")
	}
	return names[0], nil
}

// ---- wizard integration --------------------------------------------------

// offerNewServerTable shows the Source step's "New server table" action when
// any fragment is alterable, and hides it otherwise. Called once per wizard
// open, after Configure seeds the panels.
func (ct *ConfigureBinding) offerNewServerTable(d *Designer) {
	if ct.sourcePanel == nil {
		return
	}
	ct.sourcePanel.SetNewTableVisible(d.anyAlterableFragment())
	ct.sourcePanel.SubscribeNewTable(func() { d.openNewServerTableDialog(ct) })
}

// refreshSourceTables reseeds the Source step's table picker after a schema
// apply (the new-table action): the server list is authoritative, falling
// back to the local .dsl when unreachable, exactly like the initial seed.
func (ct *ConfigureBinding) refreshSourceTables(d *Designer) {
	if ct.picker == nil {
		return
	}
	tables := d.queryTableNames()
	if len(tables) == 0 {
		tables = localSchemaTables()
	}
	ct.tableOptions = tables
	ct.picker.SetTables(tables, ct.currentTable())
}

// columnBadge is the Columns step's type chip for a used field, with the
// load-time check folded in: a bound field the live schema no longer has
// reads "missing" — the invalid-binding mark — so the row offers its drop
// (untick) beside the canvas kebab's re-point. Unknown while the schema is
// unreachable reads as no badge, never as missing: an offline designer must
// not mark what it cannot see.
func (ct *ConfigureBinding) columnBadge(field string) string {
	if b := ct.badgeFor(field); b != "" {
		return b
	}
	cols := ct.tableColumns()
	if cols == nil || ct.currentTable() == "" {
		return ""
	}
	if _, _, ok := splitRelationPath(field, cols); ok {
		return ""
	}
	for _, c := range cols {
		if c.Name == field {
			return ""
		}
	}
	return "missing"
}

// warnStaleBindings reports bindings the server schema no longer carries
// when a page opens: each ColumnBinding.Field is checked against
// projectSchemaFields, and a miss counts. A page that opens clean says
// nothing; a page whose columns were renamed or deleted elsewhere (UML page,
// another designer) names the count and points at the wizard. Nil schema
// (offline) never warns and never strips.
func (d *Designer) warnStaleBindings() {
	if d.canvas == nil || d.canvas.Doc() == nil {
		return
	}
	cfg := appsettings.Load()
	if strings.TrimSpace(cfg.DataToken()) == "" {
		return
	}
	doc := d.canvas.Doc()
	missing := 0
	for i := range doc.Datasets {
		ds := &doc.Datasets[i]
		if ds.Op == nil || ds.SourceFunc != nil {
			continue
		}
		lq, ok := ds.Op.(interface{ QueryField() string })
		if !ok || lq.QueryField() == "" {
			continue
		}
		cols := d.schemaColumnsFor(lq.QueryField())
		if cols == nil {
			continue
		}
		have := map[string]bool{}
		for _, c := range cols {
			have[c.Name] = true
		}
		for _, c := range ds.Columns {
			if c.Field == "" || c.Func != nil {
				continue
			}
			if _, _, ok := splitRelationPath(c.Field, cols); ok {
				continue
			}
			if !have[c.Field] {
				missing++
			}
		}
	}
	if missing > 0 {
		plural := "columns are"
		if missing == 1 {
			plural = "column is"
		}
		d.statusChanged.Publish(notify.Note{
			Topic: "schema-drift",
			Kind:  notify.Warning,
			Text:  fmt.Sprintf("%d bound %s no longer in the server schema — open Configure data to drop or re-point it.", missing, plural),
		})
	}
}
