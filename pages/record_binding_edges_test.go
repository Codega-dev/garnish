package pages

import (
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/projectwidgets"
)

// The record UX is driven by two INDEPENDENT best-effort schema loads — the
// table list (projectSchemaColumns, via queryTableNames) and the per-table
// columns (projectSchemaFields, via schemaColumnsFor) — each cached separately
// against its own directory guard, and each yielding nil on any network or
// parse failure. So "the combo offers a table whose columns we cannot see" is a
// state the UI genuinely reaches, not a hypothetical. These tests pin what the
// document does there, and in the other half-authored states a designer passes
// through on the way to a bound form.

func recordReg() *catalog.Registry {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	// Primary-only value sinks (no Fields-list properties, so the
	// widget-level Bind field combo renders): SynthText takes strings,
	// SynthBool takes bools.
	reg.Register(&catalog.Entry{Type: "SynthText", Inputs: []catalog.BindInput{{Field: "value", Type: "string", Setter: "SetValue"}}})
	reg.Register(&catalog.Entry{Type: "SynthBool", Inputs: []catalog.BindInput{{Field: "value", Type: "bool", Setter: "SetValue"}}})
	return reg
}

// boundColumns reports the scope's field bindings as target → column.
func boundColumns(doc *models.Document, scopeID string) map[string]string {
	rb := recordForTarget(doc, scopeID)
	if rb == nil {
		return nil
	}
	out := map[string]string{}
	for _, f := range rb.Fields {
		out[f.Target] = f.Column
	}
	return out
}

// --- schema unavailable -------------------------------------------------------

// Re-pointing a scope at a table whose columns are UNREADABLE must not drop the
// author's field bindings. The retarget rule ("a binding naming a column the new
// table lacks goes") is sound only when the new table's columns can be seen;
// against an empty list it degrades into "drop everything", and the user watches
// a form they spent an afternoon binding come apart in one click — no message,
// and one undo entry that says "record source".
//
// Keeping them also matches what the picker already does with a binding it can't
// account for: it shows it, ungrouped, rather than discarding it.
func TestApplyRecordTable_KeepsBindingsWhenTheNewTablesColumnsAreUnreadable(t *testing.T) {
	reg := recordReg()
	doc := detailFormDoc()
	setRecordSource(doc, "detail-card", "tickets")
	seedRecordFields(doc, reg, "detail-card", ticketColumns)
	before := boundColumns(doc, "detail-card")
	if len(before) == 0 {
		t.Fatal("precondition: seeding bound nothing")
	}

	// The table list resolved; the column map did not.
	blind := func(string) []schemaColumn { return nil }
	if !applyRecordTable(doc, reg, "detail-card", "bugs", blind) {
		t.Fatal("applyRecordTable reported no change when the table moved")
	}

	if got := recordSourceField(doc, "detail-card"); got != "bugs" {
		t.Errorf("scope table = %q, want bugs", got)
	}
	if after := boundColumns(doc, "detail-card"); !reflect.DeepEqual(after, before) {
		t.Errorf("field bindings = %v, want them kept as %v — they were dropped on no information", after, before)
	}
}

// Same guard one level down: retargeting against an empty column list is the
// caller saying "I don't know", not "the table has no columns".
func TestRetargetRecordFields_EmptyColumnListDropsNothing(t *testing.T) {
	reg := recordReg()
	doc := detailFormDoc()
	setRecordSource(doc, "detail-card", "tickets")
	seedRecordFields(doc, reg, "detail-card", ticketColumns)
	before := boundColumns(doc, "detail-card")

	if n := retargetRecordFields(doc, "detail-card", nil, nil); n != 0 {
		t.Errorf("dropped %d bindings against an unknown schema, want 0", n)
	}
	if after := boundColumns(doc, "detail-card"); !reflect.DeepEqual(after, before) {
		t.Errorf("bindings = %v, want %v", after, before)
	}
}

// The guard must not blunt the real rule: with the new table's columns in hand,
// a binding it cannot honour still goes.
func TestApplyRecordTable_StillDropsStaleBindingsWhenTheSchemaIsReadable(t *testing.T) {
	reg := recordReg()
	doc := detailFormDoc()
	setRecordSource(doc, "detail-card", "tickets")
	seedRecordFields(doc, reg, "detail-card", ticketColumns)

	// "bugs" has title but neither owner nor archived.
	columnsFor := func(table string) []schemaColumn {
		if table == "bugs" {
			return []schemaColumn{{Name: "title", Base: "string"}}
		}
		return ticketColumns
	}
	applyRecordTable(doc, reg, "detail-card", "bugs", columnsFor)

	got := boundColumns(doc, "detail-card")
	if got["title"] != "title" {
		t.Errorf("a column both tables have was dropped: %v", got)
	}
	if _, ok := got["owner-input"]; ok {
		t.Errorf("a column the new table lacks survived: %v", got)
	}
	if _, ok := got["archived"]; ok {
		t.Errorf("a column the new table lacks survived: %v", got)
	}
}

// --- nested scopes ------------------------------------------------------------

// nestedScopeDoc is the shape a related-list produces: a detail form for one
// row, with a panel inside it bound to a DIFFERENT table (a bug and a comment).
func nestedScopeDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "bug-card"})
	doc.AddChild("bug-card", models.NodeJSON{Type: "TextInput", ID: "title"})
	doc.AddChild("bug-card", models.NodeJSON{Type: "Container", ID: "comment-panel"})
	doc.AddChild("comment-panel", models.NodeJSON{Type: "TextInput", ID: "body"})
	return doc
}

// Seeding an outer scope has to stop at an inner one. The walk covers the whole
// subtree and a nested scope's fields are inside that subtree, so the outer
// scope claims them: the field is then driven by the wrong row, while the
// inspector — which resolves the NEAREST scope — shows it as unbound, so the
// binding doing the damage is not visible anywhere in the UI.
func TestSeeding_StopsAtANestedScope(t *testing.T) {
	reg := recordReg()
	doc := nestedScopeDoc()
	setRecordSource(doc, "bug-card", "bugs")
	setRecordSource(doc, "comment-panel", "comments")

	bugColumns := []schemaColumn{{Name: "title", Base: "string"}, {Name: "body", Base: "string"}}
	seedRecordFields(doc, reg, "bug-card", bugColumns)

	got := boundColumns(doc, "bug-card")
	if got["title"] != "title" {
		t.Errorf("the outer scope's own field was not seeded: %v", got)
	}
	if col, ok := got["body"]; ok {
		t.Errorf("the outer scope claimed %q from the nested scope — the field shows the wrong row's value, and the inspector shows it unbound", col)
	}
}

// The inspector resolves the nearest enclosing scope, so seeding has to agree
// with it: a field inside the inner scope belongs to the inner scope.
func TestSeeding_TheNestedScopeStillSeedsItsOwnFields(t *testing.T) {
	reg := recordReg()
	doc := nestedScopeDoc()
	setRecordSource(doc, "bug-card", "bugs")
	setRecordSource(doc, "comment-panel", "comments")

	seedRecordFields(doc, reg, "comment-panel", []schemaColumn{{Name: "body", Base: "string"}})

	if got := boundColumns(doc, "comment-panel")["body"]; got != "body" {
		t.Errorf("the nested scope did not seed its own field, got %q", got)
	}
	if rb := enclosingRecordScope(doc, "body"); rb == nil || rb.Target != "comment-panel" {
		t.Errorf("enclosingRecordScope(body) = %v, want comment-panel", rb)
	}
}

// --- the standing report ------------------------------------------------------

// A form showing "owner.name" DOES show the owner. Listing ownerId as not-shown
// sends the author looking for a field to add for a column already on screen —
// and on a table of foreign keys that is most of the report, which is how a
// report stops being read at all.
func TestUnshownColumns_ARelationPathCoversItsForeignKey(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "detail-card"})
	doc.AddChild("detail-card", models.NodeJSON{Type: "TextInput", ID: "owner-name"})
	setRecordSource(doc, "detail-card", "tickets")
	setFieldBinding(doc, "detail-card", "owner-name", "owner.name")

	cols := []schemaColumn{
		{Name: "title", Base: "text"},
		{Name: "ownerId", Base: "uuid", IsFK: true, FKTable: "users"},
	}
	got := unshownColumns(recordForTarget(doc, "detail-card"), cols)
	if indexOfString(got, "ownerId") >= 0 {
		t.Errorf("unshown = %v — ownerId is displayed through owner.name", got)
	}
	if indexOfString(got, "title") < 0 {
		t.Errorf("unshown = %v, want it to still name the genuinely unbound title", got)
	}
}

// The report is capped so a wide table can't push the rest of the panel away,
// and says how many it left out rather than trailing off.
func TestRecordSeedNotes_CapsTheUnshownList(t *testing.T) {
	notes := recordSeedNotes(seedReport{
		Unshown: []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"},
	})
	if len(notes) != 1 {
		t.Fatalf("notes = %v, want one line", notes)
	}
	if !strings.Contains(notes[0].text, "+3 more") {
		t.Errorf("note %q does not say how many it omitted", notes[0].text)
	}
}

// The "-input" suffix is pagegen's collision-safe form and only ever a
// fallback: a table that really declares an "input" column keeps its own name.
func TestSeeding_TheInputSuffixNeverBeatsARealColumn(t *testing.T) {
	reg := recordReg()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "detail-card"})
	doc.AddChild("detail-card", models.NodeJSON{Type: "TextInput", ID: "input"})
	setRecordSource(doc, "detail-card", "forms")

	seedRecordFields(doc, reg, "detail-card", []schemaColumn{
		{Name: "input", Base: "text"},
		{Name: "in", Base: "text"},
	})
	if got := boundColumns(doc, "detail-card")["input"]; got != "input" {
		t.Errorf("bound %q, want the table's own \"input\" column", got)
	}
}

// --- scope lifecycle ----------------------------------------------------------

// Clearing the table removes the scope outright, taking its field bindings with
// it — the container is no longer a record scope, so there is nothing left for
// them to be relative to.
func TestApplyRecordTable_ClearingRemovesTheWholeScope(t *testing.T) {
	reg := recordReg()
	doc := detailFormDoc()
	setRecordSource(doc, "detail-card", "tickets")
	seedRecordFields(doc, reg, "detail-card", ticketColumns)

	if !applyRecordTable(doc, reg, "detail-card", "", func(string) []schemaColumn { return ticketColumns }) {
		t.Fatal("clearing the table reported no change")
	}
	if rb := recordForTarget(doc, "detail-card"); rb != nil {
		t.Errorf("the scope survived being cleared: %+v", rb)
	}
	if rb := enclosingRecordScope(doc, "title"); rb != nil {
		t.Errorf("a field still resolves a scope after it was cleared: %+v", rb)
	}
}

// Re-picking the table already bound changes nothing — in particular it must not
// re-run the retarget/seed pass, which would re-bind controls the author had
// deliberately cleared.
func TestApplyRecordTable_RepickingTheSameTableIsANoop(t *testing.T) {
	reg := recordReg()
	doc := detailFormDoc()
	columnsFor := func(string) []schemaColumn { return ticketColumns }
	applyRecordTable(doc, reg, "detail-card", "tickets", columnsFor)
	setFieldBinding(doc, "detail-card", "title", "") // the author clears one

	if applyRecordTable(doc, reg, "detail-card", "tickets", columnsFor) {
		t.Error("re-picking the bound table reported a change")
	}
	if col, ok := boundColumns(doc, "detail-card")["title"]; ok {
		t.Errorf("a cleared field was re-seeded as %q by re-picking the same table", col)
	}
}

// The document root can host a scope whatever its registered type. A garnish
// widget registers as an opaque atom (AcceptsChildren=false) so it drops onto
// other pages as one node — and that registration is what the type lookup finds
// when its OWN file is open, which used to leave the root of every garnish
// widget unscopeable. With no scope its fields can't offer "Bind field" either,
// so the whole record UX reads as missing.
func TestCanBeRecordScope_TheRootIsAlwaysEligible(t *testing.T) {
	reg := recordReg()
	doc := models.New()
	doc.Root.Type = "Label" // an atom by every rule except being the root
	if !canBeRecordScope(doc, reg, &doc.Root) {
		t.Error("the document root is not offered a record scope")
	}

	doc.AddChild("root", models.NodeJSON{Type: "Label", ID: "lbl"})
	if canBeRecordScope(doc, reg, doc.FindByID("lbl")) {
		t.Error("a plain Label that is not the root was offered a record scope")
	}
	if canBeRecordScope(doc, reg, nil) {
		t.Error("a nil node was offered a record scope")
	}
}

// The master picker offers widgets that publish a selected row, and never the
// scope itself.
func TestMasterKeyCandidates_OffersRowPublishersExceptTheScope(t *testing.T) {
	reg := recordReg()
	doc := detailFormDoc()
	got := masterKeyCandidates(doc, reg, "detail-card")

	if indexOfString(got, "tickets-table") < 0 {
		t.Errorf("candidates = %v, want the Table", got)
	}
	if indexOfString(got, "detail-card") >= 0 {
		t.Errorf("candidates = %v — a scope cannot be its own master", got)
	}
	if indexOfString(got, "title") >= 0 {
		t.Errorf("candidates = %v — a TextInput publishes no row", got)
	}
}
