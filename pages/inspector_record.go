package pages

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/datasetio"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/widgetschema"
	"example.com/garnish/app/workflowgraph"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// --- doc mutation helpers (mirror inspector_datasource.go's dataset helpers) --

// recordForTarget returns a pointer to the doc's record binding scoped to id,
// or nil. The pointer is into doc.RecordBindings so callers mutate in place.
func recordForTarget(doc *models.Document, id string) *models.RecordBinding {
	if doc == nil {
		return nil
	}
	for i := range doc.RecordBindings {
		if doc.RecordBindings[i].Target == id {
			return &doc.RecordBindings[i]
		}
	}
	return nil
}

// recordSourceField returns the DSL table bound to the record scope id, or "".
func recordSourceField(doc *models.Document, id string) string {
	rb := recordForTarget(doc, id)
	if rb == nil {
		return ""
	}
	return rb.QueryField()
}

// setRecordSource binds container id to a table as a record scope, creating the
// RecordBinding when none exists and preserving its Key/Fields. An empty table
// removes the binding. Returns true when something changed.
func setRecordSource(doc *models.Document, id, table string) bool {
	if doc == nil {
		return false
	}
	if table == "" {
		for i := range doc.RecordBindings {
			if doc.RecordBindings[i].Target == id {
				doc.RecordBindings = append(doc.RecordBindings[:i], doc.RecordBindings[i+1:]...)
				return true
			}
		}
		return false
	}
	if rb := recordForTarget(doc, id); rb != nil {
		if recordSourceField(doc, id) == table {
			return false
		}
		rb.Op = ops.TableQuery{Field: table}
		return true
	}
	doc.RecordBindings = append(doc.RecordBindings, models.RecordBinding{
		Target: id,
		Op:     ops.TableQuery{Field: table},
	})
	return true
}

// Record-scope key trigger fields — the master widget output the scope's id
// operand reads. "selectedRow" follows the master's current selection; the
// scope re-fetches as the user moves the highlight. "activatedRow" follows
// activation (double-click / Enter); the scope re-fetches only when the user
// opens a row — the trigger a detail dialog wants.
const (
	recordKeyOnSelect   = "selectedRow"
	recordKeyOnActivate = "activatedRow"
)

// setRecordKey sets the record scope's id operand to a master widget's output
// (RefWidget(masterID, field), field one of recordKeyOnSelect /
// recordKeyOnActivate), or clears it when masterID is "". An empty field
// defaults to recordKeyOnSelect so existing callers keep the selection trigger.
func setRecordKey(doc *models.Document, id, masterID, field string) bool {
	rb := recordForTarget(doc, id)
	if rb == nil {
		return false
	}
	if masterID == "" {
		if rb.Key.IsZero() {
			return false
		}
		rb.Key = models.Ref{}
		return true
	}
	if field == "" {
		field = recordKeyOnSelect
	}
	nk := models.RefWidget(masterID, field)
	if rb.Key.Equal(nk) {
		return false
	}
	rb.Key = nk
	return true
}

// recordKeyMaster returns the master widget id the scope's key reads, or "".
func recordKeyMaster(rb *models.RecordBinding) string {
	if rb == nil || rb.Key.Kind != models.RefKindWidget {
		return ""
	}
	return rb.Key.Source
}

// recordKeyField returns the master output the scope's key reads
// (recordKeyOnSelect / recordKeyOnActivate), defaulting to recordKeyOnSelect
// for a scope keyed off a widget without an explicit field (older docs).
func recordKeyField(rb *models.RecordBinding) string {
	if rb == nil || rb.Key.Kind != models.RefKindWidget || rb.Key.Field == "" {
		return recordKeyOnSelect
	}
	return rb.Key.Field
}

// fieldColumn returns the column a field widget binds to within scope rb, or "".
// A function-bound field reads "" here — its value comes from the registry,
// not a column — so callers testing bound-ness must also check fieldFunc.
// Primary (Target-only) bindings read here; property-addressed ones read
// through fieldColumnFor.
func fieldColumn(rb *models.RecordBinding, fieldID string) string {
	return fieldColumnFor(rb, fieldID, "")
}

// fieldColumnFor returns the column feeding (target, prop) within scope rb:
// the exact property match, or "".
func fieldColumnFor(rb *models.RecordBinding, target, prop string) string {
	if rb == nil {
		return ""
	}
	for _, f := range rb.Fields {
		if f.Target == target && f.Field == prop {
			return f.Column
		}
	}
	return ""
}

// fieldFunc returns the value function a field widget binds within scope rb,
// or nil for a column-bound (or unbound) field. Property-addressed bindings
// read through fieldFuncFor.
func fieldFunc(rb *models.RecordBinding, fieldID string) *models.FuncCall {
	return fieldFuncFor(rb, fieldID, "")
}

// fieldFuncFor returns the value function feeding (target, prop), or nil.
func fieldFuncFor(rb *models.RecordBinding, target, prop string) *models.FuncCall {
	if rb == nil {
		return nil
	}
	for _, f := range rb.Fields {
		if f.Target == target && f.Field == prop {
			return f.Func
		}
	}
	return nil
}

// fieldBindingFor returns the value feeding (target, prop): the exact
// property match, else a Target-only (primary) binding read as feeding the
// primary-mapped property (primaryProperty: the input's declared Property).
// Display-only grace for legacy docs: emit treats both shapes through their
// own paths, so this never changes behavior, only what the inspector shows
// as bound.
func fieldBindingFor(rb *models.RecordBinding, target, prop, primaryProp string) (col string, fn *models.FuncCall, ok bool) {
	if rb == nil {
		return "", nil, false
	}
	for _, f := range rb.Fields {
		if f.Target == target && f.Field == prop {
			return f.Column, f.Func, true
		}
	}
	if prop == primaryProp {
		for _, f := range rb.Fields {
			if f.Target == target && f.Field == "" {
				return f.Column, f.Func, true
			}
		}
	}
	return "", nil, false
}

// setFieldBinding binds field widget fieldID to a column within the record
// scope scopeTarget, adding/updating/removing its RecordFieldBinding. Returns
// true when something changed. Setting a column clears any function: one
// value source per field.
func setFieldBinding(doc *models.Document, scopeTarget, fieldID, column string) bool {
	return setFieldBindingFor(doc, scopeTarget, fieldID, "", column)
}

// setFieldBindingFor binds (target, prop) — a widget property — to a column.
// One binding per target widget: writing any address clears the target's
// other addresses, since a primary input and its property feed the same
// slot and two bindings would double-apply. An empty column removes the
// target's bindings. Setting the identical value is a no-op (false).
//
// A rewrite carries the replaced entry's Options/Display: writes change
// the value source, never the reconciliation state
// refreshRecordFieldOptions owns — re-pointing a foreign key to a plain
// column must leave the stale list for refresh to clear, so the pass
// reports the change.
func setFieldBindingFor(doc *models.Document, scopeTarget, target, prop, column string) bool {
	rb := recordForTarget(doc, scopeTarget)
	if rb == nil {
		return false
	}
	for i := range rb.Fields {
		if rb.Fields[i].Target == target && rb.Fields[i].Field == prop {
			if column == "" {
				rb.Fields = append(rb.Fields[:i], rb.Fields[i+1:]...)
				return true
			}
			if rb.Fields[i].Column == column && rb.Fields[i].Func == nil {
				return false
			}
			break
		}
	}
	var carryOpts *models.ColumnFilterSource
	carryDisplay := ""
	for _, f := range rb.Fields {
		if f.Target == target {
			carryOpts, carryDisplay = f.Options, f.Display
			break
		}
	}
	kept := rb.Fields[:0]
	orig := len(rb.Fields)
	for _, f := range rb.Fields {
		if f.Target != target {
			kept = append(kept, f)
		}
	}
	rb.Fields = kept
	if column == "" {
		// Nothing to add; true only when something was removed. The exact
		// match above already returned, so reaching here with an empty
		// column and no same-target entry is a no-op.
		return len(rb.Fields) != orig
	}
	rb.Fields = append(rb.Fields, models.RecordFieldBinding{
		Target: target, Field: prop, Column: column,
		Options: carryOpts, Display: carryDisplay,
	})
	return true
}

// setFieldFunc binds field widget fieldID to a registry value function
// within the record scope scopeTarget, clearing any column: one value
// source per field. A nil call removes the field's function binding only
// when the field holds no column either — otherwise the column binding
// stays. Returns true when something changed.
func setFieldFunc(doc *models.Document, scopeTarget, fieldID string, call *models.FuncCall) bool {
	return setFieldFuncFor(doc, scopeTarget, fieldID, "", call)
}

// setFieldFuncFor binds (target, prop) to a registry value function. One
// binding per target widget (see setFieldBindingFor): writing a function
// clears the target's column bindings, and clearing the last value source
// removes the entry.
func setFieldFuncFor(doc *models.Document, scopeTarget, target, prop string, call *models.FuncCall) bool {
	rb := recordForTarget(doc, scopeTarget)
	if rb == nil {
		return false
	}
	for i := range rb.Fields {
		if rb.Fields[i].Target == target && rb.Fields[i].Field == prop {
			cur := rb.Fields[i].Func
			if funcCallEqual(cur, call) {
				return false
			}
			if call == nil && rb.Fields[i].Column == "" {
				rb.Fields = append(rb.Fields[:i], rb.Fields[i+1:]...)
				return true
			}
			rb.Fields[i].Func = call
			if call != nil {
				rb.Fields[i].Column = ""
			}
			return true
		}
	}
	if call == nil {
		return false
	}
	var carryOpts *models.ColumnFilterSource
	carryDisplay := ""
	for _, f := range rb.Fields {
		if f.Target == target {
			carryOpts, carryDisplay = f.Options, f.Display
			break
		}
	}
	kept := rb.Fields[:0]
	for _, f := range rb.Fields {
		if f.Target != target {
			kept = append(kept, f)
		}
	}
	rb.Fields = append(kept, models.RecordFieldBinding{Target: target, Field: prop, Func: call, Options: carryOpts, Display: carryDisplay})
	return true
}

// tabBadgeBindingFor reports the TabBadgeCount binding feeding rail tab
// rail of target, if any. Unlike fieldBindingFor it keys on TabIndex too:
// a TabView carries one badge binding per rail slot, all coexisting.
func tabBadgeBindingFor(rb *models.RecordBinding, target string, rail int) (col string, fn *models.FuncCall, ok bool) {
	if rb == nil {
		return "", nil, false
	}
	for _, f := range rb.Fields {
		if f.Target == target && f.Field == "TabBadgeCount" && f.TabIndex == rail {
			return f.Column, f.Func, true
		}
	}
	return "", nil, false
}

// setTabBadgeBinding writes the TabBadgeCount binding for one rail slot:
// a column (call nil) or a function, mutually exclusive; both empty
// removes the entry. Only that slot's entry is touched — the other tabs'
// badge bindings on the same TabView stay. Reports whether anything
// changed.
func setTabBadgeBinding(doc *models.Document, scopeTarget, target string, rail int, column string, call *models.FuncCall) bool {
	rb := recordForTarget(doc, scopeTarget)
	if rb == nil {
		return false
	}
	for i := range rb.Fields {
		f := &rb.Fields[i]
		if f.Target != target || f.Field != "TabBadgeCount" || f.TabIndex != rail {
			continue
		}
		if column == "" && call == nil {
			rb.Fields = append(rb.Fields[:i], rb.Fields[i+1:]...)
			return true
		}
		if f.Column == column && funcCallEqual(f.Func, call) {
			return false
		}
		f.Column = column
		f.Func = call
		return true
	}
	if column == "" && call == nil {
		return false
	}
	rb.Fields = append(rb.Fields, models.RecordFieldBinding{
		Target: target, Field: "TabBadgeCount", TabIndex: rail, Column: column, Func: call,
	})
	return true
}

// commitTabBadgeValue routes one picker commit for a tab's Badge count row
// inside a record scope: a ƒ label authors a function binding for that
// rail slot, an offered (or currently-held) int column authors a column
// binding, and "" clears it. Anything else is dropped — the static number
// editor beside the picker owns literals. Reports whether the document
// changed.
func commitTabBadgeValue(doc *models.Document, scope *models.RecordBinding, tabViewID string, rail int, value string, columns []schemaColumn, columnsFor func(table string) []schemaColumn) bool {
	if doc == nil || scope == nil {
		return false
	}
	options, funcs := propertyBindOptionsFor("int", columns, columnsFor)
	if call, isFunc := funcs[value]; isFunc {
		changed := setTabBadgeBinding(doc, scope.Target, tabViewID, rail, "", &call)
		return changed || refreshRecordFieldOptions(doc, scope.Target, columns, columnsFor)
	}
	curCol, _, wasBound := tabBadgeBindingFor(scope, tabViewID, rail)
	if value != "" && (indexOfString(options, value) >= 0 || value == curCol) {
		changed := setTabBadgeBinding(doc, scope.Target, tabViewID, rail, value, nil)
		return changed || refreshRecordFieldOptions(doc, scope.Target, columns, columnsFor)
	}
	if value == "" && wasBound {
		changed := setTabBadgeBinding(doc, scope.Target, tabViewID, rail, "", nil)
		return changed || refreshRecordFieldOptions(doc, scope.Target, columns, columnsFor)
	}
	return false
}

// funcCallEqual reports whether two calls name the same function over the
// same arg columns in order. Nil equals nil only.
func funcCallEqual(a, b *models.FuncCall) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Func != b.Func || len(a.Args) != len(b.Args) {
		return false
	}
	for i := range a.Args {
		if a.Args[i] != b.Args[i] {
			return false
		}
	}
	return true
}

// bindNameKey folds a widget id or a column name to the form the naming
// convention matches on: letters and digits, lower-cased. Separator style is an
// authoring habit, not a distinction worth honouring — "file-path", "file_path"
// and "filePath" are one name here, which is what lets a control named the way
// the designer names things bind to a column named the way the schema names
// them.
func bindNameKey(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsLetter(r):
			return unicode.ToLower(r)
		case unicode.IsDigit(r):
			return r
		}
		return -1
	}, s)
}

// targetBound reports whether any binding — primary or property-addressed,
// column or function — already feeds the widget. The seeder and the chip
// display use this; the value-source readers (fieldColumn/fieldFunc and
// their For twins) answer what it is fed.
func targetBound(rb *models.RecordBinding, target string) bool {
	if rb == nil {
		return false
	}
	for _, f := range rb.Fields {
		if f.Target == target && (f.Column != "" || f.Func != nil) {
			return true
		}
	}
	return false
}

// seedMismatch is a widget whose id names a column its input can't hold — a
// Switch called "title" against a text column. It is worth reporting rather
// than passing over in silence: the name says the author meant to bind it, so
// it is nearly always a naming accident or the wrong control.
type seedMismatch struct {
	Target string // the widget's id
	Column string // the column that id names
	Base   string // that column's DSL base type
}

// seedReport is what one pass of the naming convention did, and what it
// deliberately declined to do. None of it is an error — seeding is a
// convenience and a scope full of unbound decoration is a normal document —
// but each part is something the author would want to know, and the seeding
// pass is the only moment that knows it.
type seedReport struct {
	Bound      []models.RecordFieldBinding // newly seeded, in document order
	Ambiguous  []string                    // column names more than one thing claimed; bound to nothing
	Mismatched []seedMismatch              // ids naming a column the widget can't show
	Unshown    []string                    // columns no field in the scope displays, after seeding
}

// seedRecordFields pre-binds a record scope's descendants by the naming
// convention and returns how many bindings it added. See
// seedRecordFieldsReport for the rules and for everything the pass noticed but
// did not act on.
func seedRecordFields(doc *models.Document, reg *catalog.Registry, scopeID string, columns []schemaColumn) int {
	return len(seedRecordFieldsReport(doc, reg, scopeID, columns).Bound)
}

// seedRecordFieldsReport pre-binds a record scope's descendants by the naming
// convention: a value-sink widget whose id names a column — the bare column
// name, or pagegen's collision-safe "<column>-input" form, folded through
// bindNameKey so case and separators don't matter — binds to that column,
// provided the widget's input can take the column's type and nothing binds the
// widget already.
//
// The convention is a SEEDING default, not a lookup mechanism: what it writes
// is the same explicit RecordFieldBinding the "Bind field" combo edits, so a
// later rename never silently re-routes a live binding, and anything the
// convention can't express — a dotted relationship path, one column shown by
// two controls, a deliberate mismatch — is simply authored by hand and left
// alone here.
//
// Nothing is bound until the whole scope has been walked, because a name two
// unbound widgets claim is ambiguous and neither should win it by document
// order.
func seedRecordFieldsReport(doc *models.Document, reg *catalog.Registry, scopeID string, columns []schemaColumn) seedReport {
	return runRecordSeed(doc, reg, scopeID, columns, true)
}

// previewRecordSeed reports what a seeding pass would do and what it can't
// settle, without touching the document. Rendering the inspector must not
// mutate what it renders, and the standing report on a scope is drawn on every
// rebuild.
func previewRecordSeed(doc *models.Document, reg *catalog.Registry, scopeID string, columns []schemaColumn) seedReport {
	return runRecordSeed(doc, reg, scopeID, columns, false)
}

// runRecordSeed is the one pass both entry points share; apply distinguishes
// seeding from previewing it. Unshown always describes the document as it
// stands, so a preview's Bound and Unshown read together as "these would bind,
// these would still show nothing".
func runRecordSeed(doc *models.Document, reg *catalog.Registry, scopeID string, columns []schemaColumn, apply bool) seedReport {
	var rep seedReport
	rb := recordForTarget(doc, scopeID)
	if rb == nil {
		return rep
	}
	scope := doc.FindByID(scopeID)
	if scope == nil {
		return rep
	}

	byKey, ambiguous := columnsByKey(columns)
	rep.Ambiguous = append(rep.Ambiguous, ambiguous...)

	// A column an existing binding already displays is spoken for: one column
	// can't be two controls by convention, and the binding that has it wins.
	taken := make(map[string]bool, len(rb.Fields))
	for _, f := range rb.Fields {
		taken[f.Column] = true
	}

	type claim struct{ target, column, typ string }
	var claims []claim
	claimants := map[string]int{}
	var walk func(n *models.NodeJSON)
	walk = func(n *models.NodeJSON) {
		for i := range n.Children {
			child := &n.Children[i]
			// A nested record scope owns its own subtree. Claiming a field from
			// inside one binds it to the wrong row AND hides the damage: the
			// inspector resolves the NEAREST scope, so it shows that field as
			// unbound while this binding drives it.
			if child.ID != scopeID && recordForTarget(doc, child.ID) != nil {
				continue
			}
			// A widget with no bindable input is structure, not a field: it is
			// passed over without comment, however it is named.
			in, isField := valueSinkInput(reg, child.Type)
			c, named := matchColumn(byKey, child.ID)
			switch {
			// A function-bound field already has its value — the seeder deals
			// in columns and must not stack a second binding beside it.
			// targetBound covers property-addressed bindings too: any value
			// source on the widget means it is spoken for.
			case !isField || !named || targetBound(rb, child.ID) || taken[c.Name]:
			case !columnMatchesInput(c.Base, in.Type):
				rep.Mismatched = append(rep.Mismatched, seedMismatch{Target: child.ID, Column: c.Name, Base: c.Base})
			default:
				claims = append(claims, claim{child.ID, c.Name, child.Type})
				claimants[c.Name]++
			}
			walk(child)
		}
	}
	walk(scope)

	for _, cl := range claims {
		if claimants[cl.column] > 1 {
			rep.Ambiguous = append(rep.Ambiguous, cl.column)
			continue
		}
		b := models.RecordFieldBinding{Target: cl.target, Column: cl.column}
		if prop := primaryProperty(cl.typ); prop != "" {
			b.Field = prop
		}
		if apply {
			rb.Fields = append(rb.Fields, b)
		}
		rep.Bound = append(rep.Bound, b)
	}
	rep.Ambiguous = dedupeStrings(rep.Ambiguous)
	rep.Unshown = unshownColumns(rb, columns)
	return rep
}

// columnsByKey indexes columns by their match key, and reports the names it
// had to withdraw: two columns of one table folding together ("file_path"
// beside "filePath") make that name unusable, because an id naming either
// can't say which it meant.
func columnsByKey(columns []schemaColumn) (map[string][]schemaColumn, []string) {
	byKey := make(map[string][]schemaColumn, len(columns))
	for _, c := range columns {
		k := bindNameKey(c.Name)
		byKey[k] = append(byKey[k], c)
	}
	var ambiguous []string
	for k, cs := range byKey {
		if len(cs) > 1 {
			for _, c := range cs {
				ambiguous = append(ambiguous, c.Name)
			}
			delete(byKey, k)
		}
	}
	return byKey, ambiguous
}

// matchColumn resolves a widget id to the column it names: the folded id, or
// failing that the same key with pagegen's "-input" suffix removed. The suffix
// is only ever a fallback, so a table that really does have an "input" column
// still wins on its own name.
func matchColumn(byKey map[string][]schemaColumn, id string) (schemaColumn, bool) {
	k := bindNameKey(id)
	if cs, ok := byKey[k]; ok {
		return cs[0], true
	}
	if trimmed := strings.TrimSuffix(k, "input"); trimmed != k && trimmed != "" {
		if cs, ok := byKey[trimmed]; ok {
			return cs[0], true
		}
	}
	return schemaColumn{}, false
}

// unshownColumns lists the columns no field binding displays. It is the half of
// the report nothing else can surface: an unbound WIDGET is visible on the
// canvas, an unbound COLUMN is invisible everywhere.
func unshownColumns(rb *models.RecordBinding, columns []schemaColumn) []string {
	shown := make(map[string]bool, len(rb.Fields))
	for _, f := range rb.Fields {
		shown[f.Column] = true
		// A field bound to "owner.name" displays the owner, so the ownerId it
		// crosses is shown too. Reporting the raw key as missing sends the
		// author looking for a field to add for something already on screen —
		// and on a table of foreign keys that is most of the report.
		if fk, _, ok := splitRelationPath(f.Column, columns); ok {
			shown[fk.Name] = true
		}
	}
	var out []string
	for _, c := range columns {
		if !shown[c.Name] {
			out = append(out, c.Name)
		}
	}
	return out
}

// dedupeStrings drops repeats, keeping first-seen order.
func dedupeStrings(ss []string) []string {
	if len(ss) < 2 {
		return ss
	}
	seen := make(map[string]bool, len(ss))
	out := ss[:0]
	for _, s := range ss {
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// seedRenamedRecordField applies the naming convention to a widget that was
// just renamed inside a record scope — the gesture the convention exists to
// serve, and the one it used to miss: typing a column's name onto a control
// already sitting in a bound form is exactly the moment it should bind. Call it
// after the rename has landed in the document (the binding, if any, has already
// moved to newID). Reports whether the widget's binding changed.
//
// It touches only the renamed widget. A seeding pass over the whole scope would
// also re-bind a control the author had deliberately cleared, which no rename
// of a different widget should do.
//
// The awkward case is that ids arrive a keystroke at a time, so typing
// "identifier" passes through "id" — a real column on nearly every table. That
// is why the first thing this does is give BACK a binding that says exactly
// what the old name said: such a binding is the old name's, whether the
// convention wrote it or the author did, and it goes when the name does.
// Anything else — a widget called "summary" bound to "title" — is the author
// disagreeing with the convention on purpose, and is left alone.
func seedRenamedRecordField(doc *models.Document, reg *catalog.Registry, oldID, newID string, columnsFor func(table string) []schemaColumn) bool {
	if doc == nil || reg == nil || columnsFor == nil {
		return false
	}
	rb := enclosingRecordScope(doc, newID)
	if rb == nil {
		return false
	}
	table := rb.QueryField()
	if table == "" {
		return false
	}
	byKey, _ := columnsByKey(columnsFor(table))
	changed := false

	if cur := fieldColumn(rb, newID); cur != "" {
		was, ok := matchColumn(byKey, oldID)
		if !ok || was.Name != cur {
			return false // the author's binding, not the old name's
		}
		changed = setFieldBinding(doc, rb.Target, newID, "")
	}

	c, hit := matchColumn(byKey, newID)
	if !hit {
		return changed
	}
	// One column can't be two controls by convention: whoever holds it keeps it.
	for _, f := range rb.Fields {
		if f.Column == c.Name && f.Target != newID {
			return changed
		}
	}
	node := doc.FindByID(newID)
	if node == nil {
		return changed
	}
	in, ok := valueSinkInput(reg, node.Type)
	if !ok || !columnMatchesInput(c.Base, in.Type) {
		return changed
	}
	return setFieldBinding(doc, rb.Target, newID, c.Name) || changed
}

// applyRecordTable points scopeID's record scope at table — the whole effect of
// picking one in the inspector's Record combo. An empty table clears the scope.
// Otherwise the field bindings the new table can still honour are kept, the rest
// dropped, and the naming convention seeds whatever is now unbound. Reports
// whether anything changed.
//
// Order matters: the stale bindings have to go BEFORE seeding, because seeding
// never overwrites an existing binding — a widget still holding an old table's
// column would keep it and never be re-seeded against the new one.
func applyRecordTable(doc *models.Document, reg *catalog.Registry, scopeID, table string, columnsFor func(string) []schemaColumn) bool {
	if !setRecordSource(doc, scopeID, table) {
		return false
	}
	if table == "" || columnsFor == nil {
		return true
	}
	cols := columnsFor(table)
	retargetRecordFields(doc, scopeID, cols, columnsFor)
	seedRecordFields(doc, reg, scopeID, cols)
	// Last: the bindings that survived the retarget and the ones seeding just
	// wrote both need their option source settled against the NEW table.
	refreshRecordFieldOptions(doc, scopeID, cols, columnsFor)
	return true
}

// WorkflowState is one workflow state a ticket-bound stepper seeds a step
// for: the state's id (the step's key) and its display name (the step's
// label), in rail order.
type WorkflowState struct {
	ID   string
	Name string
}

// orderedRailStates lays a workflow graph out as a stepper rail: entry states
// (no incoming edge) first, breadth-first along outgoing edges, then anything
// unreachable — a cycle with no entry, a detached state — by name. All
// orderings are sorted by name, so the same workflow always seeds the same
// rail. Note FetchGraph names edges by state NAME while keying states by ID,
// so the walk runs on names and resolves ids at the end.
func orderedRailStates(g workflowgraph.Graph) []WorkflowState {
	if len(g.States) == 0 {
		return nil
	}
	idOfName := map[string]string{}
	for id, st := range g.States {
		name := st.Name
		if name == "" {
			name = id
		}
		if _, taken := idOfName[name]; !taken {
			idOfName[name] = id
		}
	}
	outgoing := map[string][]string{}
	incoming := map[string]bool{}
	for _, e := range g.Edges {
		outgoing[e.From] = append(outgoing[e.From], e.To)
		incoming[e.To] = true
	}
	for _, tos := range outgoing {
		sort.Strings(tos)
	}
	var starts []string
	for name := range idOfName {
		if !incoming[name] {
			starts = append(starts, name)
		}
	}
	sort.Strings(starts)

	var order []string
	seen := map[string]bool{}
	for _, s := range starts {
		for queue := []string{s}; len(queue) > 0; {
			name := queue[0]
			queue = queue[1:]
			if seen[name] {
				continue
			}
			if _, ok := idOfName[name]; !ok {
				continue
			}
			seen[name] = true
			order = append(order, name)
			queue = append(queue, outgoing[name]...)
		}
	}
	var rest []string
	for name := range idOfName {
		if !seen[name] {
			rest = append(rest, name)
		}
	}
	sort.Strings(rest)
	order = append(order, rest...)

	out := make([]WorkflowState, 0, len(order))
	for _, name := range order {
		out = append(out, WorkflowState{ID: idOfName[name], Name: name})
	}
	return out
}

// titleCaseStepLabel renders a workflow state name as a step label:
// underscore/space-separated words, first letter up, the rest down —
// "baseline" becomes "Baseline", "needs_verification" becomes
// "Needs Verification". Mirrors cards.prettyStateName, the reference
// rendering for state names elsewhere in the designer.
func titleCaseStepLabel(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool { return r == '_' || r == ' ' })
	for i, w := range words {
		r := []rune(w)
		if len(r) == 0 {
			continue
		}
		words[i] = string(unicode.ToUpper(r[0])) + strings.ToLower(string(r[1:]))
	}
	return strings.Join(words, " ")
}

// missingStepperStates returns the states with no step carrying their id on
// the stepper's children yet. Unkeyed (hand-built) steps never cover a state —
// matching by label would claim a state for a step that navigates nowhere, and
// the next sync would jump past it.
func missingStepperStates(doc *models.Document, stepperID string, states []WorkflowState) []WorkflowState {
	node := doc.FindByID(stepperID)
	if node == nil || len(states) == 0 {
		return nil
	}
	covered := map[string]bool{}
	for _, ch := range node.Children {
		if key, _ := ch.Props["stepKey"].(string); key != "" {
			covered[key] = true
		}
	}
	var out []WorkflowState
	for _, st := range states {
		if st.ID == "" || covered[st.ID] {
			continue
		}
		out = append(out, st)
	}
	return out
}

// seedStepperSteps appends one Container step child per missing workflow
// state — title-cased label from the state name, key from the state id — so
// a freshly bound ticket stepper is ready to fill out. Existing steps (keyed
// or hand-built) are kept in place; only gaps are filled, in rail order.
// Steps whose label is still the pristine auto-seed (byte-equal to the raw
// state name) are upgraded to title case too — a renamed label is the
// author's and is never touched. Returns how many steps were added.
func seedStepperSteps(doc *models.Document, stepperID string, states []WorkflowState) int {
	node := doc.FindByID(stepperID)
	if node == nil || node.Type != "Stepper" {
		return 0
	}
	added := 0
	for _, st := range missingStepperStates(doc, stepperID, states) {
		id := stepperID + "-step-" + st.ID
		for i := 1; doc.FindByID(id) != nil; i++ {
			id = fmt.Sprintf("%s-step-%s-%d", stepperID, st.ID, i)
		}
		name := st.Name
		if name == "" {
			name = st.ID
		}
		if !doc.AddChild(stepperID, models.NodeJSON{
			Type: "Container",
			ID:   id,
			Props: map[string]interface{}{
				"layout":    "Vertical",
				"stepLabel": titleCaseStepLabel(name),
				"stepKey":   st.ID,
			},
		}) {
			return added
		}
		added++
	}
	fixStepperStepLabels(doc, stepperID, states)
	return added
}

// mislabeledStepperSteps lists keyed steps whose label still folds to the
// raw state name without being title-cased — pristine auto-seeds due an
// upgrade. A renamed label folds differently and never appears here, so the
// author's wording is never rewritten. Maps child index to the wanted label.
func mislabeledStepperSteps(doc *models.Document, stepperID string, states []WorkflowState) map[int]string {
	out := map[int]string{}
	node := doc.FindByID(stepperID)
	if node == nil {
		return out
	}
	rawByID := make(map[string]string, len(states))
	for _, st := range states {
		if st.ID != "" {
			rawByID[st.ID] = st.Name
		}
	}
	for i := range node.Children {
		ch := &node.Children[i]
		key, _ := ch.Props["stepKey"].(string)
		raw, ok := rawByID[key]
		if !ok || raw == "" {
			continue
		}
		if want := titleCaseStepLabel(raw); want != "" {
			if lbl, _ := ch.Props["stepLabel"].(string); lbl != want && bindNameKey(lbl) == bindNameKey(raw) {
				out[i] = want
			}
		}
	}
	return out
}

// fixStepperStepLabels upgrades pristine auto-seeded step labels to title
// case (see mislabeledStepperSteps). Returns how many labels were fixed.
func fixStepperStepLabels(doc *models.Document, stepperID string, states []WorkflowState) int {
	node := doc.FindByID(stepperID)
	if node == nil {
		return 0
	}
	fixes := mislabeledStepperSteps(doc, stepperID, states)
	for i, want := range fixes {
		ch := &node.Children[i]
		if ch.Props == nil {
			ch.Props = map[string]interface{}{}
		}
		ch.Props["stepLabel"] = want
	}
	return len(fixes)
}

// retargetRecordFields drops the field bindings whose column the scope's new
// table doesn't have. A field binding is a column NAME, so re-pointing a scope
// from one table to another leaves every binding naming a column of the old
// one: the generated single-row query then selects fields that don't exist and
// the form fails at runtime, two clicks and a save away from the cause.
// Columns the two tables share stay bound — retargeting "tickets" to "archived
// tickets" shouldn't make the user rebuild the form. A relationship path
// survives on the same terms: the new table must carry the same foreign key AND
// the far side the same field, checked through columnsFor (nil = local columns
// only, so a path can't be verified and doesn't survive). Returns how many
// bindings were dropped.
func retargetRecordFields(doc *models.Document, scopeID string, columns []schemaColumn, columnsFor func(table string) []schemaColumn) int {
	rb := recordForTarget(doc, scopeID)
	if rb == nil || len(rb.Fields) == 0 {
		return 0
	}
	// No columns is the schema saying "I don't know", not "the table is empty".
	// The table list and the per-table columns are two independent best-effort
	// loads, each cached separately and each nil on any failure, so the combo
	// routinely offers a table whose columns can't be read. Dropping every
	// binding on that would discard the author's work over a network blip, with
	// nothing on screen to say it happened.
	if len(columns) == 0 {
		return 0
	}
	has := make(map[string]bool, len(columns))
	for _, c := range columns {
		has[c.Name] = true
	}
	survives := func(column string) bool {
		if has[column] {
			return true
		}
		if columnsFor == nil {
			return false
		}
		fk, tail, ok := splitRelationPath(column, columns)
		if !ok {
			return false
		}
		for _, rc := range columnsFor(fk.FKTable) {
			if rc.Name == tail {
				return true
			}
		}
		return false
	}
	kept := make([]models.RecordFieldBinding, 0, len(rb.Fields))
	for _, f := range rb.Fields {
		if !survives(f.Column) {
			continue
		}
		kept = append(kept, f)
	}
	dropped := len(rb.Fields) - len(kept)
	rb.Fields = kept
	return dropped
}

// --- scope + capability resolution -------------------------------------------

// nodeAncestors returns the ids of nodeID's ancestors, root-first, ending at
// its immediate parent (empty when the node is the root or absent).
func nodeAncestors(doc *models.Document, nodeID string) []string {
	if doc == nil {
		return nil
	}
	var found []string
	var walk func(n *models.NodeJSON, trail []string) bool
	walk = func(n *models.NodeJSON, trail []string) bool {
		if n.ID == nodeID {
			found = append([]string(nil), trail...)
			return true
		}
		next := append(trail, n.ID)
		for i := range n.Children {
			if walk(&n.Children[i], next) {
				return true
			}
		}
		return false
	}
	walk(&doc.Root, nil)
	return found
}

// enclosingRecordScope returns the nearest ancestor record binding of nodeID,
// or nil when the node is not inside a record scope.
func enclosingRecordScope(doc *models.Document, nodeID string) *models.RecordBinding {
	// Self first: a scope container may feed its own properties (a
	// record-scoped Accordion titled by its row), not only its descendants'.
	if rb := recordForTarget(doc, nodeID); rb != nil {
		return rb
	}
	ancestors := nodeAncestors(doc, nodeID)
	for i := len(ancestors) - 1; i >= 0; i-- {
		if rb := recordForTarget(doc, ancestors[i]); rb != nil {
			return rb
		}
	}
	return nil
}

// masterKeyCandidates returns the ids of widgets that expose a "selectedRow"
// output — the list/tree widgets a record scope can key off. exclude drops the
// scope container itself.
func masterKeyCandidates(doc *models.Document, reg *catalog.Registry, exclude string) []string {
	var out []string
	var walk func(n *models.NodeJSON)
	walk = func(n *models.NodeJSON) {
		if n.ID != exclude && reg.Get(n.Type) != nil {
			for _, o := range reg.Get(n.Type).Outputs {
				if o.Field == "selectedRow" {
					out = append(out, n.ID)
					break
				}
			}
		}
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	if doc != nil {
		walk(&doc.Root)
	}
	return out
}

// canBeRecordScope reports whether a node can host a record scope: any
// container, plus the document root whatever its type.
//
// The root is included unconditionally because "this whole widget shows one
// record" is the common authoring shape — a detail form's root sets the
// resource and its fields route columns. It also can't be decided from the
// type alone: a project widget (cards.CreateTicket) is registered as an opaque atom
// with AcceptsChildren=false so it drops onto other pages as a single node,
// and that registration wins over the root stand-in when its OWN
// .glimmer.go is opened. Keying off the type there left the root of every
// garnish widget unscopeable — and with no scope, none of its fields could
// offer "Bind field" either, which read as the record UX being absent.
func canBeRecordScope(doc *models.Document, reg *catalog.Registry, node *models.NodeJSON) bool {
	if node == nil {
		return false
	}
	if doc != nil && node.ID == doc.Root.ID {
		return true
	}
	e := reg.Get(node.Type)
	return e != nil && e.AcceptsChildren
}

// valueSinkInput returns the node type's primary bindable input (the field a
// record column populates) and whether it has one.
func valueSinkInput(reg *catalog.Registry, nodeType string) (catalog.BindInput, bool) {
	e := reg.Get(nodeType)
	if e == nil || len(e.Inputs) == 0 {
		return catalog.BindInput{}, false
	}
	return e.Inputs[0], true
}

// columnMatchesInput reports whether a column of DSL base type can populate a
// field whose input takes inputType. A string sink accepts anything (AsString
// coerces); numeric/bool sinks require a matching base.
func columnMatchesInput(base, inputType string) bool {
	switch inputType {
	case "string":
		return true
	case "int", "float64":
		switch base {
		case "int", "bigint", "float", "float64", "numeric", "decimal", "real":
			return true
		}
		return false
	case "bool":
		return base == "bool"
	}
	return false
}

// --- section builders --------------------------------------------------------

// noneOption is the entry that CLEARS a record picker. It exists to be picked,
// not to be displayed: an unset picker shows blank, the way the icon picker
// does (iconPickerCell sets the combo's value to "", which selects nothing).
//
// The two are easy to conflate, and getting it wrong is quiet — a combo sitting
// at index 0 reads "(none)" as though that were a value someone chose, rather
// than as the field being empty.
const noneOption = "(none)"

// selectOption points cmb at current, or at nothing when current is unset or no
// longer offered. ComboBox treats Selected = -1 as "nothing selected" and
// renders the trigger blank, which is what an empty field looks like everywhere
// else in the inspector.
func selectOption(cmb *inputs.ComboBox, opts []string, current string) {
	cmb.Selected = indexOfString(opts, current)
}

// buildRecordSection renders the inspector's "Record" section for a container:
// a table combo binding the container to one row as a record scope, and (once a
// table is bound) a "Record from" combo choosing the master widget whose
// selected row supplies the id. Returns nil for a non-container node.
//
// columnsFor supplies the chosen table's schema columns so that binding a table
// can seed field bindings by the naming convention (seedRecordFields); nil skips
// seeding. Stepper step syncing lives in the Configure-data wizard, not here:
// binding a table in the inspector must never restructure the rail.
func buildRecordSection(doc *models.Document, node *models.NodeJSON, reg *catalog.Registry, tables []string, columnsFor func(table string) []schemaColumn, onChange func()) core.Widget {
	if !canBeRecordScope(doc, reg, node) {
		return nil
	}
	sec := NewRecordScopeSection()
	tableCmb, _ := core.FindByID(sec, "ed_recordSource").(*inputs.ComboBox)
	masterCmb, _ := core.FindByID(sec, "ed_recordFrom").(*inputs.ComboBox)
	triggerCmb, _ := core.FindByID(sec, "ed_recordTrigger").(*inputs.ComboBox)
	seedBox, _ := core.FindByID(sec, "ed_recordSeed").(*inputs.Container)

	current := recordSourceField(doc, node.ID)
	tableOpts := append([]string{noneOption}, tables...)
	if current != "" && indexOfString(tableOpts, current) < 0 {
		tableOpts = append(tableOpts, current)
	}
	tableCmb.SetOptions(tableOpts)
	tableCmb.SetValue(current)
	tableCmb.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		table := ev.Value
		if table == noneOption {
			table = ""
		}
		if applyRecordTable(doc, reg, node.ID, table, columnsFor) && onChange != nil {
			onChange() // rebuilds the inspector, revealing/hiding the master combo
		}
	})

	// The master picker only makes sense once the container is a record scope,
	// and only when a master exists to pick: with no widget exposing a
	// selectable row it could offer nothing but "(none)", so it stays
	// hidden rather than confusing (no dead controls).
	if rb := recordForTarget(doc, node.ID); rb != nil {
		masters := masterKeyCandidates(doc, reg, node.ID)
		curMaster := recordKeyMaster(rb)
		if len(masters) > 0 || curMaster != "" {
			masterOpts := append([]string{noneOption}, masters...)
			if curMaster != "" && indexOfString(masterOpts, curMaster) < 0 {
				masterOpts = append(masterOpts, curMaster)
			}
			masterCmb.SetOptions(masterOpts)
			selectOption(masterCmb, masterOpts, curMaster)
			masterCmb.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
				m := ev.Value
				if m == noneOption {
					m = ""
				}
				if setRecordKey(doc, node.ID, m, recordKeyField(rb)) && onChange != nil {
					onChange()
				}
			})
			masterCmb.SetVisible(true)
		}

		// The trigger picker only makes sense once a master is chosen: it flips
		// the scope's key between the master's selection and its activation
		// (double-click) output — the latter is the "open the row in a detail
		// dialog" flow. Hidden without a master (no dead control).
		if curMaster != "" {
			const onActivateLabel = "Double-click" // the declared second option
			if recordKeyField(rb) == recordKeyOnActivate {
				triggerCmb.Selected = 1
			}
			triggerCmb.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
				field := recordKeyOnSelect
				if ev.Value == onActivateLabel {
					field = recordKeyOnActivate
				}
				if setRecordKey(doc, node.ID, curMaster, field) && onChange != nil {
					onChange()
				}
			})
			triggerCmb.SetVisible(true)
		}

		if columnsFor != nil {
			if cols := columnsFor(rb.QueryField()); len(cols) > 0 {
				fillRecordSeed(sec, doc, reg, node.ID, cols, onChange)
				seedBox.SetVisible(true)
			}
		}
	}
	return sec
}

// buildRecordSeedRow renders the naming convention's controls for a bound
// record scope: the action that seeds every unbound control whose id names a
// column, and the standing report of what the convention noticed but would not
// decide. It is the Record section's ed_recordSeed container, filled.
func buildRecordSeedRow(doc *models.Document, reg *catalog.Registry, scopeID string, columns []schemaColumn, onChange func()) core.Widget {
	sec := NewRecordScopeSection()
	fillRecordSeed(sec, doc, reg, scopeID, columns, onChange)
	return core.FindByID(sec, "ed_recordSeed")
}

// fillRecordSeed fills the section's seed controls from the document.
//
// The report is recomputed on each inspector rebuild rather than shown once
// after a seed, because all of it is true of the document as it stands — an
// ambiguous name and an unshown column stay true until someone changes them,
// and a message that appears once and scrolls away is how they get missed. The
// button follows the same rule in the other direction: with nothing left to
// seed there is nothing for it to do, so it stays hidden.
func fillRecordSeed(s *RecordScopeSection, doc *models.Document, reg *catalog.Registry, scopeID string, columns []schemaColumn, onChange func()) {
	rep := previewRecordSeed(doc, reg, scopeID, columns)

	if n := len(rep.Bound); n > 0 {
		btn, _ := core.FindByID(s, "ed_recordSeedBtn").(*inputs.Button)
		btn.SetText(fmt.Sprintf("Bind %s by name", plural(n, "field")))
		btn.SubscribeClicked(func() {
			if len(seedRecordFieldsReport(doc, reg, scopeID, columns).Bound) > 0 && onChange != nil {
				onChange()
			}
		})
		btn.SetVisible(true)
	}
	notes := recordSeedNotes(rep)
	texts := make([]string, 0, len(notes))
	for _, note := range notes {
		texts = append(texts, note.text)
	}
	s.notes.SetAll(texts)
	notesBox, _ := core.FindByID(s, "ed_recordSeedNotes").(*inputs.Container)
	notesBox.SetVisible(len(notes) > 0)
}

// seedNote is one line of a scope's standing report.
type seedNote struct {
	id   string // distinct per line, so the labels get distinct widget ids
	text string
}

// recordSeedNotes renders a report as the lines shown under the scope. Only
// non-empty parts produce a line, and the unshown-columns list is capped: a
// wide table would otherwise push everything else off the panel, and past the
// first few names the point ("this form doesn't show most of the row") is
// already made.
func recordSeedNotes(rep seedReport) []seedNote {
	var out []seedNote
	if len(rep.Ambiguous) > 0 {
		out = append(out, seedNote{"ambiguous", "Ambiguous: " + strings.Join(rep.Ambiguous, ", ") +
			" — more than one thing claims that name, so bind those by hand."})
	}
	for _, m := range rep.Mismatched {
		out = append(out, seedNote{"mismatch" + m.Target, fmt.Sprintf(
			"%s names the %s column %q, which it can't show — rename it or use a control that can.",
			m.Target, m.Base, m.Column)})
	}
	if len(rep.Unshown) > 0 {
		const maxNames = 6
		names := rep.Unshown
		suffix := ""
		if len(names) > maxNames {
			suffix = fmt.Sprintf(" +%d more", len(names)-maxNames)
			names = names[:maxNames]
		}
		out = append(out, seedNote{"unshown", "Not shown: " + strings.Join(names, ", ") + suffix})
	}
	return out
}

// relationOptions is one foreign key's contribution to the field picker: the
// relationship's display name (the group subheader) and the dotted paths it
// offers, in schema order.
type relationOptions struct {
	name  string
	paths []string
}

// recordFieldOptions splits the bindable field paths for one record scope into
// the table's own columns and, per foreign key, the far side's. Both halves are
// filtered to what the widget's input can actually show, so a Switch is never
// offered a text column — the same gate the flat list always applied, extended
// across the join.
//
// columnsFor may be nil (no schema connection), in which case only local
// columns are offered — the picker degrades to what it was rather than showing
// relationships it can't resolve.
func recordFieldOptions(columns []schemaColumn, columnsFor func(table string) []schemaColumn, in catalog.BindInput) (local []string, related []relationOptions) {
	for _, c := range columns {
		if columnMatchesInput(c.Base, in.Type) {
			local = append(local, c.Name)
		}
	}
	if columnsFor == nil {
		return local, nil
	}
	for _, fk := range columns {
		if !fk.IsFK || fk.FKTable == "" {
			continue
		}
		rel := relationOptions{name: relationshipName(fk.Name)}
		for _, rc := range relationPathFields(columnsFor(fk.FKTable)) {
			if !columnMatchesInput(rc.Base, in.Type) {
				continue
			}
			rel.paths = append(rel.paths, relationPath(fk.Name, rc.Name))
		}
		// A relationship with nothing this widget can show is left out entirely:
		// an empty group is a subheader over no options.
		if len(rel.paths) > 0 {
			related = append(related, rel)
		}
	}
	return local, related
}

// containsOption reports whether any relationship offers path.
func containsOption(related []relationOptions, path string) bool {
	for _, rel := range related {
		if indexOfString(rel.paths, path) >= 0 {
			return true
		}
	}
	return false
}

// funcOption is one registry function offered for a widget input: the combo
// label plus the call it authors, with args pre-seeded.
type funcOption struct {
	label string
	call  models.FuncCall
}

// funcCallLabel renders a stored call the way the options read — `ƒ
// name(arg, …)` — so a current binding matches its option exactly, and a
// stale one (hand-edited args, withdrawn function) still reads as what it
// is instead of vanishing.
func funcCallLabel(call models.FuncCall) string {
	return fmt.Sprintf("ƒ %s(%s)", call.Func, strings.Join(call.Args, ", "))
}

// recordFuncOptions lists the registry functions a widget input can show,
// one option each, with args seeded from the first type-matching scope
// columns. A function with an unmatchable arg is unofferable — the dialog
// equivalent of compatRowWidgets' typed gate, so authoring a call the
// query cannot feed is impossible, not an error to handle later.
func recordFuncOptions(columns []schemaColumn, in catalog.BindInput) []funcOption {
	var out []funcOption
	for _, def := range datasetio.MatchingFuncs(in.Type) {
		args := make([]string, 0, len(def.Args))
		ok := true
		for _, at := range def.Args {
			col, found := firstColumnOfType(columns, at, args)
			if !found {
				ok = false
				break
			}
			args = append(args, col)
		}
		if !ok {
			continue
		}
		call := models.FuncCall{Func: def.Name, Args: args}
		out = append(out, funcOption{label: funcCallLabel(call), call: call})
	}
	return out
}

// firstColumnOfType returns the first scope column the arg type can show
// that isn't already taken by an earlier arg — two args never share one
// column, so (name, name) degrades to (name, …next match) instead of
// reading one column twice.
func firstColumnOfType(columns []schemaColumn, argType string, taken []string) (string, bool) {
	for _, c := range columns {
		if c.Name == "" || indexOfString(taken, c.Name) >= 0 {
			continue
		}
		if columnMatchesInput(c.Base, argType) {
			return c.Name, true
		}
	}
	return "", false
}

// bindableProps returns the node's type's bindable properties: its
// Fields-list string, icon, bool, and whole-number members, in declared
// order. These are the slots a record column (or value function) can feed;
// features and style never appear here. (Color/dim properties stay
// code-driven: binding style would reopen the variant fight with no chip
// or precedence story on that side.)
//
// List-valued members (a []string Options list, a map selection) are not
// bindable properties even when their FieldType is string: they hold an
// option list, not a scalar a column can feed (emitFieldBinding refuses
// them for the same reason). Skipping them here keeps a selector's bind
// owned by its scalar input — e.g. a Checkbox binds its Checked bool in
// its Fields row instead of yielding to an Options list the per-property
// cells could never feed.
func bindableProps(nodeType string) []glimcat.FieldSpec {
	e, ok := glimcat.Get(nodeType)
	if !ok {
		return nil
	}
	var out []glimcat.FieldSpec
	for _, f := range e.Fields {
		if f.Type != glimcat.FieldString && f.Type != glimcat.FieldIcon && f.Type != glimcat.FieldBool && f.Type != glimcat.FieldInt {
			continue
		}
		if f.Default != nil && defaultIsList(f.Default) {
			continue
		}
		out = append(out, f)
	}
	return out
}

// defaultIsList reports whether a catalog default carries a list value: its
// schema Go type begins with "[".
func defaultIsList(v any) bool {
	return v != nil && strings.HasPrefix(widgetschema.GoTypeOf(v), "[")
}

// propBindable reports whether field is one of nodeType's bindable
// properties (Fields-list strings, icons, bools, and whole numbers) — the
// gate keeping the Inspector's bind cells to properties a record column
// or ƒ can actually feed.
func propBindable(nodeType, field string) bool {
	for _, p := range bindableProps(nodeType) {
		if p.Name == field {
			return true
		}
	}
	return false
}

// primaryProperty resolves a type's primary input to the Fields property it
// feeds — datasetio.PrimaryProperty, the authoritative input→property
// address the seeder writes and the chip display reads.
func primaryProperty(nodeType string) string {
	return datasetio.PrimaryProperty(nodeType)
}

// buildFieldBindSection renders the "Bind field" combo for a value-sink widget
// inside a record scope: the scope table's own columns plus one level of
// relationship paths, filtered to those the widget's input can show. Returns
// nil unless the node is a value sink sitting in a scope.
//
// A type with bindable properties (a Fields list) binds per property from
// the Fields tree's bind cells instead (commitPropertyValue) — strings
// through free-solo combos, bools through the Checked row's checkbox plus
// column picker — one widget must never offer two paths to the same slot,
// so this combo yields there.
//
// columns is the scope table's bindable columns; columnsFor resolves any other
// table's, so a foreign key can offer the far side's fields as dotted paths
// (ownerId → "owner.name"). That is how a detail form shows a name instead of a
// uuid, and the runtime already carries it end to end: the projection nests a
// dotted path into a sub-selection and the field reads it back with
// gqlsource.RecordValue. One level only — relationPathFields drops the far
// side's own keys, which also stops a cycle.
//
// Joined fields are visibly not local: when any relation contributes options,
// the list groups, with the table's own fields under its name and each
// relationship's under its own (a ComboBox group is a non-interactive
// subheader). A scope whose table has no foreign keys renders the flat list it
// always did.
func buildFieldBindSection(doc *models.Document, node *models.NodeJSON, reg *catalog.Registry, scope *models.RecordBinding, columns []schemaColumn, columnsFor func(table string) []schemaColumn, onChange func()) core.Widget {
	if node == nil || scope == nil {
		return nil
	}
	in, ok := valueSinkInput(reg, node.Type)
	if !ok {
		return nil // no dead control — only widgets that can display a value
	}
	if len(bindableProps(node.Type)) > 0 {
		return nil // per-property "Bind <Prop>" combos own this widget (below)
	}
	opts := []string{noneOption}
	group := map[string]string{}

	current := fieldColumn(scope, node.ID)
	local, related := recordFieldOptions(columns, columnsFor, in)
	// Function options read `ƒ name(arg, …)` with args pre-seeded from the
	// first type-matching columns — the same gate the compat filter
	// applies. A function with an unmatchable arg is unofferable, never a
	// control that authors a broken binding.
	funcOpts := recordFuncOptions(columns, in)
	funcByLabel := map[string]models.FuncCall{}
	for _, fo := range funcOpts {
		funcByLabel[fo.label] = fo.call
	}
	currentFunc := fieldFunc(scope, node.ID)
	currentFuncLabel := ""
	if currentFunc != nil {
		currentFuncLabel = funcCallLabel(*currentFunc)
	}
	// A binding the offered set no longer contains (the schema moved under it,
	// or the scope was re-pointed) is never silently dropped — but it can't ride
	// at the end either, where it would render under the last relationship's
	// subheader and read as one of its fields. It goes straight after "(none)",
	// ungrouped, which is what it is.
	if current != "" && indexOfString(local, current) < 0 && !containsOption(related, current) {
		opts = append(opts, current)
	}
	if currentFuncLabel != "" && funcByLabel[currentFuncLabel].Func == "" {
		opts = append(opts, currentFuncLabel)
	}
	opts = append(opts, local...)
	for _, rel := range related {
		opts = append(opts, rel.paths...)
	}
	for _, fo := range funcOpts {
		opts = append(opts, fo.label)
	}

	if len(related) > 0 {
		for _, c := range local {
			group[c] = scope.QueryField()
		}
		for _, rel := range related {
			for _, p := range rel.paths {
				group[p] = rel.name
			}
		}
		for _, fo := range funcOpts {
			group[fo.label] = "Functions"
		}
	}
	cmb := labelledComboBox("ed_recordField", opts, "Bind field")
	if len(group) > 0 {
		cmb.GroupBy = func(_ int, value string) string { return group[value] }
	}
	selectOption(cmb, opts, current)
	cmb.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		col := ev.Value
		if col == noneOption {
			col = ""
		}
		changed := setFieldBinding(doc, scope.Target, node.ID, col)
		// A field bound to a foreign key holds an id and needs a list to resolve
		// it against, or it renders empty — a control that reads as broken
		// rather than unbound. Done here because this is one of the two moments
		// the schema is in hand (the other is applyRecordTable).
		if refreshRecordFieldOptions(doc, scope.Target, columns, columnsFor) {
			changed = true
		}
		if changed && onChange != nil {
			onChange()
		}
	})
	return cmb
}

// bindTypeFor returns the column-matching input type a bindable property
// binds through: "int" for whole-number properties, "bool" for bools, and
// "string" for everything else (strings accept any column; icons ride the
// string gate). It is the one place the property's FieldType becomes a
// column filter, so the options reader and the commit hook cannot drift.
func bindTypeFor(nodeType, field string) string {
	if e, ok := glimcat.Get(nodeType); ok {
		if spec, ok := e.LookupField(field); ok {
			switch spec.Type {
			case glimcat.FieldInt:
				return "int"
			case glimcat.FieldBool:
				return "bool"
			}
		}
	}
	return "string"
}

// propertyBindOptions lists what a bindable property's free-solo cell
// offers: the scope table's columns plus value functions, gated to
// strings. The same set the old per-property "Bind <Prop>" combos offered
// — now rendered in the Fields tree row itself, so the combos are gone.
func propertyBindOptions(columns []schemaColumn, columnsFor func(table string) []schemaColumn) (options []string, funcs map[string]models.FuncCall) {
	return propertyBindOptionsFor("string", columns, columnsFor)
}

// propertyBindOptionsFor lists what a bindable property's cell offers for
// one input type: the scope table's columns plus value functions, gated
// through columnMatchesInput (bool sinks see bool columns only, string
// sinks see anything AsString coerces). Bool cells render in the Checked
// row itself, so the top "Bind field" combo is gone for them.
func propertyBindOptionsFor(bindType string, columns []schemaColumn, columnsFor func(table string) []schemaColumn) (options []string, funcs map[string]models.FuncCall) {
	in := catalog.BindInput{Field: "property", Type: bindType}
	local, related := recordFieldOptions(columns, columnsFor, in)
	options = append([]string{}, local...)
	for _, rel := range related {
		options = append(options, rel.paths...)
	}
	funcs = map[string]models.FuncCall{}
	for _, fo := range recordFuncOptions(columns, in) {
		options = append(options, fo.label)
		funcs[fo.label] = fo.call
	}
	return options, funcs
}

// commitPropertyValue routes one free-solo commit for a bindable property
// of a widget inside a record scope (scope root included). A ƒ label
// authors a function binding; an offered (or currently-held) column
// authors a column binding; "" clears the binding; anything else is a
// literal — it clears the binding and sets the static prop (an exact match
// with a column name binds; there is no other way to read it). Reports
// whether the document changed.
//
// Bool properties never take a string literal: their static value is the
// Checked row's checkbox (setProp), so this path only binds/unbinds and
// drops any other text rather than writing it into a bool prop. Whole-
// number properties take a numeric literal the same way strings take text
// (parsed to an int prop, unbinding first); any other text is dropped.
//
// The static write lands on node.Props[field] directly — the same address
// the inspector's static editors write through setProp (bindable string,
// icon, and bool props are never the LayoutKind exception).
func commitPropertyValue(doc *models.Document, scope *models.RecordBinding, nodeID, field, value string, columns []schemaColumn, columnsFor func(table string) []schemaColumn) bool {
	if doc == nil || scope == nil {
		return false
	}
	node := doc.FindByID(nodeID)
	if node == nil || !propBindable(node.Type, field) {
		return false // not a bindable property — the cells never offer it
	}
	bindType := bindTypeFor(node.Type, field)
	options, funcs := propertyBindOptionsFor(bindType, columns, columnsFor)
	if call, isFunc := funcs[value]; isFunc {
		changed := setFieldFuncFor(doc, scope.Target, nodeID, field, &call)
		return changed || refreshRecordFieldOptions(doc, scope.Target, columns, columnsFor)
	}
	first := ""
	if n := doc.FindByID(nodeID); n != nil {
		first = primaryProperty(n.Type)
	}
	curCol, _, wasBound := fieldBindingFor(scope, nodeID, field, first)
	if value != "" && (indexOfString(options, value) >= 0 || value == curCol) {
		changed := setFieldBindingFor(doc, scope.Target, nodeID, field, value)
		return changed || refreshRecordFieldOptions(doc, scope.Target, columns, columnsFor)
	}
	if bindType == "bool" {
		// No string literal for a bool prop — anything that isn't an
		// offered column/ƒ is dropped (clearing the field unbinds).
		if value != "" {
			return false
		}
		if wasBound {
			changed := setFieldBindingFor(doc, scope.Target, nodeID, field, "")
			return changed || refreshRecordFieldOptions(doc, scope.Target, columns, columnsFor)
		}
		return false
	}
	if bindType == "int" {
		// A whole-number prop takes a numeric literal (parsed, never the
		// raw string) or nothing: clearing unbinds without writing a
		// static value, and non-numeric text that isn't an offered
		// column/ƒ is dropped rather than written into an int prop.
		if value == "" {
			if wasBound {
				changed := setFieldBindingFor(doc, scope.Target, nodeID, field, "")
				return changed || refreshRecordFieldOptions(doc, scope.Target, columns, columnsFor)
			}
			return false
		}
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return false
		}
		changed := false
		if wasBound {
			changed = setFieldBindingFor(doc, scope.Target, nodeID, field, "")
		}
		if nn := doc.FindByID(nodeID); nn != nil {
			if nn.Props == nil {
				nn.Props = map[string]interface{}{}
			}
			nn.Props[field] = n
			changed = true
		}
		return changed || refreshRecordFieldOptions(doc, scope.Target, columns, columnsFor)
	}
	changed := false
	if wasBound {
		changed = setFieldBindingFor(doc, scope.Target, nodeID, field, "")
	}
	if value != "" || !wasBound {
		if n := doc.FindByID(nodeID); n != nil {
			if n.Props == nil {
				n.Props = map[string]interface{}{}
			}
			n.Props[field] = value
			changed = true
		}
	}
	return changed || refreshRecordFieldOptions(doc, scope.Target, columns, columnsFor)
}

// refreshRecordFieldOptions brings every field binding in a scope into line with
// the column it holds: a foreign key gets a relation picker (the related table
// and the field its rows are labelled by), anything else gets none. Reports
// whether anything changed.
//
// It runs over the WHOLE scope rather than the field just edited, because a
// binding can arrive without passing through the picker — the naming convention
// seeds them, and a re-pointed table keeps the ones both tables share. One pass
// over the scope means every route to a binding ends in the same state, instead
// of the option source being a property of how the binding happened to be made.
//
// A relationship PATH gets none: "assignee.name" already carries the name, so
// there is nothing to resolve. Clearing matters as much as setting — re-pointing
// a field from "assigneeId" to "title" must not leave it fetching users.
func refreshRecordFieldOptions(doc *models.Document, scopeTarget string, columns []schemaColumn, columnsFor func(table string) []schemaColumn) bool {
	rb := recordForTarget(doc, scopeTarget)
	if rb == nil || len(columns) == 0 {
		// No columns is "I can't read the schema", not "the table has none".
		// Settling against that would strip the option source off every field —
		// the same silent loss retargetRecordFields guards against, and from the
		// same cause: two independent best-effort loads, either of which can be
		// nil while the other succeeds.
		return false
	}
	byName := make(map[string]schemaColumn, len(columns))
	for _, c := range columns {
		byName[c.Name] = c
	}
	changed := false
	for i := range rb.Fields {
		if rb.Fields[i].Field != "" && !takesOptions(doc, rb.Fields[i].Target) {
			continue // property-addressed bindings never carry option lists,
			// unless the target renders one (a ComboBox Value bound to a
			// foreign key still needs its picker): a list resolves ids for
			// primary-input controls with dropdowns, not for named properties
		}
		col := rb.Fields[i].Column
		c, known := byName[col]
		// A column this table doesn't have and isn't a path through — a binding
		// mid-re-point, or one the schema moved under. Nothing to decide from,
		// so it keeps whatever it had. A PATH is known to need nothing: the zero
		// column below yields no source, which clears it.
		if !known && !strings.Contains(col, ".") {
			continue
		}
		src := optionSourceFor(c, columnsFor)
		// A transition picker's own value is never in its list, so it needs a
		// separate path to read as — the same (value, display) pair the Tree's
		// in-cell twin carries.
		display := ""
		if models.DropdownKindFor(src) == "transitions" {
			display = relationPath(src.FKField, src.LabelField)
		}
		if sameOptionSource(rb.Fields[i].Options, src) && rb.Fields[i].Display == display {
			continue
		}
		rb.Fields[i].Options = src
		rb.Fields[i].Display = display
		changed = true
	}
	return changed
}

// takesOptions reports whether the widget renders an option list, resolved
// through the document: ComboBox-family pickers do, plain properties don't.
func takesOptions(doc *models.Document, target string) bool {
	if doc == nil {
		return false
	}
	n := doc.FindByID(target)
	if n == nil {
		return false
	}
	e, ok := glimcat.Get(n.Type)
	return ok && e.TakesOptions()
}

// optionSourceFor is the option list a column's field needs, or nil.
func optionSourceFor(c schemaColumn, columnsFor func(table string) []schemaColumn) *models.ColumnFilterSource {
	if !c.IsFK || c.FKTable == "" || columnsFor == nil {
		return nil
	}
	related := columnsFor(c.FKTable)
	// A far side we can't read offers no label field, and a picker labelled by
	// nothing lists blank rows.
	if len(related) == 0 {
		return nil
	}
	return relationSource(c, relationLabelField(related), related)
}

// sameOptionSource compares two option sources by the fields that decide what
// a relation picker fetches and shows. EnumValues is not compared — a record
// field's options are only ever a relation.
func sameOptionSource(a, b *models.ColumnFilterSource) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Kind == b.Kind && a.Table == b.Table && a.LabelField == b.LabelField &&
		a.LabelFallback == b.LabelFallback && a.FKField == b.FKField &&
		a.OptionFilterField == b.OptionFilterField && a.OptionFilterValue == b.OptionFilterValue
}
