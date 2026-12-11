package pages

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/datasetio"
)

func recordDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Table", ID: "people"})
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "card"})
	doc.AddChild("card", models.NodeJSON{Type: "Label", ID: "name-lbl"})
	return doc
}

func TestSetRecordSource_CreateUpdateRemove(t *testing.T) {
	doc := recordDoc()
	if !setRecordSource(doc, "card", "persons") {
		t.Fatal("create should report a change")
	}
	if recordSourceField(doc, "card") != "persons" {
		t.Errorf("bound table = %q, want persons", recordSourceField(doc, "card"))
	}
	if setRecordSource(doc, "card", "persons") {
		t.Error("re-binding the same table should be a no-op")
	}
	if !setRecordSource(doc, "card", "orgs") {
		t.Error("rebinding to a new table should change")
	}
	if !setRecordSource(doc, "card", "") {
		t.Error("empty table should remove the binding")
	}
	if recordForTarget(doc, "card") != nil {
		t.Error("binding should be gone after removal")
	}
}

func TestSetRecordKey_MasterSelection(t *testing.T) {
	doc := recordDoc()
	setRecordSource(doc, "card", "persons")
	if !setRecordKey(doc, "card", "people", recordKeyOnSelect) {
		t.Fatal("setting the master key should change")
	}
	rb := recordForTarget(doc, "card")
	if recordKeyMaster(rb) != "people" {
		t.Errorf("master = %q, want people", recordKeyMaster(rb))
	}
	if rb.Key.Kind != models.RefKindWidget || rb.Key.Field != "selectedRow" {
		t.Errorf("key = %+v, want widget/selectedRow", rb.Key)
	}
	if recordKeyField(rb) != recordKeyOnSelect {
		t.Errorf("trigger = %q, want %q", recordKeyField(rb), recordKeyOnSelect)
	}
	if !setRecordKey(doc, "card", "", recordKeyOnSelect) {
		t.Error("clearing the key should change")
	}
	if recordKeyMaster(recordForTarget(doc, "card")) != "" {
		t.Error("key should be cleared")
	}
}

// TestSetRecordKey_ActivationTrigger covers the double-click-to-detail trigger:
// keying a record scope off a master's activatedRow output so the detail
// re-fetches on activation (the master-detail-in-a-dialog flow), and flipping
// back to selection.
func TestSetRecordKey_ActivationTrigger(t *testing.T) {
	doc := recordDoc()
	setRecordSource(doc, "card", "persons")
	if !setRecordKey(doc, "card", "people", recordKeyOnActivate) {
		t.Fatal("keying off activation should change")
	}
	rb := recordForTarget(doc, "card")
	if rb.Key.Field != "activatedRow" {
		t.Errorf("key field = %q, want activatedRow", rb.Key.Field)
	}
	if recordKeyField(rb) != recordKeyOnActivate {
		t.Errorf("trigger = %q, want %q", recordKeyField(rb), recordKeyOnActivate)
	}
	// Flipping to selection keeps the same master but swaps the field.
	if !setRecordKey(doc, "card", "people", recordKeyOnSelect) {
		t.Fatal("flipping the trigger should change")
	}
	if recordKeyField(recordForTarget(doc, "card")) != recordKeyOnSelect {
		t.Errorf("trigger after flip = %q, want %q", recordKeyField(recordForTarget(doc, "card")), recordKeyOnSelect)
	}
}

func TestFieldBinding_AndScopeResolution(t *testing.T) {
	doc := recordDoc()
	setRecordSource(doc, "card", "persons")

	// name-lbl is inside card, which is a record scope.
	scope := enclosingRecordScope(doc, "name-lbl")
	if scope == nil || scope.Target != "card" {
		t.Fatalf("enclosingRecordScope = %+v, want card", scope)
	}
	// A node outside any scope resolves to nil.
	if enclosingRecordScope(doc, "people") != nil {
		t.Error("people (a top-level widget) is in no record scope")
	}

	if !setFieldBinding(doc, "card", "name-lbl", "name") {
		t.Fatal("binding a field should change")
	}
	if fieldColumn(recordForTarget(doc, "card"), "name-lbl") != "name" {
		t.Errorf("field column = %q, want name", fieldColumn(recordForTarget(doc, "card"), "name-lbl"))
	}
	if !setFieldBinding(doc, "card", "name-lbl", "") {
		t.Error("clearing a field binding should change")
	}
	if fieldColumn(recordForTarget(doc, "card"), "name-lbl") != "" {
		t.Error("field binding should be gone")
	}
}

func TestColumnMatchesInput(t *testing.T) {
	// A string sink accepts any column (AsString coerces).
	if !columnMatchesInput("timestamptz", "string") || !columnMatchesInput("int", "string") {
		t.Error("string sink should accept any base")
	}
	// A bool sink only accepts bool columns.
	if columnMatchesInput("text", "bool") || !columnMatchesInput("bool", "bool") {
		t.Error("bool sink should accept only bool")
	}
	// An int sink accepts numeric bases, not text.
	if columnMatchesInput("text", "int") || !columnMatchesInput("int", "int") {
		t.Error("int sink should accept numeric only")
	}
}

// Seeding convention: binding a table to a scope pre-binds descendant widgets
// whose ids name a column — the explicit RecordFieldBinding the "Bind field"
// combo would create by hand, written automatically when the names line up.
func TestSeedRecordFields_MatchesIdsToColumns(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "card"})
	doc.AddChild("card", models.NodeJSON{Type: "Label", ID: "name"})     // exact match
	doc.AddChild("card", models.NodeJSON{Type: "Label", ID: "Age"})      // case-insensitive match
	doc.AddChild("card", models.NodeJSON{Type: "Label", ID: "nickname"}) // no such column
	doc.AddChild("card", models.NodeJSON{Type: "Label", ID: "email"})    // already bound — left alone
	doc.AddChild("card", models.NodeJSON{Type: "Container", ID: "inner"})
	doc.AddChild("inner", models.NodeJSON{Type: "Label", ID: "city"}) // nested widgets seed too
	doc.AddChild("card", models.NodeJSON{Type: "Checkbox", ID: "name2"})
	doc.AddChild("card", models.NodeJSON{Type: "TextInput", ID: "phone-input"}) // pagegen's "<column>-input" form
	doc.AddChild("card", models.NodeJSON{Type: "ButtonGroup", ID: "active"})    // bool sink, bool column
	doc.AddChild("card", models.NodeJSON{Type: "ButtonGroup", ID: "name3"})     // bool sink vs string column: type-blocked
	doc.AddChild("card", models.NodeJSON{Type: "NumberInput", ID: "age2"})      // no column named age2

	reg := catalog.New()
	setRecordSource(doc, "card", "persons")
	setFieldBinding(doc, "card", "email", "workEmail")

	cols := []schemaColumn{
		{Name: "name", Base: "string"},
		{Name: "age", Base: "int"},
		{Name: "city", Base: "string"},
		{Name: "workEmail", Base: "string"},
		{Name: "phone", Base: "string"},
		{Name: "active", Base: "bool"},
		{Name: "name3", Base: "string"},
	}
	seeded := seedRecordFields(doc, reg, "card", cols)
	if seeded != 5 {
		t.Errorf("seeded %d bindings, want 5 (name, Age, city, phone-input, active)", seeded)
	}
	rb := recordForTarget(doc, "card")
	props := map[string]string{
		"name": "Text", "Age": "Text", "city": "Text", "email": "Text",
		"phone-input": "Text", "active": "Checked",
	}
	for id, want := range map[string]string{
		"name":        "name",
		"Age":         "age",       // binding stores the COLUMN's canonical name
		"city":        "city",      // found through the nested container
		"email":       "workEmail", // explicit binding survives seeding untouched
		"nickname":    "",
		"phone-input": "phone",  // pagegen naming seeds too
		"active":      "active", // ButtonGroup is a bool sink now
		"name3":       "",       // a bool sink never takes a string column
	} {
		prop, primary := props[id], props[id]
		if got, _, _ := fieldBindingFor(rb, id, prop, primary); got != want {
			t.Errorf("fieldBindingFor(%q) = %q, want %q", id, got, want)
		}
	}

	// Re-seeding is idempotent: everything matchable is already bound.
	if again := seedRecordFields(doc, reg, "card", cols); again != 0 {
		t.Errorf("second seed bound %d more fields, want 0", again)
	}
}

func seedFuncRegistry(t *testing.T) {
	t.Helper()
	datasetio.RegisterFunc(datasetio.FuncDef{
		Name: "shout", Args: []string{"string"}, Returns: "string", GoName: "shout",
	})
	datasetio.RegisterFunc(datasetio.FuncDef{
		Name: "flagLabel", Args: []string{"bool", "string"}, Returns: "string", GoName: "flagLabel",
	})
	datasetio.RegisterFunc(datasetio.FuncDef{
		Name: "countIt", Args: []string{"int"}, Returns: "int", GoName: "countIt",
	})
}

// A function pick replaces the column (one value source), and leaving for a
// column or none drops the function — the binding never holds both.
func TestSetFieldFunc_SetClearExclusive(t *testing.T) {
	doc := recordDoc()
	setRecordSource(doc, "card", "persons")
	call := models.FuncCall{Func: "shout", Args: []string{"name"}}
	if !setFieldFunc(doc, "card", "name-lbl", &call) {
		t.Fatal("setting a function should change")
	}
	if got := fieldFunc(recordForTarget(doc, "card"), "name-lbl"); !funcCallEqual(got, &call) {
		t.Errorf("field func = %+v, want %+v", got, &call)
	}
	if fieldColumn(recordForTarget(doc, "card"), "name-lbl") != "" {
		t.Error("column should clear when a function is set")
	}
	if setFieldFunc(doc, "card", "name-lbl", &call) {
		t.Error("re-setting the same call should be a no-op")
	}
	if !setFieldBinding(doc, "card", "name-lbl", "name") {
		t.Error("replacing the function with a column should change")
	}
	if fieldFunc(recordForTarget(doc, "card"), "name-lbl") != nil {
		t.Error("function should clear when a column is set")
	}
	if setFieldFunc(doc, "card", "name-lbl", nil) {
		t.Error("clearing an already-absent function should be a no-op")
	}
}

// Function options seed args from the first type-matching columns and skip
// functions the scope cannot feed — the typed gate, so authoring a call the
// query cannot feed is impossible. The registry is shared process-wide
// (other packages register too), so this pins membership and shape, never
// exact contents.
func TestRecordFuncOptions_SeedsArgsByType(t *testing.T) {
	seedFuncRegistry(t)
	cols := []schemaColumn{
		{Name: "name", Base: "string"},
		{Name: "active", Base: "bool"},
		{Name: "city", Base: "string"},
	}
	got := recordFuncOptions(cols, catalog.BindInput{Type: "string"})
	byLabel := map[string]models.FuncCall{}
	for _, o := range got {
		byLabel[o.label] = o.call
	}
	shout, ok := byLabel["ƒ shout(name)"]
	if !ok {
		t.Fatalf("shout(name) missing from %v", got)
	}
	if shout.Func != "shout" || len(shout.Args) != 1 || shout.Args[0] != "name" {
		t.Errorf("shout call = %+v", shout)
	}
	flag, ok := byLabel["ƒ flagLabel(active, name)"]
	if !ok {
		t.Fatalf("flagLabel(active, name) missing from %v", got)
	}
	// Two args never share one column.
	if flag.Args[0] == flag.Args[1] {
		t.Errorf("args share a column: %q", flag.Args)
	}
	// Every offered option is well-formed: the function exists, returns the
	// input type, and every arg names a real column exactly once.
	for _, o := range got {
		def := datasetio.LookupFunc(o.call.Func)
		if def == nil || def.Returns != "string" {
			t.Errorf("option %q names no string function", o.label)
		}
		seen := map[string]bool{}
		for _, a := range o.call.Args {
			known := false
			for _, c := range cols {
				if c.Name == a {
					known = true
				}
			}
			if !known || seen[a] {
				t.Errorf("option %q has a bad arg %q", o.label, a)
			}
			seen[a] = true
		}
	}
	// An int-returning function is no offer for a string input.
	for _, o := range got {
		if o.call.Func == "countIt" {
			t.Errorf("countIt returns int, offered for string: %q", o.label)
		}
	}
}

// The seeder deals in columns: a function-bound field already has its value
// and must not gain a stacked column binding.
func TestSeedRecordFields_SkipsFuncBound(t *testing.T) {
	seedFuncRegistry(t)
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "card"})
	doc.AddChild("card", models.NodeJSON{Type: "Label", ID: "name"})
	setRecordSource(doc, "card", "persons")
	call := models.FuncCall{Func: "shout", Args: []string{"name"}}
	if !setFieldFunc(doc, "card", "name", &call) {
		t.Fatal("setup: function bind should change")
	}
	cols := []schemaColumn{{Name: "name", Base: "string"}}
	if n := seedRecordFields(doc, catalog.New(), "card", cols); n != 0 {
		t.Errorf("seed stacked %d column bindings beside the function", n)
	}
	rb := recordForTarget(doc, "card")
	if len(rb.Fields) != 1 || !funcCallEqual(rb.Fields[0].Func, &call) {
		t.Errorf("fields = %+v, want the lone function binding", rb.Fields)
	}
}
