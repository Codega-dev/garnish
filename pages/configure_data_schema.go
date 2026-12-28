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
//
// **invariant:** no server round of a schema edit runs on the UI goroutine.
// The fetch-patch-plan round and the apply round (with the schema refetch
// that follows it) run on goroutines and come back through postUI; the
// widget commit then finds every schema cache already filled. One edit per
// table runs at a time, and its progress toast stays up on the table's
// topic until the outcome replaces it.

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
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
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

// schemaRoundTimeout bounds each server round of a schema edit: the
// fetch-patch-plan round, and the apply round with its schema refetch.
const schemaRoundTimeout = 30 * time.Second

// schemaEditRun is one schema edit in flight. The UI goroutine starts it
// and finishes it; only the server rounds between run elsewhere, and they
// read nothing but the fields set before the goroutine starts.
type schemaEditRun struct {
	op     schemaPatchOp
	client *schemaadmin.Client
	topic  string
	// doc is the document the edit was made on. The widget half commits
	// only while it is still the active canvas's document.
	doc *models.Document
	// dir is the schema cache key the refetched snapshot is installed under.
	dir string
}

// schemaSnapshot is the server schema read off the UI goroutine right after
// a round that changed it (or found it already changed), installed into the
// designer's caches on the UI goroutine. Without it the widget commit and
// the header-hook pass would refetch the cleared caches synchronously.
type schemaSnapshot struct {
	frags  []schemaadmin.FragmentInfo
	fields map[string][]schemaColumn
	dir    string
}

// fetchSchemaSnapshot reads the fragment listing and the per-table fields.
// It runs off the UI goroutine. Failures read as empty, exactly like the
// lazy loads it stands in for.
func fetchSchemaSnapshot(ctx context.Context, client *schemaadmin.Client, dir string) *schemaSnapshot {
	s := &schemaSnapshot{dir: dir}
	if frags, err := client.Fragments(ctx); err == nil {
		s.frags = frags
	}
	s.fields = projectSchemaFields(dir)
	return s
}

// installSchemaSnapshot fills the designer's three schema caches and drops
// the gqlsource introspection for the edited query. Clearing the caches
// instead would make their next reader refetch on the UI goroutine.
func (d *Designer) installSchemaSnapshot(s *schemaSnapshot, query string) {
	d.schemaFragCache, d.schemaFragDone = s.frags, true
	d.schemaFieldsCache, d.schemaFieldsDir, d.schemaFieldsDone = s.fields, s.dir, true
	names := make([]string, 0, len(s.fields))
	for t := range s.fields {
		names = append(names, t)
	}
	sort.Strings(names)
	d.schemaTablesCache, d.schemaTablesDir, d.schemaTablesDone = names, s.dir, true
	d.invalidateQuerySchema(query)
}

// postUI queues fn for the UI goroutine; drainUI runs it on the next frame.
// It never blocks, so a server round that ends after the designer closed
// leaves only a queued closure behind.
func (d *Designer) postUI(fn func()) {
	d.uiMu.Lock()
	d.uiQueue = append(d.uiQueue, fn)
	d.uiMu.Unlock()
}

// frame is the Designer's per-frame work, installed as its OnUpdate by
// NewDesigner (the binding wizard's shell chains onto it): take back the
// outcomes of finished server rounds, and end the edit behind a schema
// confirm that closed on its own.
func (d *Designer) frame() {
	d.drainUI()
	d.reapSchemaConfirm()
	d.pumpDesignTabs()
	d.pollLinkBar()
	if fn := d.activeFileNotes(); fn != nil {
		fn.Update()
	}
}

// drainUI runs the closures posted since the last frame, on the UI
// goroutine.
func (d *Designer) drainUI() {
	d.uiMu.Lock()
	queue := d.uiQueue
	d.uiQueue = nil
	d.uiMu.Unlock()
	for _, fn := range queue {
		fn()
	}
}

// schemaEditRunning reports whether table has a schema edit in flight,
// telling the person so when it has. A second edit of the same table
// waits for the first: both would patch the same fragment text.
func (d *Designer) schemaEditRunning(table string) bool {
	if !d.schemaEditsBusy[table] {
		return false
	}
	d.statusChanged.Publish(notify.Note{
		Topic: schemaBusyTopic + table,
		Kind:  notify.Info,
		Text:  "A schema change to " + table + " is still running. Try again when it finishes.",
	})
	return true
}

// applySchemaPatch starts one server edit: fetch the fragment text, patch
// it and plan it in the fragment, off the UI goroutine. The plan comes back
// to plannedSchemaPatch, which no-ops (wiring the widget side), confirms a
// destructive or always-confirmed plan, or applies. The table stays busy,
// and its progress toast up, until the edit ends.
func (d *Designer) applySchemaPatch(op schemaPatchOp) {
	if d.schemaEditRunning(op.table) {
		return
	}
	client, ok := d.schemaAdminClient()
	if !ok {
		return
	}
	run := &schemaEditRun{op: op, client: client, topic: schemaTopic + op.table, dir: d.schemaDir()}
	if d.canvas != nil {
		run.doc = d.canvas.Doc()
	}
	if d.schemaEditsBusy == nil {
		d.schemaEditsBusy = map[string]bool{}
	}
	d.schemaEditsBusy[op.table] = true
	d.statusChanged.Publish(notify.Note{Topic: run.topic, Kind: notify.Progress, Text: "Checking schema changes for " + op.table + "…"})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), schemaRoundTimeout)
		defer cancel()
		fail := func(prefix string, err error) {
			d.postUI(func() { d.endSchemaEdit(run, notify.Error, prefix+err.Error()) })
		}
		base, err := client.FragmentDSL(ctx, op.fragment)
		if err != nil {
			fail("Schema edit failed: ", err)
			return
		}
		patched, err := op.patch(base)
		if err != nil {
			fail("Schema edit failed: ", err)
			return
		}
		plan, err := client.PlanInFragment(ctx, patched, op.fragment)
		if err != nil {
			fail("Schema preview failed: ", err)
			return
		}
		var snap *schemaSnapshot
		if plan.NoOp {
			// The server already serves the patched shape: the caches may
			// predate that change, so read them fresh here too.
			snap = fetchSchemaSnapshot(ctx, client, run.dir)
		}
		d.postUI(func() { d.plannedSchemaPatch(run, patched, plan, snap) })
	}()
}

// plannedSchemaPatch takes a finished plan on the UI goroutine.
func (d *Designer) plannedSchemaPatch(run *schemaEditRun, patched string, plan schemaadmin.Result, snap *schemaSnapshot) {
	op := run.op
	if plan.NoOp {
		// Still wire the widget side so the Table catches up.
		d.installSchemaSnapshot(snap, op.query)
		d.finishSchemaEdit(run, notify.Info, "No changes — the server schema already matches.")
		return
	}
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
		// Nothing runs while the dialog asks: take the progress toast down.
		d.statusChanged.Publish(notify.Note{Topic: run.topic})
		d.confirmSchemaDialog(title, msg, label,
			func() { d.applyPlannedSchemaPatch(run, patched, plan.Destructive) },
			func() { d.endSchemaEdit(run, notify.Info, "") })
		return
	}
	d.applyPlannedSchemaPatch(run, patched, false)
}

// applyPlannedSchemaPatch runs /schema/apply for an already-planned patch
// and refetches the schema, off the UI goroutine; appliedSchemaPatch takes
// the outcome. allowDestructive is true only after the person confirmed
// the steps.
func (d *Designer) applyPlannedSchemaPatch(run *schemaEditRun, patched string, allowDestructive bool) {
	d.statusChanged.Publish(notify.Note{Topic: run.topic, Kind: notify.Progress, Text: "Applying the schema change to " + run.op.table + "…"})
	go func() {
		applyCtx, cancelApply := context.WithTimeout(context.Background(), schemaadmin.ApplyTimeout)
		defer cancelApply()
		res, err := run.client.ApplyInFragment(applyCtx, patched, run.op.fragment, allowDestructive)
		if err != nil {
			d.postUI(func() { d.endSchemaEdit(run, notify.Error, "Apply failed: "+err.Error()) })
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), schemaRoundTimeout)
		defer cancel()
		snap := fetchSchemaSnapshot(ctx, run.client, run.dir)
		d.postUI(func() {
			d.installSchemaSnapshot(snap, run.op.query)
			msg, _ := applyMessage(res)
			d.finishSchemaEdit(run, notify.Success, msg)
		})
	}()
}

// finishSchemaEdit commits the widget half of an applied (or already
// served) schema change and reports the outcome. When the document the edit
// was made on is no longer the active canvas's, the schema change stands
// but the widget half is not committed, and the report says so.
func (d *Designer) finishSchemaEdit(run *schemaEditRun, kind notify.Kind, msg string) {
	if run.op.afterApply != nil && (d.canvas == nil || d.canvas.Doc() != run.doc) {
		d.endSchemaEdit(run, notify.Warning, msg+" The page it was made on is no longer the open page, so its Table was not updated.")
		return
	}
	d.commitSchemaWidgetEdit(run.op)
	d.endSchemaEdit(run, kind, msg)
}

// endSchemaEdit frees the table for the next edit and replaces the progress
// toast with the outcome; an empty msg takes the toast away.
func (d *Designer) endSchemaEdit(run *schemaEditRun, kind notify.Kind, msg string) {
	delete(d.schemaEditsBusy, run.op.table)
	d.statusChanged.Publish(notify.Note{Topic: run.topic, Kind: kind, Text: msg})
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
// misclick in either place. onCancel runs when the dialog goes away any
// other way than through the confirm button: the Cancel button runs it at
// once, and Escape or a backdrop click (which close the dialog themselves)
// are caught on the next frame by reapSchemaConfirm.
func (d *Designer) confirmSchemaDialog(title, message, confirmLabel string, onConfirm, onCancel func()) {
	dlg, _ := core.FindByID(d, "schema-confirm").(*dialogs.Dialog)
	if dlg != nil {
		dlg.Title = title
	}
	if body, _ := core.FindByID(d, "schema-confirm-msg").(*inputs.Label); body != nil {
		body.SetText(message)
	}
	if ok, _ := core.FindByID(d, "schema-confirm-ok").(*inputs.Button); ok != nil {
		ok.SetText(confirmLabel)
	}
	st := d.schemaHooks()
	st.confirmDlg, st.confirmCancel = dlg, onCancel
	st.confirmOnConfirm, st.confirmOnCancel = onConfirm, onCancel
	if dlg != nil {
		w, h := pickerBounds(d)
		dlg.Show(w, h)
	}
}

// schemaConfirmCancel runs the pending cancel callback of the declared
// schema-confirm dialog and closes it.
func (d *Designer) schemaConfirmCancel() {
	st := d.schemaHookState
	if st == nil {
		return
	}
	onCancel := st.confirmOnCancel
	st.confirmDlg, st.confirmCancel, st.confirmOnConfirm, st.confirmOnCancel = nil, nil, nil, nil
	if dlg, _ := core.FindByID(d, "schema-confirm").(*dialogs.Dialog); dlg != nil {
		dlg.Close()
	}
	if onCancel != nil {
		onCancel()
	}
}

// schemaConfirmOK runs the pending confirm callback of the declared
// schema-confirm dialog and closes it.
func (d *Designer) schemaConfirmOK() {
	st := d.schemaHookState
	if st == nil {
		return
	}
	onConfirm := st.confirmOnConfirm
	st.confirmDlg, st.confirmCancel, st.confirmOnConfirm, st.confirmOnCancel = nil, nil, nil, nil
	if dlg, _ := core.FindByID(d, "schema-confirm").(*dialogs.Dialog); dlg != nil {
		dlg.Close()
	}
	if onConfirm != nil {
		onConfirm()
	}
}

// reapSchemaConfirm cancels the edit behind a schema confirm the dialog
// closed on its own (Escape, backdrop click), so the table does not stay
// busy. It runs every frame; the two buttons clear the pending confirm
// before they close the dialog, so they never reach it.
func (d *Designer) reapSchemaConfirm() {
	st := d.schemaHookState
	if st == nil || st.confirmDlg == nil || st.confirmDlg.IsOpen() {
		return
	}
	onCancel := st.confirmCancel
	st.confirmDlg, st.confirmCancel, st.confirmOnConfirm, st.confirmOnCancel = nil, nil, nil, nil
	if onCancel != nil {
		onCancel()
	}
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
			at := currentSchemaColumn(doc, nodeID, col, oldField)
			return at >= 0 && renameSchemaBinding(doc, nodeID, at, oldField, newGQL, newTitle)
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
			at := currentSchemaColumn(doc, nodeID, col, field)
			return at >= 0 && dropSchemaColumn(doc, nodeID, at)
		},
		undoLabel: "Delete column",
	})
}

// currentSchemaColumn finds, when a schema edit's outcome arrives, the
// column it was started on: still col when that binding still reads field,
// otherwise the binding that reads field now (the columns moved while the
// server answered). It is -1 when no binding reads field any more; an
// unbound column (empty field) is trusted at col only.
func currentSchemaColumn(doc *models.Document, nodeID string, col int, field string) int {
	ds := datasetForTarget(doc, nodeID)
	if ds == nil {
		return -1
	}
	if col >= 0 && col < len(ds.Columns) && ds.Columns[col].Field == field {
		return col
	}
	if field == "" {
		return -1
	}
	for i := range ds.Columns {
		if ds.Columns[i].Field == field {
			return i
		}
	}
	return -1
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
	// confirmCancel ends the edit behind confirmDlg when the dialog closes
	// without a click on either button (reapSchemaConfirm).
	confirmCancel func()
	// confirmOnConfirm runs when the dialog's confirm button is clicked.
	confirmOnConfirm func()
	// confirmOnCancel runs when the dialog's Cancel button is clicked.
	confirmOnCancel func()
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
// undoable commit. While the table has an edit in flight the form does not
// open: the person would fill it in only to have Add refused.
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
	if d.schemaEditRunning(ft.dslName) {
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
